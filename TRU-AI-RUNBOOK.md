# TRU AI — Operational Runbook, Canary & Rollback Guide

Last verified: **2026-12-24** (local/staging only — production Mongo/Qdrant/LLM access is not available here; every measured number below is labelled synthetic/local).

Scope: `ui-backend/go-Engine` (Go API :7500) + `ui-backend/University` (Next.js :3000).
Collection classification: see `ui-backend/TRU-AI-COLLECTION-MATRIX.md`. Migration plan: `ui-backend/TRU-AI-RAG-MIGRATION-PLAN.md`.

---

## 1. Architecture (current, verified)

```
Next.js /tru-ai (app/tru-ai/page.tsx)
  ├─ POST /api/ai-chat/stream   SSE v2 (AI_STREAM_V2=true) — real tool progress + abort
  └─ POST /api/ai-chat          JSON (fallback when streaming disabled / 404)
        │  browser sends HttpOnly bos_jwt cookie (or guest cookie) + credentials:include
        ▼
Go API :7500 (controllers/aichat)
  ├─ identity: validated JWT (signature + exp) → user_id; never client supplied; guests limited per cookie/IP
  ├─ versioned Redis answer cache + in-flight singleflight (HIT/MISS/COALESCED/BYPASS)
  │    used by BOTH /api/ai-chat (JSON) and /api/ai-chat/stream (SSE) — cache HIT emits
  │    blocks/answer_delta/done with no fake tool progress
  ├─ section cache (Redis, 6h TTL, keyed by college_id + section, global cache version):
  │    programs (UG / PG / PhD / all), departments, scholarships — repeat questions
  │    for the same college+section never rebuild or re-call the LLM
  ├─ legacy-college guard: messages naming a known college (or explicit slug+topic clicks)
  │    go straight to the deterministic v1 college pipeline (same blocks/facts contract);
  │    global intents (college_list / qs_top / count / greeting / personal) always win
  ├─ response sanitization: no admin fields (approved/pending/status/approval_status),
  │    no literal null, no DB/source wording, neutral "—" for missing table cells
  └─ services/aiagent (Eino compose.Graph, AI_AGENT_V2=true) — AGENT-FIRST (Agentic RAG)
       ├─ Eino ToolCallingChatModel planner runs FIRST for every non-trivial free-text
       │    query and chooses the tool: get_college_section / search_colleges_semantic
       │    (Qdrant RAG) / query_qs_rankings / list_colleges / count_colleges /
       │    evaluate_eligibility. Verified in logs via plan_with_llm tool durations.
       ├─ Deterministic ParseIntent is the validation/fallback layer (not primary):
       │    safety guards that never depend on the LLM — exact greetings, explicit
       │    slug+topic UI clicks, ambiguous campuses (IIT/NIT clarification), guest
       │    personal queries (auth wall), multi-edition comparisons (2026 vs 2027),
       │    topic-only prompts (ask which college). Coherence guard: for exact
       │    structured intents (QS/list/count/personal) any planner param drift
       │    (year/limit/country/city/region/global-filtered) or tool-family mismatch
       │    rejects the plan in favour of the deterministic intent; known-college
       │    queries can never be hijacked into generic semantic search.
       │    Circuit breaker (3 failures → 60s open) + deterministic fallback keeps
       │    chat online without LLM credits. Trade-off: agent-first adds ~2–3s
       │    planner latency on uncached queries with this gateway (cached/stream
       │    HITs stay fast); deterministic-only paths remain for the guards above.
       ├─ Bounded parallel tools (errgroup limit 4):
       │    get_student_profile (Mongo PrimaryPreferred)
       │    ∥ query_qs_rankings (Mongo SecondaryPreferred, immutable editions)
       ├─ evaluate_eligibility: ONE batch cutoffs query (SecondaryPreferred) +
       │    deterministic IELTS/GRE/GPA comparison (no QS-rank-as-eligibility; no fabricated cutoffs)
       └─ RAG v2: Qdrant alias tru_sections_current → tru_college_sections_v2
            approved-only filter enforced at write AND read (tru_sections_current)
```

### Display caps & caching (heavy sections)

- **Row caps**: UG / PG / PhD tables are built from structured `*_courses_detail` rows.
  - Asking for one level (e.g. "UG courses of X") shows only that level, max **70** rows.
  - Asking for all programmes together shows max **40** rows per level table.
  - Departments list max **70** items; scholarships table max **70** rows; a global safety
    cap of 70 rows/items applies to all tables/lists.
  - Capped tables show e.g. `UG Programmes (showing 40 of 75)`; stat cards and the summary
    answer always show the full real counts.
- **Caching**:
  - `POST /api/ai-chat/stream` now uses the same versioned Redis answer cache + singleflight
    as the JSON endpoint, so repeated questions from the frontend are served from cache.
  - Heavy sections are additionally cached per college+section in Redis (`tru_ai:sec:v<ver>:v1:<college_id>:<section>`)
    with a 6h TTL: `programs`, `programs_ug`, `programs_pg`, `programs_phd`, `departments`, `scholarships`.
  - Any admin mutation bumps `tru_ai:cache_version` (via Redis cache invalidation), which
    immediately invalidates answer, section, onboarding and country caches.
- **Public response hygiene**:
  - Admin moderation fields are stripped from API responses: `CollegeRef.status` is JSON-hidden,
    onboarding recommendations/CountryTop no longer expose `approved`/`status`, and college
    list tables show only Name / Country / Location (no Status/Rank/approved column).
  - LLM system prompt + all deterministic/hardcoded messages speak like a normal AI assistant:
    no "our sources", "database", "verified", "published", "not available" or "catalog" wording.
  - Scraped data artifacts (`not published`, `not available`, `sources consulted`,
    `partial_list`, `null`, raw field names) are scrubbed from answers, facts, tables and lists;
    missing table cells render as `—`.

Background workers started in `main.go` with one cancellable context (cancelled on SIGINT/SIGTERM before HTTP drain):

- `services/rag.StartSyncWorker` — legacy `colleges_v1` semantic index (unchanged).
- `services/ragv2.StartWorker` — durable outbox + reconcile loop:
  - interval `RAG_SYNC_INTERVAL_SECONDS` (default 300s), batch `RAG_SYNC_BATCH` (default 16);
  - every tick drains `rag_v2_outbox` (`rag_v2_outbox` collection) and calls `Reconcile()` (logs drift);
  - idempotently ensures `tru_college_sections_v2` collection/indexes and `tru_sections_current` alias;
  - writes/deletes use Qdrant `wait=true` so parity reads are consistent immediately;
  - admin hooks (`controllers/admin/universities_admin_controller.go`, `college_admin_controller.go`, `services/college/my_college_publish.go`):
    - approve → `EnqueueOutbox(id, "upsert")`
    - approved edit/publish refresh → `"upsert"` (re-indexes)
    - unapprove/reject/delete → `"delete"` (immediately prunes stale vectors)
    - pending create → no index (never enters Qdrant)

---

## 2. Feature Flags (`ui-backend/go-Engine/.env`)

| Flag | Current local value | Meaning / rollback effect |
|---|---|---|
| `AI_AGENT_V2` | `true` | Gates Eino workflow inside `services/aichat/aichat.go`. `false` = full legacy v1 pipeline (verified 2026-12-24). |
| `AI_STREAM_V2` | `true` | Gates `POST /api/ai-chat/stream`. `false` returns `404 STREAM_V2_DISABLED`; frontend automatically falls back to `POST /api/ai-chat`. |
| `RAG_SHADOW` | `true` | When v2 handles a request (non-legacy route), runs legacy v1 in background, logs redacted `ai_shadow` comparison and counters (shadow only covers v2-handled requests). |
| `QDRANT_COLLECTION_V2` | `tru_college_sections_v2` | Versioned Qdrant collection for approved section chunks (10 public sections per approved college). |
| `QDRANT_ALIAS` | `tru_sections_current` | Atomic alias used by v2 search; alias cutover is zero-downtime. |
| `RAG_SYNC_BATCH` | `16` | Outbox worker batch size. |
| `RAG_SYNC_INTERVAL_SECONDS` | `300` | Outbox/reconcile interval (min 5s enforced in code). |
| `RAG_LLM_BASE_URL` / `RAG_LLM_MODEL` / `RAG_LLM_API_KEY` | local gateway | Planner + prose LLM; protected by `aiagent.DefaultLLMBreaker`. |

Legacy Qdrant collections (`colleges_all_v1`, `colleges_v1`, `course_sections_v1`) are untouched.

---

## 3. Health, Observability & Alerts

### 3.1 `GET /api/health`

Core checks (`mongo`, `redis`, `rabbitmq`, `smtp`) are unchanged. An informational `ai` section is added (non-blocking, hard **1.5s** budget; hung dependency reported as `timeout`, never flips core status):

```json
{
  "status": "healthy",
  "backend": "Go",
  "version": "1.1.0",
  "checks": {"mongo":"ok","redis":"ok","rabbitmq":"ok","smtp":"configured"},
  "ai": {
    "status": "ok",
    "mongo": "ok",
    "qdrant": "ok",
    "qdrant_alias": "tru_sections_current",
    "qdrant_collection": "tru_college_sections_v2",
    "embedder": "ok",
    "llm_breaker": "closed",
    "metrics": {
      "requests": 1,
      "cache_hits": 0, "cache_misses": 1, "cache_coalesced": 0, "cache_bypass": 0,
      "cache_hit_ratio": 0,
      "cache_coalesced_rate": 0,
      "llm_calls": 0, "llm_fallbacks": 0, "llm_fallback_rate": 0,
      "shadow": {"total": 1, "matched": 0, "mismatched": 1, "match_rate": 0, "v1_avg_ms": 55, "v2_avg_ms": 2}
    }
  },
  "time": "2026-12-24T12:23:29Z"
}
```

- Qdrant health = configured alias resolves to an existing collection (`services/ragv2.AliasHealth`).
- Embedder health = Ollama `GET {EMBED_BASE_URL}/api/tags` reachability (`ragv2.Embedder.Ping`).
- LLM breaker state = `aiagent.DefaultLLMBreaker.State()` (`closed` | `open`).

### 3.2 Redacted structured logs (`services/aiobs`)

Every AI request emits one JSON line prefixed `TRU_AI_OBS ` (both `/api/ai-chat` and `/api/ai-chat/stream`), with response header `X-Request-ID`:

```json
{"event":"ai_request","request_id":"req_…","route":"/api/ai-chat","cache_status":"MISS",
 "tool_durations_ms":{"plan_with_llm":1870},"token_estimate":138,"duration_ms":6646,
 "user_scope":"guest","answer_chars":513,"status":"ok","ts":"2026-12-24T12:24:49Z"}
```

Shadow lines use `"event":"ai_shadow"` with `query_hash` (never raw query), `v1_topic`/`v2_topic`, block/char counts, `match`, `v1_ms`, `v2_ms`.

`aiobs.Redact` scrubs before logging: JWTs, `Bearer` tokens, cookies (`bos_jwt`, `tru_ai_guest_id`), emails, `api_key/password/secret/token` key-values, long opaque tokens, and literal values of secret env vars (`JWT_SECRET`, `RAG_LLM_API_KEY`, `EMBED_API_KEY`, `QDRANT_API_KEY`, `SMTP_PASSWORD`, `ADMIN_PASSWORD`, `MONGO_URI`, …). User IDs/emails are never logged (only `user_scope: guest|user`).

### 3.3 Metrics & alerts

Exposed in `/api/health` → `ai.metrics` (in-process, reset on restart; scrape or alert from logs/health):

- `cache_hit_ratio` = hits / (hits + misses + coalesced). `cache_coalesced_rate` tracks stampede protection.
- `llm_fallback_rate` = fallbacks / LLM calls (planner + legacy prose).
- `shadow.match_rate` = matched / total v2-handled shadow comparisons.
- `tokens_estimate` is an approximate 4-chars/token estimate for cost telemetry.

Recommended alerts (thresholds to tune from production baselines):

| Alert | Condition |
|---|---|
| AI readiness degraded | `/api/health` → `ai.status == "degraded"` for 2 min |
| LLM breaker open | `ai.llm_breaker == "open"` (chat still works via deterministic/template fallback) |
| Qdrant alias/Qdrant down | `ai.qdrant != "ok"` or worker log `RAG v2 reconcile drift` |
| Outbox failures | log `RAG v2 outbox processed=… failed=…` with continued `failed > 0`, or `rag_v2_outbox` pending/failed items with attempts ≥ 5 |
| Cache degradation | `cache_hit_ratio` drops sharply vs baseline (and Redis ping != ok) |
| Shadow parity drift | `shadow.match_rate` drop vs canary baseline (investigate topics, don't auto-rollback unless contract tests fail) |

---

## 4. Verification & Measured Results (2026-12-24, local/synthetic)

Environment: local Mongo `tru-main` (21 approved colleges / 1,428 total; QS editions 2026 + 2027), local Qdrant :6333/:6334 (`tru_college_sections_v2` = 210 points = 21×10 approved sections, alias `tru_sections_current`), Ollama `mxbai-embed-large` (1024d), local LLM gateway :20128.

| Check | Command | Result |
|---|---|---|
| Go build | `go build ./...` | ✅ pass |
| Go vet | `go vet ./...` | ✅ pass |
| Unit/integration tests | `go test ./...` | ✅ **180 passed in 62 packages** |
| Agent-first verification | live logs + audits (2026-12-24) | ✅ `plan_with_llm` runs on every non-trivial free-text query (known-college fees, count, QS, list); coherence guard rejects planner param drift (UK/Netherlands/Atlantis verified); edge **27/27**, golden **21/21**, section **47/47**, E2E **19/19** |
| All-section prompt audit | `node scripts/ai-golden/section-audit.mjs` | ✅ **47/47 pass** (3 colleges × 12 section prompts + 11 global flows; zero admin fields, zero DB/source wording, zero `null`, caps enforced) |
| Edge-case audit | `node scripts/ai-golden/edge-audit.mjs` | ✅ **27/27 pass** (unknown colleges incl. KPRIET/MIT/FakeXYZ, same-country suggestions, ambiguous IIT/NIT clarification, topic-only prompts, unknown place Atlantis, QS 1999/2026-vs-2027/last-2-years/3-year comparisons, limit clamping 0/500/1000, security refusals, validation 400s, invalid-JWT guest safety, stream-cache HIT without fake tool events, onboarding/countries/sessions contracts) |
| Row caps & caching live | API checks on Amity University, Gurugram | ✅ UG alone 70 rows (showing 70 of 75), PG 66, PhD 31; all together 40/40/31 (showing 40 of 75/66); departments/scholarships cached; repeat `stream` requests log `cache_status=HIT` |
| Live eligibility cutoff test | `TRU_TEST_LIVE=1 go test ./services/aiagent -run TestLiveFetchCutoffs -v` | ✅ pass (real University of Melbourne IELTS 6.5 / band 6.0; Eligible vs Below) |
| Frontend typecheck | `cd University && npx tsc --noEmit` | ✅ pass |
| Golden prompts v2 | `node scripts/ai-golden/run.mjs` | ✅ **21/21 pass** (10 college topics, QS 2026/2027 with ties/2035 missing, list India 5, London/UK/Europe, ambiguous IIT, greeting, count, guest refusal) |
| v1 legacy golden (rollback mode) | `AI_AGENT_V2=false` + same script | 14/21 pass — legacy lacks exact QS/list/geo/guest-personal handling; confirms v2 fixes these and v1 still serves the legacy college topics. Artifact: `/tmp/opencode/golden-v1.json` (temporary) |
| v1→v2 comparison | `node scripts/ai-golden/run.mjs --compare=/tmp/opencode/golden-v1.json` | ✅ 21/21 v2; PSG 10 topics have **identical block/row counts** v1 vs v2; QS/list/geo changed from 0 blocks to exact tables (rows 5/10) and 4–144ms → 6–12ms |
| Authenticated E2E + security | `node scripts/ai-golden/e2e.mjs` | ✅ **19/19 pass**: real signed JWT, seeded synthetic profiles A (IELTS 7.0/6.5, GRE 325, GPA 8.6/10 → **Eligible**), B (5.5/5.0, GRE 285 → **Below Requirement**), C (IELTS-only → Eligible via published cutoff), cache HIT repeat, per-user cache isolation (B MISS, no A leak), guest sign-in refusal/no blocks, SSE parallel `get_student_profile` ∥ `query_qs_rankings` both started before first end, `evaluate_eligibility` after, no user_id/email/token in SSE |
| Shadow mode | `RAG_SHADOW=true` during golden run | captured 9 comparisons in process (v2-handled prompts); match 1/9, v1 avg 49ms vs v2 avg 3.1ms. Legacy college-section requests intentionally bypass v2 |
| Warm k6 (20 VUs, 10s) | `k6 run -e SCENARIO=warm -e VUS=20 -e DURATION=10s scripts/ai-load/load.js` | **3,739 req**, 0 errors/429, cache HIT 3,739; p50 **2.29ms**, p95 **6.13ms**, p99 **8.60ms**, max 15.45ms |
| Cold k6 (20 VUs, 10s, unique deterministic queries, synthetic cache-buster) | `k6 run -e SCENARIO=cold -e VUS=20 -e DURATION=10s scripts/ai-load/load.js` | **2,953 req**, 0 errors/429, cache MISS 2,953; p50 **12.38ms**, p95 **32.92ms**, p99 **96.36ms**, max 276ms |
| Rate limit (1 fixed guest cookie, 6 requests) | `k6 run -e SCENARIO=ratelimit scripts/ai-load/load.js` | **3× 200 then 3× 429** with `GUEST_LIMIT_REACHED` ✅ |
| Login API + auth sessions | `POST /api/auth/login` (env admin), `GET /api/ai-chat/sessions` with Bearer | ✅ 200, token issued, role admin, sessions 200 |
| Browser Neo desktop | `http://localhost:3000/tru-ai` logged-in profile | ✅ landing renders, progress line `⏳ Planning your request` from real SSE `tool_start`, Stop generating button, abort shows `Generation stopped.` + Retry, Retry produces **1 user bubble / 1 full answer (5 tables / 3 charts)** with no duplicates and clears the stopped error, 0 console errors/warnings |
| Browser Neo mobile (375×812) | CDP device metrics override | ✅ landing and QS table response: `documentElement.scrollWidth == innerWidth == 375` (**no horizontal page overflow**); wide table scrolls inside `overflow-x:auto` container; 0 console errors/warnings |

Known measured latency note: deterministic global/eligibility paths are single-digit to ~30ms; college-section prose still calls the configured LLM gateway and measured **3–16s** locally during this run (model/infra-bound, not retrieval-bound). Template fallback keeps the answer available if the gateway fails/trips the breaker.

---

## 5. Canary Rollout Checklist (HOLD for explicit authorization — not executed)

Pre-flight (all must be green):

- [ ] `cd ui-backend/go-Engine && go build ./... && go vet ./... && go test ./...`
- [ ] `cd ui-backend/University && npx tsc --noEmit`
- [ ] `go run ./cmd/ragv2-sync` (or `/api/admin/ai-chat/reindex` + worker log): verify `unapproved_points == 0`, `approved_points == approved_mongo_count * 10`, alias `tru_sections_current` → `tru_college_sections_v2`.
- [ ] `node scripts/ai-golden/run.mjs` → 21/21; `node scripts/ai-golden/e2e.mjs` → 19/19 (against staging, with synthetic or staging profiles; label results).
- [ ] k6 warm/cold thresholds met in staging with realistic data/concurrency; record p50/p95/p99, error rate, 429 ratio.
- [ ] `/api/health` → `ai.status == "ok"`, `llm_breaker == "closed"`, qdrant alias target correct.
- [ ] Confirm `AI_AGENT_V2`, `AI_STREAM_V2`, `RAG_SHADOW` defaults for the target environment and secret hygiene (no tokens in logs).

Canary sequence (requires approval):

1. Deploy code with flags **off** (`AI_AGENT_V2=false`, `AI_STREAM_V2=false`, `RAG_SHADOW=false`); verify legacy path still healthy (`/api/health`, `/tru-ai` smoke).
2. Enable shadow on a small instance/cohort: `RAG_SHADOW=true` (keep `AI_AGENT_V2=true`, `AI_STREAM_V2=false` first if conservative); watch `ai_shadow` logs and `ai.metrics.shadow` for mismatch topics (expected: legacy lacks QS/list/geo/personal-refusal; verify no college-topic block regressions).
3. Enable `AI_STREAM_V2=true` for internal/admin accounts; verify real progress, abort, retry, mobile.
4. Gradual user rollout (e.g., 5% → 25% → 100% via instance/route flag or env per deployment group) while monitoring health, cache hit ratio, LLM fallback rate, tool durations, p95/p99, error rate, 429 rate.
5. Cut over only after parity + rollback rehearsal (below) are confirmed; keep legacy Qdrant collections and path intact.

---

## 6. Instant Rollback (verified locally 2026-12-24)

1. **Flags off** — set in `go-Engine/.env` (or deployment env) and restart `go-Engine`:
   ```bash
   AI_AGENT_V2=false AI_STREAM_V2=false RAG_SHADOW=false
   ```
   - `POST /api/ai-chat/stream` returns `404 STREAM_V2_DISABLED`; frontend automatically posts JSON to `/api/ai-chat` (verified by unit `TestStreamV2_DisabledByDefault` and code path in `page.tsx`).
   - Legacy v1 college pipeline and blocks remain authoritative; verified by the v1 golden run (`AI_AGENT_V2=false`, 14/21 legacy contract tests (PSG 10 topics intact)); restored `true` afterward.
2. **Qdrant alias revert** — point alias back to the previous verified collection atomically (legacy collections untouched):
   ```bash
   # via Qdrant REST: delete alias + create pointing at prior collection in one atomic call
   curl -s -X POST "$QDRANT_URL/collections/aliases" -H 'Content-Type: application/json' -d '{
     "actions": [
       {"delete_alias": {"alias_name": "tru_sections_current"}},
       {"create_alias": {"collection_name": "<previous_verified_collection>", "alias_name": "tru_sections_current"}}
     ]
   }'
   ```
   (`ragv2.EnsureAlias` performs the same list → atomic delete+create cutover when pointing to a new v2 collection.)
3. **Cache invalidation** after rollback/cutover: `redis-cli INCR tru_ai:cache_version` (versioned `tru_ai:ans:*` keys become unreachable immediately; no destructive cache flush needed) and `aichatsvc.InvalidateCaches` / admin `/api/admin/ai-chat/reindex` as needed.
4. **Do not delete** historical QS rankings, legacy Qdrant collections, or old indexes without approval.

---

## 7. Migration / Operations Commands

```bash
# Backfill approved colleges into versioned Qdrant v2 + reconcile + coverage
cd ui-backend/go-Engine && go run ./cmd/ragv2-sync

# Inspect outbox / parity in MongoDB
mongosh --quiet tru-main --eval 'db.rag_v2_outbox.find({status:{$ne:"done"}}).pretty()'
mongosh --quiet tru-main --eval 'db.collection_stats.find({}) // no-op; use /api/health + worker logs'

# Re-run contract & security verification against a running API
node scripts/ai-golden/run.mjs --save=/tmp/opencode/golden.json
node scripts/ai-golden/e2e.mjs

# Load profiles (warm / cold / rate limit)
k6 run -e SCENARIO=warm -e VUS=20 -e DURATION=10s scripts/ai-load/load.js
k6 run -e SCENARIO=cold -e VUS=20 -e DURATION=10s scripts/ai-load/load.js
k6 run -e SCENARIO=ratelimit scripts/ai-load/load.js

# Health
curl -s http://localhost:7500/api/health | jq '.status, .ai'
```

---

## 8. File-by-file Change Ledger (this hardening phase, 2026-12-24)

| File | Change |
|---|---|
| `go-Engine/main.go` | Shared cancellable worker context; starts `ragv2.StartWorker` alongside legacy `rag.StartSyncWorker`; cancels workers on SIGINT/SIGTERM before HTTP drain. |
| `go-Engine/services/ragv2/worker.go` (new) | Context-aware outbox + reconciliation worker (`RAG_SYNC_BATCH`/`RAG_SYNC_INTERVAL_SECONDS`), best-effort collection/index/alias bootstrap, drift logging, `RunOutboxOnce`. |
| `go-Engine/services/ragv2/qdrant_repo.go` | Idempotent `EnsureAlias` (atomic cutover) + `AliasTarget` + `AliasHealth`; tolerate existing payload indexes (`AlreadyExists`); `wait=true` on upsert/delete for read-your-writes parity. |
| `go-Engine/services/ragv2/embedder.go` | `Embedder.Ping` (Ollama `/api/tags` reachability). |
| `go-Engine/controllers/admin/rag_sync_hooks.go` (new) | Best-effort `EnqueueOutbox` hooks + ID resolution by doc / college name. |
| `go-Engine/controllers/admin/universities_admin_controller.go` | Outbox hooks on create/update/delete/status (approve→upsert, unapprove/reject/delete→delete). |
| `go-Engine/controllers/admin/college_admin_controller.go` | Outbox hooks on legacy approve/reject/delete/update (delete resolves ID before deletion). |
| `go-Engine/services/college/my_college_publish.go` | Approved publish refresh enqueues ragv2 upsert. |
| `go-Engine/services/ragv2/reconcile_integration_test.go` (new) | Real local Mongo+Qdrant integration test: approve → update (payload verified) → unapprove (pruned) → re-approve → delete → `ProcessOutbox`, `Reconcile().unapproved_points == 0` at every stage. Skips when infra absent. Cleanup now deletes alias → collection → closes client inside `t.Cleanup` (no leftover test collections/aliases). |
| `go-Engine/services/aiagent/eligibility.go` (new) | Conservative `ExtractAdmissionCutoffs` (structured `english_proficiency_requirements` IELTS overall/bands, explicit GRE/GPA keys, conservative english_proficiency text fallback, course-level IELTS fallback; ambiguous/multiple values → no guess), `NormalizeInstitutionName`, batch `FetchCutoffsForCandidates` (ONE SecondaryPreferred query), deterministic `EvaluateEligibilityWithCutoffs` (Eligible / Borderline / Below Requirement / Unknown; GPA scale mismatch never compared; QS disclaimer always present). |
| `go-Engine/services/aiagent/tools.go` | Profile parser now reads `gpa_score/gpa_scale`, `ielts_min_band`, `gre_quant`, `gre_verbal`; `EvaluateEligibility` delegates to cutoffs evaluator. |
| `go-Engine/services/aiagent/workflow.go` | Deterministic-first routing (no LLM for greeting/count/QS/list/auth/personal/college/ambiguous); count parity (same wording + `stat_cards`); batch cutoff fetch in `evaluate_eligibility`; LLM call/fallback metrics; QS failure graceful answer. |
| `go-Engine/services/aiagent/llm.go` | `ShadowEnabled()` (`RAG_SHADOW`). |
| `go-Engine/services/aiobs/obs.go` (new) + `obs_test.go` | Redacted JSON logs (`TRU_AI_OBS`), request-ID context, cache/LLM/shadow counters + ratios snapshot, token estimator, `ToolRecorder`, `Redact` scrub tests. |
| `go-Engine/services/aichat/aichat.go` | `AnswerWithEvents` split into v2 routing + `answerLegacy`; `legacyCollegeIntent` preserves deterministic college section pipeline/blocks; shadow launch on v2-handled responses; LLM fallback metric. |
| `go-Engine/services/aichat/shadow.go` (new) | Background legacy-v1 comparison when `RAG_SHADOW=true`; redacted `ai_shadow` log + counters, non-blocking. |
| `go-Engine/services/aichat/cache.go` | `AnswerCachedForUserWithEvents` (event-aware), cache status metrics + BYPASS for private/uncacheable. |
| `go-Engine/services/aichat/match.go` | Nil-safe college catalogue when DB not initialized (test safety). |
| `go-Engine/controllers/aichat/chat_controller.go` | Request ID + `X-Request-ID`, tool recorder, redacted structured request log, request metric. |
| `go-Engine/controllers/aichat/stream.go` | `X-Request-ID`, request ID in context, tool recorder, structured log on done/error/cancelled, BYPASS metric. |
| `go-Engine/controllers/college/health_controller.go` | Non-blocking 1.5s `ai` health section (mongo, qdrant alias→collection, embedder, breaker, metrics) added to `/api/health`. |
| `go-Engine/scripts/ai-golden/prompts.json`, `run.mjs`, `e2e.mjs`, `section-audit.mjs`, `edge-audit.mjs` (new) | 21 golden prompts + validator + v1/v2 compare; authenticated JWT E2E + parallel/security/cache checks; 47-prompt all-section audit with banned-wording/admin-field checks and cap assertions; 27-case edge audit (unknown/ambiguous colleges, geography, QS history/limits/comparisons, security, validation, API contracts, stream cache). |
| `go-Engine/services/aiagent/{intent,workflow,agentfirst_test}.go` + `services/aichat/aichat.go` (agent-first transform) | Planner-first routing for all non-trivial free-text queries (known-college sections included; section execution delegates to legacy deterministic builder via `get_college_section`); deterministic intent demoted to validation/fallback layer; coherence guard with strict structured-param equality (year/limit/country/city/region/`IsGlobalFiltered`) and known-college-vs-semantic misuse rejection; topic-only force-legacy guard retained. Unit tests for family mapping, param conflicts and hijack cases. |
| `go-Engine/services/aiagent/{intent,workflow}.go` + `services/aichat/{aichat,match}.go` (edge hardening) | Protected-acronym collision guard (MIT ≠ Monterrey; PSG/VIT owners allowed); unknown all-caps institution capture (KPRIET) routes deterministically; semantic-search acronym-absence guard falls back to honest not-found; topic-only prompts force clarify-college path; ambiguous IIT/NIT/IIIT/IIM clarification in legacy pipeline; same-country suggestions for not-found colleges (never random global matches); QS trailing-place validation (Atlantis → honest reply, no global-QS fallthrough); explicit historical years (1999), 3-digit limits with word-boundary regexes (`\d+`), extended country aliases; multi-edition QS comparison tables (`2026 vs 2027`, `last N years`, missing-edition note with `—` cells and natural year-list grammar); stream endpoint uses Redis answer cache. |
| `go-Engine/services/aichat/edge_cases_test.go`, `services/aiagent/workflow_edge_test.go` (new) | Unit coverage for protected acronyms, different-college cues, edge years/limits/countries, comparisons, unknown acronym capture and trailing-place extraction. |
| `go-Engine/scripts/ai-load/load.js` | k6 warm/cold/ratelimit scenarios with unique cookies/XFF, cache/status counters, p50/p95/p99 summary. |
| `University/app/tru-ai/page.tsx` | Added `'recommendation'` to `GLOBAL_TOPICS` (clears stale slug); removed Approved badges/QS-rank from onboarding & college_list renderers; natural loading/footer/country-error copy; table fallback `—`. |
| `go-Engine/services/aichat/{aichat,blocks,intent,country,cache,security}.go` (natural-output pass) | Hidden admin `status` from JSON; removed approved/pending from list/count/onboarding payloads and tables; rewrote LLM system prompt + planner tool descriptions + all hardcoded answers to natural assistant wording (no sources/database/verified/published/not-available); scrubbed scraped artifacts (`partial_list`, `sources consulted`, null) and mapped missing cells to `—`; structured program tables from `*_courses_detail`; level-aware row caps (70 single / 40 combined); departments/scholarships caps; Redis section cache for programs/departments/scholarships; stream endpoint now uses Redis answer cache; global-intent guard so "list colleges in India" is not hijacked by a fuzzy college name match. |
| `go-Engine/controllers/aichat/stream.go` | SSE endpoint now uses `AnswerCachedForUserWithEvents` (versioned cache + singleflight); logs real `cache_status`; no fake tool events on cache HIT. |
| `go-Engine/controllers/aichat/chat_controller.go` | Onboarding unknown-country error wording naturalized. |
| `go-Engine/services/aiagent/{workflow,llm,eligibility}.go` | Removed Status/Rank columns and admin/database wording from v2 answers/tables; natural eligibility notes; cleaned semantic-search snippets (no internal `College:|Section:` headers); natural planner descriptions. |
| `go-Engine/services/aichat/blocks_programs_test.go` | Updated for `—` placeholder/new summary; added cap tests (70 single / 40 combined), level-preference tests, departments/scholarships cap tests, banned-wording checks. |

---

## 9. Unresolved Blockers / Limitations (honest status)

- **No production access**: no production MongoDB/Qdrant/LLM credentials. All results above are local/synthetic on `tru-main`; do not treat as production benchmarks. Production canary (Task 5 execution) is **blocked/hold** pending explicit authorization.
- **LLM gateway latency**: college-section prose answers measured 3–16s locally (gateway/model bound); deterministic QS/list/eligibility/count paths are ms-level. If the gateway is slow/402, `DefaultLLMBreaker` opens after 3 failures for 60s and template/deterministic fallbacks keep chat online. Lowering prose latency requires production gateway/model tuning (not changed here).
- **Qdrant v2 coverage**: only the 21 `approval_status:"approved"` colleges are indexed (210 points = 21×10). Pending/unapproved rows are excluded by design. Re-run `go run ./cmd/ragv2-sync` after approvals/backfill to expand coverage.
- **Admission cutoff coverage**: structured `admissions.english_proficiency_requirements` covers IELTS overall/band for the subset that publishes it; GRE/GPA numeric cutoffs are mostly unpublished in catalog (rows remain `Unknown — verify official admissions page`); ambiguous/programme-specific values are deliberately treated as unknown rather than guessed.
- **Shadow scope**: `RAG_SHADOW` compares only requests actually handled by the v2 workflow (deterministic global/QS/list/personal/greeting/semantic); explicit college-section queries intentionally run the legacy pipeline directly to preserve existing blocks/facts and therefore are not shadow-compared by the workflow (their v1↔v2 parity was verified by the separate v1/v2 golden runs: identical block/row counts).
- **Heavy-section row caps are intentional**: large catalogues (e.g. 374 UG programmes) print at most 70 rows for a single-level query and 40 per table when all programme levels are returned together; departments/scholarships cap at 70. Full totals always appear in the stat cards/summary.
- **Section cache scope**: `programs` (UG/PG/PhD), `departments` and `scholarships` are cached per college+section in Redis; cache entries are invalidated by bumping `tru_ai:cache_version` (admin edits do this automatically). Other sections use the query-level answer cache on both JSON and SSE endpoints.
- **Unknown-college behaviour**: if a named college is not in the catalog at all (e.g. KPRIET), TRU AI honestly says it couldn’t find it and (a) suggests other colleges in the same country when one was named, or (b) asks the user to check the name / search another college. It never presents unrelated semantic matches as results. “MIT”-type acronyms are protected from derived-initialism collisions (e.g. Monterrey).
- **Metrics are per-process in-memory** (reset on restart); long-term retention/dashboards require scraping `/api/health` or shipping `TRU_AI_OBS` logs to the production log pipeline (not configured here).
- **Not executed**: production canary rollout, production rollback, production k6 with real auth tokens at 100k-student scale, real mobile-device Safari/Firefox matrix. Only Chromium via Browser Neo (desktop + emulated 375×812) and k6 local were executed.
