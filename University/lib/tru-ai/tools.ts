import { tool } from 'ai';
import { z } from 'zod';
import { MongoClient, ObjectId } from 'mongodb';
import { truAiConfig } from './env';
import { runReadOnlySQL } from './sql-mirror';
import type { ShownCollegeRef } from './session-store';

export interface TurnToolContext {
  userId: string;
  cookieHeader: string;
  authHeader: string;
  personalized: boolean;
  activeCollegeSlug: string;
  activeCollegeName: string;
  shownColleges: ShownCollegeRef[];
  blocks?: unknown[];
  sources?: unknown[];
  college?: { id?: string; name?: string; slug?: string; country?: string; location?: string } | null;
  topic?: string;
}

export function createTruAiTools(turnCtx: TurnToolContext) {
  return {
    run_readonly_sql: tool({
      description:
        'Execute a read-only SQLite SELECT/WITH query against the 5 flat approved university tables: colleges, programs, rankings, placements, scholarships. Always use this first for rankings, course searches, country exclusions (country != \'India\'), fees, counts, campus/location info, and comparisons.',
      inputSchema: z.object({
        sql: z.string().describe('Read-only SELECT or WITH SQL query (LIMIT <= 25).'),
        purpose: z.string().describe('Brief reason for this query.'),
      }),
      execute: async ({ sql }) => {
        const res = await runReadOnlySQL(sql);
        if (!res.error && res.rows.length > 0) {
          const seen = new Set<string>();
          const refs: ShownCollegeRef[] = [];
          for (const row of res.rows) {
            const slug = typeof row.slug === 'string' ? row.slug.trim() : '';
            const name =
              typeof row.college_name === 'string'
                ? row.college_name.trim()
                : typeof row.name === 'string'
                  ? row.name.trim()
                  : typeof row.institution_name === 'string'
                    ? row.institution_name.trim()
                    : '';
            const key = slug || name.toLowerCase();
            if (!key || seen.has(key)) continue;
            seen.add(key);
            refs.push({
              slug,
              name: name || slug,
              country: typeof row.country === 'string' ? row.country : undefined,
              qs_rank: typeof row.qs_rank_num === 'number' ? row.qs_rank_num : null,
              national_rank:
                typeof row.national_rank_text === 'string' ? row.national_rank_text : undefined,
            });
          }
          if (refs.length > 0) {
            turnCtx.shownColleges = refs.slice(0, 25);
          }
        }
        return res;
      },
    }),

    get_college_ui_blocks: tool({
      description:
        'Fetch rich structured UI blocks (stat_cards, tables, charts, verified source links) for a specific approved college slug and section (overview, fees, placements, programs, admissions, scholarships, rankings, campus, student_stats).',
      inputSchema: z.object({
        slug: z.string().describe('Exact college slug (e.g. psg-college-of-technology).'),
        sections: z
          .array(z.string())
          .min(1)
          .describe('Sections to fetch, e.g. ["programs"], ["fees"], ["rankings"], ["overview"].'),
        program_level: z.enum(['UG', 'PG', 'PhD']).optional(),
        columns: z.array(z.string()).optional(),
        limit: z.number().int().min(1).max(40).optional(),
      }),
      execute: async ({ slug, sections, program_level, columns, limit }) => {
        const topicAliases: Record<string, string> = {
          student_stats: 'student_statistics',
          students: 'student_statistics',
          student: 'student_statistics',
          stats: 'student_statistics',
          admission: 'admissions',
          scholarship: 'scholarships',
          placement: 'placements',
          ranking: 'rankings',
          department: 'departments',
          fee: 'fees',
        };
        // Fetch every requested section (capped at 3) and merge blocks/sources.
        const requested = (sections || []).map((s) => s.trim().toLowerCase().replace(/\s+/g, '_')).filter(Boolean).slice(0, 3);
        const allBlocks: unknown[] = [];
        const allSources: unknown[] = [];
        let lastCollege: { id?: string; name?: string; slug?: string; country?: string; location?: string } | null = null;
        let lastTopic = '';
        let notFound = false;
        let firstSummary = '';
        for (const rawTopic of requested.length > 0 ? requested : ['overview']) {
          const topic = topicAliases[rawTopic] || rawTopic;
          const parts: string[] = [];
          if (topic === 'programs') {
            parts.push(program_level ? `${program_level.toLowerCase()} programs courses` : 'programs courses');
          } else if (topic === 'student_statistics') {
            parts.push('student statistics');
          } else {
            parts.push(topic || 'overview');
          }
          if (limit) parts.push(`top ${limit}`);
          if (columns && columns.length > 0) parts.push(`only ${columns.join(' and ')}`);

          const headers: Record<string, string> = { 'Content-Type': 'application/json' };
          if (turnCtx.cookieHeader) headers.Cookie = turnCtx.cookieHeader;
          if (turnCtx.authHeader) headers.Authorization = turnCtx.authHeader;

          try {
            const resp = await fetch(`${truAiConfig.goEngineUrl}/api/ai-chat`, {
              method: 'POST',
              headers,
              body: JSON.stringify({
                message: parts.join(' '),
                collegeSlug: slug,
                topic,
                skipLLM: true,
              }),
              signal: AbortSignal.timeout(10000),
            });
            if (!resp.ok) {
              continue;
            }
            const data = (await resp.json()) as {
              answer?: string;
              college?: { slug?: string; name?: string; country?: string };
              topic?: string;
              blocks?: Array<{ type?: string; rows?: unknown[]; [k: string]: unknown }>;
              sources?: unknown[];
              notFound?: boolean;
            };
            if (data.college?.slug) {
              turnCtx.activeCollegeSlug = data.college.slug;
              turnCtx.activeCollegeName = data.college.name || data.college.slug;
              lastCollege = data.college ?? null;
            }
            const rawBlocks = Array.isArray(data.blocks) ? data.blocks : [];
            const blocks = rawBlocks.slice(0, 6).map((b) =>
              b && b.type === 'table' && Array.isArray(b.rows) && b.rows.length > 12
                ? { ...b, rows: b.rows.slice(0, 12) }
                : b,
            );
            const sources = Array.isArray(data.sources) ? data.sources : [];
            if (blocks.length > 0) allBlocks.push(...blocks);
            if (sources.length > 0) allSources.push(...sources);
            if (!firstSummary && data.answer) firstSummary = data.answer;
            if (data.notFound) notFound = true;
            lastTopic = data.topic ?? topic;
          } catch {
            // skip this section on error; continue with the rest
          }
        }
        if (allBlocks.length > 0) turnCtx.blocks = allBlocks;
        if (allSources.length > 0) turnCtx.sources = allSources;
        if (lastCollege) turnCtx.college = lastCollege;
        turnCtx.topic = lastTopic || 'overview';
        return {
          college: lastCollege,
          topic: lastTopic || 'overview',
          blocks: allBlocks,
          sources: allSources,
          summary: firstSummary,
          notFound,
        };
      },
    }),

    semantic_search_qdrant: tool({
      description:
        'Semantic vector search over approved university sections in Qdrant for open-ended/descriptive questions (campus life, facilities, qualitative summaries). Never use this for exact rankings, counts, or strict numeric filtering.',
      inputSchema: z.object({
        query: z.string().describe('Natural language search query.'),
        college_slug: z.string().optional().describe('Optional exact college slug filter.'),
        countries: z.array(z.string()).optional().describe('Optional country inclusion filter.'),
        exclude_countries: z.array(z.string()).optional().describe('Countries to exclude via Qdrant must_not.'),
        section: z.string().optional().describe('Optional section filter (overview, campus, scholarships, etc.).'),
        limit: z.number().int().min(1).max(15).optional(),
      }),
      execute: async ({ query, college_slug, countries, exclude_countries, section, limit }) => {
        try {
          const embResp = await fetch(`${truAiConfig.embedBaseUrl}/api/embeddings`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ model: truAiConfig.embedModel, prompt: query.slice(0, 900) }),
            signal: AbortSignal.timeout(35000),
          });
          if (!embResp.ok) {
            return { hits: [], error: `Embedder error ${embResp.status}` };
          }
          const embJson = (await embResp.json()) as { embedding?: number[] };
          if (!Array.isArray(embJson.embedding) || embJson.embedding.length === 0) {
            return { hits: [], error: 'Empty embedding returned' };
          }

          const must: Array<Record<string, unknown>> = [
            { key: 'approval_status', match: { value: 'approved' } },
          ];
          if (college_slug?.trim()) {
            must.push({ key: 'slug', match: { value: college_slug.trim() } });
          }
          const cleanCountries = (countries || []).map((c) => c.trim()).filter(Boolean);
          if (cleanCountries.length === 1) {
            must.push({ key: 'country', match: { value: cleanCountries[0] } });
          } else if (cleanCountries.length > 1) {
            must.push({ key: 'country', match: { any: cleanCountries } });
          }
          if (section?.trim()) {
            must.push({ key: 'section', match: { value: section.trim() } });
          }
          const must_not: Array<Record<string, unknown>> = [];
          for (const ex of exclude_countries || []) {
            if (ex.trim()) {
              must_not.push({ key: 'country', match: { value: ex.trim() } });
            }
          }

          const qResp = await fetch(
            `${truAiConfig.qdrantUrl}/collections/${encodeURIComponent(truAiConfig.qdrantAlias)}/points/search`,
            {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({
                vector: embJson.embedding,
                limit: Math.min(Math.max(limit || 5, 1), 15),
                with_payload: true,
                filter: must_not.length > 0 ? { must, must_not } : { must },
              }),
              signal: AbortSignal.timeout(35000),
            },
          );
          if (!qResp.ok) {
            return { hits: [], error: `Qdrant error ${qResp.status}` };
          }
          const qJson = (await qResp.json()) as {
            result?: Array<{ score: number; payload?: Record<string, unknown> }>;
          };
          const hits = (qJson.result || []).map((pt) => ({
            college_id: pt.payload?.college_id ?? '',
            slug: pt.payload?.slug ?? '',
            name: pt.payload?.name ?? '',
            country: pt.payload?.country ?? '',
            section: pt.payload?.section ?? '',
            text: String(pt.payload?.text ?? '').slice(0, 700),
            score: pt.score,
          }));
          return { returned: hits.length, hits };
        } catch (err: unknown) {
          return { hits: [], error: err instanceof Error ? err.message : String(err) };
        }
      },
    }),

    get_student_profile: tool({
      description:
        'Read the signed-in student academic profile (GPA/CGPA, IELTS/TOEFL, GRE, preferred country) for personalized recommendations. Always call this when the user asks "best for me", "am I eligible", or personalized shortlists.',
      inputSchema: z.object({
        reason: z.string().describe('Why the student profile is needed.'),
      }),
      execute: async () => {
        turnCtx.personalized = true;
        if (!turnCtx.userId) {
          return {
            logged_in: false,
            missing_fields: ['GPA/CGPA', 'IELTS/TOEFL', 'GRE'],
            message: 'User is browsing as a guest. Ask them to sign in or share their GPA, IELTS/TOEFL, GRE, budget, and preferred country.',
          };
        }
        const client = new MongoClient(truAiConfig.mongoUri, {
          readPreference: 'primaryPreferred',
          serverSelectionTimeoutMS: 4000,
        });
        try {
          await client.connect();
          const userFilter = ObjectId.isValid(turnCtx.userId)
            ? { $or: [{ user_id: turnCtx.userId }, { user_id: new ObjectId(turnCtx.userId) }] }
            : { user_id: turnCtx.userId };
          const doc = await client
            .db(truAiConfig.mongoDbName)
            .collection('student_profiles')
            .findOne(userFilter);
          if (!doc) {
            return {
              logged_in: true,
              missing_fields: ['GPA/CGPA', 'IELTS/TOEFL', 'GRE'],
              message: 'No academic scores saved on profile yet. Ask the student for GPA/percentage, IELTS/TOEFL, GRE/GATE, and budget.',
            };
          }
          const acad = (doc.academic as Record<string, unknown>) || {};
          const gpa = acad.gpa ?? acad.gpa_score ?? null;
          const ielts = acad.ielts_overall ?? acad.ielts ?? null;
          const gre = acad.gre_total ?? acad.gre ?? null;
          const missing: string[] = [];
          if (!gpa) missing.push('GPA/CGPA');
          if (!ielts) missing.push('IELTS/TOEFL');
          if (!gre) missing.push('GRE');
          return {
            logged_in: true,
            full_name: doc.full_name ?? '',
            preferred_country: doc.country ?? '',
            academic: {
              gpa,
              gpa_scale: acad.gpa_scale ?? null,
              ielts_overall: ielts,
              gre_total: gre,
            },
            missing_fields: missing,
          };
        } finally {
          await client.close();
        }
      },
    }),
  };
}
