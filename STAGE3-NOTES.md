# Stage 3 notes — UI, README, GitHub, CI (built 30 Nov 2026)

## Done
- **Shared cores:** ingest and ask logic extracted from the JSON handlers
  into `Server.ingest` / `Server.ask` with sentinel error stages
  (ErrNoChunks / ErrEmbedFailed / ErrGenerateFailed), so the JSON API
  and the HTML UI share one implementation. Citations gained an `index`
  field (the [n] in the answer text) so the UI labels source cards with
  the same numbers the answer cites.
- **Web UI** (`GET /`, form posts, no JS): dark slate + teal in the
  shelf's house style. Documents panel (list with chunk counts, delete,
  ingest by paste or .md/.txt upload), ask box, grounded answers with
  source cards (document, chunk, similarity, excerpt), and an honest
  not-covered panel. Visually verified with a headless-Chrome screenshot
  before calling it done.
- **Postgres integration test** (`-tags=integration`): applies both
  migrations against a real pgvector database, round-trips upsert →
  search (identical vector ranks first at ~1.0) → ask log → atomic
  replace → delete.
- **Showcase README**: the demo moment, pipeline diagram, the design
  decisions (two-layer refusal, parsed citations, sentence-aware
  chunking, task-typed embeddings, atomic re-ingest, interface fakes),
  the eval with its honest run history, API table, run/config docs.
- **GitHub**: https://github.com/TanSayHuan1999/doclens — public, main,
  MIT, description + topics (rag, pgvector, postgresql, golang, llm,
  embeddings, question-answering).
- **CI green on run #1** (44s): vet, unit tests, and the integration
  test against a `pgvector/pgvector:pg16` service container — so the
  Postgres store is now exercised end to end on every push. Workflow
  file added via the web UI (token lacks workflow scope, as before).

## Next (stage 4)
Deploy as the 4th tenant on vps-1: cloud-init v7, doclens on
127.0.0.1:8083 behind doclens.eveningstack.com. Two things needed from
Say Huan at deploy time: (1) one new A record in Porkbun, added by him;
(2) a secure hand-off of the real Gemini API key for the VPS environment
(the connector surrogate is machine-bound and useless there). Then seed
the live demo with the four project READMEs, record the edited demo
video, and embed it in the README after his review.
