# doclens

**Answers with receipts.**

doclens is a hosted ask-your-documents service: give it documents, ask
questions, and get answers generated *only* from those documents — every
answer citing the exact passages it used. When the documents don't cover
the question, doclens says so instead of guessing.

Built as a portfolio piece exploring the engineering that makes RAG
trustworthy: chunking, embeddings, vector search, grounded generation,
and — the part most demos skip — an eval set that measures whether the
answers are actually right.

**Live demo: [doclens.eveningstack.com](https://doclens.eveningstack.com)** —
seeded with the READMEs of the four projects below; ask them anything.

**Using it:** the [usage & integration guide](docs/USAGE.md) — quickstart, full API reference, and JS/Python integration examples.

## The demo moment

Ingest the READMEs of four projects, then ask:

> **"How does Settle stop the same payment being applied twice?"**

doclens retrieves the relevant chunks from Settle's README and answers
with citations to them — then ask *"What is the best recipe for banana
bread?"* and it refuses: **not covered**. No hallucinated recipe.

**Watch it** — a cold LLM answers the same question wrong with total confidence; doclens answers from the documents, then ingests a brand-new price list and answers questions about it seconds later:

https://github.com/user-attachments/assets/8612e0ec-efcf-460b-8158-7193b93974ab

## How it works

```
document ──▶ sentence-aware chunks (~500 tokens, ~60 overlap)
         ──▶ embeddings (Gemini, RETRIEVAL_DOCUMENT)
         ──▶ PostgreSQL + pgvector (HNSW, cosine)

question ──▶ embedding (RETRIEVAL_QUERY)
         ──▶ top-k chunks by cosine similarity
         ──▶ similarity floor ── below it: "not covered", model never called
         ──▶ grounded prompt: answer ONLY from these sources, cite [n]
         ──▶ model may still answer NOT_COVERED ── second refusal layer
         ──▶ citations parsed ([1] and [1, 5] forms) back to passages
         ──▶ every ask logged: question, retrieved ids + scores,
             answer, cited ids, grounded, latency
```

## Engineering decisions worth discussing

- **Two-layer refusal.** A similarity floor stops weak retrieval before
  it reaches the model; the model itself can still decline when the
  retrieved passages don't actually answer. Either layer alone leaks —
  a plausible-but-irrelevant chunk can score above any floor, and a
  model asked nicely will sometimes answer anyway. Together they held
  on every off-topic probe in the eval.
- **Citations are parsed, not trusted.** The model writes `[1]` or
  `[1, 5]`; the server maps those numbers back to chunk ids and returns
  structured citations (document, chunk, excerpt, score). An answer
  whose citations don't resolve is visible in the ask log.
- **Sentence-aware chunking.** Chunks fill greedily by whole sentences
  up to ~500 estimated tokens with ~60 tokens of overlap, so a fact
  split across a boundary survives in at least one chunk. Oversized
  single sentences are hard-split by words.
- **Task-typed embeddings.** Documents embed as `RETRIEVAL_DOCUMENT`,
 questions as `RETRIEVAL_QUERY` — asymmetric retrieval is what the
  embedding model was trained for, and it measurably helps ranking.
- **Re-ingest replaces, atomically.** Posting a document with an
  existing title swaps its chunks in one transaction — no stale chunks
  from the old version polluting retrieval.
- **Interfaces at every boundary.** Embedder, generator, and store each
  sit behind a small interface with a deterministic fake, so the whole
  pipeline is testable offline. The fakes prove plumbing; the eval
  (below) proves quality against the real models.

## The eval

`cmd/eval` ingests the READMEs of my other projects
([settle](https://github.com/TanSayHuan1999/settle),
[slotwise](https://github.com/TanSayHuan1999/slotwise),
[relayhook](https://github.com/TanSayHuan1999/relayhook),
[pg-lens-mcp](https://github.com/TanSayHuan1999/pg-lens-mcp)) and asks
10 questions: 8 grounded ones spanning all four projects, plus 2
off-topic traps. A grounded answer passes only if it cites the expected
document and mentions an expected keyword; a trap passes only if it
comes back not covered.

**Latest run (real Gemini embeddings + generation): 10/10.**

The run history is the honest part: the first run scored 6/10, exposing
a citation parser that missed the combined `[1, 5]` form and a free-tier
rate limit that the eval now paces around. Both are documented in
`STAGE2-NOTES.md`.

## API

| Endpoint | Description |
|---|---|
| `GET /` | Web UI — documents, ask box, answers with source cards |
| `GET /healthz` | `{"ok":true}` |
| `POST /documents` | Ingest `{title, content}` JSON, a form post, or a multipart file upload (10 MB max). Same title replaces. |
| `GET /documents` | List documents with chunk counts |
| `DELETE /documents/{id}` | Delete a document and its chunks |
| `POST /ask` | `{question}` → `{answer, grounded, reason, citations[], retrieved}` |

## Run it locally

Needs Go 1.23+ and a Postgres with the
[pgvector](https://github.com/pgvector/pgvector) extension (the
`pgvector/pgvector:pg16` Docker image is the easy route). Migrations
apply automatically at startup.

```bash
export DATABASE_URL=postgres://user:pass@localhost:5432/doclens?sslmode=disable
export GEMINI_API_KEY=...        # embeddings + generation
go run ./cmd/doclens             # http://localhost:8083
```

No API key handy? `EMBEDDER=fake GENERATOR=fake STORE_BACKEND=memory`
runs the full pipeline offline with deterministic fakes — useful for
trying the UI and the API shape, meaningless for answer quality.

| Env | Default | Meaning |
|---|---|---|
| `PORT` | `8083` | Listen port |
| `DATABASE_URL` | — | Postgres DSN (postgres backend) |
| `STORE_BACKEND` | `postgres` | `postgres` or `memory` |
| `EMBEDDER` | gemini if key set, else fake | `gemini` or `fake` |
| `GENERATOR` | follows `EMBEDDER` | `gemini` or `fake` |
| `GENERATOR_MODEL` | `gemini-flash-lite-latest` | Generation model |
| `ASK_TOP_K` | `5` | Chunks retrieved per question |
| `ASK_MIN_SCORE` | `0.5` | Similarity floor for the refusal layer |

## Tests

```bash
go test ./...                          # unit + handler tests (offline, fakes)
go test -tags=integration ./internal/store/   # + Postgres/pgvector round-trip (needs TEST_DATABASE_URL)
go run ./cmd/eval -base http://localhost:8083 # the 10-question eval against a live server
```

## Deliberately out of scope (v1)

PDF/DOCX parsing (paste or upload text/markdown), user accounts,
conversation memory, streaming, reranking, hybrid keyword+vector
search. The interesting v2 work is eval-driven: a larger, adversarial
question set to calibrate the similarity floor, and generation retry
with backoff for provider rate limits.

## Stack

Go (stdlib `net/http`) · pgx · PostgreSQL 16 + pgvector (HNSW) ·
Gemini embeddings + Flash-tier generation · server-rendered UI
(`html/template`, no JS framework)

MIT licensed.
