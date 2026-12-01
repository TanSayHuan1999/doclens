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
