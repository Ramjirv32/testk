// TRU AI k6 load test — cold vs warm path.
//
// Run:
//   k6 run -e SCENARIO=warm scripts/ai-load/load.js
//   k6 run -e SCENARIO=cold scripts/ai-load/load.js
//   k6 run -e SCENARIO=ratelimit scripts/ai-load/load.js
//
// Env:
//   TRU_API_URL   default http://localhost:7500
//   SCENARIO      warm | cold | ratelimit (default warm)
//   VUS           default 20
//   DURATION      default 15s
//
// Each request uses a fresh guest cookie + X-Forwarded-For so the daily guest
// quota per cookie and the per-IP safety ceiling do not distort load numbers
// (SCENARIO=ratelimit intentionally reuses one cookie to verify the 429).

import http from 'k6/http';
import { check, sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const BASE = (__ENV.TRU_API_URL || 'http://localhost:7500').replace(/\/$/, '');
const SCENARIO = (__ENV.SCENARIO || 'warm').toLowerCase();
const VUS = Number(__ENV.VUS || 20);
const DURATION = __ENV.DURATION || '15s';

// Custom metrics so every run reports cache mix, status mix and latency.
const cacheHit = new Counter('tru_cache_hit');
const cacheMiss = new Counter('tru_cache_miss');
const cacheCoalesced = new Counter('tru_cache_coalesced');
const cacheBypass = new Counter('tru_cache_bypass');
const status200 = new Counter('tru_status_200');
const status429 = new Counter('tru_status_429');
const statusOther = new Counter('tru_status_other');
const latencyOk = new Trend('tru_latency_ok_ms', true);

export const options = {
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(90)', 'p(95)', 'p(99)'],
  scenarios:
    SCENARIO === 'ratelimit'
      ? {
          ratelimit: {
            executor: 'per-vu-iterations',
            vus: 1,
            iterations: 6,
            maxDuration: '30s',
          },
        }
      : {
          load: {
            executor: 'constant-vus',
            vus: VUS,
            duration: DURATION,
          },
        },
  thresholds:
    SCENARIO === 'ratelimit'
      ? { tru_status_429: ['count>=1'] }
      : {
          http_req_failed: ['rate<0.05'],
          tru_status_other: ['count==0'],
        },
};

const YEARS = [2026, 2027, '2026', '2027'];
const COUNTRIES = ['India', 'Australia', 'Canada', 'United Kingdom', 'United States', 'Germany', 'France', 'Japan', 'Singapore', 'Malaysia'];

function randHex(len) {
  let out = '';
  const chars = '0123456789abcdef';
  for (let i = 0; i < len; i++) out += chars[Math.floor(Math.random() * 16)];
  return out;
}
function randIP() {
  return `10.${Math.floor(Math.random() * 250) + 1}.${Math.floor(Math.random() * 250) + 1}.${Math.floor(Math.random() * 250) + 1}`;
}
function guestHeaders(cookieId) {
  return {
    'Content-Type': 'application/json',
    'X-Forwarded-For': randIP(),
    Cookie: `tru_ai_guest_id=${cookieId}`,
  };
}

// Cold path: deterministic fast-path queries with unique (N, year/country)
// combinations plus a synthetic cache-buster suffix so every iteration is a
// real cache MISS (no LLM/embedding). The suffix is ignored by intent parsing.
function coldQuery() {
  const idx = (__VU * 100003 + __ITER) % 400;
  const uniq = `${__VU}-${__ITER}-${randHex(6)}`;
  if (idx < 200) {
    const n = (idx % 50) + 1;
    const year = YEARS[idx % YEARS.length];
    return `QS top ${n} universities ${year} (ref ${uniq})`;
  }
  const n = (idx % 50) + 1;
  const country = COUNTRIES[idx % COUNTRIES.length];
  return `list of colleges in ${country} just ${n} alone (ref ${uniq})`;
}

export default function () {
  if (SCENARIO === 'ratelimit') {
    // One fixed cookie, 6 sequential requests -> 3 allowed, rest 429.
    const cookieId = 'a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6';
    const res = http.post(`${BASE}/api/ai-chat`, JSON.stringify({ message: 'how many colleges do you have?' }), {
      headers: { 'Content-Type': 'application/json', 'X-Forwarded-For': '10.250.250.10', Cookie: `tru_ai_guest_id=${cookieId}` },
      tags: { scenario: 'ratelimit' },
    });
    if (res.status === 200) status200.add(1);
    else if (res.status === 429) status429.add(1);
    else statusOther.add(1);
    check(res, {
      'ratelimit: 200 or 429 only': (r) => r.status === 200 || r.status === 429,
    });
    if (res.status === 429) {
      check(res, {
        'ratelimit: code is GUEST_LIMIT_REACHED': (r) => String(r.body || '').includes('GUEST_LIMIT_REACHED'),
      });
    }
    return;
  }

  const message = SCENARIO === 'cold' ? coldQuery() : 'how many colleges do you have?';
  const cookieId = randHex(32);
  const res = http.post(`${BASE}/api/ai-chat`, JSON.stringify({ message }), {
    headers: guestHeaders(cookieId),
    tags: { scenario: SCENARIO },
  });

  const cache = String(res.headers['X-Tru-Ai-Cache'] || res.headers['X-TRU-AI-CACHE'] || '').toUpperCase();
  if (cache === 'HIT') cacheHit.add(1);
  else if (cache === 'MISS') cacheMiss.add(1);
  else if (cache === 'COALESCED') cacheCoalesced.add(1);
  else if (cache === 'BYPASS') cacheBypass.add(1);

  if (res.status === 200) {
    status200.add(1);
    latencyOk.add(res.timings.duration);
  } else if (res.status === 429) {
    status429.add(1);
  } else {
    statusOther.add(1);
  }

  check(res, {
    'status is 200 or 429': (r) => r.status === 200 || r.status === 429,
    '200 responses include an answer': (r) => r.status !== 200 || String(r.body || '').includes('"answer"'),
  });
  sleep(0.05);
}

export function handleSummary(data) {
  const m = data.metrics || {};
  const pick = (name, field) => (m[name] && m[name].values ? m[name].values[field] : undefined);
  const summary = {
    scenario: SCENARIO,
    vus: SCENARIO === 'ratelimit' ? 1 : VUS,
    duration: SCENARIO === 'ratelimit' ? '6 iterations' : DURATION,
    http_reqs: pick('http_reqs', 'count'),
    http_req_failed_rate: pick('http_req_failed', 'rate'),
    duration_ms: {
      avg: round(pick('http_req_duration', 'avg')),
      p50: round(pick('http_req_duration', 'med')),
      p95: round(pick('http_req_duration', 'p(95)')),
      p99: round(pick('http_req_duration', 'p(99)')),
      max: round(pick('http_req_duration', 'max')),
    },
    ok_latency_ms: {
      avg: round(pick('tru_latency_ok_ms', 'avg')),
      p50: round(pick('tru_latency_ok_ms', 'med')),
      p95: round(pick('tru_latency_ok_ms', 'p(95)')),
      p99: round(pick('tru_latency_ok_ms', 'p(99)')),
    },
    status: {
      s200: pick('tru_status_200', 'count') || 0,
      s429: pick('tru_status_429', 'count') || 0,
      other: pick('tru_status_other', 'count') || 0,
    },
    cache: {
      hit: pick('tru_cache_hit', 'count') || 0,
      miss: pick('tru_cache_miss', 'count') || 0,
      coalesced: pick('tru_cache_coalesced', 'count') || 0,
      bypass: pick('tru_cache_bypass', 'count') || 0,
    },
  };
  return {
    stdout: `\nTRU_AI_LOAD_SUMMARY ${JSON.stringify(summary, null, 2)}\n`,
    [`/tmp/opencode/k6-${SCENARIO}-summary.json`]: JSON.stringify(summary, null, 2),
  };
}

function round(v) {
  return typeof v === 'number' ? Math.round(v * 100) / 100 : v;
}
