# TRU AI — Agentic RAG Migration Plan (single phase, checkpointed)

Date: 2026-12-24 · Status: **PLAN ONLY — no code changed yet**
Scope: `ui-backend/go-Engine` + `ui-backend/University` (canonical tree, verified — no root-level copies exist).

## 0. Baseline observed (2026-12-24)

| Fact | Value |
|---|---|
| Canonical tree | `ui-backend/go-Engine` (Go API :7500) + `ui-backend/University` (Next.js 16.1.1 :3000). No root-level `go-Engine/` or `University/`. |
| Go | go1.26.0; module `gobackend`; **no Eino, no Qdrant Go client** currently in `go.mod` |
| Existing AI code | `services/aichat` (10 files, ~4.1k LOC), `services/rag` (12 files, ~2.2k LOC), `controllers/aichat/chat_controller.go` (333) + `List/Save/Get/DeleteSession` in same pkg, `services/findfit`, `services/qsranking` (18 files) |
| Chat routes | `routes/aichat_routes.go`: `POST /api/ai-chat` (JSON response today, rate 200/min), `/countries`, `/onboarding`, `/sessions` CRUD, `POST /api/admin/ai-chat/reindex` |
| Frontend | `University/app/tru-ai/page.tsx` (~2.3k+ lines) calls JSON endpoints; renders `blocks` (stat_cards, table, chart, list), mic/voice, history, onboarding |
| Mongo | `tru-main`, **77 collections** (not yet classified in this plan — checkpoint 1 deliverable) |
| Qdrant | :6333 up; 3 legacy collections: `colleges_all_v1` (1,428), `colleges_v1` (21), `course_sections_v1` |
| Ollama | :11434 up, `mxbai-embed-large` 1024 dims; LLM gateway :20128 (`RAG_LLM_MODEL=codex/gpt-5.6-sol`) |
| Baseline tests | `go test ./services/aichat ./services/rag` → **32 pass** |
| Tooling | `go`, `pnpm`, `mongosh`, `redis-cli`, `hey`, `k6` available; not a git repo (backups required before edits) |

Ready to start: **yes**. No credentials or prod access are needed for checkpoints 1–7; production cutover (checkpoint 9) needs deploy authorization.

## 1. What to install / set up first (Checkpoint 0)

1. **Backup snapshot**: tar the two canonical dirs + `mongodump` metadata (indexes only, no data copy needed for dev) to `/tmp/opencode/backup-<ts>/`.
2. **Pin dependencies** (verified available on proxy):
   - `github.com/cloudwego/eino v0.9.24` (latest stable; verify `compose`/`components` APIs against official docs before pinning sub-imports)
   - `github.com/qdrant/go-client v1.21.0` (replace raw HTTP calls in `services/rag/qdrant.go` only after parity)
   - `golang.org/x/sync` already indirect → make direct (`errgroup`)
   - Keep Mongo driver `v1.13.1` for this pass (v2 migration is a separate risk; do not mix)
3. **New config** in `go-Engine/.env` + `config/` (all default-off):
   `AI_AGENT_V2=true|false`, `QDRANT_COLLECTION_V2=tru_college_sections_v2`, `QDRANT_ALIAS=tru_sections_current`, `RAG_SHADOW=true`, `AI_STREAM_V2=true`, `RAG_SYNC_BATCH=16`.
4. **Package skeleton** (compiles, no behavior change):
   - `services/aiagent/{intent,router,tools,workflow,assembler,llm}.go`
   - `services/ragv2/{schema,mongo_repo,qdrant_repo,indexer,reconcile,coverage}.go`
   - `services/qshistory/{repo,schema}.go` (rankings edition read model)
   - `controllers/aichat/stream.go` (SSE v2 handler, flag-gated)
5. **Test harness**: `scripts/ai-golden/` (seed queries + expected blocks/tools), `scripts/ai-load/` (k6 or hey profile), feature-flag switch for A/B.

## 2. Checkpoints (ordered, each ends green)

### CP-1 — Audit & contracts (read-only)
- Inventory all 77 Mongo collections → classify: public-semantic / public-structured / private-user / operational / excluded, with fields, indexes, access rules. Output: `TRU-AI-COLLECTION-MATRIX.md`.
- Trace current `/api/ai-chat` request/response JSON + all frontend block schemas in `app/tru-ai/page.tsx` and renderers; freeze as contract fixtures (`services/aichat/testdata/*.json`).
- List every AI/QS route + middleware + auth source (`X-User-*` from `middleware/auth.go`), cite exact paths/lines.
- Record baseline latency (p50/p95) and payload sizes for 12 golden prompts; run `go test ./...` and `pnpm tsc --noEmit`.
- **Gate:** matrix + contract fixtures + baseline numbers committed to docs.

### CP-2 — Data indexes (Mongo-first, Qdrant derived)
- Mongo: verify/add indexes for QS ranking history (unique `edition+type+subject/region+institution_id`, query indexes on year/rank/geography), college canonical id + slug lookup, outbox/checkpoint collection.
- Qdrant v2 schema: one versioned collection `tru_college_sections_v2`, payload indexes (`college_id`, `slug`, `country`, `city`, `section`, `source_version`, `embedding_version`, `approval_status`), stable point IDs `(college_id, section, chunk)`. Approved-only filter at write **and** read.
- Exclude: users, auth tokens, test results, applications, chat history, private profiles.
- **Gate:** schema doc + idempotent backfill of approved colleges into v2 collection; coverage report (Mongo vs Qdrant) with zero unapproved points.

### CP-3 — Eino orchestration (flag-gated inside `aichat.Answer`)
- Typed `Intent` struct (topic, college resolution, filters, year/edition, constraints, format pref, needs_auth, ambiguity).
- Deterministic fast paths: exact college lookup, section blocks, `count`, `top` (QS exact from Mongo, no LLM), greetings/refusals (preserve `intent.go`/`security.go` behavior).
- Bounded Eino workflow for complex queries: `intent → (resolve college ∥ fetch public data ∥ [auth] fetch minimal profile) → eligible requirement compare → blocks → LLM prose`. Tools are typed functions with schemas, timeouts, context cancellation, `errgroup` bounded fan-out, retries for transient errors, simple circuit breaker for LLM/embed. No model-generated DB queries.
- LLM adapter preserved (`RAG_LLM_BASE_URL` gateway, Ollama embeddings); fallback template path unchanged.
- **Gate:** golden matrix passes both via `AI_AGENT_V2=false` and `true`; parities documented; unit tests for tool auth, intent routing, guest-private refusal.

### CP-4 — Security, auth, scoping, caching
- Identity only from validated server-side auth; guests asking personal data → sign-in prompt.
- Public vs private cache key isolation in `services/aichat/cache.go` (user-scoped keys or no caching for private results); bump schema suffix for changed answers.
- Prompt-injection boundary: retrieved text in `<verified_facts>` untrusted wrapper; output redaction unchanged; never leak tool args/internal names.
- **Gate:** security tests: cross-user isolation, prompt injection in seeded college text, no secrets in logs/responses.

### CP-5 — Streaming v2 contract
- New `POST /api/ai-chat/stream` (or `Accept: text/event-stream` on same route) emitting versioned SSE: `request_start`, `tool_start`, `tool_end`, `tool_error`, `answer_delta`, `blocks`, `done`, `error`, `cancelled`; IDs `request_id`/`tool_call_id`, safe messages only. Cancellation on client disconnect (`r.Context()`); no duplicate blocks on reconnect/retry.
- Frontend `tru-ai/page.tsx`: progress strip using **actual** events (Understanding → Retrieving profile → Searching QS rankings → Comparing admission requirements → Preparing charts), Abort button, partial-error rendering, mobile + a11y, existing block renderers untouched; fallback to legacy JSON when flag off.
- **Gate:** contract tests (SSE shape), Playwright/Neo visual check, abort test, duplicate-render test.

### CP-6 — Sync, reconciliation, QS history
- Durable outbox/reconciliation worker for college approve/edit/delete (delete/reject removes points; stale vectors pruned), embedding/version migration via new collection + alias cutover (`tru_sections_current`), checkpoints + retries.
- QS: retain every edition immutably; latest *published* edition default; explicit `year=2026` works forever; ties/bands/missing preserved.
- **Gate:** idempotent re-run test, simulate approval change/delete, missing-year + historical-year tests, coverage report.

### CP-7 — Performance, observability, tests
- Measurements: first progress, first token, complete p50/p95/p99, error rate, tool durations, cache hit ratio, LLM cost per reply; tune batch/pool/indexes from data only.
- Structured logs (redacted), request/trace IDs, metrics endpoint or `/api/health` ai section (qdrant/mongo/embed/LLM circuit states), alerts documented.
- Test suites: unit, contract, integration (Mongo/Qdrant local), live parity, k6 load (cold + warm, realistic concurrency), e2e; record measured results separately from "passing unit tests".

### CP-8 — Rollout & rollback (not executed without authorization)
- Shadow compare old vs new (`RAG_SHADOW=true`) on golden prompts; canary flag % → 100%; keep legacy path & old Qdrant collections intact; alias rollback + `AI_AGENT_V2=false` instant rollback; runbook in docs.

## 3. Key file-by-file map

| Area | Files |
|---|---|
| Orchestration | `services/aichat/aichat.go` (delegate to `services/aiagent`), `services/aiagent/*.go` (new), `routes/aichat_routes.go`, `controllers/aichat/chat_controller.go`, new `controllers/aichat/stream.go` |
| Blocks/format | `services/aichat/{blocks.go,intent.go,match.go,country.go,security.go,cache.go,history.go,sync.go}` (preserve outputs, audit BSON variants) |
| RAG | `services/rag/*.go` → thin wrappers or replaced by `services/ragv2/*`; legacy kept for shadow until cutover |
| QS | `services/qsranking/*`, `controllers/qsranking/*`, `routes/qs_ranking_routes.go` — read-only exact paths preserved; history indexes/repo added |
| Config | `main.go` (start reconciliation, flag), `config/*`, `go.mod`/`go.sum`, `.env` (new keys) |
| Frontend | `University/app/tru-ai/page.tsx` (+ `components/admin/QSRankingData.tsx`, `app/admin/rag/page.tsx`, `app/all-university/QSRankingDirectory.tsx` untouched unless QS API shape changes) |
| Docs/scripts | this plan, `TRU-AI-COLLECTION-MATRIX.md`, `scripts/ai-golden/`, `scripts/ai-load/` |

## 4. Decisions/blockers to confirm before CP-3
1. Production Mongo/Qdrant/LLM access is **not** available here — all work verified on local `tru-main` + local Qdrant/Ollama; label as synthetic/staging.
2. LLM gateway credits have hit 402 before; plan keeps deterministic/template path and circuit breaker so chat stays up without LLM credits.
3. Qdrant v2 embedding stays `mxbai-embed-large` (1024); if model changes, re-embed via new versioned collection, never overwrite.

## 5. Definition of done
- All golden prompts (10 college topics, QS 2026/historical/missing/ties, location filters, aliases, ambiguity, guest/auth, cross-user, cancellation, partial failures) pass on v2 with legacy parity.
- `go build ./...`, `go vet ./...`, `go test ./...`, `npx tsc --noEmit` clean; frontend visually verified in Browser Neo.
- Coverage report: 0 unapproved points, 0 stale/orphan mismatches unexplained; measured latency recorded.
- Rollback rehearsed (`AI_AGENT_V2=false`, alias revert).
