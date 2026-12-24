'use client';

import dynamic from 'next/dynamic';
import {
  GraduationCap, Users, Building2, Globe, Trophy, BookOpen,
  Microscope, Map, Phone, Mail, MapPin, ExternalLink, Calendar,
  TrendingUp, School,
} from 'lucide-react';
import { CollegeData, formatValue, isRealRank, isRealValue } from '../types';
import { smartHeadline } from '../components/ranking-utils';
import { dsOverview, dsDemographics } from '../deepseek-types';
import { useInView } from '../hooks';

const EnrollmentAreaChart = dynamic(() => import('../charts/EnrollmentAreaChart'), { ssr: false });
const GenderDonutChart = dynamic(() => import('../charts/GenderDonutChart'), { ssr: false });
const RankingComparisonChart = dynamic(() => import('../charts/RankingComparisonChart'), { ssr: false });

interface Props {
  college: CollegeData;
}

function SectionTitle({ icon, children }: { icon: React.ReactNode; children: React.ReactNode }) {
  return (
    <h2 className="section-title">
      <span className="section-icon">{icon}</span>
      {children}
    </h2>
  );
}

function KVRow({ label, value }: { label: string; value: React.ReactNode }) {
  return (
    <tr>
      <td className="kv-label">{label}</td>
      <td className="kv-value">{value}</td>
    </tr>
  );
}

export default function OverviewTab({ college }: Props) {
  const enrollmentView = useInView();
  const genderView = useInView();
  const rankingView = useInView();

  // Try to find normalized student stats
  const sd = college.student_statistics_detail || (college as any).programs_data?.student_statistics_detail;
  const fd = college.faculty_staff_detail;
  const sh = college.student_history;

  //  DeepSeek overview.json + student_statistics.json 
  const dsOv = dsOverview(college);
  const dsDem = dsDemographics(college);
  const dsCounts = dsOv?.course_counts;

  // Use only real data - NO FALLBACK DEFAULTS
  const ugCount = sd?.total_ug_courses ?? dsCounts?.total_ug_courses ?? 0;
  const pgCount = sd?.total_pg_courses ?? dsCounts?.total_pg_courses ?? 0;
  const phdCount = sd?.total_phd_courses ?? dsCounts?.total_phd_courses ?? 0;
  const totalDepts = sd?.total_departments_count ?? dsCounts?.total_departments_count ?? 0;
  const totalFaculty = sd?.total_faculty_count ?? dsOv?.faculty_staff_detail?.total_faculty ?? 0;

  // Gender data - NO hardcoded fallback values
  const maleP = sh?.student_gender_ratio?.male_percent
    ?? dsDem?.gender_ratio?.male_percent
    ?? college.student_gender_ratio?.male_percentage ?? 0;
  const femaleP = sh?.student_gender_ratio?.female_percent
    ?? dsDem?.gender_ratio?.female_percent
    ?? college.student_gender_ratio?.female_percentage ?? 0;
  const hasGenderData = maleP > 0 || femaleP > 0;

  const rk = college.rankings;
  const rankRows = rk ? [
    { label: 'NIRF 2025', value: rk.nirf_2025 },
    { label: 'NIRF 2024', value: rk.nirf_2024 },
    { label: 'QS World', value: rk.qs_world },
    { label: 'QS Asia', value: rk.qs_asia },
    { label: 'THE World', value: rk.the_world },
    { label: 'National Rank', value: rk.national_rank },
    { label: 'State Rank', value: rk.state_rank },
  ].filter((r) => r.value !== null && r.value !== undefined && isRealRank(r.value)) : [];

  // DeepSeek student_statistics.json -> 3-year demographics series
  const dsEnrollmentData = (dsDem?.demographics_history_3yr ?? []).map((row) => ({
    year: row.year ?? '',
    total_enrolled: row.total_students ?? 0,
    ug: row.undergraduate_students ?? 0,
    pg: row.postgraduate_students ?? 0,
    phd: row.phd_researchers ?? 0,
  }));
  const enrollmentData = sh?.student_count_comparison_last_3_years?.length
    ? sh.student_count_comparison_last_3_years
    : dsEnrollmentData;

  // Extract 3-year ranking comparison data from raw college object
  const extractRankingData = () => {
    const rankings = (college as any).ranking_history || (college as any).current_rankings || (college as any).historical_rankings || [];
    if (!Array.isArray(rankings) || rankings.length === 0) return { list: [], category: 'Overall' };
    
    const categories = rankings.map((r: any) => r.ranking_category);
    const primaryCat = categories.includes('Medical') ? 'Medical' :
                       categories.includes('Dental') ? 'Dental' :
                       categories.includes('Pharmacy') ? 'Pharmacy' :
                       categories.includes('Engineering') ? 'Engineering' :
                       categories.includes('University') ? 'University' :
                       categories[0] || 'Overall';

    const parseRank = (r: any): number => {
      if (typeof r.rank === 'number') return r.rank;
      if (typeof r.rank === 'string' && !isNaN(Number(r.rank))) return Number(r.rank);
      if (r.rank_band) {
        const parts = String(r.rank_band).split('-');
        if (parts.length === 2) {
          const start = parseInt(parts[0]);
          const end = parseInt(parts[1]);
          if (!isNaN(start) && !isNaN(end)) return Math.round((start + end) / 2);
        }
        const val = parseInt(r.rank_band);
        if (!isNaN(val)) return val;
      }
      return 0;
    };

    const filteredRankings = rankings
      .filter((r: any) => r.ranking_body === 'NIRF' && r.ranking_category === primaryCat)
      .map((r: any) => ({ year: r.year, rank: parseRank(r) }))
      .filter(x => x.rank > 0)
      .sort((a: any, b: any) => a.year - b.year)
      .slice(-3); // Get last 3 years
    
    return { list: filteredRankings, category: primaryCat };
  };

  const { list: rankingComparisonData, category: primaryRankingCategory } = extractRankingData();

  return (
    <div className="tab-content">

      {/* About */}
      <section className="content-section">
        <SectionTitle icon={<School size={20} />}>About {college.college_name}</SectionTitle>
        <div className="about-card">
          <p>{college.about || college.summary}</p>
        </div>
      </section>

      {/* Quick Facts */}
      {(college.established || college.institution_type || college.campus_area || college.website ||
        (college.accreditations?.length ?? 0) > 0 || (college.affiliations?.length ?? 0) > 0 || college.recognition) && (
        <section className="content-section">
          <SectionTitle icon={<Building2 size={20} />}>Quick Facts</SectionTitle>
          <table className="data-table">
            <thead><tr><th>Detail</th><th>Value</th></tr></thead>
            <tbody>
              {college.established && <KVRow label="Established" value={college.established} />}
              {college.institution_type && <KVRow label="Institution Type" value={college.institution_type} />}
              {totalDepts > 0 && <KVRow label="Departments" value={totalDepts} />}
              {totalFaculty > 0 && <KVRow label="Total Faculty" value={totalFaculty} />}
              {(ugCount + pgCount + phdCount) > 0 && <KVRow label="Total Courses" value={ugCount + pgCount + phdCount} />}
              {college.campus_area && <KVRow label="Campus Area" value={college.campus_area} />}
              {college.recognition && <KVRow label="Recognition" value={college.recognition} />}
              {(college.accreditations?.length ?? 0) > 0 && (
                <KVRow label="Accreditations" value={college.accreditations!
                  .map((a) => `${a.body}${a.grade ? ` (${a.grade})` : ''}${a.year ? ` — ${a.year}` : ''}`)
                  .join(', ')} />
              )}
              {(college.affiliations?.length ?? 0) > 0 && (
                <KVRow label="Affiliations" value={college.affiliations!.join(', ')} />
              )}
              {college.website && (
                <KVRow label="Website" value={
                  <a href={college.website.startsWith('http') ? college.website : `https://${college.website}`}
                    target="_blank" rel="noopener noreferrer" className="table-link">
                    <ExternalLink size={13} style={{ marginRight: 4, verticalAlign: 'middle' }} />
                    {college.website}
                  </a>
                } />
              )}
            </tbody>
          </table>
        </section>
      )}

      {/* Student Statistics */}
      <section className="content-section">
        <SectionTitle icon={<Users size={20} />}>Student Statistics</SectionTitle>
        {(sd && (sd.total_enrollment > 0 || sd.ug_students > 0)) || (ugCount > 0) ? (
          <div className="kpi-strip">
            {sd?.total_enrollment ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{sd.total_enrollment.toLocaleString()}</span><span className="kpi-mini-label">Total Enrolled</span></div>
            ) : null}
            {sd?.ug_students ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{sd.ug_students.toLocaleString()}</span><span className="kpi-mini-label">UG Students</span></div>
            ) : null}
            {sd?.pg_students ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{sd.pg_students.toLocaleString()}</span><span className="kpi-mini-label">PG Students</span></div>
            ) : null}
            {sd?.phd_students ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{sd.phd_students.toLocaleString()}</span><span className="kpi-mini-label">PhD Students</span></div>
            ) : null}
            {sd?.annual_intake ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{sd.annual_intake.toLocaleString()}</span><span className="kpi-mini-label">Annual Intake</span></div>
            ) : null}
            {ugCount > 0 ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{ugCount}</span><span className="kpi-mini-label">UG Courses</span></div>
            ) : null}
            {pgCount > 0 ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{pgCount}</span><span className="kpi-mini-label">PG Courses</span></div>
            ) : null}
            {phdCount > 0 ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{phdCount}</span><span className="kpi-mini-label">PhD Courses</span></div>
            ) : null}
            {totalFaculty > 0 ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{totalFaculty.toLocaleString()}</span><span className="kpi-mini-label">Total Faculty</span></div>
            ) : null}
            {totalDepts > 0 ? (
              <div className="kpi-mini"><span className="kpi-mini-val">{totalDepts}</span><span className="kpi-mini-label">Departments</span></div>
            ) : null}
          </div>
        ) : (college.student_statistics && college.student_statistics.length > 0 ? (
          <div className="stats-grid">
            {college.student_statistics.map((s, i) => (
              <div className="stat-box" key={i}>
                <span className="stat-box-value">{formatValue(s.value)}</span>
                <span className="stat-box-label">{s.category}</span>
              </div>
            ))}
          </div>
        ) : <p className="no-data">No student statistics available</p>)}
      </section>

      {/* Visual Analytics: enrollment area chart + gender donut + ranking comparison */}

        <section className="content-section">
          <SectionTitle icon={<TrendingUp size={20} />}>Visual Analytics</SectionTitle>
          <div className="analytics-grid">
            {enrollmentData.length > 0 && (
              <div ref={enrollmentView.ref} className="chart-card">
                <div className="chart-card-header">
                  <TrendingUp size={16} />
                  <span>Enrollment Trends (3 Years)</span>
                </div>
                <EnrollmentAreaChart data={enrollmentData} animate={enrollmentView.inView} />
              </div>
            )}
            {hasGenderData && (
              <div ref={genderView.ref} className="chart-card">
                <div className="chart-card-header">
                  <Users size={16} />
                  <span>Gender Distribution</span>
                </div>
                <GenderDonutChart male={maleP} female={femaleP} animate={genderView.inView} />
                <div className="chart-legend">
                  <span className="legend-item"><span className="dot male" />{maleP}% Male</span>
                  <span className="legend-item"><span className="dot female" />{femaleP}% Female</span>
                </div>
              </div>
            )}
            {rankingComparisonData.length > 0 && (
              <div ref={rankingView.ref} className="chart-card">
                <div className="chart-card-header">
                  <Trophy size={16} />
                  <span>NIRF {primaryRankingCategory} Rankings (3 Years)</span>
                </div>
                <RankingComparisonChart data={rankingComparisonData} animate={rankingView.inView} title={`NIRF ${primaryRankingCategory} Rankings`} />
              </div>
            )}
          </div>
        </section>

      {/* Rankings */}
      {rankRows.length > 0 && (
        <section className="content-section">
          <SectionTitle icon={<Trophy size={20} />}>Rankings</SectionTitle>
          <div className="rankings-cards">
            {rankRows.map((r) => {
              const smart = smartHeadline(r.value);
              const full = formatValue(r.value);
              return (
                <div className="ranking-badge" key={r.label} title={full}>
                  <span className="ranking-badge-value">{smart?.main ?? full}</span>
                  <span className="ranking-badge-label">{r.label}</span>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {/* Faculty & Staff */}
      {(fd && (fd.total_faculty > 0 || fd.student_faculty_ratio > 0)) || (totalFaculty > 0) ? (
        <section className="content-section">
          <SectionTitle icon={<GraduationCap size={20} />}>Faculty &amp; Staff</SectionTitle>
          <div className="kpi-strip">
            {(fd?.total_faculty || totalFaculty) ? <div className="kpi-mini"><span className="kpi-mini-val">{(fd?.total_faculty || totalFaculty).toLocaleString()}</span><span className="kpi-mini-label">Total Faculty</span></div> : null}
            {fd?.student_faculty_ratio ? <div className="kpi-mini"><span className="kpi-mini-val">{fd.student_faculty_ratio}:1</span><span className="kpi-mini-label">Student : Faculty</span></div> : null}
            {fd?.phd_faculty_percent ? <div className="kpi-mini"><span className="kpi-mini-val">{fd.phd_faculty_percent}%</span><span className="kpi-mini-label">PhD Faculty</span></div> : null}
          </div>
        </section>
      ) : null}

      {/* International Students */}
      {sh?.international_students?.total_count && (
        <section className="content-section">
          <SectionTitle icon={<Globe size={20} />}>International Students</SectionTitle>
          <div className="intl-card">
            <div className="intl-stat">
              <span className="intl-val">{sh.international_students.total_count.toLocaleString()}</span>
              <span className="intl-lbl">Total International Students</span>
            </div>
            {sh.international_students.international_percent > 0 && (
              <div className="intl-stat">
                <span className="intl-val">{sh.international_students.international_percent}%</span>
                <span className="intl-lbl">of Total Enrollment</span>
              </div>
            )}
            {(sh.international_students.countries_represented?.length ?? 0) > 0 && (
              <div className="intl-countries">
                <span className="intl-lbl" style={{ marginBottom: 8, display: 'block' }}>Top Countries</span>
                <div className="tag-row">
                  {sh.international_students.countries_represented.map((c) => (
                    <span className="tag-chip" key={c}><Globe size={11} />{c}</span>
                  ))}
                </div>
              </div>
            )}
          </div>
        </section>
      )}

      {/* Infrastructure */}
      {(college.infrastructure?.length ?? 0) > 0 && (
        <section className="content-section">
          <SectionTitle icon={<Building2 size={20} />}>Infrastructure</SectionTitle>
          <div className="infra-grid">
            {college.infrastructure!.map((item, i) => (
              <div className="infra-card" key={i}>
                <div className="infra-card-title"><Map size={14} />{item.facility}</div>
                <p className="infra-card-desc">{item.details}</p>
              </div>
            ))}
          </div>
        </section>
      )}

      {/* Campus Facilities */}
      {(college.hostel_details?.available || college.library_details?.total_books || college.transport_details?.buses) && (
        <section className="content-section">
          <SectionTitle icon={<Building2 size={20} />}>Campus Facilities</SectionTitle>
          <div className="facilities-grid">
            {college.hostel_details?.available && (
              <div className="facility-card">
                <h4 className="facility-card-title"><Building2 size={15} />Hostel</h4>
                <table className="data-table compact">
                  <tbody>
                    {college.hostel_details.type && <KVRow label="Type" value={college.hostel_details.type} />}
                    {college.hostel_details.boys_capacity && <KVRow label="Boys Capacity" value={formatValue(college.hostel_details.boys_capacity)} />}
                    {college.hostel_details.girls_capacity && <KVRow label="Girls Capacity" value={formatValue(college.hostel_details.girls_capacity)} />}
                    {college.hostel_details.total_capacity && <KVRow label="Total Capacity" value={formatValue(college.hostel_details.total_capacity)} />}
                  </tbody>
                </table>
              </div>
            )}
            {college.library_details?.total_books && (
              <div className="facility-card">
                <h4 className="facility-card-title"><BookOpen size={15} />Library</h4>
                <table className="data-table compact">
                  <tbody>
                    {college.library_details.total_books && <KVRow label="Total Books" value={college.library_details.total_books} />}
                    {college.library_details.journals && <KVRow label="Journals" value={college.library_details.journals} />}
                    {college.library_details.e_resources && <KVRow label="E-Resources" value={college.library_details.e_resources} />}
                    {college.library_details.area_sqft && <KVRow label="Area" value={`${college.library_details.area_sqft} sq ft`} />}
                  </tbody>
                </table>
              </div>
            )}
            {college.transport_details?.buses && (
              <div className="facility-card">
                <h4 className="facility-card-title"><Map size={15} />Transport</h4>
                <table className="data-table compact">
                  <tbody>
                    {college.transport_details.buses && <KVRow label="Buses" value={college.transport_details.buses} />}
                    {college.transport_details.routes && <KVRow label="Routes" value={college.transport_details.routes} />}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        </section>
      )}

      {/* Contact Info */}
      {college.contact_info && (isRealValue(college.contact_info.phone) || isRealValue(college.contact_info.email) || isRealValue(college.contact_info.address)) && (
        <section className="content-section">
          <SectionTitle icon={<Phone size={20} />}>Contact Information</SectionTitle>
          <div className="contact-card">
            {isRealValue(college.contact_info.phone) && (
              <div className="contact-row"><Phone size={16} /><span>{college.contact_info.phone}</span></div>
            )}
            {isRealValue(college.contact_info.email) && (
              <div className="contact-row"><Mail size={16} /><a href={`mailto:${college.contact_info.email}`}>{college.contact_info.email}</a></div>
            )}
            {isRealValue(college.contact_info.address) && (
              <div className="contact-row"><MapPin size={16} /><span>{college.contact_info.address}</span></div>
            )}
          </div>
        </section>
      )}

      {/* Legacy additional_details fallback */}
      {(!college.rankings || !Object.values(college.rankings).some((v) => v)) && (college.additional_details?.length > 0) && (
        <section className="content-section">
          <SectionTitle icon={<Microscope size={20} />}>Additional Details</SectionTitle>
          <div className="details-grid">
            {college.additional_details.map((d, i) => (
              <div className="detail-card" key={i}>
                <span className="detail-label">{d.category}</span>
                <span className="detail-value">{formatValue(d.value)}</span>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
