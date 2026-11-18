"use client";

import React from "react";
import { ExternalLink } from "lucide-react";

export interface CampusLifeViewProps {
  campusData: any;
  collegeName?: string;
}

const cleanVal = (val: any): string => {
  if (val === null || val === undefined) return "-";
  const s = String(val).trim();
  if (!s || s.toLowerCase() === "null" || s.toLowerCase() === "undefined" || s === '""') return "-";
  return s;
};

export default function CampusLifeView({ campusData, collegeName }: CampusLifeViewProps) {
  const c = campusData?.campus || campusData || {};
  const overview = c.campus_overview || {};
  const metrics = c.key_metrics || {};
  const labs = Array.isArray(c.academic_and_labs) ? c.academic_and_labs : [];
  const library = c.digital_library || {};
  const accommodation = c.hostels_and_accommodation || {};
  const sports = Array.isArray(c.sports_and_fitness) ? c.sports_and_fitness : [];
  const transit = c.transport_and_connectivity || {};
  const healthAndGreen = c.health_and_sustainability || {};
  const dataSources = Array.isArray(c.data_sources) ? c.data_sources : [];

  // Support infrastructure_accommodations structure (e.g. PSG and other Indian institutions)
  const rawFacilities: any[] = Array.isArray(c.facilities)
    ? c.facilities
    : Array.isArray(c.infrastructure_accommodations?.facilities)
    ? c.infrastructure_accommodations.facilities
    : [];

  const hasFacilitiesList = rawFacilities.length > 0;

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: "28px" }} className="w-full">
      {/* 1. Campus Infrastructure & Estate (Quick Facts Style Table) */}
      <section className="content-section">
        <h2 className="section-title">Campus Infrastructure & Estate</h2>
        {overview.facilities_summary && cleanVal(overview.facilities_summary) !== "-" && (
          <p className="about-text" style={{ marginBottom: "16px" }}>
            {overview.facilities_summary}
          </p>
        )}
        <table className="data-table">
          <thead>
            <tr>
              <th style={{ width: "35%" }}>Detail</th>
              <th>Value</th>
            </tr>
          </thead>
          <tbody>
            <tr>
              <td>Campus Area</td>
              <td>{cleanVal(metrics.total_area || overview.campus_area || c.campus_area)}</td>
            </tr>
            <tr>
              <td>Campus Type / Setting</td>
              <td>{cleanVal(overview.campus_type || overview.setting || c.campus_type)}</td>
            </tr>
            <tr>
              <td>Specialized Research Labs</td>
              <td>
                {cleanVal(metrics.specialized_labs || (labs.length > 0 ? `${labs.length}+ Facilities` : null))}
              </td>
            </tr>
            <tr>
              <td>Residential Living Capacity</td>
              <td>
                {cleanVal(
                  accommodation.total_capacity
                    ? `${Number(accommodation.total_capacity).toLocaleString()} Beds`
                    : metrics.residential_beds
                )}
              </td>
            </tr>
            <tr>
              <td>Library Volumes</td>
              <td>
                {cleanVal(
                  library.print_volumes
                    ? `${Number(library.print_volumes).toLocaleString()} Volumes`
                    : metrics.library_volumes
                )}
              </td>
            </tr>
            <tr>
              <td>Transit / Bus Network</td>
              <td>{cleanVal(transit.fleet_count)}</td>
            </tr>
            {overview.location && cleanVal(overview.location) !== "-" && (
              <tr>
                <td>Primary Campus Location</td>
                <td>{cleanVal(overview.location)}</td>
              </tr>
            )}
          </tbody>
        </table>
      </section>

      {/* 2. Verified Campus Facilities List (if available from infrastructure_accommodations) */}
      {hasFacilitiesList && (
        <section className="content-section">
          <h2 className="section-title">Verified Campus Facilities & Buildings</h2>
          <p className="about-text" style={{ marginBottom: "16px" }}>
            Official documented infrastructure facilities recorded for {collegeName || "the institution"}.
          </p>
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: "25%" }}>Facility Name</th>
                <th style={{ width: "18%" }}>Category</th>
                <th style={{ width: "22%" }}>Operating Hours / Location</th>
                <th>Details & Services</th>
              </tr>
            </thead>
            <tbody>
              {rawFacilities.map((fac: any, idx: number) => {
                const details = [
                  fac.description && cleanVal(fac.description) !== "-" ? fac.description : null,
                  fac.services && Array.isArray(fac.services) ? `Services: ${fac.services.join(", ")}` : null,
                  fac.equipment && Array.isArray(fac.equipment) ? `Equipment: ${fac.equipment.join(", ")}` : null
                ].filter(Boolean).join(" — ");

                const locHours = [
                  fac.opening_hours && cleanVal(fac.opening_hours) !== "-" ? fac.opening_hours : null,
                  fac.campus_location && fac.campus_location !== "Not specified" && cleanVal(fac.campus_location) !== "-" ? `Loc: ${fac.campus_location}` : null
                ].filter(Boolean).join(" | ");

                return (
                  <tr key={fac.facility_id || idx}>
                    <td>
                      {fac.source_url ? (
                        <a href={fac.source_url} target="_blank" rel="noopener noreferrer">
                          {fac.name || "Facility"}
                        </a>
                      ) : (
                        fac.name || "Facility"
                      )}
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
                        {fac.category || "GENERAL"}
                      </span>
                    </td>
                    <td>{cleanVal(locHours)}</td>
                    <td>{cleanVal(details)}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </section>
      )}

      {/* 3. Hostels & Residential Community */}
      {(accommodation.blocks?.length > 0 || accommodation.dining_mess || accommodation.total_capacity) && (
        <section className="content-section">
          <h2 className="section-title">Hostels & Residential Living</h2>
          {accommodation.dining_mess?.type && cleanVal(accommodation.dining_mess.type) !== "-" && (
            <p className="about-text" style={{ marginBottom: "16px" }}>
              {accommodation.dining_mess.type}
            </p>
          )}
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: "35%" }}>Residential Hall / Feature</th>
                <th style={{ width: "25%" }}>Room Configuration</th>
                <th style={{ width: "20%" }}>Fee Range / Year</th>
                <th>Amenities & Provisions</th>
              </tr>
            </thead>
            <tbody>
              {accommodation.blocks?.length > 0 ? (
                accommodation.blocks.map((b: any, idx: number) => (
                  <tr key={idx}>
                    <td>{cleanVal(b.name || `Hostel Block ${idx + 1}`)}</td>
                    <td>{cleanVal(Array.isArray(b.room_types) ? b.room_types.join(", ") : b.room_types)}</td>
                    <td>{cleanVal(b.fee_range_per_year)}</td>
                    <td>{cleanVal(Array.isArray(b.amenities) ? b.amenities.join(", ") : b.amenities)}</td>
                  </tr>
                ))
              ) : (
                <>
                  <tr>
                    <td>Total Residential Capacity</td>
                    <td colSpan={3}>
                      {cleanVal(
                        accommodation.total_capacity
                          ? `${Number(accommodation.total_capacity).toLocaleString()} Beds`
                          : null
                      )}
                    </td>
                  </tr>
                  <tr>
                    <td>Dining & Mess Facilities</td>
                    <td colSpan={3}>{cleanVal(accommodation.dining_mess?.type)}</td>
                  </tr>
                  <tr>
                    <td>Security & Supervision</td>
                    <td colSpan={3}>{cleanVal(accommodation.security || "24/7 Security and Residential Supervision")}</td>
                  </tr>
                </>
              )}
            </tbody>
          </table>
        </section>
      )}

      {/* 4. Academic Laboratories & Research Infrastructure */}
      {labs.length > 0 && (
        <section className="content-section">
          <h2 className="section-title">Academic Labs & Specialized Research Centers</h2>
          <p className="about-text" style={{ marginBottom: "16px" }}>
            State-of-the-art laboratory and experimental learning facilities supporting accredited degree curricula and applied research.
          </p>
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: "30%" }}>Laboratory / Facility</th>
                <th style={{ width: "22%" }}>Department</th>
                <th>Key Equipment & Focus Area</th>
                <th style={{ width: "20%" }}>Industry Partner / Capacity</th>
              </tr>
            </thead>
            <tbody>
              {labs.map((lab: any, idx: number) => (
                <tr key={idx}>
                  <td>{cleanVal(lab.name)}</td>
                  <td>{cleanVal(lab.department)}</td>
                  <td>
                    {cleanVal(
                      lab.equipment && lab.equipment.length > 0
                        ? lab.equipment.join(", ")
                        : lab.focus_area
                    )}
                  </td>
                  <td>
                    {cleanVal(
                      [
                        lab.industry_partner ? `Partner: ${lab.industry_partner}` : null,
                        lab.capacity ? `Capacity: ${lab.capacity}` : null
                      ].filter(Boolean).join(" | ")
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      {/* 5. Central Digital Library & Learning Commons */}
      {(library.print_volumes || library.timings || library.e_journals_subscriptions?.length > 0) && (
        <section className="content-section">
          <h2 className="section-title">Central Digital Library & Study Commons</h2>
          <p className="about-text" style={{ marginBottom: "16px" }}>
            Comprehensive knowledge repository offering print collections, silent study zones, e-journal access, and research databases.
          </p>
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: "35%" }}>Library Resource / Service</th>
                <th>Details & Provisions</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td>Print Collection Volumes</td>
                <td>
                  {cleanVal(
                    library.print_volumes
                      ? `${Number(library.print_volumes).toLocaleString()} Volumes`
                      : null
                  )}
                </td>
              </tr>
              <tr>
                <td>Seating & Reading Capacity</td>
                <td>{cleanVal(library.seating_capacity ? `${library.seating_capacity} Seats` : null)}</td>
              </tr>
              <tr>
                <td>Operational Timings</td>
                <td>{cleanVal(library.timings)}</td>
              </tr>
              <tr>
                <td>Subscribed E-Journals & Databases</td>
                <td>
                  {cleanVal(
                    library.e_journals_subscriptions && library.e_journals_subscriptions.length > 0
                      ? library.e_journals_subscriptions.join(", ")
                      : null
                  )}
                </td>
              </tr>
            </tbody>
          </table>
        </section>
      )}

      {/* 6. Sports, Athletics & Fitness Infrastructure */}
      {sports.length > 0 && (
        <section className="content-section">
          <h2 className="section-title">Sports Arenas & Recreational Infrastructure</h2>
          <p className="about-text" style={{ marginBottom: "16px" }}>
            Dedicated athletic complexes supporting competitive collegiate sports, physical conditioning, and recreational activities.
          </p>
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: "30%" }}>Facility / Arena</th>
                <th style={{ width: "20%" }}>Category</th>
                <th style={{ width: "25%" }}>Court / Pitch Specifications</th>
                <th>Amenities & Features</th>
              </tr>
            </thead>
            <tbody>
              {sports.map((sp: any, idx: number) => (
                <tr key={idx}>
                  <td>{cleanVal(sp.facility)}</td>
                  <td>{cleanVal(sp.type)}</td>
                  <td>{cleanVal(sp.specifications)}</td>
                  <td>{cleanVal(Array.isArray(sp.amenities) ? sp.amenities.join(", ") : sp.amenities)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      {/* 7. Transit & Green Campus Sustainability */}
      {(transit.fleet_count || transit.coverage || healthAndGreen.medical_center || healthAndGreen.green_initiatives?.length > 0) && (
        <section className="content-section">
          <h2 className="section-title">Transit Network & Green Campus Sustainability</h2>
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: "35%" }}>Initiative / Network</th>
                <th>Specification & Operational Details</th>
              </tr>
            </thead>
            <tbody>
              {transit.fleet_count && cleanVal(transit.fleet_count) !== "-" && (
                <tr>
                  <td>Transit Bus Fleet</td>
                  <td>{cleanVal(transit.fleet_count)}</td>
                </tr>
              )}
              {transit.coverage && cleanVal(transit.coverage) !== "-" && (
                <tr>
                  <td>Transit Route Coverage</td>
                  <td>{cleanVal(transit.coverage)}</td>
                </tr>
              )}
              {transit.nearest_transit && transit.nearest_transit.length > 0 && (
                <tr>
                  <td>Nearest Transit Hubs</td>
                  <td>
                    {cleanVal(
                      transit.nearest_transit.map((nt: any) => `${nt.hub} (${nt.distance})`).join(", ")
                    )}
                  </td>
                </tr>
              )}
              {healthAndGreen.medical_center && cleanVal(healthAndGreen.medical_center) !== "-" && (
                <tr>
                  <td>Campus Health & Medical Clinic</td>
                  <td>{cleanVal(healthAndGreen.medical_center)}</td>
                </tr>
              )}
              {healthAndGreen.green_initiatives && healthAndGreen.green_initiatives.length > 0 && (
                <tr>
                  <td>Environmental Sustainability</td>
                  <td>
                    {cleanVal(
                      healthAndGreen.green_initiatives.map((gi: any) => `${gi.title}: ${gi.metric}`).join("; ")
                    )}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </section>
      )}

      {/* 8. Verified Sources Disclosures */}
      {dataSources.length > 0 && (
        <section className="content-section">
          <h2 className="section-title">Verified Facilities Disclosures</h2>
          <table className="data-table">
            <thead>
              <tr>
                <th style={{ width: "40%" }}>Source Document / Organization</th>
                <th>Official Verification Link</th>
              </tr>
            </thead>
            <tbody>
              {dataSources.map((src: any, idx: number) => (
                <tr key={idx}>
                  <td>{cleanVal(src.title || "Official Institutional Facilities Disclosure")}</td>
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
