//go:build integration

package store

import (
	"context"
	"os"
	"testing"

	"github.com/TanSayHuan1999/doclens/migrations"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Integration tests for the Postgres + pgvector store. They run only
// with -tags=integration and TEST_DATABASE_URL set — CI provides a
// pgvector service container; locally, any Postgres with the vector
// extension works.

func testStore(t *testing.T) *PostgresStore {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connecting: %v", err)
	}
	t.Cleanup(pool.Close)
	for _, sql := range []string{migrations.InitSQL, migrations.AskLogSQL} {
		if _, err := pool.Exec(context.Background(), sql); err != nil {
			t.Fatalf("applying migrations: %v", err)
		}
	}
	// Clean slate for deterministic assertions.
	if _, err := pool.Exec(context.Background(), `DELETE FROM documents`); err != nil {
		t.Fatalf("cleaning: %v", err)
	}
	return &PostgresStore{Pool: pool}
}

func unitVec(dim int, hot int) []float32 {
	v := make([]float32, dim)
	v[hot] = 1
	return v
}

func TestPostgresStoreRoundTrip(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	collectionID, err := st.DefaultCollectionID(ctx)
	if err != nil {
		t.Fatalf("DefaultCollectionID: %v", err)
	}

	doc, err := st.UpsertDocument(ctx, collectionID, "Doc A", "paste", "full text", []ChunkInsert{
		{Ordinal: 0, Text: "alpha chunk", EstTokens: 3, Embedding: unitVec(768, 0)},
		{Ordinal: 1, Text: "beta chunk", EstTokens: 3, Embedding: unitVec(768, 1)},
	})
	if err != nil {
		t.Fatalf("UpsertDocument: %v", err)
	}
	if doc.ChunkCount != 2 {
		t.Fatalf("chunk count = %d, want 2", doc.ChunkCount)
	}

	// A query identical to chunk 0's vector must rank it first, score 1.
	hits, err := st.SearchChunks(ctx, collectionID, unitVec(768, 0), 2)
	if err != nil {
		t.Fatalf("SearchChunks: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("expected 2 hits, got %d", len(hits))
	}
	if hits[0].Text != "alpha chunk" || hits[0].Score < 0.999 {
		t.Fatalf("top hit = %+v, want alpha chunk at ~1.0", hits[0])
	}
	if hits[0].DocumentTitle != "Doc A" {
		t.Fatalf("hit missing document title: %+v", hits[0])
	}

	// Ask logging round-trips without error.
	if err := st.LogAsk(ctx, AskRecord{
		CollectionID: collectionID, Question: "q?", Retrieved: hits,
		Answer: "a [1]", CitedIDs: []int64{hits[0].ChunkID}, Grounded: true, LatencyMS: 42,
	}); err != nil {
		t.Fatalf("LogAsk: %v", err)
	}

	// Re-ingest replaces atomically.
	doc2, err := st.UpsertDocument(ctx, collectionID, "Doc A", "paste", "new text", []ChunkInsert{
		{Ordinal: 0, Text: "gamma chunk", EstTokens: 3, Embedding: unitVec(768, 2)},
	})
	if err != nil {
		t.Fatalf("re-UpsertDocument: %v", err)
	}
	docs, err := st.ListDocuments(ctx, collectionID)
	if err != nil || len(docs) != 1 || docs[0].ID != doc2.ID || docs[0].ChunkCount != 1 {
		t.Fatalf("after replace: docs=%+v err=%v", docs, err)
	}

	// Delete removes.
	deleted, err := st.DeleteDocument(ctx, doc2.ID)
	if err != nil || !deleted {
		t.Fatalf("DeleteDocument: deleted=%v err=%v", deleted, err)
	}
}
