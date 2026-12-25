'use client';

import React from 'react';
import {
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  Legend,
  Line,
  LineChart,
  Pie,
  PieChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';

const CHART_COLORS = ['#9a3197', '#070642', '#e084cd', '#10b981', '#0ea5e9', '#f59e0b'];

type TruAiChartBlockProps = {
  block: {
    type: string;
    data?: Array<Record<string, any>>;
    xKey?: string;
    series?: Array<{ key: string; name: string }>;
    unit?: string;
    pie?: Array<{ name: string; value: number }>;
  };
  heading?: React.ReactNode;
};

/**
 * Lazy-loaded chart renderer for TRU AI answers. Recharts (~130 KB compressed)
 * is only downloaded when a response actually contains a chart block instead of
 * on every /tru-ai visit.
 */
export default function TruAiChartBlock({ block, heading }: TruAiChartBlockProps) {
  if (block.type === 'bar_chart' || block.type === 'line_chart') {
    const rawSeries = Array.isArray(block.series) ? block.series : [];
    const rawData = Array.isArray(block.data) ? block.data : [];
    const series = rawSeries.filter((s) => s && s.key);
    if (!rawData.length || !series.length) return null;
    const xKey = block.xKey || 'label';
    const safeData = rawData.map((row) => {
      const next: Record<string, any> = { [xKey]: row?.[xKey] ?? '' };
      for (const s of series) {
        const raw = row?.[s.key];
        if (raw === null || raw === undefined || String(raw).trim() === '') {
          next[s.key] = null;
        } else {
          const cleaned = typeof raw === 'string' ? raw.replace(/,/g, '').trim() : raw;
          const n = Number(cleaned);
          next[s.key] = Number.isFinite(n) ? n : null;
        }
      }
      return next;
    });
    const hasAnyNumeric = safeData.some((row) => series.some((s) => typeof row[s.key] === 'number'));
    if (!hasAnyNumeric) return null;
    return (
      <div
        style={{
          marginTop: 16,
          background: '#ffffff',
          border: '1px solid #efe3d5',
          borderRadius: 14,
          padding: '14px 16px',
          boxShadow: '0 2px 10px rgba(7, 6, 66, 0.03)',
        }}
      >
        {heading}
        <div style={{ width: '100%', maxWidth: 640, height: 240 }}>
          <ResponsiveContainer width="100%" height="100%">
            {block.type === 'bar_chart' ? (
              <BarChart data={safeData} margin={{ top: 10, right: 12, left: 0, bottom: 4 }}>
                <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="#ece4da" />
                <XAxis dataKey={xKey} tick={{ fill: '#64748b', fontSize: 11.5 }} axisLine={{ stroke: '#ece4da' }} tickLine={false} />
                <YAxis tick={{ fill: '#64748b', fontSize: 11.5 }} axisLine={false} tickLine={false} tickFormatter={(v: any) => (block.unit ? `${block.unit} ${v}` : `${v}`)} />
                <Tooltip contentStyle={{ borderRadius: 10, border: '1px solid #ece4da', fontSize: 12.5, boxShadow: '0 6px 20px rgba(7,6,66,0.08)' }} />
                <Legend wrapperStyle={{ fontSize: 12, paddingTop: 6 }} />
                {series.map((s, si) => (
                  <Bar key={`${s.key}-${si}`} dataKey={s.key} name={s.name} fill={CHART_COLORS[si % CHART_COLORS.length]} radius={[6, 6, 0, 0]} maxBarSize={44} isAnimationActive={false} />
                ))}
              </BarChart>
            ) : (
              <LineChart data={safeData} margin={{ top: 10, right: 12, left: 0, bottom: 4 }}>
                <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="#ece4da" />
                <XAxis dataKey={xKey} tick={{ fill: '#64748b', fontSize: 11.5 }} axisLine={{ stroke: '#ece4da' }} tickLine={false} />
                <YAxis tick={{ fill: '#64748b', fontSize: 11.5 }} axisLine={false} tickLine={false} tickFormatter={(v: any) => (block.unit ? `${block.unit} ${v}` : `${v}`)} />
                <Tooltip contentStyle={{ borderRadius: 10, border: '1px solid #ece4da', fontSize: 12.5, boxShadow: '0 6px 20px rgba(7,6,66,0.08)' }} />
                <Legend wrapperStyle={{ fontSize: 12, paddingTop: 6 }} />
                {series.map((s, si) => (
                  <Line key={`${s.key}-${si}`} type="monotone" dataKey={s.key} name={s.name} stroke={CHART_COLORS[si % CHART_COLORS.length]} strokeWidth={2.5} dot={{ r: 3.5 }} activeDot={{ r: 5 }} isAnimationActive={false} />
                ))}
              </LineChart>
            )}
          </ResponsiveContainer>
        </div>
      </div>
    );
  }

  if (block.type === 'pie_chart') {
    const validPie = (Array.isArray(block.pie) ? block.pie : [])
      .filter((d) => d && Number.isFinite(Number(d.value)) && Number(d.value) > 0)
      .map((d) => ({ name: String(d.name ?? ''), value: Number(d.value) }));
    if (!validPie.length) return null;
    return (
      <div
        style={{
          marginTop: 16,
          background: '#ffffff',
          border: '1px solid #efe3d5',
          borderRadius: 14,
          padding: '14px 16px',
          boxShadow: '0 2px 10px rgba(7, 6, 66, 0.03)',
        }}
      >
        {heading}
        <div style={{ width: '100%', maxWidth: 380, height: 220, margin: '0 auto' }}>
          <ResponsiveContainer width="100%" height="100%">
            <PieChart>
              <Pie data={validPie} dataKey="value" nameKey="name" innerRadius="58%" outerRadius="84%" paddingAngle={validPie.length > 1 ? 2.5 : 0} isAnimationActive={false}>
                {validPie.map((entry, i) => (
                  <Cell key={`${entry.name}-${i}`} fill={CHART_COLORS[i % CHART_COLORS.length]} />
                ))}
              </Pie>
              <Tooltip contentStyle={{ borderRadius: 10, border: '1px solid #ece4da', fontSize: 12.5, boxShadow: '0 6px 20px rgba(7,6,66,0.08)' }} />
              <Legend wrapperStyle={{ fontSize: 12 }} />
            </PieChart>
          </ResponsiveContainer>
        </div>
      </div>
    );
  }

  return null;
}
