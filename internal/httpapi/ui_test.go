package httpapi

import (
	"bytes"
	"mime/multipart"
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

// The real browser form is multipart (it carries a file input), with
// an empty file part when the user pastes instead of uploading. This
// is the exact shape the browser sends — the urlencoded test above
// never exercised it, which is how the paste path broke unnoticed.
func TestUIDocumentMultipartPasteIngest(t *testing.T) {
	srv, ms := newTestServer()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("title", "Pasted Doc"); err != nil {
		t.Fatal(err)
	}
	if err := mw.WriteField("content", "Pasted through the real form. It has two sentences."); err != nil {
		t.Fatal(err)
	}
	fw, err := mw.CreateFormFile("file", "")
	if err != nil {
		t.Fatal(err)
	}
	_ = fw // empty file part, as a browser sends when no file is chosen
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/ui/documents", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /ui/documents (multipart paste) status = %d, want 303; body %.200s", rec.Code, rec.Body.String())
	}
	docs, _ := ms.ListDocuments(req.Context(), 1)
	if len(docs) != 1 || docs[0].Title != "Pasted Doc" {
		t.Fatalf("expected the pasted document, got %+v", docs)
	}
}

func TestUIDocumentMultipartFileIngest(t *testing.T) {
	srv, ms := newTestServer()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", "notes.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("Uploaded file content. With a second sentence.")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/ui/documents", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /ui/documents (multipart file) status = %d, want 303", rec.Code)
	}
	docs, _ := ms.ListDocuments(req.Context(), 1)
	if len(docs) != 1 || docs[0].Title != "notes.md" {
		t.Fatalf("expected the uploaded document titled by filename, got %+v", docs)
	}
}
