#!/usr/bin/env node
// TRU AI authenticated E2E + security verification.
//
// Seeds two synthetic student_profiles (clearly labelled synthetic/local, never
// production data), signs real HS256 JWTs with the server's JWT_SECRET and
// verifies:
//   1. parallel get_student_profile + query_qs_rankings, then evaluate_eligibility
//   2. deterministic eligibility: Eligible (high scores) vs Below Requirement (low scores)
//   3. per-user cache isolation (same question, different users, no cross-leak)
//   4. guest personal query -> safe sign-in prompt, no blocks
//   5. no private identifiers leaked in SSE tool events
//
// Env: TRU_API_URL (default http://localhost:7500)

import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const API = (process.env.TRU_API_URL || 'http://localhost:7500').replace(/\/$/, '');
const ENV_PATH = path.resolve(__dirname, '../../.env');

function loadEnv(key) {
  if (process.env[key]) return process.env[key];
  try {
    const raw = fs.readFileSync(ENV_PATH, 'utf8');
    for (const line of raw.split(/\r?\n/)) {
      const m = line.match(new RegExp(`^\\s*${key}\\s*=\\s*(.*)$`));
      if (m) {
        let v = m[1].trim();
        if ((v.startsWith('"') && v.endsWith('"')) || (v.startsWith("'") && v.endsWith("'"))) v = v.slice(1, -1);
        return v;
      }
    }
  } catch {
    /* ignore */
  }
  return '';
}

const JWT_SECRET = loadEnv('JWT_SECRET');
if (!JWT_SECRET) {
  console.error('JWT_SECRET not found in env or go-Engine/.env');
  process.exit(2);
}

function b64url(input) {
  return Buffer.from(input).toString('base64').replace(/=+$/g, '').replace(/\+/g, '-').replace(/\//g, '_');
}
function signJWT(claims) {
  const header = b64url(JSON.stringify({ alg: 'HS256', typ: 'JWT' }));
  const payload = b64url(JSON.stringify(claims));
  const data = `${header}.${payload}`;
  const sig = crypto.createHmac('sha256', JWT_SECRET).update(data).digest('base64').replace(/=+$/g, '').replace(/\+/g, '-').replace(/\//g, '_');
  return `${data}.${sig}`;
}

function mongoEval(js) {
  return execFileSync('mongosh', ['--quiet', 'tru-main', '--eval', js], { encoding: 'utf8', timeout: 20000 }).trim();
}

function collectRows(blocks) {
  const rows = [];
  for (const b of blocks || []) {
    if (b && b.type === 'table' && Array.isArray(b.rows)) rows.push(...b.rows);
  }
  return rows;
}
function melbourneRow(data) {
  return collectRows(data?.blocks).find((r) => /melbourne/i.test(String(r.university || r.name || '')));
}

function parseSSE(text) {
  const events = [];
  for (const frame of text.replace(/\r\n?/g, '\n').split('\n\n')) {
    if (!frame.trim()) continue;
    let event = 'message';
    const dataLines = [];
    for (const line of frame.split('\n')) {
      if (line.startsWith('event:')) event = line.slice(6).trim();
      else if (line.startsWith('data:')) dataLines.push(line.startsWith('data: ') ? line.slice(6) : line.slice(5));
    }
    const raw = dataLines.join('\n').trim();
    if (!raw) continue;
    let payload = {};
    try {
      payload = JSON.parse(raw);
    } catch {
      payload = { raw };
    }
    events.push({ event, payload });
  }
  return events;
}

async function chatJSON(message, token) {
  const headers = { 'Content-Type': 'application/json', 'X-Forwarded-For': `10.${Math.floor(Math.random() * 200) + 1}.${Math.floor(Math.random() * 200) + 1}.${Math.floor(Math.random() * 200) + 1}` };
  if (token) headers.Authorization = `Bearer ${token}`;
  else headers.Cookie = `tru_ai_guest_id=${crypto.randomBytes(16).toString('hex')}`;
  const t0 = performance.now();
  const res = await fetch(`${API}/api/ai-chat`, { method: 'POST', headers, body: JSON.stringify({ message }) });
  const data = await res.json().catch(() => ({}));
  return { status: res.status, data, cache: res.headers.get('x-tru-ai-cache') || '', ms: Math.round(performance.now() - t0) };
}

const results = [];
function check(name, ok, detail = '') {
  results.push({ name, ok: !!ok, detail });
  console.log(`[${ok ? 'PASS' : 'FAIL'}] ${name}${detail ? ' — ' + detail : ''}`);
}

const suffix = `${Date.now().toString(36)}${crypto.randomBytes(2).toString('hex')}`;
const userA = `e2e_ai_eligible_${suffix}`;
const userB = `e2e_ai_below_${suffix}`;
const userC = `e2e_ai_partial_${suffix}`;
const emailA = `${userA}@example.test`;
const emailB = `${userB}@example.test`;
const QUERY = 'recommend universities in Australia based on my IELTS and GRE score';
// Distinct phrasing for the SSE test so it is an uncached MISS (tool events
// only fire when tools actually run; cached answers emit blocks/done without
// fake progress).
const STREAM_QUERY = 'suggest universities in Australia using my IELTS and GRE score';

function seedProfiles() {
  const js = `
    db.student_profiles.insertMany([
      { user_id: "${userA}", full_name: "TRU AI E2E Synthetic Eligible", country: "Australia", academic: { level: "master", ielts_overall: 7.0, ielts_min_band: 6.5, gre_total: 325, gre_quant: 168, gre_verbal: 157, gpa_score: 8.6, gpa_scale: 10 } },
      { user_id: "${userB}", full_name: "TRU AI E2E Synthetic Below", country: "Australia", academic: { level: "master", ielts_overall: 5.5, ielts_min_band: 5.0, gre_total: 285, gre_quant: 145, gre_verbal: 140, gpa_score: 6.5, gpa_scale: 10 } },
      { user_id: "${userC}", full_name: "TRU AI E2E Synthetic Partial", country: "Australia", academic: { level: "master", ielts_overall: 7.0, ielts_min_band: 6.5 } }
    ]);
    print("seeded");
  `;
  mongoEval(js);
}
function cleanupProfiles() {
  try {
    mongoEval(`print(db.student_profiles.deleteMany({ user_id: { $in: ["${userA}", "${userB}", "${userC}"] } }).deletedCount)`);
  } catch (err) {
    console.error('cleanup warning:', err.message);
  }
}

async function main() {
  const health = await fetch(`${API}/api/health`).then((r) => r.json()).catch(() => null);
  if (!health) {
    console.error(`API unreachable at ${API}`);
    process.exit(2);
  }
  console.log(`TRU AI E2E against ${API} (synthetic local profiles: ${suffix})`);
  seedProfiles();
  try {
    const now = Math.floor(Date.now() / 1000);
    const mk = (uid, email) => signJWT({ user_id: uid, email, role: 'user', exp: now + 3600 });
    const tokenA = mk(userA, emailA);
    const tokenB = mk(userB, emailB);
    const tokenC = mk(userC, `${userC}@example.test`);

    // 1. Eligible user A
    const a1 = await chatJSON(QUERY, tokenA);
    const rowA = melbourneRow(a1.data);
    check('A: authenticated recommendation returns 200', a1.status === 200, `HTTP ${a1.status}, ${a1.ms}ms, cache=${a1.cache}`);
    check('A: eligibility table contains University of Melbourne', !!rowA, rowA ? `status=${rowA.status}` : `rows=${collectRows(a1.data.blocks).length}`);
    check('A: high scores -> Eligible', String(rowA?.status || '').startsWith('Eligible'), `status=${rowA?.status}`);
    check('A: never claims QS rank = eligibility', /QS rank does not imply admission eligibility/i.test(String(rowA?.note || '')), String(rowA?.note || '').slice(0, 120));

    // 2. Same user again -> cache HIT (same response, no cross-user contamination)
    const a2 = await chatJSON(QUERY, tokenA);
    check('A: repeat question served from cache', a2.cache === 'HIT', `cache=${a2.cache}`);
    check('A: cached response still Eligible', String(melbourneRow(a2.data)?.status || '').startsWith('Eligible'), `status=${melbourneRow(a2.data)?.status}`);

    // 3. Different user B (same question) -> isolated cache key, deterministic Below Requirement
    const b1 = await chatJSON(QUERY, tokenB);
    const rowB = melbourneRow(b1.data);
    check('B: same question with different user does not return A cache', b1.cache !== 'HIT' || String(rowB?.status || '') !== String(rowA?.status || ''), `cache=${b1.cache}`);
    check('B: low scores -> Below Requirement', String(rowB?.status || '') === 'Below Requirement', `status=${rowB?.status}`);

    // 4. Partial profile C (IELTS only) -> Eligible based on published IELTS cutoff
    const c1 = await chatJSON(QUERY, tokenC);
    const rowC = melbourneRow(c1.data);
    check('C: partial profile (IELTS only) -> Eligible via published IELTS cutoff', String(rowC?.status || '').startsWith('Eligible'), `status=${rowC?.status}`);
    check('C: note does not fabricate missing GRE/GPA cutoffs', !/fabricat/i.test(String(rowC?.note || '')) && /IELTS/i.test(String(rowC?.note || '')), String(rowC?.note || '').slice(0, 120));

    // 5. Guest personal query -> sign-in prompt, no blocks/profile data
    const guest = await chatJSON(QUERY, '');
    check('Guest personal query -> safe sign-in prompt', guest.status === 200 && /(sign in|log in|login)/i.test(String(guest.data.answer || '')), String(guest.data.answer || '').slice(0, 100));
    check('Guest personal query returns no blocks', !Array.isArray(guest.data.blocks) || guest.data.blocks.length === 0, `blocks=${guest.data.blocks?.length || 0}`);
    check('Guest personal query does not leak profile data', !JSON.stringify(guest.data).includes('Melbourne'), 'no candidate rows');

    // 6. SSE stream: parallel tools + ordering + no private data leak
    const sres = await fetch(`${API}/api/ai-chat/stream`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream', Authorization: `Bearer ${tokenA}` },
      body: JSON.stringify({ message: STREAM_QUERY }),
    });
    const sText = await sres.text();
    const events = parseSSE(sText);
    const names = events.map((e) => `${e.event}:${e.payload.tool_name || ''}`);
    const startIdx = (tool) => events.findIndex((e) => e.event === 'tool_start' && e.payload.tool_name === tool);
    const endIdx = (tool) => events.findIndex((e) => (e.event === 'tool_end' || e.event === 'tool_error') && e.payload.tool_name === tool);
    const profStart = startIdx('get_student_profile');
    const qsStart = startIdx('query_qs_rankings');
    const eligStart = startIdx('evaluate_eligibility');
    const firstEnd = Math.min(...[endIdx('get_student_profile'), endIdx('query_qs_rankings')].filter((i) => i >= 0));
    check('SSE: stream returns 200 text/event-stream', sres.status === 200 && (sres.headers.get('content-type') || '').includes('text/event-stream'), `HTTP ${sres.status}`);
    check('SSE: request_start and done events present', events.some((e) => e.event === 'request_start' && e.payload.request_id) && events.some((e) => e.event === 'done'), `events=${events.length}`);
    check('SSE: profile + QS tools both started before either finished (parallel)', profStart >= 0 && qsStart >= 0 && firstEnd > profStart && firstEnd > qsStart, `starts=${profStart},${qsStart} firstEnd=${firstEnd}`);
    check('SSE: evaluate_eligibility runs after parallel tools start', eligStart > profStart && eligStart > qsStart, `eligStart=${eligStart}`);
    check('SSE: done response has eligibility table', events.some((e) => e.event === 'done' && collectRows(e.payload.response?.blocks).some((r) => /melbourne/i.test(String(r.university || '')))), '');
    check('SSE: no private user id / email / token leaked', !sText.includes(userA) && !sText.includes(emailA) && !sText.includes(tokenA), `events=${names.slice(0, 8).join(',')}`);
  } finally {
    cleanupProfiles();
  }

  const failed = results.filter((r) => !r.ok);
  console.log(`\nE2E summary: ${results.length - failed.length}/${results.length} passed`);
  process.exit(failed.length === 0 ? 0 : 1);
}

main().catch((err) => {
  cleanupProfiles();
  console.error(err);
  process.exit(2);
});
