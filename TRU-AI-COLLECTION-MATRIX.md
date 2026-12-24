# TRU AI — MongoDB Collection Classification Matrix (`tru-main`)

Audited: 2026-12-24 · Database: `tru-main` (77 collections) + `tru-achievable` (empty on local instance; configured via `ACHIEVABLE_DB_NAME`).
Read Preference Policy:
- **Public Catalog / QS / RAG Sync**: `SecondaryPreferred` (safe fallback to primary on standalone)
- **Authenticated Private User / Chat History / Scores**: `PrimaryPreferred` / `Primary` (read-your-own-writes)

## 1. Public-Semantic (Indexed into Qdrant `tru_college_sections_v2`)

| Collection | Docs | Key Fields | Indexes | Access Rule | Sync Policy | Justification |
|---|---:|---|---|---|---|---|
| `college_details` | 1,428 | `_id`, `college_name`, `slug`, `short_name`, `country`, `approval_status`, `qs_rank_order`, `about`, `admissions`, `ug_programs`, `pg_programs`, `phd_programs`, `placements`, `rankings`, `student_statistics`, `scholarships`, `campus`, `departments_detail`, `fees` | `_id_`, `college_country_name`, `college_name_1`, `college_status_country`, `uniq_college_name_country`, `uniq_college_slug`, `college_country_approval_rank`, `college_qs_rank_order`, `college_slug_alt`, `college_short_name` | Public read only when `approval_status == "approved"` | Incremental outbox + reconciliation (`RAG_SYNC_BATCH=16`); 10 section chunks per approved college | Authoritative curated college profiles; only approved rows enter Qdrant |

## 2. Public-Structured (MongoDB Authoritative Read-Only; No Private Data)

| Collection | Docs | Key Fields | Indexes | Access Rule | Sync Policy | Justification |
|---|---:|---|---|---|---|---|
| `qs_rankings` | 3,018 | `_id`, `key`, `ranking_year`, `ranking_type`, `subject_or_region`, `country`, `location`, `name`, `rank`, `rank_order`, `score`, `score_number`, `tied`, `disciplines`, `formats` | `_id_`, `ranking_year_1_key_1`, `qs_rankings_year_name`, `qs_rankings_year_rank`, `qs_rankings_year_country` (+ CP-2 unique edition key) | Public read | Immutable per published edition | Exact top-N, bands, ties, historical year comparisons |
| `qs_university_directory` | 7,429 | `key`, `name`, `country`, `location`, `is_qs_ranked`, `non_qs` | `_id_`, `key_1`, `qs_directory_name`, `qs_directory_country_name` | Public read | Batch import | Directory of ranked & non-ranked institutions |
| `qs_university_profiles` | 104 | `key`, `college_name`, `country`, `approval_status`, `qs_profile`, `programs` | `_id_`, `qs_profiles_key`, `qs_profiles_name` | Public read (approved) | Scraper import | Supplemental QS profile metadata |
| `findfit_colleges` | 21 | `college_name`, `slug`, `country`, `qs_rank_order`, `disciplines`, `fees`, `ug_programs`, `pg_programs`, `phd_programs` | `_id_`, `college_name_1`, `findfit_country_rank`, `findfit_qs_rank`, `findfit_slug`, `findfit_qs_key`, `findfit_disciplines` | Public read | Derived catalog | Structured Find-Your-Fit catalog |
| `my_colleges` | 3,704 | `college_slug`, `college_name`, `country`, `status`, `qs_key`, `qs_rank`, `qs_rank_order`, `qs_year` | `_id_`, `uniq_my_college_slug`, `my_college_country_name`, `my_college_country_year` | Public/Admin read | Registry | Master 3,704-college registry |
| `my_college_years` | 3,704 | `college_id`, `college_slug`, `year`, `status`, `sections_done`, `published_at` | `_id_`, `uniq_my_college_year`, `my_college_year_status`, `my_college_slug_year` | Public/Admin read | Registry | Per-year scrape/publish status |
| `college_section_history` | 26,092 | `college_key`, `year`, `section`, `checksum`, `data`, `status`, `verified_at` | `_id_`, `uniq_college_year_section`, `year_section`, `college_section_year_desc`, `college_name_country_section_year`, `updated_at`, `status_year` | Public/Admin read | Append/versioned | Historical section snapshots |
| `catalog_section_history` | 10,157 | `college_key`, `year`, `section`, `checksum`, `data`, `status` | `_id_`, `uniq_college_year_section`, `updated_at`, `status_year` | Public/Admin read | Append/versioned | Catalog section snapshots |
| `countries` | 66 | `name`, `is_active`, `status` | `_id_`, `country_name` | Public read | Master | Country normalization |
| `disciplines` | 33 | `name`, `keywords`, `status` | `_id_`, `discipline_name` | Public read | Master | Discipline taxonomy |
| `currencies`, `country_currencies`, `currency_ranges`, `currency_values` | 150, 209, 12, 12 | `name`, `symbol`, `exchange_rate`, `currency_code`, `country` | `_id_` | Public read | Daily refresh | Fee currency conversion |
| `attendances`, `college_attendances`, `degree_types`, `degrees`, `formats`, `special_programmes`, `competitive_websites`, `university_names` | 2–10 | `name`, `status` | `_id_`, `attendance_name`, `college_attendance_name` | Public read | Master | Taxonomy lookup tables |
| `blogs`, `blog_categories` | 0, 4 | `name`, `slug`, `status` | `_id_`, `blog_slug`, `blog_category_slug` | Public read | CMS | Public blog content |

## 3. Private-User (Authenticated MongoDB Only — NEVER Embedded in Qdrant)

| Collection | Docs | Key Fields | Indexes | Access Rule | Sync Policy | Justification |
|---|---:|---|---|---|---|---|
| `student_profiles` | 7 | `user_id`, `full_name`, `email`, `country`, `city`, `academic` (IELTS/GRE/GPA) | `_id_`, `user_id` | `user_id == authUserID` | No Qdrant | Personal academic profile & test scores |
| `student_surveys` | 12 | `user_id`, `country_id`, `discipline_id`, `intake_targeting`, `priorities`, `answers` | `_id_`, `user_surveys_recent` | `user_id == authUserID` | No Qdrant | Student preferences |
| `recommendation_runs` | 42 | `user_id`, `survey_id`, `tier`, `candidates`, `shortlist` | `_id_`, `recommendation_runs_recent`, `recommendation_runs_by_user` | `user_id == authUserID` | No Qdrant | Personalized recommendation history |
| `ai_chat_sessions` | 6 | `user_id`, `session_id`, `title`, `last_slug`, `last_topic`, `messages` | `_id_`, `aichat_user_updated` | `user_id == authUserID` | No Qdrant | Private chat history |
| `career_survey_responses`, `student_notes`, `survey_ratings`, `enquiries` | 1–8 | `user_id`, `answers`, `note`, `rating`, `message` | `_id_`, `survey_rating_identity` | `user_id == authUserID` / Admin | No Qdrant | Private student/enquiry records |
| `behavioral_registrations`, `behavioral_test_results`, `cognitive_registrations`, `cognitive_results`, `mbti_registrations`, `mbti_results`, `pescio_registrations`, `pescio_results`, `psychometric_registrations`, `psychometric_results`, `test_sessions`, `certificates` | 0–13 | `user_id`, `attempt_id`, `answers`, `total_score`, `interpretation` | `user_id`, `user_completed`, `attempt_id`, `uniq_cert_no` | `user_id == authUserID` | No Qdrant | Psychometric/cognitive test data & certs |
| `major_students`, `minor_students` | 23, 1 | `user_id`, `email`, `age`, `student_type`, `gre_access`, `ielts_access` | `_id_` | `user_id == authUserID` | No Qdrant | Student cohort & access flags |

## 4. Operational / System (Internal Workers & Admin Only)

| Collection | Docs | Purpose |
|---|---:|---|
| `section_sync_state` | 36,211 | Checksums & Qdrant sync state per `(college_key, year, section)` |
| `rag_state` | 1 | Global RAG collection, dim, model, last sync timestamps |
| `scrape_jobs`, `my_college_bulk_runs`, `my_college_schedules`, `my_college_settings`, `colleges_registry`, `colleges_schedules`, `pipeline_runs`, `pipeline_tasks` | 1–83 | Scraper orchestration & RabbitMQ task state |
| `qs_rankings_meta`, `qs_university_directory_meta`, `qs_schedule_settings`, `qs_scraper_settings`, `findfit_meta` | 1–2 | Importer & scraper metadata |
| `search_analytics`, `counters`, `system.profile` | 5–937 | Analytics, atomic sequences, Mongo profiler |

## 5. Excluded (Security-Critical — Never Exposed to AI/RAG)

| Collection | Docs | Reason for Exclusion |
|---|---:|---|
| `users` | 24 | Passwords, `verification_token`, `reset_token`, `role`, `adminType` |
| `audit_logs`, `colleges_audit_trail` | 445, 10 | Internal admin/security audit trails |
| `invoices`, `credit_notes`, `billing_settings`, `subscription_details`, `subscription_orders`, `user_subscriptions`, `plan_feature_limits` | 1–27 | Financial, GST, billing, payment orders |
| `newsletter_subscribers` | 1 | Subscriber PII emails & IPs |
| `merged_colleges` | 26 | Staging/intermediate scraper bundle |
