//  DeepSeek extraction schema types 
//
// These mirror the seven JSON schemas in the repo root (overview.json,
// admissions.json, campus.json, fees.json, scholarships.json,
// student_statistics.json, placements.json) exactly as returned by the
// DeepSeek API. The Go engine stores each payload untouched under
// `college.deepseek.<section>`.

import { getCurrencySymbol } from './types';

export type DeepSeekSection =
  | 'overview'
  | 'admissions'
  | 'campus'
  | 'fees'
  | 'scholarships'
  | 'student_statistics'
  | 'placements';

export type DeepSeekPayload = Record<string, any>;

export type DeepSeekSections = Partial<Record<DeepSeekSection, DeepSeekPayload>>;

//  overview.json 
export interface DeepSeekAccreditation {
  body?: string | null;
  grade?: any;
  year?: any;
}

export interface DeepSeekCourseCounts {
  total_courses?: number | null;
  total_ug_courses?: number | null;
  total_pg_courses?: number | null;
  total_phd_courses?: number | null;
  total_departments_count?: number | null;
}

export interface DeepSeekOverview {
  short_name?: string | null;
  about?: string | null;
  summary?: string | null;
  established?: number | null;
  institution_type?: string | null;
  recognition?: string | null;
  website?: string | null;
  campus_area?: string | null;
  location?: string | null;
  accreditations?: DeepSeekAccreditation[] | null;
  affiliations?: string[] | null;
  course_counts?: DeepSeekCourseCounts | null;
  faculty_staff_detail?: {
    total_faculty?: number | null;
    student_faculty_ratio?: number | null;
    phd_faculty_percent?: number | null;
  } | null;
  contact_info?: { phone?: string | null; email?: string | null; address?: string | null } | null;
  infrastructure?: { facility?: string | null; details?: string | null }[] | null;
  hostel_details?: Record<string, any> | null;
  library_details?: Record<string, any> | null;
  transport_details?: Record<string, any> | null;
  data_sources?: any[] | null;
  key_highlights?: string[] | null;
  vision_mission?: { vision?: string | null; mission?: string | null; motto_or_vision?: string | null } | null;
  executive_leadership?: Record<string, any> | null;
}

export interface DeepSeekOverviewDoc {
  college_name?: string;
  country?: string;
  overview?: DeepSeekOverview;
}

//  admissions.json 
export interface DeepSeekAdmissions {
  application_portal?: string | null;
  counselling_code?: string | null;
  acceptance_rate?: number | null;
  eligibility_criteria?: string | null;
  accepted_exams?: string[] | null;
  english_proficiency?: string | null;
  application_fee?: string | null;
  admission_steps?: { step?: number; title?: string; description?: string }[] | null;
  important_dates?: { event?: string; date_range?: string }[] | null;
  documents_required?: string[] | null;
  data_sources?: any[] | null;
  merit_selection_criteria?: Record<string, any> | null;
}

export interface DeepSeekAdmissionsDoc {
  college_name?: string;
  country?: string;
  admissions?: DeepSeekAdmissions;
}

//  campus.json 
export interface DeepSeekCampusFacility {
  facility_id?: string | null;
  name?: string | null;
  category?: string | null;
  opening_hours?: string | null;
  campus_location?: string | null;
  description?: string | null;
  services?: string[] | null;
  equipment?: string[] | null;
  source_url?: string | null;
}

export interface DeepSeekCampus {
  campus_overview?: Record<string, any> | null;
  key_metrics?: Record<string, any> | null;
  academic_and_labs?: Record<string, any>[] | null;
  digital_library?: Record<string, any> | null;
  hostels_and_accommodation?: Record<string, any> | null;
  sports_and_fitness?: Record<string, any>[] | null;
  transport_and_connectivity?: Record<string, any> | null;
  health_and_sustainability?: Record<string, any> | null;
  data_sources?: any[] | null;
  facilities?: DeepSeekCampusFacility[] | null;
}

export interface DeepSeekCampusDoc {
  college_name?: string;
  country?: string;
  campus?: DeepSeekCampus;
}

//  fees.json 
export interface DeepSeekFeeGroup {
  per_year?: string | null;
  domestic_per_year?: string | null;
  international_per_year?: string | null;
  total_course?: string | null;
  currency?: string | null;
  breakdown?: { category?: string; amount?: string }[] | null;
}

export interface DeepSeekFeesYear {
  year?: number | string | null;
  program_type?: string | null;
  per_year_local?: string | null;
  total_course_local?: string | null;
  hostel_per_year_local?: string | null;
  currency?: string | null;
}

export interface DeepSeekFeesDoc {
  college_name?: string;
  country?: string;
  fees?: {
    UG?: DeepSeekFeeGroup;
    PG?: DeepSeekFeeGroup;
    PhD?: DeepSeekFeeGroup;
    hostel_per_year?: string | null;
    ug_yearly_min?: number | null;
    ug_yearly_max?: number | null;
    pg_yearly_min?: number | null;
    pg_yearly_max?: number | null;
    phd_yearly_min?: number | null;
    phd_yearly_max?: number | null;
  };
  fees_by_year?: DeepSeekFeesYear[] | null;
  fees_note?: string | null;
  data_sources?: any[] | null;
}

//  scholarships.json 
export interface DeepSeekScholarship {
  scholarship_id?: string | null;
  name?: string | null;
  provider?: string | null;
  level?: string | null;
  type?: string | null;
  amount?: string | number | null;
  currency?: string | null;
  coverage?: string | null;
  eligibility?: string | null;
  citizenship_or_nationality?: string | null;
  number_of_awards?: number | null;
  renewal_conditions?: string | null;
  reservation_or_quota?: string | null;
  application_mode?: string | null;
  deadline?: string | null;
  application_url?: string | null;
  contact_email?: string | null;
  source_tier?: string | null;
}

export interface DeepSeekScholarshipsDoc {
  college_name?: string;
  country?: string;
  iso_alpha_2?: string | null;
  items?: DeepSeekScholarship[] | null;
  country_specific?: Record<string, any> | null;
  data_sources?: any[] | null;
  distribution_summary?: Record<string, any> | null;
}

//  student_statistics.json 
export interface DeepSeekGenderRatio {
  male_percent?: number | null;
  female_percent?: number | null;
}

export interface DeepSeekDemographicsYear {
  year?: number | string | null;
  total_students?: number | null;
  undergraduate_students?: number | null;
  postgraduate_students?: number | null;
  phd_researchers?: number | null;
  undergraduate_gender_breakdown?: Record<string, any> | null;
  postgraduate_gender_breakdown?: Record<string, any> | null;
  phd_gender_breakdown?: Record<string, any> | null;
}

export interface DeepSeekStudentDemographics {
  total_students?: number | null;
  undergraduate_students?: number | null;
  postgraduate_students?: number | null;
  phd_researchers?: number | null;
  full_time_students?: number | null;
  part_time_students?: number | null;
  gender_ratio?: DeepSeekGenderRatio | null;
  state_diversity?: {
    in_state?: number | null;
    out_of_state?: number | null;
    international?: number | null;
  } | null;
  demographics_history_3yr?: DeepSeekDemographicsYear[] | null;
  gender_breakdown_by_level?: Record<string, any> | null;
}

export interface DeepSeekStudentStatisticsDoc {
  college_name?: string;
  country?: string;
  student_statistics?: {
    canonical_name?: string | null;
    official_website?: string | null;
    country?: string | null;
    resolution_status?: string | null;
    tab?: string | null;
    data?: { student_demographics?: DeepSeekStudentDemographics } | null;
    data_sources?: any[] | null;
  };
}

//  placements.json 
export interface DeepSeekPlacementYear {
  year?: string | null;
  academic_year?: string | null;
  students_placed?: number | null;
  students_registered?: number | null;
  companies_count?: number | null;
  placement_rate_percent?: number | null;
  average_package?: string | number | null;
  highest_package?: string | number | null;
  median_package?: string | number | null;
  total_offers?: number | null;
  source_url?: string | null;
  mode?: string | null;
}

export interface DeepSeekSectorRow {
  year?: string | null;
  sector?: string | null;
  companies_count?: number | null;
  students_count?: number | null;
  percentage?: number | null;
  key_companies?: string[] | null;
}

export interface DeepSeekBranchRow {
  year?: string | null;
  program?: string | null;
  graduated?: number | null;
  placed?: number | null;
  placement_rate_percent?: number | null;
  minimum_salary?: string | number | null;
  maximum_salary?: string | number | null;
  median_salary?: string | number | null;
}

export interface DeepSeekPlacements {
  latest_year?: string | null;
  highest_package?: string | number | null;
  average_package?: string | number | null;
  median_package?: string | number | null;
  lowest_package?: string | number | null;
  average_starting_salary?: string | number | null;
  median_starting_salary?: string | number | null;
  salary_currency?: string | null;
  placement_rate_percent?: number | null;
  employment_rate_percent?: number | null;
  total_offers?: number | null;
  total_students_placed?: number | null;
  total_registered_students?: number | null;
  total_eligible_students?: number | null;
  total_graduating_students?: number | null;
  graduates_surveyed?: number | null;
  graduates_employed?: number | null;
  students_opted_out?: number | null;
  students_higher_studies?: number | null;
  students_entrepreneurship?: number | null;
  ug_students?: number | null;
  pg_students?: number | null;
  phd_students?: number | null;
  companies_visited?: number | null;
  new_recruiters?: number | null;
  top_recruiters?: string[] | null;
  top_employers?: string[] | null;
  career_destinations?: DeepSeekSectorRow[] | null;
  sector_breakdown?: DeepSeekSectorRow[] | null;
  branch_or_program_breakdown?: DeepSeekBranchRow[] | null;
  placement_statistics_3year?: DeepSeekPlacementYear[] | null;
  employment_statistics_3year?: DeepSeekPlacementYear[] | null;
  salary_comparison?: DeepSeekPlacementYear[] | null;
  gender_based_placements?: Record<string, any>[] | null;
  multi_year_history?: DeepSeekPlacementYear[] | null;
  ug_pg_breakdown?: Record<string, any>[] | null;
  highlights_summary?: string | null;
  notable_achievements_callout?: string | null;
  data_sources?: any[] | null;
}

export interface DeepSeekPlacementsDoc extends DeepSeekPlacements {
  institution_name?: string | null;
  institution_type?: string | null;
  country?: string | null;
  state?: string | null;
  reporting_batch_or_year?: string | null;
  placement_season?: string | null;
  data_as_of?: string | null;
  primary_source?: string | null;
  placements?: DeepSeekPlacements | null;
}

//  Typed accessors 
//
// The DeepSeek payload is stored verbatim, so a placements file can be either
// the flat schema (fields at the root) or the nested form ({ placements: {...} }).

export const dsSection = <T = DeepSeekPayload>(college: any, section: DeepSeekSection): T | null => {
  const payload = college?.deepseek?.[section];
  return payload && typeof payload === 'object' ? (payload as T) : null;
};

export const dsPlacements = (college: any): DeepSeekPlacementsDoc | null => {
  const doc = dsSection<DeepSeekPlacementsDoc>(college, 'placements');
  if (!doc) return null;
  return (doc.placements && typeof doc.placements === 'object'
    ? { ...doc.placements, ...doc }
    : doc) as DeepSeekPlacementsDoc;
};

export const dsOverview = (college: any): DeepSeekOverview | null =>
  dsSection<DeepSeekOverviewDoc>(college, 'overview')?.overview ?? null;

export const dsAdmissions = (college: any): DeepSeekAdmissions | null =>
  dsSection<DeepSeekAdmissionsDoc>(college, 'admissions')?.admissions ?? null;

export const dsCampus = (college: any): DeepSeekCampus | null =>
  dsSection<DeepSeekCampusDoc>(college, 'campus')?.campus ?? null;

export const dsFees = (college: any): DeepSeekFeesDoc | null =>
  dsSection<DeepSeekFeesDoc>(college, 'fees');

export const dsScholarships = (college: any): DeepSeekScholarship[] =>
  dsSection<DeepSeekScholarshipsDoc>(college, 'scholarships')?.items ?? [];

export const dsDemographics = (college: any): DeepSeekStudentDemographics | null =>
  dsSection<DeepSeekStudentStatisticsDoc>(college, 'student_statistics')
    ?.student_statistics?.data?.student_demographics ?? null;

// "INR 50 LPA" / "4.5" / 450000 / "₹4.5L" -> number in lakhs-per-annum
export const parsePackageToLPA = (value: any): number => {
  if (value === null || value === undefined || value === '') return 0;
  if (typeof value === 'number') return value > 200 ? value / 100000 : value;

  const text = String(value).replace(/,/g, '');
  const num = parseFloat(text.replace(/[^0-9.]/g, ''));
  if (!Number.isFinite(num)) return 0;

  const lower = text.toLowerCase();
  if (lower.includes('crore') || lower.includes('cr')) return num * 100;
  if (lower.includes('lpa') || lower.includes('lakh') || lower.includes('lac')) return num;
  if (num > 1000) return num / 100000;
  return num;
};

export const parseAmount = (value: any): number => {
  if (value === null || value === undefined || value === '') return 0;
  if (typeof value === 'number') return value;
  const num = parseFloat(String(value).replace(/[^0-9.]/g, ''));
  return Number.isFinite(num) ? num : 0;
};

export const formatLPA = (value: any, currency: string = 'INR'): string => {
  const lpa = parsePackageToLPA(value);
  if (!lpa) return '-';
  return `${getCurrencySymbol(currency)}${lpa.toFixed(2)} LPA`;
};
