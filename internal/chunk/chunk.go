// Package chunk splits document text into embedding-sized pieces.
//
// The strategy is deliberately simple and explainable: split on paragraph
// and sentence boundaries first, greedily fill each chunk up to a token
// budget, and seed every new chunk with the trailing sentences of the
// previous one (overlap) so an answer straddling a boundary is not lost.
// A single sentence longer than the budget is hard-split by words.
package chunk

import (
	"strings"
	"unicode"
)

// Default budgets, in estimated tokens.
const (
	DefaultMaxTokens     = 500
	DefaultOverlapTokens = 60
)

// Chunk is one piece of a document, ready to embed.
type Chunk struct {
	Ordinal   int
	Text      string
	EstTokens int
}

// EstimateTokens approximates a token count as runes/4, the usual rough
// ratio for English prose. It only drives chunk sizing, never billing.
func EstimateTokens(s string) int {
	n := len([]rune(s))
	return (n + 3) / 4
}

// Split breaks text into chunks under maxTokens, with roughly
// overlapTokens of trailing context carried into each following chunk.
// Empty or whitespace-only text yields no chunks.
func Split(text string, maxTokens, overlapTokens int) []Chunk {
	if maxTokens <= 0 {
		maxTokens = DefaultMaxTokens
	}
	if overlapTokens < 0 || overlapTokens >= maxTokens {
		overlapTokens = DefaultOverlapTokens
	}
	sentences := splitSentences(text)
	var chunks []Chunk
	var cur []string
	curTokens := 0

	flush := func() {
		if len(cur) == 0 {
			return
		}
		joined := strings.Join(cur, " ")
		chunks = append(chunks, Chunk{
			Ordinal:   len(chunks),
			Text:      joined,
			EstTokens: EstimateTokens(joined),
		})
		// Seed the next chunk with trailing whole sentences up to the
		// overlap budget.
		seed := overlapSeed(cur, overlapTokens)
		cur = seed
		curTokens = 0
		for _, s := range seed {
			curTokens += EstimateTokens(s)
		}
	}

	for _, s := range sentences {
		st := EstimateTokens(s)
		if st > maxTokens {
			// Oversized single sentence: flush what we have, then
			// hard-split by words into standalone chunks.
			flush()
			cur, curTokens = nil, 0
			for _, piece := range hardSplit(s, maxTokens) {
				chunks = append(chunks, Chunk{
					Ordinal:   len(chunks),
					Text:      piece,
					EstTokens: EstimateTokens(piece),
				})
			}
			continue
		}
		if curTokens+st > maxTokens && len(cur) > 0 {
			flush()
		}
		cur = append(cur, s)
		curTokens += st
	}
	// Final flush without seeding a phantom chunk afterwards.
	if len(cur) > 0 {
		joined := strings.Join(cur, " ")
		chunks = append(chunks, Chunk{
			Ordinal:   len(chunks),
			Text:      joined,
			EstTokens: EstimateTokens(joined),
		})
	}
	return chunks
}

// overlapSeed returns the trailing sentences of cur whose combined size
// fits the overlap budget (possibly none).
func overlapSeed(cur []string, budget int) []string {
	var seed []string
	total := 0
	for i := len(cur) - 1; i >= 0; i-- {
		t := EstimateTokens(cur[i])
		if total+t > budget {
			break
		}
		seed = append([]string{cur[i]}, seed...)
		total += t
	}
	return seed
}

// hardSplit cuts one oversized sentence into word pieces under maxTokens.
func hardSplit(s string, maxTokens int) []string {
	words := strings.Fields(s)
	var pieces []string
	var cur []string
	curTokens := 0
	for _, w := range words {
		wt := EstimateTokens(w) + 1 // +1 for the joining space, roughly
		if curTokens+wt > maxTokens && len(cur) > 0 {
			pieces = append(pieces, strings.Join(cur, " "))
			cur, curTokens = nil, 0
		}
		cur = append(cur, w)
		curTokens += wt
	}
	if len(cur) > 0 {
		pieces = append(pieces, strings.Join(cur, " "))
	}
	return pieces
}

// splitSentences breaks text into sentences. Paragraph breaks and newlines
// are boundaries; '.', '!' and '?' end a sentence when followed by
// whitespace or end of text. This is a heuristic, not NLP: abbreviations
// like "Dr." may split early, which the overlap largely forgives.
func splitSentences(text string) []string {
	var sentences []string
	var cur strings.Builder
	runes := []rune(text)
	flush := func() {
		s := strings.Join(strings.Fields(cur.String()), " ")
		if s != "" {
			sentences = append(sentences, s)
		}
		cur.Reset()
	}
	for i, r := range runes {
		cur.WriteRune(r)
		switch {
		case r == '\n':
			// A blank line (paragraph break) or any newline ends the
			// current sentence fragment.
			if i+1 < len(runes) && (runes[i+1] == '\n' || runes[i+1] == '\r') {
				flush()
			} else {
				flush()
			}
		case r == '.' || r == '!' || r == '?':
			if i+1 >= len(runes) || unicode.IsSpace(runes[i+1]) {
				flush()
			}
		}
	}
	flush()
	return sentences
}
