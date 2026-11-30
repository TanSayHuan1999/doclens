// Package gen generates answer text from a prompt, behind one interface
// so tests can run on a deterministic fake with no network and no key.
package gen

import "context"

// Generator produces an answer for a fully-built prompt. Prompt
// construction (grounding rules, source formatting) lives in the ask
// layer, not here.
type Generator interface {
	Generate(ctx context.Context, prompt string) (string, error)
}
