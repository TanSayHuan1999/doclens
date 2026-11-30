package store

import (
	"context"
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

// ChunksOf is a test helper: the stored chunks of one document.
func (m *MemoryStore) ChunksOf(id int64) []ChunkInsert {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.chunks[id]
}
