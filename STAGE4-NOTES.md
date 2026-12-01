# Stage 4 notes — deploy (2026-11-30)

Status: DEPLOYED + LIVE with the real Gemini key; demo corpus seeded;
all live checks green. Only the demo video remains.

## Deploy

- cloud-init v7 (`cloud-init-vps1-v7.yaml`) added doclens as the 4th
  tenant on vps-1: /srv/doclens, app on 127.0.0.1:8083, Caddy block for
  doclens.eveningstack.com, landing-page card. Rebuild action
  671157366154418 succeeded 2026-11-30T13:02:49Z; the other tenants
  (relayhook, settle, slotwise) re-seeded and verified healthy after.
- DNS: `doclens` A record → 5.222.0.70 added by Say Huan in Porkbun,
  verified via Cloudflare DoH.

## The Gemini key (the fiddly part)

- Why a separate key at all: the Gemini key Muse uses locally is an
  `hsurr:` surrogate that only resolves on egress from the Muse VM —
  it is meaningless on the VPS. Google AI Pro (consumer subscription)
  also does NOT change API tiers; AI Studio keys stay free-tier until
  project billing is attached. Free tier is enough at demo scale.
- First attempt (interactive `read -s` SSH prompt on the Mac) failed
  twice over: (1) the transferred deploy key landed with mode 0644 and
  ssh refused it until `chmod 600`; (2) two Muse sessions were sharing
  the Docker terminal that night, and stray input from the other
  session answered the hidden prompt with 56 chars of garbage — caught
  because the env line measured 72 bytes instead of the expected 69.
- What worked: write the env file content to the Mac with the device
  file transfer (never typed, never echoed), then
  `ssh ... 'cat > /srv/doclens/env && ... up -d' < local-env-file`,
  then delete the local staging file. Verified by length (69 bytes)
  and functionally (below). Lesson: on a shared terminal, secrets move
  as files over stdin, never as keystrokes into a prompt.

## Live verification (2026-11-30 ~23:41–23:52 SGT, via the Mac)

- `GET /healthz` → {"ok":true}
- Test doc ingest → chunked + embedded (real Gemini embeddings);
  ask → grounded answer, citation score 0.848. Test doc deleted after.
- Corpus seeded: Settle (5 chunks), Slotwise (6), relayhook (3),
  pg-lens-mcp (2) — the eval/corpus README snapshots.
- Demo question "How does Settle stop the same payment being applied
  twice?" → grounded answer citing Settle [2, 5]: Idempotency-Key
  header, replay returns the original payment, unique index settles
  races.
- Off-topic "What is the capital of France?" →
  {"grounded":false,"reason":"not_covered","citations":[]}.

## Demo video

- Edited cut produced 2026-11-30 (~35s, video-work/): title card →
  documents panel → typed demo question → live grounded answer →
  push-in zoom on the answer + citation cards → off-topic refusal →
  end card, quiet music bed under. Recorded against the LIVE site
  (real Gemini answers, two takes — take 1's refusal scene was
  re-shot after the typed question landed inside the previous
  question's text). Sent to Say Huan for review 2026-11-30; README
  embed waits for his approval.

## Post-launch bug found by the v2 demo recording (2026-12-01)

- Recording the v2 demo's live-ingest scene exposed a REAL product
  bug: paste-ingest through the UI never worked. The browser form is
  multipart (file input), and readIngestInput's multipart branch
  demanded a file upload, ignoring the pasted content field — every
  UI paste failed with "a title and some content (or a file) are
  required". The JSON API path was fine, and the stage-3 UI test used
  a urlencoded form — a shape the browser never sends — so it shipped
  unnoticed.
- Fix (commit 64b2e90): multipart branch falls back to the pasted
  content when the file part is missing/empty; two new regression
  tests replay the exact multipart shapes a browser sends (paste with
  empty file part; upload with filename-as-title). Vet + tests green.
- Deploy pending at note time: needs one SSH command from Say Huan's
  Mac (git pull + compose up --build in /srv/doclens; env file and DB
  volume untouched). Blocked because WhatsApp Web (Atlas session) was
  frontmost on the Mac and computer control cannot see past it.

## Deploy of the paste fix — DONE 2026-12-01 ~19:02 SGT
Shipped via Mac SSH (git pull --ff-only + compose up -d --build); env file and
database untouched. Verified live: UI paste-ingest now succeeds (Meridian
test doc ingested as "1 chunk · paste", then deleted; the 4 seeded documents
intact). Demo v2 recorded against the fixed live site the same evening.
