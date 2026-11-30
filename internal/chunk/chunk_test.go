package chunk

import (
	"strings"
	"testing"
)

func TestSplitEmpty(t *testing.T) {
	if got := Split("   \n\n  ", 500, 60); len(got) != 0 {
		t.Fatalf("expected no chunks for whitespace text, got %d", len(got))
	}
}

func TestSplitShortTextSingleChunk(t *testing.T) {
	text := "Settle moves money without losing it. Every payment writes a balanced pair of entries."
	got := Split(text, 500, 60)
	if len(got) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(got))
	}
	if got[0].Ordinal != 0 {
		t.Fatalf("expected ordinal 0, got %d", got[0].Ordinal)
	}
	if !strings.Contains(got[0].Text, "balanced pair") {
		t.Fatalf("chunk text lost content: %q", got[0].Text)
	}
}

func TestSplitRespectsBudgetAndOverlaps(t *testing.T) {
	// 40 short sentences, each ~10 estimated tokens.
	var sb strings.Builder
	for i := 0; i < 40; i++ {
		sb.WriteString("This is sentence number one of the test document body. ")
	}
	got := Split(sb.String(), 100, 30)
	if len(got) < 3 {
		t.Fatalf("expected several chunks, got %d", len(got))
	}
	for i, c := range got {
		if c.Ordinal != i {
			t.Fatalf("chunk %d has ordinal %d", i, c.Ordinal)
		}
		if c.EstTokens > 130 { // budget + room for one overlap-seeded sentence
			t.Fatalf("chunk %d over budget: %d tokens", i, c.EstTokens)
		}
	}
	// Overlap: the second chunk must repeat some text from the first.
	if !strings.Contains(got[1].Text, "sentence number one") {
		t.Fatalf("expected overlap content in chunk 1, got %q", got[1].Text)
	}
}

func TestSplitOversizedSentenceHardSplits(t *testing.T) {
	long := strings.Repeat("word ", 600) // one giant "sentence", no punctuation
	got := Split(strings.TrimSpace(long), 100, 20)
	if len(got) < 5 {
		t.Fatalf("expected hard-split into many chunks, got %d", len(got))
	}
	for i, c := range got {
		if c.EstTokens > 110 {
			t.Fatalf("hard-split chunk %d over budget: %d", i, c.EstTokens)
		}
	}
}

func TestSplitNeverSplitsMidSentenceWhenBoundaryExists(t *testing.T) {
	text := "First sentence is here. Second sentence follows it. Third one ends the doc."
	got := Split(text, 500, 60)
	if len(got) != 1 {
		t.Fatalf("expected 1 chunk, got %d", len(got))
	}
	for _, want := range []string{"First sentence is here.", "Second sentence follows it.", "Third one ends the doc."} {
		if !strings.Contains(got[0].Text, want) {
			t.Fatalf("chunk missing intact sentence %q: %q", want, got[0].Text)
		}
	}
}
