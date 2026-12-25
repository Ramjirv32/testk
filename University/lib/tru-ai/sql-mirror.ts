import { DatabaseSync } from 'node:sqlite';
import { MongoClient } from 'mongodb';
import { truAiConfig } from './env';

export interface SqlQueryResult {
  rows: Array<Record<string, unknown>>;
  row_count: number;
  columns: string[];
  error?: string;
}

const MIRROR_TTL_MS = 5 * 60 * 1000;

let mirrorDb: DatabaseSync | null = null;
let lastSyncMs = 0;
let syncInFlight: Promise<DatabaseSync> | null = null;

function str(v: unknown): string {
  if (v === null || v === undefined) return '';
  if (typeof v === 'string') return v.trim();
  if (typeof v === 'number' || typeof v === 'boolean') return String(v);
  return '';
}

function num(v: unknown): number | null {
  if (typeof v === 'number' && Number.isFinite(v)) return v;
  if (typeof v === 'string') {
    // Extract the first numeric value so strings like "INR 11 LPA", "Rs. 9.2 LPA",
    // "₹55,000–₹60,000", "801+", "11.0–22.0", "=526", "73.7%" all parse correctly.
    const cleaned = v.replace(/[,%₹$]/g, '').trim();
    if (!cleaned) return null;
    const m = cleaned.match(/\d+(?:\.\d+)?/);
    return m ? Number(m[0]) : null;
  }
  return null;
}

function toArray(v: unknown): unknown[] {
  return Array.isArray(v) ? v : [];
}

function asObj(v: unknown): Record<string, unknown> | null {
  return v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : null;
}

function extractBestNationalRank(rankingsObj: Record<string, unknown> | null): { text: string; rankNum: number | null } {
  if (!rankingsObj) return { text: '', rankNum: null };
  const nr = str(rankingsObj.national_rank);
  const nirf = str(rankingsObj.nirf_rank);
  if (nr && nr.toLowerCase() !== 'null') {
    const m = nr.match(/\d+/);
    return { text: nr, rankNum: m ? Number(m[0]) : null };
  }
  if (nirf && nirf.toLowerCase() !== 'null') {
    const m = nirf.match(/\d+/);
    return { text: `NIRF #${nirf.replace(/^#/, '')}`, rankNum: m ? Number(m[0]) : null };
  }
  const depts = toArray(rankingsObj.department_rankings);
  for (const raw of depts) {
    const d = asObj(raw);
    if (!d) continue;
    const dept = str(d.department).toLowerCase();
    const rank = str(d.rank);
    if (!rank) continue;
    if (dept.includes('engineering') || dept.includes('computer') || dept.includes('overall')) {
      const m = rank.match(/\d+/);
      return {
        text: `${str(d.ranking_body)} ${str(d.year)} ${str(d.department)} #${rank.replace(/^#/, '')}`.trim(),
        rankNum: m ? Number(m[0]) : null,
      };
    }
  }
  return { text: '', rankNum: null };
}

function createSchema(db: DatabaseSync) {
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
      campus_summary TEXT,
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

    CREATE TABLE placements (
      college_id TEXT NOT NULL,
      slug TEXT NOT NULL,
      year INTEGER,
      placement_rate REAL,
      students_placed INTEGER,
      companies_count INTEGER,
      avg_lpa REAL,
      highest_lpa REAL,
      median_lpa REAL
    );

    CREATE TABLE scholarships (
      college_id TEXT NOT NULL,
      slug TEXT NOT NULL,
      name TEXT NOT NULL,
      level TEXT,
      type TEXT,
      amount TEXT,
      eligibility TEXT
    );

    CREATE INDEX idx_colleges_country ON colleges(country);
    CREATE INDEX idx_colleges_slug ON colleges(slug);
    CREATE INDEX idx_programs_level_country ON programs(level, country);
    CREATE INDEX idx_programs_slug ON programs(slug);
    CREATE INDEX idx_rankings_body_year ON rankings(body, year, rank_num);
    CREATE INDEX idx_rankings_slug ON rankings(slug);
    CREATE INDEX idx_placements_slug ON placements(slug);
    CREATE INDEX idx_scholarships_slug ON scholarships(slug);
  `);
}

export async function refreshMirror(): Promise<DatabaseSync> {
  if (syncInFlight) return syncInFlight;
  syncInFlight = (async () => {
    const client = new MongoClient(truAiConfig.mongoUri, {
      readPreference: 'primaryPreferred',
      serverSelectionTimeoutMS: 5000,
    });
    try {
      await client.connect();
      const db = client.db(truAiConfig.mongoDbName);
      const sqlDb = new DatabaseSync(':memory:');
      createSchema(sqlDb);

      const insCollege = sqlDb.prepare(`
        INSERT INTO colleges VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)
      `);
      const insProgram = sqlDb.prepare(`
        INSERT INTO programs VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)
      `);
      const insRanking = sqlDb.prepare(`
        INSERT INTO rankings VALUES (?,?,?,?,?,?,?,?,?,?,?,?)
      `);
      const insPlacement = sqlDb.prepare(`
        INSERT INTO placements VALUES (?,?,?,?,?,?,?,?,?)
      `);
      const insScholarship = sqlDb.prepare(`
        INSERT INTO scholarships VALUES (?,?,?,?,?,?,?)
      `);

      const slugByNameCountry = new Map<string, { id: string; slug: string }>();

      const collegeDocs = await db
        .collection('college_details')
        .find(
          { approval_status: 'approved' },
          {
            projection: {
              _id: 1,
              slug: 1,
              college_slug: 1,
              college_name: 1,
              name: 1,
              short_name: 1,
              country: 1,
              city: 1,
              location: 1,
              established: 1,
              institution_type: 1,
              campus_area: 1,
              website: 1,
              approval_status: 1,
              about: 1,
              overview: 1,
              student_statistics: 1,
              studentstats: 1,
              campus: 1,
              rankings: 1,
              qs_rank_order: 1,
              ug_programs: 1,
              pg_programs: 1,
              phd_programs: 1,
              ug_courses_detail: 1,
              pg_courses_detail: 1,
              phd_courses_detail: 1,
              placements: 1,
              scholarships: 1,
              scholarships_all: 1,
              scholarships_detail: 1,
              faculty_staff_detail: 1,
            },
          },
        )
        .toArray();

      // Pre-build name|country -> {id, slug} map (QS rank matching happens
      // before the college insert loop below).
      for (const doc of collegeDocs) {
        const id = String(doc._id);
        const slug = str(doc.slug || doc.college_slug || id);
        const name = str(doc.college_name || doc.name || slug);
        const country = str(doc.country);
        slugByNameCountry.set(`${name.toLowerCase()}|${country.toLowerCase()}`, { id, slug });
      }

      // Fetch QS rankings up-front so we can resolve each college's best
      // overall QS World rank (college_details has no qs_rank_order field).
      const qsDocs = await db
        .collection('qs_rankings')
        .find(
          { published: { $ne: false } },
          {
            projection: {
              _id: 0,
              institution_name: 1,
              name: 1,
              country: 1,
              city: 1,
              location: 1,
              ranking_year: 1,
              rank_order: 1,
              rank_display: 1,
              rank: 1,
              overall_score: 1,
              score: 1,
              score_number: 1,
              published: 1,
            },
          },
        )
        .toArray();
      const qsBestRank = new Map<string, number>();
      for (const q of qsDocs) {
        const inst = str(q.institution_name || q.name);
        const ctry = str(q.country);
        if (!inst) continue;
        const match = slugByNameCountry.get(`${inst.toLowerCase()}|${ctry.toLowerCase()}`);
        if (!match) continue;
        const ro = num(q.rank_order);
        if (ro !== null && ro > 0 && (!qsBestRank.has(match.slug) || ro < (qsBestRank.get(match.slug) as number))) {
          qsBestRank.set(match.slug, ro);
        }
      }

      sqlDb.exec('BEGIN');
      try {
        for (const doc of collegeDocs) {
          const id = String(doc._id);
          const slug = str(doc.slug || doc.college_slug || id);
          const name = str(doc.college_name || doc.name || slug);
          const country = str(doc.country);
          const city = str(doc.city || doc.location);
          slugByNameCountry.set(`${name.toLowerCase()}|${country.toLowerCase()}`, { id, slug });

          const about = asObj(doc.about) || asObj(doc.overview);
          const stats = asObj(doc.student_statistics) || asObj(doc.studentstats);
          const campus = asObj(doc.campus);
          const campusOverview = asObj(campus?.campus_overview);
          const campusSummaryParts: string[] = [];
          for (const raw of [campusOverview?.campus_setting, campusOverview?.campus_area]) {
            const v = str(raw);
            if (v && !campusSummaryParts.some((p) => p.includes(v) || v.includes(p))) campusSummaryParts.push(v);
          }
          const campusSummary = campusSummaryParts.join(' ');
          const rankingsObj = asObj(doc.rankings);
          const qsRankNum = qsBestRank.get(slug) ?? null;
          const nat = extractBestNationalRank(rankingsObj);
          // Student demographics live at student_statistics.data.student_demographics
          // (with per-level totals under gender_breakdown_by_level as fallback).
          const demo = asObj(asObj(stats?.data)?.student_demographics);
          const gb = asObj(demo?.gender_breakdown_by_level);
          const ugStudents = num(demo?.undergraduate_students ?? asObj(gb?.undergraduate)?.total);
          const pgStudents = num(demo?.postgraduate_students ?? asObj(gb?.postgraduate)?.total);
          const phdStudents = num(demo?.phd_researchers ?? asObj(gb?.phd_researchers)?.total);
          const totalStudents = num(doc.total_students ?? demo?.total_students ?? stats?.total_students);
          const facultyDetail = asObj(doc.faculty_staff_detail);
          const facultyCount = num(
            facultyDetail?.total_faculty ?? stats?.faculty_count ?? stats?.total_faculty,
          );

          insCollege.run(
            id,
            slug,
            name,
            str(doc.short_name),
            country,
            city,
            num(doc.established ?? about?.established),
            str(about?.institution_type ?? doc.institution_type),
            str(doc.campus_area ?? campus?.campus_area),
            campusSummary,
            num(totalStudents),
            num(ugStudents),
            num(pgStudents),
            num(phdStudents),
            num(facultyCount),
            str(doc.website ?? about?.website),
            'approved',
            qsRankNum,
            nat.text,
            nat.rankNum,
          );

          // Programs (UG / PG / PhD) — prefer the rich *_courses_detail arrays
          // [name, degree, duration, department, fee, intlFee, eligibility, link],
          // falling back to *_programs (string or object form).
          const levelGroups: Array<[string, unknown]> = [
            ['UG', doc.ug_courses_detail ?? doc.ug_programs],
            ['PG', doc.pg_courses_detail ?? doc.pg_programs],
            ['PhD', doc.phd_courses_detail ?? doc.phd_programs],
          ];
          for (const [lvl, rawList] of levelGroups) {
            for (const item of toArray(rawList)) {
              if (typeof item === 'string') {
                if (item.trim()) {
                  insProgram.run(id, slug, name, country, lvl, '', item.trim(), '', '', '', null, '', '', '');
                }
                continue;
              }
              if (Array.isArray(item)) {
                const courseName = str(item[0]);
                if (!courseName) continue;
                if (lvl === 'PhD') {
                  // PhD rows: [name, degree, discipline, duration, department, fee/funding, eligibility, link]
                  const feeNotes = str(item[5]);
                  insProgram.run(
                    id,
                    slug,
                    name,
                    country,
                    lvl,
                    str(item[1]),
                    courseName,
                    str(item[4] || item[2]),
                    str(item[3]),
                    feeNotes,
                    num(feeNotes),
                    '',
                    str(item[6]),
                    str(item[7]),
                  );
                } else {
                  // UG/PG rows: [name, degree, duration, department, fee, intlFee, eligibility, link]
                  const domFee = str(item[4]);
                  insProgram.run(
                    id,
                    slug,
                    name,
                    country,
                    lvl,
                    str(item[1]),
                    courseName,
                    str(item[3]),
                    str(item[2]),
                    domFee,
                    num(domFee),
                    str(item[5]),
                    str(item[6]),
                    str(item[7]),
                  );
                }
                continue;
              }
              const p = asObj(item);
              if (!p) continue;
              const courseName = str(p.name || p.program_name || p.course_name || p.title);
              if (!courseName) continue;
              const domFee = str(p.domestic_fee || p.fee || p.tuition_fee || p.fees);
              insProgram.run(
                id,
                slug,
                name,
                country,
                lvl,
                str(p.degree),
                courseName,
                str(p.department || p.discipline),
                str(p.duration || p.length),
                domFee,
                num(domFee),
                str(p.international_fee),
                str(p.eligibility || p.entry_requirements),
                str(p.link || p.url || p.program_url),
              );
            }
          }

          // Department / NIRF rankings from college_details.rankings
          if (rankingsObj) {
            for (const rawR of toArray(rankingsObj.department_rankings)) {
              const r = asObj(rawR);
              if (!r) continue;
              const rNum = num(r.rank);
              insRanking.run(
                id,
                slug,
                name,
                country,
                city,
                str(r.ranking_body || 'NIRF'),
                str(r.department || 'Overall'),
                num(r.year) ?? num(rankingsObj.latest_year),
                rNum,
                str(r.rank),
                num(r.score),
                1,
              );
            }
          }

          // Placements — prefer per-year multi_year_history / placement_statistics_3year
          // rows; fall back to the top-level placements object.
          const pl = asObj(doc.placements);
          if (pl) {
            const hist = toArray(pl.multi_year_history).length > 0
              ? toArray(pl.multi_year_history)
              : toArray(pl.placement_statistics_3year);
            if (hist.length > 0) {
              for (const rawH of hist) {
                const h = asObj(rawH);
                if (!h) continue;
                insPlacement.run(
                  id,
                  slug,
                  num(h.year ?? pl.latest_year),
                  num(h.placement_rate ?? h.placement_rate_percent ?? pl.placement_rate_percent),
                  num(h.students_placed ?? h.total_students_placed ?? pl.total_students_placed),
                  num(h.companies_count ?? h.companies_visited ?? pl.total_companies_visited),
                  num(h.avg_lpa ?? h.average_package),
                  num(h.highest_lpa ?? h.highest_package),
                  num(h.median_lpa ?? h.median_package),
                );
              }
            } else {
              insPlacement.run(
                id,
                slug,
                num(pl.year ?? pl.latest_year),
                num(pl.placement_rate ?? pl.placement_rate_percent ?? pl.rate ?? pl.percentage),
                num(pl.students_placed ?? pl.total_students_placed ?? pl.placed_count),
                num(pl.companies_count ?? pl.companies_visited ?? pl.total_companies_visited),
                num(pl.avg_lpa ?? pl.average_package),
                num(pl.highest_lpa ?? pl.highest_package),
                num(pl.median_lpa ?? pl.median_package),
              );
            }
          }

          // Scholarships — handle array-form scholarships_all rows
          // [name, level, type, amount, eligibility, ?, provider, url] and
          // object-form scholarships / scholarships_detail entries.
          const rawScholarships =
            toArray(doc.scholarships).length > 0
              ? toArray(doc.scholarships)
              : toArray(doc.scholarships_all).length > 0
                ? toArray(doc.scholarships_all)
                : toArray(doc.scholarships_detail);
          for (const rawS of rawScholarships) {
            if (Array.isArray(rawS)) {
              const sName = str(rawS[0]);
              if (!sName) continue;
              insScholarship.run(id, slug, sName, str(rawS[1]), str(rawS[2]), str(rawS[3]), str(rawS[4]));
              continue;
            }
            const s = asObj(rawS);
            if (!s) continue;
            const sName = str(s.name || s.title);
            if (!sName) continue;
            insScholarship.run(
              id,
              slug,
              sName,
              str(s.level),
              str(s.type || s.category),
              str(s.amount || s.value),
              str(s.eligibility || s.criteria),
            );
          }
        }

        // QS rankings table rows (marked with has_full_profile = 1/0)
        // (qsDocs was fetched before BEGIN so college qs_rank_num could be resolved)
        for (const q of qsDocs) {
          const inst = str(q.institution_name || q.name);
          const ctry = str(q.country);
          if (!inst) continue;
          const match = slugByNameCountry.get(`${inst.toLowerCase()}|${ctry.toLowerCase()}`);
          insRanking.run(
            match?.id ?? null,
            match?.slug ?? null,
            inst,
            ctry,
            str(q.city || q.location),
            'QS',
            'World University Rankings',
            num(q.ranking_year),
            num(q.rank_order),
            str(q.rank_display || q.rank),
            num(q.overall_score ?? q.score_number ?? q.score),
            match ? 1 : 0,
          );
        }

        sqlDb.exec('COMMIT');
      } catch (err) {
        sqlDb.exec('ROLLBACK');
        throw err;
      }

      mirrorDb = sqlDb;
      lastSyncMs = Date.now();
      return sqlDb;
    } finally {
      await client.close();
      syncInFlight = null;
    }
  })();
  return syncInFlight;
}

export async function getMirrorDb(): Promise<DatabaseSync> {
  if (mirrorDb && Date.now() - lastSyncMs < MIRROR_TTL_MS) {
    return mirrorDb;
  }
  if (mirrorDb) {
    // Stale-while-revalidate: return the existing mirror immediately and refresh in background.
    refreshMirror().catch(() => {});
    return mirrorDb;
  }
  return refreshMirror();
}

const FORBIDDEN_SQL_RE =
  /\b(INSERT|UPDATE|DELETE|DROP|ALTER|ATTACH|DETACH|PRAGMA|VACUUM|CREATE|REPLACE|TRUNCATE|REINDEX)\b/i;

export function validateAndNormalizeReadOnlySQL(rawSql: string): { sql?: string; error?: string } {
  const cleaned = rawSql
    .replace(/\/\*[\s\S]*?\*\//g, ' ')
    .replace(/--[^\n]*/g, ' ')
    .trim()
    .replace(/;+\s*$/, '')
    .trim();

  if (!cleaned) {
    return { error: 'Empty SQL query.' };
  }
  if (cleaned.includes(';')) {
    return { error: 'Multi-statement SQL queries (semicolons) are not allowed.' };
  }
  if (!/^(SELECT|WITH)\b/i.test(cleaned)) {
    return { error: 'Only read-only SELECT or WITH queries are allowed.' };
  }
  if (FORBIDDEN_SQL_RE.test(cleaned)) {
    return { error: 'DDL/DML keywords are strictly forbidden in read-only SQL.' };
  }

  // Enforce LIMIT <= 25 (supporting LIMIT N OFFSET M)
  const limitMatch = cleaned.match(/\bLIMIT\s+(\d+)(\s+OFFSET\s+\d+)?\s*$/i);
  if (limitMatch) {
    const n = Number(limitMatch[1]);
    if (n > 25) {
      return { sql: cleaned.replace(/\bLIMIT\s+\d+(\s+OFFSET\s+\d+)?\s*$/i, 'LIMIT 25$1') };
    }
    return { sql: cleaned };
  }
  return { sql: `${cleaned} LIMIT 25` };
}

export function executeReadOnlySQLOnDb(db: DatabaseSync, rawSql: string): SqlQueryResult {
  const check = validateAndNormalizeReadOnlySQL(rawSql);
  if (check.error || !check.sql) {
    return { rows: [], row_count: 0, columns: [], error: check.error };
  }
  try {
    const stmt = db.prepare(check.sql);
    const rows = stmt.all() as Array<Record<string, unknown>>;
    const columns = rows.length > 0 ? Object.keys(rows[0]) : [];
    return { rows, row_count: rows.length, columns };
  } catch (err: unknown) {
    const msg = err instanceof Error ? err.message : String(err);
    return { rows: [], row_count: 0, columns: [], error: `SQL error: ${msg}` };
  }
}

export async function runReadOnlySQL(rawSql: string): Promise<SqlQueryResult> {
  const db = await getMirrorDb();
  return executeReadOnlySQLOnDb(db, rawSql);
}

// Pre-warm the SQLite mirror in the background on server startup so the first
// user query never blocks waiting on a cold MongoDB sync.
if (typeof setTimeout === 'function') {
  const warmTimer = setTimeout(() => {
    refreshMirror().catch(() => {});
  }, 1000);
  (warmTimer as unknown as { unref?: () => void }).unref?.();
}
