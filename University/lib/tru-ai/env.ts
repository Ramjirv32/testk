import fs from 'node:fs';
import path from 'node:path';

let fallbackEnv: Record<string, string> | null = null;

function loadGoEngineFallback(): Record<string, string> {
  if (fallbackEnv) return fallbackEnv;
  fallbackEnv = {};
  const candidates = [
    path.resolve(process.cwd(), '../go-Engine/.env'),
    path.resolve(process.cwd(), '../../ui-backend/go-Engine/.env'),
  ];
  for (const p of candidates) {
    try {
      if (!fs.existsSync(p)) continue;
      const lines = fs.readFileSync(p, 'utf8').split(/\r?\n/);
      for (const line of lines) {
        const trimmed = line.trim();
        if (!trimmed || trimmed.startsWith('#')) continue;
        const eq = trimmed.indexOf('=');
        if (eq <= 0) continue;
        const k = trimmed.slice(0, eq).trim();
        let v = trimmed.slice(eq + 1).trim();
        if ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'"))) {
          v = v.slice(1, -1);
        }
        fallbackEnv[k] = v;
      }
      break;
    } catch {
      // ignore unreadable fallback
    }
  }
  return fallbackEnv;
}

export function getEnv(key: string, defaultValue = ''): string {
  const direct = process.env[key]?.trim();
  if (direct) return direct;
  const fb = loadGoEngineFallback()[key]?.trim();
  if (fb) return fb;
  return defaultValue;
}

export const truAiConfig = {
  get mongoUri() {
    return getEnv('MONGO_URI', 'mongodb://localhost:27017/');
  },
  get mongoDbName() {
    return getEnv('MONGO_DB_NAME', 'tru-main');
  },
  get redisAddr() {
    return getEnv('REDIS_ADDR', 'localhost:6379');
  },
  get qdrantUrl() {
    return getEnv('QDRANT_URL', 'http://localhost:6333').replace(/\/+$/, '');
  },
  get qdrantAlias() {
    return getEnv('QDRANT_ALIAS', 'tru_sections_current');
  },
  get embedBaseUrl() {
    return getEnv('EMBED_BASE_URL', 'http://localhost:11434/v1').replace(/\/v1\/?$/, '').replace(/\/+$/, '');
  },
  get embedModel() {
    return getEnv('EMBED_MODEL', 'mxbai-embed-large');
  },
  get llmBaseUrl() {
    return getEnv('RAG_LLM_BASE_URL', 'http://localhost:20128/v1').replace(/\/+$/, '');
  },
  get llmApiKey() {
    return getEnv('RAG_LLM_API_KEY', '');
  },
  get llmModel() {
    return getEnv('RAG_LLM_MODEL', 'gpt-4o-mini');
  },
  get goEngineUrl() {
    return getEnv('GO_ENGINE_URL', getEnv('NEXT_PUBLIC_API_URL', 'http://localhost:7500')).replace(/\/+$/, '');
  },
};
