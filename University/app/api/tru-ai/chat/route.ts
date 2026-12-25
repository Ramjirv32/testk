import crypto from 'node:crypto';
import { cookies } from 'next/headers';
import { createOpenAICompatible } from '@ai-sdk/openai-compatible';
import { convertToModelMessages, stepCountIs, streamText, type UIMessage } from 'ai';
import { truAiConfig } from '@/lib/tru-ai/env';
import { createTruAiTools, type TurnToolContext } from '@/lib/tru-ai/tools';
import {
  appendSessionTurns,
  getRedisClient,
  loadSessionStateWithHandoff,
  MAX_SESSION_CONTEXT_CHARS,
  saveSessionState,
  workspaceScope,
} from '@/lib/tru-ai/session-store';

export const runtime = 'nodejs';
export const dynamic = 'force-dynamic';

const GUEST_COOKIE_NAME = 'tru_ai_guest_id';
const GUEST_DAILY_LIMIT = 3;

const SYSTEM_PROMPT = `You are TRU AI, an accuracy-first university and course advisor.

SQLITE READ-ONLY MIRROR SCHEMA (all colleges in "colleges" have approval_status = 'approved' and has_full_profile = 1):
1. colleges(id, slug, name, short_name, country, city, established_year, institution_type, campus_area, total_students, ug_students, pg_students, phd_students, faculty_count, website, approval_status, qs_rank_num, national_rank_text, national_rank_num, has_full_profile)
   Sample: ('6b1a...', 'iit-patna', 'Indian Institute of Technology Patna', 'IIT Patna', 'India', 'Patna', 2008, 'Public', ..., 36, 'NIRF 2025 Engineering #19', 19, 1)
2. programs(college_id, slug, college_name, country, level, degree, course_name, department, duration, domestic_fee_text, domestic_fee_min, international_fee_text, entry_requirements, course_url)
   Sample: ('6b1a...', 'psg-college-of-technology', 'PSG College of Technology', 'India', 'PG', 'M.Tech', 'M.Tech Computer Science and Engineering', 'CSE', '2 Years', '₹60,000', 60000, '', 'GATE / TANCET', 'https://...')
   Note: level is strictly 'UG', 'PG', or 'PhD'.
3. rankings(college_id, slug, institution_name, country, city, body, category, year, rank_num, rank_display, score, has_full_profile)
   Sample: ('6b1a...', 'banasthali-university', 'Banasthali University', 'India', 'Banasthali', 'NIRF', 'Engineering', 2025, 71, '71', 50.38, 1)
   Sample: (NULL, NULL, 'Massachusetts Institute of Technology (MIT)', 'United States', 'Cambridge', 'QS', 'World University Rankings', 2026, 1, '1', 100.0, 0)
4. placements(college_id, slug, year, placement_rate, students_placed, companies_count, avg_lpa, highest_lpa, median_lpa)
   Sample: ('6b1a...', 'psg-college-of-technology', 2025, 73.7, 1282, 302, 11.0, 52.0, 7.5)
5. scholarships(college_id, slug, name, level, type, amount, eligibility)

STRICT ACCURACY & VERIFICATION RULES:
1. NEVER answer from memory. Every university name, rank, fee, placement stat, program name, and URL MUST come from a tool call result in this turn.
2. STRUCTURED QUERIES USE run_readonly_sql FIRST:
   - Rankings, courses by subject/level (e.g. "masters in computer" -> level = 'PG' AND (LOWER(course_name) LIKE '%computer%' OR LOWER(course_name) LIKE '%data%' OR LOWER(course_name) LIKE '%artificial intelligence%' OR LOWER(course_name) LIKE '%software%' OR LOWER(course_name) LIKE '%cyber%')), negations (LOWER(country) != 'india'), fees, placements, counts, and column filtering MUST use run_readonly_sql.
   - NEVER confuse a subject ("in computer") with a country or city.
3. NATIONAL RANKING FALLBACK (CRITICAL):
   - Many approved colleges (especially in India) are not in QS World Rankings (qs_rank_num IS NULL) but DO have verified national/department rankings in colleges.national_rank_text / colleges.national_rank_num and in the rankings table (body = 'NIRF', etc.).
   - Always select qs_rank_num, national_rank_text, national_rank_num or join rankings when asked about rankings. Never stop at "QS rank not available".
4. MANDATORY SELF-VERIFICATION BEFORE FINAL REPLY:
   - Check EVERY returned row against EVERY constraint in the user's prompt (negations like "not in India", level UG/PG/PhD, subject, requested columns).
   - If any row violates a constraint or returns 0 rows, use another step to refine your SQL/filter before replying.
5. HONEST CATALOG COVERAGE:
   - If fewer than the requested number of full-profile colleges match (e.g. only 4 non-Indian colleges in programs while MIT/Stanford/CMU have has_full_profile = 0 in rankings), present the exact matching rows AND clearly explain which global QS leaders exist in rankings without full course catalogs yet. Never pad with irrelevant colleges.
6. UI BLOCKS & FORMATTING:
   - When the user focuses on a specific college (e.g. "Student stats of PSG College of Technology", "fees of IIT Madras"), also call get_college_ui_blocks so the UI renders rich cards/tables/charts/sources.
   - Never format years with commas (write 2026, not 2,026).
   - If the user asks for specific columns (e.g. "just course name and link"), show ONLY those columns.`;

async function resolveAuthenticatedUserId(cookieHeader: string, authHeader: string): Promise<string> {
  if (!cookieHeader && !authHeader) return '';
  try {
    const headers: Record<string, string> = {};
    if (cookieHeader) headers.Cookie = cookieHeader;
    if (authHeader) headers.Authorization = authHeader;
    const resp = await fetch(`${truAiConfig.goEngineUrl}/api/auth/me`, {
      method: 'GET',
      headers,
      signal: AbortSignal.timeout(3000),
    });
    if (!resp.ok) return '';
    const data = (await resp.json()) as { id?: string; user_id?: string; user?: { id?: string; _id?: string } };
    return String(data.user_id || data.id || data.user?.id || data.user?._id || '').trim();
  } catch {
    return '';
  }
}

const ATOMIC_INCR_LUA = `
local n = redis.call('INCR', KEYS[1])
if n == 1 then redis.call('EXPIRE', KEYS[1], ARGV[1]) end
return n
`;

async function consumeGuestQuota(guestId: string): Promise<{ allowed: boolean; key: string }> {
  const day = new Date().toISOString().slice(0, 10);
  const key = `tru_ai:guest_quota:${guestId}:${day}`;
  try {
    const count = Number(await getRedisClient().eval(ATOMIC_INCR_LUA, 1, key, 86400));
    if (count > GUEST_DAILY_LIMIT) {
      await getRedisClient().decr(key);
      return { allowed: false, key };
    }
    return { allowed: true, key };
  } catch {
    return { allowed: true, key };
  }
}

async function refundGuestQuota(key: string): Promise<void> {
  if (!key) return;
  try {
    const n = await getRedisClient().decr(key);
    if (n < 0) await getRedisClient().set(key, '0', 'EX', 86400);
  } catch {
    // ignore
  }
}

function extractTextFromUIMessage(msg: UIMessage): string {
  if (!Array.isArray(msg.parts)) return '';
  return msg.parts
    .filter((p): p is { type: 'text'; text: string } => p.type === 'text' && typeof p.text === 'string')
    .map((p) => p.text)
    .join('')
    .trim();
}

export async function POST(req: Request) {
  const cookieStore = await cookies();
  const cookieHeader = req.headers.get('cookie') || '';
  const authHeader = req.headers.get('authorization') || '';

  const userId = await resolveAuthenticatedUserId(cookieHeader, authHeader);
  let guestId = cookieStore.get(GUEST_COOKIE_NAME)?.value?.trim().toLowerCase() || '';
  let setGuestCookie = false;
  if (!userId && !/^[0-9a-f]{16,64}$/.test(guestId)) {
    guestId = crypto.randomBytes(16).toString('hex');
    setGuestCookie = true;
  }

  let quotaKey = '';
  if (!userId) {
    const q = await consumeGuestQuota(guestId);
    quotaKey = q.key;
    if (!q.allowed) {
      return new Response(
        JSON.stringify({
          error: 'Daily guest limit reached. Sign in to continue unlimited TRU AI chats.',
          code: 'GUEST_LIMIT_REACHED',
        }),
        { status: 429, headers: { 'Content-Type': 'application/json' } },
      );
    }
  }

  let body: {
    messages?: UIMessage[];
    sessionId?: string;
    collegeSlug?: string;
    topic?: string;
  };
  try {
    body = (await req.json()) as typeof body;
  } catch {
    if (quotaKey) await refundGuestQuota(quotaKey);
    return new Response(JSON.stringify({ error: 'Invalid JSON request body' }), {
      status: 400,
      headers: { 'Content-Type': 'application/json' },
    });
  }

  const incomingMessages = Array.isArray(body.messages) ? body.messages : [];
  if (incomingMessages.length === 0) {
    if (quotaKey) await refundGuestQuota(quotaKey);
    return new Response(JSON.stringify({ error: 'messages array is required' }), {
      status: 400,
      headers: { 'Content-Type': 'application/json' },
    });
  }

  const sessionId = String(body.sessionId || '').trim() || `s-${Date.now()}`;
  const scope = workspaceScope(userId, guestId);
  const sessionState = await loadSessionStateWithHandoff(scope, guestId, sessionId);

  const lastUserMsg = [...incomingMessages].reverse().find((m) => m.role === 'user');
  const lastUserText = lastUserMsg ? extractTextFromUIMessage(lastUserMsg) : '';

  const turnCtx: TurnToolContext = {
    userId,
    cookieHeader,
    authHeader,
    personalized: false,
    activeCollegeSlug: String(body.collegeSlug || sessionState.active_college_slug || '').trim(),
    activeCollegeName: sessionState.active_college_name || '',
    shownColleges: [],
  };

  // Build context-enriched system prompt including 100k Redis session memory & LastShownColleges
  let dynamicSystem = SYSTEM_PROMPT;
  if (turnCtx.activeCollegeSlug) {
    dynamicSystem += `\n\nACTIVE COLLEGE CONTEXT: slug="${turnCtx.activeCollegeSlug}" (use only for follow-ups about this college; clear/ignore if the user switches colleges or asks a global question).`;
  }
  if (sessionState.last_shown_colleges.length > 0) {
    const listed = sessionState.last_shown_colleges
      .map((c) => `${c.name}${c.slug ? ` (slug=${c.slug})` : ''}${c.qs_rank ? ` [QS #${c.qs_rank}]` : c.national_rank ? ` [${c.national_rank}]` : ''}`)
      .join('; ');
    dynamicSystem += `\n\nCOLLEGES SHOWN IN PREVIOUS TURN (use these exact slugs/names if the user refers to "these", "this 10", or asks for rankings across them): ${listed}`;
  }
  if (sessionState.turns.length > 0 && incomingMessages.length <= 2) {
    const recentRedis = sessionState.turns
      .slice(-10)
      .map((t) => `${t.role === 'user' ? 'User' : 'Assistant'}: ${t.content.slice(0, 600)}`)
      .join('\n');
    dynamicSystem += `\n\nRECENT SESSION HISTORY (from 100k rolling memory):\n${recentRedis}`;
  }

  const provider = createOpenAICompatible({
    name: 'tru-ai',
    baseURL: truAiConfig.llmBaseUrl,
    apiKey: truAiConfig.llmApiKey || 'not-needed',
  });

  try {
    const modelMessages = await convertToModelMessages(incomingMessages.slice(-12));
    const result = streamText({
      model: provider.chatModel(truAiConfig.llmModel),
      system: dynamicSystem,
      messages: modelMessages,
      tools: createTruAiTools(turnCtx),
      stopWhen: stepCountIs(7),
      onFinish: async ({ text }) => {
        if (!text.trim() && quotaKey) {
          await refundGuestQuota(quotaKey);
          return;
        }
        const nextState = appendSessionTurns(
          {
            ...sessionState,
            active_college_slug: turnCtx.activeCollegeSlug || sessionState.active_college_slug,
            active_college_name: turnCtx.activeCollegeName || sessionState.active_college_name,
            last_shown_colleges:
              turnCtx.shownColleges.length > 0 ? turnCtx.shownColleges : sessionState.last_shown_colleges,
          },
          lastUserText,
          text,
          MAX_SESSION_CONTEXT_CHARS,
        );
        await saveSessionState(nextState);
      },
      onAbort: async () => {
        if (quotaKey) await refundGuestQuota(quotaKey);
      },
    });

    const response = result.toUIMessageStreamResponse();
    if (setGuestCookie) {
      response.headers.append(
        'Set-Cookie',
        `${GUEST_COOKIE_NAME}=${guestId}; Path=/; HttpOnly; SameSite=Lax; Max-Age=2592000`,
      );
    }
    return response;
  } catch (err: unknown) {
    if (quotaKey) await refundGuestQuota(quotaKey);
    const msg = err instanceof Error ? err.message : 'Unable to process chat request.';
    return new Response(JSON.stringify({ error: msg }), {
      status: 500,
      headers: { 'Content-Type': 'application/json' },
    });
  }
}
