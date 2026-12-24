"use client";

import React, { useEffect, useState } from "react";
import {
  Award,
  ExternalLink,
  FileText,
  GraduationCap,
  TrendingUp,
  Trophy,
} from "lucide-react";
import RankingTrendChart from "./RankingTrendChart";
import {
  buildChartSeries,
  buildHeadlineCards,
  filterDepartments,
  getAvailableYears,
  isBlankRank,
  isPlainEmpty,
  normalizeDepartments,
  normalizePath,
  rankingFamily,
  resolveSelection,
  smartHeadline,
  titleLabel,
  toStringList,
  valueText,
} from "./ranking-utils";
import type { SelectionMode } from "./ranking-utils";

export interface RankingStatisticsProps {
  rankings: Record<string, any>;
  country?: string;
}

const pillStyle: React.CSSProperties = {
  display: "inline-flex",
  alignItems: "center",
  gap: 6,
  padding: "6px 12px",
  borderRadius: 999,
  background: "var(--primary-light, #fef1fb)",
  border: "1px solid rgba(154, 49, 151, 0.22)",
  color: "var(--secondary, #070642)",
  fontSize: 13,
  lineHeight: 1.35,
};

function toUrl(raw: any): string {
  if (typeof raw !== "string") return "";
  const t = raw.trim();
  if (!t) return "";
  if (/^https?:\/\//i.test(t)) return t;
  if (/^[\w-]+(\.[\w-]+)+([/?#].*)?$/i.test(t)) return `https://${t}`;
  return "";
}

function SectionHeading({
  icon,
  title,
  right,
}: {
  icon: React.ReactNode;
  title: string;
  right?: React.ReactNode;
}) {
  return (
    <div
      style={{
        display: "flex",
        alignItems: "center",
        justifyContent: "space-between",
        gap: 12,
        marginBottom: 14,
        paddingBottom: 12,
        borderBottom: "1px solid var(--border-color, #e2e8f0)",
        flexWrap: "wrap",
      }}
    >
      <h2
        className="section-title"
        style={{
          fontSize: 19,
          fontWeight: 800,
          color: "var(--secondary, #070642)",
          margin: 0,
          padding: 0,
          border: "none",
          display: "flex",
          alignItems: "center",
          gap: 10,
        }}
      >
        <span
          style={{
            width: 4,
            height: 20,
            background: "var(--primary, #9a3197)",
            borderRadius: 2,
            display: "inline-block",
          }}
        />
        <span style={{ display: "inline-flex", color: "var(--primary, #9a3197)" }}>{icon}</span>
        {title}
      </h2>
      {right}
    </div>
  );
}

function ExtraValue({ value }: { value: any }) {
  if (Array.isArray(value)) {
    if (!value.length) return <span>—</span>;
    if (value.every((v) => v && typeof v === "object" && !Array.isArray(v))) {
      return (
        <div style={{ display: "grid", gap: 8 }}>
          {value.map((item, i) => (
            <div
              key={i}
              style={{
                background: "#fff",
                border: "1px solid var(--border-color, #e2e8f0)",
                borderRadius: 10,
                padding: "8px 10px",
                fontSize: 12.5,
                lineHeight: 1.5,
                color: "var(--secondary, #070642)",
              }}
            >
              {valueText(item)}
            </div>
          ))}
        </div>
      );
    }
    return (
      <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
        {value.map((v, i) => (
          <span
            key={i}
            style={{
              background: "var(--primary-light, #fef1fb)",
              color: "var(--primary, #9a3197)",
              border: "1px solid rgba(154, 49, 151, 0.2)",
              borderRadius: 999,
              padding: "4px 10px",
              fontSize: 12,
              fontWeight: 600,
            }}
          >
            {valueText(v)}
          </span>
        ))}
      </div>
    );
  }
  if (value && typeof value === "object") {
    const entries = Object.entries(value).filter(([, v]) => !isPlainEmpty(v));
    if (!entries.length) return <span>—</span>;
    return (
      <dl style={{ margin: 0, display: "grid", gap: 5 }}>
        {entries.map(([k, v]) => (
          <div
            key={k}
            style={{ display: "flex", justifyContent: "space-between", gap: 12, fontSize: 12.5 }}
          >
            <dt style={{ color: "var(--text-muted, #64748b)" }}>{titleLabel(k)}</dt>
            <dd
              style={{
                margin: 0,
                fontWeight: 600,
                color: "var(--secondary, #070642)",
                textAlign: "right",
                wordBreak: "break-word",
              }}
            >
              {valueText(v)}
            </dd>
          </div>
        ))}
      </dl>
    );
  }
  return (
    <span style={{ fontSize: 13.5, fontWeight: 700, color: "var(--secondary, #070642)" }}>
      {String(value)}
    </span>
  );
}

export default function RankingStatistics({ rankings, country = "India" }: RankingStatisticsProps) {
  const rk: Record<string, any> = rankings || {};
  const isIndia = String(country || rk.country || "").toLowerCase().includes("india");

  // Everyone's historical entries: prefer the canonical path, fall back to
  // derived history from current/historical rankings on older payloads.
  const rawPath: any[] =
    (Array.isArray(rk.five_year_ranking_path) && rk.five_year_ranking_path.length > 0 && rk.five_year_ranking_path) ||
    (Array.isArray(rk.ranking_history_5_year) && rk.ranking_history_5_year.length > 0 && rk.ranking_history_5_year) ||
    (Array.isArray(rk.derivedRankingHistory5Year) && rk.derivedRankingHistory5Year) ||
    [];

  const rawDepts: any[] =
    (Array.isArray(rk.department_rankings) && rk.department_rankings.length > 0 && rk.department_rankings) ||
    (Array.isArray(rk.subject_rankings) && rk.subject_rankings.length > 0 && rk.subject_rankings) ||
    (Array.isArray(rk.derivedRankingBreakdown?.subject_rankings) && rk.derivedRankingBreakdown.subject_rankings) ||
    [];

  const path = normalizePath(rawPath).sort((a, b) => b.year - a.year);
  const depts = normalizeDepartments(rawDepts);
  const years = getAvailableYears(path, depts, rk.latest_year);
  const yearsKey = years.join(",");

  const [selection, setSelection] = useState<SelectionMode>("latest3");
  useEffect(() => {
    if (
      typeof selection === "number" &&
      !yearsKey
        .split(",")
        .filter(Boolean)
        .map(Number)
        .includes(selection)
    ) {
      setSelection("latest3");
    }
  }, [yearsKey, selection]);

  const { chartYears, listYears } = resolveSelection(selection, years);
  const selectedYear = typeof selection === "number" ? selection : null;
  const headlineCards = buildHeadlineCards(rk, path);
  const deptByYear = filterDepartments(depts, selection, years);

  // ---- Ranking-body selector + split view ---------------------------------
  // Families available in the current list scope (Latest 3 / All / one year).
  const FAMILY_ORDER = ["QS", "THE", "NIRF", "ARWU", "US News", "FT", "NAAC", "National", "Regional", "Other"];
  const familyCounts = new Map<string, number>();
  for (const item of path) {
    if (!listYears.includes(item.year)) continue;
    const fam = rankingFamily(item.body);
    familyCounts.set(fam, (familyCounts.get(fam) || 0) + 1);
  }
  const availableFamilies = Array.from(familyCounts.keys()).sort((a, b) => {
    const ai = FAMILY_ORDER.indexOf(a);
    const bi = FAMILY_ORDER.indexOf(b);
    if (ai >= 0 && bi >= 0) return ai - bi;
    if (ai >= 0) return -1;
    if (bi >= 0) return 1;
    return a.localeCompare(b);
  });

  const [selectedFamily, setSelectedFamily] = useState<string>("all");
  const [viewMode, setViewMode] = useState<"combined" | "split">("combined");
  useEffect(() => {
    if (selectedFamily !== "all" && !availableFamilies.includes(selectedFamily)) {
      setSelectedFamily("all");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [yearsKey, selection]);

  const matchesFamily = (body: string) =>
    selectedFamily === "all" || rankingFamily(body) === selectedFamily;

  const chartSeriesAll = buildChartSeries(path, chartYears, 0);
  const filteredSeries =
    selectedFamily === "all"
      ? chartSeriesAll
      : chartSeriesAll.filter((s) => rankingFamily(s.body) === selectedFamily);
  // `series` name kept for the info-callout empty check below.
  const series = filteredSeries;

  const splitFamilies = Array.from(
    new Map(
      filteredSeries.map((s) => {
        const fam = rankingFamily(s.body);
        return [fam, filteredSeries.filter((x) => rankingFamily(x.body) === fam)] as const;
      }),
    ).entries(),
  ).map(([family, famSeries]) => ({ family, series: famSeries }));

  const visiblePath =
    selectedFamily === "all" ? path : path.filter((p) => matchesFamily(p.body));

  // Entries already plotted in the chart are NOT repeated below the graph.
  // Only entries the chart cannot draw (sentence ranks, single-year series,
  // years beyond the 6-year chart window) remain, in a collapsed list.
  const plottedKeys = new Set(
    filteredSeries.flatMap((s) =>
      s.points.map((p) => `${s.body}||${s.category.toLowerCase()}||${p.year}`),
    ),
  );
  const unplottedEntries = visiblePath.filter((item) => {
    if (!listYears.includes(item.year)) return false;
    const rawCat = item.category.trim();
    const isGeneric =
      !rawCat ||
      /^overall\b/i.test(rawCat) ||
      /^world university rankings\b/i.test(rawCat) ||
      /^qs world university rankings\b/i.test(rawCat);
    const cat = isGeneric ? "" : rawCat;
    return !plottedKeys.has(`${item.body}||${cat.toLowerCase()}||${item.year}`);
  });

  const deptFiltered =
    selectedFamily === "all"
      ? deptByYear
      : deptByYear.filter((d) => rankingFamily(d.body) === selectedFamily);

  // Research citation metrics
  const rc = rk.research_citations && typeof rk.research_citations === "object" ? rk.research_citations : null;
  const rcMetrics = rc
    ? [
        { label: "Publications", value: rc.total_publications },
        { label: "Citations", value: rc.total_citations },
        { label: "H-Index", value: rc.h_index },
      ].filter((m) => m.value !== null && m.value !== undefined && m.value !== "")
    : [];
  const rcDepts = rc ? toStringList(rc.top_departments) : [];
  const hasResearch = rcMetrics.length > 0 || rcDepts.length > 0;

  // Global footprint links
  const footprint =
    rk.global_footprint && typeof rk.global_footprint === "object" ? rk.global_footprint : null;
  const collabs = footprint ? toStringList(footprint.collaborations) : [];
  const centers = footprint ? toStringList(footprint.international_centers) : [];
  const alumni = footprint ? toStringList(footprint.global_alumni_network) : [];
  const hasFootprint = collabs.length + centers.length + alumni.length > 0;

  // Verified sources
  const rawSources = Array.isArray(rk.data_sources) ? rk.data_sources : [];
  const sourceList = rawSources
    .map((src: any, i: number) => {
      if (typeof src === "string") {
        const url = toUrl(src);
        return { title: url || `Source ${i + 1}`, url, type: "official" };
      }
      if (src && typeof src === "object") {
        const url = toUrl(src.url || src.link || src.source_url || src.href);
        return {
          title: String(src.title || src.name || src.label || url || `Source ${i + 1}`),
          url,
          type: String(src.type || src.category || "ranking"),
        };
      }
      return { title: `Source ${i + 1}`, url: "", type: "ranking" };
    })
    .filter((s) => s.title);

  // Fields already represented in the UI — everything else stays visible in
  // the collapsed "Additional Ranking Data" section (never silently dropped).
  const consumed = new Set<string>([
    "latest_year",
    "qs_world_rank", "the_world_rank", "national_rank", "state_rank",
    "arwu_shanghai_rank", "us_news_global_rank", "qs_regional_rank",
    "nirf_rank_or_band", "nirf_rank", "nirf_score", "naac_grade", "naac_cgpa",
    "ranking_summary", "summary",
    "five_year_ranking_path", "ranking_history_5_year", "ranking_history_5yr", "ranking_history",
    "derivedRankingHistory5Year", "derivedRankingBreakdown",
    "department_rankings", "subject_rankings",
    "current_rankings", "historical_rankings", "ranking_metadata", "ranking_bodies",
    "ranking_breakdown", "allNirfTrend", "liveAccredBodies",
    "rankings", "short_name", "college_name", "country", "iso_alpha_2", "iso_alpha_3", "total",
  ]);
  if (hasResearch) consumed.add("research_citations");
  if (hasFootprint) consumed.add("global_footprint");
  if (sourceList.length > 0) consumed.add("data_sources");

  const extraEntries = Object.entries(rk).filter(
    ([key, value]) => !consumed.has(key) && !isPlainEmpty(value),
  );

  const historyTitle =
    selection === "all"
      ? `${Math.min(Math.max(years.length, 1), 6)}-Year Ranking Path`
      : selection === "latest3"
        ? `Latest ${Math.min(Math.max(chartYears.length, 1), 3)}-Year Ranking Path`
        : `${selection} Ranking Snapshot`;

  const rangeNote =
    selection === "all" && years.length > 6
      ? `Showing the latest 6 of ${years.length} available years in the chart.`
      : selection === "latest3" && years.length > 3
        ? `Showing the latest 3 of ${years.length} available years. Choose All Years for the full 6-year path.`
        : "";

  return (
    <div className="w-full" style={{ display: "flex", flexDirection: "column", gap: 24 }}>
      {/* 1. Summary + smart headline cards */}
      <section className="content-section">
        <SectionHeading
          icon={<Trophy size={18} />}
          title={isIndia ? "National & Institutional Standing" : "Global Recognition & Footprint"}
          right={
            !isBlankRank(rk.latest_year) ? (
              <span style={{ fontSize: 12, fontWeight: 700, color: "var(--text-muted, #64748b)" }}>
                Latest edition: {String(rk.latest_year)}
              </span>
            ) : undefined
          }
        />

        <p
          className="about-text"
          style={{
            fontSize: 15,
            lineHeight: 1.7,
            color: "var(--text-color, #334155)",
            margin: "0 0 18px 0",
          }}
        >
          {rk.ranking_summary ||
            (isIndia
              ? "National Institutional Ranking Framework (NIRF) & NAAC accreditation status highlighting academic quality, student success, and institutional prestige."
              : "International university rankings and research footprint highlighting academic quality, student success, and institutional prestige.")}
        </p>

        {headlineCards.length > 0 ? (
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "repeat(auto-fit, minmax(215px, 1fr))",
              gap: 14,
            }}
          >
            {headlineCards.map((card, index) => {
              const size =
                card.main.length <= 7 ? 28 : card.main.length <= 12 ? 23 : card.main.length <= 20 ? 19 : 16;
              return (
                <div
                  key={`${card.label}-${index}`}
                  style={{
                    background: "#fff",
                    border: "1px solid var(--border-color, #e2e8f0)",
                    borderRadius: 16,
                    padding: "16px 18px",
                    boxShadow: "0 1px 2px rgba(7, 6, 66, 0.05)",
                    display: "flex",
                    flexDirection: "column",
                    minHeight: 112,
                  }}
                >
                  <div
                    style={{
                      fontSize: 11,
                      fontWeight: 800,
                      letterSpacing: 0.6,
                      textTransform: "uppercase",
                      color: "var(--primary, #9a3197)",
                      marginBottom: 8,
                    }}
                  >
                    {card.label}
                  </div>
                  <div
                    title={card.main}
                    style={{
                      fontSize: size,
                      fontWeight: 900,
                      color: "var(--secondary, #070642)",
                      lineHeight: 1.2,
                      wordBreak: "break-word",
                      overflowWrap: "anywhere",
                    }}
                  >
                    {card.main}
                  </div>
                  {card.detail ? (
                    <div
                      title={card.detail}
                      style={{
                        marginTop: 8,
                        fontSize: 12.5,
                        lineHeight: 1.5,
                        color: "var(--text-muted, #64748b)",
                        fontWeight: 500,
                        display: "-webkit-box",
                        WebkitLineClamp: 3,
                        WebkitBoxOrient: "vertical",
                        overflow: "hidden",
                      }}
                    >
                      {card.detail}
                    </div>
                  ) : null}
                  {card.sourceUrl ? (
                    <a
                      href={card.sourceUrl}
                      target="_blank"
                      rel="noopener noreferrer"
                      style={{
                        display: "inline-flex",
                        alignItems: "center",
                        gap: 4,
                        marginTop: 8,
                        fontSize: 12,
                        fontWeight: 600,
                        color: "var(--primary, #9a3197)",
                      }}
                    >
                      Source <ExternalLink size={11} />
                    </a>
                  ) : null}
                </div>
              );
            })}
          </div>
        ) : null}

        {hasFootprint ? (
          <div
            style={{
              marginTop: 20,
              paddingTop: 16,
              borderTop: "1px solid var(--border-color, #e2e8f0)",
              display: "flex",
              gap: 10,
              alignItems: "center",
              flexWrap: "wrap",
            }}
          >
            <span style={{ fontSize: 13, color: "var(--secondary, #070642)", fontWeight: 700 }}>
              Active Global Links:
            </span>
            {collabs.map((c, i) => (
              <span key={`collab-${i}`} style={pillStyle}>
                {c}
              </span>
            ))}
            {centers.map((c, i) => (
              <span
                key={`center-${i}`}
                style={{ ...pillStyle, background: "var(--secondary-light, #eef2ff)", border: "1px solid rgba(7, 6, 66, 0.15)" }}
              >
                {c}
              </span>
            ))}
            {alumni.map((c, i) => (
              <span key={`alumni-${i}`} style={pillStyle}>
                {c}
              </span>
            ))}
          </div>
        ) : null}
      </section>

      {/* 2. Ranking History — year selector + ranking-body selector + 6-year path chart */}
      {years.length > 0 ? (
        <section className="content-section">
          <SectionHeading
            icon={<TrendingUp size={18} />}
            title={`Ranking History — ${historyTitle}`}
            right={
              <span style={{ fontSize: 12, color: "var(--text-muted, #64748b)", fontWeight: 700 }}>
                {years.length} year{years.length === 1 ? "" : "s"} available
              </span>
            }
          />

          <div className="filter-buttons" style={{ marginBottom: 8 }}>
            <button
              type="button"
              className={`filter-btn ${selection === "latest3" ? "active" : ""}`}
              onClick={() => setSelection("latest3")}
            >
              Latest 3 Years
            </button>
            <button
              type="button"
              className={`filter-btn ${selection === "all" ? "active" : ""}`}
              onClick={() => setSelection("all")}
            >
              All Years ({years.length})
            </button>
            {years.map((year) => (
              <button
                key={year}
                type="button"
                className={`filter-btn ${selection === year ? "active" : ""}`}
                onClick={() => setSelection(year)}
              >
                {year}
              </button>
            ))}
          </div>

          {rangeNote ? (
            <p style={{ margin: "0 0 12px", fontSize: 12.5, color: "var(--text-muted, #64748b)" }}>
              {rangeNote}
            </p>
          ) : (
            <div style={{ height: 6 }} />
          )}

          {availableFamilies.length > 1 ? (
            <div
              style={{
                display: "flex",
                flexWrap: "wrap",
                alignItems: "center",
                gap: 8,
                marginBottom: 12,
              }}
            >
              <span
                style={{
                  fontSize: 12,
                  fontWeight: 800,
                  letterSpacing: 0.5,
                  textTransform: "uppercase",
                  color: "var(--text-muted, #64748b)",
                  marginRight: 2,
                }}
              >
                Ranking:
              </span>
              {["all", ...availableFamilies].map((fam) => {
                const isActive = selectedFamily === fam;
                const label =
                  fam === "all" ? "All Rankings" : `${fam} (${familyCounts.get(fam) || 0})`;
                return (
                  <button
                    key={fam}
                    type="button"
                    className={`filter-btn ${isActive ? "active" : ""}`}
                    onClick={() => setSelectedFamily(fam)}
                  >
                    {label}
                  </button>
                );
              })}
              {splitFamilies.length > 1 ? (
                <span
                  style={{ display: "inline-flex", alignItems: "center", gap: 6, marginLeft: "auto" }}
                >
                  <span
                    style={{
                      fontSize: 12,
                      fontWeight: 800,
                      letterSpacing: 0.5,
                      textTransform: "uppercase",
                      color: "var(--text-muted, #64748b)",
                    }}
                  >
                    View:
                  </span>
                  <button
                    type="button"
                    className={`filter-btn ${viewMode === "combined" ? "active" : ""}`}
                    onClick={() => setViewMode("combined")}
                  >
                    Combined
                  </button>
                  <button
                    type="button"
                    className={`filter-btn ${viewMode === "split" ? "active" : ""}`}
                    onClick={() => setViewMode("split")}
                  >
                    Split by ranking
                  </button>
                </span>
              ) : null}
            </div>
          ) : null}

          {series.length > 0 ? (
            viewMode === "split" && splitFamilies.length > 1 ? (
              <div style={{ display: "grid", gap: 16 }}>
                {splitFamilies.map(({ family, series: famSeries }) => (
                  <div key={family}>
                    <div
                      style={{
                        display: "flex",
                        alignItems: "baseline",
                        gap: 10,
                        flexWrap: "wrap",
                        marginBottom: 8,
                      }}
                    >
                      <span
                        style={{
                          fontSize: 16,
                          fontWeight: 800,
                          color: "var(--secondary, #070642)",
                        }}
                      >
                        {family} Rankings
                      </span>
                      <span
                        style={{
                          fontSize: 12,
                          fontWeight: 600,
                          color: "var(--text-muted, #64748b)",
                        }}
                      >
                        {famSeries.length} series ·{" "}
                        {famSeries.reduce((n, s) => n + s.points.length, 0)} ranked years
                      </span>
                    </div>
                    <RankingTrendChart
                      series={famSeries}
                      years={chartYears}
                      selectedYear={selectedYear}
                      height={230}
                    />
                  </div>
                ))}
              </div>
            ) : (
              <RankingTrendChart series={series} years={chartYears} selectedYear={selectedYear} />
            )
          ) : (
            <div
              className="info-callout"
              style={{ lineHeight: 1.6, fontSize: 14 }}
            >
              {visiblePath.length === 0 && selectedFamily !== "all"
                ? `No ${selectedFamily} ranking entries are published in the selected range — try All Rankings, or a different year range.`
                : path.length === 0
                  ? "No year-by-year ranking history is published for this institution yet."
                  : selectedFamily !== "all"
                    ? `The ${selectedFamily} entries in this range don't form a trend line yet (a line needs at least two years of comparable numeric ranks). They are listed in "Other entries not in chart" below.`
                    : "A trend line needs at least two years of comparable numeric ranks. The available ranking entries are listed in \"Other entries not in chart\" below."}
            </div>
          )}

          {unplottedEntries.length > 0 ? (
            <details
              style={{
                marginTop: 14,
                background: "#fff",
                border: "1px solid var(--border-color, #e2e8f0)",
                borderRadius: 14,
                overflow: "hidden",
              }}
            >
              <summary
                style={{
                  cursor: "pointer",
                  padding: "12px 16px",
                  fontWeight: 700,
                  color: "var(--secondary, #070642)",
                  fontSize: 13.5,
                }}
              >
                Other entries not in chart ({unplottedEntries.length})
                <span
                  style={{
                    fontWeight: 500,
                    color: "var(--text-muted, #64748b)",
                    marginLeft: 8,
                    fontSize: 12,
                  }}
                >
                  sentence ranks &amp; single-year results
                </span>
              </summary>
              <div style={{ padding: "4px 16px 16px", display: "grid", gap: 8 }}>
                {unplottedEntries.map((item, i) => {
                  const smart = smartHeadline(item.rankDisplay || item.naacGrade || "");
                  const main = smart?.main || "—";
                  return (
                    <div
                      key={`${item.year}-${item.body}-${item.category}-${i}`}
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 12,
                        flexWrap: "wrap",
                        border: "1px solid var(--border-color, #e2e8f0)",
                        borderRadius: 12,
                        padding: "10px 14px",
                      }}
                    >
                      <span
                        style={{
                          fontSize: 15,
                          fontWeight: 800,
                          color: "var(--primary, #9a3197)",
                          minWidth: 44,
                        }}
                      >
                        {item.year}
                      </span>
                      <span
                        style={{
                          fontSize: 11,
                          fontWeight: 800,
                          letterSpacing: 0.4,
                          textTransform: "uppercase",
                          background: "var(--primary-light, #fef1fb)",
                          color: "var(--primary, #9a3197)",
                          padding: "3px 9px",
                          borderRadius: 999,
                        }}
                      >
                        {item.body}
                      </span>
                      {item.category && !/^overall$/i.test(item.category) ? (
                        <span
                          style={{
                            fontSize: 12.5,
                            color: "var(--text-muted, #64748b)",
                            fontWeight: 600,
                            lineHeight: 1.35,
                          }}
                        >
                          {item.category}
                        </span>
                      ) : null}
                      <span
                        title={item.rankDisplay}
                        style={{
                          fontSize: 15,
                          fontWeight: 800,
                          color: "var(--secondary, #070642)",
                          wordBreak: "break-word",
                        }}
                      >
                        {main}
                      </span>
                      {smart?.detail ? (
                        <span
                          style={{
                            fontSize: 12.5,
                            lineHeight: 1.5,
                            color: "var(--text-muted, #64748b)",
                            fontWeight: 500,
                          }}
                        >
                          {smart.detail}
                        </span>
                      ) : null}
                      {item.score !== null && item.score !== undefined && item.score !== "" ? (
                        <span
                          style={{
                            fontSize: 12,
                            fontWeight: 600,
                            color: "var(--text-muted, #64748b)",
                          }}
                        >
                          Score: {String(item.score)}
                        </span>
                      ) : null}
                      {item.sourceUrl ? (
                        <a
                          href={item.sourceUrl}
                          target="_blank"
                          rel="noopener noreferrer"
                          style={{
                            display: "inline-flex",
                            alignItems: "center",
                            gap: 4,
                            fontSize: 12,
                            fontWeight: 600,
                            color: "var(--primary, #9a3197)",
                            marginLeft: "auto",
                          }}
                        >
                          Source <ExternalLink size={11} />
                        </a>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            </details>
          ) : series.length === 0 ? (
            <p style={{ margin: "18px 0 0", fontSize: 13.5, color: "var(--text-muted, #64748b)" }}>
              No {selectedFamily !== "all" ? `${selectedFamily} ranking ` : ""}entries are published
              for{" "}
              {selection === "latest3"
                ? "the latest 3 years"
                : selection === "all"
                  ? "the available years"
                  : selection}
              .
            </p>
          ) : null}
        </section>
      ) : null}

      {/* 3. Department / subject rankings */}
      <section className="content-section">
        <SectionHeading
          icon={<GraduationCap size={18} />}
          title="Department Quality & Disciplines"
          right={
            depts.length > 0 ? (
              <span style={{ fontSize: 12, color: "var(--text-muted, #64748b)", fontWeight: 700 }}>
                {deptFiltered.length} Ranked
              </span>
            ) : undefined
          }
        />

        {depts.length > 0 ? (
          deptFiltered.length > 0 ? (
            <div
              style={{
                display: "grid",
                gridTemplateColumns: "repeat(auto-fill, minmax(210px, 1fr))",
                gap: 12,
              }}
            >
              {deptFiltered.map((dept, i) => {
                const smart = smartHeadline(dept.rankDisplay);
                const main = smart?.main || "—";
                const detail = smart?.detail;
                const size = main.length <= 8 ? 18 : main.length <= 14 ? 15 : 13;
                return (
                  <div
                    key={`${dept.department}-${dept.year ?? ""}-${dept.body}-${i}`}
                    style={{
                      background: "#fff",
                      border: "1px solid var(--border-color, #e2e8f0)",
                      borderRadius: 14,
                      padding: "14px 16px",
                      display: "flex",
                      flexDirection: "column",
                      gap: 6,
                      boxShadow: "0 1px 2px rgba(7, 6, 66, 0.04)",
                    }}
                  >
                    <div
                      style={{
                        display: "flex",
                        justifyContent: "space-between",
                        alignItems: "flex-start",
                        gap: 10,
                      }}
                    >
                      <GraduationCap
                        size={18}
                        style={{ color: "var(--primary, #9a3197)", flexShrink: 0 }}
                      />
                      <span
                        title={dept.rankDisplay}
                        style={{
                          textAlign: "right",
                          fontSize: size,
                          fontWeight: 800,
                          color: "var(--primary, #9a3197)",
                          lineHeight: 1.25,
                          wordBreak: "break-word",
                        }}
                      >
                        {main}
                      </span>
                    </div>
                    {detail ? (
                      <div
                        style={{
                          fontSize: 11.5,
                          lineHeight: 1.45,
                          color: "var(--text-muted, #64748b)",
                          fontWeight: 500,
                        }}
                      >
                        {detail}
                      </div>
                    ) : null}
                    <div
                      style={{
                        fontSize: 13.5,
                        fontWeight: 700,
                        color: "var(--secondary, #070642)",
                        lineHeight: 1.35,
                      }}
                    >
                      {dept.department}
                    </div>
                    {dept.body || dept.year ? (
                      <div
                        style={{
                          display: "flex",
                          flexWrap: "wrap",
                          alignItems: "center",
                          gap: 6,
                          fontSize: 11.5,
                          color: "var(--text-muted, #64748b)",
                          fontWeight: 600,
                        }}
                      >
                        {dept.body ? (
                          <span
                            style={{
                              background: "var(--primary-light, #fef1fb)",
                              color: "var(--primary, #9a3197)",
                              padding: "2px 8px",
                              borderRadius: 999,
                            }}
                          >
                            {dept.body}
                          </span>
                        ) : null}
                        {dept.year ? <span>{dept.year}</span> : null}
                      </div>
                    ) : null}
                    {dept.score !== null && dept.score !== undefined && dept.score !== "" ? (
                      <div
                        style={{
                          fontSize: 11.5,
                          color: "var(--text-muted, #64748b)",
                          fontWeight: 600,
                        }}
                      >
                        Score: {String(dept.score)}
                      </div>
                    ) : null}
                    {dept.sourceUrl ? (
                      <a
                        href={dept.sourceUrl}
                        target="_blank"
                        rel="noopener noreferrer"
                        style={{
                          display: "inline-flex",
                          alignItems: "center",
                          gap: 4,
                          fontSize: 12,
                          fontWeight: 600,
                          color: "var(--primary, #9a3197)",
                        }}
                      >
                        Source <ExternalLink size={11} />
                      </a>
                    ) : null}
                  </div>
                );
              })}
            </div>
          ) : (
            <div
              style={{
                background: "var(--secondary-light, #eef2ff)",
                padding: "20px 24px",
                borderRadius: 14,
                border: "1px dashed var(--border-color, #e2e8f0)",
                color: "var(--secondary, #070642)",
                fontSize: 14,
                lineHeight: 1.6,
              }}
            >
              No {selectedFamily !== "all" ? `${selectedFamily} ` : ""}department rankings
              published for {typeof selection === "number" ? selection : "the selected range"}. Try{" "}
              <button
                type="button"
                onClick={() => {
                  setSelection("all");
                  setSelectedFamily("all");
                }}
                style={{
                  border: "none",
                  background: "none",
                  padding: 0,
                  color: "var(--primary, #9a3197)",
                  fontWeight: 700,
                  cursor: "pointer",
                  textDecoration: "underline",
                  fontSize: 14,
                }}
              >
                All Rankings, All Years
              </button>{" "}
              to see every published department ranking.
            </div>
          )
        ) : (
          <div
            style={{
              background: "var(--secondary-light, #eef2ff)",
              padding: "24px",
              borderRadius: 14,
              border: "1px dashed var(--border-color, #e2e8f0)",
              textAlign: "center",
              color: "var(--secondary, #070642)",
              fontWeight: 500,
              fontSize: 14,
            }}
          >
            Institutional accreditation and ranking status applies uniformly across all academic
            departments.
          </div>
        )}
      </section>

      {/* 4. Research citations */}
      {hasResearch ? (
        <section className="content-section">
          <SectionHeading icon={<Award size={18} />} title="Research & Citation Network" />
          {rcMetrics.length > 0 ? (
            <div
              style={{
                display: "grid",
                gridTemplateColumns: "repeat(auto-fit, minmax(150px, 1fr))",
                gap: 12,
              }}
            >
              {rcMetrics.map((metric) => (
                <div
                  key={metric.label}
                  style={{
                    background: "var(--primary-light, #fef1fb)",
                    padding: "16px",
                    borderRadius: 14,
                    textAlign: "center",
                    border: "1px solid rgba(154, 49, 151, 0.15)",
                  }}
                >
                  <div
                    style={{
                      fontSize: 11,
                      textTransform: "uppercase",
                      color: "var(--primary, #9a3197)",
                      fontWeight: 800,
                    }}
                  >
                    {metric.label}
                  </div>
                  <div
                    style={{
                      fontSize: 22,
                      fontWeight: 900,
                      color: "var(--secondary, #070642)",
                      marginTop: 4,
                    }}
                  >
                    {typeof metric.value === "number"
                      ? metric.value.toLocaleString()
                      : String(metric.value)}
                  </div>
                </div>
              ))}
            </div>
          ) : null}
          {rcDepts.length > 0 ? (
            <p
              style={{
                margin: rcMetrics.length > 0 ? "12px 0 0" : 0,
                fontSize: 13,
                lineHeight: 1.6,
                color: "var(--text-muted, #64748b)",
              }}
            >
              <strong style={{ color: "var(--secondary, #070642)" }}>Top departments:</strong>{" "}
              {rcDepts.join(", ")}
            </p>
          ) : null}
        </section>
      ) : null}

      {/* 5. Verified sources — cards */}
      {sourceList.length > 0 ? (
        <section className="content-section">
          <SectionHeading icon={<FileText size={18} />} title="Verified Ranking Sources" />
          <div style={{ display: "grid", gap: 10 }}>
            {sourceList.map((source, index) => (
              <div
                key={`${source.title}-${index}`}
                style={{
                  background: "#fff",
                  border: "1px solid var(--border-color, #e2e8f0)",
                  borderRadius: 14,
                  padding: "14px 18px",
                  display: "flex",
                  alignItems: "center",
                  justifyContent: "space-between",
                  gap: 14,
                  flexWrap: "wrap",
                  boxShadow: "0 1px 2px rgba(7, 6, 66, 0.04)",
                }}
              >
                <div
                  style={{
                    display: "flex",
                    alignItems: "center",
                    gap: 10,
                    flexWrap: "wrap",
                    minWidth: 0,
                  }}
                >
                  <span
                    style={{
                      fontSize: 14,
                      fontWeight: 600,
                      color: "var(--secondary, #070642)",
                      lineHeight: 1.45,
                    }}
                  >
                    {source.title}
                  </span>
                  <span
                    style={{
                      display: "inline-block",
                      padding: "3px 10px",
                      borderRadius: 12,
                      fontSize: 12,
                      fontWeight: 700,
                      background: "var(--primary-light, #fef1fb)",
                      color: "var(--primary, #9a3197)",
                    }}
                  >
                    {source.type}
                  </span>
                </div>
                {source.url ? (
                  <a
                    href={source.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    style={{
                      display: "inline-flex",
                      alignItems: "center",
                      gap: 4,
                      color: "var(--primary, #9a3197)",
                      fontWeight: 600,
                      fontSize: 13,
                      whiteSpace: "nowrap",
                    }}
                  >
                    Go to link <ExternalLink size={13} />
                  </a>
                ) : (
                  <span style={{ color: "var(--text-muted, #64748b)", fontSize: 13 }}>—</span>
                )}
              </div>
            ))}
          </div>
        </section>
      ) : null}

      {/* 6. Catch-all: unknown / extra ranking fields (collapsed) */}
      {extraEntries.length > 0 ? (
        <section className="content-section">
          <SectionHeading icon={<FileText size={18} />} title="Additional Ranking Data" />
          <details
            style={{
              background: "#fff",
              border: "1px solid var(--border-color, #e2e8f0)",
              borderRadius: 14,
              overflow: "hidden",
            }}
          >
            <summary
              style={{
                cursor: "pointer",
                padding: "14px 18px",
                fontWeight: 700,
                color: "var(--secondary, #070642)",
                fontSize: 14,
              }}
            >
              View {extraEntries.length} additional field{extraEntries.length === 1 ? "" : "s"}
            </summary>
            <div
              style={{
                padding: "4px 18px 18px",
                display: "grid",
                gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))",
                gap: 12,
                maxHeight: 480,
                overflowY: "auto",
              }}
            >
              {extraEntries.map(([key, value]) => (
                <div
                  key={key}
                  style={{
                    background: "var(--primary-light, #fef1fb)",
                    border: "1px solid rgba(154, 49, 151, 0.15)",
                    borderRadius: 12,
                    padding: "12px 14px",
                    minWidth: 0,
                  }}
                >
                  <div
                    style={{
                      fontSize: 11,
                      fontWeight: 800,
                      letterSpacing: 0.5,
                      textTransform: "uppercase",
                      color: "var(--primary, #9a3197)",
                      marginBottom: 6,
                    }}
                  >
                    {titleLabel(key)}
                  </div>
                  <ExtraValue value={value} />
                </div>
              ))}
            </div>
          </details>
        </section>
      ) : null}
    </div>
  );
}
