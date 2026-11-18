/* eslint-disable @typescript-eslint/no-explicit-any */
'use client';

import React, { useMemo } from 'react';
import { CopilotKit, useCopilotReadable, useCopilotAction } from '@copilotkit/react-core';
import { CopilotPopup } from '@copilotkit/react-ui';
import '@copilotkit/react-ui/styles.css';
import '../copilot-theme.css';
import GenerativeUIContainer, { GenerativeUIProps } from './generative/GenerativeUIContainer';
import { formatCurrency, formatPackage } from '../types';

interface CollegeCopilotRuntimeProps {
  collegeData: any;
  files?: Record<string, any>;
  onAddGenerativeView?: (view: GenerativeUIProps) => void;
}

const MISSING_VALUE = /^(n\/?a|na|null|none|undefined|-1(\.0)?|-|not\s+(specified|available|provided).*)$/i;

function isReal(v: any): boolean {
  if (v === null || v === undefined) return false;
  if (typeof v === 'number') return isFinite(v) && v !== 0;
  if (typeof v === 'boolean') return false;
  const s = String(v).trim();
  return s !== '' && !MISSING_VALUE.test(s);
}

function pickText(...vals: any[]): string {
  for (const v of vals) {
    if (isReal(v)) return String(v).trim();
  }
  return '';
}

function pickNumber(...vals: any[]): number {
  for (const v of vals) {
    if (v === null || v === undefined) continue;
    const n = parseFloat(String(v).replace(/[^0-9.]/g, ''));
    if (isFinite(n) && n > 0) return n;
  }
  return 0;
}

function listOf(v: any, keys: string[] = []): any[] {
  if (Array.isArray(v)) return v;
  if (v && typeof v === 'object') {
    const candidates = [...keys, 'courses', 'data', 'items', 'list', 'departments', 'facilities', 'scholarships', 'admissions', 'records'];
    for (const k of candidates) {
      if (Array.isArray(v[k])) return v[k];
    }
    return Object.values(v).filter((x) => x && typeof x === 'object' && !Array.isArray(x));
  }
  return [];
}

function courseName(c: any): string {
  return pickText(c?.course_name, c?.canonical_name, c?.title, c?.name, c?.department_name, c?.program_stream);
}

function courseLevel(c: any): string {
  const level = pickText(c?.degree_level, c?.level, c?.program_level);
  if (level) return level;
  const name = courseName(c);
  if (/^ph\.?\s?d|doctor/i.test(name)) return 'PhD';
  if (/^(m\.|master|mba|pgdm)/i.test(name)) return 'PG';
  if (/^(b\.|bachelor)/i.test(name)) return 'UG';
  return '';
}

function compact<T extends Record<string, any>>(obj: T): T {
  const out: Record<string, any> = {};
  Object.entries(obj).forEach(([key, value]) => {
    if (value === null || value === undefined) return;
    if (typeof value === 'string' && !value.trim()) return;
    if (typeof value === 'number' && !value) return;
    if (Array.isArray(value) && value.length === 0) return;
    if (typeof value === 'object' && !Array.isArray(value) && Object.keys(value).length === 0) return;
    out[key] = value;
  });
  return out as T;
}

function recruiterName(r: any): string {
  return typeof r === 'string' ? r.trim() : pickText(r?.company, r?.name, r?.recruiter);
}

function uniqueNames(values: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  values.forEach((v) => {
    const key = v.trim().toLowerCase();
    if (!key || seen.has(key)) return;
    seen.add(key);
    out.push(v.trim());
  });
  return out;
}

function CopilotInnerBridge({
  collegeData,
  files,
  onAddGenerativeView,
}: {
  collegeData: any;
  files?: Record<string, any>;
  onAddGenerativeView?: (view: GenerativeUIProps) => void;
}) {
  // Construct factual summary from real data (no hallucinations)
  const factualContext = useMemo(() => {
    const fileSet = files || {};
    const about = fileSet['about.json'] || {};
    const placementFile = fileSet['placements.json'] || {};
    const statsFile = fileSet['student_stats.json'] || {};
    const shiksha = fileSet['shiksha_profile.json'] || {};
    const collegedunia = fileSet['collegedunia.json'] || {};
    const qsFile = fileSet['qs.json'] || {};
    const theFile = fileSet['the.json'] || {};
    const coursesList = listOf(fileSet['courses.json']);
    const departmentsList = listOf(fileSet['departments.json'], ['departments']);
    const infraList = listOf(fileSet['infrastructure_accommodations.json'], ['facilities']);
    const scholarshipItems = listOf(fileSet['scholarships.json'], ['scholarships']);

    const data: any = collegeData || {};
    const placementStats = placementFile.placement_statistics || {};
    const officialStats = statsFile.official_statistics || {};
    const c360Stats = statsFile.careers360?.stats || {};
    const qsStats = statsFile.qs?.stats || {};
    const theStats = theFile.key_statistics || {};
    const statsDetail = data.student_statistics_detail || {};
    const placementDetail = data.placements_detail || data.placements || {};
    const feeDetail = data.fees_detail || data.fees || {};
    const facultyDetail = data.faculty_staff_detail || {};
    const shikshaPlacements = shiksha.placements || {};
    const cdPlacements = collegedunia.placements || {};

    const country = pickText(data.country, about.country, statsFile.country);
    const packageCurrency = pickText(placementDetail.package_currency, feeDetail.UG?.currency);
    const hasPackageFigures =
      pickNumber(placementDetail.highest_package, placementDetail.average_package, placementDetail.median_package) > 0;

    const femaleToMaleRatio = pickText(theStats.female_to_male_ratio);
    const genderRatio = femaleToMaleRatio || pickText(theStats.male_to_female_ratio, statsFile.gender_ratio);
    let malePercent = pickNumber(statsDetail.male_percent, c360Stats.male_percent);
    let femalePercent = pickNumber(statsDetail.female_percent, c360Stats.female_percent);
    if (!malePercent && !femalePercent && genderRatio) {
      const parts = genderRatio.match(/\d+(?:\.\d+)?/g);
      if (parts && parts.length >= 2) {
        const femaleFirst =
          Boolean(femaleToMaleRatio) || /^\s*\d+(?:\.\d+)?\s*f\b/i.test(genderRatio) || /^female/i.test(genderRatio);
        femalePercent = parseFloat(femaleFirst ? parts[0] : parts[1]);
        malePercent = parseFloat(femaleFirst ? parts[1] : parts[0]);
      }
    }

    const studentStatistics = compact({
      total_enrollment: pickNumber(
        statsDetail.total_enrollment,
        officialStats.total_students,
        statsFile.consensus_total_students,
        qsStats.total_students,
        c360Stats.total_enrolment
      ),
      ug_students: pickNumber(statsDetail.ug_students, officialStats.undergraduate_students),
      pg_students: pickNumber(statsDetail.pg_students, officialStats.postgraduate_students),
      phd_students: pickNumber(statsDetail.phd_students, officialStats.phd_students),
      annual_intake: pickNumber(statsDetail.annual_intake, c360Stats.first_year_intake),
      male_percent: malePercent,
      female_percent: femalePercent,
      international_students: pickNumber(officialStats.international_overseas_students, qsStats.international_students),
    });

    const recruiterNames = uniqueNames([
      ...listOf(placementFile.top_recruiters).map(recruiterName),
      ...listOf(shikshaPlacements.top_recruiters).map(recruiterName),
      ...listOf(cdPlacements.top_recruiters).map(recruiterName),
      ...listOf(data.top_recruiters_list).map(recruiterName),
      ...listOf(data.top_recruiters).map(recruiterName),
    ]).filter(Boolean);

    const comparisonRows = listOf(
      data.placement_comparison_3yr || data.placement_comparison_last_3_years
    )
      .slice(0, 5)
      .map((row: any) =>
        compact({
          year: pickNumber(row?.year),
          average_package: pickNumber(row?.average_package),
          highest_package: pickNumber(row?.highest_package),
          employment_rate_percent: pickNumber(row?.employment_rate_percent),
        })
      )
      .filter((row) => Object.keys(row).length > 0);

    const placementsSummary = compact({
      year: pickNumber(placementDetail.year, shikshaPlacements.batch_year),
      highest_package: pickNumber(placementDetail.highest_package)
        ? formatPackage(pickNumber(placementDetail.highest_package), packageCurrency || 'INR', country)
        : pickText(placementStats.highest_package, placementFile.highest_package, shikshaPlacements.highest_package, cdPlacements.highest_package),
      average_package: pickNumber(placementDetail.average_package)
        ? formatPackage(pickNumber(placementDetail.average_package), packageCurrency || 'INR', country)
        : pickText(placementStats.average_package, placementFile.average_package, shikshaPlacements.average_package, cdPlacements.average_package),
      median_package: pickNumber(placementDetail.median_package)
        ? formatPackage(pickNumber(placementDetail.median_package), packageCurrency || 'INR', country)
        : pickText(placementStats.median_package, shikshaPlacements.median_package, cdPlacements.median_package),
      package_currency: hasPackageFigures ? packageCurrency : '',
      placement_rate_percent: pickNumber(
        placementDetail.placement_rate_percent,
        placementStats.overall_placement_rate,
        placementFile.overall_placement_rate,
        shikshaPlacements.placement_percentage,
        cdPlacements.placement_rate
      ),
      total_students_placed: pickNumber(placementDetail.total_students_placed, placementStats.students_placed, c360Stats.students_placed),
      total_companies_visited: pickNumber(placementDetail.total_companies_visited, placementStats.total_companies_visited, shikshaPlacements.total_recruiters),
      top_recruiters: recruiterNames.slice(0, 20),
      comparison_last_3_years: comparisonRows,
      graduate_outcomes_note: pickText(placementDetail.graduate_outcomes_note),
      placement_highlights: pickText(placementDetail.placement_highlights, data.placement_highlights),
    });

    const feesSummary = compact({
      ug_per_year: pickText(feeDetail.UG?.per_year),
      ug_per_year_display: pickNumber(feeDetail.UG?.per_year)
        ? formatCurrency(pickNumber(feeDetail.UG?.per_year), pickText(feeDetail.UG?.currency, 'INR'), country)
        : '',
      ug_total_course: pickText(feeDetail.UG?.total_course),
      pg_per_year: pickText(feeDetail.PG?.per_year),
      pg_per_year_display: pickNumber(feeDetail.PG?.per_year)
        ? formatCurrency(pickNumber(feeDetail.PG?.per_year), pickText(feeDetail.PG?.currency, 'INR'), country)
        : '',
      phd_per_year: pickText(feeDetail.PhD?.per_year),
      hostel_per_year: pickText(feeDetail.hostel_per_year),
      currency: pickText(feeDetail.UG?.currency),
      pg_currency: pickText(feeDetail.PG?.currency),
      phd_currency: pickText(feeDetail.PhD?.currency),
      ug_yearly_min: pickNumber(feeDetail.ug_yearly_min),
      ug_yearly_max: pickNumber(feeDetail.ug_yearly_max),
      pg_yearly_min: pickNumber(feeDetail.pg_yearly_min),
      pg_yearly_max: pickNumber(feeDetail.pg_yearly_max),
      note: pickText(feeDetail.fees_note, data.fees_note),
    });

    const rankingsSummary = compact({
      nirf_latest: pickText(data.rankings?.nirf_latest),
      nirf_previous: pickText(data.rankings?.nirf_previous),
      qs_world: pickText(data.rankings?.qs_world, qsFile.rank, qsFile.rankings?.qs_world_rank),
      the_world: pickText(data.rankings?.the_world, theFile.the_rankings?.world_rank, theFile.rank),
      national_rank: pickText(data.rankings?.national_rank),
      state_rank: pickText(data.rankings?.state_rank),
      student_rating: pickText(data.rankings?.student_rating, data.overall_rating),
      history: listOf(data.current_rankings_list || data.rankings_history_5yr)
        .slice(0, 10)
        .map((r: any) =>
          compact({
            body: pickText(r?.ranking_body, r?.agency),
            category: pickText(r?.ranking_category, r?.category),
            year: pickNumber(r?.year),
            rank: pickText(r?.rank_band, r?.rank),
          })
        )
        .filter((r) => Object.keys(r).length > 0),
    });

    const uniqueCourses: any[] = [];
    const seenCourseNames = new Set<string>();
    coursesList.forEach((c: any) => {
      const name = courseName(c);
      const key = name.toLowerCase();
      if (!name || seenCourseNames.has(key)) return;
      seenCourseNames.add(key);
      uniqueCourses.push(c);
    });

    const sampleCourses = uniqueCourses
      .slice(0, 15)
      .map((c: any) =>
        compact({
          name: courseName(c),
          level: courseLevel(c),
          duration: pickText(c?.duration, c?.official?.course_duration),
          fee: pickText(c?.tuition_fee?.amount, c?.official?.tuition_fee?.amount, c?.official?.course_fees),
          eligibility: pickText(c?.eligibility, c?.official?.eligibility),
        })
      )
      .filter((c) => Object.keys(c).length > 0);

    const departmentNames = uniqueNames(
      departmentsList.map((d: any) => pickText(d?.department_name, d?.course_name, d?.title, d?.name))
    ).filter(Boolean);

    const facilitiesClean = data.facilities_clean || {};
    const infrastructure = compact({
      campus_area: pickText(data.campus_area, c360Stats.campus_size),
      libraries: listOf(facilitiesClean.libraries).slice(0, 3),
      labs: listOf(facilitiesClean.labs).slice(0, 10),
      sports_facilities: listOf(facilitiesClean.sports_facilities),
      hostels: listOf(facilitiesClean.hostels)
        .slice(0, 5)
        .map((h: any) =>
          compact({ name: pickText(h?.name), type: pickText(h?.type), facilities: listOf(h?.facilities) })
        )
        .filter((h) => Object.keys(h).length > 0),
      dining_options: listOf(facilitiesClean.dining_options),
      transport_details: listOf(facilitiesClean.transport_details),
      other_facilities: uniqueNames(
        infraList.map((f: any) => pickText(f?.name, f?.title, f?.course_name))
      )
        .filter(Boolean)
        .slice(0, 15),
    });

    const scholarshipSummary = (() => {
      const normalized = listOf(data.scholarships_list);
      const source = normalized.length ? normalized : scholarshipItems;
      const items = source
        .slice(0, 8)
        .map((s: any) =>
          compact({
            name: pickText(s?.name, s?.scholarship_name, s?.course_name, s?.title),
            type: pickText(s?.type),
            amount: pickText(s?.amount, s?.award_amount),
            eligibility: pickText(s?.eligibility, s?.description, s?.details, s?.course_description),
          })
        )
        .filter((s) => Object.keys(s).length > 0);
      return compact({ count: source.length, items });
    })();

    const admissionsDetail = data.admissions_detail || null;
    const admissionsSummary = admissionsDetail
      ? compact({
          counselling_code: pickText(admissionsDetail.counselling_code),
          general_requirements: pickText(admissionsDetail.general_requirements),
          entrance_exams: compact({
            undergraduate: listOf(admissionsDetail.standardized_tests?.undergraduate),
            postgraduate: listOf(admissionsDetail.standardized_tests?.postgraduate),
            phd: listOf(admissionsDetail.standardized_tests?.phd),
          }),
          important_dates: listOf(admissionsDetail.important_dates)
            .slice(0, 8)
            .map((d: any) =>
              compact({ event: pickText(d?.event, d?.event_name), date: pickText(d?.date), description: pickText(d?.description) })
            )
            .filter((d) => Object.keys(d).length > 0),
          application_fee_inr: pickNumber(admissionsDetail.application_fee_inr),
          course_wise_eligibility_count: listOf(admissionsDetail.course_wise_eligibility).length,
          official_links: compact({
            official_website: pickText(admissionsDetail.official_links?.official_website),
            admissions_page: pickText(admissionsDetail.official_links?.admissions_page),
          }),
        })
      : {};

    const reviewsSummary = compact({
      overall_rating: pickText(data.overall_rating, c360Stats.student_rating),
      rating_breakdown: compact({
        infrastructure: pickText(data.rating_breakdown?.infrastructure),
        academics: pickText(data.rating_breakdown?.academics),
        placements: pickText(data.rating_breakdown?.placements),
        value_for_money: pickText(data.rating_breakdown?.value_for_money),
        campus_life: pickText(data.rating_breakdown?.campus_life),
      }),
      review_count: listOf(data.reviews).length,
    });

    return compact({
      college_name: pickText(data.college_name, about.university_name, about.institution_name) || 'University',
      short_name: pickText(data.short_name),
      location: pickText(data.location, about.location, shiksha.location, collegedunia.location),
      country,
      established: pickText(data.established, c360Stats.established_year),
      institution_type: pickText(data.institution_type, c360Stats.institution_type),
      website: pickText(data.website, collegedunia.key_facts?.website, shiksha.contact_details?.website),
      overview: pickText(data.about, data.short_summary, about.overview_summary, shiksha.overview_summary),
      accreditations: listOf(data.accreditations)
        .map((a: any) => (typeof a === 'string' ? a : pickText(a?.body)))
        .filter(Boolean),
      affiliations: listOf(data.affiliations).map((a: any) => (typeof a === 'string' ? a : pickText(a?.name))).filter(Boolean),
      faculty: compact({
        total_faculty: pickNumber(facultyDetail.total_faculty, data.faculty_staff, c360Stats.faculty_count, qsStats.faculty_staff),
        phd_faculty_percent: pickNumber(facultyDetail.phd_faculty_percent),
      }),
      student_statistics: studentStatistics,
      placements_summary: placementsSummary,
      fees_summary: feesSummary,
      rankings_summary: rankingsSummary,
      courses_count: coursesList.length,
      sample_courses: sampleCourses,
      departments_count: departmentNames.length,
      sample_departments: departmentNames.slice(0, 10),
      infrastructure,
      scholarships_summary: scholarshipSummary,
      admissions_summary: admissionsSummary,
      reviews_summary: reviewsSummary,
      data_sources: uniqueNames(listOf(data.sources).map((s: any) => pickText(s))).slice(0, 8),
    });
  }, [collegeData, files]);

  // Expose verifiable context to Copilot
  useCopilotReadable({
    description: `Real verified data and statistics for ${factualContext.college_name || 'University'}. Only use these facts. Never invent figures.`,
    value: factualContext,
  });

  // Register Generative UI Action
  useCopilotAction({
    name: 'renderUniversityGenerativeUI',
    description:
      'Dynamically render custom UI components (stat cards, data tables, bar/line/pie charts, or accordions) to visualize university data.',
    parameters: [
      {
        name: 'sectionTitle',
        type: 'string',
        description: 'Title of the dynamic UI view (e.g. "Placement Statistics & Recruiter Highlights")',
        required: true,
      },
      {
        name: 'description',
        type: 'string',
        description: 'Contextual summary explaining the insights presented',
        required: false,
      },
      {
        name: 'componentType',
        type: 'string',
        description:
          "Type of visualization: 'stat_cards' | 'data_table' | 'bar_chart' | 'line_chart' | 'pie_chart' | 'info_accordion'",
        required: true,
      },
      {
        name: 'statCardsData',
        type: 'object[]',
        description: 'Items for stat_cards: [{ label, value, subValue, change, icon, note, highlight }]',
        required: false,
      },
      {
        name: 'tableData',
        type: 'object',
        description: 'Data for table: { columns: [{ header, accessorKey }], rows: [{ ... }] }',
        required: false,
      },
      {
        name: 'chartData',
        type: 'object',
        description: 'Data for bar/line charts: { data: [{ year/category, ... }], xKey, series: [{ key, name, color }], unit }',
        required: false,
      },
      {
        name: 'pieData',
        type: 'object[]',
        description: 'Data for pie charts: [{ name, value, color }]',
        required: false,
      },
      {
        name: 'accordionData',
        type: 'object[]',
        description: 'Data for info accordions: [{ title, subtitle, badge, content, tags: [] }]',
        required: false,
      },
    ],
    render: ({ args, status }) => {
      const {
        sectionTitle,
        description,
        componentType,
        statCardsData,
        tableData,
        chartData,
        pieData,
        accordionData,
      } = args as any;

      if (status === 'inProgress') {
        return (
          <div
            style={{
              padding: '16px',
              borderRadius: '12px',
              background: '#fef1fb',
              border: '1px solid #f9d5f4',
              color: 'var(--primary, #9a3197)',
              fontSize: '13px',
              display: 'flex',
              alignItems: 'center',
              gap: '10px',
            }}
          >
            <div className="spinner" style={{ width: '20px', height: '20px', borderWidth: '2px' }} />
            <span>Analyzing university records and structuring Generative UI...</span>
          </div>
        );
      }

      const viewProps: GenerativeUIProps = {
        sectionTitle: sectionTitle || 'University Analysis',
        description,
        componentType: componentType || 'stat_cards',
        statCardsData,
        tableData,
        chartData,
        pieData,
        accordionData,
      };

      return <GenerativeUIContainer {...viewProps} />;
    },
    handler: async (args) => {
      if (onAddGenerativeView) {
        onAddGenerativeView(args as any);
      }
      return 'Generative UI rendered successfully.';
    },
  });

  return (
    <CopilotPopup
      instructions={`You are the University Intelligence AI assistant for ${factualContext.college_name || 'this institution'}.
SAFETY & ACCURACY RULES:
1. NEVER hallucinate or invent numbers, placement packages, fees, rankings, or dates.
2. Only present factual records provided in your readable context. If data for a requested field is unavailable, state clearly that it is not in the official scraper records.
3. When users ask questions like "Show placement statistics", "Compare fees", "Show department breakdown", "Summarize student diversity", call the action 'renderUniversityGenerativeUI' with the appropriate componentType:
   - For overview metrics & KPIs: use 'stat_cards'
   - For courses, faculties, or multi-field comparisons: use 'data_table'
   - For salary packages or multi-category metrics: use 'bar_chart'
   - For multi-year placement / student trend data: use 'line_chart'
   - For gender ratios or program shares: use 'pie_chart'
   - For infrastructure, hostel policies, or admissions: use 'info_accordion'`}
      labels={{
        title: 'University AI Copilot',
        initial: `👋 Hello! I am your AI University Assistant. I can dynamically generate interactive charts, tables, and metric breakdowns from verified institutional data.\n\nTry asking:
- "Show placement packages and recruiter trends"
- "Generate a table of available courses and fees"
- "Show student statistics and gender ratio"
- "Break down campus facilities and infrastructure"`,
      }}
      clickOutsideToClose={false}
      defaultOpen={false}
    />
  );
}

export default function CollegeCopilotRuntime({
  collegeData,
  files,
  onAddGenerativeView,
}: CollegeCopilotRuntimeProps) {
  return (
    <CopilotKit runtimeUrl="/api/copilotkit">
      <CopilotInnerBridge
        collegeData={collegeData}
        files={files}
        onAddGenerativeView={onAddGenerativeView}
      />
    </CopilotKit>
  );
}
