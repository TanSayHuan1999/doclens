// Command eval runs the doclens eval set against a live server: it
// ingests the corpus snapshots, asks every question, and checks that
// grounded questions cite the expected document and mention an expected
// keyword, and that off-topic questions come back not covered.
//
// Usage: go run ./cmd/eval [-base http://localhost:8083] [-corpus eval/corpus] [-questions eval/questions.json]
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type question struct {
	Question       string   `json:"question"`
	ExpectDoc      string   `json:"expect_doc"`
	ExpectGrounded bool     `json:"expect_grounded"`
	KeywordsAny    []string `json:"keywords_any"`
}

type citation struct {
	DocumentTitle string `json:"document_title"`
}

type askResponse struct {
	Answer    string     `json:"answer"`
	Grounded  bool       `json:"grounded"`
	Reason    string     `json:"reason"`
	Citations []citation `json:"citations"`
}

func main() {
	base := flag.String("base", "http://localhost:8083", "doclens server base URL")
	corpusDir := flag.String("corpus", "eval/corpus", "directory of .md corpus files (title = file base name)")
	questionsPath := flag.String("questions", "eval/questions.json", "eval questions JSON")
	flag.Parse()

	client := &http.Client{Timeout: 120 * time.Second}

	// Ingest the corpus (re-ingest replaces, so reruns are clean).
	files, err := filepath.Glob(filepath.Join(*corpusDir, "*.md"))
	if err != nil || len(files) == 0 {
		fatal("no corpus files found in %s", *corpusDir)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			fatal("reading corpus: %v", err)
		}
		title := strings.TrimSuffix(filepath.Base(f), ".md")
		if err := postJSON(client, *base+"/documents", map[string]string{"title": title, "content": string(raw)}, nil); err != nil {
			fatal("ingesting %s: %v", title, err)
		}
		fmt.Printf("ingested %s (%d bytes)\n", title, len(raw))
	}

	rawQ, err := os.ReadFile(*questionsPath)
	if err != nil {
		fatal("reading questions: %v", err)
	}
	var questions []question
	if err := json.Unmarshal(rawQ, &questions); err != nil {
		fatal("parsing questions: %v", err)
	}

	passed := 0
	for i, q := range questions {
		var resp askResponse
		err := postJSON(client, *base+"/ask", map[string]string{"question": q.Question}, &resp)
		if err != nil {
			// Free-tier generation rate-limits under bursts (HTTP 429
			// surfaces as our 502). Pace and retry once — the eval
			// measures answer quality, not the provider's throttle.
			time.Sleep(4 * time.Second)
			err = postJSON(client, *base+"/ask", map[string]string{"question": q.Question}, &resp)
		}
		if err != nil {
			fmt.Printf("Q%-2d ERROR  %s (%v)\n", i+1, q.Question, err)
			continue
		}
		time.Sleep(1500 * time.Millisecond)
		ok, why := check(q, resp)
		if ok {
			passed++
			fmt.Printf("Q%-2d PASS  %s\n", i+1, q.Question)
		} else {
			fmt.Printf("Q%-2d FAIL  %s — %s\n", i+1, q.Question, why)
		}
	}
	fmt.Printf("\n%d/%d passed\n", passed, len(questions))
	if passed != len(questions) {
		os.Exit(1)
	}
}

func check(q question, resp askResponse) (bool, string) {
	if resp.Grounded != q.ExpectGrounded {
		return false, fmt.Sprintf("grounded=%v, want %v (answer: %.80q)", resp.Grounded, q.ExpectGrounded, resp.Answer)
	}
	if !q.ExpectGrounded {
		return true, ""
	}
	foundDoc := false
	for _, c := range resp.Citations {
		if c.DocumentTitle == q.ExpectDoc {
			foundDoc = true
		}
	}
	if !foundDoc {
		return false, fmt.Sprintf("no citation from %q (citations: %+v)", q.ExpectDoc, resp.Citations)
	}
	if len(q.KeywordsAny) > 0 {
		lower := strings.ToLower(resp.Answer)
		found := false
		for _, kw := range q.KeywordsAny {
			if strings.Contains(lower, strings.ToLower(kw)) {
				found = true
			}
		}
		if !found {
			return false, fmt.Sprintf("answer mentions none of %v: %.120q", q.KeywordsAny, resp.Answer)
		}
	}
	return true, ""
}

func postJSON(client *http.Client, url string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "eval: "+format+"\n", args...)
	os.Exit(2)
}
