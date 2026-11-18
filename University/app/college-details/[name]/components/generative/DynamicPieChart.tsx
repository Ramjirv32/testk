'use client';

import React from 'react';
import {
  ResponsiveContainer,
  PieChart,
  Pie,
  Cell,
  Tooltip,
  Legend,
} from 'recharts';

export interface DynamicPieChartProps {
  title?: string;
  subtitle?: string;
  data: Array<{
    name: string;
    value: number;
    color?: string;
  }>;
  unit?: string;
}

const DEFAULT_COLORS = ['#070642', '#9a3197', '#e084cd', '#10b981'];

export default function DynamicPieChart({
  title,
  subtitle,
  data = [],
  unit = '',
}: DynamicPieChartProps) {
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

      <div style={{ width: '100%', height: 300 }}>
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Pie
              data={data}
              cx="50%"
              cy="50%"
              innerRadius={60}
              outerRadius={95}
              paddingAngle={4}
              dataKey="value"
              nameKey="name"
            >
              {data.map((entry, index) => (
                <Cell
                  key={`cell-${index}`}
                  fill={DEFAULT_COLORS[index % DEFAULT_COLORS.length]}
                />
              ))}
            </Pie>
            <Tooltip
              contentStyle={{
                backgroundColor: 'var(--card-bg, #ffffff)',
                border: '1px solid var(--border-color, #e2e8f0)',
                borderRadius: '12px',
                boxShadow: 'none',
                fontSize: '12px',
                color: 'var(--secondary, #070642)',
              }}
              formatter={(value: any) => [unit ? `${value} ${unit}` : `${value}`, 'Share']}
            />
            <Legend
              formatter={(val) => (
                <span style={{ color: 'var(--secondary, #070642)', fontSize: '12px', fontWeight: 600 }}>
                  {val}
                </span>
              )}
            />
          </PieChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}
