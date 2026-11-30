package httpapi

import (
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/TanSayHuan1999/doclens/internal/embed"
	"github.com/TanSayHuan1999/doclens/internal/store"
)

// notCoveredMarker is the exact reply the model is instructed to give
// when the sources don't answer the question.
const notCoveredMarker = "NOT_COVERED"

// AskDefaults: how many chunks to retrieve, and the similarity floor
// below which retrieval counts as "not covered" without asking the model.
const (
	DefaultTopK     = 5
	DefaultMinScore = 0.5
)

type askRequest struct {
	Question string `json:"question"`
}

type citation struct {
	ChunkID       int64   `json:"chunk_id"`
	DocumentTitle string  `json:"document_title"`
	Ordinal       int     `json:"ordinal"`
	Excerpt       string  `json:"excerpt"`
	Score         float64 `json:"score"`
}

type askResponse struct {
	Answer    string     `json:"answer"`
	Grounded  bool       `json:"grounded"`
	Reason    string     `json:"reason,omitempty"` // "not_covered" when Grounded is false
	Citations []citation `json:"citations"`
	Retrieved int        `json:"retrieved"`
}

// handleAsk answers a question from the collection's documents:
// embed the question, retrieve top-k chunks, refuse early if the best
// score is under the floor, otherwise generate a grounded answer and
// parse its [n] citations back to chunks.
func (s *Server) handleAsk(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	var req askRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "decoding JSON body: "+err.Error())
		return
	}
	question := strings.TrimSpace(req.Question)
	if question == "" {
		writeError(w, http.StatusBadRequest, "question is required")
		return
	}
	collectionID, err := s.Store.DefaultCollectionID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "store unavailable")
		return
	}
	vecs, err := s.Embedder.Embed(r.Context(), []string{question}, embed.TaskQuery)
	if err != nil {
		log.Printf("ask: embedding question failed: %v", err)
		writeError(w, http.StatusBadGateway, "embedding failed")
		return
	}
	topK := s.TopK
	if topK <= 0 {
		topK = DefaultTopK
	}
	minScore := s.MinScore
	if minScore == 0 {
		minScore = DefaultMinScore
	}
	retrieved, err := s.Store.SearchChunks(r.Context(), collectionID, vecs[0], topK)
	if err != nil {
		log.Printf("ask: search failed: %v", err)
		writeError(w, http.StatusInternalServerError, "search failed")
		return
	}

	resp := askResponse{Citations: []citation{}, Retrieved: len(retrieved)}
	finish := func(answer string, citedIDs []int64) {
		rec := store.AskRecord{
			CollectionID: collectionID,
			Question:     question,
			Retrieved:    retrieved,
			Answer:       answer,
			CitedIDs:     citedIDs,
			Grounded:     resp.Grounded,
			LatencyMS:    int(time.Since(start).Milliseconds()),
		}
		if err := s.Store.LogAsk(r.Context(), rec); err != nil {
			log.Printf("ask: logging failed (non-fatal): %v", err)
		}
		writeJSON(w, http.StatusOK, resp)
	}

	// Similarity floor: weak retrieval never reaches the model.
	if len(retrieved) == 0 || retrieved[0].Score < minScore {
		resp.Reason = "not_covered"
		finish("", nil)
		return
	}

	raw, err := s.Generator.Generate(r.Context(), buildPrompt(question, retrieved))
	if err != nil {
		log.Printf("ask: generation failed: %v", err)
		writeError(w, http.StatusBadGateway, "generation failed")
		return
	}
	answer := strings.TrimSpace(raw)
	if answer == "" || strings.HasPrefix(answer, notCoveredMarker) {
		// The model judged the sources insufficient — also not covered.
		resp.Reason = "not_covered"
		finish("", nil)
		return
	}
	resp.Answer = answer
	resp.Grounded = true
	citedIDs := []int64{}
	for _, idx := range parseCitations(answer) {
		if idx >= 1 && idx <= len(retrieved) {
			sc := retrieved[idx-1]
			resp.Citations = append(resp.Citations, citation{
				ChunkID:       sc.ChunkID,
				DocumentTitle: sc.DocumentTitle,
				Ordinal:       sc.Ordinal,
				Excerpt:       excerpt(sc.Text, 240),
				Score:         sc.Score,
			})
			citedIDs = append(citedIDs, sc.ChunkID)
		}
	}
	finish(answer, citedIDs)
}

// buildPrompt assembles the grounded prompt: strict instructions, the
// retrieved sources numbered [1..k], then the question.
func buildPrompt(question string, sources []store.ScoredChunk) string {
	var sb strings.Builder
	sb.WriteString("You are doclens, a question-answering system that answers ONLY from the sources below.\n")
	sb.WriteString("Rules:\n")
	sb.WriteString("- Use only facts stated in the sources. Do not use outside knowledge.\n")
	sb.WriteString("- Cite the sources you use with their bracket numbers, like [1] or [2].\n")
	sb.WriteString("- Keep the answer concise and factual.\n")
	sb.WriteString("- If the sources do not contain the answer, reply with exactly: " + notCoveredMarker + "\n\n")
	sb.WriteString("Sources:\n")
	for i, sc := range sources {
		fmt.Fprintf(&sb, "[%d] (from %q) %s\n", i+1, sc.DocumentTitle, sc.Text)
	}
	sb.WriteString("\nQuestion: " + question + "\nAnswer:")
	return sb.String()
}

// citationRe matches single citations [1] and combined ones [1, 5],
// which models produce interchangeably.
var citationRe = regexp.MustCompile(`\[(\d+(?:\s*,\s*\d+)*)\]`)

// parseCitations returns the distinct cited source numbers in order of
// appearance.
func parseCitations(answer string) []int {
	var out []int
	seen := map[int]bool{}
	for _, m := range citationRe.FindAllStringSubmatch(answer, -1) {
		for _, part := range strings.Split(m[1], ",") {
			var n int
			if _, err := fmt.Sscanf(strings.TrimSpace(part), "%d", &n); err != nil {
				continue
			}
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// excerpt truncates text to at most n runes, on a word boundary where
// possible, for citation display.
func excerpt(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	cut := string(runes[:n])
	if i := strings.LastIndex(cut, " "); i > n/2 {
		cut = cut[:i]
	}
	return cut + "…"
}
