# UI-Backend Rebuild Plan — College Search, Pie Chart, College Details

Status: **v2 (re-verified against the rebuilt `ui-backend` folder)**
Scope: `ui-backend/University` (Next.js) + `ui-backend/go-Engine` (Go API) + the Python contract they depend on.
Audience: whoever rebuilds this. Every claim below was read from the current files, not remembered.

---

## Part 0 — What changed in the rebuilt folder, and what did not

### 0.1 Diff summary

| Area | Status | Evidence |
|---|---|---|
| College data pipeline (`detail_pipeline.go`, `durable_pipeline.go`, `section_updater.go`, `db_cache.go`) | **UNCHANGED** | same line numbers: `monitorDurableRuns` at `detail_pipeline.go:114`, `fullCollegeBundleComplete` at `:225`, `sectionForFullCollegeFile` at `:253`, `pipelineTaskSpecs` at `durable_pipeline.go:74` |
| `college-details/[name]/page.tsx` | **UNCHANGED** | still 4861 lines; `usedScraper` at `:784`, Go fallback at `:1178`, `fetchFileDirectly` at `:1329`, WS at `:1547`, blocking loader at `:1795` |
| `app/page.tsx` (pie chart host) | **UNCHANGED** | `PIPELINE_SECTION_TOTAL = 13` at `:16`, `startSerpPoll` at `:172`, WS at `:229` |
| `SearchModal.tsx` | **UNCHANGED** | validate at `:130`, check-or-start at `:153` |
| `PieChartSection.tsx` | **UNCHANGED** | `extractTopStatistics` at `:438`, dead Serper fallbacks at `:127` and `:376` |
| Admin / super-admin layer | **NEW** | `middleware/super_admin.go`, `models.User.AdminType` (`:5-10`), `/api/admin-management/*`, `app/admin/admin-management`, `lib/admin-api.ts`, `lib/fetch-wrapper.ts`, `hooks/useAuditLogger.ts` |
| Force-pipeline endpoint | **NEW** | `services/college/detail_pipeline.go:87`, `controllers/admin/pipeline_controller.go:16`, route `routes/admin/college_routes.go:17` — **no UI calls it yet** |
| Tests | **NEW** | `super_admin_test.go`, `admin_management_controller_test.go`, `durable_pipeline_test.go`, `detail_pipeline_test.go`, `jwt_test.go`, `password_reset_test.go` |
| `go build` for app packages | **GREEN** | `go build . ./services/... ./controllers/... ./routes/... ./models/... ./middleware/...` → exit 0. Only `scripts/` fails (duplicate `main`, pre-existing, unrelated). |

### 0.2 Verdict

**The previous plan is still 100% valid.** Every defect in Part 2 is present, at the same line numbers. The rebuild changed the *authorization* layer, not the *data* layer.

Six additions are required because of the new auth layer — they are marked `[NEW-AUTH]` throughout this document.

### 0.3 Verdict per surface

| Surface | Same changes needed? | What is new |
|---|---|---|
| `SearchModal.tsx` | **Yes** — 5 items, §5.1 | none (still no auth) |
| `PieChartSection.tsx` + `app/page.tsx` | **Yes** — 8 items, §5.2 | none |
| `college-details/[name]/page.tsx` | **Yes** — full rewrite, §5.3 | `approval_status` banner for `pending` / `404` for `rejected` |
| Go college pipeline | **Yes** — same 12 defects | `ForceCollegePipeline` exists but has no caller; new force endpoint is super-admin only |
| Admin college page | **Yes** — and one extra bug | reads a Python endpoint that does not exist (`app/admin/college/[name]/page.tsx:56`) |
| Ingest security | **New work** | default `INTERNAL_API_KEY`, no auth on `POST /api/ingest/college` |

---

## Part 1 — How it works today (end to end)

### 1.1 Search → pipeline claim

```
SearchModal.tsx:130   POST :7000 /api/college/validate        → Groq normalizes "KPRIET"
SearchModal.tsx:153   POST :7000 /api/college/check-or-start  → claims durable pipeline
```

`CheckOrStart` (`controllers/college/search_controller.go:113`):

1. Mongo `GetCollegeFromCache()` — regex over `college_name` / `search_aliases`
2. Groq `ValidateCollegeName()` → canonical name + country
3. `GetCollegeFromCache()` again under the canonical name
4. `ensureDurablePipeline()` (`durable_pipeline.go:136`) → `pipeline_runs` + **18** `pipeline_tasks` via `$setOnInsert`
5. If a run is already active → return `202` with cached data
6. Otherwise `StartScrapingFlowSync()` (synchronous Serper phase 1)
7. Respond `{college_name, country, basic_info, files, pipeline_started, pipeline_already_running, pipeline_id, stream_url}`

`stream_url` is built at `search_controller.go:99` as `/ws/college-details/<escaped name>`.

`SearchModal.tsx:166-188` then writes `sessionStorage._streaming_college` + `_streaming_pipeline_id`, calls `onPipelineStarted(...)`, and closes immediately.

### 1.2 Producer side — where sections are actually born

```
Go dispatch loop (1s) → RabbitMQ → Python worker
Python worker → save_section_result_to_minio()  (browseros_academic/storage/college_tracker.py:335)
                  ├─ MinIO  Fullcollgeslist/<Country>/2026/<slug>/<section>.json
                  ├─ MinIO  status.json   (PENDING / RUNNING / COMPLETED / PARTIAL)
                  └─ ✗ NO HTTP call to Go
```

The Go API **guesses** what was produced by watching the disk.

### 1.3 Consumer side — the 5-second poll

```
pipelineMonitorLoop (detail_pipeline.go:95, interval 5s)
  └─ monitorDurableRuns (:114)
       ├─ Find runs where status ∈ {queued, running, tasks_complete}
       ├─ indexFullCollegeBundles(year)  → glob Fullcollgeslist/*/2026/*
       └─ ingestFullCollegeBundle (:280)
            ├─ os.ReadDir + os.ReadFile EVERY file, EVERY 5s
            ├─ sha256 → skip unchanged
            └─ UpdateSectionAndFileInCacheForPipeline(...)
```

`UpdateSectionAndFileInCacheForPipeline` (`section_updater.go:256`) then:

```
Mongo $set  serper_sections.<section>            (:396-411)
Mongo $set  files.<filename>
Mongo FindOne(WHOLE DOC)                          (:429)
Redis SET   college:<name>  (WHOLE DOCUMENT)      (:448)
WS          {type:"scraping_update", update_type:"section_complete",
             data:{section, filename, pipeline_id, data}}   (:466)
```

The same block exists **twice**: `UpdateSectionAndFileInCache` at `:207-239` and `UpdateSectionAndFileInCacheForPipeline` at `:429-466`. Both do the whole-document re-read and whole-document Redis write.

### 1.4 College details page

`fetchCollegeDetails()` (`page.tsx:778`):

1. `SCRAPER_API_URL/api/find-college` — `serp.py:289` returns **only** `{normalized.json, serper.json}`
2. `usedScraper` is set only when keys contain `*_all.json` or `raw.json` (`page.tsx:793`) — serp.py never produces those, so **`usedScraper` is always `false`**
3. The Go branch (`page.tsx:1178`) then reloads everything from Mongo
4. `fetchFileDirectly` (`page.tsx:1329`) calls `/api/file`, which is **410 Gone** (`serp.py:328-332`)

Net effect per load: ~20 states are set to empty arrays (`:980-1005`), then overwritten. Visible flicker.

WS handler (`page.tsx:1528-1636`):

```ts
if (data.update_type === "section_complete") {
  setScrapingStatus(`Update received: ${sectionName}`);
  fetchCollegeDetails(true);      // ← re-downloads the ENTIRE document
}
```

Rendering gate (`page.tsx:1795`):

```tsx
if (loading) return <div className="loading-container">… Loading College Data …</div>;
```

There is **no per-section state anywhere in the UI**.

### 1.5 Pie chart

`app/page.tsx:229` opens a second WebSocket from the same `stream_url`.

- `section_complete` → `completedFiles.add(filename)`, `doneCount = min(size, 13)` (`:299`)
- `phase1_complete` → renders the chart from Serper data (`:310-330`)
- `pipeline_complete` → final `GET /api/college-statistics` (`:247`)

`PieChartSection.extractTopStatistics` (`:438-500`) reads `files['student_statistics.json']`, `files['scholarships.json']`, `student_statistics_detail`, `faculty_staff_detail`, plus 5 legacy fallbacks. It needs exactly **four numbers**:

| Slice | Source |
|---|---|
| UG / PG / PhD | `student_statistics.json → student_demographics_last_3_years[0]` |
| Faculty / staff | `faculty_staff_detail.total_faculty` |
| Scholarships | `scholarships.json` count |
| Total | derived |

So the pie chart depends on exactly two sections: `student_stats` and `official.scholarships`.

### 1.6 Why sections appear one by one

Not a designed feature. Ordering is **file mtime order**:

| Fact | Evidence |
|---|---|
| Each scraper writes its own file at its own pace | independent subprocess per mode (`html/allinone.go:1616`) |
| A 5 s goroutine hash-diffs the folder | `detail_pipeline.go:95-112` |
| Each new file emits one WS event | `section_updater.go:466` |
| Browser refetches the whole document per event | `page.tsx:1574` |

There is no queue position, no ETA, no per-section status. `scrapingStatus` is a single string overwritten by whichever file landed last.

---

## Part 2 — Defects (17 core + 6 auth-related)

| # | Defect | Evidence | Impact |
|---|---|---|---|
| 1 | Push API exists, never called by Python | `/api/ingest/section` at `stats_controller.go:390`; zero `.py` callers | Breaks across hosts/pods; 5 s latency floor; O(runs × files) I/O |
| 2 | Whole-document re-read + rewrite per file | `section_updater.go:429`, `:448` (and duplicated at `:207`, `:226`) | 13 files → 13 full doc reads + 13 full JSON serializations |
| 3 | Whole-document refetch per section on client | `page.tsx:1574`, `:1583`, `:1592` | 13 sections → 13 full downloads; races when files land together |
| 4 | Global blocking loader, no per-section state | `page.tsx:1795` | Nothing renders until first full doc; "wait" text not tied to a section |
| 5 | `pipeline_complete` unreachable | `detail_pipeline.go:225` requires `online.json` + `alumni.json`; `merger.py:1921-1929` deletes them | Stuck on "Scraping detailed info…" until the timeout kill-switch |
| 6 | Failed task emits no event | `durable_pipeline.go:308-316` sets `failed`; only timeout broadcasts `pipeline_error` (`detail_pipeline.go:133`) | One DLQ'd task = silent hang |
| 7 | Section-key collisions | `detail_pipeline.go:253-278`: `ug/pg/phd/departments/online → "programs"`; `about/studentstats → "basic_info"` | `serper_sections.programs` keeps whatever landed last |
| 8 | Single-process in-memory WS hub | `services/realtime/websocket_service.go:343` | Second replica loses events; fans out to all countries + all admins |
| 9 | No snapshot when data is absent | `websocket_controller.go:298` | Visitor arriving early sees a silent socket |
| 10 | Dead frontend paths | `serp.py:289-305`, `serp.py:328-332`, `page.tsx:1329` | ~250 lines dead; 4 guaranteed HTTP 410s per refetch |
| 11 | `usedScraper` always false → double render | `page.tsx:793` vs `serp.py:303` | Empty states written then overwritten |
| 12 | `pipeline_id` filter bypassable | `page.tsx:1562` — empty `pipeline_id` passes | False completion events accepted |
| 13 | Hardcoded country | `page.tsx:1874-1877` sends `country:"India"` | UK/US college analysed as Indian |
| 14 | Three declared sources of truth | `lib/config.ts:3-14` | No single owner of college data |
| 15 | Open WS | `websocket_controller.go:19` `CheckOrigin: true` | Any origin can subscribe |
| 16 | Progress total is wrong three ways | `app/page.tsx:16` (13) vs 18 tasks (`durable_pipeline.go:94-106`) vs 15 filenames (`detail_pipeline.go:240-251`) | Progress bar can never be correct |
| 17 | `[NEW-AUTH]` Super-admin verification hits Mongo on every request | `middleware/super_admin.go:34` | A polling admin dashboard will hammer Mongo; needs a short-TTL cache if you add live polling |

### 2.1 `[NEW-AUTH]` Six additions caused by the new auth layer

**A1 — Approval gates visibility, but the college pipeline ignores it.**
`models/college.go:59` has `approval_status`. The new admin flow can set `pending` / `approved` / `rejected`. `GetCollegeStatistics` (`stats_controller.go:26`) returns the document **regardless of status** — an unapproved college is publicly readable. Decide and enforce:

```
public  : approval_status == "approved"            → full manifest
public  : approval_status == "pending"             → manifest + "under review" banner, sections visible
public  : approval_status == "rejected"            → 404
admin   : any status
```

**A2 — `ForceCollegePipeline` is wired but unreachable.**
`detail_pipeline.go:87` + `routes/admin/college_routes.go:17` (`POST /api/admin/college-pipeline/force`, super-admin only) + `controllers/admin/pipeline_controller.go:16`. No UI calls it. In the new model this should become **per-section retry**, not whole-pipeline force:

```
POST /api/college/{slug}/retry   {section_key}      (admin)
super-admin only for pipeline-wide reset
```

**A3 — Audit trail must cover section operations.**
`hooks/useAuditLogger.ts` / `lib/audit-trail.ts` exist. Section retries, approvals and pipeline resets must be recorded with `college_slug`, `section_key`, actor and reason.

**A4 — The admin college page reads a Python endpoint that does not exist.**
`app/admin/college/[name]/page.tsx:56` fetches `${SERPER_API_URL}/api/college-statistics`. `serp.py` defines no such route (its routes are only `/api/check-or-start`, `/api/find-college`, `/api/serper-status/<slug>`, the 410 legacy block, `/api/health`). It must move to the Go API in the rebuild.

**A5 — The internal ingest key has a known default.**
`stats_controller.go:392-394` falls back to `"default-internal-key"`, and `go-Engine/.env` sets `INTERNAL_API_KEY=default-internal-key`. Anyone can inject arbitrary section payloads into `POST /api/ingest/section`. The rebuild must refuse to boot in non-development mode when the key is missing or equals the default.

**A6 — College routes have no auth at all.**
`routes/college/college_routes.go:11-33` registers every college endpoint on the root router with no `AuthMiddleware`; only `/api/admin/*` and `/api/admin-management/*` are protected. That is correct for public reads, but `POST /api/ingest/college` (`:14`) is a write in the same open group — it is guarded only by A5. Keep the read/write split explicit in the rebuild.

---

## Part 3 — Target architecture

Core principle: **the producer states what it produced; the server stores it per section; the client renders per section.** `/api/ingest/section` already exists and is already authenticated with `X-Internal-API-Key` — it is the hook point, not a new API.

```
Python scraper ──► POST /api/internal/section  (X-Internal-API-Key)
                     {slug, country, year, section_key, status,
                      record_count, duration_ms, error, payload}
                            │
                            ▼
                  SectionWriter (single writer)
                    1. validate key + status
                    2. college_sections.upsert (version-guarded)
                    3. colleges.$set sections.<key>, $inc version → v42
                    4. Redis HSET manifest + SET section
                    5. PUBLISH college:<slug>:events
                            │
                            ▼
                  WS Gateway (N replicas, stateless)
                    SUBSCRIBE college:*:events → local sockets
                            │
                            ▼
                  Browser: manifest → 14 skeletons
                           delta v42 → patch ONE section
                           lazy GET section payload on tab view
```

### 3.1 MongoDB

**`colleges`** — small header document (~5 KB)

```json
{
  "college_slug": "psg-college-of-technology",
  "college_name": "PSG College of Technology",
  "aliases": ["PSG", "PSG Tech"],
  "country": "India", "year": 2026, "approval_status": "approved",
  "header": { "short_name": "...", "established": 1951, "website": "...",
              "about": "...", "location": "...", "institution_type": "..." },
  "sections": {
    "official.ug":           {"status":"done","records":42,"version":7,"updated_at":"...","duration_ms":184000},
    "official.scholarships": {"status":"running","started_at":"...","version":0},
    "portals.qs":            {"status":"skipped","reason":"no QS profile"},
    "student_stats":         {"status":"failed","error":"timeout after 900s","version":3}
  },
  "counts":   { "done": 6, "failed": 1, "total": 14 },
  "pipeline": { "run_id": "...", "status": "running", "started_at": "..." },
  "version": 42
}
```

**`college_sections`** — one document per section

```json
{ "college_slug":"...", "section_key":"official.ug", "version":7,
  "status":"done", "record_count":42, "source":"official",
  "duration_ms":184000, "error":null, "updated_at":"...",
  "payload": { "courses": [] } }
```

Indexes: `{college_slug:1, section_key:1}` unique; `colleges.college_slug` unique.

**`section_events`** — audit + ETA input, TTL 30 days.

Keep `pipeline_runs` / `pipeline_tasks`. Retire `serper_sections.*` and `files.*` (that is the collision + double-read source) after a 30-day read-only mirror period.

### 3.2 Redis

```
HSET    college:<slug>:manifest   __header → json, __meta → json, <section> → json
EXPIRE  college:<slug>:manifest   604800
SET     college:<slug>:section:<key>  json(payload)   EX 604800
PUBLISH college:<slug>:events         {"v":42,"key":"official.ug","status":"done","records":42}
```

Rules:
- Redis is a cache and a bus, never the source of truth. Miss → Mongo → repopulate.
- Never write the whole college document into Redis again.
- `CheckOrStart` must read the same manifest path (`db_cache.go:18` reads Mongo only; `stats_controller.go:97` reads Redis first — pick one, use manifest).

### 3.3 Canonical section keys (freeze first)

```
official.ug  official.pg  official.phd  official.departments
official.scholarships  official.events  official.facilities
official.admissions  official.alumni  official.onlinecourses
placement  student_stats  about  studyportals
portals.qs  portals.the  portals.shiksha  portals.collegedunia
```

Status enum: `pending | queued | running | done | partial | failed | skipped`

### 3.4 Applicability matrix (replaces `fullCollegeBundleComplete`)

| Section | Applies when | Required |
|---|---|---|
| `official.ug`, `official.pg`, `official.phd`, `official.departments`, `official.admissions` | always | **yes** |
| `official.scholarships`, `official.events`, `official.facilities`, `official.alumni`, `official.onlinecourses` | always | no |
| `placement`, `student_stats`, `about` | always | **yes** |
| `portals.shiksha`, `portals.collegedunia` | country == IN | no |
| `portals.qs`, `portals.the` | always | no |
| `studyportals` | country ∈ {IN, GB, US, AU, DE, NL} | no |

Completion rule:

```
run terminal  ⇔ every applicable section ∈ {done, partial, failed, skipped}
run completed ⇔ terminal AND no required section is failed
run failed    ⇔ terminal AND some required section is failed
```

No file checks. No 45-second stability window. No `online.json` / `alumni.json` requirement.

### 3.5 REST contract

```
GET  /api/college/{slug}/manifest
     → 200 Manifest           ETag: "v42"   (304 supported)
     → 404 unknown / rejected

GET  /api/college/{slug}/section/{sectionKey}?v=42
     → 200 {key, version, status, payload}
     → 202 {status:"pending"|"running", started_at, eta_seconds}   ← the real "please wait"
     → 409 {error:"version mismatch", current_version:43}

GET  /api/college/{slug}/pipeline
     → {run, tasks:[{key,status,attempt,started_at,error}], eta_seconds}

POST /api/internal/section         (X-Internal-API-Key)
     {college_slug, college_name, country, year, section_key,
      status, record_count, duration_ms, error, payload}
     → 200 {version}                (idempotent; rejects version < stored)

POST /api/internal/run-complete    (X-Internal-API-Key)
     {college_slug, pipeline_id}     → evaluated by the matrix, not the filesystem

POST /api/college/{slug}/retry     {section_key}    [NEW-AUTH] admin
POST /api/admin/college-pipeline/force              [NEW-AUTH] super-admin (existing, keep)
```

### 3.6 WebSocket contract

`ws://…/ws/college-details/{slug}?pipeline_id=…`

Always send a snapshot on connect, even with zero data:

```json
{
  "type": "snapshot",
  "college_slug": "psg-college-of-technology",
  "version": 42,
  "header": { },
  "pipeline": { "id":"...", "status":"running", "done":6, "total":14, "eta_seconds":420 },
  "sections": {
    "official.ug":           {"status":"done","records":42,"version":7},
    "official.scholarships": {"status":"running","started_at":"...","version":0},
    "portals.qs":            {"status":"pending","version":0},
    "student_stats":         {"status":"failed","error":"timeout","version":3}
  }
}
```

Then deltas only:

```json
{"type":"section","key":"official.scholarships","status":"done","records":128,"version":43}
{"type":"pipeline","status":"completed","version":58}
{"type":"heartbeat","version":43}
```

Client rules:
- Patch one section. Never refetch the manifest for a normal delta.
- `incoming.version > local.version + 1` → missed events → refetch manifest.
- Reconnect with exponential backoff 1 s → 30 s + jitter; expect a snapshot.
- Server closes 1013 if the send buffer overflows.
- Remove the `pipeline_id` bypass: a delta without `pipeline_id` is valid for the current slug only.
- `[NEW-AUTH]` college-details WS stays public read-only; `/ws/admin` keeps `?token=` validation (`websocket_controller.go:131`). Optional `?token=` on college-details should only *raise* privileges (show rejected/pending), never be required.

### 3.7 `[NEW-AUTH]` Visibility model

```
approval_status   public manifest              admin
approved          full                         full
pending           "under review" banner        full
rejected          404                          full
```

The banner is driven by the manifest, not by a separate fetch.

---

## Part 4 — Build order

| Phase | Work | New / changed files | Exit criteria |
|---|---|---|---|
| **0** (0.5 d) | Freeze the contract | `plan.md` §3.3-3.6, `lib/types/college.ts`, `services/college/section_model.go` | Both sides compile against one key list |
| **1** (1 d) | Mongo schema + backfill | new `services/college/section_store.go`, `scripts/backfill_college_sections.py` | Every existing college has `sections{}` + `college_sections` rows |
| **2** (1.5 d) | SectionWriter + internal endpoints | new `section_ingest.go`; rewrite `controllers/college/stats_controller.go:390-477` | Same payload twice → same version; stale version rejected |
| **3** (1 d) | Read APIs + Redis projection | new `manifest_controller.go`, `section_controller.go`, `section_cache.go`; rewrite `db_cache.go:18` | Manifest p95 < 20 ms warm |
| **4** (1 d) | WS gateway + Redis Pub/Sub | new `services/realtime/ws_gateway.go`; rewrite `websocket_controller.go:272-334` | Two replicas: client on A receives event produced via B |
| **5** (0.5 d) | Python hook | `college_tracker.py:335` add `_post_section()` behind `PUSH_SECTIONS=true`; thread `PIPELINE_ID`/`COUNTRY` through `master_runner.py` | Poller disabled, sections still arrive |
| **6** (2.5 d) | Frontend rewrite | new hooks + `SectionGate` + page shell; delete `page.tsx:778-1486` | Cold college paints in < 500 ms with skeletons |
| **7** (1 d) | Completion, ETA, retry, timeout | `pipeline_state.go`; `TASK_TIMEOUT_MINUTES`, `PIPELINE_TIMEOUT_MINUTES` | DLQ'd task flips run to `failed` with a reason; UI offers Retry |
| **8** (1 d) | `[NEW-AUTH]` approval gating + audit | visibility rule in manifest controller; audit entries for retry/force | Rejected → 404 publicly, visible to admin |

### Delete, do not port

| File | Action |
|---|---|
| `services/college/detail_pipeline.go:95-372` | Delete after phase 8. Keep a 60 s `reconcileFromDisk()` safety net for 2 weeks. |
| `services/college/section_updater.go:396-471` and `:207-239` | Replace with `section_ingest.go`. The whole-doc re-read must not survive. |
| `services/college/db_cache.go:18` | Rewrite as a manifest read. |
| `college-details/[name]/page.tsx:778-1486` | Delete. |
| `serp.py` as a data source for the details page | Not needed. `/api/file` is already 410. |
| `app/admin/college/[name]/page.tsx:56` | Retarget from `SERPER_API_URL` to the Go manifest API. |

---

## Part 5 — The three surface areas, as task lists

### 5.1 Search modal (`components/home/SearchModal.tsx`, 413 lines)

Keep:

- `validate` → `check-or-start` sequence (`:130`, `:153`)
- canonical-name resolution (`:163-164`)
- `sessionStorage._streaming_college` / `_streaming_pipeline_id` (`:170-171`)

Change:

1. `check-or-start` should stop returning the `files` blob — it is `{}` from `serp.py` anyway. Return `{college_name, country, pipeline_id, stream_url}` only.
2. `:126` default `vCountry = selectedCountry || 'India'` — must be `''` and the search blocked until a country is chosen, or resolved by `validate`. This is the same hardcode as defect 13.
3. `fetchRecentColleges` (`:94`) pulls the **entire** `/api/all-colleges` list to show 6 items. Replace with `GET /api/colleges/recent?limit=6`.
4. `:101-102` hardcodes `files_completed: 1, total_files: 13`. Drive it from the real manifest count.
5. `countriesnow.space` (`:65`, `:80`) is an external network dependency used for the country/city dropdown. Use the Go `/api/countries` list and drop the city autocomplete, or accept the dependency explicitly.

Result: modal returns in < 300 ms and never depends on Python.

### 5.2 Pie chart (`components/home/PieChartSection.tsx` + `app/page.tsx:215-378`)

Today it needs the whole college document and six legacy shape fallbacks (`:438-500`).

Target: the pie chart subscribes to **two sections** and needs **four numbers**.

1. New `GET /api/college/{slug}/summary` → `{ total, ug, pg, phd, staff, scholarships }`, computed server-side from `student_stats` + `official.scholarships`.
2. `extractTopStatistics` (`:438-500`, ~60 lines of fallbacks) collapses to a single typed read.
3. `app/page.tsx:16` — delete `PIPELINE_SECTION_TOTAL = 13`. Use `manifest.pipeline.done / manifest.pipeline.total`, which the server computes from the applicability matrix.
4. `app/page.tsx:172-212` — delete `startSerpPoll` (it polls `find-college` with an upper-cased slug and duplicates the WS).
5. WS handler: on `section` delta, only call the summary endpoint when `key ∈ {student_stats, official.scholarships}`.
6. Render per-slice skeletons: "Student statistics pending", "Scholarships pending", instead of one global spinner.
7. `:127` and `:376` — delete the `SERPER_API_URL` fallbacks; `serp.py` has no `/api/countries` or `/api/colleges-by-country`.
8. `PieChartSection.tsx:392` placeholder `_streaming: true` path — replace with manifest `status: "pending"`.

### 5.3 College details (`app/college-details/[name]/page.tsx`, 4861 lines)

Target structure:

```
lib/types/college.ts                 SectionKey union, SectionStatus, Manifest, SectionPayload
lib/api/college.ts                   getManifest, getSection, retrySection
hooks/useCollegeManifest.ts          manifest + WS reducer + version-gap recovery
hooks/useCollegeSection.ts           lazy payload fetch keyed by (slug, key, version)
hooks/useCollegeSocket.ts            backoff reconnect + heartbeat watchdog
components/college/SectionGate.tsx   status → skeleton | wait+ETA | error+retry | children
components/college/SectionProgress.tsx
app/college-details/[name]/page.tsx  ~350 lines: shell + tab routing
app/college-details/[name]/tabs/*    already exist (6 files) — consume their own sections
```

Delete:

- `fetchCollegeDetails` and the Python/Go fallback chain (`:778-1486`)
- `fetchFileDirectly` (`:1329-1341`)
- the global `if (loading)` gate (`:1795`)
- `dataSource`, `isUpdatingBackground`, `backgroundUpdateDone`, `pipelineWatchVersion`
- `getFileContent` and `data.files` / `data.serper_sections` traversal (`:1319`)
- the hardcoded `country: "India"` (`:1874-1877`)

Tab → section map:

| Tab | Sections | Typical wait |
|---|---|---|
| Overview | header | instant |
| Programs | `official.ug`, `official.pg`, `official.phd`, `official.onlinecourses` | 5-12 min |
| Departments | `official.departments` | 5-10 min |
| Admissions | `official.admissions` | 3-8 min |
| Scholarships | `official.scholarships` | 10-20 min |
| Placements | `placement` | 1-3 min |
| Student stats | `student_stats` | 30-90 s |
| Rankings | `portals.qs`, `portals.the`, `portals.shiksha`, `portals.collegedunia` | 1-5 min |
| Facilities / Events / Alumni | matching `official.*` | 2-8 min |

`SectionGate` renders, per state:
- `pending` → "Waiting in queue"
- `queued` → "Queued, position 3"
- `running` → "Fetching from official site — started 4m ago, usually ~12m" (ETA from `section_events` median)
- `done` / `partial` → children
- `failed` → reason + Retry button (admin) / "will retry automatically" (public)
- `skipped` → hidden tab

### 5.4 `[NEW-AUTH]` Admin side

1. `app/admin/college/[name]/page.tsx` — switch to manifest + sections; delete the Python fetch at `:56`.
2. Add a "Pipeline" panel: per-section status, attempt count, last error, Retry (`POST /api/college/{slug}/retry`), and Reset (`/api/admin/college-pipeline/force`).
3. Show `approval_status` and gate the public preview accordingly.
4. Log every retry/reset/approval through `useAuditLogger`.
5. Cache the super-admin DB lookup (`super_admin.go:34`) with a 30 s TTL if the panel polls.

---

## Part 6 — Acceptance tests

1. **Cold college**: header + 14 skeletons paint in < 500 ms; zero full-page spinner.
2. **Progressive fill**: `student_stats` at ~60 s, `official.ug` at ~7 min, `scholarships` at ~15 min — each flipping one card.
3. **No refetch storm**: 13 files written within 1 s → 13 small deltas, 13 section reads, **0** full-document reads.
4. **Replica safety**: kill the instance holding the socket; client reconnects in ≤ 2 s, snapshot at the same version, no missing sections.
5. **Failure visibility**: DLQ one task → run becomes `failed` within `TASK_TIMEOUT_MINUTES`, UI shows the section error + Retry, other sections usable.
6. **Completion correctness**: Indian college completes without `online.json`/`alumni.json`; UK college with `studyportals` and no `shiksha` completes.
7. **Idempotency**: same section payload 5× → one Mongo revision, one Redis write, one WS delta.
8. **Cache honesty**: `ETag: "v42"`; `If-None-Match` → 304.
9. **Country correctness**: UK college never runs `shiksha`/`collegedunia`, never sends `country:"India"`.
10. **`[NEW-AUTH]` visibility**: `rejected` → 404 public / 200 admin; `pending` → banner; retry and force appear in the audit trail.

---

## Part 7 — One-paragraph summary

Today the server **guesses** what the scrapers produced by watching a directory every five seconds, then rewrites the entire college document and pushes a thin event that forces the browser to download that entire document again. The fix is to let the producer **say** what it produced (`/api/ingest/section`, already implemented, currently unused), store it **per section**, publish a **versioned delta** over Redis Pub/Sub so any replica can serve any socket, and let the UI render **14 independent skeletons** instead of one global spinner. That single structural change removes defects 1-12 and 16, and the new super-admin layer only adds visibility gating and audit — it does not change the data model.
