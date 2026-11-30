// Package httpapi exposes doclens over HTTP: document ingest, listing and
// deletion, plus a health check. The ask endpoint arrives in stage 2.
package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/TanSayHuan1999/doclens/internal/chunk"
	"github.com/TanSayHuan1999/doclens/internal/embed"
	"github.com/TanSayHuan1999/doclens/internal/gen"
	"github.com/TanSayHuan1999/doclens/internal/store"
)

// Server wires the store, embedder and generator into HTTP handlers.
type Server struct {
	Store     store.Store
	Embedder  embed.Embedder
	Generator gen.Generator
	TopK      int     // chunks to retrieve per ask; <=0 means DefaultTopK
	MinScore  float64 // similarity floor; 0 means DefaultMinScore
}

// Routes returns the HTTP handler for the whole API.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("POST /documents", s.handleIngest)
	mux.HandleFunc("GET /documents", s.handleList)
	mux.HandleFunc("DELETE /documents/{id}", s.handleDelete)
	mux.HandleFunc("POST /ask", s.handleAsk)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type ingestRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

// handleIngest accepts either a JSON body {title, content} or a multipart
// form with a "file" upload and a "title" field. Ingest is synchronous:
// chunk, embed, store — then respond with the stored document.
func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	title, content, sourceType, err := readIngestInput(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(title) == "" {
		writeError(w, http.StatusBadRequest, "title is required")
		return
	}
	pieces := chunk.Split(content, chunk.DefaultMaxTokens, chunk.DefaultOverlapTokens)
	if len(pieces) == 0 {
		writeError(w, http.StatusBadRequest, "content produced no chunks (empty document?)")
		return
	}
	texts := make([]string, len(pieces))
	for i, p := range pieces {
		texts[i] = p.Text
	}
	vecs, err := s.Embedder.Embed(r.Context(), texts, embed.TaskDocument)
	if err != nil {
		log.Printf("ingest %q: embedding failed: %v", title, err)
		writeError(w, http.StatusBadGateway, "embedding failed")
		return
	}
	inserts := make([]store.ChunkInsert, len(pieces))
	for i, p := range pieces {
		inserts[i] = store.ChunkInsert{
			Ordinal:   p.Ordinal,
			Text:      p.Text,
			EstTokens: p.EstTokens,
			Embedding: vecs[i],
		}
	}
	collectionID, err := s.Store.DefaultCollectionID(r.Context())
	if err != nil {
		log.Printf("ingest %q: %v", title, err)
		writeError(w, http.StatusInternalServerError, "store unavailable")
		return
	}
	doc, err := s.Store.UpsertDocument(r.Context(), collectionID, title, sourceType, content, inserts)
	if err != nil {
		log.Printf("ingest %q: storing failed: %v", title, err)
		writeError(w, http.StatusInternalServerError, "storing document failed")
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) handleList(w http.ResponseWriter, r *http.Request) {
	collectionID, err := s.Store.DefaultCollectionID(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "store unavailable")
		return
	}
	docs, err := s.Store.ListDocuments(r.Context(), collectionID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "listing documents failed")
		return
	}
	if docs == nil {
		docs = []store.Document{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs})
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid document id")
		return
	}
	deleted, err := s.Store.DeleteDocument(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "deleting document failed")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// readIngestInput normalises the two accepted request shapes.
func readIngestInput(r *http.Request) (title, content, sourceType string, err error) {
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "multipart/form-data"):
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			return "", "", "", errors.New("parsing form: " + err.Error())
		}
		title = r.FormValue("title")
		file, header, ferr := r.FormFile("file")
		if ferr != nil {
			return "", "", "", errors.New("multipart form needs a 'file' upload")
		}
		defer file.Close()
		raw, ferr := io.ReadAll(io.LimitReader(file, 10<<20))
		if ferr != nil {
			return "", "", "", errors.New("reading upload: " + ferr.Error())
		}
		if title == "" {
			title = header.Filename
		}
		return title, string(raw), "file", nil
	case strings.HasPrefix(ct, "application/json"):
		var req ingestRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 10<<20)).Decode(&req); err != nil {
			return "", "", "", errors.New("decoding JSON body: " + err.Error())
		}
		return req.Title, req.Content, "paste", nil
	default:
		return "", "", "", errors.New("send JSON {title, content} or a multipart form with a file")
	}
}

// decodeJSON decodes a size-limited JSON request body.
func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 10<<20)).Decode(v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
