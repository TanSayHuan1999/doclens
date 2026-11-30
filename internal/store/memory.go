package store

import (
	"context"
	"math"
	"sort"
	"sync"
	"time"
)

// MemoryStore is an in-memory Store for tests and offline smoke runs.
// It mirrors the Postgres semantics, including replace-on-re-ingest.
type MemoryStore struct {
	mu     sync.Mutex
	nextID int64
	docs   map[int64]Document
	chunks map[int64][]ChunkInsert // by document id
	asks   []AskRecord
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		nextID: 1,
		docs:   make(map[int64]Document),
		chunks: make(map[int64][]ChunkInsert),
	}
}

// DefaultCollectionID always returns 1: the memory store has exactly one
// implicit collection.
func (m *MemoryStore) DefaultCollectionID(_ context.Context) (int64, error) {
	return 1, nil
}

// UpsertDocument replaces any document with the same title in the
// collection, mirroring the Postgres transaction.
func (m *MemoryStore) UpsertDocument(_ context.Context, collectionID int64, title, sourceType, rawText string, chunks []ChunkInsert) (Document, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, d := range m.docs {
		if d.CollectionID == collectionID && d.Title == title {
			delete(m.docs, id)
			delete(m.chunks, id)
		}
	}
	doc := Document{
		ID:           m.nextID,
		CollectionID: collectionID,
		Title:        title,
		SourceType:   sourceType,
		ChunkCount:   len(chunks),
		CreatedAt:    time.Now().UTC(),
	}
	m.nextID++
	m.docs[doc.ID] = doc
	cp := make([]ChunkInsert, len(chunks))
	copy(cp, chunks)
	m.chunks[doc.ID] = cp
	return doc, nil
}

// ListDocuments returns the collection's documents, newest first.
func (m *MemoryStore) ListDocuments(_ context.Context, collectionID int64) ([]Document, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var docs []Document
	for _, d := range m.docs {
		if d.CollectionID == collectionID {
			docs = append(docs, d)
		}
	}
	sort.Slice(docs, func(i, j int) bool {
		if docs[i].CreatedAt.Equal(docs[j].CreatedAt) {
			return docs[i].ID > docs[j].ID
		}
		return docs[i].CreatedAt.After(docs[j].CreatedAt)
	})
	return docs, nil
}

// DeleteDocument removes the document and its chunks.
func (m *MemoryStore) DeleteDocument(_ context.Context, id int64) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.docs[id]; !ok {
		return false, nil
	}
	delete(m.docs, id)
	delete(m.chunks, id)
	return true, nil
}

// SearchChunks computes cosine similarity in Go over every stored chunk
// embedding in the collection — fine at test scale, and semantically
// identical to the pgvector query.
func (m *MemoryStore) SearchChunks(_ context.Context, collectionID int64, query []float32, k int) ([]ScoredChunk, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ScoredChunk
	for docID, chunks := range m.chunks {
		doc, ok := m.docs[docID]
		if !ok || doc.CollectionID != collectionID {
			continue
		}
		for _, c := range chunks {
			out = append(out, ScoredChunk{
				ChunkID:       int64(len(out) + 1), // synthetic; memory store has no chunk ids
				DocumentID:    docID,
				DocumentTitle: doc.Title,
				Ordinal:       c.Ordinal,
				Text:          c.Text,
				Score:         cosine(query, c.Embedding),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > k {
		out = out[:k]
	}
	return out, nil
}

// LogAsk appends the record to an in-memory log.
func (m *MemoryStore) LogAsk(_ context.Context, rec AskRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asks = append(m.asks, rec)
	return nil
}

// Asks is a test helper: the logged asks.
func (m *MemoryStore) Asks() []AskRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.asks
}

// cosine returns the cosine similarity of two equal-length vectors.
func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// ChunksOf is a test helper: the stored chunks of one document.
func (m *MemoryStore) ChunksOf(id int64) []ChunkInsert {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.chunks[id]
}
