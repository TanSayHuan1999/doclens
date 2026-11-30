# doclens

**Answers with receipts.**

A hosted ask-your-documents service. Feed it documents; ask questions in
plain language; get answers generated *only* from your documents, with the
source passages cited. Ask something the documents don't cover and it says
so instead of guessing.

> Status: stage 2 of 4 (ingest + ask working, real-Gemini eval 10/10).
> The full showcase README lands with stage 3 — see `STAGE1-NOTES.md`
> and `STAGE2-NOTES.md` meanwhile.

## How it works

1. **Ingest** — a document is split into overlapping, sentence-aware chunks
   (~500 estimated tokens, ~60 overlap). Each chunk is embedded and stored
   in PostgreSQL with pgvector.
2. **Ask** *(stage 2)* — the question is embedded, the most similar chunks
   are retrieved, and the LLM answers using only those chunks, citing them.
   A similarity floor turns weak retrieval into an honest "not covered"
   instead of a hallucination.

## Stack

- Go (stdlib `net/http`) + pgx
- PostgreSQL 16 + pgvector (HNSW index, cosine distance)
- Gemini API — embeddings (`gemini-embedding-001`, 768 dims) and, from
  stage 2, Flash-tier generation; both behind interfaces so tests run on
  deterministic fakes
- Server-rendered UI *(stage 3)* — no JS framework

## Run it locally

```sh
# Offline smoke (in-memory store, fake embedder):
STORE_BACKEND=memory EMBEDDER=fake PORT=8083 go run ./cmd/doclens

# Real thing (needs Postgres with pgvector, and a Gemini key):
DATABASE_URL=postgres://... GEMINI_API_KEY=... go run ./cmd/doclens
```

```sh
curl localhost:8083/healthz
curl -X POST localhost:8083/documents -H 'Content-Type: application/json' \
  -d '{"title":"Notes","content":"...document text..."}'
curl localhost:8083/documents
```

## Tests

```sh
go test ./...
```
