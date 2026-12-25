// @vitest-environment node
import { DatabaseSync } from 'node:sqlite';
import { describe, expect, it } from 'vitest';
import { executeReadOnlySQLOnDb, validateAndNormalizeReadOnlySQL } from './sql-mirror';
import {
  appendSessionTurns,
  MAX_SESSION_CONTEXT_CHARS,
  type TruAiSessionState,
} from './session-store';
import { createTruAiTools, type TurnToolContext } from './tools';

function buildTestMirrorDb(): DatabaseSync {
  const db = new DatabaseSync(':memory:');
  db.exec(`
    CREATE TABLE colleges (
      id TEXT PRIMARY KEY,
      slug TEXT NOT NULL,
      name TEXT NOT NULL,
      short_name TEXT,
      country TEXT,
      city TEXT,
      established_year INTEGER,
      institution_type TEXT,
      campus_area TEXT,
      total_students INTEGER,
      ug_students INTEGER,
      pg_students INTEGER,
      phd_students INTEGER,
      faculty_count INTEGER,
      website TEXT,
      approval_status TEXT NOT NULL,
      qs_rank_num INTEGER,
      national_rank_text TEXT,
      national_rank_num INTEGER,
      has_full_profile INTEGER NOT NULL DEFAULT 1
    );
    CREATE TABLE programs (
      college_id TEXT NOT NULL,
      slug TEXT NOT NULL,
      college_name TEXT NOT NULL,
      country TEXT,
      level TEXT NOT NULL,
      degree TEXT,
      course_name TEXT NOT NULL,
      department TEXT,
      duration TEXT,
      domestic_fee_text TEXT,
      domestic_fee_min REAL,
      international_fee_text TEXT,
      entry_requirements TEXT,
      course_url TEXT
    );
    CREATE TABLE rankings (
      college_id TEXT,
      slug TEXT,
      institution_name TEXT NOT NULL,
      country TEXT,
      city TEXT,
      body TEXT NOT NULL,
      category TEXT,
      year INTEGER,
      rank_num INTEGER,
      rank_display TEXT,
      score REAL,
      has_full_profile INTEGER NOT NULL DEFAULT 0
    );
  `);

  db.exec(`
    INSERT INTO colleges (id, slug, name, short_name, country, city, approval_status, qs_rank_num, national_rank_text, national_rank_num, has_full_profile)
    VALUES
      ('c1', 'psg-college-of-technology', 'PSG College of Technology', 'PSG Tech', 'India', 'Coimbatore', 'approved', NULL, 'NIRF 2025 Engineering #67', 67, 1),
      ('c2', 'adelaide-university', 'Adelaide University', 'Adelaide', 'Australia', 'Adelaide', 'approved', 82, '', NULL, 1),
      ('c3', 'ada-university', 'ADA University', 'ADA', 'Azerbaijan', 'Baku', 'approved', NULL, '', NULL, 1),
      ('c4', 'amity-university', 'Amity University', 'Amity', 'India', 'Noida', 'approved', NULL, '', NULL, 1);

    INSERT INTO programs (college_id, slug, college_name, country, level, course_name, course_url)
    VALUES
      ('c1', 'psg-college-of-technology', 'PSG College of Technology', 'India', 'UG', 'B.E. Computer Science and Engineering', 'https://psgtech.edu/ug-cse'),
      ('c1', 'psg-college-of-technology', 'PSG College of Technology', 'India', 'PG', 'M.E. Computer Science and Engineering', 'https://psgtech.edu/pg-cse'),
      ('c2', 'adelaide-university', 'Adelaide University', 'Australia', 'PG', 'Master of Computer Science', 'https://adelaide.edu.au/mcs'),
      ('c3', 'ada-university', 'ADA University', 'Azerbaijan', 'PG', 'MSc Computer Science and Data Analytics', 'https://ada.edu.az/msc-cs'),
      ('c4', 'amity-university', 'Amity University', 'India', 'PG', 'M.A. Political Science', 'https://amity.edu/ma-pol');

    INSERT INTO rankings (college_id, slug, institution_name, country, city, body, category, year, rank_num, rank_display, has_full_profile)
    VALUES
      ('c1', 'psg-college-of-technology', 'PSG College of Technology', 'India', 'Coimbatore', 'NIRF', 'Engineering', 2025, 67, '67', 1),
      (NULL, NULL, 'Massachusetts Institute of Technology (MIT)', 'United States', 'Cambridge', 'QS', 'World University Rankings', 2026, 1, '1', 0);
  `);
  return db;
}

describe('TRU AI Read-Only SQL Mirror & Accuracy', () => {
  it('1. Finds PG computer science programs without treating "computer" as a place', () => {
    const db = buildTestMirrorDb();
    const res = executeReadOnlySQLOnDb(
      db,
      `SELECT college_name, country, course_name, course_url FROM programs WHERE level = 'PG' AND LOWER(course_name) LIKE '%computer%'`,
    );
    expect(res.error).toBeUndefined();
    expect(res.row_count).toBe(3);
    expect(res.rows.some((r) => String(r.course_name).includes('Political Science'))).toBe(false);
  });

  it('2 & 3. Enforces country != India negation cleanly', () => {
    const db = buildTestMirrorDb();
    const res = executeReadOnlySQLOnDb(
      db,
      `SELECT college_name, country, course_name FROM programs WHERE level = 'PG' AND LOWER(course_name) LIKE '%computer%' AND LOWER(country) != 'india'`,
    );
    expect(res.error).toBeUndefined();
    expect(res.row_count).toBe(2);
    expect(res.rows.every((r) => String(r.country).toLowerCase() !== 'india')).toBe(true);
  });

  it('4. Returns PSG PG courses with only course_name and course_url + national NIRF fallback', () => {
    const db = buildTestMirrorDb();
    const pgRes = executeReadOnlySQLOnDb(
      db,
      `SELECT course_name, course_url FROM programs WHERE slug = 'psg-college-of-technology' AND level = 'PG'`,
    );
    expect(pgRes.columns).toEqual(['course_name', 'course_url']);
    expect(pgRes.rows[0].course_name).toBe('M.E. Computer Science and Engineering');

    const nirfRes = executeReadOnlySQLOnDb(
      db,
      `SELECT name, qs_rank_num, national_rank_text FROM colleges WHERE slug = 'psg-college-of-technology'`,
    );
    expect(nirfRes.rows[0].national_rank_text).toBe('NIRF 2025 Engineering #67');
  });

  it('5. Returns 0 rows for uncatalogued college (Kumaraguru) instead of leaking previous college', () => {
    const db = buildTestMirrorDb();
    const res = executeReadOnlySQLOnDb(
      db,
      `SELECT name, slug FROM colleges WHERE LOWER(name) LIKE '%kumaraguru%'`,
    );
    expect(res.row_count).toBe(0);
  });

  it('6. Marks get_student_profile as personalized and returns auth prompt for guest', async () => {
    const turnCtx: TurnToolContext = {
      userId: '',
      cookieHeader: '',
      authHeader: '',
      personalized: false,
      activeCollegeSlug: '',
      activeCollegeName: '',
      shownColleges: [],
    };
    const tools = createTruAiTools(turnCtx);
    const out = await tools.get_student_profile.execute!(
      { reason: 'fit check' },
      { toolCallId: 'tc-1', messages: [] } as any,
    );
    expect(turnCtx.personalized).toBe(true);
    expect((out as { logged_in: boolean }).logged_in).toBe(false);
  });

  it('7. Blocks DDL, DML, multi-statement SQL, and caps LIMIT at 25', () => {
    expect(validateAndNormalizeReadOnlySQL('DROP TABLE colleges').error).toBeDefined();
    expect(validateAndNormalizeReadOnlySQL('DELETE FROM programs').error).toBeDefined();
    expect(validateAndNormalizeReadOnlySQL('SELECT * FROM colleges; DROP TABLE colleges').error).toBeDefined();
    const capped = validateAndNormalizeReadOnlySQL('SELECT * FROM colleges LIMIT 500');
    expect(capped.sql).toMatch(/LIMIT 25$/);
  });

  it('8. Evicts oldest turns when Redis rolling session exceeds 100,000 chars', () => {
    let state: TruAiSessionState = {
      session_id: 's-1',
      user_scope: 'guest:abc',
      turns: [],
      last_shown_colleges: [],
      updated_at: 0,
    };
    const chunk = 'x'.repeat(10_000);
    for (let i = 0; i < 12; i++) {
      state = appendSessionTurns(state, chunk, chunk, MAX_SESSION_CONTEXT_CHARS);
    }
    const total = state.turns.reduce((sum, t) => sum + t.content.length, 0);
    expect(total).toBeLessThanOrEqual(MAX_SESSION_CONTEXT_CHARS);
    expect(state.turns.length).toBe(10);
  });
});
