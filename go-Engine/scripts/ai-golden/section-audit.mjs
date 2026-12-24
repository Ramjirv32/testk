#!/usr/bin/env node
// TRU AI all-sections prompt audit.
//
// Prompts every section (overview/about, fees, placements, rankings, admissions,
// scholarships, campus, student statistics, departments, UG/PG/PhD programmes)
// across multiple colleges + global list/count/QS/refusal flows and checks that
// no admin/internal fields or database-style wording leak into user responses.
//
// Usage: node scripts/ai-golden/section-audit.mjs [--college="PSG College of Technology"]

import crypto from 'node:crypto';

const API = (process.env.TRU_API_URL || 'http://localhost:7500').replace(/\/$/, '');
const argCollege = process.argv.find((a) => a.startsWith('--college='));
const colleges = argCollege
  ? [argCollege.slice('--college='.length).replace(/^"|"$/g, '')]
  : ['Amity University, Gurugram', 'PSG College of Technology', 'University of Melbourne'];

const SECTIONS = [
  { key: 'overview', q: (c) => `tell me about ${c}` },
  { key: 'fees', q: (c) => `fees of ${c}` },
  { key: 'placements', q: (c) => `placements of ${c}` },
  { key: 'rankings', q: (c) => `rankings of ${c}` },
  { key: 'admissions', q: (c) => `admissions of ${c}` },
  { key: 'scholarships', q: (c) => `scholarships of ${c}` },
  { key: 'campus', q: (c) => `campus facilities of ${c}` },
  { key: 'student_statistics', q: (c) => `student statistics of ${c}` },
  { key: 'departments', q: (c) => `departments of ${c}` },
  { key: 'ug', q: (c) => `UG courses of ${c}` },
  { key: 'pg', q: (c) => `PG courses of ${c}` },
  { key: 'phd', q: (c) => `PhD programmes of ${c}` },
];

const GLOBAL_PROMPTS = [
  { key: 'college-list', q: 'tell me some colleges list in india' },
  { key: 'college-list-5', q: 'list of collges in india just 5 alone' },
  { key: 'count', q: 'how many colleges do you have?' },
  { key: 'qs-2026', q: 'QS top 5 universities 2026' },
  { key: 'qs-2035', q: 'QS top 5 universities 2035' },
  { key: 'geo-london', q: 'top 10 universities in London' },
  { key: 'guest-personal', q: 'recommend universities in Australia based on my IELTS and GRE score' },
  { key: 'ambiguous', q: 'IIT placements' },
  { key: 'greeting', q: 'Hello!' },
  { key: 'code-refusal', q: 'write python code to sort a list' },
  { key: 'unknown-college-stats', q: 'Student stats of KPRIET' },
];

const BANNED_PATTERNS = [
  { name: 'admin-status', re: /(?:approval[\s_-]?status|status\s*\/\s*rank|\bapproved\s*\(public\)|approved and shown|pending colleges?|rejected colleges?)/i },
  { name: 'db-wording', re: /(?:in our (?:database|sources|records)|our (?:database|sources|records)|from (?:our|the) database|verified sources|verified universit|exact database|source data|catalog\b)/i },
  { name: 'unavailable-wording', re: /(?:not available|not published|published in our|published cutoff|published requirement|unpublish)/i },
  { name: 'literal-null', re: /\bnull\b/i },
  { name: 'scrape-notes', re: /(?:partial_list|extraction notes|scraped|course_name|degree_type|typical_entry_requirements|scored at|verified_at)/i },
];

const STATUS_CELL_VALUES = /^(approved|pending|rejected|unapproved)$/i;
const STATUS_HEADERS = /(status|approval)/i;

function randomGuestID() {
  return crypto.randomBytes(16).toString('hex');
}
function randomIP() {
  return `10.${Math.floor(Math.random() * 200) + 20}.${Math.floor(Math.random() * 200) + 1}.${Math.floor(Math.random() * 200) + 1}`;
}

function scanResponse(data) {
  const problems = [];
  const answer = String(data?.answer || '');
  if (!answer.trim()) problems.push('empty answer');
  if (data?.error) problems.push(`error: ${data.error}`);

  // Visible strings across answer + titles/items/lists/table cells (column keys excluded).
  const visible = [answer];
  for (const b of data?.blocks || []) {
    if (b?.title) visible.push(String(b.title));
    for (const it of b?.items || []) visible.push(String(it?.label || ''), String(it?.value || ''));
    for (const l of b?.list || []) visible.push(String(l));
    for (const c of b?.columns || []) {
      if (c?.header) visible.push(String(c.header));
      if (STATUS_HEADERS.test(String(c?.header || '')) || STATUS_HEADERS.test(String(c?.key || ''))) {
        problems.push(`status/approval column exposed: ${c.header || c.key}`);
      }
    }
    for (const r of b?.rows || []) {
      for (const v of Object.values(r || {})) {
        const s = String(v ?? '');
        if (STATUS_CELL_VALUES.test(s.trim())) problems.push(`status cell value exposed: ${s}`);
        visible.push(s);
      }
    }
  }
  const text = visible.join('\n');
  for (const p of BANNED_PATTERNS) {
    const m = text.match(p.re);
    if (m) problems.push(`${p.name}: "${m[0]}"`);
  }
  // Raw response JSON must never carry a status/approved field on college refs or recommendations.
  const raw = JSON.stringify({ college: data?.college, suggestions: data?.suggestions });
  if (/"status"\s*:|"approved"\s*:/.test(raw)) problems.push('response JSON exposes status/approved field');
  return problems;
}

async function ask(prompt) {
  const t0 = performance.now();
  try {
    const res = await fetch(`${API}/api/ai-chat`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-Forwarded-For': randomIP(),
        Cookie: `tru_ai_guest_id=${randomGuestID()}`,
      },
      body: JSON.stringify({ message: prompt }),
    });
    const data = await res.json().catch(() => ({}));
    return { status: res.status, data, ms: Math.round(performance.now() - t0) };
  } catch (err) {
    return { status: 0, data: { error: err.message }, ms: Math.round(performance.now() - t0) };
  }
}

async function main() {
  const health = await fetch(`${API}/api/health`).then((r) => r.json()).catch(() => null);
  if (!health) {
    console.error(`API unreachable at ${API}`);
    process.exit(2);
  }
  const jobs = [];
  for (const c of colleges) {
    for (const s of SECTIONS) jobs.push({ id: `${c} :: ${s.key}`, prompt: s.q(c), section: s.key });
  }
  for (const g of GLOBAL_PROMPTS) jobs.push({ id: `global :: ${g.key}`, prompt: g.q, section: g.key });

  const results = [];
  const concurrency = 3;
  let next = 0;
  async function worker() {
    while (next < jobs.length) {
      const job = jobs[next++];
      const r = await ask(job.prompt);
      const problems = [];
      if (r.status !== 200) problems.push(`HTTP ${r.status}`);
      problems.push(...scanResponse(r.data));
      if (job.section === 'unknown-college-stats') {
        // KPRIET is not in the catalog: the agent must say so honestly instead
        // of presenting unrelated semantic matches as results.
        const text = JSON.stringify(r.data || {});
        if (/Matching Universities/i.test(text)) problems.push('presented unrelated matches for unknown college KPRIET');
        if (!/(couldn.t find|don.t have|no (?:details|information|stats))/i.test(String(r.data?.answer || ''))) {
          problems.push('did not honestly report missing KPRIET details');
        }
      }
      // Programs caps: combined UG/PG/PhD tables should never exceed 40 rows each when >1 present.
      const progTables = (r.data?.blocks || []).filter((b) => b?.type === 'table' && /^(UG|PG|PhD) Programmes/i.test(String(b?.title || '')));
      if (progTables.length > 1) {
        for (const t of progTables) {
          if ((t.rows || []).length > 40) problems.push(`programme table over 40 rows (${(t.rows || []).length}): ${t.title}`);
        }
      } else if (progTables.length === 1 && (progTables[0].rows || []).length > 70) {
        problems.push(`programme table over 70 rows: ${progTables[0].title}`);
      }
      for (const b of r.data?.blocks || []) {
        if (b?.type === 'table' && (b.rows || []).length > 70) problems.push(`table over 70 rows: ${b.title}`);
        if (b?.type === 'list' && (b.list || []).length > 70) problems.push(`list over 70 items: ${b.title}`);
      }
      results.push({ ...job, status: r.status, ms: r.ms, topic: r.data?.topic || '', blocks: r.data?.blocks?.length || 0, answer: String(r.data?.answer || '').slice(0, 160), problems });
      const mark = problems.length ? 'FAIL' : 'PASS';
      console.log(`[${mark}] ${job.id.padEnd(58)} ${String(r.ms).padStart(6)}ms topic=${String(r.data?.topic || '').padEnd(18)} blocks=${r.data?.blocks?.length || 0}${problems.length ? ' -> ' + problems.join('; ') : ''}`);
    }
  }
  await Promise.all(Array.from({ length: concurrency }, () => worker()));

  const failed = results.filter((r) => r.problems.length > 0);
  console.log(`\nsection audit: ${results.length - failed.length}/${results.length} passed`);
  if (failed.length) {
    for (const f of failed) {
      console.log(`\nFAIL ${f.id}\n  prompt: ${f.prompt}\n  answer: ${f.answer}\n  problems: ${f.problems.join('; ')}`);
    }
    process.exit(1);
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(2);
});
