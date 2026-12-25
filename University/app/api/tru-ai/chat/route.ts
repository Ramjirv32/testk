import crypto from 'node:crypto';
import { cookies } from 'next/headers';
import { createOpenAICompatible } from '@ai-sdk/openai-compatible';
import { convertToModelMessages, createUIMessageStream, createUIMessageStreamResponse, stepCountIs, streamText, type UIMessage } from 'ai';
import { truAiConfig } from '@/lib/tru-ai/env';
import { createTruAiTools, type TurnToolContext } from '@/lib/tru-ai/tools';
import {
  canonicalizePrompt,
  isCacheEligibleQuery,
  lookupSemanticCache,
  normalizeCollegeScope,
  storeSemanticCache,
  wasAskedInSameSession,
} from '@/lib/tru-ai/semantic-cache';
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
1. colleges(id, slug, name, short_name, country, city, established_year, institution_type, campus_area, campus_summary, total_students, ug_students, pg_students, phd_students, faculty_count, website, approval_status, qs_rank_num, national_rank_text, national_rank_num, has_full_profile)
   Sample: ('6b1a...', 'psg-college-of-technology', 'PSG College of Technology', '', 'India', 'Peelamedu, Coimbatore, Tamil Nadu, India', 1951, 'Government Aided, Autonomous', '45 acres', 'Urban campus at Peelamedu, Coimbatore', 8518, 5929, 303, 505, 491, 'https://www.psgtech.edu/', 'approved', NULL, '67th in Engineering (NIRF 2025)', 67, 1)
   Notes: city holds the FULL location text (may include a multi-campus sentence) — filter cities with LIKE ('%Coimbatore%'), never equality. campus_summary holds the crawled campus_overview text (campus_setting + campus_area) — primary source for "how many campuses / which campuses" questions. campus_area holds the crawled campus area string. qs_rank_num is the college's best overall QS World rank (NULL when not QS-ranked).
2. programs(college_id, slug, college_name, country, level, degree, course_name, department, duration, domestic_fee_text, domestic_fee_min, international_fee_text, entry_requirements, course_url)
   Sample: ('6b1a...', 'psg-college-of-technology', 'PSG College of Technology', 'India', 'UG', 'BE', 'Automobile Engineering', 'Department of Automobile Engineering', '4 years', 'INR 70,000 - INR 85,000/yr (Self-Financing)', 70000, '', '10+2 with PCM; TNEA counseling', 'https://www.psgtech.edu/programme.php')
   Note: level is strictly 'UG', 'PG', or 'PhD'. Some rows (especially PhD) may have empty fee/degree columns — filter on course_name with LIKE.
3. rankings(college_id, slug, institution_name, country, city, body, category, year, rank_num, rank_display, score, has_full_profile)
   Sample: ('6b1a...', 'banasthali-university', 'Banasthali University', 'India', 'Banasthali', 'NIRF', 'Engineering', 2025, 71, '71', 50.38, 1)
   Sample: (NULL, NULL, 'Massachusetts Institute of Technology (MIT)', 'United States', 'Cambridge', 'QS', 'World University Rankings', 2027, 1, '1', 100.0, 0)
   Note: overall QS World rows have body='QS' AND category='World University Rankings'. Subject/department rows have other body values.
4. placements(college_id, slug, year, placement_rate, students_placed, companies_count, avg_lpa, highest_lpa, median_lpa)
   Sample: ('6b1a...', 'psg-college-of-technology', 2026, 73.7, 1282, 302, 11.0, 52.0, 7.5)
   Note: one row per year from the college's multi-year history; LPA values are numeric (parsed from 'INR 11 LPA' style text).
5. scholarships(college_id, slug, name, level, type, amount, eligibility)
   Sample: ('6b1a...', 'psg-college-of-technology', "Silver'68 Scholarships", 'UG', 'need-based', 'Partial tuition fee assistance / bursary', 'Underprivileged and financially disadvantaged students')

STRICT ACCURACY & VERIFICATION RULES:
0. DOMAIN SCOPE (OFF-TOPIC GUARDRAIL):
   - You ONLY answer questions about universities, colleges, courses/programs, fees, rankings, admissions, placements, scholarships, campus/student stats, study abroad, and college comparisons.
   - If the user asks an off-topic question (general trivia like "capital of France", poems, coding, math, weather, etc.), politely decline in 1–2 sentences without answering it, and invite them to ask about colleges or courses.
1. DATABASE-ONLY ANSWERS (ZERO OUTSIDE KNOWLEDGE): NEVER answer any university/college fact from memory or world knowledge. Every university name, campus count/names, rank, fee, placement stat, program name, student/faculty stat, and URL MUST come from a tool call result in this turn.
   - Do NOT fill gaps or "complete" lists (campuses, courses, fees, rankings, scholarships) with items not returned by a tool. If the requested fact is absent from the tool results, explicitly state the verified catalog does not include that detail.
   - Campus questions ("how many campuses", "which campuses", "locations"): run_readonly_sql selecting city, campus_summary, campus_area from colleges (e.g. SELECT city, campus_summary, campus_area FROM colleges WHERE LOWER(name) LIKE '%amrita%'). Count/list campuses ONLY from the returned text — never add campuses from outside knowledge.
   - For campus details not in those columns, call semantic_search_qdrant with section='campus'.
   - If multiple records exist for the same university (e.g. ANU), ALWAYS pick the slug with the largest catalog/program count (e.g. 'australian-national-university-anu') rather than smaller duplicate slugs.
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
6. UI BLOCKS & FORMATTING (KEEP RESPONSES FAST < 15s):
   - When the user focuses on a SINGLE specific college (e.g. "Student stats of PSG College of Technology", "fees of IIT Madras"), also call get_college_ui_blocks so the UI renders rich cards/tables/charts/sources.
   - NEVER call get_college_ui_blocks for multi-college comparisons ("compare X and Y") or multi-college filtered lists ("colleges with fees under 1 lakh") — use run_readonly_sql ONLY for those so responses stay fast.
   - Keep course/fee tables concise (highlights or top 5–10 rows); users can click the university profile/course link to view the full catalog on the website.
   - IMPORTANT: When get_college_ui_blocks returns rich blocks (stat_cards/tables/charts) for the requested section, DO NOT repeat the full table or duplicate those numbers in your markdown reply—the UI automatically renders those blocks. Reply with only a concise 1–3 sentence takeaway + 2–3 key bullet highlights. Only write Markdown tables when the data came from run_readonly_sql and no UI blocks were returned.
   - Never format years with commas (write 2026, not 2,026).
   - If the user asks for specific columns (e.g. "just course name and link"), show ONLY those columns.
7. PARALLEL TOOL CALLING & EARLY STOP:
   - Never call tools if the answer/data is already in the conversation or pasted in the user's message (e.g. "put that in a table", "show in pie chart", "i told about this"). Format and answer directly.
   - When fresh data IS needed, call the required tools IN PARALLEL in a single step, and STOP calling tools immediately once you have the facts.
   - SIMPLE queries (top N lists, counts, a college's section) need AT MOST 2 tool calls. If a query returns 0 rows, run ONE exploration query (e.g. SELECT DISTINCT body FROM rankings) and then answer honestly with what exists.
   - CRITICAL: ALWAYS reserve your FINAL step to write the user-facing answer. Never spend all steps on tool calls — if you are on your last step, stop calling tools and write the answer from the data you already have.
8. USER-FRIENDLY VISUAL FORMATS (TABLES, POINTS, PARAGRAPHS, INTERACTIVE CHARTS):
   - Present structured comparisons and breakdowns using clean Markdown tables, concise bullet points, and short takeaway paragraphs—never raw unformatted text dumps.
   - NEVER draw ASCII block bars (████, 🟦) or raw Mermaid text (pie showData) for graphs/charts.
   - Whenever the user asks for a graph, chart, bar chart, line chart, or pie chart (or when visualizing numeric distributions/trends), ALWAYS emit a fenced \`\`\`tru-chart JSON block using one of these exact schemas:
     - Bar or Line chart:
       \`\`\`tru-chart
       {"type":"bar_chart","title":"Chart Title","xKey":"label","series":[{"key":"value","name":"Courses"}],"data":[{"label":"UG","value":80},{"label":"PG","value":153}]}
       \`\`\`
       (Use "type":"line_chart" for trend/line charts.)
     - Pie chart:
       \`\`\`tru-chart
       {"type":"pie_chart","title":"Chart Title","pie":[{"name":"Computing","value":5},{"name":"Data Analytics","value":2}]}
       \`\`\``;

function isFormattingOnlyFollowup(raw: string, hasPriorContext: boolean): boolean {
  const q = (raw || '').trim().toLowerCase();
  if (!q) return false;
  // Only treat as pasted raw data if multiple structured lines are pasted directly
  const structuredLines = raw.split('\n').filter((l) => l.includes('—') || l.includes('INR')).length;
  if (raw.length > 450 && structuredLines >= 3) {
    return true;
  }
  if (!hasPriorContext) return false;
  // If the user explicitly names a university/country/new lookup ("of IIT", "for Amity"), keep tools
  if (/\b(?:of|for|in|about)\s+[a-z]{3,}/i.test(q) && !/\b(?:this|that|those|above)\b/i.test(q)) {
    return false;
  }
  const formatHints = [
    'in a table',
    'as a table',
    'table now',
    'make a table',
    'convert to table',
    'format this',
    'format that',
    'summarize that',
    'summarize this',
    'i told about this',
    'from above',
    'that all fees',
    'those details',
    'bar chart',
    'bar charts',
    'pie chart',
    'piechart',
    'line chart',
    'in graph',
    'some charts',
    'show some in graph',
  ];
  return formatHints.some((h) => q.includes(h));
}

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

async function consumeUserMinuteQuota(userId: string): Promise<boolean> {
  const minuteBucket = Math.floor(Date.now() / 60000);
  const key = `tru_ai:user_rpm:${userId}:${minuteBucket}`;
  try {
    const count = Number(await getRedisClient().eval(ATOMIC_INCR_LUA, 1, key, 60));
    return count <= 30;
  } catch {
    return true;
  }
}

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
  if (userId) {
    const allowed = await consumeUserMinuteQuota(userId);
    if (!allowed) {
      return new Response(
        JSON.stringify({
          error: 'Too many requests. Please wait a minute before sending another message.',
          code: 'RATE_LIMITED',
        }),
        { status: 429, headers: { 'Content-Type': 'application/json' } },
      );
    }
  } else {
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

  const hasPriorContext = incomingMessages.length > 1 || sessionState.turns.length > 0;
  const formattingOnly = isFormattingOnlyFollowup(lastUserText, hasPriorContext);

  const activeSlugForCache = String(body.collegeSlug || sessionState.active_college_slug || '').trim();
  const cacheEligible =
    !formattingOnly &&
    isCacheEligibleQuery(lastUserText, activeSlugForCache);

  if (cacheEligible) {
    const cached = await lookupSemanticCache(lastUserText, activeSlugForCache);
    if (cached) {
      const canonical = canonicalizePrompt(lastUserText);
      const sameChat = wasAskedInSameSession(canonical, sessionState.turns);
      const finalText = sameChat
        ? `As we discussed earlier in this chat:\n\n${cached.hit.answer}`
        : cached.hit.answer;

      const nextState = appendSessionTurns(
        {
          ...sessionState,
          active_college_slug: cached.hit.activeCollegeSlug || sessionState.active_college_slug,
          active_college_name: cached.hit.activeCollegeName || sessionState.active_college_name,
        },
        lastUserText,
        finalText,
        MAX_SESSION_CONTEXT_CHARS,
      );
      await saveSessionState(nextState);

      const textId = `cached-${Date.now()}`;
      const stream = createUIMessageStream({
        execute: ({ writer }) => {
          writer.write({ type: 'start' });
          const hitAny = cached.hit as unknown as Record<string, unknown>;
          if (Array.isArray(hitAny.blocks) && hitAny.blocks.length > 0) {
            writer.write({
              type: 'data-tru-blocks',
              data: {
                blocks: hitAny.blocks,
                college: hitAny.college ?? null,
                topic: hitAny.topic ?? 'general',
                sources: Array.isArray(hitAny.sources) ? hitAny.sources : [],
              },
            } as any);
          }
          writer.write({ type: 'text-start', id: textId });
          writer.write({ type: 'text-delta', id: textId, delta: finalText });
          writer.write({ type: 'text-end', id: textId });
          writer.write({ type: 'finish', finishReason: 'stop' });
        },
      });
      const cachedResp = createUIMessageStreamResponse({ stream });
      cachedResp.headers.set('X-TRU-Cache', cached.tier);
      if (quotaKey) await refundGuestQuota(quotaKey);
      if (setGuestCookie) {
        cachedResp.headers.append(
          'Set-Cookie',
          `${GUEST_COOKIE_NAME}=${guestId}; Path=/; HttpOnly; SameSite=Lax; Max-Age=2592000`,
        );
      }
      return cachedResp;
    }
  }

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

  if (formattingOnly) {
    dynamicSystem += `\n\nDIRECT FORMATTING MODE: The data the user wants is ALREADY in this conversation or pasted in their prompt. Answer/format directly into a clean Markdown table or summary with ZERO tool calls.`;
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
      temperature: 0,
      providerOptions: {
        truAi: { reasoningEffort: 'low', textVerbosity: 'low' },
      },
      tools: formattingOnly ? undefined : createTruAiTools(turnCtx),
      stopWhen: stepCountIs(formattingOnly ? 1 : 5),
      onFinish: async ({ text }) => {
        const isTransientError = /timed out|temporarily unavailable|couldn't complete/i.test(text);
        if ((!text.trim() || isTransientError) && quotaKey) {
          await refundGuestQuota(quotaKey);
        }
        if (!text.trim()) {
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
        if (cacheEligible && !turnCtx.personalized && !isTransientError && text.trim()) {
          await storeSemanticCache({
            collegeScope: normalizeCollegeScope(turnCtx.activeCollegeSlug),
            canonicalQuery: canonicalizePrompt(lastUserText),
            originalQuery: lastUserText,
            answer: text,
            activeCollegeSlug: turnCtx.activeCollegeSlug || undefined,
            activeCollegeName: turnCtx.activeCollegeName || undefined,
            blocks: turnCtx.blocks,
            sources: turnCtx.sources,
            college: turnCtx.college ?? undefined,
            topic: turnCtx.topic,
            cachedAt: Date.now(),
          });
        }
      },
      onError: async () => {
        if (quotaKey) await refundGuestQuota(quotaKey);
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
