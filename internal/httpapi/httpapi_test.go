package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/TanSayHuan1999/doclens/internal/embed"
	"github.com/TanSayHuan1999/doclens/internal/gen"
	"github.com/TanSayHuan1999/doclens/internal/store"
)

func newTestServer() (*Server, *store.MemoryStore) {
	ms := store.NewMemoryStore()
	return &Server{Store: ms, Embedder: embed.FakeEmbedder{}, Generator: gen.FakeGenerator{}}, ms
}

func post(t *testing.T, srv *Server, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/documents", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	return rec
}

func TestIngestListDelete(t *testing.T) {
	srv, ms := newTestServer()
	body := `{"title":"Settle README","content":"Settle moves money without losing it. Every payment writes a balanced pair of entries. Idempotency keys make retries safe."}`
	rec := post(t, srv, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ingest status = %d, body %s", rec.Code, rec.Body.String())
	}
	var doc store.Document
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.ChunkCount != 1 {
		t.Fatalf("expected 1 chunk, got %d", doc.ChunkCount)
	}
	if chunks := ms.ChunksOf(doc.ID); len(chunks) != 1 || len(chunks[0].Embedding) != embed.Dimension {
		t.Fatalf("stored chunks wrong: %d chunks", len(chunks))
	}

	// List shows it.
	req := httptest.NewRequest(http.MethodGet, "/documents", nil)
	rec = httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Settle README") {
		t.Fatalf("list failed: %d %s", rec.Code, rec.Body.String())
	}

	// Re-ingest with the same title replaces, does not duplicate.
	rec = post(t, srv, `{"title":"Settle README","content":"Replacement text. Short and new."}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("re-ingest status = %d", rec.Code)
	}
	var replaced store.Document
	if err := json.Unmarshal(rec.Body.Bytes(), &replaced); err != nil {
		t.Fatal(err)
	}
	doc = replaced // replacement carries a fresh id
	docs, _ := ms.ListDocuments(context.Background(), 1)
	if len(docs) != 1 {
		t.Fatalf("expected 1 document after replace, got %d", len(docs))
	}

	// Delete removes it; a second delete is a 404.
	req = httptest.NewRequest(http.MethodDelete, "/documents/"+itoa(doc.ID), nil)
	rec = httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d", rec.Code)
	}
	req = httptest.NewRequest(http.MethodDelete, "/documents/"+itoa(doc.ID), nil)
	rec = httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("second delete status = %d, want 404", rec.Code)
	}
}

func TestIngestRejectsEmpty(t *testing.T) {
	srv, _ := newTestServer()
	rec := post(t, srv, `{"title":"Blank","content":"   "}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	rec = post(t, srv, `{"content":"some text here."}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing title: status = %d, want 400", rec.Code)
	}
}

func TestHealth(t *testing.T) {
	srv, _ := newTestServer()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", rec.Code)
	}
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
