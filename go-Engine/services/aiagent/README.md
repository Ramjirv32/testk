# TRU AI ReAct Agent Architecture (`services/aiagent`)

## Overview
TRU AI uses a **Multi-Step Tool-Calling ReAct Agent** built on `github.com/cloudwego/eino/flow/agent/react` (`MaxStep: 12`, max 5 tool calls per turn). Instead of brittle regex routing or a 1-shot classifier, the LLM reads the conversation directly, calls composable read-only domain tools, inspects the returned JSON, and refines or chains queries before answering.

*(Deterministic fast-paths are retained only for exact greetings and explicit UI chip clicks where both `collegeSlug` and `topic` are supplied.)*

---

## 6 Composable Read-Only Tools (`react_tools.go`)

| Tool | Source | Key Capabilities |
| :--- | :--- | :--- |
| `search_programs` | `college_details` (`approved`) | Searches `ug_programs`, `pg_programs`, `phd_programs`, `programs`, `courses` with `subject_query`, `level`, `countries[]`, `exclude_countries[]`, `cities[]`, `sort_by`, and `limit`. Returns `qs_rank` **and** `national_rank` (NIRF/domestic). |
| `search_colleges` | `college_details` (`approved`) | Filters approved colleges by `name_query`, `countries[]`, `exclude_countries[]`, `cities[]`, `regions[]`, `min_placement_rate`, `has_scholarships`, `sort_by`, and `limit`. |
| `get_college_details` | `college_details` (`approved`) | Reads any of the **12 structured sections** (`overview`, `rankings`, `ug_programs`, `pg_programs`, `phd_programs`, `admissions`, `departments`, `fees`, `placements`, `scholarships`, `campus`, `student_statistics`). Supports **batch mode** via `slugs[]` / `names[]` (up to 15 colleges in 1 call). |
| `query_qs_rankings` | `qs_rankings` | Queries official QS World University Rankings by `year`, `rank_from`/`rank_to`, `countries[]`, `exclude_countries[]`, `cities[]`, `regions[]`, and `limit`. |
| `semantic_search_rag` | Qdrant (`tru_sections_current`) | Vector search across all 12 approved sections in Qdrant with hard `approval_status="approved"`, `country`, `exclude_countries[]`, `slug`, and `section` filters. |
| `evaluate_student_fit` | `student_profiles` + `college_details` | Uses server-authenticated `UserID` (never model-supplied) to check GPA/IELTS/GRE fit. Prompts guest users to sign in and marks responses `Personalized=true` (never cached). |

---

## Ranking Fallback Rule
Every college in `college_details` stores up to **12 sections**, including `rankings` (`national_rank`, `nirf_rank`, `department_rankings`, `qs_asia_rank`, `state_rank`, `country_specific`).
- Whenever a university is **not** listed in QS World Rankings (common for Indian universities), the agent automatically checks `national_rank` / `rankings` (e.g., **NIRF Engineering / Overall**, Times, US News) instead of stopping at "QS rank not available".
- When comparing rankings across a previously listed set of colleges (e.g., *"best ranking out of these 10"*), the agent uses batch `get_college_details(slugs=[...], sections=["rankings"])` in a single MongoDB query.

---

## Rolling 100k-Character Redis Session Memory (`state.go`)
- Stored per `(userScope, sessionId)` in Redis (`tru_ai:sess:<scope>:<sessionId>`, TTL 24h).
- Tracks:
  - `Turns`: ordered `user` + `assistant` conversation turns.
  - `LastShownColleges`: slugs, names, QS ranks, and national ranks of colleges shown on the previous turn.
  - `ActiveCollegeSlug` / `ActiveTopic` / `Filters`.
- **Automatic Sliding-Window Compaction (`MaxSessionContextChars = 100,000`)**: Whenever appending new turns pushes total stored characters past **100,000 (1 lakh)**, `AppendSessionTurns` automatically evicts the oldest turns from the front until the window fits within 100,000 characters.
