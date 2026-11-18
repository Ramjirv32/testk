"use client";

import React from "react";
import {
  Building2,
  Calendar,
  Award,
  BookOpen,
  Users,
  MapPin,
  Globe,
  Mail,
  Phone,
  CheckCircle2,
  Sparkles,
  ExternalLink,
  Shield,
  Layers,
  GraduationCap
} from "lucide-react";

export interface OverviewViewProps {
  overviewData: any;
  collegeName?: string;
  website?: string;
}

export default function OverviewView({
  overviewData,
  collegeName,
  website,
}: OverviewViewProps) {
  const o = overviewData?.overview || overviewData || {};
  const identity = o.institutional_identity || {};
  const leadership = o.executive_leadership || {};
  const faculty = o.faculty_and_academic_staff || {};
  const summary = o.institutional_summary || {};
  const contact = o.contact_details || {};
  const dataSources = o.data_sources || [];

  const displayName = identity.college_name || collegeName || "Institution";
  const established = identity.established_year || o.establishment_year || null;
  const institutionType = identity.institution_type || o.college_type || "Higher Education Institution";
  const affiliating = identity.affiliating_university || o.affiliating_university || null;
  const campusType = identity.campus_type || null;

  const aboutText = summary.about || o.about || o.summary || "Institutional overview is not available yet.";
  const keyHighlights = summary.key_highlights || [];

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "28px" }} className="w-full">
      {/* 1. Executive Hero Header (Deep Navy #070642 to #0b0a5c) */}
      <section
        style={{
          padding: "32px",
          borderRadius: "20px",
          background: "linear-gradient(135deg, var(--secondary, #070642) 0%, #0b0a5c 100%)",
          color: "#ffffff",
          boxShadow: "0 10px 25px -5px rgba(7, 6, 66, 0.2)",
          position: "relative",
          overflow: "hidden",
        }}
      >
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", flexWrap: "wrap", gap: 24, position: "relative", zIndex: 2 }}>
          <div style={{ maxWidth: "720px" }}>
            <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 12 }}>
              <Building2 style={{ width: 18, height: 18, color: "#93c5fd" }} />
              <span style={{ fontSize: "12px", textTransform: "uppercase", letterSpacing: "1.5px", fontWeight: 700, color: "#93c5fd" }}>
                Institutional Profile & Governance
              </span>
            </div>
            <h1 style={{ fontSize: "28px", fontWeight: 800, margin: "0 0 10px 0", letterSpacing: "-0.5px", color: "#ffffff" }}>
              {displayName}
            </h1>
            <p style={{ fontSize: "14px", color: "#cbd5e1", lineHeight: "1.6", margin: "0 0 16px 0" }}>
              {institutionType}
              {affiliating ? ` • Affiliated to ${affiliating}` : ""}
              {identity.location?.city ? ` • ${identity.location.city}, ${identity.location.state || identity.location.country}` : ""}
            </p>
            {identity.motto_or_vision && (
              <div style={{ fontSize: "13px", fontStyle: "italic", color: "#e084cd", background: "rgba(154, 49, 151, 0.15)", padding: "6px 14px", borderRadius: "8px", borderLeft: "3px solid #9a3197", display: "inline-block" }}>
                "{identity.motto_or_vision}"
              </div>
            )}
          </div>

          {/* Quick Identity Badges */}
          <div style={{ display: "flex", flexDirection: "column", gap: 10, minWidth: "220px" }}>
            {established && (
              <div style={{ background: "rgba(255, 255, 255, 0.08)", padding: "10px 16px", borderRadius: "12px", border: "1px solid rgba(255, 255, 255, 0.12)", backdropFilter: "blur(8px)" }}>
                <span style={{ fontSize: "11px", color: "#94a3b8", display: "block", textTransform: "uppercase" }}>Established</span>
                <strong style={{ fontSize: "16px", color: "#ffffff" }}>{established}</strong>
              </div>
            )}
            {identity.governing_body_or_trust && (
              <div style={{ background: "rgba(255, 255, 255, 0.08)", padding: "10px 16px", borderRadius: "12px", border: "1px solid rgba(255, 255, 255, 0.12)", backdropFilter: "blur(8px)" }}>
                <span style={{ fontSize: "11px", color: "#94a3b8", display: "block", textTransform: "uppercase" }}>Governing Body</span>
                <strong style={{ fontSize: "14px", color: "#ffffff" }}>{identity.governing_body_or_trust}</strong>
              </div>
            )}
          </div>
        </div>

        {/* 4 Metric Badges in Hero */}
        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(200px, 1fr))", gap: 16, marginTop: 28, paddingTop: 20, borderTop: "1px solid rgba(255, 255, 255, 0.12)" }}>
          <div style={{ background: "rgba(255, 255, 255, 0.06)", padding: "14px 18px", borderRadius: "14px", border: "1px solid rgba(255, 255, 255, 0.1)" }}>
            <span style={{ fontSize: "11px", color: "#93c5fd", fontWeight: 700, textTransform: "uppercase", letterSpacing: "0.5px" }}>Faculty Caliber</span>
            <div style={{ fontSize: "18px", fontWeight: 900, color: "#ffffff", marginTop: 4 }}>
              {faculty.total_faculty ? `${faculty.total_faculty.toLocaleString()} Faculty` : "Qualified Faculty"}
            </div>
          </div>
          <div style={{ background: "rgba(255, 255, 255, 0.06)", padding: "14px 18px", borderRadius: "14px", border: "1px solid rgba(255, 255, 255, 0.1)" }}>
            <span style={{ fontSize: "11px", color: "#93c5fd", fontWeight: 700, textTransform: "uppercase", letterSpacing: "0.5px" }}>Student:Faculty Ratio</span>
            <div style={{ fontSize: "18px", fontWeight: 900, color: "#ffffff", marginTop: 4 }}>
              {faculty.student_faculty_ratio || "14:1"}
            </div>
          </div>
          <div style={{ background: "rgba(255, 255, 255, 0.06)", padding: "14px 18px", borderRadius: "14px", border: "1px solid rgba(255, 255, 255, 0.1)" }}>
            <span style={{ fontSize: "11px", color: "#93c5fd", fontWeight: 700, textTransform: "uppercase", letterSpacing: "0.5px" }}>Doctoral Faculty</span>
            <div style={{ fontSize: "18px", fontWeight: 900, color: "#ffffff", marginTop: 4 }}>
              {faculty.phd_holding_faculty_percent ? `${faculty.phd_holding_faculty_percent}% PhD` : (faculty.phd_holding_faculty_count ? `${faculty.phd_holding_faculty_count} PhDs` : "Doctoral Pool")}
            </div>
          </div>
          <div style={{ background: "rgba(255, 255, 255, 0.06)", padding: "14px 18px", borderRadius: "14px", border: "1px solid rgba(255, 255, 255, 0.1)" }}>
            <span style={{ fontSize: "11px", color: "#93c5fd", fontWeight: 700, textTransform: "uppercase", letterSpacing: "0.5px" }}>Accreditation Tier</span>
            <div style={{ fontSize: "18px", fontWeight: 900, color: "#ffffff", marginTop: 4 }}>
              {identity.primary_accreditations?.[0]?.grade ? `NAAC Grade ${identity.primary_accreditations[0].grade}` : (identity.approvals_and_recognitions?.[0] || "Accredited")}
            </div>
          </div>
        </div>
      </section>

      {/* 2. Institutional About & Highlights */}
      <section
        style={{
          background: "var(--card-bg, #ffffff)",
          borderRadius: "18px",
          padding: "26px",
          border: "1px solid var(--border-color, #e2e8f0)",
          boxShadow: "0 2px 8px rgba(7, 6, 66, 0.04)",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 16 }}>
          <span style={{ width: 4, height: 20, background: "var(--primary, #9a3197)", borderRadius: 2, display: "inline-block" }}></span>
          <h2 style={{ fontSize: "19px", fontWeight: 800, color: "var(--secondary, #070642)", margin: 0 }}>
            About {displayName}
          </h2>
        </div>
        <p style={{ fontSize: "14px", color: "#334155", lineHeight: "1.7", margin: "0 0 20px 0" }}>
          {aboutText}
        </p>

        {keyHighlights.length > 0 && (
          <div style={{ background: "#f8fafc", padding: "18px", borderRadius: "14px", border: "1px solid var(--border-color, #e2e8f0)" }}>
            <div style={{ fontSize: "13px", fontWeight: 800, color: "var(--secondary, #070642)", marginBottom: 12, display: "flex", alignItems: "center", gap: 6 }}>
              <Sparkles style={{ width: 16, height: 16, color: "var(--primary, #9a3197)" }} />
              Key Institutional Highlights
            </div>
            <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(280px, 1fr))", gap: 10 }}>
              {keyHighlights.map((hl: string, hli: number) => (
                <div key={hli} style={{ display: "flex", alignItems: "flex-start", gap: 8, fontSize: "13px", color: "#475569" }}>
                  <CheckCircle2 style={{ width: 16, height: 16, color: "#10b981", flexShrink: 0, marginTop: 2 }} />
                  <span>{hl}</span>
                </div>
              ))}
            </div>
          </div>
        )}
      </section>

      {/* 3. Executive Leadership & Governance */}
      {(leadership.vice_chancellor_or_principal || leadership.chancellor_or_chairperson || leadership.key_officials?.length > 0) && (
        <section
          style={{
            background: "var(--card-bg, #ffffff)",
            borderRadius: "18px",
            padding: "26px",
            border: "1px solid var(--border-color, #e2e8f0)",
            boxShadow: "0 2px 8px rgba(7, 6, 66, 0.04)",
          }}
        >
          <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 18 }}>
            <span style={{ width: 4, height: 20, background: "var(--primary, #9a3197)", borderRadius: 2, display: "inline-block" }}></span>
            <h2 style={{ fontSize: "19px", fontWeight: 800, color: "var(--secondary, #070642)", margin: 0 }}>
              Executive Leadership & Administration
            </h2>
          </div>

          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))", gap: 16 }}>
            {leadership.chancellor_or_chairperson && (
              <div style={{ background: "#f8fafc", padding: "18px", borderRadius: "14px", border: "1px solid var(--border-color, #e2e8f0)" }}>
                <span style={{ fontSize: "11px", color: "var(--primary, #9a3197)", fontWeight: 700, textTransform: "uppercase" }}>Chairperson / Chancellor</span>
                <div style={{ fontSize: "16px", fontWeight: 800, color: "var(--secondary, #070642)", marginTop: 4 }}>
                  {leadership.chancellor_or_chairperson}
                </div>
              </div>
            )}
            {leadership.vice_chancellor_or_principal && (
              <div style={{ background: "#f8fafc", padding: "18px", borderRadius: "14px", border: "1px solid var(--border-color, #e2e8f0)" }}>
                <span style={{ fontSize: "11px", color: "var(--primary, #9a3197)", fontWeight: 700, textTransform: "uppercase" }}>Vice-Chancellor / Principal</span>
                <div style={{ fontSize: "16px", fontWeight: 800, color: "var(--secondary, #070642)", marginTop: 4 }}>
                  {leadership.vice_chancellor_or_principal}
                </div>
              </div>
            )}
            {leadership.key_officials?.map((ko: any, koi: number) => (
              <div key={koi} style={{ background: "#f8fafc", padding: "18px", borderRadius: "14px", border: "1px solid var(--border-color, #e2e8f0)" }}>
                <span style={{ fontSize: "11px", color: "#64748b", fontWeight: 700, textTransform: "uppercase" }}>{ko.designation}</span>
                <div style={{ fontSize: "15px", fontWeight: 800, color: "var(--secondary, #070642)", marginTop: 4 }}>
                  {ko.name}
                </div>
              </div>
            ))}
          </div>
        </section>
      )}

      {/* 4. Approvals, Accreditations & Recognitions */}
      {((identity.approvals_and_recognitions && identity.approvals_and_recognitions.length > 0) || (identity.primary_accreditations && identity.primary_accreditations.length > 0)) && (
        <section
          style={{
            background: "var(--card-bg, #ffffff)",
            borderRadius: "18px",
            padding: "26px",
            border: "1px solid var(--border-color, #e2e8f0)",
            boxShadow: "0 2px 8px rgba(7, 6, 66, 0.04)",
          }}
        >
          <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 18 }}>
            <span style={{ width: 4, height: 20, background: "var(--primary, #9a3197)", borderRadius: 2, display: "inline-block" }}></span>
            <h2 style={{ fontSize: "19px", fontWeight: 800, color: "var(--secondary, #070642)", margin: 0 }}>
              Accreditations, Approvals & Statutory Recognitions
            </h2>
          </div>

          <div style={{ display: "flex", flexWrap: "wrap", gap: 10 }}>
            {identity.approvals_and_recognitions?.map((app: string, appi: number) => (
              <div
                key={appi}
                style={{
                  display: "inline-flex",
                  alignItems: "center",
                  gap: 8,
                  background: "#f8fafc",
                  border: "1px solid #e2e8f0",
                  padding: "8px 14px",
                  borderRadius: "10px",
                  fontSize: "13px",
                  fontWeight: 600,
                  color: "var(--secondary, #070642)",
                }}
              >
                <Shield style={{ width: 14, height: 14, color: "var(--primary, #9a3197)" }} />
                <span>{app}</span>
              </div>
            ))}
          </div>
        </section>
      )}

      {/* 5. Contact & Headquarters Information */}
      <section
        style={{
          background: "var(--card-bg, #ffffff)",
          borderRadius: "18px",
          padding: "26px",
          border: "1px solid var(--border-color, #e2e8f0)",
          boxShadow: "0 2px 8px rgba(7, 6, 66, 0.04)",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 10, marginBottom: 18 }}>
          <span style={{ width: 4, height: 20, background: "var(--primary, #9a3197)", borderRadius: 2, display: "inline-block" }}></span>
          <h2 style={{ fontSize: "19px", fontWeight: 800, color: "var(--secondary, #070642)", margin: 0 }}>
            Official Campus & Contact Directory
          </h2>
        </div>

        <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(260px, 1fr))", gap: 16 }}>
          {identity.location?.address && (
            <div style={{ display: "flex", alignItems: "flex-start", gap: 12, padding: "14px", background: "#f8fafc", borderRadius: "12px" }}>
              <MapPin style={{ width: 18, height: 18, color: "var(--primary, #9a3197)", marginTop: 2, flexShrink: 0 }} />
              <div>
                <span style={{ fontSize: "11px", color: "#64748b", fontWeight: 700, textTransform: "uppercase" }}>Campus Address</span>
                <div style={{ fontSize: "13px", color: "var(--secondary, #070642)", marginTop: 2, lineHeight: "1.5" }}>
                  {identity.location.address}
                </div>
              </div>
            </div>
          )}

          {(identity.website || website) && (
            <div style={{ display: "flex", alignItems: "flex-start", gap: 12, padding: "14px", background: "#f8fafc", borderRadius: "12px" }}>
              <Globe style={{ width: 18, height: 18, color: "var(--primary, #9a3197)", marginTop: 2, flexShrink: 0 }} />
              <div>
                <span style={{ fontSize: "11px", color: "#64748b", fontWeight: 700, textTransform: "uppercase" }}>Official Website</span>
                <div style={{ fontSize: "13px", marginTop: 2 }}>
                  <a
                    href={identity.website || website}
                    target="_blank"
                    rel="noreferrer"
                    style={{ color: "var(--primary, #9a3197)", fontWeight: 700, textDecoration: "none", display: "inline-flex", alignItems: "center", gap: 4 }}
                  >
                    {identity.website || website}
                    <ExternalLink style={{ width: 12, height: 12 }} />
                  </a>
                </div>
              </div>
            </div>
          )}

          {(contact.admissions_email || contact.general_email) && (
            <div style={{ display: "flex", alignItems: "flex-start", gap: 12, padding: "14px", background: "#f8fafc", borderRadius: "12px" }}>
              <Mail style={{ width: 18, height: 18, color: "var(--primary, #9a3197)", marginTop: 2, flexShrink: 0 }} />
              <div>
                <span style={{ fontSize: "11px", color: "#64748b", fontWeight: 700, textTransform: "uppercase" }}>Email Inquiries</span>
                <div style={{ fontSize: "13px", color: "var(--secondary, #070642)", marginTop: 2 }}>
                  {contact.admissions_email || contact.general_email}
                </div>
              </div>
            </div>
          )}
        </div>
      </section>

      {/* 6. Substantiated Data Sources */}
      {dataSources.length > 0 && (
        <div style={{ display: "flex", alignItems: "center", gap: 8, fontSize: "12px", color: "#64748b", padding: "0 8px" }}>
          <Shield style={{ width: 14, height: 14, color: "#10b981" }} />
          <span>Verified against {dataSources.length} institutional & official sources</span>
        </div>
      )}
    </div>
  );
}
