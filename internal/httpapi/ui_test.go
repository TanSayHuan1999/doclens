package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestUIPageRenders(t *testing.T) {
	srv, _ := newTestServer()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"doclens", "Answers with receipts", "Add a document", "Ask"} {
		if !strings.Contains(body, want) {
			t.Fatalf("page missing %q", want)
		}
	}
}

func TestUIAskFlow(t *testing.T) {
	srv, _ := newTestServer()
	if rec := post(t, srv, `{"title":"Settle","content":"`+settleText+`"}`); rec.Code != http.StatusCreated {
		t.Fatalf("ingest failed: %d", rec.Code)
	}
	form := url.Values{"question": {settleText}}
	req := httptest.NewRequest(http.MethodPost, "/ui/ask", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /ui/ask status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "fake answer") {
		t.Fatalf("UI ask did not render the answer: %.200s", body)
	}
	if !strings.Contains(body, "[1]") || !strings.Contains(body, "Settle") {
		t.Fatalf("UI ask did not render the source card: %.300s", body)
	}
}

func TestUIDocumentFormIngest(t *testing.T) {
	srv, ms := newTestServer()
	form := url.Values{"title": {"Form Doc"}, "content": {"Added through the UI form. It has two sentences."}}
	req := httptest.NewRequest(http.MethodPost, "/ui/documents", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /ui/documents status = %d, want 303", rec.Code)
	}
	docs, _ := ms.ListDocuments(req.Context(), 1)
	if len(docs) != 1 || docs[0].Title != "Form Doc" {
		t.Fatalf("expected the form-ingested document, got %+v", docs)
	}
}
