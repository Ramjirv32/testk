# TRU Platform — Implementation Plan (from AUDIT.md)

Date: 2026-11-30
Source of truth: `ui-backend/AUDIT.md` (27 findings — P0: 0 · P1: 4 · P2: 13 · P3: 10)
Status: **IMPLEMENTED 2026-11-30** — all phases executed. See `AUDIT.md` §13 for
the per-finding fix table, migrations applied and verification results.
Scope: `go-Engine` (Go API :7500) + `University` (Next.js :3000) + MongoDB `tru-main` + Redis.

---

## 0. Ground rules

1. **P1 first.** F-01, F-02, F-04, F-05 — money, sessions, moderation, payload.
2. **Backup before any migration.** F-03/F-11/F-12 touch live collections.
3. **Every fix ships with its acceptance test** (copied from AUDIT.md §3).
4. **Backend and frontend in the same change** whenever a response shape changes
   (F-05, F-06, F-09, F-10).
5. **Do not touch what AUDIT.md §8 verified correct** — auth gating, order/invoice
   lifecycle, certificate issuance, test integrity, sanitization, admin middleware.
6. **No data edits without a dry-run + rollback script.**
7. Each phase ends green: `go build ./... && go vet ./...`, `npx tsc --noEmit`,
   smoke suite, no new console errors.

Baseline facts used by this plan:

| Fact | Value |
|---|---|
| `college_details` | 1,479 docs · ~310 MB · avg 209 KB · max 832 KB |
| Colleges with all 12 sections | 580 / 1,479 (39%) |
| `about`/`summary` missing | 872 / 1,479 (data gap, not a bug) |
| `rankings` missing | 880 / 1,479 |
| Approved list payload | 6.7 MB unpaged |
| `/api/all-colleges` | 225 KB unpaged, hardcoded 12/12 |
| Redis college TTL | 24 h; approve does **not** flush |

---

## 1. Dependency order (do not reorder)

```
Phase 0  backups + fixtures + scripts
   │
Phase 1  F-01  F-02  F-04  F-05  F-27   (P1 + WS, F-27 reuses the F-01 helper)
   │
Phase 2  F-03  F-06  F-07  F-08  F-18      (display/data, independent)
         F-11 ──► F-12                     (dedupe BEFORE unique slug index)
         F-09  F-10                        (model shape + admin tables)
   │
Phase 3  F-13  F-14  F-15  F-16  F-23  F-24
   │
Phase 4  F-17  F-19  F-20  F-21  F-22  F-25  F-26
```

Hard ordering constraints:

- **F-11 before F-12** — creating a unique slug index on data that still has
  duplicate `(name, country)` case variants can fail or leave orphan slugs.
- **F-05 before F-06** — both edit the same aggregation/projection layer; do the
  pagination refactor first so the counter change lands in one place.
- **F-09 before F-23** — invoice/user snapshots serialize through the same models.

---

## 2. Phase 0 — Pre-work (≈0.5 day)

### 0.1 Backups (blocking)

```bash
mkdir -p /tmp/opencode/backup-$(date +%Y%m%d)
mongodump --db tru-main \
  --collection college_details \
  --collection users \
  --collection user_subscriptions \
  --collection subscription_orders \
  --collection subscription_details \
  --collection invoices \
  --collection credit_notes \
  --collection certificates \
  --out /tmp/opencode/backup-$(date +%Y%m%d)
```

- Record counts + `db.collection.stats()` before and after every migration.
- Keep the existing `/tmp/opencode/college_backup` (453 MB pre-2027) untouched.
- Write `scripts/restore.sh` that drops + restores the six affected collections.

### 0.2 Fixtures

Create a `cmd/seedfixtures` (or `mongosh` script) that inserts, in a separate
`tru-audit` database or with a `fixture:true` tag:

| Fixture | Used by |
|---|---|
| College A: `approval_status=pending`, full 12 sections | F-04, F-05 |
| College B: `approval_status=rejected` | F-04 |
| College C: approved with only 4 `files` keys | F-06 |
| College D: approved with `rankings` band `"1601-1800"` | regression |
| College E: same `(name, country)` as A with different case | F-11 |
| College F/G: same name, no slug collision yet | F-12 |
| Cognitive result: `total_score=78, max_score=0, percentage=0` | F-03 |
| User: active Gold + `pending_plan_id=silver` (downgrade) + paid downgrade order | F-02 |
| User: archived + a minted pre-archive JWT | F-01 |
| User: no active plan | quota fallback regression |

Fixtures must be removable with one command and must never appear in public
lists (tag + `approval_status` guard).

### 0.3 Test scripts

- `scripts/smoke.sh` — curl suite with two cookie jars (`admin.jar`, `user.jar`)
  covering the 8 acceptance tests below.
- `scripts/e2e/` — headless Chrome pattern already used (`cdp-lib.mjs`):
  admin approved/universities, student test cards, college tabs, invoices.
- `scripts/dbcheck.sh` — counts, duplicate groups, orphan counts, zero-time scan.

### 0.4 Change freeze

During F-11/F-12/F-03 migrations: pause admin college writes (import/approve/
edit/delete) and importer runs. Announce a 30-minute window; no code deploy in
the middle.

---

## 3. Phase 1 — P1 (≈1 day)

### F-01 · Session invalidation for students

**Severity:** P1 · **Effort:** S (2–3 h)
**Files:** `middleware/auth.go:30–96`, `services/auth/password_reset.go:172`,
`services/student/admin_students_service.go:639` (writers already `$inc`).

**Current:** `AuthMiddleware` parses the JWT and sets `X-User-*`; it never reads
Mongo. `AdminMiddleware` does the check (`auth.go:142`). A reset/disabled/archived
student keeps a working token for up to 24 h.

**Change:**

1. In `AuthMiddleware`, after claims parse, load a **projection only**:
   `{_id, authVersion, is_disabled, deleted_at}` from `users`.
2. Reject `401` with `{"error":"session_invalidated","code":"session_invalidated"}`
   when:
   - user not found,
   - `authVersion` != token `authVersion`,
   - `is_disabled == true`,
   - `deleted_at` is set.
3. Performance: cache the projection in Redis for **30 s**
   (`authstate:<userID>`), delete the key on reset / disable / archive / delete.
   Fall back to Mongo on cache miss. Do not cache negative results longer than 5 s.
4. Keep `X-User-*` headers identical so downstream handlers do not change.
5. Frontend: confirm the shared fetch layer logs out + redirects on
   `401 session_invalidated` (AuthContext already handles 401 on `/auth/me`;
   extend the same handler to all student fetches).

**Acceptance:** reset password → old token on `/api/dashboard/summary` → 401.
Disable/archive → same. Re-login → new token works.

**Risk:** one extra read per request. Mitigated by 30 s cache; measure p95 before/after.

---

### F-02 · Refund of a downgrade must unschedule the downgrade

**Severity:** P1 · **Effort:** S (1–2 h)
**File:** `services/student/billing_service.go:632` (`AdminRefundPayment`),
downgrade scheduling at `:218–219`.

**Current:** full-refund revocation matches `user_subscriptions` rows with
`status=active AND subscription_id = order.PlanID`. A downgrade stores the target
in `pending_plan_id` on the **active** row, so nothing is cancelled and the
student still drops plan at cycle end after getting the money back.

**Change:**

1. Load the user's active subscription row inside the refund transaction.
2. If `order.ChangeType == "downgrade"` **or** `active.pending_plan_id == order.PlanID`:
   - `$unset` `pending_plan_id`, `pending_plan_name`, `pending_effective_at`,
     `pending_order_id` on the active row;
   - cancel the linked pending order (if any) with `status=cancelled`,
     `cancel_reason=refunded`;
   - leave the currently active plan untouched.
3. Keep the existing upgrade/active-plan revocation path unchanged (verified correct).
4. Make the whole thing idempotent: second refund attempt must be a no-op
   (invoice `status=refunded` guard already exists).

**Acceptance:** create downgrade order → mark paid → refund full → assert
`pending_plan_id` absent and no future downgrade applies. Active plan still works.

**Risk:** refund of an *upgrade* must still revoke only the bought plan — add a
unit test for both branches.

---

### F-04 · Moderation on every public read + cache flush on approve

**Severity:** P1 · **Effort:** S (2 h)
**Files:** `controllers/college/compare_controller.go:26–60,79–106`,
`controllers/college/stats_controller.go:19–128`,
`controllers/admin/college_admin_controller.go:44–90` (`ApproveCollege`),
`services/cache/redis_service.go:78`.

**Current:** `SearchColleges` and `CompareColleges` filter only on name regex;
`GetCollegeStatistics` serves any Redis/Mongo copy without checking status.
Approve publishes RabbitMQ but does not delete the Redis key (reject/edit/delete do).

**Change:**

1. Add `"approval_status": "approved"` to:
   - `SearchColleges` filter,
   - `CompareColleges` filter,
   - `GetCollegeStatistics` Redis path and Mongo path.
2. In the Redis/Mongo hit branch, if `ApprovalStatus != "approved"`, treat as
   not found for public callers (404 `college_not_found`). Keep the QS
   "fetching" profile branch as designed.
3. In `ApproveCollege`, after the DB write succeeds:
   `redisService.DeleteCollegeFromRedis(collegeName)` (same call as reject at
   `:112`), then publish/broadcast.
4. Do not change `GetAllColleges` — it already matches `approved`.
5. Check the college-details page falls back to a clean "not available" state on 404.

**Acceptance:** reject a college → `/api/colleges/search`, `/api/compare-colleges`,
`/api/college-statistics` must not return it. Approve → next request sees fresh data
(no 24 h stale copy).

**Risk:** admin preview of pending colleges. If admin preview is needed, add an
admin-only query flag (`?include_pending=1` behind AdminMiddleware), not a public bypass.

---

### F-05 · Server-side pagination + projection for approved colleges

**Severity:** P1 · **Effort:** M (3–4 h)
**Files:** `services/college/db_cache.go:201–221` (`GetApprovedColleges`),
`controllers/admin/college_admin_controller.go:179–193`,
`University/app/admin/approved/page.tsx:132`.

**Current:** endpoint returns 1,479 rows / 6.7 MB; `page`/`limit` ignored; the
browser slices. Projection still includes `about`, `summary`, `departments`,
which are the bulk of the payload.

**Change:**

1. Add `ListApprovedColleges(page, limit int, search string) (rows []models.CollegeStats, total int64, err error)`:
   - filter `{approval_status:"approved"}` (+ optional escaped name/country regex),
   - projection: `college_name, short_name, country, location, institution_type,
     established, website, international_students, faculty_staff,
     global_ranking_legacy, approved_at, approved_by` — **drop** `about`,
     `summary`, `departments`,
   - `count_documents` for total,
   - `skip/limit`, stable sort `college_name ASC, _id ASC`.
2. Keep `GetApprovedColleges()` for internal callers (dashboard count,
   websocket broadcast) but reduce its projection to name/country only, or have
   those callers use the new count query. Do **not** break
   `controllers/admin/dashboard_admin_controller.go:18` or
   `controllers/websocket/websocket_controller.go:203`.
3. Controller: parse `page` (default 1), `limit` (default 25, max 100),
   optional `q`; return `{colleges, total, page, limit, total_pages}`.
4. Frontend approved page: remove client-side slicing; fetch on page/search
   change; render total + page controls; keep CSV export working (export can
   request `limit=100` pages in a loop or a dedicated `?export=1` stream).
5. Set a payload budget: **< 200 KB** for `page=1&limit=25`.

**Acceptance:** `?page=1&limit=5` → ≤5 rows + total metadata; payload < 200 KB;
UI pagination works; CSV still exports all rows.

**Risk:** dashboard "approved count" must stay correct — use `count_documents`,
not `len(rows)`.

---

### F-27 · WebSocket origin + session state (execute right after F-01)

**Severity:** P2 (AUDIT.md evidence is stale — token/role/user checks already exist)
**Effort:** S (1–2 h). Full change list is in §5; it reuses the F-01 auth-state
cache and the F-13 origin matcher, so doing it here avoids touching both twice.

---

## 4. Phase 2 — P2 data correctness (≈2 days)

### F-03 · Cognitive result percentage/max_score

**Severity:** P2 · **Effort:** M (3–4 h)
**Files:** `app/admin/cognitive/result/[id]/page.tsx:158,173,188`,
`app/(student)/student/test/test-results/TestResultsClient.tsx:216,222,225`,
`models/test.go:78–80`, cognitive submit path.

**Change:**

1. Read-time derive in the API (single source of truth):
   - if `max_score <= 0`, derive `max_score` from the attempt's question count
     (`len(answers)` when > 0, else the test definition count);
   - recompute `percentage = total_score / max_score * 100` (guard divide-by-zero);
   - return derived values; never return `78/0`.
2. Add `cmd/backfillcognitive` with `--dry-run`:
   - report count of affected rows, the derived max/percentage per row;
   - apply only after the dry-run is reviewed.
3. Frontend: both legacy renderers must use the API values; remove the
   `78 out of 0` copy and the "Poor" label when `max_score` is missing.
4. Do not touch MBTI/PESCIO percentage logic (F-10 handles those semantics).

**Acceptance:** seed `78, max=0` → admin detail + student legacy page both show
78%. Dry-run lists exactly 1 legacy row before apply.

**Decision needed:** if the original max cannot be proven (no answers/questions),
backfill to the test's standard question count and label it "derived"; otherwise
ask the student to re-take. Default recommendation: derive, do not invalidate.

---

### F-06 · Real section counters

**Severity:** P2 · **Effort:** S (1–2 h)
**Files:** `services/college/db_cache.go:244–260`,
`controllers/college/search_controller.go:35`,
`University/components/home/SearchModal.tsx:165,555`.

**Change:**

1. Aggregation projection:
   ```js
   total_files: 12,
   files_completed: { $min: [12, { $size: { $ifNull: [ { $objectToArray: { $ifNull: ["$files", {}] } }, [] ] } } ] }
   ```
   If `files` is empty but `serper_sections` exists, count that object instead.
2. `collegeSummary` in `search_controller.go` must read the computed values from
   the model, not hardcode 12/12.
3. SearchModal: clamp `pct` to 0–100 and render "N/12 sections" (no fake 100%).
4. Admin Universities grid should use the same computed values (single helper).

**Acceptance:** a college with 4 `files` keys reports 4/12; `/api/all-colleges`
values equal the actual key count; no UI shows 100% for partial data.

---

### F-07 · Opt-in pagination for `/api/all-colleges`

**Severity:** P2 · **Effort:** S (1 h)
**File:** `controllers/college/search_controller.go:24–38`.

**Change:**

1. If `page` or `limit` is present: validate (`limit` 1–500, default 50),
   `skip/limit`, return `{colleges:[...], total, page, limit}`.
2. If absent: keep the current unpaged array (sidebar counts depend on it).
3. Document the contract in the handler comment.
4. Optionally add `?fields=summary` later; not in this phase.

**Acceptance:** `?limit=1` → 1 row; no query params → unchanged response.

---

### F-08 · Currency ObjectID

**Severity:** P2 · **Effort:** XS (15 min)
**File:** `controllers/college/currency_controller.go:54–61`.

**Change:** add `case primitive.ObjectID: id = v.Hex()` in the id switch; add a
unit test with a known ObjectID.

**Acceptance:** `/api/currencies` ids are 24-char hex, no `ObjectID("…")`.

---

### F-18 · Empty lists must be `[]`

**Severity:** P3 · **Effort:** XS
**File:** `controllers/admin/college_admin_controller.go:28–41`.

**Change:** initialize `colleges := make([]models.CollegeStats, 0)` before the
query (or `if colleges == nil { colleges = []models.CollegeStats{} }`). Sweep the
other admin list handlers for the same pattern (`pending`, `rejected`, `payments`,
`enquiries`) and fix in the same pass.

**Acceptance:** empty pending list returns `{"colleges":[]}`.

---

### F-11 · Case-insensitive college identity + dedupe

**Severity:** P2 · **Effort:** M (3 h) · **BLOCKING for F-12**
**Files:** `cmd/importcolleges/main.go:89`, `config/database.go` (index setup),
new `cmd/dedupecolleges`.

**Change:**

1. `cmd/dedupecolleges --dry-run`:
   - group by `lower(trim(college_name)) + "|" + lower(trim(country))`;
   - for each group pick a canonical doc: most `files` keys → most recent
     `approved_at` → lexicographically smallest name;
   - report duplicates, chosen canonical, and any references
     (`qs_university_profiles`, `college_attendances`, enquiries) before deleting.
2. Apply mode: delete non-canonical docs only after references are repointed or
   confirmed unused; write a `deleted_duplicates` JSON report.
3. Drop the old unique index and recreate:
   `{college_name:1, country:1}` unique with
   `collation: {locale:"en", strength:2}`.
4. Importer must upsert with the same collation so case variants update, not insert.
5. Re-run import dry-run: 0 new duplicates.

**Acceptance:** re-running the importer creates no case-variant duplicate; the
Belgium UCLouvain pair is one document.

**Risk:** deleting a college referenced by a survey shortlist. The dry-run must
list references; repoint shortlist entries to the canonical name (or skip the
delete and merge files). Do not delete silently.

---

### F-12 · Unique slugs + collision suffix

**Severity:** P2 · **Effort:** M (2–3 h) · **after F-11**
**Files:** `services/college/admin_universities_service.go:38–45,135`,
`cmd/importcolleges/main.go`, `config/database.go`.

**Change:**

1. Central `slugify()` in one package (accent-strip, lowercase, non-alnum → `-`,
   collapse dashes, trim).
2. `uniqueSlug(base, excludeID)`: probe `slug` and `slug-2`, `slug-3`, …; used by
   importer and admin create/update.
3. Backfill `slug` for all docs missing it (dry-run first), then create a unique
   index on `slug` (sparse if legacy docs must stay null).
4. Resolve existing duplicates by suffixing all but the canonical (oldest
   `created_at`), log a mapping `old → new`.
5. Detail route must look up by slug **and** name (already tolerant); add a test
   that `/college-details/<slug>` and `/college-details/<name>` reach the same doc.

**Acceptance:** creating a second university with the same name yields `slug-2`;
no duplicate slug in the collection; detail lookup by slug works.

**Risk:** external links/bookmarks to old duplicate slugs. Keep a
`legacy_slugs: []string` array on the canonical doc and 301/redirect old slugs.

---

### F-09 · Zero `time.Time` → `null`

**Severity:** P2 · **Effort:** M (3 h)
**Files:** `models/billing.go:23,28,30,59,61`, `models/student_portal.go:131`,
`models/billing_docs.go:86,92,96`.

**Change:**

1. Introduce `type NullableTime struct { time.Time; Valid bool }` with
   `MarshalJSON` → `null` when invalid, `UnmarshalBSON/JSON` for round-trips.
   Alternative: `*time.Time` on optional fields only — pick one and apply
   consistently.
2. Convert only optional fields:
   - `SubscriptionOrder.PaidAt`, `ExpiredAt`, `RefundedAt`
   - `AdminStudentRow.LastLogin`, `DeletedAt`
   - `Enquiry.RepliedAt`, `UpdatedAt`
   - `Invoice.EmailSentAt`, `RefundedAt`
3. Keep required fields (`CreatedAt`, `IssuedAt`, `EffectiveAt`) as `time.Time`.
4. Update PDF/invoice code that compares `PaidAt` / `RefundedAt` (nil checks).
5. Frontend: shared date formatter returns `—` for `null`; remove any
   `"0001-01-01"` special cases.
6. Add a response sweep test: admin students/payments/enquiries JSON contains no
   `0001-01-01`.

**Acceptance:** no `0001-01-01T00:00:00Z` in admin students, payments, enquiries,
invoices responses; UI shows `—`.

**Risk:** bson round-trip of a custom type — add encode/decode unit tests and a
read-only decode check over existing docs before deploy.

---

### F-10 · Personality instruments are not graded exams

**Severity:** P2 · **Effort:** M (3–4 h)
**Files:** `app/admin/mbti/page.tsx:531,557`,
`app/admin/behavioral/page.tsx:541–542`,
`app/admin/psychometric/page.tsx:618–643`, plus admin result detail pages.

**Change:**

1. Define the display rule in one helper:
   - `mbti` → personality type (ESTP), no score/percentage/pass-fail.
   - `pescio` → top interest category, no percentage.
   - `behavioral` → profile/outcome label, no percentage.
   - `psychometric` → outcome/band, **no** pass/fail thresholds unless the
     product explicitly defines them.
   - `cognitive` → score / max / percentage (only instrument with right/wrong).
2. Replace the "Score" column per table; keep sorting by `completed_at`.
3. Remove "N/A" placeholders that imply a missing score; show the outcome.
4. Student side already fixed (MBTI Type / Top Interest) — re-verify no other
   page (certificates, CSV export, PDFs) prints a percentage for these.
5. Admin CSV exports use the same helper.

**Acceptance:** MBTI admin list shows `ESTP`, never `0/0` or `0%`; cognitive
still shows `78%`.

---

## 5. Phase 3 — P2 public / billing / security (≈1 day)

### F-13 · CORS exact allowlist

**File:** `middleware/cors.go:46–53` · **Effort:** S
Remove suffix matching for `*.cloudlab.works` / `*.toprankinguniversity.com`.
Keep an explicit set (apex + known subdomains). Add a test asserting
`Origin: https://evil.cloudlab.works` gets **no**
`Access-Control-Allow-Credentials: true` and no `Allow-Origin` echo.
**Acceptance:** preflight from an unknown subdomain is rejected.

### F-14 · College URLs in sitemap

**File:** `app/sitemap.ts` · **Effort:** S (2 h)
Generate a sitemap index: static + blog + `/sitemap-colleges-<n>.xml` chunks of
~5,000 URLs from approved colleges (name + slug). Cache the list for 24 h.
**Acceptance:** `sitemap.xml` references a college sitemap containing ≥1
`/college-details/...` URL; total URLs ≈ approved count.

### F-15 · GST place-of-supply / export

**File:** `services/billing/invoice_service.go:219–245` · **Effort:** M (4 h)
Resolve buyer `country` + `state` explicitly (snapshot at order time). Rules:
- buyer country != India → **export**: no CGST/SGST/IGST, note "Export of services";
- buyer state == seller state (Tamil Nadu) → CGST+SGST split;
- other Indian state → IGST;
- unknown state/country → do not guess; block invoice issue or mark
  `tax_treatment: "undetermined"` and require admin review.
`place_of_supply` = state name (or country for export), never the free-text
`bill_to` line.

**Locked policy (recommended, finance to confirm):**
- Export of services is **zero-rated** (0% GST) under Indian GST; seller state is
  Tamil Nadu (`33`). Implement behind `GST_EXPORT_ZERO_RATED=true` so finance can
  change it without a deploy.
- Because the dummy GSTIN currently forces GST to 0, the *classification* is what
  matters now; the amounts become correct automatically when a real GSTIN is set.
- Invoice must print `Tax: Export of services — zero rated` and
  `Place of supply: <country>`; never print CGST/SGST/IGST lines for export.

**Acceptance:** US buyer invoice has 0 CGST/SGST/IGST, place_of_supply = country,
export note present; Tamil Nadu buyer gets CGST+SGST; Karnataka buyer gets IGST.

### F-16 · Discontinued plan state

**File:** `services/student/subscription_service.go:50–75` · **Effort:** S (2 h)
When the subscribed plan is missing/inactive, return
`{status:"discontinued", plan_name:"Plan discontinued", keep_access_until:<end>}`
instead of an empty plan card. Dashboard/plans page render a clear banner and
hide quota numbers.

**Locked policy (recommended):**
- **Keep access until the paid end date**, then fall back to the Free plan.
  Never cut off a paid period early; no automatic refund.
- Show: "This plan was discontinued by the administrator. You keep access until
  <date>. After that your account moves to the Free plan."
- Hide renewal/upgrade buttons for the discontinued plan; allow choosing a new
  plan. Plan deletion while subscribers exist stays blocked (`ErrPlanInUse`).
- Admin side: deactivate instead of delete; deletion only when no active
  subscription references the plan.

**Acceptance:** delete a subscribed plan (fixture) → dashboard renders a
discontinued banner with the end date, no ₹0 plan card, quota hidden; on the end
date the account reports Free-plan limits.

### F-23 · Invoice `user_name` snapshot

**Files:** invoice issue path · **Effort:** XS
When creating the invoice, snapshot `user_name` from the order/profile if empty.
Backfill existing invoices from `bill_to_lines[0]` (dry-run + apply).
**Acceptance:** admin invoice list shows names for all rows.

### F-24 · Seed masters

**Files:** admin masters seeders · **Effort:** S (2 h)
Seed countries (from `/api/countries` distinct), currency values/ranges,
university names, plan feature limits. Idempotent upsert keyed by code/name.
**Acceptance:** `/api/admin/masters/countries` returns >0; other masters non-empty.

### F-27 · WebSocket auth + origin

**Files:** `controllers/websocket/websocket_controller.go:16–22,130–150,218–260`,
`routes/websocket_routes.go:11–16` · **Effort:** S (1–2 h, after F-01 helper)

**Re-verified in code (AUDIT.md is stale on this finding):**

- `/ws/admin` **already** requires `?token=`, validates the JWT, and requires
  `role == "admin"` (`websocket_controller.go:130–150`).
- `/ws/student` and `/ws` **already** require a JWT from the `bos_jwt` cookie or
  `?token=`, and require the token's `user_id`/`id` to equal the `user_id`
  query param (`:218–260`). So they **do** stream per-user data, but only to the
  matching authenticated user.
- What is still missing:
  1. `CheckOrigin` returns `true` for **every** origin (`:19–21`) — any website
     can open a handshake; with a `SameSite=None` cookie this is a CSWSH risk.
  2. `ValidateJWT` does not compare `authVersion` or check
     `is_disabled`/`deleted_at`, so a pre-reset token still opens the socket
     (same root cause as F-01).

**Change (fold into Phase 1 next to F-01):**

1. `CheckOrigin`: allow only the exact CORS allowlist (reuse the F-13 matcher).
   Reject others with 403 before `Upgrade()`.
2. After `ValidateJWT`, load the same 30 s cached auth-state projection used by
   F-01; reject on `authVersion` mismatch / disabled / deleted.
3. Keep the existing token + role + user-match checks unchanged.
4. Public streams (`/ws/colleges`, `/ws/countries`, `/ws/college-details`) stay
   token-less (public data) but get the same Origin check.
5. Update AUDIT.md F-27 evidence to the current line numbers.

**Acceptance:** cross-origin handshake rejected; no token → 401; valid student
token on `/ws/admin` → 403; old token after password reset → 401/close.

---

## 6. Phase 4 — P3 polish (≈1 day)

| ID | Change | Effort |
|---|---|---|
| F-17 | `cmd/reconcile` — orphan subscriptions, duplicate paid orders report; no auto-delete | S |
| F-19 | Error text `mvti` → `mbti`; normalize alias internally | XS |
| F-20 | Delete/correct dead `API_ENDPOINTS` in `lib/config.ts` | XS |
| F-21 | Delete-plan confirm copy → "Plan is in use; deactivate instead" | XS |
| F-22 | Forgot-password uniform response (if approved) | S |
| F-25 | Drop duplicate `_id`/`id` in masters currencies | XS |
| F-26 | One blog list + one detail route; 301 `/allblogs`, `/innerblog/*` | M |

F-22 and F-26 need the product decisions in §9 before implementation.

---

## 7. Test strategy

### Unit
- `authVersion` mismatch → 401; cache invalidation on reset/disable/archive.
- Refund downgrade unsets pending; refund upgrade revokes only bought plan.
- Percentage derive (78/0 → 78%), divide-by-zero guard.
- Slug suffix (`slug`, `slug-2`, `slug-3`), accent stripping.
- Nullable time marshal/unmarshal (zero, valid, BSON round-trip).
- CORS exact-origin matcher.

### Integration (curl, `scripts/smoke.sh`)
1. F-01 old token → 401.
2. F-02 downgrade pay → refund → no pending plan.
3. F-04 reject → search/compare/stats exclude; approve → fresh data.
4. F-05 `approved-colleges?page=1&limit=5` → ≤5 rows, <200 KB, total correct.
5. F-06 `all-colleges` counters == real `files` keys.
6. F-07 `all-colleges?limit=1` → 1 row.
7. F-08 currency ids 24-char hex.
8. F-09 no `0001-01-01` in admin payloads.
9. F-27 `/ws/admin` without token → close/401.

### E2E (headless)
Admin: approved pagination, universities CRUD, invoices, masters, cognitive
detail. Student: dashboard, tests (MBTI type, PESCIO interest, cognitive %),
plans, survey shortlist. Public: college tabs, search modal completion %,
compare, sitemap.

### Migration
`dry-run → review counts → backup → apply → verify counts → rollback ready`.
Rollback = restore the six collections from Phase 0.

---

## 8. Rollout

1. Backend first, backward-compatible where possible:
   - F-05 returns new metadata but keeps `colleges` key (old UI still works).
   - F-07 unpaged default preserved.
   - F-09 `null` is additive; old UI date formatters must tolerate it.
2. Frontend second, same day.
3. F-09 and F-05 are the only shape changes that need coordinated deploy;
   feature-flag the new approved pagination UI if needed.
4. After deploy: run `scripts/dbcheck.sh`, smoke suite, check p95 latency on
   student `/api/*` (F-01 cache) and approved payload size.

---

## 9. Product decisions

| # | Question | Decision |
|---|---|---|
| 1 | F-15: export (non-Indian buyer) zero-rated? | **LOCKED: Yes.** 0% GST, place_of_supply = country, "Export of services — zero rated" note. Behind `GST_EXPORT_ZERO_RATED`; finance can override. |
| 2 | F-16: plan deleted mid-subscription → access until end date? | **LOCKED: Yes.** Keep access to the paid end date, then Free plan. No early cutoff, no auto-refund. |
| 3 | F-22: accept forgot-password enumeration? | Uniform "if the account exists, we sent a link" response |
| 4 | F-26: canonical blog URL? | `/blog/[slug]`; 301 the other three lists + `/innerblog/blog/[id]` |
| 5 | F-27: do `/ws/admin` + `/ws/student` carry per-user data? | **ANSWERED: Yes, per-user** — and token/role/user-match checks already exist in code. Remaining: `CheckOrigin` + `authVersion`/disabled check. Do with F-01. |
| 6 | F-03: legacy cognitive `max_score=0` → derive or re-take? | Derive from question count, label "derived"; no re-take |
| 7 | Pending-order expiry: add a sweeper? | Yes — 5-min cron marks >45 min pending as expired, so admin Payments never shows phantoms |
| 8 | Blog CMS: `blogs: 0` → keep hardcoded fallback or seed? | Decide separately; out of scope for this plan |

---

## 10. Schedule & effort

| Day | Work | Hours |
|---|---|---|
| 0 | Backups, fixtures, scripts, freeze plan | 4 |
| 1 | F-01, F-02, F-04, F-05, F-27 (WS) | 10–12 |
| 2 | F-03, F-06, F-07, F-08, F-18 | 7–9 |
| 3 | F-09, F-10, F-11 (dry-run + apply), F-12 | 11–13 |
| 4 | F-13, F-14, F-15, F-16, F-23, F-24, F-27 | 11–13 |
| 5 | F-17, F-19–F-22, F-25, F-26 + full regression | 8–10 |

**Total ≈ 50–60 engineering hours** (audit estimate 45–55 + migration safety).

---

## 11. Definition of done

- [ ] Every finding has its AUDIT.md acceptance test passing.
- [ ] `go build ./...`, `go vet ./...`, `npx tsc --noEmit` clean.
- [ ] No `0001-01-01`, `ObjectID("`, `[{Key:` in any sampled API response.
- [ ] `approved-colleges` < 200 KB per page; `/api/all-colleges` honest counters.
- [ ] No duplicate `(name, country)` or `slug` in `college_details`.
- [ ] No `pending_plan_*` after a downgrade refund.
- [ ] Old token after reset/disable/archive → 401.
- [ ] Rejected college absent from search/compare/stats.
- [ ] Rollback script tested once on a copy.
- [ ] `AUDIT.md` updated with a "Fixed in" column per finding.

---

## 12. Out of scope (do not touch in this plan)

- The 872 colleges missing `about`/`summary` — **data gap**, needs a data
  sourcing decision, not a code fix.
- Real payment gateway integration (mock checkout is intentional).
- reCAPTCHA (explicitly excluded).
- GRE backend / scraper proxy routes — not running locally (AUDIT §2A blocked).
- Re-auditing anything in AUDIT.md §8 (verified correct).
- Deleting or rewriting `college_details` beyond the F-11/F-12 dedupe + F-03 backfill.

---

## 13. Verification results (2026-11-30, post-implementation)

| Check | Result |
|---|---|
| `go build ./...` / `go vet ./...` / `go test ./...` | clean (stale pipeline tests updated to the current contract) |
| `npx tsc --noEmit` | clean |
| F-01 archive → old token | 200 before, **401** after (temp user) |
| F-02 downgrade refund | pending plan/order cleared, active Gold kept, order refunded (live fixture) |
| F-03 cognitive 78/0 | admin page **78/100, 78.0%, Good** |
| F-04 pending college | search/compare `[]`, stats **404**; after approve stats **200** |
| F-05 approved list | API 5 rows/16 KB/1477 total; UI footer 1-20 → 21-40 |
| F-06 counters | distribution 1,2,3,4,5,6,8,10… instead of 12/12 |
| F-07 paging | `?limit=1` → 1 row; unpaged stays an array |
| F-08 currency ids | all 24-char hex |
| F-09 zero times | students/payments/enquiries/approved list → 0 `0001-01-01` |
| F-10 admin tables | MBTI: no Score column; Behavioral/Psychometric: Outcome column |
| F-14 sitemap | 1477 `/college-details/` URLs |
| F-15 export invoice | US buyer: `export`, GST/CGST/SGST/IGST **0**, place United States |
| F-16 discontinued plan | `Plan discontinued`, ₹0, `discontinued:true`, free limit 3, end date shown |
| F-18 empty pending | `[]` |
| F-22 unknown email | HTTP **200** generic message |
| F-24 masters | countries 66, universities 1477, currency values/ranges 12/12, plan limits 12 |
| F-25 masters keys | `id` only, no duplicate `_id` |
| F-26 legacy blogs | `/allblogs` and `/innerblog/*` → **301** `/all-blogs` |
| F-27 websockets | no token **401**; valid admin/student **open**; wrong user **403** |

---

## 14. Production polish (2026-12-01)

Small, customer-facing changes implemented after the audit fixes:

| Area | Change |
|---|---|
| Invoice logo | Embedded `trulogo.png` in invoice/receipt/credit-note PDFs (text tile is now a fallback only) |
| Numbering | `TRU/INV/2026-27/000003`, `TRU/RCPT/2026-27/000003`, `TRU/CN/2026-27/000001`; counters keyed by kind+FY so a prefix change never resets a sequence |
| Order reference | Human `TRU/ORD/2026-27/000015` on orders/invoices; existing 14 orders backfilled |
| Tax invoice | Place of supply, reverse charge, declaration, authorised signatory, CIN, website, buyer GSTIN line |
| Payment wording | `mock`/`manual` now display as "Manual / Offline"; invoice no longer says "test mode"; checkout copy no longer says "mock payment" |
| Amount in words | USD/EUR use "Cents", GBP uses "Pence" (INR keeps Paise) |
| PDF layout | Dynamic `Page n of N`, GST-inclusive subtotal label, notes/declaration spacing |
| Certificate | TRU wordmark, absolute verify URL, "Authorised Signatory · TRU" |
| Email | TRU subjects, white logo header, From display name, Reply-To billing@, company footer; `FRONTEND_URL` falls back to the production site, not localhost |
| Content | Blog demo posts are opt-in (`NEXT_PUBLIC_BLOG_FALLBACK=true`); dead mock scholarship array removed |
| Operations | Admin payments expire stale pendings before listing; method/currency labels; `cmd/preflight` for go-live checks |
| Masters | Seeded names now `USD — Low`, `Silver Plan — Find Your Fit` instead of pipe-style keys |

New commands: `cmd/migratebilling` (counter merge + order/invoice backfill),
`cmd/preflight` (read-only go-live warnings).

Remaining preflight warnings are **configuration only**: real GSTIN/PAN/CIN/phone/
address, domain SMTP mailbox, and the 871 colleges with no `overview` section
(`files["overview.json"].overview.about`) in the source data.

---

## 15. Three-report triage + fixes (2026-12-01)

Source reports: `new-finding/deeseek.md`, `devin.md`, `gemnin.audit.md`.
All three audited a static `tru.zip` snapshot with runtime blocked, so each claim
was re-checked against the live source/DB before changing anything.

### Verified true and fixed

| Report finding | Verification | Fix |
|---|---|---|
| Paid downgrade expires instead of activating (Gemini F-01) | `ExpireLapsedSubscriptions()` ran before `applyPendingSubscription()` and did not exclude rows with `pending_plan_id` | `PromoteDuePendingSubscriptions()` sweep runs first; expiry excludes scheduled rows. Verified with Mongo integration test (due paid downgrade promotes to the new plan) |
| Invalid/zero/over refund becomes a full refund (all three) | `amount <= 0 || amount > order.Amount -> amount = order.Amount` | Reject with `ErrInvalidRefund` (HTTP 400); amount must be > 0 and ≤ remaining |
| Concurrent double refund (Gemini F-02) | Read-then-write `FindOne` + `UpdateOne` with no status guard | Atomic `FindOneAndUpdate` with `status ∈ {paid, partially_refunded}` and `$expr` cumulative ≤ amount |
| Partial refund modelled as full (DeepSeek F-05/Devin F-02) | Status always `refunded`; invoice always `refunded`; plan always revoked | New `partially_refunded` state on order + invoice; access revoked only when cumulative refund = amount. Admin/student UI updated |
| First refund of a legacy paid order lost its credit note | `EnsureForOrder` rejected `partially_refunded`, and the order update runs before it | `EnsureForOrder` accepts `partially_refunded`; regression test asserts the invoice exists and shows the partial state |
| Terminated test can get a certificate (Gemini F-03) | `Issue()` only checked `is_completed` | Checks the attempt registration; `terminated`/`void` → `ErrNotEligible` (409) |
| Revoked certificate still downloadable (DeepSeek F-28/Gemini F-10) | `GetPDF` ignored `cert.Revoked` | Student download → 403 `ErrCertRevoked`; admin audit path keeps access via `GetPDFForAdmin` |
| Non-cognitive tests show score % (all three) | Certificate outcome and PDF printed `Overall score: %` for any `max_score > 0` | Only `cognitive` prints a percentage; MBTI/PESCIO/psychometric/behavioral use type/category/interpretation. The legacy client-side certificate preview now shows the personality type instead of SCORE/GRADE for MBTI |
| Paid order can be applied before activation succeeds (Devin F-04) | Order set `paid` before `applyPaidOrder`; failure left paid + no plan | Insert-then-cancel ordering; failed activation releases the claim back to `pending` |
| Paid → pending/failed status regression (DeepSeek F-15/Devin F-03) | Non-paid branch matched only `_id` | Only `pending` may transition; paid/refunded rows return 409 |
| Empty `user_id` JWT bypass (Gemini F-05) | Authstate check was skipped when the claim was empty | AuthMiddleware rejects a token with no user id (401) |
| Logout did not revoke the JWT (DeepSeek F-17/Gemini F-06) | Cookie cleared only; copied JWT kept working | Logout bumps `authVersion` + invalidates authstate cache; cookie clear mirrors `Secure` |
| Verification token had no expiry (Devin F-08) | Plain token, no TTL | 48-hour `verification_token_expiry` on signup/resend; expired links rejected |
| GRE/scraper proxy unauthenticated + identity spoofing (DeepSeek F-02/Gemini F-04/F-13) | `PathPrefix` handlers had no auth; client-supplied `X-User-ID` passed through | `AuthMiddleware` on all GRE proxies, `AdminMiddleware` on `/api/admin/*`, auth on `/api/scrape`, `/api/college/orchestrate`, `/api/college/deepseek-sections`, `/api/ingest/deepseek` |
| Credit-note PDF overlap (Gemini F-08) | `drawBigAmount(y=300)` while the seller block ends near 379 | Amount anchored below the parties block; rendered with the full 10-line seller profile and visually checked |
| Invoice notes/declaration/footer collision (DeepSeek F-24/Gemini F-09) | Summary could break mid-totals; notes fixed at y=742 | Summary/declaration move to a new page when tall; notes clamp or move to a new page. Rendered 1-line and 12-line invoices |
| Admin WebSocket never sent its token (Devin F-06) | Backend requires `?token`; hook connected without it | Hook takes `token`, connects with it, reconnects on token change; both admin pages pass `useAuth().token`. Verified live: no token 401, valid token receives `initial_stats` |
| Redis not flushed on college delete (Gemini F-11) | `DeleteCollege` relied on RabbitMQ only | Explicit `DeleteCollegeFromRedis` before publishing |
| CORS allowed plain-HTTP production origins (Devin F-15/Gemini F-21) | `http://toprankinguniversity.com` in credentialed allowlist | HTTP production entries removed; live check: HTTPS origin echoed, HTTP origin gets no ACAO |
| Public certificate enumeration (Devin F-09/Gemini F-10) | Sequential cert no. + full student name | 30/10 min IP rate limit; public response masks the name (full name stays on the PDF) |
| Admin students list N+1 (Gemini F-16) | 3 queries per row (subscription, plan, raw user) | Batched latest-subscription + plan lookup; `deleted_at` now decoded into `models.User` |
| CSV formula injection (Gemini F-17) | Masters export wrote raw cells | `csvSafe` prefixes `'` for `= + - @` leading values |
| No HTTP timeouts / graceful shutdown (Devin F-16) | `http.ListenAndServe` with defaults | `http.Server` timeouts + SIGTERM/SIGINT graceful shutdown |
| Health missed optional deps (Devin F-19) | Mongo/Redis only | Adds `rabbitmq` and `smtp` status (non-fatal) |
| WS `college-details` bson leak (Gemini F-18) | Raw `WriteJSON(stats)` | `utils.JSONSafe` normalization |
| Account export embedded PDF blobs (Gemini F-17) | `invoices`/`certificates` exported with `*_pdf`/`pdf` bytes | PDF fields projected out of the JSON export |
| Delete-account cookie not cleared on HTTPS (Gemini F-06) | Cleared without `Secure` | Mirrors the `Secure` flag |
| Stale order activates a deactivated plan | `applyPaidOrder` never checked `plan_status` | Returns `ErrPlanInactive`; admin/student see a clear 409/400 |

### Verified but not changed (design/config, not a defect)

| Claim | Why |
|---|---|
| Login returns 404 `account_not_found` vs 401 wrong password | Deliberate UX: the login page offers signup for unknown emails. Both paths are rate limited. Changing it would remove that flow |
| JWT also returned in the login/`/me` body | Required for the cross-origin admin WebSocket token and the anti-cheat client; it is kept in memory, never localStorage. The HttpOnly cookie is still the session |
| Invoice total > collected when `prices_include_gst=false` | Live settings have `prices_include_gst=true` (checked in Mongo). Exclusive pricing is an admin config choice that checkout does not currently charge for |
| Receipt prefix ignores `settings.ReceiptPrefix` | Intentional `TRU/RCPT` branding |
| `/all-blogs` rewrite to `/footer/all-blogs` | Both pages re-export the same client component; no shadowed implementation |
| Unique college `(name,country)`/slug indexes only on live DB | Confirmed missing from startup. Now created best-effort in `config.ConnectDatabase` with the same names/options as the live DB (startup succeeds even if legacy duplicates block one index) |

### Verification run

| Check | Result |
|---|---|
| `go build ./...`, `go vet ./...` | clean |
| `go test ./...` | clean |
| `npx tsc --noEmit` | clean |
| Mongo integration tests (`TRU_TEST_MONGO=1`) | grant downgrade promotion, refund validation/partial/concurrency, status regression, terminated/revoked certificate — all pass |
| Live auth | empty-user-id JWT → 401 on `/api/auth/me` and `/api/dashboard/summary`; logout → `/me` 401 |
| Live proxies | orchestrate/deepseek-sections/scrape/admin-GRE/results/GRE → 401 anonymous; student → 502 (GRE down) not 401; student → admin GRE 403 |
| Live WS | `/ws/admin` no token → 401; valid admin token → `initial_stats` |
| Live certificate | verify returns masked name; 31st request → 429 |
| Live CORS | `http://toprankinguniversity.com` rejected, `https://` accepted |
| PDFs | credit note with full seller, 1-line and 12-line invoices rendered and visually checked |
| `cmd/preflight` | 8 warnings, all config/data (dummy GSTIN/PAN/CIN, personal SMTP, empty blog, 871 approved colleges with no `overview` section in source data) |

---

## 16. College reset to the 10-college 12-section format (2026-12-01)

User decision: `ui-backend/10-colleges` (10 colleges × 12 sections) is the final
schema. All other colleges removed from the DB.

### Verification before deletion
- `10-colleges.json`: 10/10 colleges have **12/12** canonical sections
  (`overview, rankings, admissions, placements, fees, campus, scholarships,
  departments, ug, pg, phd, student_statistics`), all non-empty.
- Each country folder holds exactly the 12 matching `*.json` files.
- 9/10 names already existed in `college_details` (approved); the 10th
  (`American International University – Bangladesh`) existed under the
  hyphen-less variant `American International University-Bangladesh` and was
  re-imported under the JSON name.

### Backups (under /home/ramji/Desktop/course-search/db-backup/)
- `college_details-20261201-105508/` — full `college_details` (1477 docs, 295 MB)
- `college-reset-20261201-105508/` — `university_names` (1477), `colleges_registry`
  (8791), `merged_colleges` (26)
- Restore example:
  `mongorestore --uri="$MONGO_URI" --db tru-main --collection college_details \
    /home/ramji/Desktop/course-search/db-backup/college_details-20261201-105508/tru-main/college_details.bson`

### Executed
1. `go run ./cmd/importcolleges -dir ui-backend/10-colleges -flush`
   → `flushed 1477`, `written=10 skipped=0`.
2. `university_names`: deleted 1467, kept 10 (derived from `college_details`,
   so future `seedmasters` runs stay consistent).
3. `colleges_registry`: deleted 8782, kept 9 matching entries. The registry is
   the 2027 import queue, not served colleges; no registry entry existed for
   the Bangladesh name variant.
4. Flushed stale `college:*` Redis keys (4 removed, DBSIZE 0).
5. Left untouched (history/user data, not served colleges): `merged_colleges`,
   `colleges_audit_trail`, `colleges_schedules`, `pipeline_runs/tasks`,
   `search_analytics`, `student_surveys`, `enquiries`, `qs_*`, `countries`,
   `users`, billing/test collections.

### Post-reset verification (live API :7500)
- `/api/all-colleges` → 10 docs, every row `total_files: 12, files_completed: 12`
- `/api/countries` → the 10 countries
- `/api/college/section-status` → 7 colleges 12/12; AGSM (no UG — postgraduate-only
  school), AIUB (no PhD), Antwerp (no UG) honestly report 11/12 because their
  source `ug.json`/`phd.json` genuinely contain zero courses/programs. Not a bug.
- `/api/compare?names=...` → 2/2; `/api/admin/approved-colleges` → total 10;
  admin masters `university-names` → 10 rows.
- `go build/vet/test ./...` clean; `npx tsc --noEmit` clean.
- `cmd/preflight`: 8 → **7 warnings** (the "871 approved colleges have no
  overview" gap is resolved; remaining warnings are config-only).

### Code changes alongside the reset
- `controllers/college/section_status.go`: section status now also honours
  `files["overview.json"].overview.about/summary` and `files/*.json` payloads
  (`scholarships`, `placements`, `admissions`, `campus`, `fees`, `rankings`,
  `student_statistics`) instead of only flattened top-level fields — previously
  a fully-imported college could show `scholarships` as unscanned.
- `controllers/college/section_status_test.go`: new tests for the files-based
  detection (nested overview, flat body, scholarships, flat placement keys).
- `cmd/preflight/main.go`: overview coverage now checks top-level
  `about`/`summary` **or** `files["overview.json"].overview.about/summary`;
  message reworded from "about/summary" to "overview section".
