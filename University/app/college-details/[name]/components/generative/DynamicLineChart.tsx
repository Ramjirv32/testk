'use client';

import React from 'react';
import {
  ResponsiveContainer,
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
} from 'recharts';

export interface DynamicLineChartProps {
  title?: string;
  subtitle?: string;
  data: Array<Record<string, any>>;
  xKey: string;
  series: Array<{
    key: string;
    name: string;
    color?: string;
  }>;
  unit?: string;
}

const DEFAULT_COLORS = ['#070642', '#9a3197', '#e084cd', '#10b981'];

export default function DynamicLineChart({
  title,
  subtitle,
  data = [],
  xKey,
  series = [],
  unit = '',
}: DynamicLineChartProps) {
  if (!data || data.length === 0) return null;

  return (
    <div
      style={{
        background: 'var(--card-bg, #ffffff)',
        borderRadius: '16px',
        border: '1px solid var(--border-color, #e2e8f0)',
        boxShadow: 'none',
        padding: '20px',
        margin: '16px 0',
      }}
    >
      {(title || subtitle) && (
        <div style={{ marginBottom: '16px' }}>
          {title && (
            <h4
              style={{
                fontSize: '16px',
                fontWeight: 700,
                color: 'var(--secondary, #070642)',
                margin: 0,
              }}
            >
              {title}
            </h4>
          )}
          {subtitle && (
            <p style={{ fontSize: '13px', color: 'var(--text-muted, #64748b)', margin: '3px 0 0 0' }}>
              {subtitle}
            </p>
          )}
        </div>
      )}

      <div style={{ width: '100%', height: 320 }}>
        <ResponsiveContainer width="100%" height="100%">
          <LineChart
            data={data}
            margin={{ top: 10, right: 30, left: 10, bottom: 25 }}
          >
            <CartesianGrid strokeDasharray="3 3" vertical={false} stroke="var(--border-color, #e2e8f0)" />
            <XAxis
              dataKey={xKey}
              tick={{ fill: 'var(--text-muted, #64748b)', fontSize: 12, fontWeight: 500 }}
              axisLine={{ stroke: 'var(--border-color, #e2e8f0)' }}
              tickLine={false}
            />
            <YAxis
              tick={{ fill: 'var(--text-muted, #64748b)', fontSize: 12, fontWeight: 500 }}
              axisLine={{ stroke: 'var(--border-color, #e2e8f0)' }}
              tickLine={false}
              tickFormatter={(v) => {
                if (typeof v === 'number' && v >= 100000) {
                  return `${(v / 100000).toFixed(1)} LPA`;
                }
                return unit ? `${v} ${unit}` : `${v}`;
              }}
            />
            <Tooltip
              contentStyle={{
                backgroundColor: 'var(--card-bg, #ffffff)',
                border: '1px solid var(--border-color, #e2e8f0)',
                borderRadius: '12px',
                boxShadow: 'none',
                fontSize: '12px',
                color: 'var(--secondary, #070642)',
              }}
              formatter={(value: any, name: any) => {
                let formatted = value;
                if (typeof value === 'number' && value >= 100000) {
                  formatted = `INR ${(value / 100000).toFixed(2)} LPA`;
                } else if (unit) {
                  formatted = `${value} ${unit}`;
                }
                return [formatted, name];
              }}
            />
            <Legend
              wrapperStyle={{ paddingTop: 10 }}
              formatter={(val) => (
                <span style={{ color: 'var(--secondary, #070642)', fontSize: '12px', fontWeight: 600 }}>
                  {val}
                </span>
              )}
            />
            {series.map((s: any, idx) => {
              const k = s.key || s.dataKey;
              const color = s.color || DEFAULT_COLORS[idx % DEFAULT_COLORS.length];
              return (
                <Line
                  key={k || idx}
                  type="monotone"
                  dataKey={k}
                  name={s.name || s.label || k}
                  stroke={color}
                  strokeWidth={3}
                  dot={{ r: 5, fill: color }}
                  activeDot={{ r: 7 }}
                />
              );
            })}
          </LineChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}
