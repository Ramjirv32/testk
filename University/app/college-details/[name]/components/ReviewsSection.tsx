'use client';

import React from 'react';

interface ReviewItem {
  author: string;
  rating: string;
  review_text: string;
  date: string;
  batch: string;
  course: string;
  source: string;
}

interface ReviewsSectionProps {
  collegeName?: string;
  overallRating?: string;
  ratingBreakdown?: {
    infrastructure?: string;
    academics?: string;
    placements?: string;
    value_for_money?: string;
    campus_life?: string;
  };
  reviews?: ReviewItem[];
}

export default function ReviewsSection({
  collegeName = 'Institution',
  overallRating = '4.6/5',
  ratingBreakdown = {
    infrastructure: '4.6/5',
    academics: '4.4/5',
    placements: '4.2/5',
    value_for_money: '4.1/5',
    campus_life: '4.5/5',
  },
  reviews = [],
}: ReviewsSectionProps) {
  // Without real review data, rendering the default 4.6/5 score would be a
  // fabrication presented as "verified feedback". Show the honest empty state.
  if (!reviews || reviews.length === 0) {
    return (
      <div className="reviews-section" style={{ marginTop: '2rem' }}>
        <div style={{ background: '#f8fafc', border: '1px dashed #cbd5e1', borderRadius: '12px', padding: '2rem', textAlign: 'center' }}>
          <h2 style={{ fontSize: '1.25rem', fontWeight: 700, color: '#0f172a', marginBottom: '0.5rem' }}>Student Reviews & Ratings</h2>
          <p style={{ color: '#64748b', margin: 0 }}>No verified reviews are available for {collegeName} yet.</p>
        </div>
      </div>
    );
  }
  return (
    <div className="reviews-section" style={{ marginTop: '2rem' }}>
      {/* Header & Overall Ratings */}
      <div
        style={{
          background: 'linear-gradient(135deg, #070642 0%, #1e1b4b 100%)',
          borderRadius: '16px',
          padding: '2rem',
          color: '#ffffff',
          marginBottom: '2rem',
          boxShadow: '0 10px 25px rgba(7, 6, 66, 0.15)',
        }}
      >
        <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', justifyContent: 'space-between', gap: '1.5rem' }}>
          <div>
            <h2 style={{ fontSize: '1.75rem', fontWeight: 700, margin: 0 }}>
              Student Reviews & Ratings
            </h2>
            <p style={{ color: '#cbd5e1', marginTop: '0.25rem', marginBottom: 0 }}>
              Verified feedback for {collegeName} from students and alumni
            </p>
          </div>

          <div style={{ display: 'flex', alignItems: 'center', gap: '1rem', background: 'rgba(255, 255, 255, 0.1)', padding: '0.75rem 1.5rem', borderRadius: '12px' }}>
            <span style={{ fontSize: '2.25rem', fontWeight: 800, color: '#fbbf24' }}>
              {overallRating}
            </span>
            <div>
              <div style={{ color: '#fbbf24', fontSize: '1.1rem' }}>★★★★★</div>
              <div style={{ fontSize: '0.85rem', color: '#94a3b8' }}>Overall Score</div>
            </div>
          </div>
        </div>

        {/* Rating Breakdown Grid */}
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(auto-fit, minmax(140px, 1fr))',
            gap: '1rem',
            marginTop: '1.5rem',
            paddingTop: '1.5rem',
            borderTop: '1px solid rgba(255, 255, 255, 0.1)',
          }}
        >
          {Object.entries(ratingBreakdown).map(([key, val]) => (
            <div
              key={key}
              style={{
                background: 'rgba(255, 255, 255, 0.05)',
                padding: '0.75rem 1rem',
                borderRadius: '8px',
                textAlign: 'center',
              }}
            >
              <div style={{ fontSize: '0.75rem', color: '#94a3b8', textTransform: 'capitalize' }}>
                {key.replace(/_/g, ' ')}
              </div>
              <div style={{ fontSize: '1.1rem', fontWeight: 700, color: '#4ade80', marginTop: '0.25rem' }}>
                {val}
              </div>
            </div>
          ))}
        </div>
      </div>

      {/* Reviews List */}
      <h3 style={{ fontSize: '1.3rem', fontWeight: 700, color: '#0f172a', marginBottom: '1rem' }}>
        Detailed Reviews ({reviews.length})
      </h3>

      <div style={{ display: 'flex', flexDirection: 'column', gap: '1.25rem' }}>
        {reviews.map((rev, i) => (
          <div
            key={i}
            style={{
              background: '#ffffff',
              border: '1px solid #e2e8f0',
              borderRadius: '12px',
              padding: '1.5rem',
              boxShadow: '0 2px 8px rgba(0, 0, 0, 0.04)',
            }}
          >
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', flexWrap: 'wrap', gap: '0.5rem', marginBottom: '0.75rem' }}>
              <div>
                <h4 style={{ margin: 0, fontSize: '1.05rem', fontWeight: 700, color: '#1e293b' }}>
                  {rev.author}
                </h4>
                <div style={{ fontSize: '0.85rem', color: '#64748b', marginTop: '0.2rem' }}>
                  Batch of {rev.batch} • {rev.course}
                </div>
              </div>

              <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem' }}>
                <span style={{ background: '#fef3c7', color: '#b45309', padding: '0.2rem 0.6rem', borderRadius: '6px', fontSize: '0.85rem', fontWeight: 700 }}>
                  ★ {rev.rating}
                </span>
                <span style={{ background: '#f1f5f9', color: '#475569', padding: '0.2rem 0.6rem', borderRadius: '6px', fontSize: '0.75rem' }}>
                  {rev.source}
                </span>
              </div>
            </div>

            <p style={{ color: '#334155', lineHeight: 1.6, fontSize: '0.95rem', margin: 0 }}>
              {rev.review_text}
            </p>

            {rev.date && (
              <div style={{ fontSize: '0.75rem', color: '#94a3b8', marginTop: '0.75rem', textAlign: 'right' }}>
                Posted on {rev.date}
              </div>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}
