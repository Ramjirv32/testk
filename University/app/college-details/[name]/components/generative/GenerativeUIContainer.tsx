'use client';

import React from 'react';
import StatCardsGrid, { StatCardItem } from './StatCardsGrid';
import DynamicDataTable from './DynamicDataTable';
import DynamicBarChart from './DynamicBarChart';
import DynamicLineChart from './DynamicLineChart';
import DynamicPieChart from './DynamicPieChart';
import InfoAccordion, { InfoAccordionItem } from './InfoAccordion';

export type GenerativeUIComponentType =
  | 'stat_cards'
  | 'data_table'
  | 'bar_chart'
  | 'line_chart'
  | 'pie_chart'
  | 'info_accordion';

export interface GenerativeUIProps {
  sectionTitle: string;
  description?: string;
  componentType: GenerativeUIComponentType;
  statCardsData?: StatCardItem[];
  tableData?: {
    columns?: Array<{ header: string; accessorKey: string }>;
    rows: Array<Record<string, any>>;
  };
  chartData?: {
    data: Array<Record<string, any>>;
    xKey?: string;
    series?: Array<{ key: string; name: string; color?: string }>;
    unit?: string;
  };
  pieData?: Array<{ name: string; value: number; color?: string }>;
  accordionData?: InfoAccordionItem[];
}

export default function GenerativeUIContainer({
  sectionTitle,
  description,
  componentType,
  statCardsData,
  tableData,
  chartData,
  pieData,
  accordionData,
}: GenerativeUIProps) {
  return (
    <div
      style={{
        borderRadius: '16px',
        border: '1px solid var(--border-color, #e2e8f0)',
        background: 'var(--card-bg, #ffffff)',
        boxShadow: 'none',
        padding: '24px',
        margin: '24px 0',
        position: 'relative',
        overflow: 'hidden',
      }}
    >
      {/* Section Header */}
      {(sectionTitle || description) && (
        <div
          style={{
            marginBottom: '16px',
            paddingBottom: '12px',
            borderBottom: '1px solid var(--border-color, #e2e8f0)',
          }}
        >
          {sectionTitle && (
            <h3
              style={{
                fontSize: '20px',
                fontWeight: 800,
                color: 'var(--secondary, #070642)',
                margin: '0 0 4px 0',
              }}
            >
              {sectionTitle}
            </h3>
          )}
          {description && (
            <p
              style={{
                fontSize: '13px',
                color: 'var(--text-muted, #64748b)',
                margin: 0,
                lineHeight: 1.5,
              }}
            >
              {description}
            </p>
          )}
        </div>
      )}

      {/* Render Selected Dynamic Component */}
      <div>
        {componentType === 'stat_cards' && statCardsData && (
          <StatCardsGrid cards={statCardsData} />
        )}

        {componentType === 'data_table' && tableData && (
          <DynamicDataTable
            columns={tableData.columns}
            data={tableData.rows}
          />
        )}

        {componentType === 'bar_chart' && chartData && (
          <DynamicBarChart
            data={chartData.data}
            xKey={chartData.xKey || 'label'}
            series={chartData.series || []}
            unit={chartData.unit}
          />
        )}

        {componentType === 'line_chart' && chartData && (
          <DynamicLineChart
            data={chartData.data}
            xKey={chartData.xKey || 'year'}
            series={chartData.series || []}
            unit={chartData.unit}
          />
        )}

        {componentType === 'pie_chart' && (pieData || chartData?.data) && (
          <DynamicPieChart
            data={
              pieData ||
              (chartData?.data?.map((d) => ({
                name: d.name || d.label || String(d[chartData.xKey || 'year']),
                value: Number(d.value || d.count || 0),
              })) as any)
            }
            unit={chartData?.unit}
          />
        )}

        {componentType === 'info_accordion' && accordionData && (
          <InfoAccordion items={accordionData} />
        )}
      </div>
    </div>
  );
}
