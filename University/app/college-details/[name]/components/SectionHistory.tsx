'use client';

import React, { useEffect, useMemo, useState } from 'react';
import { CalendarDays, ChevronDown, ChevronUp } from 'lucide-react';
import { API_URL } from '@/lib/config';

interface HistoryItem {
  year: number;
  section: string;
  status?: string;
  updated_for_year?: number;
  object_key?: string;
  verified_at?: string;
  data?: any;
}

interface Props {
  collegeName?: string;
  country?: string;
  section: string;
  label?: string;
}

const asNum = (v: any): number | null => {
  if (typeof v === 'number' && Number.isFinite(v)) return v;
  if (typeof v === 'string') {
    const m = v.replace(/,/g, '').match(/-?\d+(\.\d+)?/);
    if (m) return Number(m[0]);
  }
  return null;
};

const fmt = (v: any): string => {
  if (v === null || v === undefined || v === '') return '—';
  if (Array.isArray(v)) return `${v.length} item${v.length === 1 ? '' : 's'}`;
  if (typeof v === 'object') return '—';
  return String(v);
};

const nested = (data: any, section: string) => {
  const base = data || {};
  if (section === 'student_statistics') {
    return base?.student_statistics?.data?.student_demographics || base?.student_demographics || base;
  }
  return base?.[section] || base;
};

function summaryRows(section: string, data: any): Array<[string, any]> {
  const root = data || {};
  if (section === 'placements') {
    const p = nested(root, 'placements');
    return [
      ['Latest year', p.latest_year],
      ['Placement rate', p.placement_rate_percent != null ? `${p.placement_rate_percent}%` : null],
      ['Average package', p.average_package],
      ['Median package', p.median_package],
      ['Highest package', p.highest_package],
      ['Students placed', p.total_students_placed],
      ['Companies visited', p.companies_visited ?? p.total_companies_visited],
      ['Top recruiters', (p.top_recruiters || p.top_employers || []).length],
      ['3-year rows', (p.placement_statistics_3year || []).length],
      ['Sector rows', (p.sector_breakdown || p.career_destinations || []).length],
    ];
  }
  if (section === 'fees') {
    const f = nested(root, 'fees');
    return [
      ['UG per year', f?.UG?.per_year],
      ['PG per year', f?.PG?.per_year],
      ['PhD per year', f?.PhD?.per_year],
      ['Currency', f?.UG?.currency || f?.PG?.currency || f?.PhD?.currency],
      ['Fee years', (root.fees_by_year || []).length],
    ];
  }
  if (section === 'rankings') {
    const r = nested(root, 'rankings');
    return [
      ['Latest edition', r.latest_year],
      ['National rank', r.national_rank],
      ['QS World', r.qs_world || r.qs_world_rank],
      ['THE World', r.the_world || r.the_world_rank],
      ['Trajectory rows', (r.five_year_ranking_path || []).length],
      ['Department rows', (r.department_rankings || []).length],
    ];
  }
  if (section === 'student_statistics') {
    const s = nested(root, 'student_statistics');
    return [
      ['Total students', s.total_students],
      ['UG students', s.undergraduate_students],
      ['PG students', s.postgraduate_students],
      ['PhD students', s.phd_students],
      ['Faculty', s.total_faculty],
      ['History rows', (s.demographics_history_3yr || []).length],
    ];
  }
  if (section === 'overview') {
    const o = nested(root, 'overview');
    return [
      ['Established', o.established],
      ['Institution type', o.institution_type],
      ['Location', o.location],
      ['Website', o.website],
      ['About', o.about || o.summary],
      ['Accreditations', (o.accreditations || []).length],
    ];
  }
  if (section === 'admissions') {
    const a = nested(root, 'admissions');
    return [
      ['Application portal', a.application_portal],
      ['Acceptance rate', a.acceptance_rate],
      ['Eligibility', a.eligibility_criteria],
      ['Steps', (a.admission_steps || []).length],
      ['Important dates', (a.important_dates || []).length],
      ['Accepted exams', (a.accepted_exams || []).length],
    ];
  }
  if (section === 'campus') {
    const c = nested(root, 'campus');
    return [
      ['Campus overview', c.campus_overview?.area || c.campus_overview?.location || c.campus_overview?.summary],
      ['Facilities', (c.facilities || []).length],
      ['Labs', (c.academic_and_labs || []).length],
      ['Sports', (c.sports_and_fitness || []).length],
      ['Hostel', c.hostels_and_accommodation?.name || c.hostels_and_accommodation?.capacity],
    ];
  }
  return Object.keys(root).slice(0, 8).map((k) => [k.replace(/_/g, ' '), root[k]]);
}

export default function SectionHistory({ collegeName, country, section, label }: Props) {
  const [items, setItems] = useState<HistoryItem[]>([]);
  const [years, setYears] = useState<number[]>([]);
  const [selectedYear, setSelectedYear] = useState<number | null>(null);
  const [showAllYears, setShowAllYears] = useState(false);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!collegeName) {
      setLoading(false);
      return;
    }
    let alive = true;
    setLoading(true);
    const params = new URLSearchParams({
      college_name: collegeName,
      section,
      depth: '6',
    });
    if (country) params.set('country', country);
    fetch(`${API_URL}/api/college/section-history?${params.toString()}`)
      .then((res) => (res.ok ? res.json() : null))
      .then((body) => {
        if (!alive || !body) return;
        const nextItems: HistoryItem[] = Array.isArray(body.items) ? body.items : [];
        const nextYears: number[] = Array.isArray(body.available_years)
          ? body.available_years
          : nextItems.map((x) => x.year);
        setItems(nextItems);
        setYears(nextYears);
        setSelectedYear(nextYears[0] ?? null);
      })
      .catch(() => {})
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [collegeName, country, section]);

  const selected = useMemo(
    () => items.find((item) => item.year === selectedYear) || items[0],
    [items, selectedYear],
  );

  if (loading || !selected) return null;

  const visibleYears = showAllYears ? years : years.slice(0, 3);
  const rows = summaryRows(section, selected.data);
  const lastVerified = selected.verified_at ? new Date(selected.verified_at).toLocaleDateString() : '';

  return (
    <section className="content-section">
      <h2 className="section-title">
        <span className="section-icon"><CalendarDays size={18} /></span>
        {label || 'Edition History'}
      </h2>
      <p style={{ margin: '-4px 0 14px', color: 'var(--text-muted, #64748b)', fontSize: 13 }}>
        Select a year to view the saved snapshot for this section. Showing the latest 3 years by default.
      </p>

      <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, marginBottom: 16 }}>
        {visibleYears.map((year) => {
          const active = year === selectedYear;
          return (
            <button
              key={year}
              type="button"
              onClick={() => setSelectedYear(year)}
              style={{
                border: active ? '1px solid var(--primary, #9a3197)' : '1px solid var(--border-color, #e2e8f0)',
                background: active ? 'var(--primary, #9a3197)' : '#fff',
                color: active ? '#fff' : 'var(--secondary, #070642)',
                borderRadius: 999,
                padding: '7px 16px',
                fontWeight: 700,
                fontSize: 13,
                cursor: 'pointer',
              }}
            >
              {year}
            </button>
          );
        })}
        {years.length > 3 && (
          <button
            type="button"
            onClick={() => setShowAllYears((v) => !v)}
            style={{
              border: '1px solid var(--border-color, #e2e8f0)',
              background: '#fff',
              color: 'var(--text-muted, #64748b)',
              borderRadius: 999,
              padding: '7px 14px',
              fontWeight: 600,
              fontSize: 12,
              cursor: 'pointer',
              display: 'inline-flex',
              alignItems: 'center',
              gap: 4,
            }}
          >
            {showAllYears ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
            {showAllYears ? 'Show latest 3' : `${years.length - 3} older year${years.length - 3 === 1 ? '' : 's'}`}
          </button>
        )}
      </div>

      <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginBottom: 12, fontSize: 12, color: 'var(--text-muted, #64748b)' }}>
        <span style={{ fontWeight: 700, color: 'var(--secondary, #070642)' }}>{selected.year} snapshot</span>
        <span>·</span>
        <span>Status: {selected.status || 'verified'}</span>
        {lastVerified && <><span>·</span><span>Verified: {lastVerified}</span></>}
        {selected.updated_for_year ? <><span>·</span><span>Updated for {selected.updated_for_year}</span></> : null}
      </div>

      <table className="data-table">
        <thead>
          <tr>
            <th style={{ width: '34%' }}>Metric</th>
            <th>Value</th>
          </tr>
        </thead>
        <tbody>
          {rows.map(([key, value], index) => (
            <tr key={`${key}-${index}`}>
              <td style={{ fontWeight: 500 }}>{key}</td>
              <td>{fmt(value)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
