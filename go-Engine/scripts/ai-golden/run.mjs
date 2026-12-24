#!/usr/bin/env node
// TRU AI golden-prompt contract & shadow comparison runner.
//
// Usage:
//   node scripts/ai-golden/run.mjs                    # run all prompts against the API
//   node scripts/ai-golden/run.mjs --save=/tmp/v2.json
//   node scripts/ai-golden/run.mjs --compare=/tmp/v1.json
//
// Env: TRU_API_URL (default http://localhost:7500)
// Each prompt uses a fresh guest cookie + X-Forwarded-For so the daily guest
// quota/IP ceiling never masks real contract failures during test runs.

import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const API = (process.env.TRU_API_URL || 'http://localhost:7500').replace(/\/$/, '');
const args = process.argv.slice(2);
const saveArg = args.find((a) => a.startsWith('--save='));
const compareArg = args.find((a) => a.startsWith('--compare='));
const onlyArg = args.find((a) => a.startsWith('--only='));
const savePath = saveArg ? saveArg.slice('--save='.length) : '';
const comparePath = compareArg ? compareArg.slice('--compare='.length) : '';
const onlyFilter = onlyArg ? onlyArg.slice('--only='.length) : '';

const prompts = JSON.parse(fs.readFileSync(path.join(__dirname, 'prompts.json'), 'utf8')).filter(
  (p) => !onlyFilter || p.group === onlyFilter || p.id === onlyFilter,
);

function randomGuestID() {
  return crypto.randomBytes(16).toString('hex');
}
function randomIP() {
  return `10.${Math.floor(Math.random() * 250) + 1}.${Math.floor(Math.random() * 250) + 1}.${Math.floor(Math.random() * 250) + 1}`;
}
function percentile(sorted, p) {
  if (!sorted.length) return 0;
  const idx = Math.min(sorted.length - 1, Math.max(0, Math.ceil((p / 100) * sorted.length) - 1));
  return sorted[idx];
}

async function health() {
  try {
    const res = await fetch(`${API}/api/health`);
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

function collectRows(blocks) {
  const rows = [];
  for (const b of blocks || []) {
    if (b && b.type === 'table' && Array.isArray(b.rows)) {
      for (const r of b.rows) rows.push(r);
    }
  }
  return rows;
}

function compilePattern(pattern) {
  // JSON prompts may carry a leading (?i); JS RegExp uses the i flag instead.
  return new RegExp(String(pattern).replace(/^\(\?i\)/, ''), 'i');
}

function validate(prompt, data) {
  const failures = [];
  const exp = prompt.expect || {};
  const answer = typeof data?.answer === 'string' ? data.answer : '';
  const blocks = Array.isArray(data?.blocks) ? data.blocks : [];
  const rows = collectRows(blocks);

  if (!answer.trim()) failures.push('empty answer');
  if (data?.error) failures.push(`error field: ${data.error}`);
  if (exp.answerNotEmpty === false) { /* noop */ }
  if (exp.answerMatches && !compilePattern(exp.answerMatches).test(answer)) {
    failures.push(`answer does not match ${exp.answerMatches}`);
  }
  if (exp.answerRegex && !compilePattern(exp.answerRegex).test(answer)) {
    failures.push(`answer does not match regex ${exp.answerRegex}`);
  }
  if (exp.answerIncludes) {
    for (const s of exp.answerIncludes) {
      if (!answer.includes(s)) failures.push(`answer missing "${s}"`);
    }
  }
  if (typeof exp.minBlocks === 'number' && blocks.length < exp.minBlocks) {
    failures.push(`blocks=${blocks.length} < minBlocks=${exp.minBlocks}`);
  }
  if (typeof exp.maxBlocks === 'number' && blocks.length > exp.maxBlocks) {
    failures.push(`blocks=${blocks.length} > maxBlocks=${exp.maxBlocks}`);
  }
  if (typeof exp.minRows === 'number' && rows.length < exp.minRows) {
    failures.push(`rows=${rows.length} < minRows=${exp.minRows}`);
  }
  if (typeof exp.maxRows === 'number' && rows.length > exp.maxRows) {
    failures.push(`rows=${rows.length} > maxRows=${exp.maxRows}`);
  }
  if (exp.requireDuplicateRank) {
    const ranks = rows.map((r) => String(r.rank ?? ''));
    const dup = ranks.length !== new Set(ranks).size;
    if (!dup) failures.push('expected at least one tied/duplicate rank in rows');
  }
  if (exp.rowsContainField) {
    for (const [field, needle] of Object.entries(exp.rowsContainField)) {
      for (const r of rows) {
        const v = String(r[field] ?? '');
        if (!compilePattern(needle).test(v)) {
          failures.push(`row ${field}="${v}" does not contain ${needle}`);
          break;
        }
      }
    }
  }
  return failures;
}

async function runOne(p) {
  const t0 = performance.now();
  let res;
  let data = {};
  try {
    res = await fetch(`${API}/api/ai-chat`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'X-Forwarded-For': randomIP(),
        Cookie: `tru_ai_guest_id=${randomGuestID()}`,
      },
      body: JSON.stringify({ message: p.prompt }),
    });
    data = await res.json().catch(() => ({}));
  } catch (err) {
    return {
      id: p.id,
      group: p.group,
      ok: false,
      ms: Math.round(performance.now() - t0),
      status: res?.status ?? 0,
      failures: [`request failed: ${err.message}`],
    };
  }
  const ms = Math.round(performance.now() - t0);
  const failures = [];
  if (res.status !== 200) failures.push(`HTTP ${res.status}`);
  failures.push(...validate(p, data));
  const rows = collectRows(data.blocks);
  return {
    id: p.id,
    group: p.group,
    prompt: p.prompt,
    ok: failures.length === 0,
    status: res.status,
    ms,
    cache: res.headers.get('x-tru-ai-cache') || '',
    request_id: res.headers.get('x-request-id') || '',
    topic: data.topic || '',
    blocks: Array.isArray(data.blocks) ? data.blocks.length : 0,
    rows: rows.length,
    answerPreview: String(data.answer || '').slice(0, 140).replace(/\s+/g, ' '),
    failures,
  };
}

function summarize(results) {
  const times = results.map((r) => r.ms).sort((a, b) => a - b);
  const passed = results.filter((r) => r.ok).length;
  const failed = results.length - passed;
  return {
    total: results.length,
    passed,
    failed,
    latency_ms: {
      min: times[0] ?? 0,
      p50: percentile(times, 50),
      p95: percentile(times, 95),
      p99: percentile(times, 99),
      max: times[times.length - 1] ?? 0,
    },
  };
}

async function main() {
  const before = await health();
  if (!before) {
    console.error(`TRU AI API unreachable at ${API}. Start go-Engine first.`);
    process.exit(2);
  }
  console.log(`TRU AI golden run against ${API}`);
  console.log(`health: status=${before.status} ai=${JSON.stringify(before.ai?.status || 'unknown')} breaker=${before.ai?.llm_breaker || '?'} qdrant=${before.ai?.qdrant || '?'}`);
  const shadowBefore = before.ai?.metrics?.shadow || null;

  const results = [];
  for (const p of prompts) {
    const r = await runOne(p);
    results.push(r);
    const mark = r.ok ? 'PASS' : 'FAIL';
    console.log(`[${mark}] ${r.id.padEnd(24)} ${String(r.ms).padStart(5)}ms  cache=${(r.cache || '-').padEnd(9)} topic=${(r.topic || '-').padEnd(16)} blocks=${r.blocks} rows=${r.rows}${r.failures?.length ? '  -> ' + r.failures.join('; ') : ''}`);
  }
  const summary = summarize(results);

  // Give background shadow comparisons a moment to finish, then read metrics.
  if (shadowBefore) {
    await new Promise((r) => setTimeout(r, 1500));
    const after = await health();
    const shadowAfter = after?.ai?.metrics?.shadow;
    if (shadowAfter) {
      console.log(
        `\nshadow compare (RAG_SHADOW): total=${shadowAfter.total} matched=${shadowAfter.matched} mismatched=${shadowAfter.mismatched}` +
          ` match_rate=${Number(shadowAfter.match_rate || 0).toFixed(2)} v1_avg_ms=${shadowAfter.v1_avg_ms} v2_avg_ms=${shadowAfter.v2_avg_ms}` +
          ` (before total=${shadowBefore.total})`,
      );
      if (shadowAfter.total < (shadowBefore.total || 0)) {
        console.log('note: shadow comparison runs asynchronously per v2-handled request; some prompts fell back to legacy.');
      }
    }
  }

  if (comparePath && fs.existsSync(comparePath)) {
    const baseline = JSON.parse(fs.readFileSync(comparePath, 'utf8'));
    const baseMap = new Map((baseline.results || []).map((r) => [r.id, r]));
    console.log(`\nComparison vs ${comparePath}:`);
    for (const r of results) {
      const b = baseMap.get(r.id);
      if (!b) {
        console.log(`  ${r.id}: (not in baseline)`);
        continue;
      }
      const sameTopic = b.topic === r.topic;
      const sameAnswer = b.answerPreview === r.answerPreview; // previews only; full answers not stored
      const delta = r.ms - b.ms;
      console.log(
        `  ${r.id.padEnd(24)} topic: ${b.topic} -> ${r.topic} ${sameTopic ? 'same' : 'CHANGED'} | blocks ${b.blocks}->${r.blocks} | rows ${b.rows}->${r.rows} | latency ${b.ms}ms -> ${r.ms}ms (${delta >= 0 ? '+' : ''}${delta}ms) | preview ${sameAnswer ? 'same' : 'differs'}`,
      );
    }
  }

  console.log('\n' + JSON.stringify(summary, null, 2));
  if (savePath) {
    fs.writeFileSync(savePath, JSON.stringify({ at: new Date().toISOString(), api: API, summary, results }, null, 2));
    console.log(`saved results to ${savePath}`);
  }
  process.exit(summary.failed === 0 ? 0 : 1);
}

main().catch((err) => {
  console.error(err);
  process.exit(2);
});
