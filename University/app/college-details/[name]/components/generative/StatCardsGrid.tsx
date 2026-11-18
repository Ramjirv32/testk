'use client';

import React, { useMemo } from 'react';
import { pathToSourceLabel, formatMoneyValue } from '../../types';
import {
  Award,
  GraduationCap,
  Briefcase,
  DollarSign,
  Users,
  Building,
  Building2,
  Calendar,
  CheckCircle,
  TrendingUp,
  MapPin,
  BookOpen,
  Compass,
  Star,
  FileText,
  Clock,
  Shield,
  Zap,
  Globe,
  LucideIcon,
} from 'lucide-react';

const ICON_MAP: Record<string, LucideIcon> = {
  award: Award,
  graduationcap: GraduationCap,
  cap: GraduationCap,
  briefcase: Briefcase,
  dollarsign: DollarSign,
  dollar: DollarSign,
  salary: DollarSign,
  users: Users,
  students: Users,
  building: Building,
  building2: Building2,
  campus: Building2,
  calendar: Calendar,
  established: Calendar,
  checkcircle: CheckCircle,
  trendingup: TrendingUp,
  trend: TrendingUp,
  mappin: MapPin,
  location: MapPin,
  bookopen: BookOpen,
  compass: Compass,
  star: Star,
  filetext: FileText,
  clock: Clock,
  shield: Shield,
  zap: Zap,
  globe: Globe,
};

const resolveIcon = (iconName?: string): LucideIcon | null => {
  if (!iconName) return null;
  const clean = iconName.toLowerCase().replace(/[^a-z0-9]/g, '');
  return ICON_MAP[clean] || null;
};

export interface StatCardItem {
  label: string;
  value: string | number;
  subValue?: string;
  change?: string;
  icon?: string;
  note?: string;
  highlight?: boolean;
}

export interface StatCardsGridProps {
  title?: string;
  cards: StatCardItem[];
}

export default function StatCardsGrid({ title, cards = [] }: StatCardsGridProps) {
  const sanitizedCards = useMemo(() => {
    if (!cards || cards.length === 0) return [];
    const seen = new Map<string, number>();

    return cards.map((c) => {
      let label = c.label || 'Metric';
      let value = c.value;
      let subValue = c.subValue;

      // D2: Leaked data path in subValue
      if (subValue && /[._\[\]]/.test(subValue)) {
        subValue = pathToSourceLabel(subValue);
      }

      // D1: Format bare money >= 100,000
      if (typeof value === 'number' && value >= 100000) {
        value = formatMoneyValue(value);
      } else if (typeof value === 'string' && /^\d{5,}$/.test(value.trim())) {
        const num = Number(value.trim());
        if (num >= 100000) {
          value = formatMoneyValue(num);
        }
      }

      // D3: Duplicate labels
      const baseLabel = label.trim();
      const count = seen.get(baseLabel.toLowerCase()) || 0;
      seen.set(baseLabel.toLowerCase(), count + 1);

      if (count > 0) {
        if (subValue && !/[._\[\]]/.test(subValue)) {
          label = `${baseLabel} (${subValue})`;
        } else {
          label = `${baseLabel} (${count + 1})`;
        }
      }

      return {
        ...c,
        label,
        value,
        subValue,
      };
    });
  }, [cards]);

  if (!sanitizedCards || sanitizedCards.length === 0) return null;

  return (
    <div className="w-full my-4">
      {title && (
        <h3 className="text-lg font-bold mb-3" style={{ color: 'var(--secondary, #070642)' }}>
          {title}
        </h3>
      )}
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: 'repeat(auto-fit, minmax(220px, 1fr))',
          gap: '16px',
        }}
      >
        {sanitizedCards.map((card, idx) => {
          const isHighlight = card.highlight;
          const Icon = resolveIcon(card.icon);
          const isEmoji = Boolean(card.icon) && !Icon && Array.from(card.icon || '').length <= 2;
          return (
            <div
              key={idx}
              style={{
                background: isHighlight
                  ? 'var(--primary-light, #fef1fb)'
                  : 'var(--card-bg, #ffffff)',
                border: isHighlight
                  ? '1px solid var(--primary, #9a3197)'
                  : '1px solid var(--border-color, #e2e8f0)',
                borderRadius: '16px',
                padding: '20px',
                display: 'flex',
                flexDirection: 'column',
                justifyContent: 'space-between',
                boxShadow: 'none',
                position: 'relative',
                overflow: 'hidden',
              }}
            >
              {isHighlight && (
                <div
                  style={{
                    position: 'absolute',
                    top: 0,
                    left: 0,
                    right: 0,
                    height: '4px',
                    background: 'var(--primary, #9a3197)',
                  }}
                />
              )}
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '8px' }}>
                <span
                  style={{
                    fontSize: '13px',
                    fontWeight: 600,
                    color: 'var(--text-muted, #64748b)',
                    textTransform: 'uppercase',
                    letterSpacing: '0.5px',
                  }}
                >
                  {card.label}
                </span>
                {Icon ? (
                  <Icon size={20} strokeWidth={2} style={{ color: isHighlight ? 'var(--primary, #9a3197)' : 'var(--text-muted, #64748b)' }} />
                ) : isEmoji ? (
                  <span style={{ fontSize: '20px' }}>{card.icon}</span>
                ) : null}
              </div>

              <div>
                <div
                  style={{
                    fontSize: '24px',
                    fontWeight: 800,
                    color: isHighlight ? 'var(--primary, #9a3197)' : 'var(--secondary, #070642)',
                    lineHeight: 1.2,
                  }}
                >
                  {card.value}
                </div>
                {card.subValue && (
                  <div style={{ fontSize: '12px', color: 'var(--text-muted, #64748b)', marginTop: '4px' }}>
                    {card.subValue}
                  </div>
                )}
              </div>

              {(card.change || card.note) && (
                <div
                  style={{
                    marginTop: '12px',
                    paddingTop: '8px',
                    borderTop: '1px solid var(--border-color, #e2e8f0)',
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    fontSize: '11px',
                  }}
                >
                  {card.change && (
                    <span
                      style={{
                        fontWeight: 600,
                        color: card.change.startsWith('+') ? 'var(--success, #4ade80)' : 'var(--primary, #9a3197)',
                        background: 'var(--bg-main, #f8fafc)',
                        padding: '2px 6px',
                        borderRadius: '4px',
                      }}
                    >
                      {card.change}
                    </span>
                  )}
                  {card.note && (
                    <span style={{ color: 'var(--text-muted, #64748b)', fontStyle: 'italic', marginLeft: 'auto' }}>
                      {card.note}
                    </span>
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
