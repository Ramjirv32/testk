'use client';

import React, { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import {
  AlertTriangle,
  ArrowRight,
  BadgeCheck,
  Briefcase,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  ExternalLink,
  Globe,
  GraduationCap,
  Loader2,
  MapPin,
  LogOut,
  Menu,
  Mic,
  MicOff,
  MoreHorizontal,
  PanelLeft,
  Pencil,
  Plus,
  RotateCw,
  Search,
  Send,
  Sparkles,
  Trash2,
  Trophy,
  Volume2,
  Wallet,
  X,
} from 'lucide-react';
import { API_URL } from '@/lib/config';
import { useAuth } from '@/contexts/AuthContext';
import dynamic from 'next/dynamic';

// Recharts is heavy (~130 KB compressed) and only needed when an answer
// contains a chart block, so load it on demand instead of on /tru-ai boot.
const TruAiChartBlock = dynamic(() => import('./TruAiChartBlock'), { ssr: false });

function safeHttpUrl(raw?: string): string | null {
  if (!raw || typeof raw !== 'string') return null;
  try {
    const u = new URL(raw.trim());
    return u.protocol === 'http:' || u.protocol === 'https:' ? u.toString() : null;
  } catch {
    return null;
  }
}

type Block = {
  type: string;
  section?: string;
  title?: string;
  items?: Array<{ label: string; value: string }>;
  columns?: Array<{ header: string; key: string }>;
  rows?: Array<Record<string, string>>;
  data?: Array<Record<string, any>>;
  xKey?: string;
  series?: Array<{ key: string; name: string }>;
  unit?: string;
  pie?: Array<{ name: string; value: number }>;
  list?: string[];
  recommendations?: RecommendedCollege[];
};

type RecommendedCollege = {
  name: string;
  slug?: string;
  country?: string;
  location?: string;
  qsRank?: number;
};

type OnboardingData = {
  country: string;
  total: number;
  recommendations: RecommendedCollege[];
  answer?: string;
  topic?: string;
  blocks?: Block[];
  suggestions?: CollegeRef[];
};

type OnboardingStage = 'country' | 'searching' | 'recommendations';

type OnboardingState = {
  stage: OnboardingStage;
  country: string;
  data: OnboardingData | null;
};

type CollegeRef = {
  id?: string;
  name: string;
  slug?: string;
  country?: string;
  location?: string;
  status?: string;
};

type ChatResponse = {
  answer: string;
  college?: CollegeRef;
  topic: string;
  notFound?: boolean;
  suggestions?: CollegeRef[];
  blocks?: Block[];
  sources?: Array<{ title: string; url: string; type?: string }>;
};

type Msg = {
  role: 'user' | 'ai';
  text: string;
  blocks?: Block[];
  college?: CollegeRef;
  suggestions?: CollegeRef[];
  topic?: string;
  sources?: ChatResponse['sources'];
  isError?: boolean;
  retryMeta?: { slug?: string; topic?: string };
};

type Session = {
  id: string;
  title: string;
  ts: number;
  lastSlug?: string;
  lastTopic?: string;
  messages: Msg[];
};

const STORAGE_KEY = 'tru-ai-sessions-v1';
const USAGE_KEY = 'tru-ai-guest-usage-v1';
const COUNTRY_KEY = 'tru-ai-country-v1';
const ONBOARDING_KEY = 'tru-ai-onboarding-v1';
const GUEST_LIMIT = 3;
const SEARCH_MIN_MS = 1500;

const SEARCH_LINES = [
  'Looking into that for you…',
  'Checking rankings and highlights…',
  'Preparing your recommendations…',
];

function todayStr(): string {
  return new Date().toISOString().slice(0, 10);
}

const SUGGESTIONS = [
  'Student stats of PSG College of Technology',
  'Placements of Amrita Vishwa Vidyapeetham',
  'NIRF rank of Amrita Vishwa Vidyapeetham',
  'Fees of University of Melbourne',
  'Student stats of KPRIET',
  'How many colleges do you have?',
];

const TOPIC_CARDS = [
  {
    icon: GraduationCap,
    title: 'Scholarships',
    desc: 'Find scholarships at Amrita, Melbourne & more',
    query: 'Scholarships at Amrita Vishwa Vidyapeetham',
  },
  {
    icon: Wallet,
    title: 'Fees & Tuition',
    desc: 'Annual international fees for University of Melbourne',
    query: 'Fees of University of Melbourne',
  },
  {
    icon: Briefcase,
    title: 'Placements',
    desc: 'Average packages and top recruiters at PSG Tech',
    query: 'Placements of PSG College of Technology',
  },
  {
    icon: Trophy,
    title: 'Rankings & Admissions',
    desc: 'Check NIRF & QS ranks for top colleges like Amrita',
    query: 'NIRF rank of Amrita Vishwa Vidyapeetham',
  },
];

const TOPIC_PHRASE: Record<string, string> = {
  student_statistics: 'student stats',
  placements: 'placements',
  fees: 'fees',
  rankings: 'rankings',
  admissions: 'admissions',
  scholarships: 'scholarships',
  campus: 'campus',
  departments: 'departments',
  programs: 'courses',
};

const TOPIC_ANCHOR: Record<string, string> = {
  student_statistics: 'overview',
  placements: 'placements',
  fees: 'fees',
  rankings: 'rankings',
  admissions: 'admissions',
  scholarships: 'scholarships',
  campus: 'campus',
  departments: 'departments',
  programs: 'programs',
  overview: 'overview',
};

const FOLLOWUP_ORDER = ['placements', 'fees', 'rankings', 'student_statistics', 'admissions', 'scholarships'];

const BlockView = memo(function BlockView({ block, onPick }: { block: Block; onPick?: (college: CollegeRef) => void }) {
  if (!block || typeof block !== 'object') return null;
  const heading = block.title ? (
    <h4 style={{ margin: '0 0 10px', fontSize: 15, fontWeight: 800, color: 'var(--secondary, #070642)' }}>
      {block.title}
    </h4>
  ) : null;

  if (block.type === 'college_list') {
    const recs = Array.isArray(block.recommendations)
      ? block.recommendations.filter((r) => r && typeof r === 'object')
      : [];
    if (!recs.length) return null;
    return (
      <div style={{ marginTop: 14 }}>
        {heading}
        <div>
          {recs.map((r, i) => {
            const college: CollegeRef = {
              name: r.name,
              slug: r.slug,
              country: r.country,
              location: r.location,
            };
            const clickable = Boolean(onPick && r.slug);
            const meta = [r.location || null].filter(Boolean).join(' · ');
            return (
              <button
                key={`${r.slug || r.name}-${i}`}
                type="button"
                disabled={!clickable}
                onClick={() => onPick?.(college)}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 12,
                  width: '100%',
                  padding: '11px 4px',
                  border: 'none',
                  borderBottom: '1px solid #f1e9df',
                  background: 'transparent',
                  textAlign: 'left',
                  cursor: clickable ? 'pointer' : 'default',
                }}
              >
                <span
                  style={{
                    width: 30,
                    height: 30,
                    borderRadius: 10,
                    background: '#fef1fb',
                    color: '#9a3197',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    fontSize: 13,
                    fontWeight: 800,
                    flexShrink: 0,
                  }}
                >
                  {i + 1}
                </span>
                <span style={{ flex: 1, minWidth: 0 }}>
                  <span style={{ display: 'block', fontSize: 14.5, fontWeight: 700, color: '#070642' }}>{r.name}</span>
                  {meta ? (
                    <span style={{ display: 'block', marginTop: 2, fontSize: 12, color: '#64748b' }}>{meta}</span>
                  ) : null}
                </span>
                {clickable ? (
                  <span style={{ color: '#9a3197', fontWeight: 800, fontSize: 12.5, flexShrink: 0 }}>Ask →</span>
                ) : null}
              </button>
            );
          })}
        </div>
      </div>
    );
  }

  if (block.type === 'list') {
    if (!block.list?.length) return null;
    const structuredRows = (() => {
      const colonItems = block.list!.filter((s) => /\s—\s|^[^:]{2,45}:\s/.test(s));
      if (colonItems.length < 3 || colonItems.length < block.list!.length * 0.6) {
        return null;
      }
      const parsed: Array<{ group: string; item: string; value: string }> = [];
      for (const raw of block.list!) {
        const line = raw.trim();
        if (!line) continue;
        // Skip redundant "— Category: <same label>" lines from flattened fee breakdowns
        if (/—\s*Category:\s*/i.test(line)) continue;
        const parts = line.split(/\s+—\s+/).map((p) => p.trim()).filter(Boolean);
        if (parts.length >= 2) {
          const last = parts[parts.length - 1];
          const colonIdx = last.indexOf(':');
          let value = last;
          let detailParts = parts.slice(1, -1);
          if (colonIdx > 0 && last[colonIdx + 1] === ' ') {
            const label = last.slice(0, colonIdx).trim();
            value = last.slice(colonIdx + 1).trim();
            if (label && !/^amount$/i.test(label)) {
              detailParts = [...detailParts, label];
            }
          }
          const group = parts[0];
          const item = detailParts.filter((d) => !/^breakdown$/i.test(d)).join(' · ') || group;
          if (value) parsed.push({ group, item, value });
        } else {
          const colonIdx = line.indexOf(': ');
          if (colonIdx > 0) {
            parsed.push({
              group: line.slice(0, colonIdx).trim(),
              item: line.slice(0, colonIdx).trim(),
              value: line.slice(colonIdx + 2).trim(),
            });
          }
        }
      }
      return parsed.length >= 3 ? parsed : null;
    })();

    if (structuredRows) {
      const showItemCol = structuredRows.some((r) => r.item !== r.group);
      return (
        <div style={{ marginTop: 14 }}>
          {heading}
          <div
            className="tru-hide-scrollbar"
            style={{
              overflowX: 'auto',
              maxHeight: 420,
              overflowY: 'auto',
              borderRadius: 12,
              border: '1px solid #e5dcd0',
              background: '#ffffff',
              boxShadow: '0 2px 8px rgba(7, 6, 66, 0.03)',
            }}
          >
            <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
              <thead style={{ position: 'sticky', top: 0, zIndex: 1 }}>
                <tr style={{ background: '#f8f4ee' }}>
                  <th style={{ textAlign: 'left', padding: '10px 13px', fontSize: 11, fontWeight: 700, letterSpacing: 0.5, textTransform: 'uppercase', color: '#64748b', borderBottom: '1px solid #e5dcd0', borderRight: '1px solid #efe7dc', whiteSpace: 'nowrap' }}>
                    Category
                  </th>
                  {showItemCol ? (
                    <th style={{ textAlign: 'left', padding: '10px 13px', fontSize: 11, fontWeight: 700, letterSpacing: 0.5, textTransform: 'uppercase', color: '#64748b', borderBottom: '1px solid #e5dcd0', borderRight: '1px solid #efe7dc' }}>
                      Details
                    </th>
                  ) : null}
                  <th style={{ textAlign: 'left', padding: '10px 13px', fontSize: 11, fontWeight: 700, letterSpacing: 0.5, textTransform: 'uppercase', color: '#64748b', borderBottom: '1px solid #e5dcd0' }}>
                    Value
                  </th>
                </tr>
              </thead>
              <tbody>
                {structuredRows.map((row, ri) => (
                  <tr key={ri} style={{ background: ri % 2 === 1 ? '#fcfaf7' : '#ffffff' }}>
                    <td style={{ padding: '9px 13px', borderBottom: ri < structuredRows.length - 1 ? '1px solid #efe7dc' : 'none', borderRight: '1px solid #efe7dc', color: '#070642', fontWeight: 700, whiteSpace: 'nowrap', verticalAlign: 'top' }}>
                      {row.group}
                    </td>
                    {showItemCol ? (
                      <td style={{ padding: '9px 13px', borderBottom: ri < structuredRows.length - 1 ? '1px solid #efe7dc' : 'none', borderRight: '1px solid #efe7dc', color: '#334155', verticalAlign: 'top', lineHeight: 1.45 }}>
                        {row.item}
                      </td>
                    ) : null}
                    <td style={{ padding: '9px 13px', borderBottom: ri < structuredRows.length - 1 ? '1px solid #efe7dc' : 'none', color: '#1e293b', fontWeight: 600, verticalAlign: 'top', lineHeight: 1.45 }}>
                      {row.value}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      );
    }

    return (
      <div style={{ marginTop: 14 }}>
        {heading}
        <ul style={{ margin: 0, paddingLeft: 18, fontSize: 14, lineHeight: 1.9, color: '#334155' }}>
          {block.list.map((item, i) => (
            <li key={i}>{item}</li>
          ))}
        </ul>
      </div>
    );
  }

  if (block.type === 'stat_cards') {
    if (!block.items?.length) return null;
    const formatStatValue = (label: unknown, raw: unknown) => {
      const s = String(raw ?? '').trim();
      const l = String(label ?? '').toLowerCase();
      if (l.includes('established') || l.includes('founded')) {
        const plain = s.replace(/,/g, '');
        if (/^\d{4}$/.test(plain)) return plain;
      }
      return s;
    };
    return (
      <div style={{ marginTop: 16 }}>
        {heading}
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fit, minmax(150px, 1fr))',
            gap: 10,
          }}
        >
          {block.items.map((item, i) => {
            const val = formatStatValue(item.label, item.value);
            const safeStatUrl = safeHttpUrl(val);
            const isUrl = Boolean(safeStatUrl);
            const isShortKpi = !isUrl && val.length <= 14 && /\d/.test(val);
            return (
              <div
                key={`${item.label}-${i}`}
                style={{
                  background: '#faf7f4',
                  border: '1px solid #f0e6dc',
                  borderRadius: 12,
                  padding: '10px 13px',
                  minWidth: 0,
                  gridColumn: isUrl || val.length > 34 ? 'span 1' : undefined,
                }}
              >
                <div
                  style={{
                    fontSize: 10.5,
                    fontWeight: 700,
                    letterSpacing: 0.55,
                    textTransform: 'uppercase',
                    color: '#94a3b8',
                  }}
                >
                  {item.label}
                </div>
                {safeStatUrl ? (
                  <a
                    href={safeStatUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                    style={{
                      display: 'inline-block',
                      marginTop: 4,
                      fontSize: 13,
                      fontWeight: 600,
                      lineHeight: 1.4,
                      color: '#9a3197',
                      textDecoration: 'underline',
                      textUnderlineOffset: 2,
                      wordBreak: 'break-all',
                    }}
                  >
                    {val.replace(/^https?:\/\//i, '').replace(/\/$/, '')}
                  </a>
                ) : (
                  <div
                    style={{
                      fontSize: isShortKpi ? 17 : 13.5,
                      fontWeight: isShortKpi ? 800 : 600,
                      lineHeight: isShortKpi ? 1.25 : 1.45,
                      color: 'var(--secondary, #070642)',
                      marginTop: 4,
                      overflowWrap: 'anywhere',
                    }}
                  >
                    {val}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      </div>
    );
  }

  if (block.type === 'table') {
    const safeRows = Array.isArray(block.rows) ? block.rows.filter((r) => r && typeof r === 'object') : [];
    const safeCols = Array.isArray(block.columns) ? block.columns.filter((c) => c && typeof c === 'object' && c.key) : [];
    if (!safeRows.length || !safeCols.length) return null;
    const isEmptyCell = (v: unknown) => {
      if (v === null || v === undefined) return true;
      const s = String(v).trim();
      return s === '' || /^(-|—|–|n\/a|na|null|none)$/i.test(s);
    };
    const visibleColumns = safeCols.filter((c) =>
      safeRows.some((row) => !isEmptyCell(row[c.key])),
    );
    if (visibleColumns.length === 0) return null;
    return (
      <div style={{ marginTop: 16 }}>
        {heading}
        <div
          className="tru-hide-scrollbar"
          style={{
            overflowX: 'auto',
            borderRadius: 12,
            border: '1px solid #e5dcd0',
            background: '#ffffff',
            boxShadow: '0 2px 8px rgba(7, 6, 66, 0.03)',
          }}
        >
          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
            <thead>
              <tr style={{ background: '#f8f4ee' }}>
                {visibleColumns.map((c, ci) => (
                  <th
                    key={c.key}
                    style={{
                      textAlign: 'left',
                      padding: '10px 13px',
                      fontSize: 11,
                      fontWeight: 700,
                      letterSpacing: 0.5,
                      textTransform: 'uppercase',
                      color: '#64748b',
                      borderBottom: '1px solid #e5dcd0',
                      borderRight: ci < visibleColumns.length - 1 ? '1px solid #efe7dc' : 'none',
                      whiteSpace: 'nowrap',
                    }}
                  >
                    {c.header}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {safeRows.map((row, ri) => (
                <tr key={ri} style={{ background: ri % 2 === 1 ? '#fcfaf7' : '#ffffff' }}>
                  {visibleColumns.map((c, ci) => {
                    const rawCell = row[c.key];
                    const rawCellStr = rawCell === null || rawCell === undefined ? '' : String(rawCell).trim();
                    const cellVal = rawCellStr === '' || /^null$/i.test(rawCellStr) ? '—' : rawCellStr;
                    const isShort = ci === 0 || cellVal.length <= 16;
                    return (
                      <td
                        key={c.key}
                        style={{
                          padding: '10px 13px',
                          borderBottom: ri < safeRows.length - 1 ? '1px solid #efe7dc' : 'none',
                          borderRight: ci < visibleColumns.length - 1 ? '1px solid #efe7dc' : 'none',
                          color: ci === 0 ? '#070642' : '#334155',
                          fontWeight: ci === 0 ? 700 : 400,
                          lineHeight: 1.45,
                          verticalAlign: 'top',
                          whiteSpace: isShort ? 'nowrap' : 'normal',
                          minWidth: isShort ? undefined : 180,
                          overflowWrap: 'anywhere',
                        }}
                      >
                        {cellVal}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    );
  }

  if (block.type === 'bar_chart' || block.type === 'line_chart' || block.type === 'pie_chart') {
    return <TruAiChartBlock block={block} heading={heading} />;
  }

  return null;
}, (prev, next) => prev.block === next.block);

function loadSessions(): Session[] {
  try {
    const raw = sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter((s) => s && s.id && Array.isArray(s.messages)) : [];
  } catch {
    return [];
  }
}

function groupLabel(ts: number): string {
  const d = new Date(ts);
  const now = new Date();
  const sameDay = d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth() && d.getDate() === now.getDate();
  if (sameDay) return 'TODAY';
  const diffDays = (now.getTime() - d.getTime()) / 86400000;
  if (diffDays < 7) return 'LAST 7 DAYS';
  return 'OLDER';
}

function renderInlineBold(text: string): React.ReactNode {
  const parts = text.split(/(\*\*[^*]+\*\*)/g);
  return parts.map((part, idx) => {
    if (part.startsWith('**') && part.endsWith('**') && part.length > 4) {
      return (
        <strong key={idx} style={{ fontWeight: 700, color: '#070642' }}>
          {part.slice(2, -2)}
        </strong>
      );
    }
    return <React.Fragment key={idx}>{part}</React.Fragment>;
  });
}

type MdTableAlign = 'left' | 'center' | 'right';

function parseMdTableRow(line: string): string[] | null {
  const trimmed = line.trim();
  if (!trimmed || !trimmed.includes('|')) return null;
  const inner = trimmed.replace(/^\|/, '').replace(/\|$/, '');
  const cells = inner.split('|').map((c) => c.trim());
  if (cells.length === 0) return null;
  return cells;
}

function isMdTableSeparator(line: string): boolean {
  const trimmed = line.trim();
  if (!trimmed || !trimmed.includes('-')) return false;
  return /^\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)+\|?$/.test(trimmed) || /^\|?\s*:?-{3,}:?\s*\|?$/.test(trimmed);
}

function looksLikeMdTableRow(line: string): boolean {
  const trimmed = line.trim();
  if (!trimmed || !trimmed.includes('|')) return false;
  if (isMdTableSeparator(trimmed)) return true;
  const cells = parseMdTableRow(trimmed);
  return Boolean(cells && (cells.length >= 2 || (trimmed.startsWith('|') && trimmed.endsWith('|'))));
}

function parseMdTableAlignments(line: string): MdTableAlign[] {
  const cells = parseMdTableRow(line) || [];
  return cells.map((c) => {
    const t = c.trim();
    const left = t.startsWith(':');
    const right = t.endsWith(':');
    if (left && right) return 'center';
    if (right) return 'right';
    return 'left';
  });
}

/** Split markdown text into paragraphs while keeping pipe-table blocks intact. */
function splitParagraphsPreservingTables(text: string): string[] {
  const lines = (text || '').split('\n');
  const out: string[] = [];
  let i = 0;
  while (i < lines.length) {
    const trimmed = lines[i].trim();
    if (!trimmed || /^```/.test(trimmed)) {
      i++;
      continue;
    }
    const nextTrimmed = i + 1 < lines.length ? lines[i + 1].trim() : '';
    const startsTable =
      looksLikeMdTableRow(trimmed) &&
      (isMdTableSeparator(nextTrimmed) || (looksLikeMdTableRow(nextTrimmed) && trimmed.includes('|')));
    if (startsTable) {
      const buf: string[] = [trimmed];
      i++;
      while (i < lines.length && looksLikeMdTableRow(lines[i].trim())) {
        buf.push(lines[i].trim());
        i++;
      }
      out.push(buf.join('\n'));
      continue;
    }
    out.push(trimmed);
    i++;
  }
  return out;
}

function renderMarkdownTable(key: string, headerCells: string[], alignments: MdTableAlign[], bodyRows: string[][]): React.ReactNode {
  const isEmptyMdCell = (v: string | undefined) => {
    const s = (v ?? '').trim();
    return s === '' || /^(-|—|–|n\/a|na|null|none)$/i.test(s);
  };
  const visibleIndices = headerCells
    .map((_, ci) => ci)
    .filter((ci) => bodyRows.some((row) => !isEmptyMdCell(row[ci])));
  if (visibleIndices.length === 0) return null;

  return (
    <div
      key={key}
      style={{
        marginTop: 8,
        marginBottom: 8,
        overflowX: 'auto',
        background: '#fff',
        border: '1px solid #ede6dd',
        borderRadius: 12,
      }}
    >
      <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13.5 }}>
        <thead>
          <tr style={{ background: '#faf6f0', borderBottom: '1px solid #e7ddd0' }}>
            {visibleIndices.map((ci) => (
              <th
                key={ci}
                style={{
                  padding: '8px 10px',
                  textAlign: alignments[ci] || 'left',
                  fontWeight: 700,
                  color: '#070642',
                  whiteSpace: 'nowrap',
                }}
              >
                {renderInlineBold(headerCells[ci])}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {bodyRows.map((row, ri) => (
            <tr
              key={ri}
              style={{ borderBottom: ri < bodyRows.length - 1 ? '1px solid #f4efe8' : 'none' }}
            >
              {visibleIndices.map((ci) => (
                <td
                  key={ci}
                  style={{
                    padding: '7px 10px',
                    textAlign: alignments[ci] || 'left',
                    color: '#1e293b',
                    verticalAlign: 'top',
                  }}
                >
                  {renderInlineBold(row[ci] ?? '')}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function renderRichText(raw: string): React.ReactNode {
  const lines = (raw || '').split('\n');
  const nodes: React.ReactNode[] = [];
  let i = 0;
  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (/^```(?:tru-chart|chart)\s*$/i.test(trimmed)) {
      const jsonLines: string[] = [];
      let j = i + 1;
      let closed = false;
      while (j < lines.length) {
        if (/^```\s*$/.test(lines[j].trim())) {
          closed = true;
          j++;
          break;
        }
        jsonLines.push(lines[j]);
        j++;
      }
      if (!closed) {
        nodes.push(
          <div key={`chart-loading-${i}`} style={{ marginTop: 10, padding: '10px 14px', borderRadius: 12, background: '#faf6f0', border: '1px solid #e7ddd0', fontSize: 13, color: '#64748b' }}>
            Preparing interactive chart...
          </div>,
        );
        i = j;
        continue;
      }
      try {
        const parsed = JSON.parse(jsonLines.join('\n')) as {
          type?: string;
          title?: string;
          data?: Array<Record<string, unknown>>;
          xKey?: string;
          series?: Array<{ key: string; name: string }>;
          unit?: string;
          pie?: Array<{ name: string; value: number }>;
        };
        if (parsed && (parsed.type === 'bar_chart' || parsed.type === 'line_chart' || parsed.type === 'pie_chart')) {
          const chartHeading = parsed.title ? (
            <div style={{ fontSize: 13.5, fontWeight: 800, color: '#070642', marginBottom: 10 }}>
              {parsed.title}
            </div>
          ) : undefined;
          nodes.push(
            <TruAiChartBlock
              key={`tru-chart-${i}`}
              block={{
                type: parsed.type,
                data: parsed.data,
                xKey: parsed.xKey,
                series: parsed.series,
                unit: parsed.unit,
                pie: parsed.pie,
              }}
              heading={chartHeading}
            />,
          );
          i = j;
          continue;
        }
      } catch {
        // Fallback if malformed JSON
      }
      i = j;
      continue;
    }

    if (/^```/.test(trimmed)) {
      i++;
      continue;
    }

    // Render Markdown pipe tables (e.g. "| Category | Students |\n|---|---:|")
    if (looksLikeMdTableRow(trimmed)) {
      const nextTrimmed = i + 1 < lines.length ? lines[i + 1].trim() : '';
      const hasSep = isMdTableSeparator(nextTrimmed);
      const hasNextRow = looksLikeMdTableRow(nextTrimmed);
      if (hasSep || hasNextRow) {
        const headerCells = parseMdTableRow(trimmed) || [];
        let j = i + 1;
        let alignments: MdTableAlign[] = headerCells.map(() => 'left');
        if (hasSep) {
          alignments = parseMdTableAlignments(nextTrimmed);
          j = i + 2;
        }
        const bodyRows: string[][] = [];
        while (j < lines.length) {
          const rt = lines[j].trim();
          if (!rt || isMdTableSeparator(rt)) {
            if (isMdTableSeparator(rt)) {
              j++;
              continue;
            }
            break;
          }
          if (!looksLikeMdTableRow(rt)) break;
          const cells = parseMdTableRow(rt);
          if (!cells || cells.length === 0) break;
          bodyRows.push(cells);
          j++;
        }
        if (headerCells.length > 0 && bodyRows.length > 0) {
          nodes.push(renderMarkdownTable(`md-table-${i}`, headerCells, alignments, bodyRows));
          i = j;
          continue;
        }
      }
    }

    if (!trimmed) {
      nodes.push(<div key={i} style={{ height: 6 }} />);
      i++;
      continue;
    }
    const headingMatch = trimmed.match(/^#{1,4}\s+(.+)$/);
    if (headingMatch) {
      nodes.push(
        <div
          key={i}
          style={{
            fontSize: 15.5,
            fontWeight: 800,
            color: '#070642',
            marginTop: i === 0 ? 0 : 12,
            marginBottom: 4,
            lineHeight: 1.35,
          }}
        >
          {renderInlineBold(headingMatch[1])}
        </div>,
      );
      i++;
      continue;
    }
    const bulletMatch = trimmed.match(/^[-*•]\s+(.+)$/);
    if (bulletMatch) {
      nodes.push(
        <div key={i} style={{ display: 'flex', alignItems: 'flex-start', gap: 9, marginTop: 4, lineHeight: 1.62 }}>
          <span
            style={{
              width: 6,
              height: 6,
              borderRadius: '50%',
              background: '#9a3197',
              marginTop: 9,
              flexShrink: 0,
            }}
          />
          <span style={{ flex: 1, minWidth: 0 }}>{renderInlineBold(bulletMatch[1])}</span>
        </div>,
      );
      i++;
      continue;
    }
    nodes.push(
      <div key={i} style={{ marginTop: i === 0 ? 0 : 4, lineHeight: 1.65 }}>
        {renderInlineBold(line)}
      </div>,
    );
    i++;
  }
  return nodes;
}

function StreamingText({ text, onDone }: { text: string; onDone?: () => void }) {
  const tokens = useMemo(() => text.split(/(\s+)/), [text]);
  const [shown, setShown] = useState(0);
  const doneRef = useRef(false);

  useEffect(() => {
    setShown(0);
    doneRef.current = false;
    if (!tokens.length) return;
    let n = 0;
    const id = setInterval(() => {
      n += 2;
      setShown(Math.min(tokens.length, n));
      if (n >= tokens.length) clearInterval(id);
    }, 24);
    return () => clearInterval(id);
  }, [text, tokens.length]);

  // Signal completion from an effect — never from inside a state updater.
  useEffect(() => {
    if (tokens.length > 0 && shown >= tokens.length && !doneRef.current) {
      doneRef.current = true;
      onDone?.();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shown, tokens.length]);

  const isTyping = shown < tokens.length;
  return (
    <>
      {renderRichText(tokens.slice(0, shown).join(''))}
      {isTyping ? <span className="tru-cursor" aria-hidden /> : null}
    </>
  );
}

function inferBlockSection(b: Block): string {
  if (b.section) return b.section;
  const t = (b.title || '').toLowerCase();
  if (t === 'overview' || t.startsWith('overview')) return 'overview';
  if (t.includes('ranking')) return 'rankings';
  if (t.includes('student') || t.includes('gender ratio') || t.includes('demographic')) return 'student_statistics';
  if (t.includes('placement') || t.includes('recruiter')) return 'placements';
  if (t.includes('fee')) return 'fees';
  if (t.includes('admission') || t.includes('important dates') || t.includes('exam')) return 'admissions';
  if (t.includes('scholarship')) return 'scholarships';
  if (t.includes('campus')) return 'campus';
  if (t.includes('department')) return 'departments';
  if (t.includes('program') || t.startsWith('ug ') || t.startsWith('pg ') || t.startsWith('phd ')) return 'programs';
  return 'other';
}

function detectParagraphSection(line: string): string | null {
  const clean = line.replace(/^[\s*\-•]+/, '').replace(/\*\*/g, '').trim().toLowerCase();
  const colonIdx = clean.indexOf(':');
  const head = (colonIdx > 0 && colonIdx <= 42 ? clean.slice(0, colonIdx) : clean.slice(0, 36)).trim();
  if (head.startsWith('about') || head.startsWith('overview')) return 'overview';
  if (head.startsWith('ranking')) return 'rankings';
  if (head.startsWith('student')) return 'student_statistics';
  if (head.startsWith('placement')) return 'placements';
  if (head.startsWith('fee')) return 'fees';
  if (head.startsWith('admission')) return 'admissions';
  if (head.startsWith('scholarship')) return 'scholarships';
  if (head.startsWith('campus')) return 'campus';
  if (head.startsWith('department')) return 'departments';
  if (head.startsWith('program')) return 'programs';
  return null;
}

function AiMessageView({
  msg,
  streaming,
  loading,
  onFollowup,
  onSuggestion,
  onRetry,
}: {
  msg: Msg;
  streaming: boolean;
  loading: boolean;
  onFollowup: (college: CollegeRef, topic: string) => void;
  onSuggestion: (college: CollegeRef, topic?: string) => void;
  onRetry?: () => void;
}) {
  const blocks = msg.blocks || [];
  const onSuggestionRef = useRef(onSuggestion);
  onSuggestionRef.current = onSuggestion;
  const handlePick = useCallback((college: CollegeRef) => onSuggestionRef.current(college, 'overview'), []);
  const [textDone, setTextDone] = useState(!streaming);
  const [visibleBlocks, setVisibleBlocks] = useState(streaming ? 0 : blocks.length);
  const [copied, setCopied] = useState(false);

  async function copyText() {
    try {
      await navigator.clipboard.writeText(msg.text.replace(/\*\*/g, ''));
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      /* clipboard unavailable */
    }
  }

  useEffect(() => {
    if (!streaming) {
      setTextDone(true);
      setVisibleBlocks(blocks.length);
      return;
    }
    setTextDone(false);
    setVisibleBlocks(0);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [streaming, msg.text, blocks.length]);

  useEffect(() => {
    if (!streaming || !textDone) return;
    if (visibleBlocks >= blocks.length) return;
    const id = setTimeout(() => setVisibleBlocks((n) => Math.min(blocks.length, n + 1)), 320);
    return () => clearTimeout(id);
  }, [streaming, textDone, visibleBlocks, blocks.length]);

  const showActions = !streaming || (textDone && visibleBlocks >= blocks.length);

  // Interleave section paragraphs with their matching blocks when an overview
  // response has multiple labeled sections.
  const interleavedItems = useMemo(() => {
    if (!textDone || blocks.length === 0) return null;
    const paras = splitParagraphsPreservingTables(msg.text);
    const matchedSecs = new Set<string>();
    for (const p of paras) {
      const s = detectParagraphSection(p);
      if (s) matchedSecs.add(s);
    }
    if (matchedSecs.size < 2) return null;

    const used = new Set<number>();
    const out: Array<{ para?: string; blocks: Block[] }> = [];
    for (const p of paras) {
      const sec = detectParagraphSection(p);
      const secBlocks: Block[] = [];
      if (sec) {
        blocks.forEach((b, idx) => {
          if (!used.has(idx) && inferBlockSection(b) === sec) {
            used.add(idx);
            secBlocks.push(b);
          }
        });
      }
      out.push({ para: p, blocks: secBlocks });
    }
    const leftover: Block[] = [];
    blocks.forEach((b, idx) => {
      if (!used.has(idx)) leftover.push(b);
    });
    if (leftover.length > 0) {
      out.push({ blocks: leftover });
    }
    return out;
  }, [textDone, msg.text, blocks]);

  return (
    <div style={{ display: 'flex', gap: 12, contentVisibility: 'auto', containIntrinsicSize: 'auto 320px' } as React.CSSProperties}>
      <div
        style={{
          width: 38,
          height: 38,
          borderRadius: 11,
          flexShrink: 0,
          background: '#ffffff',
          border: '1px solid #ece4da',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          overflow: 'hidden',
          marginTop: 1,
          boxShadow: '0 2px 8px rgba(7, 6, 66, 0.08)',
        }}
      >
        <img
          src="/tru-ai-logo.webp"
          alt="TRU AI"
          style={{ width: '100%', height: '100%', objectFit: 'contain', padding: 2 }}
        />
      </div>
      <div style={{ flex: 1, minWidth: 0 }}>
        {streaming && !textDone ? (
          <div
            style={{
              fontSize: 15,
              lineHeight: 1.7,
              whiteSpace: 'pre-wrap',
              wordBreak: 'break-word',
              color: msg.isError ? '#b91c1c' : '#1e293b',
            }}
          >
            {loading ? renderRichText(msg.text) : <StreamingText text={msg.text} onDone={() => setTextDone(true)} />}
          </div>
        ) : interleavedItems ? (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {interleavedItems.map((group, gi) => (
              <div key={gi} style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                {group.para ? (
                  <div
                    style={{
                      fontSize: 15,
                      lineHeight: 1.7,
                      whiteSpace: 'pre-wrap',
                      wordBreak: 'break-word',
                      color: msg.isError ? '#b91c1c' : '#1e293b',
                    }}
                  >
                    {renderRichText(group.para)}
                  </div>
                ) : null}
                {group.blocks.map((block, bi) => (
                  <BlockView key={`${gi}-${bi}`} block={block} onPick={handlePick} />
                ))}
              </div>
            ))}
          </div>
        ) : (
          <>
            {msg.text.trim() ? (
              <div
                style={{
                  fontSize: 15,
                  lineHeight: 1.7,
                  whiteSpace: 'pre-wrap',
                  wordBreak: 'break-word',
                  color: msg.isError ? '#b91c1c' : '#1e293b',
                }}
              >
                {renderRichText(msg.text)}
              </div>
            ) : null}
            {blocks.slice(0, visibleBlocks).map((block, bi) => (
              <BlockView key={bi} block={block} onPick={handlePick} />
            ))}
          </>
        )}

        {showActions && msg.college?.slug ? (
          <div style={{ marginTop: 12 }}>
            <Link
              href={`/college-details/${msg.college.slug}#${TOPIC_ANCHOR[msg.topic || 'overview'] || 'overview'}`}
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: 6,
                background: '#070642',
                color: '#fff',
                borderRadius: 999,
                padding: '8px 16px',
                fontSize: 13,
                fontWeight: 700,
                textDecoration: 'none',
              }}
            >
              View full profile of {msg.college.name} <ExternalLink size={13} />
            </Link>
          </div>
        ) : null}

        {showActions && msg.college?.slug && msg.topic ? (
          <div style={{ marginTop: 10, display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            {FOLLOWUP_ORDER.filter((t) => t !== msg.topic)
              .slice(0, 3)
              .map((t) => {
                const shortName = (msg.college?.name || '').split(' ').slice(0, 2).join(' ');
                return (
                  <button
                    key={t}
                    type="button"
                    onClick={() => msg.college && onFollowup(msg.college, t)}
                    disabled={loading}
                    style={{
                      border: '1px solid rgba(154,49,151,0.35)',
                      background: '#fff',
                      color: '#9a3197',
                      borderRadius: 999,
                      padding: '7px 13px',
                      fontSize: 12.5,
                      fontWeight: 600,
                      cursor: loading ? 'default' : 'pointer',
                      opacity: loading ? 0.6 : 1,
                    }}
                  >
                    {TOPIC_PHRASE[t]} of {shortName}
                  </button>
                );
              })}
          </div>
        ) : null}

        {showActions && msg.suggestions?.length ? (
          <div style={{ marginTop: 10, display: 'flex', flexWrap: 'wrap', gap: 8 }}>
            {msg.suggestions.map((s, si) => (
              <button
                key={`${s.slug || si}-${si}`}
                type="button"
                onClick={() => onSuggestion(s, msg.topic)}
                style={{
                  border: '1px solid rgba(154,49,151,0.35)',
                  background: '#fff',
                  color: '#9a3197',
                  borderRadius: 999,
                  padding: '7px 13px',
                  fontSize: 13,
                  fontWeight: 600,
                  cursor: 'pointer',
                }}
              >
                {s.name}
                {s.country ? ` · ${s.country}` : ''}
              </button>
            ))}
          </div>
        ) : null}

        {showActions && msg.sources?.length ? (
          <div
            style={{
              marginTop: 14,
              background: '#fff',
              border: '1px solid #ece4da',
              borderRadius: 14,
              padding: '12px 14px',
              overflowX: 'auto',
            }}
          >
            <div style={{ fontSize: 13, fontWeight: 700, color: '#070642', marginBottom: 8 }}>
              Sources ({msg.sources.length})
            </div>
            <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
              <thead>
                <tr style={{ borderBottom: '1px solid #ede6dd', color: '#64748b', textAlign: 'left' }}>
                  <th style={{ padding: '6px 8px 6px 0', fontWeight: 700 }}>Source Name</th>
                  <th style={{ padding: '6px 0 6px 8px', fontWeight: 700, textAlign: 'right', width: 120 }}>Link</th>
                </tr>
              </thead>
              <tbody>
                {msg.sources.map((s, si) => {
                  const safeUrl = safeHttpUrl(s.url);
                  return (
                    <tr key={`${s.title}-${si}`} style={{ borderBottom: si < msg.sources!.length - 1 ? '1px solid #f4efe8' : 'none' }}>
                      <td style={{ padding: '7px 8px 7px 0', color: '#1e293b', fontWeight: 500 }}>
                        {s.title}
                      </td>
                      <td style={{ padding: '7px 0 7px 8px', textAlign: 'right', whiteSpace: 'nowrap' }}>
                        {safeUrl ? (
                          <a
                            href={safeUrl}
                            target="_blank"
                            rel="noopener noreferrer"
                            style={{
                              display: 'inline-flex',
                              alignItems: 'center',
                              gap: 5,
                              background: '#faf4ec',
                              border: '1px solid #e2d5c5',
                              color: '#9a3197',
                              borderRadius: 8,
                              padding: '4px 10px',
                              fontSize: 12,
                              fontWeight: 700,
                              textDecoration: 'none',
                            }}
                          >
                            View Link <ExternalLink size={12} />
                          </a>
                        ) : (
                          <span style={{ fontSize: 12, color: '#64748b' }}>Unavailable</span>
                        )}
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        ) : null}

        {showActions ? (
          <div style={{ marginTop: 8, display: 'flex', alignItems: 'center', gap: 10 }}>
            {!msg.isError ? (
              <button
                type="button"
                onClick={copyText}
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: 5,
                  border: 'none',
                  background: 'transparent',
                  color: copied ? '#047857' : '#64748b',
                  fontSize: 12,
                  fontWeight: 600,
                  cursor: 'pointer',
                  padding: '2px 4px',
                }}
              >
                {copied ? <Check size={13} /> : <Copy size={13} />} {copied ? 'Copied' : 'Copy'}
              </button>
            ) : onRetry ? (
              <button
                type="button"
                onClick={onRetry}
                disabled={loading}
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: 5,
                  border: '1px solid #fecaca',
                  background: '#fef2f2',
                  color: '#b91c1c',
                  borderRadius: 999,
                  fontSize: 12,
                  fontWeight: 700,
                  cursor: loading ? 'default' : 'pointer',
                  padding: '4px 10px',
                }}
              >
                <RotateCw size={12} /> Retry
              </button>
            ) : null}
          </div>
        ) : null}
      </div>
    </div>
  );
}

const obBadgeStyle: React.CSSProperties = {
  width: 28,
  height: 28,
  borderRadius: 9,
  background: '#070642',
  color: '#fff',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  fontSize: 13,
  fontWeight: 800,
};
const obH1Style: React.CSSProperties = {
  margin: '14px 0 0',
  fontSize: 'clamp(27px, 5vw, 36px)',
  lineHeight: 1.18,
  fontWeight: 800,
  color: '#070642',
  letterSpacing: -0.4,
};
const obSubStyle: React.CSSProperties = {
  margin: '10px 0 0',
  fontSize: 15,
  color: '#64748b',
  lineHeight: 1.65,
  maxWidth: 520,
};
const obChipStyle: React.CSSProperties = {
  border: '1px solid rgba(154,49,151,0.35)',
  background: '#fff',
  color: '#9a3197',
  borderRadius: 999,
  padding: '7px 14px',
  fontSize: 13,
  fontWeight: 700,
  cursor: 'pointer',
};
const obPrimaryBtnStyle: React.CSSProperties = {
  flex: '1 1 200px',
  display: 'inline-flex',
  alignItems: 'center',
  justifyContent: 'center',
  gap: 8,
  background: 'linear-gradient(135deg, #070642, #9a3197)',
  color: '#fff',
  border: 'none',
  borderRadius: 14,
  padding: '15px 22px',
  fontSize: 15.5,
  fontWeight: 800,
  cursor: 'pointer',
  boxShadow: '0 10px 24px rgba(7,6,66,0.18)',
};
const obGhostBtnStyle: React.CSSProperties = {
  border: '1px solid #e2d6c8',
  background: '#fff',
  color: '#64748b',
  borderRadius: 14,
  padding: '15px 18px',
  fontSize: 13.5,
  fontWeight: 700,
  cursor: 'pointer',
  flexShrink: 0,
};

function GuestOnboarding({
  stage,
  countries,
  countryInput,
  countryError,
  countrySuggestions,
  countryChoice,
  data,
  searchError,
  onInputChange,
  onSubmitCountry,
  onPickCountry,
  onRetry,
  onStartChat,
  onPickCollege,
  onChangeCountry,
}: {
  stage: OnboardingStage;
  countries: string[];
  countryInput: string;
  countryError: string;
  countrySuggestions: string[];
  countryChoice: string;
  data: OnboardingData | null;
  searchError: string;
  onInputChange: (v: string) => void;
  onSubmitCountry: () => void;
  onPickCountry: (c: string) => void;
  onRetry: () => void;
  onStartChat: () => void;
  onPickCollege: (r: RecommendedCollege) => void;
  onChangeCountry: () => void;
}) {
  const [lineIdx, setLineIdx] = useState(0);
  const [menuOpen, setMenuOpen] = useState(false);
  const dropdownRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (stage !== 'searching' || searchError) return;
    setLineIdx(0);
    const id = setInterval(() => setLineIdx((i) => (i + 1) % SEARCH_LINES.length), 900);
    return () => clearInterval(id);
  }, [stage, searchError]);

  useEffect(() => {
    if (!menuOpen) return;
    const handleOutside = (e: MouseEvent) => {
      if (dropdownRef.current && !dropdownRef.current.contains(e.target as Node)) {
        setMenuOpen(false);
      }
    };
    document.addEventListener('mousedown', handleOutside);
    return () => document.removeEventListener('mousedown', handleOutside);
  }, [menuOpen]);

  const filteredCountries = useMemo(() => {
    const q = countryInput.trim().toLowerCase();
    const list = q
      ? countries.filter((c) => c.toLowerCase().includes(q))
      : countries;
    return list.slice(0, 40);
  }, [countries, countryInput]);

  return (
    <div
      className="tru-popup-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label="Enter your country"
      onClick={(e) => {
        if (e.target === e.currentTarget) onStartChat();
      }}
      style={{
        position: 'fixed',
        inset: 0,
        zIndex: 60,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        padding: '16px',
        background: 'rgba(7, 6, 66, 0.22)',
      }}
    >
      <div
        className="tru-popup-in-ltr tru-onboarding"
        style={{
          width: '100%',
          maxWidth: stage === 'recommendations' ? 540 : 440,
          maxHeight: 'min(90dvh, 720px)',
          borderRadius: 20,
          display: 'flex',
          flexDirection: 'column',
          position: 'relative',
          overflow: stage === 'country' ? 'visible' : 'hidden',
          background: '#ffffff',
          border: '1px solid rgba(7, 6, 66, 0.06)',
          boxShadow: '0 24px 64px rgba(7, 6, 66, 0.18), 0 4px 16px rgba(154, 49, 151, 0.06)',
        }}
      >
        <div
          key={stage}
          className="tru-slide-ltr"
          style={{
            width: '100%',
            padding: stage === 'country' ? '34px 28px 30px' : '28px 26px 24px',
            overflowY: 'visible',
          }}
        >
          {stage === 'country' ? (
            <div>
              {/* Clean centered icon badge matching requested design */}
              <div style={{ display: 'flex', justifyContent: 'center' }}>
                <span
                  style={{
                    width: 48,
                    height: 48,
                    borderRadius: 14,
                    background: '#f5edff',
                    color: '#9a3197',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                  }}
                >
                  <MapPin size={23} />
                </span>
              </div>

              <h1
                style={{
                  margin: '18px 0 0',
                  textAlign: 'center',
                  fontSize: 24,
                  fontWeight: 800,
                  color: '#070642',
                  letterSpacing: -0.3,
                  lineHeight: 1.25,
                }}
              >
                Enter your country
              </h1>
              <p
                style={{
                  margin: '6px 0 0',
                  textAlign: 'center',
                  fontSize: 13.5,
                  color: '#64748b',
                  lineHeight: 1.5,
                }}
              >
                Where are you studying from?
              </p>

              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  setMenuOpen(false);
                  onSubmitCountry();
                }}
                style={{ marginTop: 24 }}
              >
                <label
                  htmlFor="tru-country-input"
                  style={{
                    display: 'block',
                    fontSize: 12.5,
                    fontWeight: 600,
                    color: '#334155',
                    marginBottom: 7,
                  }}
                >
                  Country
                </label>
                <div ref={dropdownRef} style={{ position: 'relative' }}>
                  <div
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 10,
                      width: '100%',
                      borderRadius: 12,
                      border: menuOpen ? '1.5px solid #9a3197' : '1.5px solid #e2e8f0',
                      background: '#ffffff',
                      padding: '0 12px',
                      height: 46,
                      boxShadow: menuOpen ? '0 0 0 3px rgba(154,49,151,0.10)' : 'none',
                      transition: 'border-color 160ms ease, box-shadow 160ms ease',
                    }}
                  >
                    <Globe size={17} style={{ color: '#94a3b8', flexShrink: 0 }} />
                    <input
                      id="tru-country-input"
                      autoFocus
                      autoComplete="off"
                      value={countryInput}
                      onFocus={() => setMenuOpen(true)}
                      onChange={(e) => {
                        onInputChange(e.target.value);
                        setMenuOpen(true);
                      }}
                      placeholder="Type your country... e.g., India"
                      style={{
                        flex: 1,
                        minWidth: 0,
                        border: 'none',
                        background: 'transparent',
                        fontSize: 14,
                        fontWeight: 500,
                        color: '#070642',
                        outline: 'none',
                      }}
                    />
                    <button
                      type="button"
                      aria-label="Toggle country list"
                      onClick={() => setMenuOpen((o) => !o)}
                      style={{
                        border: 'none',
                        background: 'transparent',
                        padding: 4,
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'center',
                        color: '#64748b',
                        cursor: 'pointer',
                        transform: menuOpen ? 'rotate(180deg)' : 'rotate(0deg)',
                        transition: 'transform 160ms ease',
                      }}
                    >
                      <ChevronDown size={17} />
                    </button>
                  </div>

                  {menuOpen && filteredCountries.length > 0 ? (
                    <div
                      role="listbox"
                      style={{
                        position: 'absolute',
                        top: 'calc(100% + 6px)',
                        left: 0,
                        right: 0,
                        zIndex: 30,
                        maxHeight: 210,
                        overflowY: 'auto',
                        background: '#ffffff',
                        border: '1px solid #e2e8f0',
                        borderRadius: 12,
                        boxShadow: '0 14px 36px rgba(7, 6, 66, 0.14)',
                        padding: 5,
                      }}
                    >
                      {filteredCountries.map((c) => {
                        const active = c.toLowerCase() === countryInput.trim().toLowerCase();
                        return (
                          <button
                            key={c}
                            type="button"
                            role="option"
                            aria-selected={active}
                            onMouseDown={(e) => {
                              e.preventDefault();
                              onInputChange(c);
                              setMenuOpen(false);
                            }}
                            style={{
                              width: '100%',
                              display: 'flex',
                              alignItems: 'center',
                              justifyContent: 'space-between',
                              padding: '9px 11px',
                              borderRadius: 8,
                              border: 'none',
                              background: active ? '#faf0fc' : 'transparent',
                              color: active ? '#9a3197' : '#0f172a',
                              fontSize: 13.5,
                              fontWeight: active ? 700 : 500,
                              textAlign: 'left',
                              cursor: 'pointer',
                            }}
                          >
                            <span>{c}</span>
                            {active ? <Check size={14} /> : null}
                          </button>
                        );
                      })}
                    </div>
                  ) : null}
                </div>

                {countryError ? (
                  <p style={{ margin: '10px 0 0', fontSize: 12.5, color: '#dc2626', lineHeight: 1.45 }}>
                    {countryError}
                  </p>
                ) : null}

                {countrySuggestions.length > 0 ? (
                  <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 10 }}>
                    {countrySuggestions.slice(0, 4).map((c) => (
                      <button
                        key={c}
                        type="button"
                        onClick={() => {
                          setMenuOpen(false);
                          onPickCountry(c);
                        }}
                        style={{
                          padding: '4px 10px',
                          borderRadius: 999,
                          border: '1px solid #e2e8f0',
                          background: '#f8fafc',
                          color: '#070642',
                          fontSize: 12,
                          fontWeight: 600,
                          cursor: 'pointer',
                        }}
                      >
                        {c}
                      </button>
                    ))}
                  </div>
                ) : null}

                <button
                  type="submit"
                  disabled={!countryInput.trim()}
                  style={{
                    marginTop: 18,
                    width: '100%',
                    height: 46,
                    borderRadius: 12,
                    border: 'none',
                    background: 'linear-gradient(90deg, #8b5c9f 0%, #c85ab5 100%)',
                    color: '#ffffff',
                    fontSize: 14.5,
                    fontWeight: 700,
                    display: 'inline-flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    gap: 8,
                    opacity: countryInput.trim() ? 1 : 0.6,
                    cursor: countryInput.trim() ? 'pointer' : 'default',
                    boxShadow: countryInput.trim() ? '0 8px 20px rgba(154, 49, 151, 0.24)' : 'none',
                    transition: 'opacity 150ms ease, transform 120ms ease',
                  }}
                >
                  Continue <ArrowRight size={17} />
                </button>
              </form>
            </div>
          ) : stage === 'searching' ? (
            <div style={{ textAlign: 'center', display: 'flex', flexDirection: 'column', alignItems: 'center', padding: '14px 4px' }}>
              <img
                src="/tru-ai-thinking.webp"
                alt="Fetching colleges"
                className="tru-mascot-float"
                style={{
                  width: 124,
                  height: 124,
                  objectFit: 'contain',
                  border: 'none',
                  boxShadow: 'none',
                  mixBlendMode: 'multiply',
                }}
              />
              <h1 style={{ margin: '20px 0 0', fontSize: 22, fontWeight: 800, color: '#070642' }}>We are fetching…</h1>
              {searchError ? (
                <>
                  <p style={{ margin: '10px auto 0', maxWidth: 360, fontSize: 13.5, color: '#dc2626', lineHeight: 1.55 }}>
                    {searchError}
                  </p>
                  <div style={{ display: 'flex', gap: 10, marginTop: 20 }}>
                    <button type="button" onClick={onRetry} style={obPrimaryBtnStyle}>
                      <RotateCw size={16} /> Try again
                    </button>
                    <button type="button" onClick={onChangeCountry} style={obGhostBtnStyle}>
                      Change country
                    </button>
                  </div>
                </>
              ) : (
                <>
                  <p key={lineIdx} className="tru-line" style={{ margin: '8px 0 0', fontSize: 14, color: '#64748b', lineHeight: 1.5 }}>
                    {SEARCH_LINES[lineIdx]}
                  </p>
                  <div style={{ display: 'flex', gap: 6, marginTop: 14 }}>
                    {[0, 1, 2].map((d) => (
                      <span
                        key={d}
                        className="tru-dot"
                        style={{ width: 7, height: 7, borderRadius: '50%', background: '#9a3197', animationDelay: `${d * 160}ms` }}
                      />
                    ))}
                  </div>
                </>
              )}
            </div>
          ) : (
            <div>
              <h1 style={{ margin: 0, fontSize: 22, fontWeight: 800, color: '#070642', letterSpacing: -0.2 }}>
                Top colleges in {countryChoice}
              </h1>
              <p style={{ margin: '6px 0 0', fontSize: 13.5, color: '#64748b', lineHeight: 1.5 }}>
                We found {(data?.total ?? 0).toLocaleString()} college{(data?.total ?? 0) === 1 ? '' : 's'} in {countryChoice}. Select one to open it in chat.
              </p>

              <div style={{ marginTop: 12 }}>
                {(data?.recommendations || []).length ? (
                  (data?.recommendations || []).slice(0, 3).map((r, i) => {
                    return (
                      <button
                        key={`${r.slug || r.name}-${i}`}
                        type="button"
                        className="tru-rise"
                        onClick={() => onPickCollege(r)}
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 12,
                          width: '100%',
                          padding: '12px 6px',
                          border: 'none',
                          borderBottom: '1px solid #f1f5f9',
                          background: 'transparent',
                          textAlign: 'left',
                          cursor: 'pointer',
                          animationDelay: `${i * 55}ms`,
                        }}
                      >
                        <span
                          style={{
                            width: 30,
                            height: 30,
                            borderRadius: 9,
                            background: i === 0 ? 'linear-gradient(135deg, #070642, #9a3197)' : '#f5edff',
                            color: i === 0 ? '#fff' : '#9a3197',
                            display: 'flex',
                            alignItems: 'center',
                            justifyContent: 'center',
                            fontSize: 13,
                            fontWeight: 800,
                            flexShrink: 0,
                          }}
                        >
                          {i + 1}
                        </span>
                        <span style={{ flex: 1, minWidth: 0 }}>
                          <span style={{ display: 'block', fontSize: 14.5, fontWeight: 700, color: '#070642', lineHeight: 1.35 }}>
                            {r.name}
                          </span>
                          <span
                            style={{
                              display: 'flex',
                              flexWrap: 'wrap',
                              alignItems: 'center',
                              gap: 8,
                              marginTop: 2,
                              fontSize: 12,
                              color: '#64748b',
                            }}
                          >
                            {r.location ? (
                              <span
                                style={{
                                  display: '-webkit-box',
                                  WebkitLineClamp: 1,
                                  WebkitBoxOrient: 'vertical',
                                  overflow: 'hidden',
                                  maxWidth: '100%',
                                }}
                              >
                                {r.location}
                              </span>
                            ) : null}
                          </span>
                        </span>
                        <ArrowRight size={16} style={{ color: '#9a3197', flexShrink: 0 }} />
                      </button>
                    );
                  })
                ) : (
                  <p style={{ fontSize: 13.5, color: '#64748b', margin: '10px 0 0' }}>
                    No colleges are listed for {countryChoice} yet.
                  </p>
                )}
              </div>

              <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginTop: 18, flexWrap: 'wrap' }}>
                <button type="button" onClick={onStartChat} style={obPrimaryBtnStyle}>
                  Continue to chat <ArrowRight size={16} />
                </button>
                <button type="button" onClick={onChangeCountry} style={obGhostBtnStyle}>
                  Change country
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

const THINKING_MASCOTS = {
  general: { src: '/tru-ai-thinking.webp', label: 'Looking into that for you…' },
  placements: { src: '/tru-ai-thinking-placements.webp', label: 'Looking into placement details…' },
  stats: { src: '/tru-ai-thinking-stats.webp', label: 'Analyzing student statistics…' },
  fees: { src: '/tru-ai-thinking-fees.webp', label: 'Checking fees & scholarships…' },
  rankings: { src: '/tru-ai-thinking-rankings.webp', label: 'Reviewing rankings & highlights…' },
  campus: { src: '/tru-ai-thinking-campus.webp', label: 'Exploring campus & program details…' },
} as const;

type ThinkingMascot = { src: string; label: string };

let lastRandomMascotSrc = '';

function pickLoadingMascot(query: string, explicitTopic?: string): ThinkingMascot {
  const q = `${query || ''} ${explicitTopic || ''}`.toLowerCase();
  if (/(placement|salary|package|recruiter|job|career|internship|\blpa\b|\bctc\b|offer)/.test(q)) {
    return THINKING_MASCOTS.placements;
  }
  if (/(student.?stat|statistic|demographic|gender|ratio|diversity|enrollment|intake)/.test(q)) {
    return THINKING_MASCOTS.stats;
  }
  if (/(fee|tuition|cost|scholarship|stipend|\baid\b|hostel)/.test(q)) {
    return THINKING_MASCOTS.fees;
  }
  if (/(rank|\bnirf\b|\bqs\b|\barwu\b|award|top\s+college)/.test(q)) {
    return THINKING_MASCOTS.rankings;
  }
  if (/(campus|admission|cutoff|entrance|\bjee\b|\btnea\b|\bcat\b|\bgate\b|course|program|department|\bbtech\b|\bmba\b|\bug\b|\bpg\b|\bphd\b|eligib|facilit|library|infrastructure)/.test(q)) {
    return THINKING_MASCOTS.campus;
  }
  const pool = Object.values(THINKING_MASCOTS).filter((m) => m.src !== lastRandomMascotSrc);
  const picked = pool[Math.floor(Math.random() * pool.length)] || THINKING_MASCOTS.general;
  lastRandomMascotSrc = picked.src;
  return { src: picked.src, label: 'Looking into that for you…' };
}

export default function TruAiPage() {
  const { user, logout, isLoading: authLoading } = useAuth();
  const [sessions, setSessions] = useState<Session[]>([]);
  const [activeId, setActiveId] = useState<string | null>(null);
  const [messages, setMessages] = useState<Msg[]>([]);
  const [input, setInput] = useState('');
  const [loading, setLoading] = useState(false);
  const [loadingMascot, setLoadingMascot] = useState<ThinkingMascot>(THINKING_MASCOTS.general);
  const [progressSteps, setProgressSteps] = useState<Array<{ id: string; label: string; status: 'running' | 'done' | 'error'; durationMs?: number; error?: string }>>([]);
  const sendingRef = useRef(false);
  const stopRequestedRef = useRef(false);
  const messagesRef = useRef<Msg[]>([]);
  const sessionsRef = useRef<Session[]>([]);
  useEffect(() => {
    messagesRef.current = messages;
  }, [messages]);
  const [listening, setListening] = useState(false);
  const [micError, setMicError] = useState('');
  const recRef = useRef<any>(null);
  const micBaseInputRef = useRef('');
  const micActiveRef = useRef(false);
  const [search, setSearch] = useState('');
  const [lastSlug, setLastSlug] = useState<string>('');
  const [lastTopic, setLastTopic] = useState<string>('');
  const [streamingIdx, setStreamingIdx] = useState<number | null>(null);
  const [usageCount, setUsageCount] = useState(0);
  const [showLoginModal, setShowLoginModal] = useState(false);
  const [countries, setCountries] = useState<string[]>([]);
  const [countryChoice, setCountryChoice] = useState('');
  const [countryInput, setCountryInput] = useState('');
  const [countryError, setCountryError] = useState('');
  const [countrySuggestions, setCountrySuggestions] = useState<string[]>([]);
  const [onboarding, setOnboarding] = useState<OnboardingState | null>(null);
  const [searchError, setSearchError] = useState('');
  const [hydrated, setHydrated] = useState(false);
  const [pendingAsk, setPendingAsk] = useState<{ text: string; slug?: string; topic?: string } | null>(null);
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [chatSearch, setChatSearch] = useState('');
  const [menuOpenId, setMenuOpenId] = useState<string | null>(null);
  const [renamingId, setRenamingId] = useState<string | null>(null);
  const [renameText, setRenameText] = useState('');
  const [voiceOpen, setVoiceOpen] = useState(false);
  const [voiceMuted, setVoiceMuted] = useState(false);
  const [voiceStatus, setVoiceStatus] = useState<'listening' | 'thinking' | 'speaking' | 'idle'>('idle');
  const [voiceTranscript, setVoiceTranscript] = useState('');
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const lastStreamText = useRef<string>('');
  const voiceRecRef = useRef<any>(null);
  const voiceActiveRef = useRef(false);
  const voiceMutedRef = useRef(false);
  const voicePrevMsgCountRef = useRef(0);
  const voiceStatusRef = useRef(voiceStatus);
  const [showAllChats, setShowAllChats] = useState(false);
  const [totalColleges, setTotalColleges] = useState<number>(0);
  const searchSeqRef = useRef(0);
  const activeIdRef = useRef<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);
  const bottomRef = useRef<HTMLDivElement>(null);
  const chatScrollRef = useRef<HTMLDivElement>(null);
  const serverSyncedUserRef = useRef<string | null>(null);

  useEffect(() => {
    activeIdRef.current = activeId;
  }, [activeId]);

  const userScrolledUpRef = useRef(false);
  const [showJumpBottom, setShowJumpBottom] = useState(false);

  // Preload the (now ~8 KB WebP) topic mascots once the page is loaded and the
  // main thread is idle, so they stay out of the critical first-load path.
  useEffect(() => {
    let cancelled = false;
    let idleId: number | ReturnType<typeof setTimeout> | null = null;
    const preload = () => {
      if (cancelled) return;
      Object.values(THINKING_MASCOTS).forEach((m) => {
        const img = new window.Image();
        img.src = m.src;
      });
    };
    const schedule = () => {
      if (cancelled) return;
      const w = window as typeof window & {
        requestIdleCallback?: (cb: () => void, opts?: { timeout: number }) => number;
      };
      if (typeof w.requestIdleCallback === 'function') {
        idleId = w.requestIdleCallback(preload, { timeout: 3000 });
      } else {
        idleId = setTimeout(preload, 1200);
      }
    };
    if (document.readyState === 'complete') {
      schedule();
    } else {
      window.addEventListener('load', schedule, { once: true });
    }
    return () => {
      cancelled = true;
      window.removeEventListener('load', schedule);
      if (idleId !== null) {
        const w = window as typeof window & { cancelIdleCallback?: (id: number) => void };
        if (typeof w.cancelIdleCallback === 'function' && typeof idleId === 'number') {
          w.cancelIdleCallback(idleId);
        } else {
          clearTimeout(idleId);
        }
      }
    };
  }, []);

  // Track manual scroll-up inside the chat and auto-follow new messages unless
  // the user is reading an earlier part of the conversation.
  useEffect(() => {
    const container = chatScrollRef.current;
    if (!container) return;
    let raf = 0;
    const onScroll = () => {
      if (raf) return;
      raf = requestAnimationFrame(() => {
        raf = 0;
        const dist = container.scrollHeight - (container.scrollTop + container.clientHeight);
        const scrolledUp = dist > 160;
        if (userScrolledUpRef.current !== scrolledUp) {
          userScrolledUpRef.current = scrolledUp;
          setShowJumpBottom(scrolledUp);
        }
      });
    };
    container.addEventListener('scroll', onScroll, { passive: true });
    return () => {
      container.removeEventListener('scroll', onScroll);
      if (raf) cancelAnimationFrame(raf);
    };
  }, []);

  useEffect(() => {
    if (userScrolledUpRef.current) return;
    const container = chatScrollRef.current;
    container?.scrollTo({ top: container.scrollHeight, behavior: 'smooth' });
  }, [messages, loading, streamingIdx]);

  useEffect(() => {
    // Restore this tab's chat session (survives refresh, ends with the tab).
    const loaded = loadSessions();
    setSessions(loaded);
    sessionsRef.current = loaded;
    let hasChat = false;
    if (loaded.length) {
      const latest = [...loaded].sort((a, b) => b.ts - a.ts)[0];
      if (latest.messages.length) {
        hasChat = true;
        setActiveId(latest.id);
        activeIdRef.current = latest.id;
        setMessages(latest.messages);
        messagesRef.current = latest.messages;
        const lastAi = [...latest.messages].reverse().find((m) => m.role === 'ai');
        if (lastAi?.college?.slug) setLastSlug(lastAi.college.slug);
        if (lastAi?.topic && lastAi.topic !== 'overview') setLastTopic(lastAi.topic);
      }
    }
    let savedCountry = '';
    try {
      savedCountry = sessionStorage.getItem(COUNTRY_KEY) || '';
      if (savedCountry) {
        setCountryChoice(savedCountry);
        setCountryInput(savedCountry);
      }
    } catch {
      /* storage unavailable */
    }
    try {
      const raw = localStorage.getItem(USAGE_KEY);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (parsed && parsed.date === todayStr() && typeof parsed.count === 'number') {
          setUsageCount(Math.max(0, parsed.count));
        }
      }
    } catch {
      /* storage unavailable */
    }

    // Guest onboarding: start at the full-screen flow unless this tab already
    // has a chat. Refresh resumes the saved stage instead of flashing the
    // default TRU AI landing.
    if (!hasChat) {
      let savedOnb: Partial<OnboardingState> | null = null;
      try {
        const rawOnb = sessionStorage.getItem(ONBOARDING_KEY);
        if (rawOnb) savedOnb = JSON.parse(rawOnb);
      } catch {
        savedOnb = null;
      }
      if (savedOnb && savedOnb.stage === 'recommendations' && savedOnb.data && Array.isArray(savedOnb.data.recommendations)) {
        const c = savedOnb.country || savedOnb.data.country || savedCountry;
        setOnboarding({ stage: 'recommendations', country: c, data: savedOnb.data });
        if (c) setCountryChoice(c);
      } else if (savedOnb && savedOnb.stage === 'searching' && savedOnb.country) {
        void runSearch(savedOnb.country);
      } else if (savedOnb && savedOnb.stage === 'country') {
        setOnboarding({ stage: 'country', country: '', data: null });
      } else if (savedCountry) {
        // Country chosen in this tab but recommendations weren't saved
        // (e.g. refreshed mid-search): fetch them again.
        void runSearch(savedCountry);
      } else {
        setOnboarding({ stage: 'country', country: '', data: null });
      }
    }
    setHydrated(true);

    fetch(`${API_URL}/api/ai-chat/countries`)
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error('countries'))))
      .then((d: any) => {
        const list = Array.isArray(d) ? d : d?.countries;
        if (typeof d?.total === 'number' && d.total > 0) {
          setTotalColleges(d.total);
        }
        if (Array.isArray(list)) {
          const names = list
            .map((x: any) => (typeof x === 'string' ? x : x?.country || x?.name || ''))
            .filter(Boolean);
          setCountries(names);
          if (!(typeof d?.total === 'number' && d.total > 0)) {
            const sum = list.reduce((acc: number, x: any) => acc + (Number(x?.count) || 0), 0);
            if (sum > 0) setTotalColleges(sum);
          }
        }
      })
      .catch(() => {
        fetch(`${API_URL}/api/countries`)
          .then((r) => (r.ok ? r.json() : null))
          .then((d: any) => {
            if (Array.isArray(d)) {
              setCountries(d.map((x: any) => (typeof x === 'string' ? x : x?.name || x?.id || '')).filter(Boolean));
            }
          })
          .catch(() => {});
      });
  }, []);

  useEffect(() => {
    try {
      sessionStorage.setItem(STORAGE_KEY, JSON.stringify(sessions.slice(0, 30)));
    } catch {
      /* storage unavailable */
    }
  }, [sessions]);

  // Load persistent chat history from MongoDB when logged in (and migrate any
  // unsaved guest chat from this tab into the user's account once).
  useEffect(() => {
    if (authLoading || !user) {
      serverSyncedUserRef.current = null;
      return;
    }
    const uid = String((user as any).id || user.email || 'user');
    if (serverSyncedUserRef.current === uid) return;
    serverSyncedUserRef.current = uid;

    const guestLocal = loadSessions();
    fetch(`${API_URL}/api/ai-chat/sessions`, { credentials: 'include' })
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error('sessions'))))
      .then((d: any) => {
        const remote: Session[] = Array.isArray(d?.sessions)
          ? d.sessions.filter((s: any) => s && s.id && Array.isArray(s.messages))
          : [];
        const byId = new Map<string, Session>();
        for (const s of remote) byId.set(s.id, s);
        const toUpload: Session[] = [];
        for (const local of guestLocal) {
          if (local.messages.length && !byId.has(local.id)) {
            byId.set(local.id, local);
            toUpload.push(local);
          }
        }
        const merged = [...byId.values()].sort((a, b) => b.ts - a.ts).slice(0, 50);
        setSessions((prev) => {
          const localOnly = prev.filter((s) => !byId.has(s.id) && s.messages.length > 0);
          const combined = [...localOnly, ...merged].sort((a, b) => b.ts - a.ts).slice(0, 50);
          sessionsRef.current = combined;
          return combined;
        });
        if (!activeIdRef.current && merged.length && merged[0].messages.length) {
          const latest = merged[0];
          setActiveId(latest.id);
          activeIdRef.current = latest.id;
          setMessages(latest.messages);
          messagesRef.current = latest.messages;
          setLastSlug(latest.lastSlug || '');
          setLastTopic(latest.lastTopic || '');
        }
        for (const s of toUpload) {
          fetch(`${API_URL}/api/ai-chat/sessions`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            credentials: 'include',
            body: JSON.stringify(s),
          }).catch(() => {});
        }
      })
      .catch(() => {
        /* keep local sessionStorage fallback */
      });
  }, [authLoading, user]);

  useEffect(() => {
    if (!hydrated) return;
    try {
      if (onboarding) {
        sessionStorage.setItem(ONBOARDING_KEY, JSON.stringify(onboarding));
      } else {
        sessionStorage.removeItem(ONBOARDING_KEY);
      }
    } catch {
      /* storage unavailable */
    }
  }, [onboarding, hydrated]);

  const isGuest = !authLoading && !user;
  const hasConversation = messages.length > 0;
  const remaining = Math.max(0, GUEST_LIMIT - usageCount);
  const limitReached = isGuest && remaining <= 0;
  const showOnboarding = hydrated && !authLoading && isGuest && onboarding !== null && !limitReached;

  const sortedSessions = useMemo(() => {
    return [...sessions].sort((a, b) => b.ts - a.ts);
  }, [sessions]);
  const recentSessions = useMemo(() => sortedSessions.slice(0, 10), [sortedSessions]);
  const olderSessions = useMemo(() => sortedSessions.slice(10), [sortedSessions]);
  const searchResults = useMemo(() => {
    const q = chatSearch.trim().toLowerCase();
    if (!q) return null;
    return sortedSessions.filter(
      (sn) =>
        sn.title.toLowerCase().includes(q) ||
        sn.messages.some((m) => m.text.toLowerCase().includes(q)),
    );
  }, [chatSearch, sortedSessions]);

  function persistSession(id: string, title: string, msgs: Msg[], slug?: string, topic?: string) {
    const ts = Date.now();
    const existing = sessionsRef.current.find((s) => s.id === id);
    const finalTitle = existing?.title || title;
    const record: Session = { id, title: finalTitle, ts, lastSlug: slug || '', lastTopic: topic || '', messages: msgs };
    const prevList = sessionsRef.current;
    const nextList = existing ? prevList.map((s) => (s.id === id ? record : s)) : [record, ...prevList];
    sessionsRef.current = nextList;
    setSessions((prev) => {
      const prevExisting = prev.find((s) => s.id === id);
      const safeRecord = prevExisting ? { ...record, title: prevExisting.title || finalTitle } : record;
      const out = prevExisting ? prev.map((s) => (s.id === id ? safeRecord : s)) : [safeRecord, ...prev];
      sessionsRef.current = out;
      return out;
    });
    if (user) {
      fetch(`${API_URL}/api/ai-chat/sessions`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify(record),
      }).catch(() => {});
    }
  }

  function newChat() {
    stopRequestedRef.current = false;
    abortRef.current?.abort();
    abortRef.current = null;
    sendingRef.current = false;
    setLoading(false);
    setProgressSteps([]);
    setActiveId(null);
    activeIdRef.current = null;
    setMessages([]);
    messagesRef.current = [];
    setStreamingIdx(null);
    setLastSlug('');
    setLastTopic('');
    setInput('');
    setSidebarOpen(false);
  }

  function openSession(session: Session) {
    stopRequestedRef.current = false;
    abortRef.current?.abort();
    abortRef.current = null;
    sendingRef.current = false;
    setLoading(false);
    setProgressSteps([]);
    setActiveId(session.id);
    activeIdRef.current = session.id;
    setMessages(session.messages);
    messagesRef.current = session.messages;
    setStreamingIdx(null);
    const lastAi = [...session.messages].reverse().find((m) => m.role === 'ai');
    setLastSlug(session.lastSlug || lastAi?.college?.slug || '');
    setLastTopic(session.lastTopic || (lastAi?.topic && lastAi.topic !== 'overview' ? lastAi.topic : ''));
    setSidebarOpen(false);
  }

  function deleteSession(id: string, e: React.MouseEvent) {
    e.stopPropagation();
    setSessions((prev) => prev.filter((s) => s.id !== id));
    if (user) {
      fetch(`${API_URL}/api/ai-chat/sessions/${encodeURIComponent(id)}`, {
        method: 'DELETE',
        credentials: 'include',
      }).catch(() => {});
    }
    if (id === activeId) newChat();
  }

  function renameSession(id: string, title: string) {
    const clean = title.trim().slice(0, 80);
    if (!clean) return;
    setSessions((prev) => {
      const out = prev.map((sn) => (sn.id === id ? { ...sn, title: clean } : sn));
      sessionsRef.current = out;
      return out;
    });
    const rec = sessionsRef.current.find((sn) => sn.id === id);
    if (user && rec) {
      fetch(`${API_URL}/api/ai-chat/sessions`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify(rec),
      }).catch(() => {});
    }
  }

  async function send(rawText: string, opts?: { slug?: string; topic?: string; free?: boolean; retry?: boolean }) {
    const text = rawText.trim();
    if (!text || loading || sendingRef.current) return;
    if (limitReached && (!opts?.free || opts?.retry)) {
      setShowLoginModal(true);
      return;
    }
    sendingRef.current = true;
    stopRequestedRef.current = false;
    lastStreamText.current = '';
    let chargedGuest = false;
    let guestChargeRefunded = false;
    const refundGuestCharge = () => {
      if (!chargedGuest || guestChargeRefunded) return;
      guestChargeRefunded = true;
      setUsageCount((prev) => {
        const next = Math.max(0, prev - 1);
        try {
          localStorage.setItem(USAGE_KEY, JSON.stringify({ date: todayStr(), count: next }));
        } catch {
          /* storage unavailable */
        }
        return next;
      });
    };
    const retryMeta = opts?.slug || opts?.topic ? { slug: opts?.slug, topic: opts?.topic } : undefined;
    // Guest daily limit: 3 free chats per day (onboarding country pick is free).
    // Logging in lifts the limit entirely.
    if (!user && !opts?.free) {
      if (usageCount >= GUEST_LIMIT) {
        sendingRef.current = false;
        return;
      }
      chargedGuest = true;
      const nextCount = usageCount + 1;
      setUsageCount(nextCount);
      try {
        localStorage.setItem(USAGE_KEY, JSON.stringify({ date: todayStr(), count: nextCount }));
      } catch {
        /* storage unavailable */
      }
    }
    const currentMsgs = messagesRef.current;
    let baseMsgs =
      opts?.retry && currentMsgs.length >= 2 && currentMsgs[currentMsgs.length - 1]?.isError && currentMsgs[currentMsgs.length - 2]?.role === 'user'
        ? currentMsgs.slice(0, -1)
        : currentMsgs;
    // A chat holds at most 100 user prompts; the next prompt starts a fresh
    // chat (previous conversation stays saved in History).
    const userTurns = baseMsgs.filter((m) => m.role === 'user').length;
    const freshChat = !opts?.retry && userTurns >= 100;
    if (freshChat) {
      baseMsgs = [];
      setMessages([]);
      messagesRef.current = [];
      setLastSlug('');
      setLastTopic('');
      setActiveId(null);
      activeIdRef.current = null;
    }
    // Send recent user + compact assistant turns (without heavy blocks) so
    // the ReAct agent preserves multi-turn constraints (e.g. "not in india").
    const history = baseMsgs
      .filter((m) => (m.role === 'user' || m.role === 'ai') && !m.isError && m.text.trim() !== '')
      .slice(-8)
      .map((m) => ({
        role: m.role === 'ai' ? 'assistant' : 'user',
        content: m.text.slice(0, 400),
      }));
    const freshNote: Msg[] = freshChat
      ? [{ role: 'ai', text: 'This chat reached 100 prompts, so I started a fresh chat for you. Your previous conversation is saved in History.' } as Msg]
      : [];
    const nextMessages =
      opts?.retry && baseMsgs !== currentMsgs ? baseMsgs : [...freshNote, ...baseMsgs, { role: 'user', text } as Msg];
    setMessages(nextMessages);
    messagesRef.current = nextMessages;
    setInput('');
    setLoadingMascot(pickLoadingMascot(text, opts?.topic));
    setProgressSteps([]);
    setLoading(true);

    const currentActiveId = activeIdRef.current;
    const sessionId = freshChat ? `s-${Date.now()}` : currentActiveId || `s-${Date.now()}`;
    if (!currentActiveId || freshChat) {
      setActiveId(sessionId);
      activeIdRef.current = sessionId;
    }

    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    const uiMessages = [
      ...baseMsgs
        .filter((m) => (m.role === 'user' || m.role === 'ai') && !m.isError && m.text.trim() !== '')
        .slice(-10)
        .map((m, idx) => ({
          id: `h-${idx}-${sessionId}`,
          role: m.role === 'ai' ? 'assistant' : 'user',
          parts: [{ type: 'text', text: m.text.slice(0, 1200) }],
        })),
      {
        id: `u-${Date.now()}`,
        role: 'user',
        parts: [{ type: 'text', text }],
      },
    ];

    const reqBody = JSON.stringify({
      messages: uiMessages,
      message: text,
      sessionId,
      collegeSlug: opts?.slug || (freshChat ? undefined : lastSlug || undefined),
      topic: opts?.topic || undefined,
      history,
    });

    try {
      let res = await fetch('/api/tru-ai/chat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'text/event-stream' },
        credentials: 'include',
        signal: controller.signal,
        body: reqBody,
      });

      let data: (ChatResponse & { error?: string; code?: string }) | null = null;
      const contentType = res.headers.get('content-type') || '';

      if (res.status === 404 || (res.ok && !contentType.includes('text/event-stream'))) {
        // Fallback to Go backend JSON endpoint if Next.js chat route is unavailable.
        res = await fetch(`${API_URL}/api/ai-chat`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          credentials: 'include',
          signal: controller.signal,
          body: reqBody,
        });
      } else if (res.ok && res.body && contentType.includes('text/event-stream')) {
        const reader = res.body.getReader();
        const decoder = new TextDecoder();
        let buf = '';
        let streamedAnswer = '';
        let streamedBlocks: Block[] | undefined;
        let streamedCollege: CollegeRef | undefined;
        let streamedTopic = '';
        let streamedSources: ChatResponse['sources'];
        let streamCancelled = false;

        const toolLabel = (name?: string) => {
          switch (name) {
            case 'run_readonly_sql':
              return 'Querying university database';
            case 'get_college_ui_blocks':
              return 'Loading university details';
            case 'semantic_search_qdrant':
              return 'Searching knowledge base';
            case 'get_student_profile':
              return 'Checking your profile';
            default:
              return name || 'Thinking';
          }
        };

        const handleEvent = (evName: string, rawData: string) => {
          if (rawData === '[DONE]') return;
          let payload: any = {};
          try {
            payload = JSON.parse(rawData);
          } catch {
            return;
          }
          // Vercel AI SDK UIMessageChunk format
          if (payload && typeof payload.type === 'string') {
            if (payload.type === 'tool-input-start' || payload.type === 'tool-input-available') {
              const id = payload.toolCallId || `tc-${payload.toolName}`;
              const label = toolLabel(payload.toolName);
              setProgressSteps((prev) => {
                if (prev.some((p) => p.id === id)) return prev;
                return [...prev, { id, label, status: 'running' }];
              });
            } else if (payload.type === 'tool-output-available') {
              const id = payload.toolCallId;
              setProgressSteps((prev) =>
                prev.map((p) => (p.id === id ? { ...p, status: 'done' } : p)),
              );
              const out = payload.output;
              if (out && typeof out === 'object') {
                if (Array.isArray(out.blocks) && out.blocks.length > 0) streamedBlocks = out.blocks;
                if (out.college) streamedCollege = out.college;
                if (out.topic) streamedTopic = out.topic;
                if (Array.isArray(out.sources) && out.sources.length > 0) streamedSources = out.sources;
              }
            } else if (payload.type === 'tool-output-error') {
              const id = payload.toolCallId || (payload.toolName ? `tc-${payload.toolName}` : '');
              const errText = typeof payload.errorText === 'string' ? payload.errorText : 'Step failed';
              setProgressSteps((prev) => {
                if (id && prev.some((p) => p.id === id)) {
                  return prev.map((p) => (p.id === id ? { ...p, status: 'error', error: errText } : p));
                }
                return [
                  ...prev,
                  {
                    id: id || `err-${Date.now()}`,
                    label: payload.toolName ? `${payload.toolName} failed` : 'Step failed',
                    status: 'error',
                    error: errText,
                  },
                ];
              });
            } else if (payload.type === 'data-tru-blocks') {
              const d = payload.data || {};
              if (Array.isArray(d.blocks) && d.blocks.length > 0) streamedBlocks = d.blocks;
              if (d.college) streamedCollege = d.college;
              if (d.topic) streamedTopic = d.topic;
              if (Array.isArray(d.sources) && d.sources.length > 0) streamedSources = d.sources;
            } else if (payload.type === 'text-delta' && typeof payload.delta === 'string') {
              streamedAnswer += payload.delta;
              lastStreamText.current = streamedAnswer;
              const liveAiMsg: Msg = {
                role: 'ai',
                text: streamedAnswer,
                blocks: streamedBlocks,
                college: streamedCollege,
                topic: streamedTopic || 'general',
                sources: streamedSources,
              };
              const liveList = [...nextMessages, liveAiMsg];
              setMessages(liveList);
              messagesRef.current = liveList;
              setStreamingIdx(nextMessages.length);
            } else if (payload.type === 'error') {
              data = { answer: '', topic: 'general', error: payload.errorText || 'Request failed' };
            }
            return;
          }
          // Legacy Go SSE fallback events
          if (evName === 'tool_start' && payload.tool_call_id) {
            setProgressSteps((prev) => {
              if (prev.some((p) => p.id === payload.tool_call_id)) return prev;
              return [...prev, { id: payload.tool_call_id, label: payload.label || payload.tool_name, status: 'running' }];
            });
          } else if (evName === 'tool_end' && payload.tool_call_id) {
            setProgressSteps((prev) =>
              prev.map((p) => (p.id === payload.tool_call_id ? { ...p, status: 'done', durationMs: payload.duration_ms } : p)),
            );
          } else if (evName === 'tool_error' && payload.tool_call_id) {
            const errText = typeof payload.error === 'string' && payload.error ? payload.error : 'Step failed';
            setProgressSteps((prev) => {
              const exists = prev.some((p) => p.id === payload.tool_call_id);
              if (!exists) {
                return [...prev, { id: payload.tool_call_id, label: payload.label || payload.tool_name || 'Lookup', status: 'error', durationMs: payload.duration_ms, error: errText }];
              }
              return prev.map((p) =>
                p.id === payload.tool_call_id ? { ...p, status: 'error', durationMs: payload.duration_ms, error: errText } : p,
              );
            });
          } else if (evName === 'blocks') {
            if (Array.isArray(payload.blocks)) streamedBlocks = payload.blocks;
            if (payload.college) streamedCollege = payload.college;
            if (payload.topic) streamedTopic = payload.topic;
            if (payload.sources) streamedSources = payload.sources;
          } else if (evName === 'answer_delta' && typeof payload.delta === 'string' && payload.delta.length > 0) {
            streamedAnswer += payload.delta;
          } else if (evName === 'done' && payload.response) {
            data = {
              ...payload.response,
              answer: payload.response.answer || streamedAnswer,
              blocks: payload.response.blocks ?? streamedBlocks,
            };
          } else if (evName === 'cancelled') {
            streamCancelled = true;
          } else if (evName === 'error') {
            data = { answer: '', topic: 'general', error: payload.error || 'Request failed' };
          }
        };

        const processFrame = (frame: string) => {
          let evName = 'message';
          const evDataLines: string[] = [];
          for (const line of frame.split('\n')) {
            if (line.startsWith('event:')) evName = line.slice(6).trim();
            else if (line.startsWith('data:')) evDataLines.push(line.startsWith('data: ') ? line.slice(6) : line.slice(5));
          }
          const evData = evDataLines.join('\n').trim();
          if (evData) handleEvent(evName, evData);
        };

        while (true) {
          const { done, value } = await reader.read();
          if (done) {
            buf = (buf + decoder.decode()).replace(/\r\n?/g, '\n');
            break;
          }
          buf = (buf + decoder.decode(value, { stream: true })).replace(/\r\n/g, '\n');
          let sepIdx = buf.indexOf('\n\n');
          while (sepIdx !== -1) {
            const frame = buf.slice(0, sepIdx);
            buf = buf.slice(sepIdx + 2);
            processFrame(frame);
            sepIdx = buf.indexOf('\n\n');
          }
        }
        if (buf.trim()) {
          for (const trailingFrame of buf.split('\n\n')) {
            if (trailingFrame.trim()) processFrame(trailingFrame);
          }
        }
        if (streamCancelled) {
          finalizePartial(streamedAnswer);
          refundGuestCharge();
          return;
        }
        if (!data) {
          data = {
            answer: streamedAnswer,
            blocks: streamedBlocks,
            college: streamedCollege,
            topic: streamedTopic || 'overview',
            sources: streamedSources,
            error: streamedAnswer.trim() || (streamedBlocks?.length ?? 0) > 0 ? undefined : 'Connection interrupted before response completed. Please try again.',
          };
        }
      }

      if (controller.signal.aborted || activeIdRef.current !== sessionId || abortRef.current !== controller) {
        if (controller.signal.aborted) {
          refundGuestCharge();
        }
        if (stopRequestedRef.current && activeIdRef.current === sessionId && abortRef.current === controller) {
          stopRequestedRef.current = false;
          finalizePartial(lastStreamText.current);
          const finalMsgs = messagesRef.current;
          setStreamingIdx(null);
          persistSession(sessionId, text, finalMsgs, lastSlug, lastTopic);
        }
        return;
      }
      if (!data) {
        data = await res.json().catch(() => ({} as any));
      }
      if (!res.ok || data?.error) {
        if (res.status === 429 && data?.code === 'GUEST_LIMIT_REACHED' && !user) {
          setUsageCount(GUEST_LIMIT);
          setShowLoginModal(true);
          try {
            localStorage.setItem(USAGE_KEY, JSON.stringify({ date: todayStr(), count: GUEST_LIMIT }));
          } catch {
            /* storage unavailable */
          }
        } else {
          refundGuestCharge();
        }
        const errMsg: Msg = {
          role: 'ai',
          text: data?.error || 'Sorry, something went wrong. Please try again in a moment.',
          isError: true,
          retryMeta,
        };
        const finalMsgs = [...nextMessages, errMsg];
        setMessages(finalMsgs);
        messagesRef.current = finalMsgs;
        setStreamingIdx(null);
        persistSession(sessionId, text, finalMsgs, lastSlug, lastTopic);
        return;
      }
      const resolved = data as ChatResponse;
      const GLOBAL_TOPICS = new Set(['count', 'rankings', 'top', 'general', 'greeting', 'help', 'college_list', 'recommendation']);
      const isGlobalResp = !resolved.college?.slug && GLOBAL_TOPICS.has(resolved.topic);
      const nextSlug = resolved.college?.slug ? resolved.college.slug : (isGlobalResp || resolved.notFound) ? '' : lastSlug;
      const nextTopic =
        resolved.topic && resolved.topic !== 'overview' && !GLOBAL_TOPICS.has(resolved.topic)
          ? resolved.topic
          : '';
      const aiMsg: Msg = {
        role: 'ai',
        text: resolved.answer?.trim() ? resolved.answer : (resolved.blocks?.length ? '' : "I couldn't find details for that yet."),
        blocks: resolved.blocks,
        college: resolved.college,
        suggestions: resolved.suggestions,
        topic: resolved.topic,
        sources: resolved.sources,
      };
      const finalMsgs = [...nextMessages, aiMsg];
      setMessages(finalMsgs);
      messagesRef.current = finalMsgs;
      setStreamingIdx(contentType.includes('text/event-stream') ? null : nextMessages.length);
      persistSession(sessionId, text, finalMsgs, nextSlug, nextTopic);
      setLastSlug(nextSlug);
      setLastTopic(nextTopic);
    } catch (err: any) {
      if (activeIdRef.current !== sessionId || abortRef.current !== controller) {
        if (controller.signal.aborted || err?.name === 'AbortError') {
          refundGuestCharge();
        }
        return;
      }
      if (err?.name === 'AbortError') {
        if (stopRequestedRef.current) {
          stopRequestedRef.current = false;
          finalizePartial(lastStreamText.current);
          refundGuestCharge();
          const finalMsgs = messagesRef.current;
          setStreamingIdx(null);
          persistSession(sessionId, text, finalMsgs, lastSlug, lastTopic);
        }
        return;
      }
      refundGuestCharge();
      const errMsg: Msg = {
        role: 'ai',
        text: "I can't reach the server right now. Please try again in a moment.",
        isError: true,
        retryMeta,
      };
      const finalMsgs = [...nextMessages, errMsg];
      setMessages(finalMsgs);
      messagesRef.current = finalMsgs;
      setStreamingIdx(null);
      persistSession(sessionId, text, finalMsgs, lastSlug, lastTopic);
    } finally {
      if (abortRef.current === controller) {
        abortRef.current = null;
        sendingRef.current = false;
        setLoading(false);
      }
    }
  }

  function sendSuggestion(college: CollegeRef, fromTopic?: string) {
    const want = fromTopic || lastTopic || 'overview';
    const isOverview = want === 'overview' || want === 'top' || !TOPIC_PHRASE[want];
    const text = isOverview ? `tell me about ${college.name}` : `${TOPIC_PHRASE[want]} of ${college.name}`;
    send(text, { slug: college.slug, topic: isOverview ? 'overview' : want });
  }

  async function runSearch(rawCountry: string) {
    const country = rawCountry.trim();
    if (!country) return;
    const seq = ++searchSeqRef.current;
    setSearchError('');
    setCountryError('');
    setCountrySuggestions([]);
    setCountryChoice(country);
    setOnboarding({ stage: 'searching', country, data: null });
    try {
      sessionStorage.setItem(COUNTRY_KEY, country);
    } catch {
      /* storage unavailable */
    }
    // Let the searching animation play for a beat even on a fast response.
    const minDelay = new Promise<void>((resolve) => setTimeout(resolve, SEARCH_MIN_MS));
    try {
      const res = await fetch(`${API_URL}/api/ai-chat/onboarding?country=${encodeURIComponent(country)}`);
      const raw: any = await res.json().catch(() => ({}));
      await minDelay;
      if (seq !== searchSeqRef.current) return;
      if (!res.ok) {
        setSearchError(raw?.error || 'We could not load recommendations for that country right now.');
        return;
      }
      setCountryChoice(raw.country || country);
      try {
        sessionStorage.setItem(COUNTRY_KEY, raw.country || country);
      } catch {
        /* storage unavailable */
      }
      setOnboarding({
        stage: 'recommendations',
        country: raw.country || country,
        data: {
          country: raw.country || country,
          total: Number(raw.total) || 0,
          recommendations: Array.isArray(raw.recommendations) ? raw.recommendations : [],
          answer: raw.answer,
          topic: raw.topic || 'top',
          blocks: raw.blocks,
          suggestions: raw.suggestions,
        },
      });
    } catch {
      if (seq !== searchSeqRef.current) return;
      setSearchError("We can't reach the server right now. Please try again.");
    }
  }

  function submitCountry(rawArg?: string) {
    const raw = (rawArg ?? countryInput).trim();
    if (!raw) return;
    const norm = (s: string) => s.toLowerCase().replace(/\s+/g, ' ').trim();
    const canonical = countries.find((c) => norm(c) === norm(raw));
    if (!canonical && countries.length > 0) {
      const firstTok = norm(raw).split(' ')[0];
      const near = countries
        .filter((c) => norm(c).includes(firstTok) || firstTok.includes(norm(c).split(' ')[0]))
        .slice(0, 3);
      setCountrySuggestions(near);
      setCountryError(
        near.length
          ? `“${raw}” isn't available yet. Did you mean one of these?`
          : `“${raw}” isn't available yet. Please choose one of the available countries.`,
      );
      return;
    }
    const chosen = canonical || raw;
    setCountryInput(chosen);
    setCountryError('');
    setCountrySuggestions([]);
    void runSearch(chosen);
  }

  function changeCountry() {
    searchSeqRef.current++;
    setSearchError('');
    setCountryError('');
    setCountrySuggestions([]);
    setOnboarding({ stage: 'country', country: '', data: null });
  }

  // Close the onboarding popup without dumping country or recommendations into
  // the chat. When a college is clicked inside the popup, open only that college
  // directly in chat.
  function startChat(pick?: RecommendedCollege) {
    setActiveId(null);
    activeIdRef.current = null;
    setMessages([]);
    messagesRef.current = [];
    setStreamingIdx(null);
    setLastSlug('');
    setLastTopic('');
    setOnboarding(null);
    if (pick) {
      setPendingAsk({ text: `tell me about ${pick.name}`, slug: pick.slug, topic: undefined });
    }
  }

  function sendFollowup(college: CollegeRef, topic: string) {
    const phrase = TOPIC_PHRASE[topic] || 'tell me about';
    send(`${phrase} of ${college.name}`, { slug: college.slug, topic });
  }

  function finalizePartial(text: string) {
    const t = (text || '').trim();
    if (!t) return;
    const finalText = t + '\n\nIt will stop here.';
    setMessages((prev) => {
      const idx = prev.findIndex((m) => m.role === 'ai' && m.text === text);
      const out =
        idx >= 0
          ? prev.map((m, i) => (i === idx ? { ...m, text: finalText, isError: false, retryMeta: undefined } : m))
          : [...prev, { role: 'ai' as const, text: finalText }];
      messagesRef.current = out;
      return out;
    });
  }

  function stopCurrent() {
    stopRequestedRef.current = true;
    abortRef.current?.abort();
    sendingRef.current = false;
    setLoading(false);
  }

  function getSpeechLang(): string {
    try {
      const l = (typeof navigator !== 'undefined' && navigator.language) || '';
      if (l) return l;
    } catch {
      /* ignore */
    }
    return 'en-IN';
  }

  useEffect(() => {
    voiceStatusRef.current = voiceStatus;
  }, [voiceStatus]);

  function cleanForSpeech(text: string): string {
    let t = (text || '').replace(/```[\s\S]*?```/g, ' ');
    t = t.replace(/`([^`]*)`/g, '$1');
    t = t.replace(/\[([^\]]+)\]\([^)]*\)/g, '$1');
    t = t.replace(/^#{1,6}\s+/gm, '');
    t = t.replace(/^[-_*]{3,}$/gm, ' ');
    t = t.replace(/^\s*[-*+]\s+/gm, '');
    t = t.replace(/^> ?/gm, '');
    t = t.replace(/\|/g, ', ');
    t = t.replace(/[*_~]{1,3}/g, '');
    t = t.replace(/https?:\/\/\S+/g, ' ');
    t = t.replace(/\s+/g, ' ').trim();
    if (t.length > 900) {
      const cutT = t.slice(0, 900);
      const lastDot = Math.max(cutT.lastIndexOf('. '), cutT.lastIndexOf('? '), cutT.lastIndexOf('! '));
      t = (lastDot > 200 ? cutT.slice(0, lastDot + 1) : cutT) + ' For the full details, please check the chat.';
    }
    return t;
  }

  function speakText(text: string, onDone?: () => void) {
    try {
      const sp = window.speechSynthesis;
      if (!sp) {
        onDone?.();
        return;
      }
      sp.cancel();
      const u = new SpeechSynthesisUtterance(text);
      u.lang = getSpeechLang();
      try {
        const vs = sp.getVoices();
        const match = vs.find((v) => v.lang && v.lang.toLowerCase().startsWith(u.lang.toLowerCase().split('-')[0] || u.lang.toLowerCase()));
        if (match) u.voice = match;
      } catch {
        /* ignore */
      }
      u.pitch = 1;
      u.rate = 1;
      u.onend = () => onDone?.();
      u.onerror = () => onDone?.();
      sp.speak(u);
    } catch {
      onDone?.();
    }
  }

  function stopVoiceRec() {
    try {
      voiceRecRef.current?.stop?.();
    } catch {
      /* ignore */
    }
    voiceRecRef.current = null;
  }

  function startVoiceListen() {
    const w = window as any;
    const SR = w.SpeechRecognition || w.webkitSpeechRecognition;
    if (!SR) {
      setVoiceStatus('idle');
      setVoiceTranscript("Voice input isn't supported in this browser.");
      return;
    }
    if (voiceMutedRef.current) {
      setVoiceStatus('idle');
      return;
    }
    stopVoiceRec();
    try {
      const rec = new SR();
      rec.lang = getSpeechLang();
      rec.interimResults = true;
      rec.continuous = true;
      rec.maxAlternatives = 1;
      let interim = '';
      const baseCount = messagesRef.current.length;
      voicePrevMsgCountRef.current = baseCount;
      rec.onresult = (ev: any) => {
        let finalText = '';
        interim = '';
        for (let i = ev.resultIndex || 0; i < ev.results.length; i += 1) {
          const alt = ev.results[i]?.[0]?.transcript || '';
          if (ev.results[i].isFinal) finalText += alt;
          else interim += alt;
        }
        const shown = (finalText || interim).trim();
        if (shown) setVoiceTranscript(shown);
        if (finalText.trim()) {
          const spoken = finalText.trim();
          stopVoiceRec();
          setVoiceTranscript(spoken);
          setVoiceStatus('thinking');
          setInput(spoken);
          send(spoken);
        }
      };
      rec.onerror = () => {};
      rec.onend = () => {
        if (!voiceActiveRef.current || voiceMutedRef.current) {
          setVoiceStatus((cur) => (cur === 'listening' ? 'idle' : cur));
          return;
        }
        if (voiceStatusRef.current === 'thinking') return;
        try {
          rec.start();
        } catch {
          /* ignore */
        }
      };
      voiceRecRef.current = rec;
      rec.start();
      setVoiceStatus('listening');
    } catch {
      setVoiceStatus('idle');
    }
  }

  function openVoiceMode() {
    setVoiceOpen(true);
    setVoiceTranscript('');
    setVoiceStatus('idle');
    voiceActiveRef.current = true;
    voiceMutedRef.current = voiceMuted;
    setTimeout(() => {
      if (voiceActiveRef.current) startVoiceListen();
    }, 60);
  }

  function closeVoiceMode() {
    voiceActiveRef.current = false;
    stopVoiceRec();
    try {
      window.speechSynthesis?.cancel();
    } catch {
      /* ignore */
    }
    setVoiceOpen(false);
    setVoiceStatus('idle');
    setVoiceTranscript('');
  }

  function toggleVoiceMute() {
    const next = !voiceMuted;
    setVoiceMuted(next);
    voiceMutedRef.current = next;
    if (next) {
      stopVoiceRec();
      try {
        window.speechSynthesis?.cancel();
      } catch {
        /* ignore */
      }
      setVoiceStatus('idle');
    } else if (voiceActiveRef.current) {
      setTimeout(() => {
        if (voiceActiveRef.current) startVoiceListen();
      }, 60);
    }
  }

  useEffect(() => {
    if (!voiceOpen) return;
    if (!micSupported) {
      setVoiceTranscript("Voice input isn't supported in this browser. Please type your question instead.");
      setVoiceStatus('idle');
      return;
    }
    if (voiceStatus === 'thinking' && !loading) {
      const msgs = messagesRef.current;
      if (
        msgs.length > voicePrevMsgCountRef.current &&
        msgs[msgs.length - 1]?.role === 'ai' &&
        msgs[msgs.length - 1]?.text?.trim()
      ) {
        const answer = cleanForSpeech(msgs[msgs.length - 1].text);
        if (answer) {
          setVoiceStatus('speaking');
          stopVoiceRec();
          speakText(answer, () => {
            if (voiceActiveRef.current && !voiceMutedRef.current) {
              setTimeout(() => {
                if (voiceActiveRef.current) startVoiceListen();
              }, 300);
            } else {
              setVoiceStatus('idle');
            }
          });
        } else {
          setVoiceStatus('idle');
        }
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [loading, messages, voiceOpen]);

  function stopVoiceInput() {
    micActiveRef.current = false;
    try {
      recRef.current?.stop?.();
    } catch {
      /* recognition already stopped */
    }
    recRef.current = null;
    setListening(false);
    setInput((prev) => prev.replace(/\s+/g, ' ').trim());
  }

  function toggleMic() {
    const w = window as any;
    const SR = w.SpeechRecognition || w.webkitSpeechRecognition;
    if (!SR) {
      setMicError("Voice input isn't supported in this browser. Please type your question.");
      return;
    }
    setMicError('');
    if (listening) {
      stopVoiceInput();
      return;
    }
    micActiveRef.current = true;
    try {
      const rec = new SR();
      rec.lang = getSpeechLang();
      rec.interimResults = true;
      rec.continuous = true;
      rec.maxAlternatives = 1;
      micBaseInputRef.current = input.trim();
      rec.onresult = (ev: any) => {
        let transcript = '';
        for (let i = 0; i < (ev?.results?.length || 0); i += 1) {
          transcript += ev.results[i]?.[0]?.transcript || '';
        }
        transcript = transcript.replace(/\s+/g, ' ').trim();
        if (!transcript) return;
        const base = micBaseInputRef.current;
        setInput(base ? `${base} ${transcript}` : transcript);
      };
      rec.onstart = () => {};
      rec.onerror = (ev: any) => {
        const code = ev?.error || '';
        let msg = "Voice input isn't available right now. Please type your question.";
        if (code === 'not-allowed' || code === 'service-not-allowed') {
          msg = 'Microphone access is blocked. Allow microphone permission for this site in your browser settings, then try again.';
        } else if (code === 'no-speech') {
          msg = "I didn't catch that — tap the mic and try speaking again.";
        } else if (code === 'audio-capture') {
          msg = 'No microphone was found. Check your device and try again.';
        } else if (code === 'network') {
          msg = 'Voice input needs an internet connection to the speech service. Please try again or type your question.';
        } else if (code === 'aborted') {
          msg = '';
        }
        if (msg) setMicError(msg);
      };
      rec.onend = () => {
        if (micActiveRef.current) {
          try {
            rec.start();
            return;
          } catch {
            /* fall through */
          }
        }
        setListening(false);
        recRef.current = null;
      };
      recRef.current = rec;
      rec.start();
      setListening(true);
    } catch {
      micActiveRef.current = false;
      setListening(false);
      recRef.current = null;
      setMicError("Voice input couldn't start. Please type your question instead.");
    }
  }
  // Mic support is client-only: detect after mount so SSR HTML matches the
  // first client render (no hydration mismatch).
  const [micSupported, setMicSupported] = useState(false);
  useEffect(() => {
    setMicSupported(Boolean((window as any).SpeechRecognition || (window as any).webkitSpeechRecognition));
    return () => {
      try {
        recRef.current?.abort?.();
      } catch {
        /* ignore cleanup errors */
      }
      recRef.current = null;
    };
  }, []);

  const userInitial = (user?.name || '?').trim().charAt(0).toUpperCase();

  // When a recommendation row was tapped on the onboarding screen, ask about
  // that college right after the seeded chat message has been rendered.
  useEffect(() => {
    if (!pendingAsk) return;
    const ask = pendingAsk;
    setPendingAsk(null);
    send(ask.text, { slug: ask.slug, topic: ask.topic });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pendingAsk]);

  function renderChatRow(sn: Session) {
    const active = sn.id === activeId;
    const renaming = renamingId === sn.id;
    return (
      <div
        key={sn.id}
        className={`tru-chat-row${active ? ' tru-chat-row-active' : ''}`}
        onClick={() => {
          if (renamingId === sn.id) return;
          setMenuOpenId(null);
          openSession(sn);
        }}
      >
        {renaming ? (
          <input
            autoFocus
            value={renameText}
            onChange={(e) => setRenameText(e.target.value)}
            onClick={(e) => e.stopPropagation()}
            onKeyDown={(e) => {
              if (e.key === 'Enter') {
                renameSession(sn.id, renameText);
                setRenamingId(null);
              } else if (e.key === 'Escape') {
                setRenamingId(null);
              }
            }}
            onBlur={() => {
              renameSession(sn.id, renameText);
              setRenamingId(null);
            }}
            style={{ flex: 1, border: '1px solid #ead9c8', borderRadius: 7, padding: '4px 8px', fontSize: 13, color: '#070642', outline: 'none', background: '#fff', minWidth: 0 }}
          />
        ) : (
          <span style={{ flex: 1, fontSize: 13.5, color: '#070642', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
            {sn.title}
          </span>
        )}
        {renaming ? null : (
          <button
            type="button"
            aria-label="Chat options"
            onClick={(e) => {
              e.stopPropagation();
              setMenuOpenId(menuOpenId === sn.id ? null : sn.id);
            }}
            style={{ border: 'none', background: 'transparent', color: '#64748b', cursor: 'pointer', padding: 3, display: 'flex', flexShrink: 0 }}
          >
            <MoreHorizontal size={16} />
          </button>
        )}
        {menuOpenId === sn.id && !renaming ? (
          <div className="tru-chat-menu" onClick={(e) => e.stopPropagation()}>
            <button
              type="button"
              onClick={() => {
                setRenamingId(sn.id);
                setRenameText(sn.title);
                setMenuOpenId(null);
              }}
            >
              <Pencil size={14} /> Rename
            </button>
            <button
              type="button"
              onClick={(e) => {
                setMenuOpenId(null);
                deleteSession(sn.id, e);
              }}
              style={{ color: '#b91c1c' }}
            >
              <Trash2 size={14} /> Delete
            </button>
          </div>
        ) : null}
      </div>
    );
  }

  const sidebarInner = (
    <div style={{ display: 'flex', flexDirection: 'column', height: '100%', minHeight: 0, padding: '12px 10px 10px', boxSizing: 'border-box', gap: 6 }}>
      <div style={{ display: 'flex', alignItems: 'center', gap: 9, padding: '2px 6px 8px' }}>
        <img src="/tru-ai-logo.webp" alt="TRU AI" style={{ width: 38, height: 38, objectFit: 'contain', borderRadius: 10, background: '#ffffff', border: '1px solid #ece4da', padding: 2, boxSizing: 'border-box' }} />
        <span style={{ fontSize: 15, fontWeight: 800, color: '#070642' }}>TRU AI</span>
      </div>
      <button
        type="button"
        onClick={() => {
          newChat();
          setSidebarOpen(false);
          setChatSearch('');
        }}
        style={{
          display: 'flex',
          alignItems: 'center',
          gap: 9,
          background: 'linear-gradient(135deg, #070642, #6d1a6d)',
          color: '#fff',
          border: 'none',
          borderRadius: 12,
          padding: '11px 14px',
          fontWeight: 700,
          fontSize: 14,
          cursor: 'pointer',
          width: '100%',
          textAlign: 'left',
          boxSizing: 'border-box',
        }}
      >
        <Plus size={17} /> New chat
      </button>
      <div style={{ display: 'flex', alignItems: 'center', gap: 8, background: '#ffffff', border: '1px solid #ead9c8', borderRadius: 10, padding: '7px 10px' }}>
        <Search size={15} style={{ color: '#94a3b8', flexShrink: 0 }} />
        <input
          value={chatSearch}
          onChange={(e) => setChatSearch(e.target.value)}
          placeholder="Search chats"
          style={{ border: 'none', outline: 'none', background: 'transparent', fontSize: 13.5, minWidth: 0, flex: 1, color: '#070642', fontFamily: 'inherit' }}
        />
        {chatSearch ? (
          <button type="button" aria-label="Clear search" onClick={() => setChatSearch('')} style={{ border: 'none', background: 'transparent', color: '#94a3b8', cursor: 'pointer', display: 'flex', padding: 0 }}>
            <X size={14} />
          </button>
        ) : null}
      </div>
      <div className="tru-hide-scrollbar" style={{ flex: 1, minHeight: 0, overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 2, marginTop: 2 }}>
        {searchResults ? (
          searchResults.length === 0 ? (
            <p style={{ fontSize: 13, color: '#94a3b8', margin: '8px 4px' }}>No chats found.</p>
          ) : (
            <>
              <div style={{ fontSize: 11, fontWeight: 800, letterSpacing: 0.8, color: '#94a3b8', padding: '0 10px', margin: '2px 0 4px' }}>RESULTS</div>
              {searchResults.map((sn) => renderChatRow(sn))}
            </>
          )
        ) : recentSessions.length === 0 ? (
          <p style={{ fontSize: 13, color: '#94a3b8', margin: '6px 4px' }}>No saved chats yet.</p>
        ) : (
          <>
            <div style={{ fontSize: 11, fontWeight: 800, letterSpacing: 0.8, color: '#94a3b8', padding: '0 10px', margin: '2px 0 4px' }}>RECENT</div>
            {recentSessions.map((sn) => renderChatRow(sn))}
            {olderSessions.length > 0 ? (
              <div>
                <button
                  type="button"
                  onClick={() => setShowAllChats((v) => !v)}
                  style={{
                    width: '100%',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    padding: '7px 10px',
                    borderRadius: 10,
                    border: 'none',
                    background: 'transparent',
                    color: '#475569',
                    fontSize: 12.5,
                    fontWeight: 700,
                    cursor: 'pointer',
                  }}
                >
                  <span>All ({olderSessions.length})</span>
                  <ChevronRight
                    size={14}
                    style={{ transform: showAllChats ? 'rotate(90deg)' : 'rotate(0deg)', transition: 'transform 0.15s ease' }}
                  />
                </button>
                {showAllChats ? (
                  <div style={{ display: 'flex', flexDirection: 'column', gap: 2, marginTop: 2 }}>
                    {olderSessions.map((sn) => renderChatRow(sn))}
                  </div>
                ) : null}
              </div>
            ) : null}
          </>
        )}
      </div>
      <div style={{ borderTop: '1px solid #ece4da', paddingTop: 8, marginTop: 2 }}>
        {user ? (
          <div style={{ display: 'flex', alignItems: 'center', gap: 9, padding: '6px 8px' }}>
            <div style={{ width: 30, height: 30, borderRadius: 999, background: 'linear-gradient(135deg, #070642, #9a3197)', color: '#fff', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 13, fontWeight: 700, flexShrink: 0 }}>
              {userInitial}
            </div>
            <span style={{ flex: 1, fontSize: 13, fontWeight: 600, color: '#070642', whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
              {user.name}
            </span>
            <button
              type="button"
              onClick={() => {
                void logout();
              }}
              title="Sign out"
              aria-label="Sign out"
              style={{ border: 'none', background: 'transparent', color: '#64748b', cursor: 'pointer', display: 'flex', padding: 4 }}
            >
              <LogOut size={16} />
            </button>
          </div>
        ) : (
          <Link
            href="/login"
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              gap: 8,
              width: '100%',
              border: '1px solid #ead9c8',
              background: '#ffffff',
              color: '#070642',
              borderRadius: 10,
              padding: '9px 10px',
              fontSize: 13.5,
              fontWeight: 700,
              textDecoration: 'none',
              boxSizing: 'border-box',
              fontFamily: 'inherit',
            }}
          >
            Sign in
          </Link>
        )}
      </div>
    </div>
  );

  if (!hydrated || authLoading) {
    return (
      <main
        className="min-h-screen"
        style={{ background: '#faf4ec', display: 'flex', alignItems: 'center', justifyContent: 'center' }}
      >
        <Loader2 size={22} className="animate-spin" style={{ color: '#9a3197' }} />
      </main>
    );
  }

  return (
    <main
      style={{
        background: '#faf4ec',
        position: 'relative',
        height: '100%',
        minHeight: 0,
      }}
    >
      {showOnboarding && onboarding ? (
        <GuestOnboarding
          stage={onboarding.stage}
          countries={countries}
          countryInput={countryInput}
          countryError={countryError}
          countrySuggestions={countrySuggestions}
          countryChoice={countryChoice}
          data={onboarding.data}
          searchError={searchError}
          onInputChange={(v) => {
            setCountryInput(v);
            setCountryError('');
            setCountrySuggestions([]);
          }}
          onSubmitCountry={() => submitCountry()}
          onPickCountry={(c) => submitCountry(c)}
          onRetry={() => {
            void runSearch(onboarding.country || countryChoice);
          }}
          onStartChat={() => startChat()}
          onPickCollege={(r) => startChat(r)}
          onChangeCountry={changeCountry}
        />
      ) : null}
      <div style={{ display: 'flex', alignItems: 'stretch', height: '100%', minHeight: 0 }}>
        {/* ---- Sidebar (persistent on desktop) ---- */}
        <aside className={`tru-sidebar${sidebarCollapsed ? ' tru-sidebar-collapsed' : ''}`}>
          {sidebarInner}
        </aside>
        {/* ---- Main column ---- */}
        <section
          ref={chatScrollRef}
          tabIndex={0}
          aria-label="Chat area"
          style={{ flex: 1, minWidth: 0, minHeight: 0, overflowY: 'auto', overscrollBehaviorY: 'contain', display: 'flex', flexDirection: 'column' }}
        >
          <div
            style={{
              position: 'sticky',
              top: 0,
              zIndex: 30,
              display: 'flex',
              alignItems: 'center',
              gap: 10,
              padding: '10px 14px',
              background: 'rgba(250,244,236,0.95)',
              backdropFilter: 'blur(6px)',
              WebkitBackdropFilter: 'blur(6px)',
              borderBottom: '1px solid rgba(234,217,200,0.6)',
            }}
          >
            <button
              type="button"
              aria-label="Toggle sidebar"
              onClick={() => {
                if (typeof window !== 'undefined' && window.innerWidth >= 768) {
                  setSidebarCollapsed((v) => !v);
                } else {
                  setSidebarOpen(true);
                }
              }}
              style={{ border: 'none', background: 'transparent', color: '#070642', cursor: 'pointer', padding: 5, display: 'flex', borderRadius: 8 }}
            >
              <PanelLeft size={18} />
            </button>
            <span style={{ fontSize: 14.5, fontWeight: 700, color: '#070642', letterSpacing: 0.2 }}>TRU AI</span>
          </div>
          <div
            className="mx-auto px-4 sm:px-6"
            style={{ width: '100%', maxWidth: 1280, flex: '1 0 auto', minHeight: '100%', boxSizing: 'border-box', display: 'flex', flexDirection: 'column', paddingTop: 12, paddingBottom: 10 }}
          >


            {sidebarOpen ? (
              <div
                className="tru-popup-backdrop"
                onClick={() => setSidebarOpen(false)}
                style={{
                  position: 'fixed',
                  inset: 0,
                  zIndex: 9999,
                  background: 'rgba(7,6,66,0.42)',
                  backdropFilter: 'blur(4px)',
                  display: 'flex',
                }}
              >
                <aside
                  className="tru-drawer-in"
                  onClick={(e) => e.stopPropagation()}
                  style={{
                    width: 'min(300px, 84vw)',
                    height: '100%',
                    background: '#fffdf9',
                    display: 'flex',
                    flexDirection: 'column',
                    boxShadow: '0 20px 60px rgba(7,6,66,0.28)',
                  }}
                >
                  {sidebarInner}
                </aside>
              </div>
            ) : null}

            <div
              style={{ flex: '1 0 auto', display: 'flex', flexDirection: 'column' }}
            >
              {!hasConversation ? (
                <div style={{ textAlign: 'center', paddingTop: 56, paddingBottom: 8 }}>
                  <h1
                    style={{
                      fontSize: 'clamp(24px, 4vw, 34px)',
                      fontWeight: 700,
                      color: '#070642',
                      margin: '0 0 26px',
                      letterSpacing: -0.3,
                    }}
                  >
                    {user
                      ? `Hi ${(user.name || '').trim().split(' ')[0] || 'there'}, what's on your mind this ${
                          new Date().getHours() < 12 ? 'morning' : new Date().getHours() < 18 ? 'afternoon' : 'evening'
                        }?`
                      : `What's on your mind this ${
                          new Date().getHours() < 12 ? 'morning' : new Date().getHours() < 18 ? 'afternoon' : 'evening'
                        }?`}
                  </h1>

                  {user ? (
                    <>
                      <div
                        style={{
                          display: 'grid',
                          gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))',
                          gap: 10,
                          textAlign: 'left',
                        }}
                      >
                        {TOPIC_CARDS.map((card) => (
                          <button
                            key={card.title}
                            type="button"
                            disabled={loading}
                            onClick={() => (limitReached ? setShowLoginModal(true) : send(card.query))}
                            style={{
                              background: '#fff',
                              border: '1px solid #ead9c8',
                              borderRadius: 13,
                              padding: '12px 14px',
                              textAlign: 'left',
                              cursor: loading ? 'default' : 'pointer',
                              boxShadow: '0 1px 6px rgba(7,6,66,0.03)',
                            }}
                          >
                            <span style={{ display: 'flex', alignItems: 'center', gap: 7, fontSize: 13.5, fontWeight: 800, color: '#070642' }}>
                              <card.icon size={16} style={{ color: '#9a3197' }} /> {card.title}
                            </span>
                            <span style={{ display: 'block', marginTop: 4, fontSize: 12, color: '#64748b', lineHeight: 1.4 }}>
                              {card.desc}
                            </span>
                          </button>
                        ))}
                      </div>
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, justifyContent: 'center', marginTop: 14 }}>
                        {SUGGESTIONS.map((s) => (
                          <button
                            key={s}
                            type="button"
                            onClick={() => (limitReached ? setShowLoginModal(true) : send(s))}
                            disabled={loading}
                            style={{
                              border: '1px solid rgba(154,49,151,0.32)',
                              background: '#fff',
                              color: '#9a3197',
                              borderRadius: 999,
                              padding: '5px 11px',
                              fontSize: 12,
                              fontWeight: 600,
                              cursor: loading ? 'default' : 'pointer',
                              opacity: loading ? 0.6 : 1,
                            }}
                          >
                            {s}
                          </button>
                        ))}
                      </div>
                    </>
                  ) : null}
                </div>
              ) : (
                <div style={{ display: 'flex', flexDirection: 'column', gap: 20, paddingTop: 22 }}>
                  {messages.map((msg, idx) =>
                    msg.role === 'user' ? (
                      <div key={idx} style={{ display: 'flex', justifyContent: 'flex-end', contentVisibility: 'auto', containIntrinsicSize: 'auto 80px' } as React.CSSProperties}>
                        <div
                          style={{
                            maxWidth: '82%',
                            borderRadius: 18,
                            borderBottomRightRadius: 6,
                            padding: '11px 17px',
                            fontSize: 14.5,
                            lineHeight: 1.6,
                            whiteSpace: 'pre-wrap',
                            wordBreak: 'break-word',
                            background: 'linear-gradient(135deg, #5b145f, #7b1e7a)',
                            color: '#fff',
                          }}
                        >
                          {msg.text}
                        </div>
                      </div>
                    ) : (
                      <AiMessageView
                        key={`${activeId ?? 'new'}-${idx}`}
                        msg={msg}
                        streaming={streamingIdx === idx}
                        loading={loading}
                        onFollowup={sendFollowup}
                        onSuggestion={sendSuggestion}
                        onRetry={
                          msg.isError && idx > 0 && messages[idx - 1]?.role === 'user'
                            ? () =>
                                send(messages[idx - 1].text, {
                                  free: true,
                                  retry: true,
                                  slug: msg.retryMeta?.slug,
                                  topic: msg.retryMeta?.topic,
                                })
                            : undefined
                        }
                      />
                    ),
                  )}

                  {loading && !(streamingIdx !== null && Boolean(messages[streamingIdx]?.text)) ? (
                    <div style={{ display: 'flex', alignItems: 'center', gap: 10, color: '#9a3197', fontSize: 13.5, fontWeight: 600 }}>
                      <div
                        style={{
                          display: 'flex',
                          flexDirection: 'column',
                          alignItems: 'center',
                          justifyContent: 'center',
                          gap: 8,
                          width: '100%',
                          padding: '16px 12px',
                        }}
                      >
                        <img
                          src={loadingMascot.src}
                          alt="TRU AI thinking"
                          className="tru-mascot-float"
                          style={{
                            width: 140,
                            height: 140,
                            objectFit: 'contain',
                            border: 'none',
                            boxShadow: 'none',
                            background: 'transparent',
                            mixBlendMode: 'multiply',
                          }}
                        />
                        <div style={{ display: 'inline-flex', alignItems: 'center', gap: 7, fontSize: 14, fontWeight: 700, color: '#070642' }}>
                          <Search size={15} style={{ color: '#9a3197' }} />
                          <span>{loadingMascot.label}</span>
                        </div>
                        {progressSteps.length > 0 ? (
                          <div role="status" aria-live="polite" style={{ display: 'flex', flexDirection: 'column', gap: 4, width: '100%', maxWidth: 320, fontSize: 12, color: '#475569' }}>
                            {progressSteps.map((step) => (
                              <div key={step.id} style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                                <span>
                                  <span aria-hidden="true">{step.status === 'running' ? '⏳ ' : step.status === 'done' ? '✓ ' : '⚠ '}</span>
                                  {step.label}
                                  {step.error ? <span style={{ color: '#b91c1c', fontSize: 11 }}> ({step.error})</span> : null}
                                </span>
                                {typeof step.durationMs === 'number' && step.status !== 'running' ? (
                                  <span style={{ color: '#475569', fontSize: 11 }}>{step.durationMs}ms</span>
                                ) : null}
                              </div>
                            ))}
                          </div>
                        ) : null}
                      </div>
                    </div>
                  ) : null}

                  {showJumpBottom && hasConversation ? (
                    <div style={{ display: 'flex', justifyContent: 'center', marginBottom: 8 }}>
                      <button
                        type="button"
                        onClick={() => {
                          userScrolledUpRef.current = false;
                          setShowJumpBottom(false);
                          const container = chatScrollRef.current;
                          container?.scrollTo({ top: container.scrollHeight, behavior: 'smooth' });
                        }}
                        style={{
                          display: 'inline-flex',
                          alignItems: 'center',
                          gap: 6,
                          padding: '6px 14px',
                          borderRadius: 999,
                          border: '1px solid #e2e8f0',
                          background: '#ffffff',
                          color: '#070642',
                          fontSize: 12.5,
                          fontWeight: 700,
                          cursor: 'pointer',
                          boxShadow: '0 4px 14px rgba(7,6,66,0.10)',
                        }}
                      >
                        ↓ Jump to bottom
                      </button>
                    </div>
                  ) : null}
                  <div ref={bottomRef} />
                </div>
              )}
            </div>
            <div style={{
              position: 'sticky',
              bottom: 0,
              paddingTop: 16,
              paddingBottom: 'calc(12px + env(safe-area-inset-bottom, 0px))',
              zIndex: 5,
              background: '#faf4ec',
            }}>
              {micError ? (
                <div
                  role="alert"
                  style={{
                    maxWidth: 1080,
                    margin: '0 auto 8px',
                    padding: '8px 14px',
                    borderRadius: 12,
                    background: '#fff1f2',
                    border: '1px solid #fecdd3',
                    color: '#9f1239',
                    fontSize: 12.5,
                    lineHeight: 1.5,
                    textAlign: 'center',
                  }}
                >
                  {micError}
                </div>
              ) : null}
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (limitReached) {
                    setShowLoginModal(true);
                    return;
                  }
                  if (loading) {
                    stopCurrent();
                    return;
                  }
                  send(input);
                }}
                style={{
                  display: 'flex',
                  alignItems: 'flex-end',
                  gap: 6,
                  background: '#fff',
                  border: '1px solid #ead9c8',
                  borderRadius: 26,
                  padding: '8px 8px 8px 18px',
                  boxShadow: '0 8px 28px rgba(7,6,66,0.10)',
                }}
              >
                <textarea
                  ref={textareaRef}
                  rows={1}
                  value={input}
                  readOnly={limitReached}
                  onClick={() => {
                    if (limitReached) setShowLoginModal(true);
                  }}
                  onFocus={() => {
                    if (limitReached) setShowLoginModal(true);
                  }}
                  onChange={(e) => {
                    if (limitReached) {
                      setShowLoginModal(true);
                      return;
                    }
                    setInput(e.target.value);
                    const el = textareaRef.current;
                    if (el) {
                      el.style.height = 'auto';
                      el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
                    }
                  }}
                  onKeyDown={(e) => {
                    if (
                      e.key === 'Enter' &&
                      !e.shiftKey &&
                      !(e.nativeEvent as any)?.isComposing
                    ) {
                      e.preventDefault();
                      if (loading) return;
                      if (limitReached) {
                        setShowLoginModal(true);
                        return;
                      }
                      send(input);
                    }
                  }}
                  placeholder={
                    limitReached ? 'Login to continue chatting…' : 'Ask about any university… e.g., fees of University of Melbourne'
                  }
                  style={{
                    flex: 1,
                    border: 'none',
                    outline: 'none',
                    fontSize: 15,
                    background: 'transparent',
                    minWidth: 0,
                    resize: 'none',
                    maxHeight: 160,
                    lineHeight: 1.5,
                    padding: '7px 0',
                    color: '#1e293b',
                    overflowY: 'auto',
                    fontFamily: 'inherit',
                  }}
                />
                <button
                  type="button"
                  onClick={openVoiceMode}
                  aria-label="Start live voice chat"
                  title="Live voice chat"
                  style={{
                    border: 'none',
                    background: 'transparent',
                    color: '#64748b',
                    borderRadius: 999,
                    width: 38,
                    height: 38,
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    cursor: 'pointer',
                    flexShrink: 0,
                  }}
                >
                  <Volume2 size={18} />
                </button>
                <button
                  type="button"
                  onClick={toggleMic}
                  aria-label={listening ? 'Stop voice input' : 'Start voice input'}
                  aria-pressed={listening}
                  title={listening ? 'Listening… tap to stop' : 'Voice input'}
                  style={{
                    border: 'none',
                    background: listening ? '#fee2e2' : 'transparent',
                    color: listening ? '#dc2626' : '#64748b',
                    borderRadius: 999,
                    width: 38,
                    height: 38,
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    cursor: 'pointer',
                    flexShrink: 0,
                  }}
                >
                  <Mic size={18} />
                </button>
                <button
                  type={loading ? 'button' : 'submit'}
                  onClick={loading ? stopCurrent : undefined}
                  disabled={loading ? false : !input.trim() || limitReached}
                  aria-label={loading ? 'Stop generating' : 'Send message'}
                  title={loading ? 'Stop generating' : 'Send'}
                  style={{
                    borderRadius: 999,
                    border: 'none',
                    background: loading ? '#070642' : 'linear-gradient(135deg, #9a3197, #6d1a6d)',
                    color: '#fff',
                    width: 40,
                    height: 40,
                    display: 'inline-flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    cursor: loading ? 'pointer' : !input.trim() || limitReached ? 'default' : 'pointer',
                    opacity: loading ? 1 : !input.trim() || limitReached ? 0.55 : 1,
                    flexShrink: 0,
                    transition: 'opacity 0.15s ease, background 0.15s ease',
                  }}
                >
                  {loading ? (
                    <span
                      aria-hidden="true"
                      style={{ width: 11, height: 11, borderRadius: 3, background: '#fff', display: 'block' }}
                    />
                  ) : (
                    <Send size={17} style={{ transform: 'translateY(-1px)' }} />
                  )}
                </button>
              </form>
              <p style={{ margin: '10px 6px 0', fontSize: 12, color: '#94a3b8', lineHeight: 1.6, textAlign: 'center' }}>
                TRU AI can make mistakes — double-check important details on the official university website.
              </p>
            </div>
          </div>
        </section>
      </div>
      {voiceOpen ? (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Live voice chat"
          style={{
            position: 'fixed',
            inset: 0,
            zIndex: 80,
            display: 'flex',
            flexDirection: 'column',
            alignItems: 'center',
            justifyContent: 'center',
            padding: '24px 18px',
            background: 'rgba(250,244,236,0.96)',
            backdropFilter: 'blur(6px)',
          }}
        >
          <button
            type="button"
            aria-label="Close voice chat"
            onClick={closeVoiceMode}
            style={{
              position: 'absolute',
              top: 16,
              right: 16,
              width: 40,
              height: 40,
              borderRadius: 999,
              border: '1px solid #ead9c8',
              background: '#fff',
              color: '#070642',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              cursor: 'pointer',
            }}
          >
            <X size={18} />
          </button>
          <div
            className={
              voiceStatus === 'listening' || voiceStatus === 'speaking'
                ? 'tru-voice-orb tru-voice-orb-active'
                : 'tru-voice-orb'
            }
            style={{
              width: 128,
              height: 128,
              borderRadius: '50%',
              background: 'linear-gradient(135deg, #070642, #9a3197)',
              color: '#fff',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'center',
              boxShadow: '0 18px 50px rgba(154,49,151,0.35)',
              marginBottom: 22,
            }}
          >
            {voiceStatus === 'thinking' ? (
              <Loader2 size={40} className="animate-spin" />
            ) : voiceMuted ? (
              <MicOff size={40} />
            ) : (
              <Mic size={40} />
            )}
          </div>
          <div style={{ fontSize: 18, fontWeight: 800, color: '#070642', marginBottom: 8, textAlign: 'center' }}>
            {voiceMuted
              ? 'Voice chat paused'
              : voiceStatus === 'listening'
              ? 'Listening…'
              : voiceStatus === 'thinking'
              ? 'TRU AI is thinking…'
              : voiceStatus === 'speaking'
              ? 'TRU AI is speaking…'
              : 'Live voice chat'}
          </div>
          <p style={{ fontSize: 13.5, color: '#64748b', maxWidth: 420, textAlign: 'center', lineHeight: 1.5, margin: '0 0 16px' }}>
            Speak in any language — TRU AI will answer by voice automatically.
          </p>
          <div style={{ minHeight: 24, maxWidth: 460, textAlign: 'center', fontSize: 15, fontWeight: 600, color: '#1e293b', marginBottom: 20 }}>
            {voiceTranscript ? `“${voiceTranscript}”` : ''}
          </div>
          <button
            type="button"
            onClick={toggleVoiceMute}
            aria-pressed={voiceMuted}
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: 8,
              padding: '12px 22px',
              borderRadius: 999,
              border: 'none',
              background: voiceMuted ? '#9a3197' : '#070642',
              color: '#fff',
              fontSize: 14.5,
              fontWeight: 700,
              cursor: 'pointer',
            }}
          >
            {voiceMuted ? <Mic size={17} /> : <MicOff size={17} />}
            {voiceMuted ? 'Unmute mic' : 'Mute mic'}
          </button>
        </div>
      ) : null}
      {showLoginModal && !user ? (
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Login required"
          onClick={(e) => {
            if (e.target === e.currentTarget) setShowLoginModal(false);
          }}
          style={{
            position: 'fixed',
            inset: 0,
            zIndex: 70,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            padding: '16px',
            background: 'rgba(7, 6, 66, 0.24)',
          }}
        >
          <div
            className="tru-popup-in-ltr"
            style={{
              width: '100%',
              maxWidth: 420,
              borderRadius: 20,
              background: '#ffffff',
              border: '1px solid rgba(7, 6, 66, 0.08)',
              boxShadow: '0 22px 60px rgba(7, 6, 66, 0.18)',
              padding: '32px 26px 26px',
              textAlign: 'center',
            }}
          >
            <div style={{ display: 'flex', justifyContent: 'center' }}>
              <div
                style={{
                  width: 52,
                  height: 52,
                  borderRadius: 14,
                  background: '#ffffff',
                  border: '1px solid #ece4da',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  overflow: 'hidden',
                  boxShadow: '0 4px 12px rgba(7,6,66,0.08)',
                }}
              >
                <img
                  src="/tru-ai-logo.webp"
                  alt="TRU AI"
                  style={{ width: '100%', height: '100%', objectFit: 'contain', padding: 3 }}
                />
              </div>
            </div>
            <h2 style={{ margin: '16px 0 0', fontSize: 21, fontWeight: 800, color: '#070642', lineHeight: 1.25 }}>
              Your free messages are over
            </h2>
            <p style={{ margin: '8px 0 0', fontSize: 13.5, color: '#64748b', lineHeight: 1.55 }}>
              Please log in to continue chatting without limits. Your chats in this tab will stay right here.
            </p>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10, marginTop: 22 }}>
              <Link
                href="/login"
                style={{
                  width: '100%',
                  height: 44,
                  borderRadius: 12,
                  background: '#9a3197',
                  color: '#ffffff',
                  fontSize: 14.5,
                  fontWeight: 700,
                  display: 'inline-flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: 8,
                  textDecoration: 'none',
                }}
              >
                Login to continue <ArrowRight size={16} />
              </Link>
              <button
                type="button"
                onClick={() => setShowLoginModal(false)}
                style={{
                  width: '100%',
                  height: 40,
                  borderRadius: 12,
                  border: '1px solid #e2e8f0',
                  background: '#ffffff',
                  color: '#475569',
                  fontSize: 13.5,
                  fontWeight: 600,
                  cursor: 'pointer',
                }}
              >
                Maybe later
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </main>
  );
}
