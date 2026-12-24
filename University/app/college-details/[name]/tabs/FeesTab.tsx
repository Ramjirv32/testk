'use client';

import React from 'react';
import { BookOpen, Building2, FileText, GraduationCap, PercentCircle } from 'lucide-react';
import { useCurrency } from '@/contexts/CurrencyContext';

interface Props {
  college: any;
  programsCount?: number;
  departmentsCount?: number;
}

const DASH = '—';

function isMissing(value: any): boolean {
  if (value === null || value === undefined) return true;
  if (typeof value === 'string') {
    const s = value.trim().toLowerCase();
    return s === '' || s === 'null' || s === 'undefined' || s === 'n/a' || s === 'na' || s === 'not available';
  }
  if (Array.isArray(value)) return value.length === 0;
  if (typeof value === 'object') return Object.keys(value).length === 0;
  return false;
}

function fmt(value: any): string {
  if (isMissing(value)) return DASH;
  if (Array.isArray(value)) return value.map((v) => fmt(v)).join(', ');
  if (typeof value === 'object') return JSON.stringify(value);
  if (typeof value === 'number') return value.toLocaleString('en-US', { maximumFractionDigits: 2 });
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
        <p style={{ margin: '-4px 0 14px', color: 'var(--text-muted, #64748b)', fontSize: 13 }}>{subtitle}</p>
      ) : null}
      {children}
    </section>
  );
}

function ValueTable({ rows }: { rows: Array<[string, any]> }) {
  return (
    <table className="data-table">
      <thead>
        <tr>
          <th style={{ width: '34%' }}>Metric</th>
          <th>Value</th>
        </tr>
      </thead>
      <tbody>
        {rows.map(([label, value], index) => (
          <tr key={`${label}-${index}`}>
            <td style={{ fontWeight: 500 }}>{label}</td>
            <td style={{ fontWeight: 600 }}>{fmt(value)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

function ObjectTable({ rows, order, formatValue }: { rows: any[]; order?: string[]; formatValue?: (v: any) => string }) {
  if (!Array.isArray(rows) || rows.length === 0) return null;
  const allKeys: string[] = Array.from(
    rows.reduce((set: Set<string>, row: any) => {
      if (row && typeof row === 'object') Object.keys(row).forEach((k) => set.add(k));
      return set;
    }, new Set<string>()),
  );
  const keys = [
    ...(order || []).filter((key) => allKeys.includes(key)),
    ...allKeys.filter((key) => !(order || []).includes(key)),
  ];
  return (
    <div style={{ overflowX: 'auto' }}>
      <table className="data-table">
        <thead>
          <tr>
            {keys.map((key) => (
              <th key={key}>{titleCase(key)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, index) => (
            <tr key={index}>
              {keys.map((key) => (
                <td key={key}>{formatValue ? formatValue(row?.[key]) : fmt(row?.[key])}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function BreakdownTable({ rows, formatValue }: { rows: any[]; formatValue?: (v: any) => string }) {
  if (!Array.isArray(rows) || rows.length === 0) return null;
  return (
    <table className="data-table" style={{ marginTop: 12 }}>
      <thead>
        <tr>
          <th style={{ width: '32%' }}>Category</th>
          <th>Details / amount</th>
        </tr>
      </thead>
      <tbody>
        {rows.map((row, index) => (
          <tr key={index}>
            <td style={{ fontWeight: 600 }}>{fmt(row?.category)}</td>
            <td>{formatValue ? formatValue(row?.amount ?? row?.value ?? row?.details) : fmt(row?.amount ?? row?.value ?? row?.details)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

const LEVELS: Array<{ key: 'UG' | 'PG' | 'PhD'; label: string }> = [
  { key: 'UG', label: 'Undergraduate (UG)' },
  { key: 'PG', label: 'Postgraduate (PG)' },
  { key: 'PhD', label: 'Doctoral (PhD)' },
];

export default function FeesTab({ college, programsCount = 0, departmentsCount = 0 }: Props) {
  const full =
    college?.fee_file ||
    college?.files?.['fees.json'] ||
    college?.raw_data?.raw_data?.fees ||
    college?.raw_data?.fees ||
    null;

  const root = full?.fees && typeof full.fees === 'object' ? full.fees : full && typeof full === 'object' ? full : {};
  const groups = root?.fees || root || {};
  const feesByYear = full?.fees_by_year || college?.fees_by_year || [];
  const feesNote = full?.fees_note || root?.fees_note || '';
  const sources = full?.data_sources || root?.data_sources || [];

  const currency =
    groups?.UG?.currency || groups?.PG?.currency || groups?.PhD?.currency || groups?.currency || '';

  const { convertAmount, convertFeeText, selected: selectedCurrency } = useCurrency();
  const needsConversion = !!currency && !!selectedCurrency && selectedCurrency.name !== currency;
  const money = (v: any): string => {
    if (isMissing(v)) return DASH;
    const n = typeof v === 'number' ? v : parseFloat(String(v).replace(/,/g, ''));
    if (!Number.isNaN(n) && needsConversion) {
      const converted = convertAmount(n, currency);
      if (converted != null) return Math.round(converted).toLocaleString('en-US');
    }
    return fmt(v);
  };
  const feeText = (v: any): string => {
    if (isMissing(v)) return DASH;
    if (typeof v === 'string' && needsConversion) return convertFeeText(v, currency);
    return money(v);
  };
  const displayCurrency = selectedCurrency?.name || currency;

  return (
    <div className="tab-content">
      <Section
        icon={<BookOpen size={20} />}
        title="Fees Overview"
        subtitle="Published tuition, programme-level breakdowns and the reporting currency."
      >
        <ValueTable
          rows={[
            ['Institution', college?.college_name],
            ['Country', college?.country],
            ['Currency', displayCurrency],
            ['Programs', programsCount || college?.ug_programs?.length + college?.pg_programs?.length],
            ['Departments', departmentsCount || college?.departments?.length],
            ['UG yearly minimum', money(groups?.ug_yearly_min)],
            ['UG yearly maximum', money(groups?.ug_yearly_max)],
            ['PG yearly minimum', money(groups?.pg_yearly_min)],
            ['PG yearly maximum', money(groups?.pg_yearly_max)],
            ['PhD yearly minimum', money(groups?.phd_yearly_min)],
            ['PhD yearly maximum', money(groups?.phd_yearly_max)],
            ['Hostel per year', feeText(groups?.hostel_per_year)],
          ]}
        />
      </Section>

      {LEVELS.map(({ key, label }) => {
        const group = groups?.[key];
        if (!group || typeof group !== 'object') return null;
        const hasValues =
          !isMissing(group.per_year) ||
          !isMissing(group.domestic_per_year) ||
          !isMissing(group.international_per_year) ||
          !isMissing(group.total_course) ||
          (Array.isArray(group.breakdown) && group.breakdown.length > 0);
        if (!hasValues) return null;
        return (
          <Section key={key} icon={<GraduationCap size={20} />} title={`${label} Fees`}>
            <ValueTable
              rows={[
                ['Per year', feeText(group.per_year)],
                ['Domestic per year', feeText(group.domestic_per_year)],
                ['International per year', feeText(group.international_per_year)],
                ['Total course', feeText(group.total_course)],
                ['Currency', displayCurrency || group.currency],
              ]}
            />
            <BreakdownTable rows={group.breakdown || []} formatValue={feeText} />
          </Section>
        );
      })}

      {Array.isArray(feesByYear) && feesByYear.length > 0 && (
        <Section
          icon={<PercentCircle size={20} />}
          title="Fees by Year / Programme"
          subtitle="Year-level fee records exactly as published."
        >
          <ObjectTable
            formatValue={feeText}
            rows={feesByYear}
            order={['year', 'program_type', 'per_year_local', 'total_course_local', 'hostel_per_year_local', 'currency']}
          />
        </Section>
      )}

      {feesNote ? (
        <Section icon={<FileText size={20} />} title="Fee Notes & Methodology">
          <div className="info-callout" style={{ lineHeight: 1.65 }}>{fmt(feesNote)}</div>
        </Section>
      ) : null}

      {Array.isArray(sources) && sources.length > 0 && (
        <Section icon={<Building2 size={20} />} title="Verified Tuition & Fee Sources">
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: '50%' }}>Document / source</th>
                <th style={{ width: '20%' }}>Category</th>
                <th>Official link</th>
              </tr>
            </thead>
            <tbody>
              {sources.map((source: any, index: number) => {
                const title = typeof source === 'string' ? `Source ${index + 1}` : source?.title || source?.name || `Source ${index + 1}`;
                const url = typeof source === 'string' ? source : source?.url || source?.link;
                const type = typeof source === 'string' ? 'official' : source?.type || 'official';
                return (
                  <tr key={index}>
                    <td>{title}</td>
                    <td>
                      <span
                        style={{
                          display: 'inline-block',
                          padding: '3px 10px',
                          borderRadius: 12,
                          fontSize: 12,
                          fontWeight: 700,
                          background: 'var(--primary-light, #fef1fb)',
                          color: 'var(--primary, #9a3197)',
                        }}
                      >
                        {type}
                      </span>
                    </td>
                    <td>
                      {url ? (
                        <a
                          href={String(url).startsWith('http') ? String(url) : `https://${url}`}
                          target="_blank"
                          rel="noopener noreferrer"
                          style={{ color: 'var(--primary, #9a3197)', fontWeight: 600, fontSize: 13 }}
                        >
                          {String(url).length > 58 ? 'Go to link ↗' : `${url} ↗`}
                        </a>
                      ) : (
                        DASH
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </Section>
      )}

      {!groups?.UG && !groups?.PG && !groups?.PhD && feesByYear.length === 0 && !feesNote && (
        <div className="info-callout info-callout--muted">No fee data is available for this institution yet.</div>
      )}
    </div>
  );
}
