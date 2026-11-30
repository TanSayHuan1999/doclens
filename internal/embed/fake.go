package embed

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"math"
)

// FakeEmbedder is a deterministic stand-in for tests and offline smoke
// runs. Vectors are derived from the text's SHA-256, so the same text
// always yields the same vector — but similar texts do NOT yield similar
// vectors. It proves plumbing (dimensions, ordering, storage), never
// retrieval quality.
type FakeEmbedder struct{}

// Embed returns one stable pseudo-random unit vector per text.
func (FakeEmbedder) Embed(_ context.Context, texts []string, _ TaskType) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		out[i] = fakeVector(text)
	}
	return out, nil
}

func fakeVector(text string) []float32 {
	vec := make([]float32, Dimension)
	seed := sha256.Sum256([]byte(text))
	// Expand the 32-byte hash into Dimension values by re-hashing
	// seed||counter blocks.
	var norm float64
	counter := uint32(0)
	for i := 0; i < Dimension; i += 8 {
		var block [36]byte
		copy(block[:32], seed[:])
		binary.LittleEndian.PutUint32(block[32:], counter)
		counter++
		h := sha256.Sum256(block[:])
		for j := 0; j < 8 && i+j < Dimension; j++ {
			u := binary.LittleEndian.Uint32(h[j*4:])
			v := float64(u)/float64(math.MaxUint32)*2 - 1 // [-1, 1)
			vec[i+j] = float32(v)
			norm += v * v
		}
	}
	norm = math.Sqrt(norm)
	for i := range vec {
		vec[i] = float32(float64(vec[i]) / norm)
	}
	return vec
}
