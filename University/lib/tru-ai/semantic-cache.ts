import crypto from 'node:crypto';
import { truAiConfig } from './env';
import { getRedisClient, type SessionTurn } from './session-store';

const EXACT_CACHE_PREFIX = 'tru_ai:sem_exact:v2:';
const SEMANTIC_COLLECTION = 'tru_semantic_cache';
const CACHE_TTL_SECONDS = 24 * 60 * 60;
const SEMANTIC_SIMILARITY_THRESHOLD = 0.92;

export interface CachedChatEntry {
  collegeScope: string;
  canonicalQuery: string;
  originalQuery: string;
  answer: string;
  activeCollegeSlug?: string;
  activeCollegeName?: string;
  blocks?: unknown[];
  sources?: unknown[];
  college?: unknown;
  topic?: string;
  cachedAt: number;
}

const FILLER_WORDS = new Set([
  'bro',
  'yar',
  'da',
  'machan',
  'please',
  'pls',
  'plz',
  'hi',
  'hello',
  'hey',
  'now',
  'currently',
  'right',
  'tell',
  'me',
  'can',
  'you',
  'could',
  'would',
  'do',
  'have',
  'got',
]);

export function normalizeCollegeScope(collegeSlug?: string | null): string {
  const s = (collegeSlug || '').trim().toLowerCase();
  return s || 'global';
}

export function canonicalizePrompt(raw: string): string {
  const cleaned = (raw || '')
    .toLowerCase()
    .replace(/[^\w\s]/g, ' ')
    .split(/\s+/)
    .filter((w) => w.length > 0 && !FILLER_WORDS.has(w))
    .join(' ')
    .trim();
  return cleaned || (raw || '').trim().toLowerCase();
}

export function isCacheEligibleQuery(raw: string, activeCollegeSlug?: string): boolean {
  const q = (raw || '').trim().toLowerCase();
  if (!q || q.length < 2) return false;

  // Never globally cache personalized student-fit queries
  const personalHints = [
    'my gpa',
    'my cgpa',
    'my marks',
    'my score',
    'my percentage',
    'my budget',
    'am i eligible',
    'fit my',
    'for my profile',
    'for me',
    'i got ',
    'my ielts',
    'my gre',
    'my sat',
  ];
  if (personalHints.some((h) => q.includes(h))) return false;

  // Skip bare yes/no or vague non-topical replies
  const barePronouns = new Set(['yes', 'no', 'ok', 'okay', 'why', 'more', 'and', 'next']);
  const canon = canonicalizePrompt(raw);
  if (barePronouns.has(canon)) return false;

  const words = q.split(/\s+/);
  const contextFollowups = ['compare', 'show more', 'which has', 'lowest', 'highest', 'rank these', 'those', 'these'];
  if (!activeCollegeSlug && words.length <= 4 && contextFollowups.some((p) => q.includes(p))) {
    return false;
  }

  // If user is explicitly switching to another college while an active college is set,
  // don't look up under the old activeCollegeSlug
  if (activeCollegeSlug) {
    const switchHints = ['other college', 'another college', 'different college', 'some other', 'switch college'];
    if (switchHints.some((h) => q.includes(h))) return false;
  }

  return true;
}

export function wasAskedInSameSession(canonicalQuery: string, turns: SessionTurn[]): boolean {
  if (!canonicalQuery || turns.length === 0) return false;
  const targetTokens = new Set(canonicalQuery.split(' ').filter((w) => w.length >= 2));
  if (targetTokens.size === 0) return false;

  for (const t of turns) {
    if (t.role !== 'user') continue;
    const prevCanon = canonicalizePrompt(t.content);
    if (prevCanon === canonicalQuery) return true;
    const prevTokens = new Set(prevCanon.split(' ').filter((w) => w.length >= 2));
    let overlap = 0;
    for (const tok of targetTokens) {
      if (prevTokens.has(tok)) overlap += 1;
    }
    const jaccard = overlap / Math.max(1, new Set([...targetTokens, ...prevTokens]).size);
    if (jaccard >= 0.85) return true;
  }
  return false;
}

function exactRedisKey(collegeScope: string, canonicalQuery: string): string {
  const hash = crypto
    .createHash('sha256')
    .update(`${collegeScope}:${canonicalQuery}`)
    .digest('hex')
    .slice(0, 32);
  return `${EXACT_CACHE_PREFIX}${collegeScope}:${hash}`;
}

async function embedTextOllama(text: string): Promise<number[] | null> {
  try {
    const resp = await fetch(`${truAiConfig.embedBaseUrl}/api/embed`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ model: truAiConfig.embedModel, input: text }),
      signal: AbortSignal.timeout(4000),
    });
    if (!resp.ok) return null;
    const data = (await resp.json()) as { embeddings?: number[][]; embedding?: number[] };
    const vec = data.embeddings?.[0] || data.embedding;
    return Array.isArray(vec) && vec.length > 0 ? vec : null;
  } catch {
    return null;
  }
}

async function ensureSemanticCollection(vectorSize: number): Promise<boolean> {
  try {
    const check = await fetch(`${truAiConfig.qdrantUrl}/collections/${SEMANTIC_COLLECTION}`, {
      signal: AbortSignal.timeout(2000),
    });
    if (check.ok) return true;
    const create = await fetch(`${truAiConfig.qdrantUrl}/collections/${SEMANTIC_COLLECTION}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        vectors: { size: vectorSize, distance: 'Cosine' },
      }),
      signal: AbortSignal.timeout(3000),
    });
    if (create.ok || create.status === 409) {
      await fetch(`${truAiConfig.qdrantUrl}/collections/${SEMANTIC_COLLECTION}/index`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ field_name: 'collegeScope', field_schema: 'keyword' }),
        signal: AbortSignal.timeout(2000),
      }).catch(() => {});
      return true;
    }
    return false;
  } catch {
    return false;
  }
}

export async function lookupSemanticCache(
  rawQuery: string,
  collegeSlug?: string | null,
): Promise<{ hit: CachedChatEntry; tier: 'redis_exact' | 'qdrant_semantic' } | null> {
  const scope = normalizeCollegeScope(collegeSlug);
  const canonical = canonicalizePrompt(rawQuery);
  const redis = getRedisClient();

  // Tier 1: Exact canonical Redis lookup scoped by collegeScope (< 2ms)
  try {
    const raw = await redis.get(exactRedisKey(scope, canonical));
    if (raw) {
      const parsed = JSON.parse(raw) as CachedChatEntry;
      if (parsed?.answer && parsed.collegeScope === scope) {
        return { hit: parsed, tier: 'redis_exact' };
      }
    }
  } catch {
    // fallback to Tier 2
  }

  // Tier 2: Semantic vector lookup in Qdrant filtered by collegeScope
  const vec = await embedTextOllama(canonical);
  if (!vec) return null;

  try {
    const resp = await fetch(
      `${truAiConfig.qdrantUrl}/collections/${SEMANTIC_COLLECTION}/points/search`,
      {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          vector: vec,
          limit: 1,
          score_threshold: SEMANTIC_SIMILARITY_THRESHOLD,
          filter: {
            must: [{ key: 'collegeScope', match: { value: scope } }],
          },
          with_payload: true,
        }),
        signal: AbortSignal.timeout(2500),
      },
    );
    if (!resp.ok) return null;
    const data = (await resp.json()) as {
      result?: Array<{ score: number; payload?: CachedChatEntry }>;
    };
    const top = data.result?.[0];
    const ageMs = top?.payload?.cachedAt ? Date.now() - top.payload.cachedAt : Infinity;
    if (
      top?.payload?.answer &&
      top.payload.collegeScope === scope &&
      top.score >= SEMANTIC_SIMILARITY_THRESHOLD &&
      ageMs <= CACHE_TTL_SECONDS * 1000
    ) {
      return { hit: top.payload, tier: 'qdrant_semantic' };
    }
  } catch {
    // ignore Qdrant lookup error
  }

  return null;
}

export async function storeSemanticCache(entry: Omit<CachedChatEntry, 'collegeScope'> & { collegeScope?: string }): Promise<void> {
  const scope = normalizeCollegeScope(entry.collegeScope || entry.activeCollegeSlug);
  const canonical = canonicalizePrompt(entry.originalQuery);
  const payload: CachedChatEntry = {
    ...entry,
    collegeScope: scope,
    canonicalQuery: canonical,
    cachedAt: Date.now(),
  };

  // Tier 1: Redis exact cache
  try {
    await getRedisClient().set(
      exactRedisKey(scope, canonical),
      JSON.stringify(payload),
      'EX',
      CACHE_TTL_SECONDS,
    );
  } catch {
    // ignore Redis write errors
  }

  // Tier 2: Qdrant semantic cache
  const vec = await embedTextOllama(canonical);
  if (!vec) return;
  const ready = await ensureSemanticCollection(vec.length);
  if (!ready) return;

  const pointId = crypto
    .createHash('md5')
    .update(`${scope}:${canonical}`)
    .digest('hex')
    .replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, '$1-$2-$3-$4-$5');

  try {
    await fetch(`${truAiConfig.qdrantUrl}/collections/${SEMANTIC_COLLECTION}/points`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        points: [
          {
            id: pointId,
            vector: vec,
            payload,
          },
        ],
      }),
      signal: AbortSignal.timeout(3000),
    });
  } catch {
    // ignore Qdrant write errors
  }
}
