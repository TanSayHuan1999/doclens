package httpapi

import (
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/TanSayHuan1999/doclens/internal/store"
)

// The UI is one server-rendered page, in the same house style as the
// other shelf apps (dark slate + teal, no JS framework): documents on
// the left, ask on the right, answers with their source passages shown
// as cards — the receipts are the interface.

type pageData struct {
	Documents []store.Document
	Question  string
	Result    *askResponse
	Notice    string
	Error     string
}

var pageTmpl = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>doclens — Answers with receipts</title>
<style>
  :root { color-scheme: dark; }
  * { box-sizing: border-box; }
  body { margin: 0; font-family: system-ui, -apple-system, "Segoe UI", sans-serif;
         background: #0b1220; color: #e2e8f0; }
  header { padding: 28px 24px 8px; max-width: 1100px; margin: 0 auto; }
  h1 { margin: 0; font-size: 28px; letter-spacing: -0.5px; }
  h1 .accent { color: #2dd4bf; }
  .tagline { color: #94a3b8; margin: 6px 0 0; }
  main { display: grid; grid-template-columns: 380px 1fr; gap: 20px;
         max-width: 1100px; margin: 0 auto; padding: 20px 24px 40px; }
  @media (max-width: 800px) { main { grid-template-columns: 1fr; } }
  section { background: #111c30; border: 1px solid #1e293b; border-radius: 12px; padding: 18px; }
  h2 { margin: 0 0 12px; font-size: 16px; color: #f1f5f9; }
  label { display: block; font-size: 13px; color: #94a3b8; margin: 10px 0 4px; }
  input[type=text], textarea { width: 100%; background: #0b1220; color: #e2e8f0;
    border: 1px solid #334155; border-radius: 8px; padding: 9px 10px; font: inherit; }
  textarea { min-height: 110px; resize: vertical; }
  button { background: #2dd4bf; color: #04211c; border: 0; border-radius: 8px;
    padding: 9px 16px; font-weight: 600; cursor: pointer; margin-top: 12px; }
  button.secondary { background: transparent; color: #f87171; border: 1px solid #7f1d1d;
    padding: 3px 10px; margin: 0; font-size: 12px; }
  .doc { border-top: 1px solid #1e293b; padding: 10px 0; }
  .doc:first-of-type { border-top: 0; }
  .doc .title { font-weight: 600; }
  .doc .meta { color: #94a3b8; font-size: 12px; }
  .doc form { display: inline; float: right; }
  .notice { background: #134e4a; border: 1px solid #2dd4bf; color: #ccfbf1;
    padding: 10px 14px; border-radius: 8px; max-width: 1100px; margin: 12px auto 0; width: calc(100% - 48px); }
  .error { background: #450a0a; border: 1px solid #f87171; color: #fecaca;
    padding: 10px 14px; border-radius: 8px; max-width: 1100px; margin: 12px auto 0; width: calc(100% - 48px); }
  .answer { background: #0b1220; border: 1px solid #334155; border-radius: 10px; padding: 14px; line-height: 1.55; }
  .notcovered { border-color: #92400e; color: #fde68a; }
  .sources { margin-top: 14px; display: grid; gap: 10px; }
  .source { background: #0b1220; border-left: 3px solid #2dd4bf; border-radius: 6px; padding: 10px 12px; }
  .source .smeta { color: #94a3b8; font-size: 12px; margin-bottom: 4px; }
  .source .stext { color: #cbd5e1; font-size: 14px; line-height: 1.5; }
  .empty { color: #64748b; font-size: 14px; }
</style>
</head>
<body>
<header>
  <h1>doc<span class="accent">lens</span></h1>
  <p class="tagline">Answers with receipts — ask your documents, get answers that cite their sources.</p>
</header>
{{if .Notice}}<div class="notice">{{.Notice}}</div>{{end}}
{{if .Error}}<div class="error">{{.Error}}</div>{{end}}
<main>
  <section>
    <h2>Documents</h2>
    {{range .Documents}}
    <div class="doc">
      <form method="post" action="/ui/documents/delete">
        <input type="hidden" name="id" value="{{.ID}}">
        <button class="secondary" type="submit">Delete</button>
      </form>
      <div class="title">{{.Title}}</div>
      <div class="meta">{{.ChunkCount}} chunk{{if ne .ChunkCount 1}}s{{end}} · {{.SourceType}}</div>
    </div>
    {{else}}
    <p class="empty">No documents yet. Add one below — a README is a great first document.</p>
    {{end}}
    <h2 style="margin-top:22px">Add a document</h2>
    <form method="post" action="/ui/documents" enctype="multipart/form-data">
      <label for="title">Title</label>
      <input type="text" id="title" name="title" placeholder="e.g. Settle README">
      <label for="content">Paste text</label>
      <textarea id="content" name="content" placeholder="Paste document text here…"></textarea>
      <label for="file">…or upload a .md / .txt file</label>
      <input type="file" id="file" name="file" accept=".md,.txt,text/plain,text/markdown">
      <button type="submit">Ingest document</button>
    </form>
  </section>
  <section>
    <h2>Ask</h2>
    <form method="post" action="/ui/ask">
      <input type="text" name="question" placeholder="What do the documents say about…?" value="{{.Question}}">
      <button type="submit">Ask</button>
    </form>
    {{if .Result}}
      {{if .Result.Grounded}}
      <div class="answer" style="margin-top:16px">{{.Result.Answer}}</div>
      {{if .Result.Citations}}
      <div class="sources">
        {{range $c := .Result.Citations}}
        <div class="source">
          <div class="smeta">[{{$c.Index}}] {{$c.DocumentTitle}} · chunk {{$c.Ordinal}} · similarity {{printf "%.2f" $c.Score}}</div>
          <div class="stext">{{$c.Excerpt}}</div>
        </div>
        {{end}}
      </div>
      {{end}}
      {{else}}
      <div class="answer notcovered" style="margin-top:16px">The documents don't cover that. doclens won't guess — try asking about something the documents actually discuss.</div>
      {{end}}
    {{end}}
  </section>
</main>
</body>
</html>`))

func (s *Server) renderPage(w http.ResponseWriter, r *http.Request, data pageData) {
	if collectionID, err := s.Store.DefaultCollectionID(r.Context()); err == nil {
		if docs, derr := s.Store.ListDocuments(r.Context(), collectionID); derr == nil {
			data.Documents = docs
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pageTmpl.Execute(w, data); err != nil {
		log.Printf("ui: rendering page: %v", err)
	}
}

func (s *Server) handleUI(w http.ResponseWriter, r *http.Request) {
	data := pageData{Notice: r.URL.Query().Get("msg"), Error: r.URL.Query().Get("err")}
	s.renderPage(w, r, data)
}

func (s *Server) handleUIAsk(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/?err="+url.QueryEscape("bad form"), http.StatusSeeOther)
		return
	}
	question := strings.TrimSpace(r.FormValue("question"))
	data := pageData{Question: question}
	if question == "" {
		data.Error = "Type a question first."
		s.renderPage(w, r, data)
		return
	}
	resp, err := s.ask(r.Context(), question)
	if err != nil {
		data.Error = "Asking failed — the AI provider may be rate-limiting. Give it a few seconds and try again."
		s.renderPage(w, r, data)
		return
	}
	data.Result = &resp
	s.renderPage(w, r, data)
}

func (s *Server) handleUIDocument(w http.ResponseWriter, r *http.Request) {
	title, content, sourceType, err := readIngestInput(r)
	if err != nil || strings.TrimSpace(title) == "" {
		http.Redirect(w, r, "/?err="+url.QueryEscape("a title and some content (or a file) are required"), http.StatusSeeOther)
		return
	}
	if _, err := s.ingest(r.Context(), title, content, sourceType); err != nil {
		msg := "Ingest failed."
		if err == ErrNoChunks {
			msg = "That content produced no chunks — was it empty?"
		}
		http.Redirect(w, r, "/?err="+url.QueryEscape(msg), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/?msg="+url.QueryEscape("Ingested \""+title+"\""), http.StatusSeeOther)
}

func (s *Server) handleUIDelete(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/?err="+url.QueryEscape("bad form"), http.StatusSeeOther)
		return
	}
	id, err := strconv.ParseInt(r.FormValue("id"), 10, 64)
	if err != nil {
		http.Redirect(w, r, "/?err="+url.QueryEscape("invalid document id"), http.StatusSeeOther)
		return
	}
	if _, err := s.Store.DeleteDocument(r.Context(), id); err != nil {
		http.Redirect(w, r, "/?err="+url.QueryEscape("delete failed"), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/?msg="+url.QueryEscape("Document deleted"), http.StatusSeeOther)
}
