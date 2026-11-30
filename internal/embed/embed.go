// Package embed turns text into vectors behind one interface, so the rest
// of doclens never cares which provider produced them and tests can run
// on a deterministic fake with no network and no API key.
package embed

import (
	"context"
	"fmt"
)

// Dimension is the vector size doclens stores. The schema's vector(768)
// column, the Gemini output truncation and the fake all agree on it.
const Dimension = 768

// TaskType tells the embedding model what the text will be used for;
// document chunks and search questions embed slightly differently.
type TaskType string

const (
	TaskDocument TaskType = "RETRIEVAL_DOCUMENT"
	TaskQuery    TaskType = "RETRIEVAL_QUERY"
)

// Embedder converts texts to vectors of length Dimension.
type Embedder interface {
	Embed(ctx context.Context, texts []string, task TaskType) ([][]float32, error)
}

// CheckDimensions validates a batch of vectors against Dimension.
func CheckDimensions(vecs [][]float32) error {
	for i, v := range vecs {
		if len(v) != Dimension {
			return fmt.Errorf("vector %d has dimension %d, want %d", i, len(v), Dimension)
		}
	}
	return nil
}
