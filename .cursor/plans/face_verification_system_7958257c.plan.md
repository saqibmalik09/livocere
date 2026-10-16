---
name: Face Verification System
overview: "Self-hosted face verification for role applications: auto-capture with live quality gates in the app, server-validated liveness challenge, commercially-licensed embeddings + pgvector duplicate detection in a free sidecar, concurrency-safe registration, per-role/dashboard controls, auto/manual approval, and an admin Faces area — honestly sized for millions of users with a swappable vector backend."
todos:
  - id: licensing
    content: "Pin commercially usable models and record it: AuraFace-v1 (Apache-2.0) embeddings, YuNet (MIT) detect/align, MiniFASNet (Apache-2.0) anti-spoof; verify each weight file's license at download, write versions+licenses+SHA256 to backend-services/face/MODELS.md"
    status: pending
  - id: sidecar
    content: Build xani-face Python sidecar (YuNet detect/align + AuraFace embed + MiniFASNet anti-spoof, FastAPI /embed + /challenge-check), systemd unit + update-server.sh install
    status: pending
  - id: migration
    content: "Migration 00067: pgvector, face_identities (+model_version), face_attempts (+top-K matches JSONB), face_links, face_challenges, role_requests face columns, HNSW index, settings defaults"
    status: pending
  - id: go-face
    content: Go internal/face — FaceIndex interface over pgvector, concurrency-safe register (insert-before-search + approval recheck), challenge issue/consume, thresholds/caps/breaker, /v1/face/* + /v1/admin/faces* routes with visibility authz
    status: pending
  - id: go-roles-wiring
    content: Wire roles.Apply/canDecide/approve_now AND direct-assign path to policy.face flags with documented precedence; recheck face status at approval time
    status: pending
  - id: android
    content: FaceVerifyScreen auto-capture (green frame on gates pass, 600ms hold, manual shutter too), challenge keyframes, compression, idempotent upload, gate JoinWithCode submit
    status: pending
  - id: admin-web
    content: Faces page (listing, duplicates, attempts log with top-K scores + model version, approve/reject), role editor face toggles, Settings Face verification, Approvals face chip
    status: pending
  - id: calibration
    content: "Threshold harness: run genuine pairs / impostor pairs / same-face-two-accounts / low-light set through the sidecar, record score distributions, set match/review thresholds from data; auto-approve stays OFF until this passes"
    status: pending
  - id: verify
    content: Build identity (go build/vet), admin-web tsc, Android assembleDebug; concurrency test (two parallel registrations of same face), spoof attempts (printed photo, phone screen)
    status: pending
isProject: false
---

# Face Verification for Role Applications

## Engine (free, self-hosted, commercially licensed)

**Licensing is resolved up front — this was the blocker in v1 of this plan.** InsightFace's *code* is MIT, but its pretrained weights (`buffalo_l` etc.) are **non-commercial research only** and must not ship. Replacements, all verified-at-install with license + SHA256 recorded in `MODELS.md`:


| Component           | Model                                           | License    | Notes                                                                                                                   |
| ------------------- | ----------------------------------------------- | ---------- | ----------------------------------------------------------------------------------------------------------------------- |
| Embedding (512-dim) | **AuraFace-v1** (HuggingFace `fal/AuraFace-v1`) | Apache-2.0 | InsightFace- ancompatible recognition model retrained for commercial use; ~99% benchmark accuracy, CPU ~150–300ms/image |
| Detect + align      | **YuNet** (OpenCV zoo)                          | MIT        | Replaces InsightFace SCRFD whose weights carry the non-commercial restriction                                           |
| Anti-spoof          | **MiniFASNet** (minivision Silent-Face)         | Apache-2.0 | Weights in the Apache-2.0 repo                                                                                          |
| Fallback embedding  | dlib ResNet descriptor                          | CC0        | Only if AuraFace verification fails; slightly lower accuracy                                                            |


Honest limits, documented not hidden: MiniFASNet catches printed photos and phone/monitor replays well; it does **not** reliably defeat deepfakes or virtual cameras. Those are mitigated by the server-validated challenge, rate limits, and manual review — not claimed away.

- **pgvector** in the existing Postgres — cosine similarity with an **HNSW index**. Honest capacity: one embedding ≈ 2 KB (1 KB as `halfvec`); **5M faces ≈ 5–10 GB working set, search ~1–5 ms** on the current droplet class. That covers millions of users. All vector operations go through a Go `FaceIndex` interface so a dedicated backend (Qdrant/Milvus) can replace pgvector later without touching role workflows. No billions claim without a measured design.
- Runs as a small **Python FastAPI sidecar** (`xani-face`, systemd, localhost-only port) next to identity. Go calls it with timeout + circuit breaker.
- **Fail-closed rule:** if the sidecar, Spaces, or vector search fails, a required verification stays `pending` for manual review. A failure path can never produce `verified`, and "search errored" is never reported as "no duplicate found".

```mermaid
flowchart LR
    subgraph phone [Android app]
        gates[Live gates one face centered distance light sharpness] --> green[Green frame 600ms hold auto capture or manual shutter]
        green --> frames[3 challenge keyframes plus final JPEG 640px q85]
    end
    frames -->|POST /v1/face/verify + challenge id| identity[identity Go]
    identity -->|validate challenge single use| pg[(Postgres)]
    identity -->|align embed antispoof keyframe check| sidecar[xani-face sidecar]
    sidecar --> identity
    identity -->|insert THEN search HNSW| pg
    identity -->|store selfie| spaces[(DO Spaces private)]
    identity --> outcome{new or duplicate or review or spoof or low quality}
    outcome --> log[face_attempts top-K scores]
    outcome --> status[face_identities status]
```



## Identity model: 1:1 vs 1:N are different operations

- **Registration (1:N):** first verification for an account searches all other identities for duplicates. One canonical `face_identities` row per account.
- **Re-verification (1:1):** an already-verified account re-capturing (new application with `face.reuse_verified=off`) compares against **its own stored embedding** with a 1:1 threshold — it does not re-run duplicate search against everyone.
- **Face replacement:** a verified account cannot silently swap its face. Replacement requires administrator action (or an explicit setting later), logged as an attempt with reason.
- A duplicate match is **evidence routed to review**, not an automatic fraud verdict: accounts are never auto-merged; `face_links` records the candidate group and the human resolution.
- Face identity status is account-level and independent of any single role application's status.

## Concurrency: two same-face submissions at the same moment

The naive flow (search → nothing found → verify) lets two parallel registrations of the same face both pass. Fix, no exotic locking needed:

1. **Insert before search.** The attempt writes the `face_identities` row (status `pending`) with its embedding *first*, then runs the 1:N search excluding itself. Since both racers insert before searching, the later searcher always sees the earlier row.
2. **Approval-time recheck.** Before any transition to `verified` (auto or admin), the search re-runs. Residual races and matches that appeared since submission are caught here.
3. **Idempotency:** each capture carries a client idempotency key; retried uploads update the same `face_attempts` row instead of creating duplicates. Attempt rows time out to `error` (never `verified`) if processing dies mid-way; a sweep job re-queues or expires them.

A unique constraint on `user_id` only prevents one identity per account — it does nothing across accounts; the above is the actual cross-account guard.

## Database — migration `00067_face_verification.sql`

- `CREATE EXTENSION vector;`
- `**face_identities**` — one row per user: `user_id` (unique), `embedding vector(512)` + HNSW cosine index, `**model_version**` (embeddings from different models are incompatible — versioning makes a future model swap a re-embed job instead of silent corruption), `image_key` (private Spaces), `status` (`unverified` default | `pending` | `verified` | `duplicate` | `rejected`), `quality`, `device_key`, `verified_by`, timestamps. Existing and new users default `unverified`.
- `**face_attempts**` — append-only: user_id, role_request_id, image_key, outcome (`ok | duplicate | review | spoof | no_face | multi_face | low_quality | too_dark | challenge_failed | error`), `**matches` JSONB (top-3 candidates with user id + similarity)**, model_version, device_key, idempotency_key (unique), created_at. Indexed `(created_at DESC, id)` for cursor paging. Attempt rows are immutable once decided — decisions are audit events.
- `**face_challenges**` — server-issued liveness challenges: id, user_id, sequence (e.g. `["blink","turn_left"]`), expires_at (2 min), consumed_at (single-use).
- `**face_links**` — resolved duplicate groups: face_identity_id ↔ matched user ids with similarity + reviewer + resolution.
- `role_requests` add columns: `face_attempt_id`, `face_status` (expand-only, nullable).
- `roles.policy` JSONB gains a `face` block (no schema change).
- Retention: selfie images deletable per policy (`face.retention_days`, 0 = keep); embeddings + attempt logs retained for duplicate protection unless account is deleted, then both purge. Capture screen states what is stored and why (consent line).

## Liveness: client UX, server security

Client-side MediaPipe is **user experience only** — a modified client can bypass it, so the server never trusts it:

1. App requests `POST /v1/face/challenge` → `{id, sequence}` (randomized: blink + one head turn), expires in 2 min, single use.
2. During capture the app records **3 small keyframes** (neutral / blink / turned) plus the final high-quality frame, uploads all with the challenge id.
3. Server: challenge id must exist, be unexpired, unconsumed (consumed atomically); sidecar landmark-checks that the keyframes actually perform the issued sequence; MiniFASNet runs on the final frame. Any failure → `challenge_failed` or `spoof`, logged.
4. Replay/tamper guards: challenge single-use kills replayed uploads; per-user and per-device rate limits (e.g. 5 attempts/hour, 15/day) with over-limit routed to manual review; camera-only capture, no gallery path.

## Android app — auto-capture

`feature/roles/FaceVerifyScreen.kt`, reusing `CameraPreview` + the existing MediaPipe landmarker:

- **Live gates**, each with its own hint while failing: exactly one face ("Only you in frame"), face centered in the oval ("Center your face"), **distance** = face width 30–60% of frame ("Move closer" / "Move back"), **brightness** in range ("More light — face a window"), sharpness/motion ("Hold still"), near-frontal pose.
- **All gates pass → the oval turns green**; after **600 ms of continuously passing** the app auto-captures. A manual shutter button is enabled the moment the frame is green (disabled grey before) — both paths, as requested.
- Then the challenge overlay ("Blink" → "Turn slightly left") captures the keyframes, compresses via `PickedImage.encodeJpeg` (final 640px q85 <200KB, keyframes 320px q70), uploads with idempotency key + backoff for weak networks, shows the realtime result including "this face is already registered" when blocked.
- `JoinWithCode` in [RolesScreen.kt](client-apps/android-client/app/src/main/java/app/xani/feature/roles/RolesScreen.kt): application-form response carries `face_required`; submit routes through FaceVerifyScreen first (skipped when `face.reuse_verified` and already verified).

## Dynamic controls (all data-driven)

**Per role — `roles.policy.face`** (role editor; only administrator sees these): `required`, `upline_can_toggle`, `approve_now_allowed`, `parent_approve_without_admin`.

**Precedence (server-enforced on submit, approve, approve-now, AND direct assignment — every route):**

1. `face.enabled=false` globally → no face checks anywhere (existing behavior preserved).
2. Role `required=true` → applicant must have `verified` face identity; checked at submit **and rechecked at decision time**.
3. `upline_can_toggle` lets that role flip `required` for its downline referral applications only — it can never grant exemptions, change thresholds, or any administrator-only setting.
4. `parent_approve_without_admin` still waits for face resolution when face is required; a parent can never approve around a `pending`/`duplicate` face.
5. Roles without face requirement behave exactly as today.

**Global — `app_settings` keys (Settings → Face verification):** `face.enabled`, `face.auto_approve` (**ships OFF; enabled only after the calibration todo passes**), `face.match_threshold` + `face.review_threshold` (defaults are placeholders — real values come from the calibration harness, they are model-specific), `face.max_roles_per_face`, `face.max_accounts_per_device`, `face.duplicate_can_apply`, `face.reuse_verified`, `face.visibility_role_ids` (administrator always; default only administrator; enforced server-side on every image URL), `face.min_quality`, `face.retention_days`.

**Flow conditions:** new face → proceeds (auto-approve only if calibrated + enabled + role allows); score in review band → request held `pending` with top-3 candidates for the admin; above match band → blocked or flagged per `duplicate_can_apply`; spoof/low-quality/challenge-failed → retry with guidance, every try logged; caps checked at submit.

## Backend (Go identity)

- `internal/face/` — `FaceIndex` interface (pgvector impl now, swappable later), sidecar client (bounded timeout, breaker, singleflight), challenge issue/consume, concurrency-safe register as above.
- Routes: `POST /v1/face/challenge`, `POST /v1/face/verify` (multipart: final + keyframes + challenge id, returns realtime outcome), `GET /v1/face/status`; admin: `GET /v1/admin/faces` (cursor + status filter + indexed prefix search, no LIKE scans), `GET /v1/admin/faces/{user}` (identity, duplicate group, attempt history, model version), `GET /v1/admin/faces/attempts`, `POST /v1/admin/faces/{user}/approve|reject` (both re-run the duplicate search before applying), settings GET/PUT.
- Wire into `roles.Apply` ([requests.go](backend-services/identity/internal/roles/requests.go)) and the direct-assign path: `face_required` error when policy demands and no valid verification; attach `face_attempt_id`; decision-time recheck.
- Selfie storage: private Spaces prefix (`zevolive/faces/`), served only through an authz endpoint honoring `face.visibility_role_ids`, access logged.
- Deploy: sidecar via `update-server.sh` (venv + models ~150MB, systemd, `FACE_SVC_URL` env). Rollback = stop sidecar + `face.enabled=false`; migration is expand-only so no schema rollback needed.

## Deploy on Zevo (`~/Xani`, branch `zevolive`)

`update-server.sh` (and alias `deploy.sh` / `xani-deploy`) now does the full stack: pull → rsync (keeps `face/venv` + `face/models`) → pgvector apt + `CREATE EXTENSION` → `FACE_SVC_URL` env → `face/install.sh` (venv, models, `xani-face` systemd) → goose migrate (00067) → identity build/restart → admin-web build → nginx reload.

**On the droplet (after this commit is pushed to `origin/zevolive`):**

```bash
cd ~/Xani
git fetch --prune origin
git checkout zevolive
git pull --ff-only origin zevolive
sudo bash backend-services/dev/update-server.sh
```

Same thing via alias:

```bash
cd ~/Xani && git pull --ff-only && sudo bash backend-services/dev/deploy.sh
# after first successful run:
sudo xani-deploy
```

**Verify after deploy:**

```bash
curl -fsS http://127.0.0.1:7810/healthz          # xani-face
curl -fsS http://127.0.0.1:8081/healthz          # identity
systemctl status xani-face xani-identity --no-pager
sudo -u postgres psql -d xani -c "\dx vector"
```

Face stays **off** until dashboard Settings → Face verification → `face.enabled`. Skip sidecar on a deploy with `SKIP_FACE=1 sudo bash backend-services/dev/update-server.sh`.

## Admin dashboard (admin-web)

- **Faces** page (`/faces`): cursor-paginated (50/page, `Page<T>` pattern), status chips (pending review / verified / duplicates / rejected / unverified), indexed search. Row: thumbnail (only if viewer allowed), username, status, match score + decision reason, model version, roles count, device count, linked duplicate IDs; approve/reject.
- **Duplicate groups tab**: candidate groups from `face_links` with per-pair similarity and reviewer resolution — resolve as "same person" / "different people", never auto-merge.
- **Attempts tab**: outcome, top-3 scores, challenge/liveness result, capture quality, matched user links, time.
- Role editor ([Roles.tsx](client-apps/admin-web/src/pages/Roles.tsx)): Face section with the per-role toggles.
- Settings → **Face verification**: global keys incl. visibility multi-select.
- Approvals inbox: face status chip; approve disabled while face pending/duplicate.

## Calibration before auto-approve (acceptance gate)

Small harness (script against the sidecar): genuine pairs (same person, two sessions), impostor pairs, the same face registered on two accounts, low-light and glasses/no-glasses sets from the team's own test photos. Record score distributions → set `match_threshold` / `review_threshold` from the measured gap, record false-match/false-non-match at those cuts and p50/p95 sidecar latency. `face.auto_approve` stays OFF until this is done; manual review carries the launch.

## What intentionally does not change

Existing apply/assign/approve flows for roles without face requirement behave identically; media post pipeline untouched; no gallery path for face images; no changes to unrelated app, media, role, or deployment behavior.