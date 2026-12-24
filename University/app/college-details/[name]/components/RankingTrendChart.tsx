"use client";

import React, { useState } from "react";
import type { ChartPoint, ChartSeries } from "./ranking-utils";

interface Props {
  /** Series already grouped by ranking body + category (2+ numeric points each). */
  series: ChartSeries[];
  /** Chart years to show (any order; rendered left-to-right oldest → newest). */
  years: number[];
  /** Single selected year to highlight, if any. */
  selectedYear?: number | null;
  /** SVG height in px (compact cards in split view pass a smaller value). */
  height?: number;
}

interface HoverState {
  leftPct: number;
  topPct: number;
  year: number;
  seriesName: string;
  rankText: string;
  score: string;
}

const PALETTE = ["#9a3197", "#070642", "#0ea5e9", "#f59e0b", "#059669", "#db2777"];

function rankText(p: ChartPoint): string {
  if (p.parsed.isPlus) return p.parsed.display;
  if (/^top\s/i.test(p.parsed.display)) return p.parsed.display;
  return `#${p.parsed.display}`;
}

function niceStep(range: number): number {
  const raw = range / 4 || 1;
  const pow = Math.pow(10, Math.floor(Math.log10(raw)));
  const norm = raw / pow;
  let mult: number;
  if (norm <= 1) mult = 1;
  else if (norm <= 2) mult = 2;
  else if (norm <= 2.5) mult = 2.5;
  else if (norm <= 5) mult = 5;
  else mult = 10;
  return mult * pow;
}

/**
 * 6-year ranking path chart. One line per ranking body/category, Y axis
 * inverted (rank 1 at the top), band values drawn as vertical range bars
 * instead of fake single points, hover tooltip + toggleable legend.
 */
export default function RankingTrendChart({ series, years, selectedYear = null, height: heightProp = 340 }: Props) {
  const [hidden, setHidden] = useState<Set<string>>(new Set());
  const [hover, setHover] = useState<HoverState | null>(null);

  if (!series.length || !years.length) return null;

  const sortedYears = Array.from(new Set(years)).sort((a, b) => a - b);
  const yearSet = new Set(sortedYears);
  const visibleSeries = series.filter((s) => !hidden.has(s.key));
  const allPoints = visibleSeries.flatMap((s) =>
    s.points.filter((p) => yearSet.has(p.year)),
  );

  const toggleSeries = (key: string) => {
    setHidden((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const colorFor = (key: string) => {
    const idx = series.findIndex((s) => s.key === key);
    return PALETTE[(idx < 0 ? 0 : idx) % PALETTE.length];
  };

  let body: React.ReactNode;
  if (!allPoints.length) {
    body = (
      <div
        style={{
          padding: "36px 16px",
          textAlign: "center",
          color: "var(--text-muted, #64748b)",
          fontSize: 14,
        }}
      >
        {visibleSeries.length === 0
          ? "All series are hidden — click a legend item below to show them."
          : "No numeric ranks available in the selected years."}
      </div>
    );
  } else {
    const width = 820;
    const height = heightProp;
    const pad = { top: 26, right: 22, bottom: 42, left: 58 };
    const plotW = width - pad.left - pad.right;
    const plotH = height - pad.top - pad.bottom;
    const slot = plotW / Math.max(1, sortedYears.length);

    const rawMin = Math.min(...allPoints.map((p) => p.parsed.low));
    const rawMax = Math.max(...allPoints.map((p) => p.parsed.high));
    const step = niceStep(Math.max(1, rawMax - rawMin));
    const domainMin = rawMin <= 1 ? 1 : Math.max(1, Math.floor(rawMin / step) * step);
    let domainMax = Math.ceil(rawMax / step) * step;
    if (domainMax <= domainMin) domainMax = domainMin + step;

    const ticks: number[] = [];
    for (let t = domainMin; t <= domainMax + step / 2; t += step) {
      ticks.push(t);
      if (ticks.length > 10) break;
    }

    const xForYear = (year: number) => {
      const i = sortedYears.indexOf(year);
      return i < 0 ? null : pad.left + (i + 0.5) * slot;
    };
    const yForRank = (rank: number) =>
      pad.top + ((rank - domainMin) / (domainMax - domainMin)) * plotH;

    const selectedIdx = selectedYear !== null ? sortedYears.indexOf(selectedYear) : -1;

    body = (
      <svg
          viewBox={`0 0 ${width} ${height}`}
          width="100%"
          role="img"
          aria-label="Ranking trend over the selected years"
          style={{ display: "block", minWidth: 560 }}
        >
          {/* Selected year highlight band */}
          {selectedIdx >= 0 ? (
            <rect
              x={pad.left + selectedIdx * slot + 4}
              y={pad.top}
              width={Math.max(8, slot - 8)}
              height={plotH}
              rx={10}
              fill="#fdf2fb"
            />
          ) : null}

          {/* Y grid + labels (inverted axis: rank 1 at the top) */}
          {ticks.map((tick) => {
            const yy = yForRank(tick);
            return (
              <g key={`tick-${tick}`}>
                <line
                  x1={pad.left}
                  y1={yy}
                  x2={width - pad.right}
                  y2={yy}
                  stroke="#eef2f7"
                  strokeWidth={1}
                />
                <text
                  x={pad.left - 10}
                  y={yy + 4}
                  textAnchor="end"
                  fontSize={11}
                  fill="#9ca3af"
                >
                  #{Number.isInteger(tick) ? tick : tick.toFixed(1)}
                </text>
              </g>
            );
          })}

          {/* X axis year labels */}
          {sortedYears.map((year) => {
            const xx = xForYear(year);
            if (xx === null) return null;
            const isSelected = year === selectedYear;
            return (
              <text
                key={`year-${year}`}
                x={xx}
                y={height - 14}
                textAnchor="middle"
                fontSize={12}
                fontWeight={isSelected ? 800 : 500}
                fill={isSelected ? "#9a3197" : "#6b7280"}
              >
                {year}
              </text>
            );
          })}

          {/* Series */}
          {visibleSeries.map((s) => {
            const color = colorFor(s.key);
            const pts = s.points
              .filter((p) => yearSet.has(p.year))
              .map((p) => ({ p, cx: xForYear(p.year), cy: yForRank(p.parsed.point) }))
              .filter((x): x is { p: ChartPoint; cx: number; cy: number } => x.cx !== null);

            if (!pts.length) return null;
            const polyline = pts.map((x) => `${x.cx},${x.cy}`).join(" ");

            return (
              <g key={s.key}>
                {pts.length >= 2 ? (
                  <polyline
                    points={polyline}
                    fill="none"
                    stroke={color}
                    strokeWidth={2.6}
                    strokeLinejoin="round"
                    strokeLinecap="round"
                  />
                ) : null}
                {pts.map(({ p, cx, cy }) => {
                  const tooltip = {
                    leftPct: Math.max(10, Math.min(90, (cx / width) * 100)),
                    topPct: Math.max(2, (cy / height) * 100),
                    year: p.year,
                    seriesName: s.name,
                    rankText: rankText(p),
                    score:
                      p.score !== null && p.score !== undefined && p.score !== ""
                        ? `Score ${p.score}`
                        : "",
                  };
                  const showHover = () => setHover(tooltip);
                  const show = (event: React.MouseEvent) => {
                    event.stopPropagation();
                    showHover();
                  };
                  return (
                    <g key={`${s.key}-${p.year}`}>
                      {p.parsed.isBand ? (
                        <rect
                          x={cx - 5}
                          y={yForRank(p.parsed.low)}
                          width={10}
                          height={Math.max(6, yForRank(p.parsed.high) - yForRank(p.parsed.low))}
                          rx={5}
                          fill={color}
                          opacity={0.26}
                        />
                      ) : null}
                      <circle
                        cx={cx}
                        cy={cy}
                        r={p.parsed.isBand ? 3.6 : 4.6}
                        fill={color}
                        stroke="#ffffff"
                        strokeWidth={2}
                      />
                      <title>
                        {`${p.year} · ${s.name} · ${rankText(p)}${tooltip.score ? ` · ${tooltip.score}` : ""}`}
                      </title>
                      <circle
                        cx={cx}
                        cy={cy}
                        r={15}
                        fill="transparent"
                        pointerEvents="all"
                        style={{ cursor: "pointer" }}
                        onMouseEnter={show}
                        onMouseMove={show}
                        onMouseLeave={() => setHover(null)}
                      />
                    </g>
                  );
                })}
              </g>
            );
          })}
      </svg>
    );
  }

  return (
    <div
      style={{ position: "relative" }}
      onMouseLeave={() => setHover(null)}
    >
      <div
        style={{
          border: "1px solid var(--border-color, #e2e8f0)",
          borderRadius: 14,
          padding: "14px 16px 10px",
          background: "#ffffff",
          overflowX: "auto",
        }}
      >
        {body}
        <div
          style={{
            display: "flex",
            gap: 10,
            flexWrap: "wrap",
            alignItems: "center",
            marginTop: 8,
          }}
        >
          {series.map((s) => {
            const isHidden = hidden.has(s.key);
            const color = colorFor(s.key);
            return (
              <button
                key={s.key}
                type="button"
                title={isHidden ? `Show ${s.name}` : `Hide ${s.name}`}
                onClick={() => toggleSeries(s.key)}
                style={{
                  display: "inline-flex",
                  alignItems: "center",
                  gap: 6,
                  border: "1px solid",
                  borderColor: isHidden ? "var(--border-color, #e2e8f0)" : "transparent",
                  background: isHidden ? "#ffffff" : "var(--primary-light, #fef1fb)",
                  color: "var(--secondary, #070642)",
                  borderRadius: 999,
                  padding: "5px 11px",
                  fontSize: 12,
                  fontWeight: 600,
                  cursor: "pointer",
                  opacity: isHidden ? 0.55 : 1,
                }}
              >
                <span
                  style={{
                    width: 10,
                    height: 10,
                    borderRadius: 999,
                    background: color,
                    display: "inline-block",
                  }}
                />
                {s.shortName}
              </button>
            );
          })}
          <span style={{ marginLeft: "auto", color: "var(--text-muted, #64748b)", fontSize: 12 }}>
            Lower is better · hover a point for the exact rank
          </span>
        </div>
      </div>

      {hover ? (
        <div
          style={{
            position: "absolute",
            left: `${hover.leftPct}%`,
            top: `${hover.topPct}%`,
            transform: "translate(-50%, calc(-100% - 14px))",
            pointerEvents: "none",
            background: "#070642",
            color: "#ffffff",
            padding: "8px 12px",
            borderRadius: 10,
            fontSize: 12,
            lineHeight: 1.45,
            boxShadow: "0 8px 20px rgba(7, 6, 66, 0.25)",
            zIndex: 5,
            maxWidth: 320,
            whiteSpace: "nowrap",
          }}
        >
          <div style={{ fontWeight: 800 }}>
            {hover.year} · {hover.rankText}
          </div>
          <div style={{ opacity: 0.85, overflow: "hidden", textOverflow: "ellipsis" }}>
            {hover.seriesName}
          </div>
          {hover.score ? <div style={{ opacity: 0.85 }}>{hover.score}</div> : null}
        </div>
      ) : null}
    </div>
  );
}
