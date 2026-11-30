package gen

import "context"

// FakeGenerator is a deterministic stand-in for tests. It answers with a
// fixed sentence citing source [1], so citation parsing is exercised; if
// the prompt carries the NOT_COVERED marker instruction and no sources,
// it still cites [1] — tests that need the refusal path use the
// similarity floor, which never reaches the generator.
type FakeGenerator struct{}

// Generate returns a canned answer citing the first source.
func (FakeGenerator) Generate(_ context.Context, _ string) (string, error) {
	return "This is the fake answer, drawn from the first source [1].", nil
}
