'use client';

import React from 'react';
import dynamic from 'next/dynamic';
import {
  useInView,
} from '../hooks';
import {
  Award,
  Briefcase,
  Building2,
  ExternalLink,
  FileText,
  GraduationCap,
  PercentCircle,
  TrendingUp,
  Users,
} from 'lucide-react';

const PlacementBarChart = dynamic(() => import('../charts/PlacementBarChart'), { ssr: false });
const SectorBarChart = dynamic(() => import('../charts/SectorBarChart'), { ssr: false });
const GenderDonutChart = dynamic(() => import('../charts/GenderDonutChart'), { ssr: false });

interface Props {
  // The details page assembles different shapes depending on the data source.
  // Accept the whole college document and resolve the richest placements
  // payload we can find (files["placements.json"] is the canonical one).
  college: any;
}

const DASH = '—';

/* ------------------------------------------------------------------ */
/* Value helpers                                                       */
/* ------------------------------------------------------------------ */

function isMissing(value: any): boolean {
  if (value === null || value === undefined) return true;
  if (typeof value === 'string') {
    const s = value.trim().toLowerCase();
    return (
      s === '' ||
      s === '-' ||
      s === '—' ||
      s === '–' ||
      s === 'null' ||
      s === 'undefined' ||
      s === 'n/a' ||
      s === 'na' ||
      s === 'not available' ||
      s === 'not available in supplied information'
    );
  }
  if (Array.isArray(value)) return value.length === 0;
  if (typeof value === 'object') return Object.keys(value).length === 0;
  return false;
}

function asNumber(value: any): number | null {
  if (value === null || value === undefined || value === '') return null;
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  const cleaned = String(value).replace(/,/g, '').trim();
  if (!/^-?\d+(\.\d+)?$/.test(cleaned)) return null;
  const n = Number(cleaned);
  return Number.isFinite(n) ? n : null;
}

function asPercentNumber(value: any): number | null {
  if (isMissing(value)) return null;
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  const m = String(value).replace(/,/g, '').match(/-?\d+(\.\d+)?/);
  return m ? Number(m[0]) : null;
}

function fmtNumber(value: any): string {
  const n = asNumber(value);
  if (n === null) return isMissing(value) ? DASH : String(value);
  return n.toLocaleString('en-US', { maximumFractionDigits: 2 });
}

function fmtPercent(value: any): string {
  if (isMissing(value)) return DASH;
  const n = asNumber(value) ?? asPercentNumber(value);
  if (n === null) return String(value);
  return `${n.toLocaleString('en-US', { maximumFractionDigits: 2 })}%`;
}

function fmtMoney(value: any, currency?: string): string {
  if (isMissing(value)) return DASH;
  const n = asNumber(value);
  if (n === null) return String(value).trim();
  const formatted = n.toLocaleString('en-US', { maximumFractionDigits: 2 });
  return currency ? `${currency} ${formatted}` : formatted;
}

function fmtText(value: any): string {
  if (isMissing(value)) return DASH;
  if (Array.isArray(value)) return value.map((v) => fmtText(v)).join(', ');
  if (typeof value === 'object') return JSON.stringify(value);
  return String(value).trim();
}

/** Short human text for any value, including nested objects (never dropped). */
function valueText(value: any): string {
  if (isMissing(value)) return DASH;
  if (Array.isArray(value)) return value.map((v) => valueText(v)).join(', ');
  if (typeof value === 'object') {
    const parts = Object.entries(value)
      .filter(([, v]) => !isMissing(v))
      .map(([k, v]) => `${titleCase(k)}: ${valueText(v)}`);
    return parts.length ? parts.join(' · ') : DASH;
  }
  return String(value).trim();
}

function titleCase(key: string): string {
  return key
    .replace(/[_-]+/g, ' ')
    .replace(/\b\w/g, (c) => c.toUpperCase())
    .replace(/\bId\b/g, 'ID')
    .replace(/\bUrl\b/g, 'URL')
    .replace(/\bUg\b/g, 'UG')
    .replace(/\bPg\b/g, 'PG')
    .replace(/\bPhd\b/g, 'PhD');
}

function isUrlKey(key: string): boolean {
  return key === 'source' || key === 'url' || key === 'link' || key.endsWith('_url') || key.endsWith('_link');
}

function isHttpUrl(value: any): boolean {
  return typeof value === 'string' && /^https?:\/\//i.test(value.trim());
}

/** Format a cell by what its key means, whatever shape the college used. */
function formatByKey(key: string, value: any, currency?: string): string {
  if (Array.isArray(value)) return value.map((v) => valueText(v)).join(', ');
  if (/percent|_rate/i.test(key)) return fmtPercent(value);
  if (/package|salary/i.test(key) && asNumber(value) !== null) return fmtMoney(value, currency);
  return valueText(value);
}

function dedupeStrings(items: any[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const item of items) {
    const text = fmtText(item);
    const key = text.trim().toLowerCase();
    if (text === DASH || seen.has(key)) continue;
    seen.add(key);
    out.push(text);
  }
  return out;
}

const ROW_META_KEYS = ['year', 'source_url', 'source', 'url', 'link'];

/**
 * Rows that carry at least one real value beyond year/source metadata.
 * Colleges differ a lot here: some years are published as all-null rows —
 * those must not become empty cards or dash-only table rows.
 */
function usableRows(rows: any): any[] {
  // Some colleges store a single record as a bare object (e.g.
  // public_private_split) instead of a one-element array — treat both alike.
  const list = Array.isArray(rows) ? rows : rows && typeof rows === 'object' ? [rows] : [];
  return list.filter(
    (row) =>
      row &&
      typeof row === 'object' &&
      Object.entries(row).some(
        ([k, v]) => !ROW_META_KEYS.includes(k) && !isMissing(v),
      ),
  );
}

/* ------------------------------------------------------------------ */
/* Payload resolution                                                  */
/* ------------------------------------------------------------------ */

function resolvePlacements(college: any): Record<string, any> {
  const full =
    college?.placement_file ||
    college?.files?.['placements.json'] ||
    college?.raw_data?.raw_data?.placements ||
    college?.raw_data?.placements ||
    null;

  let payload: Record<string, any> = {};

  if (full && typeof full === 'object') {
    const nested =
      full.placements && typeof full.placements === 'object'
        ? full.placements
        : {};
    // Root fields are the most complete; nested `placements` is the legacy
    // block that duplicated a subset of them.
    payload = { ...nested, ...full };
  }

  const limited = college?.placements;
  if (limited && typeof limited === 'object') {
    for (const key of Object.keys(limited)) {
      if (payload[key] === undefined || payload[key] === null || payload[key] === '') {
        payload[key] = limited[key];
      }
    }
  }

  delete payload.placements;
  return payload;
}

/* ------------------------------------------------------------------ */
/* Presentation pieces — cards where cards help, tables where they do  */
/* ------------------------------------------------------------------ */

const cardStyle: React.CSSProperties = {
  background: '#fff',
  border: '1px solid var(--border-color, #e2e8f0)',
  borderRadius: 16,
  padding: '18px 20px',
  boxShadow: '0 1px 2px rgba(7, 6, 66, 0.05)',
};

const gridStyle: React.CSSProperties = {
  display: 'grid',
  gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))',
  gap: 14,
};

function Section({
  icon,
  title,
  subtitle,
  children,
}: {
  icon?: React.ReactNode;
  title: string;
  subtitle?: string;
  children: React.ReactNode;
}) {
  return (
    <section className="content-section">
      <h2 className="section-title">
        {icon ? <span style={{ display: 'inline-flex', marginRight: 8, verticalAlign: 'middle' }}>{icon}</span> : null}
        {title}
      </h2>
      {subtitle ? (
        <p style={{ margin: '-4px 0 14px', color: 'var(--text-muted, #64748b)', fontSize: 13, lineHeight: 1.5 }}>
          {subtitle}
        </p>
      ) : null}
      {children}
    </section>
  );
}

type StatItem = { label: string; value: any; format?: (value: any) => string };

/** Only metrics the institution actually published become cards — no dash rows. */
function StatCards({ items }: { items: StatItem[] }) {
  const present = items.filter((item) => !isMissing(item.value));
  if (!present.length) return null;
  return (
    <div style={gridStyle}>
      {present.map((item) => {
        const text = item.format ? item.format(item.value) : fmtText(item.value);
        return (
          <div key={item.label} style={cardStyle}>
            <div style={{ fontSize: 11, fontWeight: 700, letterSpacing: 0.6, textTransform: 'uppercase', color: 'var(--text-muted, #64748b)' }}>
              {item.label}
            </div>
            <div style={{ fontSize: text.length > 26 ? 16 : 20, fontWeight: 800, color: 'var(--secondary, #070642)', marginTop: 6, lineHeight: 1.3, wordBreak: 'break-word' }}>
              {text}
            </div>
          </div>
        );
      })}
    </div>
  );
}

function RateRing({ value }: { value: any }) {
  const pct = Math.max(0, Math.min(100, asPercentNumber(value) ?? 0));
  return (
    <div
      aria-hidden
      style={{
        width: 84,
        height: 84,
        borderRadius: '50%',
        background: `conic-gradient(var(--primary, #9a3197) ${pct}%, #f3e8f5 ${pct}%)`,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        flexShrink: 0,
      }}
    >
      <div
        style={{
          width: 62,
          height: 62,
          borderRadius: '50%',
          background: '#fff',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          fontSize: 16,
          fontWeight: 800,
          color: 'var(--secondary, #070642)',
        }}
      >
        {fmtPercent(value)}
      </div>
    </div>
  );
}

function Meter({ percent }: { percent: number }) {
  const width = Math.max(0, Math.min(100, percent));
  return (
    <div style={{ height: 8, borderRadius: 999, background: '#f3e8f5', overflow: 'hidden', flex: 1, minWidth: 90 }}>
      <div style={{ width: `${width}%`, height: '100%', borderRadius: 999, background: 'linear-gradient(90deg, var(--secondary, #070642), var(--primary, #9a3197))' }} />
    </div>
  );
}

function MetaPill({ label, value }: { label: string; value: any }) {
  if (isMissing(value) || value === false) return null;
  const text = value === true ? 'Yes' : fmtText(value);
  return (
    <span
      style={{
        display: 'inline-flex',
        alignItems: 'center',
        gap: 6,
        padding: '7px 13px',
        borderRadius: 999,
        background: 'var(--primary-light, #fef1fb)',
        border: '1px solid rgba(154, 49, 151, 0.22)',
        color: 'var(--secondary, #070642)',
        fontSize: 13,
        lineHeight: 1.35,
      }}
    >
      <strong style={{ color: 'var(--text-muted, #64748b)', fontWeight: 600 }}>{label}:</strong>
      <span style={{ fontWeight: 600 }}>{text}</span>
    </span>
  );
}

function Chips({ items }: { items: any[] }) {
  if (!items.length) return <p style={{ color: 'var(--text-muted, #64748b)', fontSize: 14 }}>No data published.</p>;
  return (
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
      {items.map((item, index) => {
        const text = fmtText(item);
        return (
          <span
            key={`${text}-${index}`}
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              padding: '7px 14px',
              borderRadius: 999,
              background: 'var(--primary-light, #fef1fb)',
              border: '1px solid rgba(154, 49, 151, 0.22)',
              color: 'var(--secondary, #070642)',
              fontSize: 13,
              fontWeight: 600,
              lineHeight: 1.35,
            }}
          >
            {text}
          </span>
        );
      })}
    </div>
  );
}

/**
 * Generic table for year-by-year / breakdown records. Columns are the union
 * of keys across rows (each college publishes a different subset), all-missing
 * columns are dropped, all-null rows are dropped, source columns become links.
 */
function ObjectTable({
  rows,
  order,
  labels,
  currency,
  emptyText = 'No data published.',
}: {
  rows: any[];
  order?: string[];
  labels?: Record<string, string>;
  currency?: string;
  emptyText?: string;
}) {
  const kept = usableRows(rows);
  if (!kept.length) {
    return <p style={{ color: 'var(--text-muted, #64748b)', fontSize: 14, margin: 0 }}>{emptyText}</p>;
  }

  const presentKeys = new Set<string>();
  const appearance: string[] = [];
  kept.forEach((row) => {
    Object.entries(row).forEach(([k, v]) => {
      if (isMissing(v)) return;
      if (v && typeof v === 'object' && !Array.isArray(v)) return;
      if (!presentKeys.has(k)) {
        presentKeys.add(k);
        appearance.push(k);
      }
    });
  });

  const preferred = (order || []).filter((k) => presentKeys.has(k));
  const columns = [...preferred, ...appearance.filter((k) => !preferred.includes(k))];
  if (!columns.length) {
    return <p style={{ color: 'var(--text-muted, #64748b)', fontSize: 14, margin: 0 }}>{emptyText}</p>;
  }

  return (
    <div style={{ overflowX: 'auto' }}>
      <table className="data-table">
        <thead>
          <tr>
            {columns.map((key) => (
              <th key={key} style={{ textAlign: 'left', whiteSpace: 'nowrap' }}>
                {labels?.[key] || titleCase(key)}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {kept.map((row, rowIndex) => (
            <tr key={rowIndex}>
              {columns.map((key) => {
                const value = row?.[key];
                if (isUrlKey(key) && isHttpUrl(value)) {
                  return (
                    <td key={key} style={{ verticalAlign: 'top' }}>
                      <a
                        href={String(value).trim()}
                        target="_blank"
                        rel="noopener noreferrer"
                        style={{ color: 'var(--primary, #9a3197)', fontWeight: 600, fontSize: 13, whiteSpace: 'nowrap' }}
                      >
                        Source ↗
                      </a>
                    </td>
                  );
                }
                return (
                  <td key={key} style={{ verticalAlign: 'top', fontWeight: key === 'year' ? 700 : undefined }}>
                    {formatByKey(key, value, currency)}
                  </td>
                );
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function NestedObject({ value }: { value: any }) {
  let normalized = value;
  if (typeof normalized === 'string') {
    const trimmed = normalized.trim();
    if (trimmed.startsWith('{') || trimmed.startsWith('[')) {
      try {
        normalized = JSON.parse(trimmed);
      } catch {
        return <p style={{ fontSize: 14, lineHeight: 1.6 }}>{trimmed}</p>;
      }
    } else {
      return <p style={{ fontSize: 14, lineHeight: 1.6 }}>{trimmed}</p>;
    }
  }
  if (!normalized || typeof normalized !== 'object') {
    return <p style={{ fontSize: 14 }}>{fmtText(normalized)}</p>;
  }
  if (Array.isArray(normalized)) {
    if (normalized.length === 0) {
      return <p style={{ margin: 0, color: 'var(--text-muted, #64748b)', fontSize: 14 }}>No data published.</p>;
    }
    return (
      <ul style={{ margin: 0, paddingLeft: 20, fontSize: 14, lineHeight: 1.7 }}>
        {normalized.map((item, index) => (
          <li key={index}>{valueText(item)}</li>
        ))}
      </ul>
    );
  }
  if (Object.keys(normalized).length === 0) {
    return <p style={{ margin: 0, color: 'var(--text-muted, #64748b)', fontSize: 14 }}>No data published.</p>;
  }
  // A note object usually carries one human-readable explanation plus flags.
  if (normalized.explanation) {
    return (
      <div className="info-callout" style={{ lineHeight: 1.65 }}>
        {fmtText(normalized.explanation)}
        {Object.keys(normalized).filter((k) => k !== 'explanation' && !isMissing(normalized[k])).length > 0 && (
          <div style={{ marginTop: 8, fontSize: 13, color: 'var(--text-muted, #64748b)' }}>
            {Object.keys(normalized)
              .filter((k) => k !== 'explanation' && !isMissing(normalized[k]))
              .map((k) => `${titleCase(k)}: ${valueText(normalized[k])}`)
              .join(' · ')}
          </div>
        )}
      </div>
    );
  }
  const entries = Object.entries(normalized).filter(([, v]) => !isMissing(v));
  if (!entries.length) return <p style={{ margin: 0, color: 'var(--text-muted, #64748b)', fontSize: 14 }}>No data published.</p>;
  return (
    <div style={gridStyle}>
      {entries.map(([key, v]) => {
        const text = valueText(v);
        const long = text.length > 90;
        return (
          <div key={key} style={{ ...cardStyle, gridColumn: long ? '1 / -1' : undefined }}>
            <div style={{ fontSize: 11, fontWeight: 700, letterSpacing: 0.6, textTransform: 'uppercase', color: 'var(--text-muted, #64748b)' }}>
              {titleCase(key)}
            </div>
            {isUrlKey(key) && isHttpUrl(v) ? (
              <a
                href={String(v).trim()}
                target="_blank"
                rel="noopener noreferrer"
                style={{ display: 'inline-flex', alignItems: 'center', gap: 4, marginTop: 6, color: 'var(--primary, #9a3197)', fontWeight: 600, fontSize: 13, wordBreak: 'break-all' }}
              >
                Open link <ExternalLink size={12} />
              </a>
            ) : (
              <div style={{ fontSize: 15, fontWeight: 700, color: 'var(--secondary, #070642)', marginTop: 6, lineHeight: 1.45, wordBreak: 'break-word' }}>
                {text}
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}

function TextBlock({ title, text }: { title: string; text: any }) {
  if (isMissing(text)) return null;
  return (
    <div className="info-callout" style={{ marginTop: 0, height: '100%' }}>
      <strong>{title}</strong>
      <div style={{ marginTop: 6, lineHeight: 1.6 }}>{fmtText(text)}</div>
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Main component                                                      */
/* ------------------------------------------------------------------ */

export default function PlacementsTab({ college }: Props) {
  const payload = resolvePlacements(college);
  const currency =
    (typeof payload.salary_currency === 'string' && payload.salary_currency) ||
    (typeof payload.package_currency === 'string' && payload.package_currency) ||
    '';

  const trendView = useInView();
  const sectorView = useInView();
  const genderView = useInView();

  const trendRows: any[] = Array.isArray(payload.placement_statistics_3year) && payload.placement_statistics_3year.length > 0
    ? payload.placement_statistics_3year
    : (Array.isArray(payload.multi_year_history) ? payload.multi_year_history : []);

  const trendChartData = trendRows.map((row) => ({
    year: String(row.year ?? row.academic_year ?? ''),
    average_package: row.average_package ?? row.highest_package ?? 0,
    employment_rate_percent: row.placement_rate_percent ?? row.employment_rate_percent ?? 0,
    package_currency: row.salary_currency || row.package_currency || currency,
  })).filter((row) => row.year);

  const hasTrendChart = trendChartData.some((row) => {
    const pkg = Number(String(row.average_package).replace(/[^0-9.]/g, '')) || 0;
    const rate = Number(row.employment_rate_percent) || 0;
    return pkg > 0 || rate > 0;
  });

  // Sectors: merge sector_breakdown + career_destinations by (year, sector) so
  // the same sector is never shown twice with half its fields each time.
  const sectorMap = new Map<string, any>();
  const addSectorRows = (rows: any) => {
    if (!Array.isArray(rows)) return;
    rows.forEach((row: any) => {
      if (!row || typeof row !== 'object') return;
      const key = `${row.year ?? ''}|${String(row.sector ?? '').trim().toLowerCase()}`;
      const existing = sectorMap.get(key) || {};
      sectorMap.set(key, { ...existing, ...Object.fromEntries(Object.entries(row).filter(([, v]) => !isMissing(v))) });
    });
  };
  addSectorRows(payload.sector_breakdown);
  addSectorRows(payload.career_destinations);
  const sectorRows: any[] = Array.from(sectorMap.values()).filter((row) => !isMissing(row.sector));
  const sectorHasDetails = sectorRows.some(
    (row) =>
      asPercentNumber(row.percentage ?? row.percent) !== null ||
      !isMissing(row.companies) ||
      !isMissing(row.key_companies) ||
      !isMissing(row.companies_count) ||
      !isMissing(row.students_count),
  );

  const sectorChartData = sectorRows.map((row) => ({
    year: row.year ?? '',
    sector: row.sector ?? '',
    companies: row.companies_count ?? row.companies ?? '',
    percent: Number(row.percentage ?? row.percent ?? 0) || 0,
  }));

  const hasSectorChart = sectorChartData.some((row) => row.percent > 0);

  const genderRows: any[] = Array.isArray(payload.gender_based_placements) ? payload.gender_based_placements : [];
  const usableGenderRows = usableRows(genderRows);
  const hasGenderChart = usableGenderRows.some(
    (row) => Number(row.male_percent) > 0 || Number(row.female_percent) > 0,
  );

  const headlineRate = !isMissing(payload.placement_rate_percent)
    ? payload.placement_rate_percent
    : payload.employment_rate_percent;

  const outcomeItems: StatItem[] = [
    { label: 'Graduates surveyed', value: payload.graduates_surveyed, format: fmtNumber },
    { label: 'Students opted out', value: payload.students_opted_out, format: fmtNumber },
    { label: 'Higher studies', value: payload.students_higher_studies, format: fmtNumber },
    { label: 'Entrepreneurship', value: payload.students_entrepreneurship, format: fmtNumber },
    { label: 'UG students', value: payload.ug_students, format: fmtNumber },
    { label: 'PG students', value: payload.pg_students, format: fmtNumber },
    { label: 'PhD students', value: payload.phd_students, format: fmtNumber },
  ];

  const funnelStages: StatItem[] = [
    { label: 'Registered', value: payload.total_registered_students, format: fmtNumber },
    { label: 'Eligible', value: payload.total_eligible_students, format: fmtNumber },
    { label: 'Graduating', value: payload.total_graduating_students, format: fmtNumber },
    { label: 'Placed', value: payload.total_students_placed, format: fmtNumber },
    { label: 'Employed', value: payload.graduates_employed, format: fmtNumber },
  ].filter((stage) => !isMissing(stage.value));

  const secondaryStats: StatItem[] = [
    { label: 'Total offers', value: payload.total_offers, format: fmtNumber },
    { label: 'New recruiters', value: payload.new_recruiters, format: fmtNumber },
    { label: 'Highest package', value: payload.highest_package, format: (v) => fmtMoney(v, currency) },
    { label: 'Median package', value: payload.median_package, format: (v) => fmtMoney(v, currency) },
    { label: 'Lowest package', value: payload.lowest_package, format: (v) => fmtMoney(v, currency) },
    { label: 'Average starting salary', value: payload.average_starting_salary, format: (v) => fmtMoney(v, currency) },
    { label: 'Median starting salary', value: payload.median_starting_salary, format: (v) => fmtMoney(v, currency) },
  ];

  const recruiterCount = !isMissing(payload.companies_visited ?? payload.total_companies_visited)
    ? (payload.companies_visited ?? payload.total_companies_visited)
    : null;

  const recruiters = dedupeStrings([
    ...(Array.isArray(payload.top_recruiters) ? payload.top_recruiters : []),
    ...(Array.isArray(payload.top_employers) ? payload.top_employers : []),
  ]);

  const consumed = new Set([
    'institution_name', 'institution_type', 'country', 'state',
    'reporting_batch_or_year', 'placement_season', 'data_as_of',
    'primary_source', 'latest_year', 'verification_date', 'updated_for_year', 'partial_list',
    'placement_rate_percent', 'employment_rate_percent',
    'total_students_placed', 'total_offers', 'companies_visited',
    'total_companies_visited', 'new_recruiters',
    'highest_package', 'average_package', 'median_package', 'lowest_package',
    'average_starting_salary', 'median_starting_salary',
    'salary_currency', 'package_currency',
    'total_registered_students', 'total_eligible_students',
    'total_graduating_students', 'graduates_surveyed', 'graduates_employed',
    'students_opted_out', 'students_higher_studies', 'students_entrepreneurship',
    'ug_students', 'pg_students', 'phd_students',
    'top_recruiters', 'top_employers',
    'career_destinations', 'sector_breakdown', 'branch_or_program_breakdown',
    'ug_pg_breakdown', 'placement_statistics_3year',
    'employment_statistics_3year', 'salary_comparison', 'multi_year_history',
    'salary_distribution', 'public_private_split',
    'gender_based_placements', 'internship_data',
    'salary_definition', 'placement_definition',
    'highlights_summary', 'notable_achievements_callout', 'conflicts',
    'data_sources', 'notes', 'total',
  ]);

  const extraKeys = Object.keys(payload).filter(
    (key) => !consumed.has(key) && !isMissing(payload[key]),
  );
  const extraScalarKeys = extraKeys.filter(
    (key) => !(Array.isArray(payload[key]) && payload[key].some((v: any) => v && typeof v === 'object')),
  );
  const extraTableKeys = extraKeys.filter((key) => !extraScalarKeys.includes(key));

  const placementSources = payload.data_sources;
  const sourceList: Array<{ title: string; url?: string; type?: string }> = [];
  if (Array.isArray(placementSources)) {
    placementSources.forEach((source: any, index: number) => {
      if (typeof source === 'string') {
        sourceList.push({ title: `Source ${index + 1}`, url: source.trim(), type: 'official' });
      } else if (source && typeof source === 'object') {
        const url = source.url || source.link || source.source_url;
        sourceList.push({
          title: source.title || source.name || url || `Source ${index + 1}`,
          url,
          type: source.type || source.category,
        });
      }
    });
  }

  const money = (v: any) => fmtMoney(v, currency);

  // Program-wise: fields differ per college, so discover them from the data.
  const programRows: any[] = Array.isArray(payload.branch_or_program_breakdown)
    ? payload.branch_or_program_breakdown.filter((r: any) => r && typeof r === 'object')
    : [];
  const programFieldKeys: string[] = Array.from(
    programRows.reduce((set: Set<string>, row: any) => {
      Object.entries(row).forEach(([k, v]) => {
        if (['program', 'branch', 'year', 'period', 'source_url', 'source', 'note', 'notes'].includes(k)) return;
        if (!isMissing(v) && (Array.isArray(v) || typeof v !== 'object')) set.add(k);
      });
      return set;
    }, new Set<string>()),
  );
  const programRateKey = ['placement_rate_percent', 'employment_rate_percent', 'percent_of_graduates', 'percentage', 'percent']
    .find((k) => programRows.some((r: any) => asPercentNumber(r?.[k]) !== null));

  return (
    <div className="tab-content">
      {/* ---------------------------------------------------------- */}
      {/* Report context — pill strip, not a table                   */}
      {/* ---------------------------------------------------------- */}
      <Section icon={<FileText size={20} />} title="Placement Report">
        {!isMissing(payload.institution_name) ? (
          <p style={{ margin: '0 0 12px', fontSize: 16, fontWeight: 700, color: 'var(--secondary, #070642)' }}>
            {fmtText(payload.institution_name)}
          </p>
        ) : null}
        <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
          <MetaPill label="Reporting batch / year" value={payload.reporting_batch_or_year} />
          <MetaPill label="Placement season" value={payload.placement_season} />
          <MetaPill label="Data as of" value={payload.data_as_of} />
          <MetaPill label="Latest year" value={payload.latest_year} />
          <MetaPill label="Verified" value={payload.verification_date} />
          <MetaPill label="Updated for" value={payload.updated_for_year} />
          <MetaPill label="Country" value={payload.country} />
          <MetaPill label="State / campuses" value={payload.state} />
          <MetaPill label="Institution type" value={payload.institution_type} />
          <MetaPill label="Total records" value={payload.total} />
          <MetaPill label="Partial list" value={payload.partial_list} />
        </div>
        {payload.primary_source ? (
          <p style={{ marginTop: 12, fontSize: 13, color: 'var(--text-muted, #64748b)' }}>
            Primary source:{' '}
            <a
              href={String(payload.primary_source)}
              target="_blank"
              rel="noopener noreferrer"
              style={{ color: 'var(--primary, #9a3197)', fontWeight: 600 }}
            >
              {String(payload.primary_source)}
            </a>
          </p>
        ) : null}
      </Section>

      {/* ---------------------------------------------------------- */}
      {/* Headline KPIs — bento cards, missing metrics hidden        */}
      {/* ---------------------------------------------------------- */}
      <Section
        icon={<PercentCircle size={20} />}
        title={`Placement Statistics${isMissing(payload.latest_year) ? '' : ` (${payload.latest_year})`}`}
      >
        <div style={gridStyle}>
          {!isMissing(headlineRate) ? (
            <div style={{ ...cardStyle, display: 'flex', alignItems: 'center', gap: 16 }}>
              <RateRing value={headlineRate} />
              <div>
                <div style={{ fontSize: 11, fontWeight: 700, letterSpacing: 0.6, textTransform: 'uppercase', color: 'var(--text-muted, #64748b)' }}>
                  {!isMissing(payload.placement_rate_percent) ? 'Placement rate' : 'Employment rate'}
                </div>
                <p style={{ margin: '6px 0 0', fontSize: 12.5, lineHeight: 1.5, color: 'var(--text-muted, #64748b)' }}>
                  Share of the graduating cohort placed
                </p>
              </div>
            </div>
          ) : null}
          <StatCards
            items={[
              { label: 'Average package', value: payload.average_package, format: money },
              { label: 'Companies visited', value: recruiterCount, format: fmtNumber },
              { label: 'Students placed', value: payload.total_students_placed, format: fmtNumber },
              { label: 'Median package', value: payload.median_package, format: money },
            ]}
          />
        </div>
        <div style={{ marginTop: 14 }}>
          <StatCards items={secondaryStats} />
        </div>
        {(!isMissing(payload.salary_currency) || !isMissing(payload.package_currency)) ? (
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginTop: 12 }}>
            <MetaPill label="Salary currency" value={payload.salary_currency} />
            <MetaPill label="Package currency" value={payload.package_currency} />
          </div>
        ) : null}
      </Section>

      {/* ---------------------------------------------------------- */}
      {/* Student outcomes — funnel + remaining counts               */}
      {/* ---------------------------------------------------------- */}
      {(funnelStages.length > 0 || outcomeItems.some((i) => !isMissing(i.value))) ? (
        <Section
          icon={<Users size={20} />}
          title="Student Outcomes & Cohort"
          subtitle="The counts behind the headline rate, from registration to placement."
        >
          {funnelStages.length > 1 ? (
            <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'stretch', gap: 10, marginBottom: 14 }}>
              {funnelStages.map((stage, index) => (
                <React.Fragment key={stage.label}>
                  <div style={{ ...cardStyle, flex: '1 1 130px', textAlign: 'center', padding: '16px 12px' }}>
                    <div style={{ fontSize: 22, fontWeight: 800, color: 'var(--secondary, #070642)' }}>
                      {stage.format ? stage.format(stage.value) : fmtText(stage.value)}
                    </div>
                    <div style={{ fontSize: 11, fontWeight: 700, letterSpacing: 0.6, textTransform: 'uppercase', color: 'var(--text-muted, #64748b)', marginTop: 4 }}>
                      {stage.label}
                    </div>
                  </div>
                  {index < funnelStages.length - 1 ? (
                    <span aria-hidden style={{ alignSelf: 'center', color: 'var(--primary, #9a3197)', fontWeight: 800, fontSize: 18 }}>→</span>
                  ) : null}
                </React.Fragment>
              ))}
            </div>
          ) : funnelStages.length === 1 ? (
            <div style={{ marginBottom: 14 }}>
              <StatCards items={funnelStages} />
            </div>
          ) : null}
          <StatCards items={outcomeItems} />
        </Section>
      ) : null}

      {/* ---------------------------------------------------------- */}
      {/* Highlights — gradient callout                              */}
      {/* ---------------------------------------------------------- */}
      {(payload.highlights_summary || payload.notable_achievements_callout) ? (
        <Section icon={<Award size={20} />} title="Highlights & Achievements">
          <div
            style={{
              borderRadius: 18,
              padding: '24px 26px',
              background: 'linear-gradient(120deg, var(--secondary, #070642) 0%, var(--primary, #9a3197) 130%)',
              color: '#fff',
              lineHeight: 1.7,
              fontSize: 15,
            }}
          >
            {!isMissing(payload.highlights_summary) ? <p style={{ margin: 0 }}>{fmtText(payload.highlights_summary)}</p> : null}
            {!isMissing(payload.notable_achievements_callout) ? (
              <p style={{ margin: isMissing(payload.highlights_summary) ? 0 : '12px 0 0', paddingTop: isMissing(payload.highlights_summary) ? 0 : 12, borderTop: isMissing(payload.highlights_summary) ? undefined : '1px solid rgba(255,255,255,0.25)', fontSize: 13.5, opacity: 0.92 }}>
                {fmtText(payload.notable_achievements_callout)}
              </p>
            ) : null}
          </div>
        </Section>
      ) : null}

      {/* ---------------------------------------------------------- */}
      {/* Recruiters — merged, deduped chips                         */}
      {/* ---------------------------------------------------------- */}
      {recruiters.length > 0 ? (
        <Section
          icon={<Building2 size={20} />}
          title={`Recruiters & Employers (${recruiters.length})`}
          subtitle="Companies and organisations recruiting from this institution."
        >
          <Chips items={recruiters} />
        </Section>
      ) : null}

      {/* ---------------------------------------------------------- */}
      {/* Trends — chart + compact table (year comparison is tabular) */}
      {/* ---------------------------------------------------------- */}
      {usableRows(payload.placement_statistics_3year).length > 0 ? (
        <Section
          icon={<TrendingUp size={20} />}
          title="Placement Statistics (3-Year)"
          subtitle="Year-by-year placement, salary and recruiter counts."
        >
          {hasTrendChart ? (
            <div ref={trendView.ref} className="chart-card-full" style={{ marginBottom: 20 }}>
              <PlacementBarChart
                data={trendChartData as any}
                animate={trendView.inView}
                country={payload.country || college?.country}
              />
            </div>
          ) : null}
          <ObjectTable
            rows={payload.placement_statistics_3year}
            currency={currency}
            order={[
              'year', 'academic_year', 'placement_rate_percent',
              'employment_rate_percent', 'students_placed', 'placed_students',
              'students_registered', 'companies_count', 'average_package',
              'highest_package', 'median_package', 'total_offers', 'mode',
              'note', 'notes', 'source_url', 'source',
            ]}
            labels={{
              year: 'Year',
              academic_year: 'Academic year',
              placement_rate_percent: 'Placement rate',
              employment_rate_percent: 'Employment rate',
              students_placed: 'Students placed',
              placed_students: 'Placed students',
              students_registered: 'Students registered',
              companies_count: 'Companies',
              average_package: 'Average package',
              highest_package: 'Highest package',
              median_package: 'Median package',
              total_offers: 'Offers',
              mode: 'Mode',
              source_url: 'Source',
              source: 'Source',
            }}
          />
        </Section>
      ) : null}

      {usableRows(payload.employment_statistics_3year).length > 0 ? (
        <Section icon={<Briefcase size={20} />} title="Employment Statistics (3-Year)">
          <ObjectTable
            rows={payload.employment_statistics_3year}
            currency={currency}
            order={['year', 'academic_year', 'employment_rate_percent', 'graduates_employed', 'placed_students', 'graduates_surveyed', 'students_registered', 'companies_count', 'mode', 'note', 'notes', 'source_url', 'source']}
            labels={{ source_url: 'Source', source: 'Source' }}
          />
        </Section>
      ) : null}

      {usableRows(payload.multi_year_history).length > 0 ? (
        <Section icon={<TrendingUp size={20} />} title="Multi-Year History">
          <ObjectTable
            rows={payload.multi_year_history}
            currency={currency}
            order={['year', 'academic_year', 'placement_rate_percent', 'employment_rate_percent', 'students_registered', 'students_placed', 'placed_students', 'companies_count', 'average_package', 'highest_package', 'median_package', 'note', 'notes', 'source_url', 'source']}
            labels={{ source_url: 'Source', source: 'Source' }}
          />
        </Section>
      ) : null}

      {usableRows(payload.salary_comparison).length > 0 ? (
        <Section icon={<TrendingUp size={20} />} title="Salary Comparison">
          <ObjectTable
            rows={payload.salary_comparison}
            currency={currency}
            order={['year', 'academic_year', 'level', 'average_package', 'highest_package', 'median_package', 'national_median', 'placement_rate_percent', 'employment_rate_percent', 'note', 'notes', 'source_url', 'source']}
            labels={{ source_url: 'Source', source: 'Source' }}
          />
        </Section>
      ) : null}

      {usableRows(payload.salary_distribution).length > 0 ? (
        <Section icon={<TrendingUp size={20} />} title="Salary Distribution">
          <ObjectTable rows={payload.salary_distribution} currency={currency} order={['year', 'band', 'graduates', 'percent_of_employed']} />
        </Section>
      ) : null}

      {usableRows(payload.public_private_split).length > 0 ? (
        <Section icon={<Briefcase size={20} />} title="Public vs Private Sector">
          <ObjectTable rows={payload.public_private_split} currency={currency} />
        </Section>
      ) : null}

      {/* ---------------------------------------------------------- */}
      {/* Sectors — bars when numbers exist, chips when only names   */}
      {/* ---------------------------------------------------------- */}
      {sectorRows.length > 0 ? (
        <Section
          icon={<Briefcase size={20} />}
          title="Sector-wise Placements"
          subtitle="Where graduates go, by industry sector."
        >
          {sectorHasDetails ? (
            <>
              {hasSectorChart ? (
                <div ref={sectorView.ref} className="chart-card-full" style={{ marginBottom: 20 }}>
                  <SectorBarChart data={sectorChartData as any} animate={sectorView.inView} />
                </div>
              ) : null}
              <div style={{ display: 'grid', gap: 12 }}>
                {sectorRows.map((row: any, index: number) => {
                  const pct = asPercentNumber(row.percentage ?? row.percent);
                  const companies = row.companies || row.key_companies || row.companies_count;
                  return (
                    <div key={index} style={cardStyle}>
                      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', gap: 12, flexWrap: 'wrap' }}>
                        <span style={{ fontSize: 15, fontWeight: 700, color: 'var(--secondary, #070642)' }}>
                          {fmtText(row.sector)}
                          {!isMissing(row.year) ? (
                            <span style={{ marginLeft: 8, fontSize: 12, fontWeight: 600, color: 'var(--text-muted, #64748b)' }}>{fmtText(row.year)}</span>
                          ) : null}
                        </span>
                        {pct !== null ? (
                          <span style={{ display: 'flex', alignItems: 'center', gap: 12, flex: '1 1 200px', justifyContent: 'flex-end' }}>
                            <Meter percent={pct} />
                            <strong style={{ color: 'var(--primary, #9a3197)', fontSize: 15, minWidth: 52, textAlign: 'right' }}>
                              {fmtPercent(pct)}
                            </strong>
                          </span>
                        ) : null}
                      </div>
                      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 14, marginTop: 8, fontSize: 13, color: 'var(--text-muted, #64748b)' }}>
                        {!isMissing(companies) ? <span>Companies: <strong style={{ color: 'var(--secondary, #070642)' }}>{fmtText(companies)}</strong></span> : null}
                        {!isMissing(row.students_count) ? <span>Students: <strong style={{ color: 'var(--secondary, #070642)' }}>{fmtNumber(row.students_count)}</strong></span> : null}
                      </div>
                    </div>
                  );
                })}
              </div>
            </>
          ) : (
            <Chips items={dedupeStrings(sectorRows.map((r: any) => r.sector))} />
          )}
        </Section>
      ) : null}

      {/* ---------------------------------------------------------- */}
      {/* Program-wise — generic cards built from each college's keys */}
      {/* ---------------------------------------------------------- */}
      {programRows.length > 0 ? (
        <Section
          icon={<GraduationCap size={20} />}
          title="Program-wise Placement"
          subtitle="Placement outcomes for the institution's major programme groups."
        >
          {programFieldKeys.length === 0 ? (
            <Chips items={dedupeStrings(programRows.map((r: any) => r.program || r.branch))} />
          ) : (
            <div style={gridStyle}>
              {programRows.map((row: any, index: number) => {
                const rate = programRateKey ? asPercentNumber(row?.[programRateKey]) : null;
                const subParts = [row.year, row.period].filter((v) => !isMissing(v)).map((v) => fmtText(v));
                const sourceUrl = isHttpUrl(row.source_url) ? row.source_url : isHttpUrl(row.source) ? row.source : null;
                const noteText = !isMissing(row.note) ? row.note : row.notes;
                const fields = programFieldKeys.filter(
                  (k) => k !== programRateKey && !isMissing(row?.[k]) && (Array.isArray(row[k]) || typeof row[k] !== 'object'),
                );
                return (
                  <div key={index} style={cardStyle}>
                    <div style={{ fontSize: 16, fontWeight: 800, color: 'var(--secondary, #070642)', lineHeight: 1.3 }}>
                      {fmtText(row.program || row.branch || `Program ${index + 1}`)}
                    </div>
                    {subParts.length ? (
                      <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--text-muted, #64748b)', marginTop: 2 }}>{subParts.join(' · ')}</div>
                    ) : null}
                    {rate !== null ? (
                      <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginTop: 12 }}>
                        <Meter percent={rate} />
                        <strong style={{ color: 'var(--primary, #9a3197)', fontSize: 14, whiteSpace: 'nowrap' }}>{fmtPercent(rate)}</strong>
                      </div>
                    ) : null}
                    {fields.length ? (
                      <dl style={{ margin: '12px 0 0', display: 'grid', gap: 7 }}>
                        {fields.map((k) => (
                          <div key={k} style={{ display: 'flex', justifyContent: 'space-between', gap: 12, fontSize: 13 }}>
                            <dt style={{ color: 'var(--text-muted, #64748b)' }}>{titleCase(k)}</dt>
                            <dd style={{ margin: 0, fontWeight: 600, color: 'var(--secondary, #070642)', textAlign: 'right', wordBreak: 'break-word' }}>
                              {formatByKey(k, row[k], currency)}
                            </dd>
                          </div>
                        ))}
                      </dl>
                    ) : null}
                    {!isMissing(noteText) ? (
                      <p style={{ margin: '10px 0 0', fontSize: 12.5, lineHeight: 1.55, color: 'var(--text-muted, #64748b)' }}>{valueText(noteText)}</p>
                    ) : null}
                    {sourceUrl ? (
                      <a href={String(sourceUrl).trim()} target="_blank" rel="noopener noreferrer" style={{ display: 'inline-flex', alignItems: 'center', gap: 4, marginTop: 10, color: 'var(--primary, #9a3197)', fontWeight: 600, fontSize: 12.5 }}>
                        Source <ExternalLink size={12} />
                      </a>
                    ) : null}
                  </div>
                );
              })}
            </div>
          )}
        </Section>
      ) : null}

      {usableRows(payload.ug_pg_breakdown).length > 0 ? (
        <Section icon={<GraduationCap size={20} />} title="UG / PG Breakdown">
          <ObjectTable
            rows={payload.ug_pg_breakdown}
            currency={currency}
            order={['year', 'level', 'graduates', 'enrolled', 'degrees_conferred', 'salary_year', 'full_time_employment_percent', 'median_full_time_salary', 'source', 'source_url']}
            labels={{ source: 'Source', source_url: 'Source' }}
          />
        </Section>
      ) : null}

      {usableGenderRows.length > 0 ? (
        <Section icon={<Users size={20} />} title="Gender-based Placements">
          {hasGenderChart ? (
            <div ref={genderView.ref} style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))', gap: 16 }}>
              {usableGenderRows.map((row: any, index: number) => (
                <div key={index} style={{ ...cardStyle, textAlign: 'center' }}>
                  <div style={{ fontSize: 13, fontWeight: 700, color: 'var(--secondary, #070642)', marginBottom: 8 }}>
                    {row.year || `Year ${index + 1}`}
                  </div>
                  <div style={{ height: 200 }}>
                    <GenderDonutChart
                      male={Number(row.male_percent) || 0}
                      female={Number(row.female_percent) || 0}
                      animate={genderView.inView}
                      compact
                    />
                  </div>
                  <div style={{ display: 'flex', justifyContent: 'center', flexWrap: 'wrap', gap: 16, marginTop: 8, fontSize: 12.5, color: 'var(--text-muted, #64748b)' }}>
                    {!isMissing(row.male_placed) ? <span>Male placed: <strong>{fmtNumber(row.male_placed)}</strong></span> : null}
                    {!isMissing(row.female_placed) ? <span>Female placed: <strong>{fmtNumber(row.female_placed)}</strong></span> : null}
                    {!isMissing(row.total_placed) ? <span>Total: <strong>{fmtNumber(row.total_placed)}</strong></span> : null}
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <ObjectTable
              rows={genderRows}
              currency={currency}
              order={['year', 'male_placed', 'female_placed', 'total_placed', 'male_percent', 'female_percent', 'source_url', 'source']}
              labels={{ source_url: 'Source', source: 'Source' }}
            />
          )}
        </Section>
      ) : null}

      {/* ---------------------------------------------------------- */}
      {/* Internship / definitions / conflicts                       */}
      {/* ---------------------------------------------------------- */}
      {payload.internship_data && !isMissing(payload.internship_data) ? (
        <Section icon={<Building2 size={20} />} title="Internships & Industry Agreements">
          <NestedObject value={payload.internship_data} />
        </Section>
      ) : null}

      {(payload.salary_definition || payload.placement_definition) ? (
        <Section icon={<FileText size={20} />} title="Definitions & Methodology">
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(280px, 1fr))', gap: 14 }}>
            <TextBlock title="Placement definition" text={payload.placement_definition} />
            <TextBlock title="Salary definition" text={payload.salary_definition} />
          </div>
        </Section>
      ) : null}

      {payload.notes && !isMissing(payload.notes) ? (
        <Section icon={<FileText size={20} />} title="Placement Notes">
          <NestedObject value={payload.notes} />
        </Section>
      ) : null}

      {Array.isArray(payload.conflicts) && payload.conflicts.length > 0 ? (
        <Section icon={<FileText size={20} />} title="Data Notes & Conflicts">
          <ul style={{ margin: 0, paddingLeft: 20, fontSize: 14, lineHeight: 1.7, color: 'var(--text-dark, #334155)' }}>
            {payload.conflicts.map((conflict: any, index: number) => (
              <li key={index}>{valueText(conflict)}</li>
            ))}
          </ul>
        </Section>
      ) : null}

      {/* ---------------------------------------------------------- */}
      {/* Sources — cards                                            */}
      {/* ---------------------------------------------------------- */}
      {sourceList.length > 0 ? (
        <Section icon={<FileText size={20} />} title="Verified Placement Sources">
          <div style={{ display: 'grid', gap: 10 }}>
            {sourceList.map((source, index) => {
              const url = source.url ? (String(source.url).startsWith('http') ? String(source.url) : `https://${source.url}`) : '';
              return (
                <div
                  key={index}
                  style={{ ...cardStyle, display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 14, flexWrap: 'wrap', padding: '14px 18px' }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap', minWidth: 0 }}>
                    <span style={{ fontSize: 14, fontWeight: 600, color: 'var(--secondary, #070642)' }}>{source.title}</span>
                    <span style={{ display: 'inline-block', padding: '3px 10px', borderRadius: 12, fontSize: 12, fontWeight: 700, background: 'var(--primary-light, #fef1fb)', color: 'var(--primary, #9a3197)' }}>
                      {source.type || 'official'}
                    </span>
                  </div>
                  {url ? (
                    <a href={url} target="_blank" rel="noopener noreferrer" style={{ display: 'inline-flex', alignItems: 'center', gap: 4, color: 'var(--primary, #9a3197)', fontWeight: 600, fontSize: 13, whiteSpace: 'nowrap' }}>
                      Go to link <ExternalLink size={13} />
                    </a>
                  ) : (
                    <span style={{ color: 'var(--text-muted, #64748b)', fontSize: 13 }}>{DASH}</span>
                  )}
                </div>
              );
            })}
          </div>
        </Section>
      ) : null}

      {/* ---------------------------------------------------------- */}
      {/* Catch-all: never drop an unexpected field (collapsed)      */}
      {/* ---------------------------------------------------------- */}
      {extraKeys.length > 0 ? (
        <Section icon={<FileText size={20} />} title="Additional Placement Data">
          <details style={{ ...cardStyle, padding: 0, overflow: 'hidden' }}>
            <summary style={{ cursor: 'pointer', padding: '14px 18px', fontWeight: 700, color: 'var(--secondary, #070642)', fontSize: 14 }}>
              View {extraKeys.length} additional field{extraKeys.length === 1 ? '' : 's'}
            </summary>
            <div style={{ padding: '4px 18px 18px', display: 'grid', gap: 16 }}>
              {extraScalarKeys.length > 0 ? (
                <dl style={{ margin: 0, display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(240px, 1fr))', gap: '10px 24px' }}>
                  {extraScalarKeys.map((key) => (
                    <div key={key} style={{ display: 'flex', justifyContent: 'space-between', gap: 12, fontSize: 13 }}>
                      <dt style={{ color: 'var(--text-muted, #64748b)' }}>{titleCase(key)}</dt>
                      <dd style={{ margin: 0, fontWeight: 600, color: 'var(--secondary, #070642)', textAlign: 'right', wordBreak: 'break-word' }}>
                        {valueText(payload[key])}
                      </dd>
                    </div>
                  ))}
                </dl>
              ) : null}
              {extraTableKeys.map((key) => (
                <div key={key}>
                  <h3 style={{ fontSize: 14, fontWeight: 700, margin: '0 0 8px', color: 'var(--secondary, #070642)' }}>{titleCase(key)}</h3>
                  <ObjectTable rows={payload[key]} currency={currency} />
                </div>
              ))}
            </div>
          </details>
        </Section>
      ) : null}

      {Object.keys(payload).length === 0 ? (
        <div className="info-callout info-callout--muted" style={{ marginTop: 8 }}>
          No placement data is available for this institution yet.
        </div>
      ) : null}
    </div>
  );
}
