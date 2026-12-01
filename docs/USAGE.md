# Using doclens

doclens answers questions from *your* documents — and only from them.
Every answer cites the exact passages it used; when the documents don't
cover the question, doclens refuses instead of guessing.

There are two ways in:

- **Web UI** — open the site, paste or upload a document, ask questions.
  Zero setup; this is the fastest way to try it.
- **HTTP API** — plain JSON over HTTP, so any tool, script, or service
  can ingest documents and ask questions programmatically.

The public instance used in every example below is
**https://doclens.eveningstack.com**, seeded with the READMEs of four
projects (Settle, Slotwise, relayhook, pg-lens-mcp). Everything here
works exactly the same against your own deployment — just swap the base
URL.

---

## 5-minute quickstart (API)

### 1. See what's already there

```sh
curl https://doclens.eveningstack.com/documents
```

```json
{"documents":[{"id":3,"collection_id":1,"title":"Slotwise","source_type":"paste","chunk_count":6,"created_at":"2026-11-30T15:42:46Z"}, ...]}
```

### 2. Ask a question

```sh
curl -X POST https://doclens.eveningstack.com/ask \
  -H "Content-Type: application/json" \
  -d '{"question":"How does Settle stop the same payment being applied twice?"}'
```

```json
{
  "answer": "Settle uses an `Idempotency-Key` header on money-moving calls [2, 5]. Replaying a successful posting under the same key returns the original payment instead of processing it again [2, 5]. ...",
  "grounded": true,
  "citations": [
    {"index": 2, "chunk_id": 3, "document_title": "Settle", "ordinal": 1,
     "excerpt": "...An Idempotency-Key on every money-moving call...",
     "score": 0.695}
  ],
  "retrieved": 5
}
```

The `[2, 5]` markers in the answer point into `citations` — those are
the receipts. `score` is the cosine similarity of the chunk that backed
the claim.

### 3. Ask something the documents don't cover

```sh
curl -X POST https://doclens.eveningstack.com/ask \
  -H "Content-Type: application/json" \
  -d '{"question":"What is the best recipe for banana bread?"}'
```

```json
{"answer": "", "grounded": false, "reason": "not_covered", "citations": [], "retrieved": 5}
```

No hallucinated recipe. (Chunks were retrieved — `retrieved: 5` — but
none was close enough to support an answer.) `grounded: false` +
`reason: "not_covered"` is a deliberate, checkable refusal — two
independent layers produce it (a similarity floor on retrieval, and
the model itself returning NOT_COVERED), so a question has to beat
both to get an answer.

### 4. Add your own document, then ask about it

```sh
curl -X POST https://doclens.eveningstack.com/documents \
  -H "Content-Type: application/json" \
  -d '{"title":"Meridian Dental — Price List","content":"Root canal: SGD 850. Crown: SGD 1,200. ..."}'
# → 201 Created, returns the stored document (id, chunk_count, ...)

curl -X POST https://doclens.eveningstack.com/ask \
  -H "Content-Type: application/json" \
  -d '{"question":"How much is a crown at Meridian Dental?"}'
# → grounded answer citing the document you just added
```

Seconds between ingest and answerable — chunking, embedding, and
indexing happen synchronously inside the ingest call.

---

## API reference

| Endpoint | What it does |
| --- | --- |
| `GET /` | Web UI |
| `GET /healthz` | `{"ok":true}` |
| `POST /documents` | Ingest a document (three shapes, below). **201** + the stored document. Same `title` replaces the old version. |
| `GET /documents` | `{"documents":[...]}` — id, title, source type, chunk count |
| `DELETE /documents/{id}` | Remove a document and its chunks |
| `POST /ask` | `{question}` → grounded answer (below) |

### Ingest shapes

```sh
# JSON (title + raw text)
curl -X POST $BASE/documents -H "Content-Type: application/json" \
  -d '{"title":"Runbook","content":"..."}'

# Form post (paste-style, same fields)
curl -X POST $BASE/documents -d "title=Runbook" --data-urlencode "content@runbook.md"

# Multipart file upload (field name: file; title defaults to the filename)
curl -X POST $BASE/documents -F "file=@runbook.md"
```

Limits: 10 MB per document. Text-like content (Markdown, plain text,
code, docs) works best — the chunker is sentence-aware, ~500 tokens per
chunk with overlap.

### Ask response fields

| Field | Meaning |
| --- | --- |
| `answer` | The answer text, with `[n]` / `[n, m]` citation markers |
| `grounded` | `true` only when the answer is backed by retrieved chunks |
| `reason` | Present when `grounded` is `false` — e.g. `"not_covered"` |
| `citations[]` | `index`, `chunk_id`, `document_title`, `ordinal`, `excerpt`, `score` |
| `retrieved` | How many chunks retrieval returned for this question |

Errors are JSON too: `{"error":"..."}` with a matching HTTP status.
If the upstream model is briefly rate-limited, `/ask` returns **502** —
retry after a few seconds; ingest is unaffected.

---

## Integration examples

**JavaScript (fetch)**

```js
const base = "https://doclens.eveningstack.com";

await fetch(`${base}/documents`, {
  method: "POST",
  headers: {"Content-Type": "application/json"},
  body: JSON.stringify({title: "Support FAQ", content: faqText}),
});

const res = await fetch(`${base}/ask`, {
  method: "POST",
  headers: {"Content-Type": "application/json"},
  body: JSON.stringify({question: "What is the refund window?"}),
});
const {answer, grounded, citations} = await res.json();
if (!grounded) {
  // Show a human fallback — the documents genuinely don't say.
} else {
  // Render `answer`; link citations[i].excerpt as the source.
}
```

**Python (requests)**

```python
import requests
base = "https://doclens.eveningstack.com"

requests.post(f"{base}/documents", json={"title": "Runbook", "content": text})
r = requests.post(f"{base}/ask", json={"question": "How do we roll back a deploy?"})
data = r.json()
print(data["answer"] if data["grounded"] else "Not covered by the runbook.")
```

Typical integration patterns: a support bot that answers only from your
help centre and escalates on `grounded: false`; an internal runbook
assistant; a "chat with this PDF" feature where the citations are the
trust mechanism.

---

## Behaviour & tuning

- **Answers come only from retrieved chunks.** The model is instructed
  to refuse anything the chunks don't support, and a similarity floor
  (`ASK_MIN_SCORE`, default `0.5`) refuses before generation when
  nothing retrieved is close enough.
- **`ASK_TOP_K`** (default 5) controls how many chunks an answer may
  cite.
- **Same title = replace.** Re-ingesting a title swaps the document
  atomically; old chunks don't linger.
- **One collection, no auth** on the public instance — it's a demo.
  Don't put anything private in it; run your own for real data.

## Run your own

```sh
docker compose up --build   # app + Postgres/pgvector
```

Configuration is by environment: `DATABASE_URL`, `GEMINI_API_KEY`
(Google AI Studio key — embeddings + generation), `PORT`,
`ASK_TOP_K`, `ASK_MIN_SCORE`. See the [README](../README.md) for the
architecture and the eval set that keeps the grounding honest.
