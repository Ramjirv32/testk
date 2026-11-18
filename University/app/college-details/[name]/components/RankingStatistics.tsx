"use client";

import React, { useState } from "react";
import {
  Trophy,
  Award,
  Medal,
  Globe,
  BookOpen,
  TrendingUp,
  ExternalLink,
  ShieldCheck,
  CheckCircle,
  FileText,
  Sparkles,
  Layers,
  GraduationCap
} from "lucide-react";

interface FiveYearRanking {
  year: number;
  ranking_body: string;
  category?: string;
  rank_or_band: string;
  score?: number | null;
  badge_type?: "gold" | "silver" | "certificate" | string;
  naac_grade?: string | null;
}

interface DepartmentRanking {
  department: string;
  rank_or_band: string;
  score?: number | null;
  world_rank?: string | null;
  national_rank?: string | null;
  source?: string;
}

interface ResearchCitations {
  total_publications?: number;
  total_citations?: number;
  h_index?: number;
  top_departments?: Array<{ department: string; citations?: number; publications?: number }>;
}

interface GlobalFootprint {
  international_centers?: string[];
  collaborations?: string[];
  global_alumni_network?: string;
}

interface DataSource {
  title: string;
  url: string;
  type?: string;
}

export interface RankingStatisticsProps {
  rankings: {
    latest_year?: number;
    nirf_rank_or_band?: string | null;
    nirf_score?: number | null;
    naac_grade?: string | null;
    naac_cgpa?: number | null;
    qs_world_rank?: string | null;
    the_world_rank?: string | null;
    national_rank?: string | null;
    state_rank?: string | null;
    ranking_summary?: string;
    five_year_ranking_path?: FiveYearRanking[];
    department_rankings?: DepartmentRanking[];
    research_citations?: ResearchCitations;
    global_footprint?: GlobalFootprint;
    data_sources?: DataSource[];
    derivedRankingHistory5Year?: any[];
    derivedRankingBreakdown?: any;
    allNirfTrend?: any[];
    liveAccredBodies?: any[];
  };
  country?: string;
}

export default function RankingStatistics({ rankings, country = "India" }: RankingStatisticsProps) {
  const isIndia = (country || "").toLowerCase().includes("india");
  const [selectedDeptIndex, setSelectedDeptIndex] = useState<number | null>(null);

  const formatRankValue = (val: any): string => {
    if (val === null || val === undefined || val === "" || val === 0 || val === -1) return "-";
    const s = String(val).trim();
    const lower = s.toLowerCase();
    if (
      lower === "not available in supplied information" ||
      lower === "not stated in provided information" ||
      lower === "not available" ||
      lower === "not_available" ||
      lower === "not ranked" ||
      lower === "not_ranked" ||
      lower === "n/a" ||
      lower === "na" ||
      lower === "null" ||
      lower === "undefined"
    ) {
      return "-";
    }
    return s;
  };

  // Normalize 5-Year Ranking Path
  const rankingPath: FiveYearRanking[] =
    rankings?.five_year_ranking_path && rankings.five_year_ranking_path.length > 0
      ? rankings.five_year_ranking_path.map((item) => ({
          ...item,
          rank_or_band: formatRankValue(item.rank_or_band),
        }))
      : (rankings?.derivedRankingHistory5Year || []).map((r: any, idx: number) => ({
          year: r.year,
          ranking_body: r.ranking_body || (isIndia ? "NIRF" : "QS"),
          category: r.ranking_category || "Overall",
          rank_or_band: formatRankValue(r.rank ? `#${r.rank}` : r.rank_band ? `Band: ${r.rank_band}` : "-"),
          score: r.score || null,
          badge_type: idx === 0 ? "gold" : idx === 1 ? "silver" : "certificate",
        }));

  // Normalize Department Rankings
  const deptRankings: DepartmentRanking[] =
    rankings?.department_rankings && rankings.department_rankings.length > 0
      ? rankings.department_rankings.map((d) => ({
          ...d,
          rank_or_band: formatRankValue(d.rank_or_band),
        }))
      : (rankings?.derivedRankingBreakdown?.subject_rankings || []).map((s: any) => ({
          department: s.subject,
          rank_or_band: formatRankValue(s.rank ? `#${s.rank}` : "Ranked"),
          national_rank: s.rank ? `#${s.rank}` : null,
        }));

  // Primary Highlights Cards
  const rawHeadlineRank = isIndia
    ? rankings?.nirf_rank_or_band || (rankingPath[0]?.rank_or_band) || "-"
    : rankings?.qs_world_rank || rankings?.the_world_rank || rankings?.national_rank || (rankingPath[0]?.rank_or_band) || "-";
  const headlineRank = formatRankValue(rawHeadlineRank);

  const headlineBody = isIndia ? "NIRF Ranking" : rankings?.qs_world_rank ? "QS World Rank" : rankings?.the_world_rank ? "THE World Rank" : "National Standing";

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "28px" }} className="w-full">
      {/* 1. Global / National Recognition Banner (Clean Theme with Paragraph Format and Cards Below) */}
      <section className="content-section">
        <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 12 }}>
          <span style={{ width: 4, height: 22, background: "var(--primary, #9a3197)", borderRadius: 2, display: "inline-block" }}></span>
          <h2 style={{ fontSize: "20px", fontWeight: 800, color: "var(--secondary, #070642)", margin: 0 }}>
            {isIndia ? "National & Institutional Standing" : "Global Recognition & Footprint"}
          </h2>
        </div>

        <p className="about-text" style={{ fontSize: "15px", lineHeight: "1.7", color: "var(--text-color, #334155)", margin: "0 0 20px 0" }}>
          {rankings?.ranking_summary ||
            `${isIndia ? "National Institutional Ranking Framework (NIRF) & NAAC accreditation status" : "International university rankings and research footprint"} highlighting academic quality, student success, and institutional prestige.`}
        </p>

        {/* Headline Metric Cards Grid */}
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(200px, 1fr))", gap: "16px" }}>
          {/* Headline Card 1: Primary Rank */}
          {(() => {
            const rankStr = String(headlineRank || "");
            const isLong = rankStr.length > 25;
            const isMed = rankStr.length > 12;
            const fSize = isLong ? "15px" : isMed ? "19px" : "24px";
            return (
              <div
                style={{
                  background: "var(--primary-light, #fef1fb)",
                  border: "1px solid rgba(154, 49, 151, 0.2)",
                  borderRadius: "14px",
                  padding: "18px 20px",
                  textAlign: "center",
                }}
              >
                <div style={{ fontSize: "12px", color: "var(--primary, #9a3197)", fontWeight: 700, textTransform: "uppercase", letterSpacing: "0.5px" }}>
                  {headlineBody}
                </div>
                <div style={{ fontSize: fSize, fontWeight: 900, color: "var(--secondary, #070642)", marginTop: 6, lineHeight: isLong ? 1.35 : 1.2 }}>
                  {headlineRank}
                </div>
                {rankings?.nirf_score ? (() => {
                  const cleanedScore = String(rankings.nirf_score)
                    .replace(/;\s*[^;:]+:\s*null/gi, "")
                    .replace(/[^;:]+:\s*null;?/gi, "")
                    .trim();
                  return cleanedScore ? (
                    <div style={{ fontSize: "12px", color: "var(--text-muted, #64748b)", marginTop: 4, fontWeight: 600 }}>
                      Score: {cleanedScore}
                    </div>
                  ) : null;
                })() : null}
              </div>
            );
          })()}

          {/* Headline Card 2: NAAC */}
          {isIndia && (rankings?.naac_grade || rankings?.naac_cgpa) && (
            <div
              style={{
                background: "var(--secondary-light, #eef2ff)",
                border: "1px solid rgba(7, 6, 66, 0.12)",
                borderRadius: "14px",
                padding: "18px 20px",
                textAlign: "center",
              }}
            >
              <div style={{ fontSize: "12px", color: "var(--secondary, #070642)", fontWeight: 700, textTransform: "uppercase", letterSpacing: "0.5px" }}>
                NAAC Accreditation
              </div>
              <div style={{ fontSize: "24px", fontWeight: 900, color: "var(--primary, #9a3197)", marginTop: 6 }}>
                {rankings.naac_grade || "Accredited"}
              </div>
              <div style={{ fontSize: "12px", color: "var(--text-muted, #64748b)", marginTop: 4, fontWeight: 600 }}>
                {rankings?.naac_cgpa ? `CGPA: ${rankings.naac_cgpa}` : "Institutional Grade"}
              </div>
            </div>
          )}

          {/* Headline Card 3: State Rank */}
          {rankings?.state_rank && (
            <div
              style={{
                background: "var(--primary-light, #fef1fb)",
                border: "1px solid rgba(154, 49, 151, 0.2)",
                borderRadius: "14px",
                padding: "18px 20px",
                textAlign: "center",
              }}
            >
              <div style={{ fontSize: "12px", color: "var(--primary, #9a3197)", fontWeight: 700, textTransform: "uppercase", letterSpacing: "0.5px" }}>
                State Standing
              </div>
              <div style={{ fontSize: "24px", fontWeight: 900, color: "var(--secondary, #070642)", marginTop: 6 }}>
                #{rankings.state_rank}
              </div>
              <div style={{ fontSize: "12px", color: "var(--text-muted, #64748b)", marginTop: 4, fontWeight: 600 }}>
                Regional Benchmark
              </div>
            </div>
          )}

          {/* Headline Card 4: International THE */}
          {!isIndia && rankings?.the_world_rank && (
            <div
              style={{
                background: "var(--secondary-light, #eef2ff)",
                border: "1px solid rgba(7, 6, 66, 0.12)",
                borderRadius: "14px",
                padding: "18px 20px",
                textAlign: "center",
              }}
            >
              <div style={{ fontSize: "12px", color: "var(--secondary, #070642)", fontWeight: 700, textTransform: "uppercase", letterSpacing: "0.5px" }}>
                THE World Rank
              </div>
              <div style={{ fontSize: "24px", fontWeight: 900, color: "var(--primary, #9a3197)", marginTop: 6 }}>
                {rankings.the_world_rank}
              </div>
              <div style={{ fontSize: "12px", color: "var(--text-muted, #64748b)", marginTop: 4, fontWeight: 600 }}>
                Times Higher Education
              </div>
            </div>
          )}
        </div>

        {/* Global Links Chips */}
        {rankings?.global_footprint && (rankings.global_footprint.collaborations?.length || rankings.global_footprint.international_centers?.length) ? (
          <div style={{ marginTop: 20, paddingTop: 16, borderTop: "1px solid var(--border-color, #e2e8f0)", display: "flex", gap: 10, alignItems: "center", flexWrap: "wrap" }}>
            <span style={{ fontSize: 13, color: "var(--secondary, #070642)", fontWeight: 700 }}>Active Global Links:</span>
            {rankings.global_footprint.collaborations?.map((c, i) => (
              <span key={i} style={{ background: "var(--primary-light, #fef1fb)", color: "var(--primary, #9a3197)", border: "1px solid rgba(154, 49, 151, 0.2)", borderRadius: "20px", padding: "4px 14px", fontSize: 12, fontWeight: 600 }}>
                {c}
              </span>
            ))}
            {rankings.global_footprint.international_centers?.map((c, i) => (
              <span key={i} style={{ background: "var(--secondary-light, #eef2ff)", color: "var(--secondary, #070642)", border: "1px solid rgba(7, 6, 66, 0.15)", borderRadius: "20px", padding: "4px 14px", fontSize: 12, fontWeight: 600 }}>
                {c}
              </span>
            ))}
          </div>
        ) : null}
      </section>

      {/* 2. Main Grid: Left (5-Year Timeline) + Right (Research Citations & Department Quality) */}
      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(360px, 1fr))", gap: "24px", alignItems: "start" }}>
        
        {/* Left Column: 5-Year Ranking Path Vertical Timeline */}
        <section
          style={{
            background: "var(--card-bg, #ffffff)",
            borderRadius: "18px",
            padding: "24px",
            border: "1px solid var(--border-color, #e2e8f0)",
            boxShadow: "0 2px 8px rgba(7, 6, 66, 0.04)",
          }}
        >
          <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 24, paddingBottom: 14, borderBottom: "1px solid var(--border-color, #e2e8f0)" }}>
            <h2 style={{ fontSize: "19px", fontWeight: 800, color: "var(--secondary, #070642)", margin: 0, display: "flex", alignItems: "center", gap: 10 }}>
              <span style={{ width: 4, height: 20, background: "var(--primary, #9a3197)", borderRadius: 2, display: "inline-block" }}></span>
              5-Year Ranking Path
            </h2>
            <span style={{ fontSize: 12, color: "var(--text-muted, #64748b)", fontWeight: 600, textTransform: "uppercase", letterSpacing: "0.5px" }}>
              Trajectory
            </span>
          </div>

          {rankingPath.length > 0 ? (
            <div style={{ position: "relative", paddingLeft: "32px", display: "flex", flexDirection: "column", gap: "20px" }}>
              {/* Connecting line */}
              <div
                style={{
                  position: "absolute",
                  left: "14px",
                  top: "14px",
                  bottom: "14px",
                  width: "3px",
                  background: "linear-gradient(to bottom, var(--primary, #9a3197) 0%, var(--accent, #e084cd) 50%, var(--secondary-light, #eef2ff) 100%)",
                  borderRadius: "2px",
                }}
              />

              {rankingPath.map((item, idx) => {
                const isFirst = idx === 0;
                const isSecond = idx === 1;

                const badgeBg = isFirst
                  ? "linear-gradient(135deg, var(--primary, #9a3197) 0%, #751e73 100%)"
                  : isSecond
                  ? "linear-gradient(135deg, var(--secondary, #070642) 0%, #150f55 100%)"
                  : "linear-gradient(135deg, var(--accent, #e084cd) 0%, #be62ab 100%)";

                return (
                  <div key={idx} style={{ position: "relative" }}>
                    {/* Marker Pin */}
                    <div
                      style={{
                        position: "absolute",
                        left: "-32px",
                        top: "16px",
                        width: "30px",
                        height: "30px",
                        borderRadius: "50%",
                        background: badgeBg,
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "center",
                        boxShadow: "0 2px 8px rgba(154, 49, 151, 0.25)",
                        border: "2px solid #ffffff",
                        zIndex: 2,
                      }}
                    >
                      {isFirst ? (
                        <Medal style={{ width: 15, height: 15, color: "#ffffff" }} />
                      ) : isSecond ? (
                        <Award style={{ width: 15, height: 15, color: "#ffffff" }} />
                      ) : (
                        <CheckCircle style={{ width: 15, height: 15, color: "#ffffff" }} />
                      )}
                    </div>

                    {/* Timeline Item Card */}
                    <div
                      style={{
                        background: "var(--card-bg, #ffffff)",
                        border: "1px solid var(--border-color, #e2e8f0)",
                        borderRadius: "14px",
                        padding: "16px 20px",
                        display: "flex",
                        justifyContent: "space-between",
                        alignItems: "center",
                        gap: 16,
                        transition: "transform 0.2s ease, box-shadow 0.2s ease",
                      }}
                    >
                      <div>
                        <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                          <span style={{ fontSize: "18px", fontWeight: 800, color: "var(--primary, #9a3197)" }}>
                            {item.year}
                          </span>
                          <span
                            style={{
                              fontSize: "12px",
                              background: "var(--primary-light, #fef1fb)",
                              color: "var(--primary, #9a3197)",
                              padding: "2px 10px",
                              borderRadius: "12px",
                              fontWeight: 700,
                            }}
                          >
                            {item.ranking_body}
                          </span>
                          {item.category && item.category !== "Overall" && (
                            <span style={{ fontSize: "12px", color: "var(--text-muted, #64748b)", fontWeight: 500 }}>
                              ({item.category})
                            </span>
                          )}
                        </div>
                        {item.naac_grade && (
                          <div style={{ fontSize: "12px", color: "var(--secondary, #070642)", fontWeight: 700, marginTop: 4 }}>
                            NAAC Grade: {item.naac_grade}
                          </div>
                        )}
                      </div>

                      <div style={{ textAlign: "right" }}>
                        <div style={{ fontSize: "20px", fontWeight: 800, color: "var(--secondary, #070642)" }}>
                          {formatRankValue(item.rank_or_band)}
                        </div>
                        {item.score !== undefined && item.score !== null && (
                          <div style={{ fontSize: "12px", color: "var(--text-muted, #64748b)", fontWeight: 600 }}>
                            Score: {item.score}
                          </div>
                        )}
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          ) : (
            <div style={{ color: "var(--text-muted, #64748b)", textAlign: "center", padding: "32px 0" }}>
              No historical trajectory available.
            </div>
          )}
        </section>

        {/* Right Column: Research Citations & Department Quality */}
        <div style={{ display: "flex", flexDirection: "column", gap: "24px" }}>
          
          {/* Research & Citation Network */}
          {rankings?.research_citations && (rankings.research_citations.total_publications || rankings.research_citations.total_citations || rankings.research_citations.h_index) ? (
            <section
              style={{
                background: "var(--card-bg, #ffffff)",
                borderRadius: "18px",
                padding: "24px",
                border: "1px solid var(--border-color, #e2e8f0)",
                boxShadow: "0 2px 8px rgba(7, 6, 66, 0.04)",
              }}
            >
              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 18 }}>
                <h2 style={{ fontSize: "18px", fontWeight: 800, color: "var(--secondary, #070642)", margin: 0, display: "flex", alignItems: "center", gap: 10 }}>
                  <span style={{ width: 4, height: 20, background: "var(--primary, #9a3197)", borderRadius: 2, display: "inline-block" }}></span>
                  Research & Citation Network
                </h2>
              </div>

              <div style={{ display: "grid", gridTemplateColumns: "repeat(3, 1fr)", gap: 12 }}>
                <div style={{ background: "var(--primary-light, #fef1fb)", padding: "16px", borderRadius: "14px", textAlign: "center", border: "1px solid rgba(154, 49, 151, 0.15)" }}>
                  <div style={{ fontSize: "11px", textTransform: "uppercase", color: "var(--primary, #9a3197)", fontWeight: 800 }}>Publications</div>
                  <div style={{ fontSize: "22px", fontWeight: 900, color: "var(--secondary, #070642)", marginTop: 4 }}>
                    {rankings.research_citations.total_publications?.toLocaleString() || "N/A"}
                  </div>
                </div>

                <div style={{ background: "var(--secondary-light, #eef2ff)", padding: "16px", borderRadius: "14px", textAlign: "center", border: "1px solid rgba(7, 6, 66, 0.1)" }}>
                  <div style={{ fontSize: "11px", textTransform: "uppercase", color: "var(--secondary, #070642)", fontWeight: 800 }}>Citations</div>
                  <div style={{ fontSize: "22px", fontWeight: 900, color: "var(--secondary, #070642)", marginTop: 4 }}>
                    {rankings.research_citations.total_citations?.toLocaleString() || "N/A"}
                  </div>
                </div>

                <div style={{ background: "var(--primary-light, #fef1fb)", padding: "16px", borderRadius: "14px", textAlign: "center", border: "1px solid rgba(154, 49, 151, 0.15)" }}>
                  <div style={{ fontSize: "11px", textTransform: "uppercase", color: "var(--primary, #9a3197)", fontWeight: 800 }}>H-Index</div>
                  <div style={{ fontSize: "22px", fontWeight: 900, color: "var(--primary, #9a3197)", marginTop: 4 }}>
                    {rankings.research_citations.h_index || "N/A"}
                  </div>
                </div>
              </div>
            </section>
          ) : null}

          {/* Department Quality & Subject Standings */}
          <section
            style={{
              background: "var(--card-bg, #ffffff)",
              borderRadius: "18px",
              padding: "24px",
              border: "1px solid var(--border-color, #e2e8f0)",
              boxShadow: "0 2px 8px rgba(7, 6, 66, 0.04)",
            }}
          >
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", marginBottom: 18 }}>
              <h2 style={{ fontSize: "18px", fontWeight: 800, color: "var(--secondary, #070642)", margin: 0, display: "flex", alignItems: "center", gap: 10 }}>
                <span style={{ width: 4, height: 20, background: "var(--primary, #9a3197)", borderRadius: 2, display: "inline-block" }}></span>
                Department Quality & Disciplines
              </h2>
              <span style={{ fontSize: 12, color: "var(--text-muted, #64748b)", fontWeight: 700 }}>
                {deptRankings.length} Ranked
              </span>
            </div>

            {deptRankings.length > 0 ? (
              <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(160px, 1fr))", gap: 12 }}>
                {deptRankings.map((dept, i) => {
                  const isHovered = selectedDeptIndex === i;
                  return (
                    <div
                      key={i}
                      onMouseEnter={() => setSelectedDeptIndex(i)}
                      onMouseLeave={() => setSelectedDeptIndex(null)}
                      style={{
                        background: isHovered ? "var(--primary-light, #fef1fb)" : "var(--card-bg, #ffffff)",
                        border: isHovered ? "1px solid var(--primary, #9a3197)" : "1px solid var(--border-color, #e2e8f0)",
                        borderRadius: "14px",
                        padding: "16px",
                        cursor: "pointer",
                        transition: "all 0.2s ease",
                      }}
                    >
                      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 8 }}>
                        <GraduationCap style={{ width: 18, height: 18, color: "var(--primary, #9a3197)" }} />
                        <span style={{ fontSize: "14px", fontWeight: 800, color: "var(--primary, #9a3197)" }}>
                          {dept.rank_or_band}
                        </span>
                      </div>
                      <div style={{ fontSize: "13px", fontWeight: 700, color: "var(--secondary, #070642)", lineHeight: "1.3" }}>
                        {dept.department}
                      </div>
                      {dept.score ? (
                        <div style={{ fontSize: "11px", color: "var(--text-muted, #64748b)", marginTop: 4, fontWeight: 600 }}>
                          Score: {dept.score}
                        </div>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            ) : (
              <div style={{ background: "var(--secondary-light, #eef2ff)", padding: "24px", borderRadius: "14px", border: "1px dashed var(--border-color, #e2e8f0)", textAlign: "center", color: "var(--secondary, #070642)", fontWeight: 500, fontSize: "14px" }}>
                Institutional accreditation and ranking status applies uniformly across all academic departments.
              </div>
            )}
          </section>

        </div>
      </div>

      {/* 3. Verified Data Sources Section */}
      {rankings?.data_sources && rankings.data_sources.length > 0 && (
        <section className="content-section">
          <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 16 }}>
            <FileText style={{ width: 18, height: 18, color: "var(--primary, #9a3197)" }} />
            <h2 className="section-title" style={{ margin: 0 }}>
              Verified Ranking Sources & Official Disclosures
            </h2>
          </div>
          <table className="data-table">
            <thead>
              <tr>
                <th>Document / Source Title</th>
                <th>Category</th>
                <th>Official Verification Link</th>
              </tr>
            </thead>
            <tbody>
              {rankings.data_sources.map((src, idx) => (
                <tr key={idx}>
                  <td>
                    <strong>{src.title || "Official Ranking Record"}</strong>
                  </td>
                  <td>
                    <span
                      style={{
                        display: "inline-block",
                        padding: "3px 10px",
                        borderRadius: "12px",
                        fontSize: "12px",
                        fontWeight: 700,
                        background: "var(--primary-light, #fef1fb)",
                        color: "var(--primary, #9a3197)",
                      }}
                    >
                      {src.type || "Ranking Verification"}
                    </span>
                  </td>
                  <td>
                    {src.url ? (() => {
                      const cleanUrl = src.url.startsWith("http") ? src.url : `https://${src.url}`;
                      const isLong = cleanUrl.length >= 40;
                      return (
                        <a
                          href={cleanUrl}
                          target="_blank"
                          rel="noopener noreferrer"
                          title={cleanUrl}
                          style={{
                            display: "inline-flex",
                            alignItems: "center",
                            gap: "6px",
                            padding: isLong ? "6px 14px" : "0",
                            borderRadius: isLong ? "8px" : "0",
                            background: isLong ? "var(--primary-light, #fef1fb)" : "transparent",
                            border: isLong ? "1px solid rgba(154, 49, 151, 0.25)" : "none",
                            color: "var(--primary, #9a3197)",
                            fontWeight: 600,
                            fontSize: "13px",
                            textDecoration: "none",
                            transition: "all 0.2s ease",
                          }}
                        >
                          <span>{isLong ? "Go to link" : cleanUrl}</span>
                          <ExternalLink style={{ width: 13, height: 13, flexShrink: 0 }} />
                        </a>
                      );
                    })() : (
                      "-"
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </div>
  );
}
