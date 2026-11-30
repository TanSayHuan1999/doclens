// Package store persists collections, documents and their chunks.
// Two implementations sit behind the Store interface: Postgres (pgx +
// pgvector) for real runs, and an in-memory store for tests and offline
// smoke runs.
package store

import (
	"context"
	"time"
)

// Document is one ingested document and its metadata.
type Document struct {
	ID           int64     `json:"id"`
	CollectionID int64     `json:"collection_id"`
	Title        string    `json:"title"`
	SourceType   string    `json:"source_type"`
	ChunkCount   int       `json:"chunk_count"`
	CreatedAt    time.Time `json:"created_at"`
}

// ChunkInsert is one chunk ready to store, embedding included.
type ChunkInsert struct {
	Ordinal   int
	Text      string
	EstTokens int
	Embedding []float32
}

// Store is the persistence contract for doclens.
type Store interface {
	// DefaultCollectionID returns the id of the seeded "default" collection.
	DefaultCollectionID(ctx context.Context) (int64, error)
	// UpsertDocument inserts a document and its chunks, atomically
	// replacing any existing document with the same title in the
	// collection (re-ingest semantics).
	UpsertDocument(ctx context.Context, collectionID int64, title, sourceType, rawText string, chunks []ChunkInsert) (Document, error)
	// ListDocuments returns the collection's documents, newest first.
	ListDocuments(ctx context.Context, collectionID int64) ([]Document, error)
	// DeleteDocument removes a document and its chunks; false if absent.
	DeleteDocument(ctx context.Context, id int64) (bool, error)
}
