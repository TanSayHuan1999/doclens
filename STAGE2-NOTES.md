# Stage 2 notes — ask, with citations (built 30 Nov 2026)

## Done
- `POST /ask` {question} → {answer, grounded, reason, citations, retrieved}:
  embed the question (`RETRIEVAL_QUERY`), retrieve top-k (default 5),
  then answer from those chunks only.
- **Two-layer "not covered" defence:**
  1. Similarity floor (default 0.5, `ASK_MIN_SCORE`): weak retrieval
     never reaches the model.
  2. The grounded prompt instructs the model to reply `NOT_COVERED`
     when the sources are insufficient — which catches questions whose
     retrieval scores pass the floor but whose content doesn't answer
     (observed live: the football question retrieves at ≥0.5, the model
     refuses). Either layer produces the same clean not-covered response.
- Grounded prompt: numbered sources with document titles, cite-as-[n]
  instruction, temperature 0.2. Citations parsed back to chunks —
  including the combined form `[1, 5]` the model actually produces
  (the first eval run exposed this; parser + unit tests fixed).
- Generator behind an interface (`internal/gen`): Gemini
  (`gemini-flash-lite-latest`, `GENERATOR_MODEL` to override) + a
  deterministic fake for tests.
- Ask log: migration `002_ask_log.sql` (question, retrieved ids+scores,
  answer, cited ids, grounded, latency) written for every ask on both
  store implementations; logging failure is non-fatal by design.
- Eval harness (`cmd/eval` + `eval/questions.json` + corpus snapshots of
  the four project READMEs): ingests the corpus, asks 10 questions
  (8 grounded across all four projects, 2 off-topic), checks grounded
  flag, expected citation document, and answer keywords.

## Verified
- Unit/integration tests green: chunk (5), httpapi ask paths (grounded
  with citation at score 1.0, below-floor refusal, empty-store refusal,
  empty-question 400), citation parser (5 cases).
- **Real-Gemini eval: 10/10** (live embeddings + live generation, memory
  store). Run history, honestly: 6/10 → parser fix for `[1, 5]` combined
  citations + one keyword set widened for a correct paraphrase → 8/10 →
  the last two failures were Gemini **free-tier 429 rate limits** under
  the eval's burst, not answer errors. The eval now paces itself and
  retries once on error; the server correctly surfaces provider failure
  as 502 rather than fabricating an answer.
- Sample live answer (relayhook signing): "Relayhook signs its webhook
  payloads with `sha256=<hex HMAC-SHA256 of the payload>`, keyed with
  the server's signing secret [1, 2]." — correct, cited, grounded.

## Known limits
- The 0.5 floor is a starting guess, not calibrated science: the eval
  corpus is small and friendly. A larger, adversarial set (questions
  *nearly* covered by the docs) is the way to tune it — noted for v2.
- Free-tier rate limits (429) will bite under real bursts; the server
  has no retry/backoff on generation yet. Demo scale accepts this;
  a production version would queue or back off.

## Next (stage 3)
Server-rendered UI (documents + ask on one page, sources highlighted),
full showcase README, GitHub repo + CI with a pgvector service container
(which finally exercises the Postgres store end to end).
