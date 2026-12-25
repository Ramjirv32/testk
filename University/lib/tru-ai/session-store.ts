import Redis from 'ioredis';
import { truAiConfig } from './env';

export const MAX_SESSION_CONTEXT_CHARS = 100_000;
const SESSION_TTL_SECONDS = 24 * 60 * 60;

export interface SessionTurn {
  role: 'user' | 'assistant';
  content: string;
}

export interface ShownCollegeRef {
  slug: string;
  name: string;
  country?: string;
  qs_rank?: number | null;
  national_rank?: string;
}

export interface TruAiSessionState {
  session_id: string;
  user_scope: string;
  active_college_slug?: string;
  active_college_name?: string;
  active_topic?: string;
  turns: SessionTurn[];
  last_shown_colleges: ShownCollegeRef[];
  updated_at: number;
}

let redisClient: Redis | null = null;
const memFallback = new Map<string, TruAiSessionState>();

export function getRedisClient(): Redis {
  if (redisClient) return redisClient;
  const addr = truAiConfig.redisAddr;
  const [host, portStr] = addr.includes(':') ? addr.split(':') : [addr, '6379'];
  redisClient = new Redis({
    host: host || 'localhost',
    port: Number(portStr) || 6379,
    lazyConnect: true,
    maxRetriesPerRequest: 1,
    connectTimeout: 1500,
  });
  redisClient.on('error', () => {
    // Fallback gracefully to in-memory map if Redis is briefly unavailable
  });
  return redisClient;
}

export function workspaceScope(userId?: string, guestId?: string): string {
  const u = (userId || '').trim();
  if (u) return `user:${u}`;
  const g = (guestId || '').trim().toLowerCase();
  if (g) return `guest:${g}`;
  return 'guest:anon';
}

export function sessionRedisKey(scope: string, sessionId: string): string {
  const sid = sessionId.trim();
  if (!sid) return '';
  return `tru_ai:sess:${scope || 'guest:anon'}:${sid}`;
}

export function appendSessionTurns(
  state: TruAiSessionState,
  userMsg: string,
  assistantMsg: string,
  maxChars = MAX_SESSION_CONTEXT_CHARS,
): TruAiSessionState {
  const nextTurns = [...(state.turns || [])];
  if (userMsg.trim()) {
    nextTurns.push({ role: 'user', content: userMsg.trim() });
  }
  if (assistantMsg.trim()) {
    nextTurns.push({ role: 'assistant', content: assistantMsg.trim() });
  }

  let total = nextTurns.reduce((sum, t) => sum + t.content.length, 0);
  while (total > maxChars && nextTurns.length > 2) {
    const removed = nextTurns.shift()!;
    total -= removed.content.length;
  }
  if (total > maxChars && nextTurns.length > 0) {
    const excess = total - maxChars;
    if (excess < nextTurns[0].content.length) {
      nextTurns[0] = {
        ...nextTurns[0],
        content: nextTurns[0].content.slice(excess),
      };
    }
  }

  return {
    ...state,
    turns: nextTurns,
    updated_at: Math.floor(Date.now() / 1000),
  };
}

export async function loadSessionStateWithHandoff(
  scope: string,
  guestId: string,
  sessionId: string,
): Promise<TruAiSessionState> {
  const empty: TruAiSessionState = {
    session_id: sessionId,
    user_scope: scope,
    turns: [],
    last_shown_colleges: [],
    updated_at: Math.floor(Date.now() / 1000),
  };
  const key = sessionRedisKey(scope, sessionId);
  if (!key) return empty;

  const redis = getRedisClient();
  try {
    const raw = await redis.get(key);
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<TruAiSessionState>;
      return {
        ...empty,
        ...parsed,
        turns: Array.isArray(parsed.turns) ? parsed.turns : [],
        last_shown_colleges: Array.isArray(parsed.last_shown_colleges) ? parsed.last_shown_colleges : [],
      };
    }
    // Mid-chat login handoff from guest:<guestId> -> user:<uid>
    if (scope.startsWith('user:') && guestId.trim()) {
      const guestKey = sessionRedisKey(`guest:${guestId.trim().toLowerCase()}`, sessionId);
      const guestRaw = await redis.get(guestKey);
      if (guestRaw) {
        const parsed = JSON.parse(guestRaw) as Partial<TruAiSessionState>;
        const migrated: TruAiSessionState = {
          ...empty,
          ...parsed,
          user_scope: scope,
          turns: Array.isArray(parsed.turns) ? parsed.turns : [],
          last_shown_colleges: Array.isArray(parsed.last_shown_colleges) ? parsed.last_shown_colleges : [],
        };
        await redis.set(key, JSON.stringify(migrated), 'EX', SESSION_TTL_SECONDS);
        return migrated;
      }
    }
  } catch {
    const mem = memFallback.get(key);
    if (mem) return mem;
  }
  return memFallback.get(key) ?? empty;
}

export async function saveSessionState(state: TruAiSessionState): Promise<void> {
  const key = sessionRedisKey(state.user_scope, state.session_id);
  if (!key) return;
  memFallback.set(key, state);
  try {
    await getRedisClient().set(key, JSON.stringify(state), 'EX', SESSION_TTL_SECONDS);
  } catch {
    // memFallback already updated
  }
}
