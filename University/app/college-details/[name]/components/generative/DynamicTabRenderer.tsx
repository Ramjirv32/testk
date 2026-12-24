/* eslint-disable @typescript-eslint/no-explicit-any */
'use client';

import React, { useEffect, useState, useCallback } from 'react';
import StatCardsGrid, { StatCardItem } from './StatCardsGrid';
import DynamicDataTable from './DynamicDataTable';
import DynamicBarChart from './DynamicBarChart';
import DynamicLineChart from './DynamicLineChart';
import DynamicPieChart from './DynamicPieChart';
import InfoAccordion, { InfoAccordionItem } from './InfoAccordion';
import { Sparkles, RefreshCw, AlertCircle } from 'lucide-react';

export interface GenerativeUIBlock {
  type:
    | 'stat_cards'
    | 'bar_chart'
    | 'line_chart'
    | 'pie_chart'
    | 'data_table'
    | 'info_accordion'
    | 'bento_grid'
    | 'timeline';
  title?: string;
  subtitle?: string;
  cards?: StatCardItem[];
  data?: any[];
  rows?: any[];
  events?: any[];
  xKey?: string;
  series?: Array<{ key: string; name: string; color?: string }>;
  unit?: string;
  columns?: Array<{ header: string; accessorKey: string }>;
  items?: any[];
}

export interface GeneratedTabUIResponse {
  tabTitle?: string;
  tabSubtitle?: string;
  blocks: GenerativeUIBlock[];
}

export interface DynamicTabRendererProps {
  collegeName: string;
  country?: string;
  year?: string;
  tab: string;
  fallbackComponent?: React.ReactNode;
}

// Session-level cache so revisiting a tab reuses its already-generated schema
// instead of triggering another generation request.
const tabUICache = new Map<string, GeneratedTabUIResponse>();

export default function DynamicTabRenderer({
  collegeName,
  country = 'India',
  year,
  tab,
  fallbackComponent,
}: DynamicTabRendererProps) {
  const [data, setData] = useState<GeneratedTabUIResponse | null>(null);
  const [loading, setLoading] = useState<boolean>(true);
  const [refreshing, setRefreshing] = useState<boolean>(false);
  const [isCached, setIsCached] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);

  const fetchTabUI = useCallback(
    async (forceRefresh = false) => {
      if (!collegeName || !tab) return;
      const cacheKey = `${collegeName}|${country}|${year ?? ''}|${tab}`;

      if (!forceRefresh) {
        const cached = tabUICache.get(cacheKey);
        if (cached) {
          setData(cached);
          setIsCached(true);
          setError(null);
          setLoading(false);
          return;
        }
      }

      if (forceRefresh) setRefreshing(true);
      else setLoading(true);
      setError(null);

      try {
        const res = await fetch('/api/generate-tab-ui', {
                credentials: 'include',
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            collegeName,
            country,
            year,
            tab,
            refresh: forceRefresh,
          }),
        });

        if (!res.ok) {
          const errData = await res.json().catch(() => ({}));
          throw new Error(errData.error || `HTTP error ${res.status}`);
        }

        const json = await res.json();
        if (json.success && json.data) {
          tabUICache.set(cacheKey, json.data);
          setData(json.data);
          setIsCached(Boolean(json.cached));
        } else {
          throw new Error(json.error || 'No layout generated');
        }
      } catch (err: any) {
        console.warn(`[DynamicTabRenderer] Failed to load AI schema for ${tab}:`, err.message);
        setError(err.message || 'Unable to generate dynamic tab schema');
      } finally {
        setLoading(false);
        setRefreshing(false);
      }
    },
    [collegeName, country, year, tab]
  );

  useEffect(() => {
    fetchTabUI(false);
  }, [fetchTabUI]);

  // If fallbackComponent is provided, render fallbackComponent immediately while fetching in background!
  // This prevents D7: STUCK LOADING / blocking skeleton screen.
  if (loading && fallbackComponent) {
    return <>{fallbackComponent}</>;
  }

  // Loading state with AI pulse skeleton only when NO fallback component exists
  if (loading) {
    return (
      <div
        style={{
          borderRadius: '16px',
          background: 'var(--card-bg, #ffffff)',
          border: '1px solid var(--border-color, #e2e8f0)',
          padding: '40px 24px',
          margin: '20px 0',
          textAlign: 'center',
          boxShadow: 'none',
        }}
      >
        <div
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '8px',
            background: 'var(--primary-light, #fef1fb)',
            color: 'var(--primary, #9a3197)',
            padding: '8px 18px',
            borderRadius: '9999px',
            fontWeight: 700,
            fontSize: '13px',
            marginBottom: '16px',
            animation: 'pulse 2s cubic-bezier(0.4, 0, 0.6, 1) infinite',
          }}
        >
          <Sparkles size={16} />
          Structuring {tab.toUpperCase()} Layout via Verified Institutional Records...
        </div>
        <p style={{ color: 'var(--text-muted, #64748b)', fontSize: '13px', maxWidth: '480px', margin: '0 auto 24px' }}>
          Synthesizing multi-portal verified facts into responsive charts, tables, and metric blocks.
        </p>

        {/* Skeleton placeholders */}
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fit, minmax(200px, 1fr))',
            gap: '16px',
            maxWidth: '900px',
            margin: '0 auto',
          }}
        >
          {[1, 2, 3, 4].map((i) => (
            <div
              key={i}
              style={{
                height: '96px',
                borderRadius: '12px',
                background: 'var(--bg-main, #f8fafc)',
                backgroundSize: '200% 100%',
                animation: 'shimmer 1.5s infinite',
              }}
            />
          ))}
        </div>
      </div>
    );
  }

  // Error state or empty blocks -> render fallback if provided
  if ((error || !data || !Array.isArray(data.blocks) || data.blocks.length === 0) && fallbackComponent) {
    return <>{fallbackComponent}</>;
  }

  if ((error || !data || !Array.isArray(data.blocks) || data.blocks.length === 0) && !fallbackComponent) {
    if (tab === 'overview') return null;
    return (
      <div
        style={{
          borderRadius: '12px',
          border: '1px solid var(--border-color, #e2e8f0)',
          background: 'var(--primary-light, #fef1fb)',
          padding: '20px',
          margin: '20px 0',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '10px', color: 'var(--secondary, #070642)', fontSize: '14px' }}>
          <AlertCircle size={20} />
          <span>{error || `No verified layout blocks available for ${tab.toUpperCase()}`}</span>
        </div>
        <button
          onClick={() => fetchTabUI(true)}
          disabled={refreshing}
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '6px',
            padding: '6px 14px',
            borderRadius: '8px',
            background: 'var(--secondary, #070642)',
            color: '#ffffff',
            fontWeight: 600,
            fontSize: '12px',
            border: 'none',
            cursor: 'pointer',
          }}
        >
          <RefreshCw size={14} className={refreshing ? 'animate-spin' : ''} />
          Retry
        </button>
      </div>
    );
  }

  if (!data) return null;

  return (
    <div style={{ margin: '16px 0' }}>
      {/* Render AI Blocks */}
      {data.blocks.map((block, idx) => {
        return (
          <div key={idx} style={{ marginBottom: '24px' }}>
            {block.type === 'stat_cards' && block.cards && (
              <div>
                {block.title && (
                  <h3
                    style={{
                      fontSize: '18px',
                      fontWeight: 800,
                  color: 'var(--secondary, #070642)',
                      marginBottom: '12px',
                    }}
                  >
                    {block.title}
                  </h3>
                )}
                <StatCardsGrid cards={block.cards} />
              </div>
            )}

            {block.type === 'bar_chart' && block.data && (
              <DynamicBarChart
                title={block.title}
                subtitle={block.subtitle}
                data={block.data}
                xKey={block.xKey || (block as any).xAxis?.dataKey || (block.data[0]?.year !== undefined ? 'year' : 'label')}
                series={block.series || []}
                unit={block.unit || (block as any).yAxis?.unit}
              />
            )}

            {block.type === 'line_chart' && block.data && (
              <DynamicLineChart
                title={block.title}
                subtitle={block.subtitle}
                data={block.data}
                xKey={block.xKey || (block as any).xAxis?.dataKey || 'year'}
                series={block.series || []}
                unit={block.unit || (block as any).yAxis?.unit}
              />
            )}

            {block.type === 'pie_chart' && block.data && (
              <DynamicPieChart
                title={block.title}
                subtitle={block.subtitle}
                data={block.data.map((d: any) => ({
                  name: d.name || d.label || String(d[block.xKey || 'name']),
                  value: Number(d.value || d.count || 0),
                }))}
                unit={block.unit}
              />
            )}

            {block.type === 'data_table' && (block.rows || block.data) && (
              <DynamicDataTable
                title={block.title}
                subtitle={block.subtitle}
                columns={block.columns}
                data={block.rows || block.data || []}
              />
            )}

            {block.type === 'info_accordion' && block.items && (
              <div>
                {block.title && (
                  <h3
                    style={{
                      fontSize: '18px',
                      fontWeight: 800,
                      color: 'var(--secondary, #070642)',
                      marginBottom: '12px',
                    }}
                  >
                    {block.title}
                  </h3>
                )}
                <InfoAccordion items={block.items} />
              </div>
            )}

            {/* Bento Grid */}
            {block.type === 'bento_grid' && Array.isArray(block.items) && (
              <div>
                {block.title && (
                  <h3
                    style={{
                      fontSize: '18px',
                      fontWeight: 800,
                      color: 'var(--secondary, #070642)',
                      marginBottom: '12px',
                    }}
                  >
                    {block.title}
                  </h3>
                )}
                <div
                  style={{
                    display: 'grid',
                    gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))',
                    gap: '16px',
                  }}
                >
                  {block.items.map((item: any, itemIdx: number) => (
                    <div
                      key={itemIdx}
                      style={{
                        background: 'var(--card-bg, #ffffff)',
                        border: '1px solid var(--border-color, #e2e8f0)',
                        borderRadius: '16px',
                        padding: '18px',
                        boxShadow: 'none',
                      }}
                    >
                      <div
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          justifyContent: 'space-between',
                          marginBottom: '8px',
                        }}
                      >
                        <h4
                          style={{
                            fontSize: '15px',
                            fontWeight: 700,
                            color: 'var(--secondary, #070642)',
                            margin: 0,
                          }}
                        >
                          {item.title || item.name || item.company}
                        </h4>
                        {(item.badge || item.category || item.highest_package) && (
                          <span
                            style={{
                              fontSize: '11px',
                              fontWeight: 700,
                              background: 'var(--primary-light, #fef1fb)',
                              color: 'var(--primary, #9a3197)',
                              padding: '2px 8px',
                              borderRadius: '6px',
                              border: '1px solid var(--border-color, #e2e8f0)',
                            }}
                          >
                            {item.badge || item.category || item.highest_package}
                          </span>
                        )}
                      </div>
                      <p
                        style={{
                          fontSize: '13px',
                          color: 'var(--text-muted, #64748b)',
                          margin: 0,
                          lineHeight: 1.5,
                        }}
                      >
                        {item.description || item.details || item.content}
                      </p>
                      {item.stats && (
                        <div
                          style={{
                            marginTop: '10px',
                            fontSize: '12px',
                            fontWeight: 600,
                            color: 'var(--secondary, #070642)',
                          }}
                        >
                          {item.stats}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              </div>
            )}

            {/* Timeline */}
            {block.type === 'timeline' && Array.isArray(block.events || block.items || block.data) && (
              <div>
                {block.title && (
                  <h3
                    style={{
                      fontSize: '18px',
                      fontWeight: 800,
                      color: 'var(--secondary, #070642)',
                      marginBottom: '12px',
                    }}
                  >
                    {block.title}
                  </h3>
                )}
                <div style={{ position: 'relative', paddingLeft: '24px', margin: '16px 0' }}>
                  <div
                    style={{
                      position: 'absolute',
                      left: '8px',
                      top: '8px',
                      bottom: '8px',
                      width: '2px',
                      background: 'var(--primary, #9a3197)',
                    }}
                  />
                  {(block.events || block.items || block.data || []).map((step: any, stepIdx: number) => {
                    const eventTitle = step.event || step.title || step.phase || `Milestone ${stepIdx + 1}`;
                    const eventDate = step.date || step.year || step.time || (step.step ? `Step ${step.step}` : null);
                    const eventDesc = step.description || step.details || step.desc || '';
                    return (
                      <div key={stepIdx} style={{ position: 'relative', marginBottom: '20px' }}>
                        <div
                          style={{
                            position: 'absolute',
                            left: '-20px',
                            top: '4px',
                            width: '10px',
                            height: '10px',
                            borderRadius: '50%',
                            background: 'var(--primary, #9a3197)',
                            border: '2px solid var(--card-bg, #ffffff)',
                          }}
                        />
                        <div
                          style={{
                            background: 'var(--card-bg, #ffffff)',
                            border: '1px solid var(--border-color, #e2e8f0)',
                            borderRadius: '16px',
                            padding: '12px 16px',
                          }}
                        >
                          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px', marginBottom: '4px' }}>
                            <h5 style={{ fontSize: '14px', fontWeight: 700, color: 'var(--secondary, #070642)', margin: 0 }}>
                              {eventTitle}
                            </h5>
                            {eventDate && (
                              <span style={{ fontSize: '11px', fontWeight: 700, color: 'var(--primary, #9a3197)', background: 'var(--primary-light, #fef1fb)', padding: '2px 8px', borderRadius: '8px' }}>
                                {eventDate}
                              </span>
                            )}
                          </div>
                          {eventDesc && (
                            <p style={{ fontSize: '13px', color: 'var(--text-muted, #64748b)', margin: 0, lineHeight: 1.5 }}>
                              {eventDesc}
                            </p>
                          )}
                        </div>
                      </div>
                    );
                  })}
                </div>
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
