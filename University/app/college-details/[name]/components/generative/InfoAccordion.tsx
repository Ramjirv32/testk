'use client';

import React, { useState } from 'react';

export interface InfoAccordionItem {
  title: string;
  subtitle?: string;
  badge?: string;
  content: string;
  tags?: string[];
}

export interface InfoAccordionProps {
  title?: string;
  subtitle?: string;
  items: InfoAccordionItem[];
}

export default function InfoAccordion({
  title,
  subtitle,
  items = [],
}: InfoAccordionProps) {
  const [openIndices, setOpenIndices] = useState<number[]>([0]);

  if (!items || items.length === 0) return null;

  const toggleIndex = (idx: number) => {
    setOpenIndices((prev) =>
      prev.includes(idx) ? prev.filter((i) => i !== idx) : [...prev, idx]
    );
  };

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

      <div style={{ display: 'flex', flexDirection: 'column', gap: '10px' }}>
        {items.map((item, idx) => {
          const isOpen = openIndices.includes(idx);
          return (
            <div
              key={idx}
              style={{
                border: '1px solid var(--border-color, #e2e8f0)',
                borderRadius: '12px',
                overflow: 'hidden',
                background: isOpen ? 'var(--primary-light, #fef1fb)' : 'var(--card-bg, #ffffff)',
                transition: 'all 0.2s ease',
              }}
            >
              <button
                type="button"
                onClick={() => toggleIndex(idx)}
                style={{
                  width: '100%',
                  padding: '14px 18px',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  background: 'transparent',
                  border: 'none',
                  cursor: 'pointer',
                  textAlign: 'left',
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', gap: '10px', flexWrap: 'wrap' }}>
                  <span
                    style={{
                      fontSize: '14px',
                      fontWeight: 700,
                      color: isOpen ? 'var(--primary, #9a3197)' : 'var(--secondary, #070642)',
                    }}
                  >
                    {item.title}
                  </span>
                  {item.badge && (
                    <span
                      style={{
                        fontSize: '11px',
                        fontWeight: 600,
                        padding: '2px 8px',
                        borderRadius: '9999px',
                        background: 'var(--primary-light, #fef1fb)',
                        color: 'var(--primary, #9a3197)',
                      }}
                    >
                      {item.badge}
                    </span>
                  )}
                  {item.subtitle && (
                    <span style={{ fontSize: '12px', color: '#64748b' }}>
                      • {item.subtitle}
                    </span>
                  )}
                </div>

                <span
                  style={{
                    fontSize: '14px',
                    color: '#64748b',
                    transform: isOpen ? 'rotate(180deg)' : 'rotate(0deg)',
                    transition: 'transform 0.2s ease',
                  }}
                >
                  ▼
                </span>
              </button>

              {isOpen && (
                <div
                  style={{
                    padding: '0 18px 16px 18px',
                    fontSize: '13px',
                    color: 'var(--text-dark, #1a202c)',
                    lineHeight: 1.6,
                    borderTop: '1px solid #f1f5f9',
                  }}
                >
                  <p style={{ marginTop: '10px', marginBottom: item.tags?.length ? '10px' : '0' }}>
                    {item.content}
                  </p>

                  {item.tags && item.tags.length > 0 && (
                    <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px', marginTop: '10px' }}>
                      {item.tags.map((tag, tIdx) => (
                        <span
                          key={tIdx}
                          style={{
                            fontSize: '11px',
                            background: '#f1f5f9',
                            color: '#475569',
                            padding: '3px 8px',
                            borderRadius: '4px',
                          }}
                        >
                          {tag}
                        </span>
                      ))}
                    </div>
                  )}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
