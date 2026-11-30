package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const settleText = "Settle moves money without losing it. Every payment writes a balanced pair of entries. Idempotency keys make retries safe."

func ask(t *testing.T, srv *Server, question string) (*httptest.ResponseRecorder, askResponse) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"question": question})
	req := httptest.NewRequest(http.MethodPost, "/ask", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	var resp askResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decoding ask response: %v", err)
		}
	}
	return rec, resp
}

func TestAskGroundedWithCitation(t *testing.T) {
	srv, ms := newTestServer()
	if rec := post(t, srv, `{"title":"Settle","content":"`+settleText+`"}`); rec.Code != http.StatusCreated {
		t.Fatalf("ingest failed: %d", rec.Code)
	}
	// Asking the chunk's exact text makes the fake embedder produce the
	// identical vector — a guaranteed top score of 1.0.
	rec, resp := ask(t, srv, settleText)
	if rec.Code != http.StatusOK {
		t.Fatalf("ask status = %d, body %s", rec.Code, rec.Body.String())
	}
	if !resp.Grounded {
		t.Fatalf("expected grounded answer, got %+v", resp)
	}
	if resp.Answer == "" {
		t.Fatal("expected a non-empty answer")
	}
	if len(resp.Citations) != 1 {
		t.Fatalf("expected 1 citation, got %d", len(resp.Citations))
	}
	if resp.Citations[0].DocumentTitle != "Settle" {
		t.Fatalf("citation from wrong document: %q", resp.Citations[0].DocumentTitle)
	}
	if resp.Citations[0].Score < 0.99 {
		t.Fatalf("expected near-1.0 score for identical text, got %v", resp.Citations[0].Score)
	}
	// The ask was logged.
	asks := ms.Asks()
	if len(asks) != 1 || !asks[0].Grounded {
		t.Fatalf("expected 1 grounded ask in the log, got %+v", asks)
	}
}

func TestAskBelowFloorIsNotCovered(t *testing.T) {
	srv, ms := newTestServer()
	if rec := post(t, srv, `{"title":"Settle","content":"`+settleText+`"}`); rec.Code != http.StatusCreated {
		t.Fatalf("ingest failed: %d", rec.Code)
	}
	// A totally unrelated question: hash-based fake vectors are
	// near-orthogonal, so retrieval lands far below the 0.5 floor.
	_, resp := ask(t, srv, "What is the best recipe for banana bread with walnuts?")
	if resp.Grounded {
		t.Fatalf("expected not covered, got grounded answer %q", resp.Answer)
	}
	if resp.Reason != "not_covered" {
		t.Fatalf("expected reason not_covered, got %q", resp.Reason)
	}
	if resp.Answer != "" || len(resp.Citations) != 0 {
		t.Fatalf("not-covered response must carry no answer/citations: %+v", resp)
	}
	if asks := ms.Asks(); len(asks) != 1 || asks[0].Grounded {
		t.Fatalf("expected 1 ungrounded ask in the log, got %+v", asks)
	}
}

func TestAskEmptyStoreIsNotCovered(t *testing.T) {
	srv, _ := newTestServer()
	_, resp := ask(t, srv, "Anything at all?")
	if resp.Grounded || resp.Reason != "not_covered" || resp.Retrieved != 0 {
		t.Fatalf("expected clean not_covered from empty store, got %+v", resp)
	}
}

func TestAskRejectsEmptyQuestion(t *testing.T) {
	srv, _ := newTestServer()
	rec, _ := ask(t, srv, "   ")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}
