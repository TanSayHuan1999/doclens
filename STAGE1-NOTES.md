# Stage 1 notes — ingest core (built 30 Nov 2026)

## Done
- Repo skeleton: Go module `github.com/TanSayHuan1999/doclens`, packages
  `config`, `chunk`, `embed`, `store`, `httpapi`, `migrations`, `cmd/doclens`.
- Schema (`migrations/001_init.sql`): collections / documents / chunks with
  `vector(768)` + HNSW cosine index; applied at startup; `default` collection
  seeded. Re-ingest replaces a same-titled document atomically (one tx).
- Chunker: sentence-aware greedy fill, ~500 est. tokens, ~60 overlap seeded
  from trailing whole sentences; oversized single sentences hard-split by
  words. Token estimate is runes/4 — sizing only, never billing.
- Embedder interface with two implementations:
  - Gemini (`gemini-embedding-001`, `outputDimensionality: 768`,
    `RETRIEVAL_DOCUMENT` task type; per-text calls, concurrency 4).
  - Fake: deterministic SHA-256-derived unit vectors for tests/smoke.
    Proves plumbing only — similar texts do NOT get similar vectors.
- Store interface with Postgres (pgx; vectors passed as text literals with
  `::vector` casts — no pgvector Go dependency) and in-memory
  implementations with identical semantics.
- HTTP: `GET /healthz`, `POST /documents` (JSON `{title, content}` or
  multipart file upload), `GET /documents`, `DELETE /documents/{id}`.

## Verified
- `go vet` clean; tests green: chunk (5), httpapi (3: ingest/list/delete
  incl. replace-on-re-ingest, empty-content and missing-title rejection,
  health).
- Fake smoke (memory store): healthz / ingest / list all correct.
- Real-embed smoke: server launched via
  `~/workspace/doclens-local/run_with_gemini.py` (connector surrogate in
  `GEMINI_API_KEY`, swapped for the real key on egress — the key itself
  never lands on this machine). A 6-paragraph Settle text ingested as
  2 chunks against the live Gemini API; the 768-dimension check inside
  `Embed` passed.

## Environment limits found
- The VM's throwaway PostgreSQL 16 (Ubuntu debs under `~/pg16`) has no
  pgvector package, so the Postgres store is exercised in CI (stage 3,
  pgvector service container) and on the server (stage 4), not locally.
  Local runs use the memory store.
- The VPS will need the real Gemini key in its own environment at deploy
  time (stage 4) — the connector surrogate is machine-bound. That hand-off
  needs a secure route agreed with Say Huan when we get there; the key is
  free-tier and scoped to the Evening Stack account.

## Next (stage 2)
`POST /ask`: question embedding (`RETRIEVAL_QUERY`), top-k similarity
search, grounded prompt with chunk citations, similarity floor →
"not covered" response, ask log, and the 10-question eval set over the
seeded portfolio docs.
