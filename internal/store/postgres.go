package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresStore is the pgx + pgvector implementation.
type PostgresStore struct {
	Pool *pgxpool.Pool
}

// DefaultCollectionID returns the id of the "default" collection.
func (s *PostgresStore) DefaultCollectionID(ctx context.Context) (int64, error) {
	var id int64
	err := s.Pool.QueryRow(ctx, `SELECT id FROM collections WHERE name = 'default'`).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("looking up default collection: %w", err)
	}
	return id, nil
}

// UpsertDocument replaces any same-titled document in one transaction:
// the old document (and, by cascade, its chunks) is deleted and the new
// one inserted, so readers never see a half-old/half-new mix.
func (s *PostgresStore) UpsertDocument(ctx context.Context, collectionID int64, title, sourceType, rawText string, chunks []ChunkInsert) (Document, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `DELETE FROM documents WHERE collection_id = $1 AND title = $2`, collectionID, title); err != nil {
		return Document{}, fmt.Errorf("replacing document: %w", err)
	}
	var doc Document
	err = tx.QueryRow(ctx,
		`INSERT INTO documents (collection_id, title, source_type, raw_text, chunk_count)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id, collection_id, title, source_type, chunk_count, created_at`,
		collectionID, title, sourceType, rawText, len(chunks),
	).Scan(&doc.ID, &doc.CollectionID, &doc.Title, &doc.SourceType, &doc.ChunkCount, &doc.CreatedAt)
	if err != nil {
		return Document{}, fmt.Errorf("inserting document: %w", err)
	}
	for _, c := range chunks {
		if _, err := tx.Exec(ctx,
			`INSERT INTO chunks (document_id, ordinal, text, est_tokens, embedding)
			 VALUES ($1, $2, $3, $4, $5::vector)`,
			doc.ID, c.Ordinal, c.Text, c.EstTokens, vectorLiteral(c.Embedding),
		); err != nil {
			return Document{}, fmt.Errorf("inserting chunk %d: %w", c.Ordinal, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, fmt.Errorf("committing ingest: %w", err)
	}
	return doc, nil
}

// ListDocuments returns the collection's documents, newest first.
func (s *PostgresStore) ListDocuments(ctx context.Context, collectionID int64) ([]Document, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, collection_id, title, source_type, chunk_count, created_at
		 FROM documents WHERE collection_id = $1 ORDER BY created_at DESC, id DESC`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []Document
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.ID, &d.CollectionID, &d.Title, &d.SourceType, &d.ChunkCount, &d.CreatedAt); err != nil {
			return nil, err
		}
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

// DeleteDocument removes the document; its chunks go by cascade.
func (s *PostgresStore) DeleteDocument(ctx context.Context, id int64) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM documents WHERE id = $1`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// SearchChunks returns the top-k chunks by cosine similarity. The
// pgvector operator <=> is cosine distance, so similarity = 1 - distance.
func (s *PostgresStore) SearchChunks(ctx context.Context, collectionID int64, query []float32, k int) ([]ScoredChunk, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT c.id, c.document_id, d.title, c.ordinal, c.text,
		        1 - (c.embedding <=> $1::vector) AS score
		 FROM chunks c
		 JOIN documents d ON d.id = c.document_id
		 WHERE d.collection_id = $2
		 ORDER BY c.embedding <=> $1::vector
		 LIMIT $3`,
		vectorLiteral(query), collectionID, k)
	if err != nil {
		return nil, fmt.Errorf("searching chunks: %w", err)
	}
	defer rows.Close()
	var out []ScoredChunk
	for rows.Next() {
		var sc ScoredChunk
		if err := rows.Scan(&sc.ChunkID, &sc.DocumentID, &sc.DocumentTitle, &sc.Ordinal, &sc.Text, &sc.Score); err != nil {
			return nil, err
		}
		out = append(out, sc)
	}
	return out, rows.Err()
}

// LogAsk inserts one ask_log row. retrieved/cited are stored as compact
// JSON summaries (chunk ids + scores), not full chunk text.
func (s *PostgresStore) LogAsk(ctx context.Context, rec AskRecord) error {
	retrieved := make([]map[string]any, len(rec.Retrieved))
	for i, sc := range rec.Retrieved {
		retrieved[i] = map[string]any{"chunk_id": sc.ChunkID, "score": sc.Score}
	}
	retrievedJSON, err := json.Marshal(retrieved)
	if err != nil {
		return err
	}
	citedJSON, err := json.Marshal(rec.CitedIDs)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx,
		`INSERT INTO ask_log (collection_id, question, retrieved, answer, cited, grounded, latency_ms)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		rec.CollectionID, rec.Question, retrievedJSON, rec.Answer, citedJSON, rec.Grounded, rec.LatencyMS)
	return err
}

// vectorLiteral renders a vector in pgvector's text form: [0.1,0.2,...].
// Passing it as a parameter with a ::vector cast avoids a pgvector Go
// dependency for stage 1.
func vectorLiteral(v []float32) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, f := range v {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.FormatFloat(float64(f), 'g', -1, 32))
	}
	sb.WriteByte(']')
	return sb.String()
}
