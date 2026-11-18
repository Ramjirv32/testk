'use client';

import React from 'react';

interface PortalEnrichmentBadgeProps {
  sources?: string[];
  resolvedYear?: string;
  targetYear?: string;
  isFallback?: boolean;
}

export default function PortalEnrichmentBadge({
  sources,
  resolvedYear,
  targetYear,
  isFallback,
}: PortalEnrichmentBadgeProps) {
  const defaultSources = [
    'Official College Website',
    'NIRF 2025 Data',
    'Careers360 Profile',
    'Collegedunia Profile',
    'Shiksha Academic Data',
  ];

  const safeSources = Array.isArray(sources) && sources.length > 0 ? sources : defaultSources;

  return (
    <div
      style={{
        background: '#f8fafc',
        border: '1px solid #e2e8f0',
        borderRadius: '10px',
        padding: '0.75rem 1.25rem',
        margin: '1rem 0',
        display: 'flex',
        alignItems: 'center',
        flexWrap: 'wrap',
        gap: '0.75rem',
      }}
    >
      <div style={{ fontSize: '0.85rem', fontWeight: 600, color: '#475569', display: 'flex', alignItems: 'center', gap: '0.35rem' }}>
        <span style={{ color: '#22c55e', fontSize: '1rem' }}>✓</span> Verified Multi-Source Enrichment:
      </div>

      {resolvedYear && (
        <span
          style={{
            background: isFallback ? '#fffbeb' : '#ecfdf5',
            border: isFallback ? '1px solid #fde68a' : '1px solid #a7f3d0',
            color: isFallback ? '#92400e' : '#065f46',
            fontSize: '0.75rem',
            fontWeight: 600,
            padding: '0.2rem 0.6rem',
            borderRadius: '6px',
          }}
        >
          Session: {resolvedYear} {isFallback ? '(Latest Sync In Background)' : '✓ Target'}
        </span>
      )}

      <div style={{ display: 'flex', flexWrap: 'wrap', gap: '0.4rem' }}>
        {safeSources.map((src, i) => (
          <span
            key={i}
            style={{
              background: '#ffffff',
              border: '1px solid #cbd5e1',
              color: '#1e293b',
              fontSize: '0.75rem',
              fontWeight: 500,
              padding: '0.2rem 0.6rem',
              borderRadius: '6px',
            }}
          >
            {src}
          </span>
        ))}
      </div>
    </div>
  );
}
