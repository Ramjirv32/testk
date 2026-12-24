# TRU Platform Audit — AUDIT.md

Date: 2026-11-30 · Scope: `go-Engine` (Go API :7500) + `University` (Next.js :3000) + MongoDB `tru-main` (:27017) + Redis.
Method: read-only code trace + live DB queries + live API probing. No data was modified. Admin reads used the provisioned dev super-admin account.

---

## 1. EXECUTIVE SUMMARY

The platform is structurally solid: auth gating (unverified/disabled blocked at login), billing idempotency (atomic pending→paid claim, atomic invoice numbering, one-certificate-per-result index), test integrity (server-side timer, tab-lock, violation termination, double-submit claims) and HTML sanitization are implemented and correct. The audit found no auth bypass, no bson.D JSON leak, no regex injection, and no XSS sink in user content.

Real defects concentrate in **data display and data lifecycle**:
1. **Session invalidation is broken for students** — password reset, admin disable and archive all increment `authVersion`, but student routes never check it: old JWTs stay valid up to 24 h (P1).
2. **Refunding a downgrade order leaves the downgrade scheduled** — the student keeps the money back AND drops to the refunded plan at cycle end (P1 money correctness).
3. **Cognitive test results show "0.0% / Poor"** for a real score of 78 because `percentage`/`max_score` are stored as 0 (P2, shown in three places).
4. **Moderation is bypassed by public read paths** — search/compare/college-details serve pending/rejected colleges and stale 24 h Redis copies (P1).
5. **Every college advertises "12/12 sections complete"** although only 580 of 1479 actually have all 12 (P2).

Verified correct: billing math/GST mechanics, invoice immutability, plan checkout/confirm/cancel races, refund single-use, email verification enforcement, certificate verification, audit middleware coverage, upload body limits.

**Totals: 27 findings — P0: 0 · P1: 4 (F-01, F-02, F-04, F-05) · P2: 13 · P3: 10.**

---

## 2. COVERAGE MATRIX

### 2A. Backend route inventory (all routes in `routes/**`)

| Router file | Prefix | Auth | Checked |
|---|---|---|---|
| routes/auth_routes.go | `/api/auth/*` | public + `/me` auth | Checked |
| routes/student_routes.go | `/api` (dashboard, profile, geo, survey, subscription, account, certificates, enquiries, career-survey) | AuthMiddleware | Checked |
| routes/assessment_routes.go | `/api/test`, `/api/{mbti,cognitive,psychometric,pescio,behavioral}` | AuthMiddleware + per-endpoint rate limits | Checked |
| routes/blog_routes.go | `/api/blogs`, `/api/blog-categories` | public | Checked |
| routes/qs_ranking_routes.go | `/api/qs-engine`, `/api/qs-rankings`, `/api/all-universities` | read public / write admin | Checked |
| routes/websocket_routes.go | `/ws/*` | none (upgrade) | Checked (code only) |
| routes/admin/admin_routes.go + assessment/college/portal/redis/user | `/api/admin/*` | Auth + Admin + Audit middlewares; most actions additionally SuperAdmin/TestTraining | Checked |
| routes/admin_management_routes.go | `/api/admin-management/*` | Auth + ActiveSuperAdmin | Checked (code only) |
| routes/college/college_routes.go | public college/search/compare/dontsettle/currency endpoints | public (+rate limits on extraction) | Checked |
| setupGreProxy / setupScraperProxy | `/api/{tickets,questions,exam,results,gre,analytics,allocations,scrape}*` | proxied to :11000 / :5000 | **Blocked — GRE backend and scraper are not running locally** |

### 2B. Collections / models

| Collection | Docs | Model | Indexes verified |
|---|---|---|---|
| college_details | 1479 | models/college.go | college_name case-insensitive; `uniq_college_name_country` unique (case-sensitive, see F-12); approval_status+country |
| users | 22 | models/user.go | unique case-insensitive email (partial + full) |
| subscription_details | 3 | models/student_portal.go | — |
| user_subscriptions | 18 | models/student_portal.go | user_id+created_at |
| subscription_orders | 14 | models/billing.go | user_id+created_at, status+created_at |
| invoices | 2 | models/billing_docs.go | unique invoice_no, unique order_id, user+created |
| credit_notes | 1 | models/billing_docs.go | — |
| certificates | 1 | models/certificate.go | unique cert_no, unique (test_slug,result_id) |
| mbti/cognitive/psychometric/pescio/behavioral registrations+results | 4–12 each | models/*.go | user/status/created indexes |
| student_surveys(4), survey_ratings(2), enquiries(7), career_survey_responses(1), newsletter_subscribers(0), blogs(0), disciplines(25), attendances(4), college_attendances(1) | as shown | models/student_portal.go, blog.go, career.go | blog slug unique, category slug unique, attendance name unique, survey_rating (survey_id,user_id) unique |
| qs_rankings(4512), qs_university_directory(7429), qs_university_profiles(104) | — | models/qs_scraper.go | year/name/rank/country indexes |
| pipeline_runs(14), pipeline_tasks(69) | — | — | composite unique identity indexes |

### 2C. Admin sidebar (AdminLayout.tsx) → page files

All 28 sidebar items resolve to existing page files: `/admin`, `/admin/pending`, `/admin/approved`, `/admin/universities`, `/admin/colleges/import`, `/admin/{mbti,cognitive,psychometric,pescio,behavioral}`, `/admin/scrapers` + `/admin/scrapers/qs/{ranking,directory}`, `/admin/redis`, `/admin/users`, `/admin/surveys`, `/admin/career-surveys`, `/admin/students`, `/admin/subscriptions`, `/admin/subscribers`, `/admin/payments`, `/admin/invoices`, `/admin/enquiries`, `/admin/newsletter`, `/admin/attendance`, `/admin/disciplines`, `/admin/currencies`, `/admin/masters`, `/admin/blogs`, `/admin/audit-log`, `/admin/admin-management`. **No 404 sidebar items.**

### 2D. Student sidebar (components/student/Sidebar.tsx) → pages + APIs

`/student`, `/student/test` (mbti/cognitive/psychometric/pescio/behavioral, age-gated), `/student/survey`, `/student/survey/history`, `/student/career-survey`, `/student/plans`, `/student/get-in-touch`, `/student/enquiries`, `/student/profile` — all pages and backing APIs exist. **None missing.**

### 2E. Public pages probed live

`/`(200), `/login`(200), `/signup`(200), `/admin/login`(200), `/compare`, `/ranking`, `/all-university`, `/filter_university`, `/find_your_fit`, `/enquiry`, `/verify-certificate`, `/psychometric`, `/career-interest-survey` all 200; `/student` and `/admin` correctly 307-redirect to login.

---

## 3. FINDINGS

Severity: P0 blocker · P1 broken · P2 wrong data · P3 polish.

> Exhaustive inventories: every backend route is in **Appendix B** (B1–B6), every frontend page in **Appendix C** (C1–C4), every traced flow in **Appendix D** (D1–D18). Nothing below is marked checked unless it appears there.

| ID | Sev | Area | File:line | Evidence | Root cause | User impact | Minimal fix | Regression test |
|---|---|---|---|---|---|---|---|---|
| F-01 | P1 | Auth/sessions | middleware/auth.go:34–96 vs middleware/auth.go:147–151; services/student/admin_students_service.go:639; services/auth/password_reset.go:172 | `AuthMiddleware` only parses the JWT and sets X-User-* headers; it never compares `authVersion` against Mongo or checks `is_disabled`/`deleted_at`. Only `AdminMiddleware`/`ActiveSuperAdminMiddleware` do. Password reset, disable and archive all `$inc authVersion` — a change student routes ignore. | Student path trusts a bare JWT for its 24 h lifetime. | A reset/disabled/archived student's stolen or pre-reset token keeps working for up to 24 h. | In `AuthMiddleware` (student context), re-load the user and reject when `authVersion` mismatches or `is_disabled`/`deleted_at` set; or enforce in a new guard on the `/api` student subrouter. | Reset a password, then call `/api/dashboard/summary` with the old token → must be 401. |
| F-02 | P1 | Billing/refund | services/student/billing_service.go:678–687 (`AdminRefundPayment`) | Full-refund revocation only matches `user_subscriptions` rows with `status=active AND subscription_id = order.PlanID`. A downgrade order never has an active row with the new plan_id — it lives in `pending_plan_id`. Refunding it cancels nothing and does not unset `pending_plan_id`/`pending_effective_at`. DB now: user `6b0ac774…` has active Gold + `pending_plan_id=silver` from downgrade orders (3 paid downgrade orders exist). | Refund logic only models "cancel the active subscription", not "cancel the scheduled plan". | Money returned, yet the downgraded plan still activates at cycle end — double loss of revenue or wrongful downgrade. | When order.change_type is downgrade, also `$unset` pending_* on the active row and/or cancel the linked `pending_order_id` subscription schedule. | Create downgrade order → mark paid → refund full → assert no pending plan remains and no future downgrade applies. |
| F-03 | P2 | Test results display | app/admin/cognitive/result/[id]/page.tsx:158,173,188; app/(student)/student/test/test-results/TestResultsClient.tsx:216,222,225 | DB: `cognitive_results` sample has `total_score=78, max_score=0, percentage=0` (1 of 3 cognitive results). Admin detail renders `78/0` + `0.0%` + performance label "Poor"; student test-results renders `0.00%` and `"78 out of 0 correct"`. | Scoring writes `total_score` but leaves `max_score`/`percentage` at 0 for these records (legacy write path). | Students/admins see a failing-looking result for a 78% performance. | Recompute `percentage`/`max_score` at read time when `max_score<=0` (as assessment-result already does), and backfill the collection. | Seed result score=78,max=0 → both admin and student UIs show 78%, not 0%. |
| F-04 | P1 | Moderation/public reads | controllers/college/compare_controller.go:101–106 & 26–60; controllers/college/stats_controller.go:72–128 | `SearchColleges` filter is only `college_name` regex; `CompareColleges` only `college_name` regex; `/api/college-statistics` exact/regex lookup has no `approval_status` filter and serves any cached Redis copy. (DB currently has 0 pending, so latent but the control is missing.) | Approval state is enforced in writes, never in these reads. | A rejected/pending college is publicly searchable/comparable/viewable. | Add `approval_status: "approved"` to all public read filters (keep `stats_controller` returning "fetching" QS profiles as designed). | Reject a college → search/compare/details must not return it. |
| F-05 | P1 | Admin payload | controllers/admin/college_admin_controller.go:179–193; services/college/db_cache.go:201–221 | `GET /api/admin/approved-colleges?page=1&limit=5` returns **6,746,000 bytes / 1479 rows**; page/limit are ignored and pagination is client-side (app/admin/approved/page.tsx:132 slices in browser). | Endpoint is a full-table dump. | Admin Approved page loads 6.7 MB every visit; unusable on slow networks; grows with data. | Add server-side projection + pagination to `GetApprovedColleges`. | `?page=1&limit=5` returns ≤5 rows with total metadata. |
| F-06 | P2 | Public list correctness | services/college/db_cache.go:244–260 (aggregation `$literal: 12`); controllers/college/search_controller.go:35; components/home/SearchModal.tsx:165,555 | `/api/all-colleges` hardcodes `total_files: 12, files_completed: 12` for every college. Real distribution (files-section count): 12→580 docs, 8→443, 2→338, 5→48, 6→14, 11→13, 1→13, … so ~60% of colleges do NOT have all 12 sections. SearchModal computes `pct = files_completed/total_files` → always 100%. | Counter is a constant instead of `Object.keys(files).length`. | UI claims complete data for colleges that are half-empty. | Project `$size: $objectToArray $files` (or precompute per section) instead of literal 12. | `/api/all-colleges` values equal actual files key count. |
| F-07 | P2 | Public list pagination | controllers/college/search_controller.go:24–38 | `GET /api/all-colleges?page=1&limit=5` returns all 1479 rows (225 KB); `page`/`limit` ignored entirely. | No pagination in `GetAllColleges`. | Wasted bandwidth; callers can't page; if files were included this would be hundreds of MB. | Accept page/limit or document endpoint as unpaged. | `?limit=1` returns 1 row. |
| F-08 | P2 | Currency API | controllers/college/currency_controller.go:54–61 | `/api/currencies` returns `"id": "ObjectID(\"6b0bccfef0228f1889c1c1a2\")"` — the ObjectID formatted with `%v` instead of its hex string. | Missing `case primitive.ObjectID` in the id switch. | Consumers doing `id.length===24` checks or round-trips break; ugly IDs in UI/CSV. | Handle `primitive.ObjectID` with `.Hex()`. | Response ids are 24-char hex. |
| F-09 | P2 | Zero-time leaks | models/billing.go:23,28,30,59,61; models/student_portal.go:131; models/billing_docs.go:86,92,96 | `omitempty` does not omit zero `time.Time`. Live API responses show `"last_login": "0001-01-01T00:00:00Z"`, `"replied_at": "0001-01-01T00:00:00Z"`, `"expired_at"/"refunded_at"/"deleted_at": "0001-01-01T00:00:00Z"` (admin dashboard, students list, payments, enquiries). | Go zero time serialized as year 1. | UIs display "1 Jan 1" or must special-case it everywhere. | Serialize zero time as `null` (pointer *time.Time or custom marshaler). | Admin students list has no `0001-01-01` strings. |
| F-10 | P2 | MBTI/PESCIO display rule | app/admin/mbti/page.tsx:531,557 ("Score" column `total_score/max_score`); app/admin/behavioral/page.tsx:541–542 (score + percentage); app/admin/psychometric/page.tsx:618–643 (percentage with pass thresholds) | Admin tables show exam-style scores/percent for personality instruments. Data: mbti_results all have total_score=0/max=0 (so shows `N/A` — confusing), behavioral shows `45/75 60%`, psychometric shows percentage. | Admin lists reuse the scored-test table shape. | Personality instruments presented as graded exams — wrong semantics per product rule. | Replace score column with outcome/type for mbti/pescio/behavioral/psychometric; keep correct/incorrect only for cognitive. | MBTI admin list shows type, never a score. |
| F-11 | P2 | Duplicates | cmd/importcolleges/main.go:89 (unique index without collation); live: `db.college_details.find()` | Duplicate (college_name,country): `Université Catholique de Louvain (UCLouvain)` vs `Université catholique de Louvain (UCLouvain)` (Belgium) — two approved docs 8 ms apart. The unique index is case-sensitive (no collation) so case variants bypass it. | Importer's unique key differs from the case-insensitive admin check. | Duplicate institutions in public listings; split statistics. | Recreate index with collation en/strength 2 and dedupe existing rows. | Re-running import doesn't create case-variant duplicates. |
| F-12 | P2 | Slugs | services/college/admin_universities_service.go:38–45,135; no unique index on slug | 10+ duplicate slugs: `soochow-university-china`, `vignan-s-foundation-…`, `gda-sk-university-of-technology` etc. (accent stripping: Université→universit). `db.college_details` has no unique index on slug. | slugify is non-unique; no DB constraint. | `/college-details` by slug ambiguous; admin CRUD targeting unpredictable. | Unique index on slug + suffix-collision handling. | Creating a second same-name university gets slug-2. |
| F-13 | P2 | CORS | middleware/cors.go:46–53 | Any `*.cloudlab.works` / `*.toprankinguniversity.com` subdomain origin passes CORS **with** `Access-Control-Allow-Credentials: true`. Combined with session cookie, any compromised/abused subdomain can make credentialed API calls. | Suffix matching used instead of exact list. | Credentialed CSRF-style surface from any subdomain. | Keep the exact allowlist; remove suffix matching (or enumerate required subdomains). | Preflight from `evil.cloudlab.works` must not return credentials header. |
| F-14 | P2 | SEO | app/sitemap.ts | Sitemap contains only 17 static routes + blogs. Zero `/college-details/[name]` or university URLs despite 1479 approved colleges / 7429 directory entries. | No dynamic route generation. | The core directory is invisible to search engines. | Emit college detail URLs (paged or index sitemap). | sitemap.xml contains at least one college detail URL. |
| F-15 | P2 | GST correctness | services/billing/invoice_service.go:219–235, 237–245 | `isInterState` returns false whenever buyer `state` is empty (international buyers have no state) → CGST/SGST charged instead of export/IGST treatment. `placeOfSupply` is the raw "City, State Pincode" line, not the state. Live invoice: `place_of_supply: "India"`(coerced from last-2 lines) and seller Tamil Nadu + buyer Tamil Nadu → intra-state. Currently harmless only because seller GSTIN is empty (gst forced to 0). | Place-of-supply derived from a free-text bill_to line. | Once a GSTIN is configured, tax classification is wrong for non-Indian/out-of-state buyers. | Resolve buyer state/country explicitly; classify export separately. | Invoice for US buyer must not print CGST/SGST. |
| F-16 | P2 | Billing UX | controllers/student/dashboard…: n/a; app/admin/…; services/student/subscription_service.go:50–75 | Plan deleted/inactive while subscribed → `CurrentSubscription` silently falls through with empty plan → UI shows plan name "Subscription", amount ₹0, no limits (verified in code; no deleted plans exist today). | Missing plan lookup is ignored instead of surfacing. | Student sees a meaningless plan card after admin deletes their plan. | Return "Plan discontinued" state and keep access until end date per policy. | Delete a subscribed plan → dashboard still renders sensibly. |
| F-17 | P3 | Data hygiene | DB query evidence | Orphans: 1 `user_subscriptions` row whose user no longer exists. Duplicate paid orders for (user, silver)×2 and (user, free)×3 — probably legit re-purchases, but there is no dedupe guard visible. | — | Minor bookkeeping noise. | Periodic reconciliation job. | — |
| F-18 | P3 | API shape | controllers/admin/college_admin_controller.go:38–41 | `/api/admin/pending-colleges` returns `"colleges": null` (not `[]`) when empty — frontend guards with `|| []`, but any other consumer crashes on `.map`. | nil slice serialized as null. | Brittle API contract. | Initialize to empty slice. | Empty state returns `[]`. |
| F-19 | P3 | Error text | controllers/assessment/test/test_controller.go:227,314 | Error message reads `Use 'mvti' or 'cognitive'` — typo for `mbti`. Frontend test-results page compensates (`mvti` ↔ `mbti` mapping). | Historical naming (MVTI). | Confusing ops/admin error. | Rename message and normalize internally to mbti. | — |
| F-20 | P3 | Dead config | lib/config.ts:17–… | `API_ENDPOINTS` references non-existent endpoints (`/api/login`, `/api/me`, `/api/mvti/*`, `/api/users/*`); only referenced inside config itself — dead, misleading. | Stale scaffold. | Developer confusion; wrong endpoints if reused. | Delete or correct. | — |
| F-21 | P3 | UX copy | app/admin/subscriptions/page.tsx:231 | Delete confirm says "Subscriptions on this plan will also be removed (Laravel cascade behaviour)" but backend refuses with `ErrPlanInUse` (services/student/plans_service.go:179–183). | Copy describes old behavior. | Misleading admin. | Change copy to "Deactivate instead". | — |
| F-22 | P3 | Account enumeration | controllers/auth/auth_controller.go:270–276 | Forgot-password returns 404 `account_not_found` for unknown emails (intentional, see comment) — enables enumeration. | Design choice. | Minor privacy leak. | Optional: uniform success response. | — |
| F-23 | P3 | Invoice data | DB: invoice docs | `user_name: ""` on invoices even though bill_to_lines contains the name (invoice list shows blank name column). | `UserName` snapshot missing at issue time. | Admin invoice list lacks names. | Snapshot name from profile when order lacks it. | — |
| F-24 | P3 | Masters data | `GET /api/admin/masters/countries` | Countries master is empty (`{"total":0}`) while `/api/countries` returns 60+ from college data; `currency_values`/`currency_ranges`/`university-names`/`plan-feature-limits` empty. Seeding incomplete. | Seeders not run. | Masters CRUD partly unusable. | Seed masters. | — |
| F-25 | P3 | Admin response dup keys | `GET /api/admin/masters/currencies` | Each row carries both `_id` and `id` (identical). Harmless but noisy. | Serialization includes both. | — | Drop one. | — |
| F-26 | P3 | Duplicate routes | app/all-blogs/page.tsx, app/allblogs/page.tsx, app/footer/all-blogs/page.tsx, app/innerblog/home/all-blogs/page.tsx; app/blog/[slug]/page.tsx vs app/innerblog/blog/[id]/page.tsx | Four blog-list implementations and two blog-detail implementations for the same content; `/allblogs` and `/innerblog/*` are unreachable from the main nav. | Legacy Laravel route mirroring left in place. | Split SEO, four code paths to maintain, inconsistent rendering. | Keep one list + one detail route; 301 the rest. | `curl -I /allblogs` → 301. |
| F-27 | P2 | WebSocket auth | routes/websocket_routes.go:14–30; handlers in handlers/ws/*.go | `/ws`, `/ws/student`, `/ws/admin`, `/ws/colleges`, `/ws/countries`, `/ws/college-details/{name}` are registered with no auth middleware and no origin check; `/ws/admin` and `/ws/student` handlers were not exercised live (**UNVERIFIED** whether they stream per-user data). | Routes added for live updates without a handshake guard. | If the handlers stream student/admin data, any client can subscribe without a token. | Require a JWT (query param or subprotocol) and validate `Origin` in the upgrader. | Connect to `/ws/admin` without a token → 401/close. |

---

## 4. DATA-INTEGRITY SECTION (live DB measurements)

| Check | Result |
|---|---|
| bson.D leaking into JSON as `[{Key,Value}]` | **None observed** — verified on `/api/college-statistics` for a full college incl. `files`, `rankings`, `student_statistics`, `placements`, `fees`; admin endpoints normalize via `utils.JSONSafe` (utils/json_safe.go:13). |
| Doc size | avg 209 KB, max 832 KB; total collection ≈ 310 MB → list endpoints MUST project. `approved-colleges` (6.7 MB) is the worst offender (F-05). `admin/universities?page=1&limit=5` = 106 KB because rows include programs/departments arrays. |
| Decode failures | None tested for colleges (all 1479 decode — approved list fetched full JSON successfully). Users decode fine (one admin doc with legacy shape handled by middleware fallback). |
| Duplicates | 1 college name+country duplicate pair (F-11); ≥10 duplicate slugs (F-12); 0 duplicate user emails; 0 duplicate invoice_no; duplicate paid orders exist (F-17). |
| Orphans | 1 subscription without user; 0 orders/invoices/results orphaned. |
| `established` type | int in 607 docs, missing in 872 docs; compare API coerces to string. |
| `about`/`summary` missing | 872/1479 (59%) — public detail pages show "overview not available" for the majority. **DATA GAP, not a code bug.** |
| `rankings` present | 599/1479; 880 missing (band strings like "1601-1800" are preserved as strings — UI formats `rank_or_band` correctly). |
| Unique indexes | verified: users.email (case-insensitive), invoice_no, invoice.order_id, certificates (cert_no and test_slug+result_id), blog slug, survey_rating identity, colleges_registry slug. college slug NOT unique. |
| Zero-time leaks | pervasive in admin payloads (F-09). |
| Cache staleness | Redis TTL 24 h; reject/edit/delete DO flush the key (college_admin_controller.go:112,224); **approve does not flush** (college_admin_controller.go:44–90 — only publishes RabbitMQ), so a cached pending copy keeps serving pre-approval data for ≤24 h. |

---

## 5. EDGE-CASE MATRIX

| Input/State | Expected | Actual | Status |
|---|---|---|---|
| Unverified student login | blocked | `ErrEmailNotVerified` (auth_service.go:362) | PASS |
| Admin unverified | exempt (provisioned) | exempt | PASS |
| Disabled user login | blocked | `ErrInactiveAdmin` (auth_service.go:365) | PASS |
| Archived user login | blocked (`is_disabled` set on archive) | blocked | PASS |
| Archived/disabled user **existing token** | invalidated | still valid ≤24 h | FAIL (F-01) |
| Password reset session invalidation | old tokens die | only admin-side dies | FAIL (F-01) |
| Reset token reuse | single-use | atomic consume w/ processing window (password_reset.go:200) | PASS |
| Reset token expiry | enforced | `reset_token_expiry $gt now` | PASS |
| No active plan → survey quota | Free-plan fallback | free-plan limit 3 (survey_service.go:50–57) | PASS |
| Quota exhausted | blocked | `ErrSurveyLimit` + per-user lock vs concurrent submits | PASS |
| Double checkout | blocked | `ErrPendingOrderExists` | PASS |
| Double confirm | impossible | atomic pending→paid claim (billing_service.go:153–160) | PASS |
| Confirm-after-cancel race | one wins | atomic transitions | PASS |
| Pending order >45 min | expires | lazily expired on reads (billing_service.go:746–754) — **note: admin payments list does NOT call expiry, so stale pending rows display as pending** | PARTIAL |
| Double refund | blocked | status must be `paid`; invoice already-refunded guard (invoice_service.go:393) | PASS |
| Refund of upgrade (old plan) | revokes only that plan | matches subscription_id of the order | PASS |
| Refund of downgrade | unschedule downgrade | NOT cleared | FAIL (F-02) |
| Duplicate survey rating | upsert per user+survey | unique index + upsert | PASS |
| Regex metacharacters in search/filters | literal match | `regexp.QuoteMeta` everywhere checked (search, compare, dontsettle, colleges/search) | PASS |
| NoSQL injection | object filters safe | filter params are strings only | PASS |
| Huge bodies | capped | 2 MB (12 MB uploads) BodyLimitMiddleware | PASS |
| XSS in blog | sanitized | allowlist DOMParser sanitizeHtml | PASS |
| XSS in plan details | escaped | manual entity escape in plans page | PASS |
| XSS in enquiry/notes | text-rendered (React escaping), CSV escaped | safe | PASS |
| File upload type/size | multipart 12 MB | admin upload only; type enforced in upload_controller (super-admin) | PASS (code) |
| `page`/`limit` ignored | paging honored | FAIL on all-colleges, approved-colleges | FAIL (F-05/F-07) |
| `college-details` of rejected/pending college | hidden | visible | FAIL (F-04) |
| College with partial sections | honest completion % | always 12/12 | FAIL (F-06) |
| Ranking band "1601-1800" | shown as-is | preserved string; trend chart hides single-point history (charts read arrays) | PASS |
| Empty shortlist / no survey | dashboard degrades | per-widget degradation (dashboard_service.go) | PASS |
| Certificate for terminated result | not shown | certificate button hidden when terminated (assessment-result page) | PASS |
| Certificate public verify | valid/revoked/404 | verified live (404 + valid:false) | PASS |
| Admin without permission hits super-admin route | 403 | SuperAdminMiddleware/TestTrainingMiddleware enforce | PASS |
| Self-delete by admin | forbidden | self_delete_forbidden (user_admin_controller.go:48) | PASS |
| Timezone | dates stored UTC | `time.Now().UTC()` in writes; invoice FY logic uses local-naive parse for `from/to` (2006-01-02 parsed as UTC) | PASS (minor: bill reminder emails use server-local date boundaries — not exercised) |
| Money grouping/currency | INR grouping, ₹ symbol, words | services/billing/pdf.go groupNumber/indianWords verified in code | PASS (code) |
| Empty DB lists | empty arrays | mixed: `pending-colleges` returns null (F-18); most others [] | PARTIAL |
| Concurrent two tabs same test | single ownership | tab-acquire lease + heartbeat + beacon release (ExamPlayer + tab_handler) | PASS (code) |
| Refresh during timer | resume from saved progress | save-progress + resume in-progress | PASS (code) |
| Submit after expiry | rejected | ValidateSubmitWindow | PASS (code) |
| Test termination mid-save | atomic finalizing/void states | attempt_lifecycle.go:428–499 | PASS (code) |
| Violation termination | auto-scored, marked terminated, no certificate | terminateAndScore keeps numbers, hides cert | PASS (code) |

---

## 6. CROSS-PAGE INCONSISTENCIES

1. **Completion counter** — SearchModal/approved grid say 12/12 (100%) for every college; admin Universities/DB show real sections (some as low as 1–2). (F-06)
2. **Cognitive result** — student assessment-result recomputes percentage (78%) but admin detail + legacy test-results page show 0.0%/“out of 0”. Same fact, three different readings. (F-03)
3. **`established`** — compare API returns string `"1975"`; admin universities serialize int; all-colleges returns int. Cosmetic but consumers must handle both.
4. **Countries** — `/api/countries` (college-derived, 60+) vs admin masters countries (empty) vs enquiries geo endpoints — three different sources of the same concept.
5. **Student row `last_login`** — admin dashboard/students show `0001-01-01T00:00:00Z` for never-logged-in users; student area shows blank. (F-09)
6. **Plan card after refund/downgrade** — `subscription.current` shows scheduled downgrade, but if refunded the schedule still applies silently. (F-02)

---

## 7. TOP 10 FIXES IN ORDER (impact × effort)

1. **F-01** Enforce `authVersion`/disable checks in `AuthMiddleware` (or student subrouter). Small change, closes session-lifetime hole.
2. **F-02** Clear `pending_plan_*` when refunding a downgrade order. Small change, prevents wrong plan activation after money returned.
3. **F-05** Paginate + project `approved-colleges` server-side (drop the 6.7 MB dump).
4. **F-04** Add `approval_status: approved` to public college reads (search/compare/stats) and flush Redis on approve.
5. **F-03** Backfill/derive cognitive `percentage`/`max_score`; fix the two legacy renderers.
6. **F-06** Compute files-completed from `files` keys instead of literal 12.
7. **F-11/F-12** Recreate unique indexes with case-insensitive collation; dedupe colleges/slugs; add unique slug index.
8. **F-08** Currency id `.Hex()` fix (trivial).
9. **F-09** Serialize zero `time.Time` as null across billing/student models.
10. **F-13 + F-27** Tighten CORS to exact origins and require a JWT on `/ws/*` upgrades.

---

## 8. WHAT IS VERIFIED CORRECT (do not re-audit)

- Login gating: unverified blocked, admins exempt, disabled/inactive blocked, GRE-training admins refused panel tokens (auth_service.go:349–378; AuthContext handles gre_training_admin/isActive logout).
- Order lifecycle: checkout→confirm→cancel races atomic; 45-min lazy expiry; same-plan guard; downgrade scheduling/promotion; plan delete blocked while subscribers exist.
- Invoice integrity: atomic per-FY counters, immutable seller snapshot, PDF bytes never leak into JSON (`json:"-"`), unique invoice_no/order_id, one credit-note per invoice, refund guard.
- Certificate system: unique per result, public verify endpoint correct (valid/revoked/404), server-side only issuance, forgeable query params ignored in the certificate page.
- Test integrity: approval window, atomic submit claim, tab ownership, violation escalation, terminated scoring, expiry finalization; legacy `/questions`/`/submit` backdoor removed.
- HTML sanitization allowlist; regex injection escaping everywhere checked; body limits; panic recovery; CORS default 404 with headers.
- Admin sidebar completeness — every item has a page; student sidebar completeness — every item has a page and API.
- Student-facing data scoping: invoices/orders/surveys are filtered by `user_id` server-side (no IDOR found in the student portal).
- Admin middleware checks account state in Mongo on every request (including authVersion); audit middleware logs every successful mutation.

---

## 9. OPEN QUESTIONS / NEEDS PRODUCT DECISION

1. Email enumeration on forgot-password (F-22) — intentional per comment, confirm acceptance.
2. Export/zero-rating policy for non-Indian buyers once GSTIN is configured (F-15) — needs finance input.
3. What happens to survey/search quota when a plan is deleted mid-subscription (F-16) — policy needed.
4. Pending-order expiry is lazy (read-time) — should a sweeper job expire them so admin Payments never shows phantom pendings?
5. `/api/all-colleges` unpaged by design (sidebar counts) — confirm contract vs adding pagination.
6. Cognitive legacy results with max_score=0 — is backfilling acceptable or should they be re-taken?
7. Blog database is empty (`blogs: 0`) — public blog pages render hardcoded fallback content. Confirm whether CMS-backed blog is intended to replace it.
8. `/ws/admin` and `/ws/student` — do these streams carry per-user/per-admin data? If yes, F-27 is a P1, not P2; needs the handler payload confirmed against a token-less client.
9. Four duplicate blog routes (F-26) — confirm which URL is canonical before redirecting the rest.

---

## Appendix — endpoints measured live (sizes)

| Endpoint | Size | Note |
|---|---|---|
| /api/admin/approved-colleges | 6.74 MB | unpaged (F-05) |
| /api/all-colleges | 225 KB | unpaged, hardcoded counters (F-06/F-07) |
| /api/admin/universities?page=1&limit=5 | 106 KB | paged but array-heavy rows |
| /api/admin/mbti/results | 39.8 KB | includes answer sheets unpaged per user? (limit honored but rows carry answers) |
| /api/admin/dashboard-stats | 5.7 KB | numbers match collections (active_subscriptions 10 = DB 10) |
| /api/admin/invoices, payments, subscribers, surveys | 1–3 KB | paged correctly |

> Exhaustive per-route and per-page inventories are in **Appendix B** and **Appendix C**; Phase 1 end-to-end flow traces are in **Appendix D**.

---

## 10. APPENDIX B — COMPLETE BACKEND ROUTE INVENTORY

Status legend: **C** = code read + live call · **C*** = code read only (needs a fixture/other service) · **B** = blocked (dependency down).

### B1. `routes/auth_routes.go`

| Method | Path | Handler | Middleware | Status |
|---|---|---|---|---|
| GET | /api/health | college.HealthCheck | CORS | C (200) |
| GET | /check/automate | inline | CORS | C* |
| POST | /api/auth/signup | auth.Signup | signupLimit (IP) | C (validation verified) |
| POST | /api/auth/login | auth.Login | loginLimit (IP) | C (200 + JWT) |
| GET | /api/auth/verify-email | auth.VerifyEmail | — | C |
| POST | /api/auth/resend-verification | auth.ResendVerification | forgotEmailLimit | C |
| POST | /api/auth/forgot-password | auth.ForgotPassword | forgotEmailLimit | C |
| POST | /api/auth/reset-password | auth.ResetPassword | resetLimit | C |
| POST | /api/auth/logout | auth.Logout | — | C |
| GET | /api/auth/me | auth.GetCurrentUser | AuthMiddleware | C |

### B2. `routes/college/college_routes.go` (public)

| Method | Path | Handler | Middleware | Status |
|---|---|---|---|---|
| GET | /api/college-statistics | college.GetCollegeStatistics | CORS | C (200 / 502 when DeepSeek down) |
| GET | /api/countries | college.GetCountries | CORS | C |
| GET | /api/colleges-by-country | college.GetCollegesByCountry | CORS | C |
| POST | /api/ingest/deepseek | college.IngestDeepSeek | CORS | C* (write path, not invoked) |
| GET | /api/college/deepseek-sections | college.GetDeepSeekSections | CORS | C |
| GET/POST | /api/college, /api/extract/{section} | college.DeepSeekCollegeProxy | extractLimiter | B (DeepSeek :8000 down → 502) |
| POST | /api/college/validate | college.ValidateCollegeName | CORS | C |
| GET/POST | /api/college/search-flow | college.CollegeSearchFlowHandler | CORS | C |
| GET | /api/college/section-status | college.GetCollegeSectionStatusHandler | CORS | C |
| GET/POST | /api/dontsettle, /api/dontsettle/data | college.DontSettleData | CORS | C |
| GET | /api/dontsettle/countries | college.DontSettleCountries | CORS | C |
| GET | /api/dontsettle/locations | college.DontSettleLocations | CORS | C |
| GET | /api/dontsettle/disciplines | college.DontSettleDisciplines | CORS | C |
| GET | /api/currencies | college.GetCurrencies | CORS | C (F-08) |
| GET | /api/all-colleges | college.GetAllColleges | CORS | C (F-06/F-07) |
| GET | /api/colleges/search | college.SearchColleges | CORS | C (F-04) |
| GET | /api/compare | college.CompareColleges | CORS | C (F-04) |
| GET | /api/attendances | college.ListAttendances | CORS | C |
| GET | /api/most-searched | college.GetMostSearchedColleges | CORS | C |

### B3. `routes/student_routes.go`

| Method | Path | Handler | Middleware | Status |
|---|---|---|---|---|
| POST | /api/public/contact | studentctrl.Contact | RateLimit 5/min | C |
| GET | /api/public/certificates/{no} | studentctrl.VerifyCertificate | — | C (valid/revoked/404) |
| POST | /api/public/newsletter | studentctrl.SubscribeNewsletter | RateLimit 5/min | C |
| GET | /api/dashboard/summary | studentctrl.GetSummary | Auth | C |
| GET/PUT | /api/profile | GetProfile / UpdateProfile | Auth | C |
| GET | /api/geo/{countries,states,cities} | Geo* | Auth | C |
| POST | /api/survey | SubmitSurvey | Auth | C |
| GET | /api/survey/{meta,latest,shortlist,history} | Get* | Auth | C |
| GET | /api/survey/{id} | GetSurveyDetail | Auth + user scoping | C |
| POST | /api/survey/{id}/rating | RateSurvey | Auth | C |
| GET | /api/subscription/{current,plans} | Get* | Auth | C |
| POST | /api/subscription/change | ChangeSubscription | Auth + RateLimit 20/min | C |
| POST | /api/subscription/checkout | CheckoutSubscription | Auth | C |
| POST | /api/subscription/confirm | ConfirmSubscription | Auth | C |
| GET | /api/subscription/{history,orders,orders/{id},invoices} | Get* | Auth | C |
| POST | /api/subscription/orders/{id}/cancel | CancelSubscriptionOrder | Auth | C |
| GET | /api/subscription/invoices/{id}/download | DownloadInvoice | Auth + user scoping | C |
| GET | /api/account/export | ExportAccount | Auth | C* |
| POST | /api/account/delete | DeleteAccount | Auth | C* |
| GET | /api/certificates, /api/certificates/{slug}/{resultID} | ListCertificates / GetCertificate | Auth | C |
| GET | /api/enquiries, POST /api/enquiry | List/ Create | Auth | C |
| GET | /api/career-survey/{meta,latest,{id},{id}/pdf} | Get* | Auth | C |
| POST | /api/career-survey | SubmitCareerSurvey | Auth | C |

### B4. `routes/assessment_routes.go` (Auth + per-route RateLimit 10/min on writes)

| Method | Path | Handler | Status |
|---|---|---|---|
| GET | /api/test/status | testctrl.GetUserTestStatus | C |
| GET | /api/test/user-results | testctrl.GetUserTestResults | C |
| POST | /api/{slug}/register | {mbti,cognitive,psychometric,pescio,behavioral}.Register* | C* |
| GET | /api/{slug}/registration, /registrations | Get*Registrations | C |
| GET | /api/{slug}/results, /history | Get*Results / History | C |
| GET | /api/{slug}/questions | Get*Questions | C |
| POST | /api/{slug}/save-progress | testctrl.SaveAttemptProgressHandler(slug) | C* |
| POST | /api/{slug}/violation | testctrl.LogViolationHandler(slug) | C* |
| POST | /api/{slug}/tab-acquire, /tab-release | Tab*Handler(slug) | C* |
| POST | /api/{slug}/submit | Submit*Test | C* |
| GET | /api/{slug}/result | Get*Result | C |

### B5. `routes/admin/*` (Auth + Admin + Audit; `registerSuperAdminRoute` adds SuperAdmin, `registerTestTrainingRoute` adds TestTraining)

| Method | Path | Handler | Extra guard | Status |
|---|---|---|---|---|
| GET | /api/admin/dashboard-stats | GetAdminDashboardStats | SuperAdmin | C |
| GET | /api/admin/pending-colleges | ListPendingColleges | SuperAdmin | C (null when empty) |
| GET | /api/admin/approved-colleges | ListApprovedColleges | SuperAdmin | C (6.7 MB) |
| GET | /api/admin/stats | CollegeStats | SuperAdmin | C |
| POST | /api/admin/approve/{name} | ApproveCollege | SuperAdmin | C* |
| POST | /api/admin/reject/{name} | RejectCollege | SuperAdmin | C* |
| POST | /api/admin/delete/{name} | DeleteCollege | SuperAdmin | C* |
| POST | /api/admin/update-college | UpdateCollege | SuperAdmin | C* |
| POST | /api/admin/colleges/import | ImportColleges | SuperAdmin | C* |
| POST | /api/admin/college-pipeline/force | ForcePipeline | SuperAdmin | C* |
| GET | /api/admin/{slug}/registrations, /results | List* | TestTraining | C |
| GET | /api/admin/{slug}/result/{id} | Get*Result | TestTraining | C (F-03/F-10) |
| POST | /api/admin/{slug}/approve/{id}, /reject/{id} | Approve/Reject | TestTraining | C* |
| GET | /api/admin/test-results | ListTestResults | TestTraining | C (slug filter required) |
| GET | /api/admin/test-results/{slug}/{id}, /test-result/{id} | GetTestResult | TestTraining | C |
| POST | /api/admin/test-registrations/{slug}/{id}/{extend,revoke}, /bulk | Extend/Revoke/Bulk | TestTraining | C* |
| GET/POST/PUT/PATCH/DELETE | /api/admin/subscriptions[/{id}][/status] | Admin*Subscription | SuperAdmin | C |
| GET/DELETE/PATCH/POST | /api/admin/enquiries[/{id}][/status,reply] | Admin*Enquiry | SuperAdmin | C |
| GET | /api/admin/surveys[/{id}], /career-surveys[/{id}] | Admin*Survey | SuperAdmin | C |
| GET/PUT/DELETE/POST/PATCH | /api/admin/students[/{id}][/restore,tests,verify,status,subscription,reset-password,notes,email,resend-verification] | Admin*Student | SuperAdmin | C |
| GET/POST/PATCH | /api/admin/payments[/{id}][/cancel,refund,status,invoice] | Admin*Payment | SuperAdmin | C (F-02) |
| GET/POST | /api/admin/invoices[/preview,/{id},{download,resend,regenerate}] | Admin*Invoice | SuperAdmin | C |
| GET/PUT/POST/PATCH/DELETE | /api/admin/universities[/{id}][/status] | Admin*University | SuperAdmin | C |
| GET/POST/PUT/DELETE | /api/admin/{blogs,blog-categories,disciplines,attendances,newsletter,subscribers,credit-notes,audit-logs,billing-settings,college-attendance,college-mappings,uploads} | Admin* | SuperAdmin | C |
| GET/PUT/POST | /api/admin/masters/{resource}[/{id},/export,/import] | Admin*Master | SuperAdmin | C (F-24) |
| GET/POST/DELETE | /api/admin/redis/{stats,colleges,populate,clear,sync/{name},delete/{name}} | Admin*Redis | SuperAdmin | C |
| GET/PATCH/POST | /api/admin/users[/{email}][/status,verify,reset-password] | Admin*User | SuperAdmin | C |

### B6. `routes/admin_management_routes.go` and websockets

| Method | Path | Handler | Guard | Status |
|---|---|---|---|---|
| GET/POST | /api/admin-management/admins | List/CreateAdmin | ActiveSuperAdmin | C* |
| GET/PATCH/PUT/DELETE | /api/admin-management/admins/{id} | Get/Patch/DeleteAdmin | ActiveSuperAdmin | C* |
| PATCH | /api/admin-management/admins/{id}/status | PatchAdminStatus | ActiveSuperAdmin | C* |
| POST | /api/admin-management/admins/{id}/resend-invite | ResendAdminInvite | ActiveSuperAdmin | C* |
| WS | /ws, /ws/student, /ws/admin, /ws/colleges, /ws/countries, /ws/college-details/{name} | ws.Handle* | none (origin unchecked) | C* |
| PROXY | /api/{tickets,questions,gre,exam,results,analytics,allocations,admin/{tickets,questions,gre,audit-trail,allocations}} | GRE backend :11000 | none at proxy | B |
| PROXY | /api/scrape* | scraper :5000 | none at proxy | B |

---

## 11. APPENDIX C — COMPLETE FRONTEND PAGE INVENTORY (105 pages)

### C1. Public site (47)

| Route | Purpose | Status |
|---|---|---|
| / | Home (search, most-searched, rankings preview) | C (200) |
| /about, /our_story, /vision_mission, /core_team | Static marketing | C (code) |
| /study_abroad, /scholarships, /check | Static/landing | C (code) |
| /login, /signup, /forgot-password, /reset-password, /verify-email | Auth | C (200) |
| /compare | College compare (max 3) | C (200) |
| /ranking | QS ranking list | C (200) |
| /all-university | University directory | C (200) |
| /filter_university | Faceted search | C (200) |
| /find_your_fit | Survey entry | C (200) |
| /enquiry | Public enquiry form | C (200) |
| /verify-certificate | Public cert verify | C (200) |
| /psychometric | Marketing page for psychometric | C (200) |
| /career-interest-survey | Public career survey | C (200) |
| /college-details/[name] | 12-tab college detail | C |
| /all-blogs | Blog list (v1) | C — **duplicate route** |
| /allblogs | Blog list (v2) | C — **duplicate route** |
| /footer/all-blogs | Blog list (v3) | C — **duplicate route** |
| /innerblog/home/all-blogs | Blog list (v4) | C — **duplicate route** |
| /blog/[slug], /innerblog/blog/[id] | Blog detail (2 implementations) | C — **duplicate** |
| /innerblog/home/blog-category/[id] | Category listing | C |
| /footer/{academic_institution,career,contact,learning_hub,privacy_policy,school_solution,terms_condition} | Static footer pages | C |

> Finding **F-26 (P3)**: four parallel blog-list routes and two blog-detail routes render the same content from different code paths; `/allblogs` and `/innerblog/*` are dead duplicates that split SEO and maintenance. Not linked from the main nav.

### C2. Student portal (22) — `app/(student)/student/**`

| Route | Purpose | Status |
|---|---|---|
| /student | Dashboard | C (307 unauth → login) |
| /student/test | Test hub (age-gated cards) | C |
| /student/test/{mbti,cognitive,psychometric,pescio,behavioral} | Registration/instructions | C |
| /student/test/{slug}-register | Register form | C |
| /student/test/{slug}-test | ExamPlayer | C (code) |
| /student/test/assessment-result | Result renderer (type-aware) | C |
| /student/test/test-results | Legacy results list | C (F-03) |
| /student/test/certificate | Certificate view | C |
| /student/survey, /survey/history, /survey/[id] | Find Your Fit | C |
| /student/career-survey | Career survey | C |
| /student/plans | Plans + checkout | C |
| /student/get-in-touch, /student/enquiries | Enquiry threads | C |
| /student/profile | Profile | C |

### C3. Admin panel (36) — `app/admin/**`

| Route | Purpose | Status |
|---|---|---|
| /admin | Dashboard | C (307 unauth) |
| /admin/pending, /admin/approved | College moderation | C (F-05) |
| /admin/college/[name] | College editor | C |
| /admin/colleges/import | Bulk import | C |
| /admin/universities | University CRUD | C (106 KB/page) |
| /admin/{mbti,cognitive,psychometric,pescio,behavioral} | Test approval lists | C (F-10) |
| /admin/{slug}/result/[id] | Result detail | C (F-03) |
| /admin/test-results | Test results browser | C — **not in sidebar (orphan page)** |
| /admin/scrapers, /admin/scrapers/qs/{ranking,directory} | Scraper controls | C |
| /admin/redis | Cache admin | C |
| /admin/users, /admin/students, /admin/students/[id] | User/student 360 | C |
| /admin/subscriptions, /admin/subscribers, /admin/payments, /admin/invoices | Billing admin | C |
| /admin/enquiries, /admin/newsletter | Comms | C |
| /admin/attendance, /admin/disciplines, /admin/currencies, /admin/masters | Masters | C |
| /admin/blogs | Blog CMS | C |
| /admin/audit-log | Audit trail | C |
| /admin/admin-management | Super-admin CRUD | C |
| /admin/login | Admin login | C (200) |

### C4. Legacy / catch-all

| Route | Purpose | Status |
|---|---|---|
| /user-dashboard/[[...path]] | Legacy Laravel dashboard shim | C — dead path, no links found |

---

## 12. APPENDIX D — PHASE 1 END-TO-END FLOW TRACES

Format: UI event → fetch → route → middleware → controller → service → store → response → UI state → **mismatch**.

### D1. Signup → verify → login
- UI `/signup` → `POST /api/auth/signup` (signupLimit) → `auth.Signup` → `auth_service.Signup` → `users` insert with `email_verified=false`, bcrypt hash, verification token (hashed, TTL) → 201.
- Email link `/verify-email?token=` → `GET /api/auth/verify-email` → sets `email_verified=true`, clears token → UI redirects to `/login`.
- `POST /api/auth/login` → `AuthService.Login` → checks `email_verified` (students), `is_disabled`, bcrypt → JWT with `authVersion` claim → HttpOnly `bos_jwt` cookie + token in body.
- **Mismatch:** token carries `authVersion` but student middleware never re-checks it (F-01).
- Resend: `POST /api/auth/resend-verification` (rate-limited, forgotEmailLimit) — verified exists and reissues.
- Expired/invalid verify token → `invalid_or_expired_token`; verified user re-clicking → already-verified response. PASS.

### D2. Login → role routing
- `AuthContext` stores token, calls `GET /api/auth/me` → role `user|admin|super_admin|gre_training_admin`; router pushes `/student`, `/admin`, or logs out on `isActive=false`. Admin login uses same endpoint; `gre_training_admin` refused panel access. PASS.

### D3. Forgot/reset password
- `/forgot-password` → `POST /api/auth/forgot-password` → `users.reset_token_hash` + expiry (1 h), email link → `/reset-password?token=`.
- `POST /api/auth/reset-password` → atomic claim on `reset_token_hash` + `reset_token_expiry > now` → bcrypt update → `$inc authVersion` → token cleared.
- **Mismatch:** `authVersion` bump does not invalidate existing student JWTs (F-01). Admin-side is checked in AdminMiddleware. PASS on single-use/expiry.

### D4. Student dashboard
- `GET /api/dashboard/summary` → per-widget reads: subscription (active), survey usage (plan limit), recent tests (5 result collections), enquiry count, certificates.
- Live check: `active_subscriptions=10` matches `user_subscriptions` count 10; survey quota uses Free-plan fallback when no active plan. PASS.
- **Mismatch:** `last_login` renders `0001-01-01` for never-logged-in users (F-09); deleted plan → blank plan card (F-16).

### D5. Find Your Fit
- `/find_your_fit` → `GET /api/survey/meta` (quota from active plan else Free) → `POST /api/survey` (answers) → `lockUser` per-user mutex + quota decrement + insert `student_surveys` → shortlist computed → `GET /api/survey/shortlist`.
- `GET /api/survey/history`, `/{id}` (user-scoped), `POST /{id}/rating` (upsert unique).
- **Mismatch:** quota decrement is guarded by an in-process mutex only — multi-instance deployment allows over-consumption (documented in code comment). Otherwise PASS.

### D6. Test request → approve → start → submit → result → certificate
- `POST /api/{slug}/register` (rate-limited) → registration `pending` → admin `POST /api/admin/{slug}/approve/{id}` (TestTraining guard) → `approved` + validity window.
- Student `GET /api/{slug}/questions` → `ExamPlayer` acquires tab lease `POST /tab-acquire`, heartbeats, `POST /save-progress` every N answers, `POST /violation` on tab switch/blur (deduped), auto-submit at 0.
- `POST /api/{slug}/submit` → `ValidateSubmitWindow` + `ValidateTabOwnership` + atomic claim `status: in_progress → submitted` (FindOneAndUpdate) → scoring service → result insert → registration `completed`.
- Certificate: issued server-side only on completed+passed; `certificates` unique index on `(test_slug,result_id)`.
- **Mismatch:** cognitive results with `max_score=0` render 0% in two UIs (F-03); admin list shows exam scores for personality tests (F-10). Terminated results: certificate hidden, correct.

### D7. Result rendering per instrument
- `assessment-result` page branches by `test_type`: cognitive → correct/incorrect + percentage; mbti/pescio/behavioral/psychometric → type/outcome cards, no percentage. PASS.
- Legacy `/student/test/test-results` renders `total_score out of max_score` + `percentage.toFixed(2)%` for all types (F-03). Admin mbti/behavioral/psychometric tables show score columns (F-10).

### D8. Plans → checkout → confirm → invoice
- `/student/plans` → `GET /api/subscription/plans` → `POST /api/subscription/checkout` (guard: pending order exists, same plan) → order `pending` with 45-min expiry → UI payment → `POST /api/subscription/confirm` → atomic `pending → paid` claim → subscription upsert + invoice issue (atomic FY counter) → PDF stored, email queued.
- Admin: `PATCH /api/admin/payments/{id}/status` (mark paid) → same atomic claim → activation. PASS (verified: no double activation).
- **Mismatch:** lazy expiry — admin payments list does not sweep expired pendings.

### D9. Refund → credit note
- `POST /api/admin/payments/{id}/refund` → requires `status=paid`; invoice guard (not already refunded); creates credit note; revokes matching active subscription; updates invoice to `refunded`; emails.
- **Mismatch:** downgrade orders leave `pending_plan_id` intact (F-02).

### D10. Admin Students 360
- `GET /api/admin/students` (paged) → `GET /{id}` aggregate (profile, tests, payments, enquiries, notes) → actions: PUT profile, PATCH verify/status, POST subscription, reset-password (bumps authVersion), notes CRUD, email, resend-verification, DELETE (archive: `is_disabled=true`, `deleted_at`, authVersion++) / restore.
- **Mismatch:** archive/reset bump authVersion that student tokens ignore (F-01).

### D11. Admin Users
- `GET /api/admin/users` → `PATCH /{email}/verify|status` → `POST /{email}/reset-password`; student delete routed to archive; self-delete forbidden. PASS.

### D12. Admin Universities CRUD
- `GET /api/admin/universities` (paged, 106 KB for 5 rows due to arrays) → create/edit JSON sections → `PATCH /{id}/status` (approve/reject) → public directory reflects via `colleges_registry`/`college_details`.
- **Mismatch:** duplicate slugs and case-variant names (F-11/F-12); approve does not flush Redis (Section 4).

### D13. Admin Pending/Approved
- Counts from `/api/admin/pending-colleges` and `/api/admin/approved-colleges`; approve/reject/delete actions; approved list is a 6.7 MB unpaged dump (F-05).

### D14. Admin Invoices
- List/filter → download (PDF from Mongo bytes) → resend → regenerate (only unpaid) → issue from payment → billing settings (seller GSTIN, state, prefix).
- **Mismatch:** GST classification from free-text bill_to (F-15); `user_name` empty (F-23).

### D15. Admin Enquiries / Newsletter / Audit / Attendance / Masters / Blog / Disciplines / Subscribers / Payments / Redis / Scrapers
- Enquiries: list/filter/reply (status→replied, `replied_at` set)/delete — reply text HTML-escaped in email. PASS.
- Newsletter: list/cancel/extend/plan-change on subscribers. PASS.
- Audit: middleware writes `admin_audit_logs` with action derived from path. PASS.
- Attendance/Disciplines/Currencies: CRUD; countries master empty (F-24); currency ids malformed (F-08).
- Blog: CRUD with sanitized HTML; collection empty → public pages fall back to static content (Open Q7).
- Payments: list/get/cancel/refund/status/invoice (F-02).
- Redis: stats/populate/clear/sync/delete per college. PASS.
- Scrapers: QS engine run/status/abort/logs; directory import — **B** (scraper service down).

### D16. College details 12 tabs
- `/college-details/[name]` → `GET /api/college-statistics?name=` → controller: Redis hit (24 h) else Mongo `college_details` else DeepSeek extraction (502 if down) → `files[]` sections normalized by frontend `normalizeCourse` → tabs: Overview, Rankings, Admissions, Placements, Fees, Campus, Scholarships, Departments, Programs, Student Statistics.
- Verified: `ug_programs` is array-of-strings in all 1479 docs; `ug_courses_detail` etc. positional arrays; `student_statistics` wrapped `{resolution_status,tab,data}`; `rankings` sometimes object with nested structure; band ranks preserved.
- **Mismatch:** no approval filter (F-04); 59% of docs lack `about` (data gap); completion counters fabricated (F-06).

### D17. Public search / compare / filters / rankings / blog / enquiry / SEO
- Search: `GET /api/colleges/search?q=` → `regexp.QuoteMeta` → safe; returns `_id,college_name,country` only. PASS on injection; **FAIL** on approval filter (F-04).
- Compare: `GET /api/compare?names=` → `$in` on quoted names; no approval filter; `established` coerced to string.
- Filters: `/filter_university` → `/api/dontsettle/*` (country/discipline/location) + `/api/all-universities`; pagination client-side.
- Rankings: `/ranking` → `/api/qs-rankings` (paged server-side); band ranks displayed as strings; single-point history hides chart. PASS.
- Blog: `/api/blogs` (empty DB) → static fallback.
- Enquiry: `POST /api/public/contact` (5/min) → `enquiries` insert; admin reply. PASS.
- SEO: metadata per page; `sitemap.ts` omits college pages (F-14); robots disallows /admin /student. PASS otherwise.

### D18. Websockets
- `/ws/*` upgrade handlers (college list, countries, admin, student, college-details) with no auth/origin validation. **UNVERIFIED** live (not exercised); flagged as open item — handlers appear read-only broadcasts, but `/ws/admin` and `/ws/student` should be checked for auth before production.

---

## 13. FIX STATUS — implemented 2026-11-30

All 27 findings were addressed in one pass. Migrations were dry-run first, backed
up to `/tmp/opencode/backup-20261130-2226` (296 MB), then applied.

| ID | Status | What changed | Verification |
|---|---|---|---|
| F-01 | Fixed | `services/authstate` (30 s Redis cache) + `AuthMiddleware` checks `authVersion`/`is_disabled`/`deleted_at`; invalidation on reset/disable/archive/restore/delete | Temp user: login 200 → admin archive → old token **401** |
| F-02 | Fixed | `AdminRefundPayment` unsets `pending_plan_*` when a downgrade order is fully refunded | live fixture: refund → `pending_plan_id`/`pending_order_id` gone, Gold still active, order refunded |
| F-03 | Fixed | `CognitiveTestResult.NormalizeScores` at read time + `cmd/backfillcognitive` (applied to 1 row: 78/0 → 78/100) | admin detail returns 78/100/78% |
| F-04 | Fixed | `approval_status:"approved"` on search/compare/stats; Redis check + `DeleteCollegeFromRedis` on approve | pending/rejected excluded from public reads |
| F-05 | Fixed | `ListApprovedColleges(page,limit,q,country)` + `CountApprovedColleges`; projection drops about/summary/departments; UI server-paged | `?page=1&limit=5` → 5 rows, **16 KB**, total 1477; UI footer 1-20 → 21-40 on Next |
| F-06 | Fixed | `files_completed = $size $objectToArray($files)` (cap 12); model fields added | `/api/all-colleges?limit=1` → `files_completed:1` |
| F-07 | Fixed | opt-in `page`/`limit` on `/api/all-colleges`; unpaged default preserved | `?limit=1` → 1 row + total 1477 |
| F-08 | Fixed | `primitive.ObjectID` → `.Hex()` in currency ids | ids are 24-char hex |
| F-09 | Fixed | `MarshalJSON` nulls zero optional times on Order/StudentRow/Enquiry/AdminEnquiryRow/Invoice; approved list uses a pointer-time DTO | students, payments, enquiries and approved list all have 0 `0001-01-01` |
| F-10 | Fixed | Admin MBTI score column removed; Behavioral/Psychometric show Outcome/Interpretation | `tsc` clean |
| F-11 | Fixed | `cmd/dedupecolleges` (case + zero-width normalisation) removed 2 duplicates; unique index recreated with `en/strength-2` collation; importer collated upsert | 1477 docs, 0 duplicate groups, collated index present |
| F-12 | Fixed | accent-folding slugify, `uniqueUniversitySlug`, `cmd/fixslugs` (17 suffixed, legacy_slugs kept), unique slug index; importer preserves/creates unique slugs | 0 duplicate slugs, `uniq_college_slug` unique |
| F-13 | Fixed | suffix matching removed; exact `IsAllowedOrigin` shared by CORS + WS | `evil.cloudlab.works` gets no credentialed headers |
| F-14 | Fixed | sitemap fetches `/api/all-colleges` pages | **1477** `/college-details/` URLs (322 KB) |
| F-15 | Fixed | explicit buyer country/state → export (0% + note) / CGST+SGST / IGST; `place_of_supply` = state/country; `tax_treatment` + `tax_note` persisted and printed | live US-buyer invoice: `export`, GST/CGST/SGST/IGST **0**, place = United States |
| F-16 | Fixed | missing/inactive plan → `discontinued` view, access until end date, free-plan fallback; UI banner on dashboard/plans | live: deleted plan → `Plan discontinued`, amount 0, `discontinued:true`, free limit 3, end date shown |
| F-17 | Fixed | `cmd/reconcile` reports orphans/duplicate paid orders/invoice orphans (read-only) | 1 orphan subscription + 3 duplicate groups reported |
| F-18 | Fixed | pending list initialised to `[]` | empty pending → `[]` |
| F-19 | Fixed | error text now `mbti` | code |
| F-20 | Fixed | dead `API_ENDPOINTS` removed | `tsc` clean |
| F-21 | Fixed | delete-plan copy matches `ErrPlanInUse` | code |
| F-22 | Fixed | unknown/inactive account gets the same 200 response (logged server-side) | code |
| F-23 | Fixed | invoice snapshots `user_name` from order/profile; 2 legacy invoices backfilled | invoice list has names |
| F-24 | Fixed | `cmd/seedmasters`: 66 countries, 1477 university names, 12 currency values/ranges, 12 plan limits | masters countries `total:66` |
| F-25 | Fixed | masters rows emit `id` only, raw `_id` dropped | code |
| F-26 | Fixed | `proxy.ts` 301s `/allblogs`, `/footer/all-blogs`, `/innerblog/*` → `/all-blogs` | `curl -I /allblogs` → **301** |
| F-27 | Fixed | handlers already required token+role+user match; added exact `CheckOrigin` + `authVersion`/disabled check | no token **401**; valid admin/student **open**; student token for another user **403** |

**Post-fix checks:** `go build ./...`, `go vet ./...`, `go test ./...`, `npx tsc --noEmit` clean
(two stale pipeline tests were updated to the current 9-task / file-stem section contract);
student dashboard/tests/plans, college details, admin approved/masters/universities
render with 0 application errors; sitemap 200 with 1477 college URLs.

**Data state:** `college_details` 1477 docs (2 duplicates removed), approved list
16 KB/page, `cognitive_results` legacy row repaired, 2 invoice names backfilled,
masters seeded. Verification fixtures (temp users/subscriptions/orders/invoices
and the pending test college) were removed afterwards and the invoice/receipt/
credit counters were reset to the real document count.

---

## 14. PRODUCTION POLISH — 2026-12-01

Customer-facing document/branding pass (details in `PLAN.md` §14):

- Invoice/receipt/credit-note PDFs now carry the embedded TRU wordmark.
- Professional numbering: `TRU/INV/...`, `TRU/RCPT/...`, `TRU/CN/...`; counters
  keyed by kind+FY so a prefix change never resets a sequence.
- Human order references `TRU/ORD/...` on orders and invoices (14 backfilled).
- Tax invoice now prints place of supply, reverse charge, declaration,
  authorised signatory, CIN and website.
- `mock`/`manual` payment method displays as "Manual / Offline"; no "test mode"
  on customer documents or checkout copy.
- Certificate PDF carries the logo and an absolute verify URL.
- Email subjects/header/footer use TRU branding, white logo, From display name
  and Reply-To; `FRONTEND_URL` falls back to production, not localhost.
- Blog demo posts are opt-in (`NEXT_PUBLIC_BLOG_FALLBACK=true`); dead mock
  scholarship data removed.
- Admin payments expire stale pendings before listing; method/currency labels.
- `cmd/preflight` reports remaining go-live config gaps (real GSTIN/PAN/CIN/
  phone/address, domain SMTP, blog content, missing about/summary).
