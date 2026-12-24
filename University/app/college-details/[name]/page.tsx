/* eslint-disable @typescript-eslint/no-explicit-any */
"use client";

import React, { useEffect, useMemo, useState, useRef } from "react";
import { useParams, useRouter } from "next/navigation";
import dynamic from "next/dynamic";
import type { Chart as ChartInstance } from "chart.js";
import Link from "next/link";
import "./styles.css";
import { SCRAPER_API_URL, API_URL, WS_URL } from "@/lib/config";
const StudentStatistics = dynamic(() => import("./components/StudentStatistics"), { ssr: false });
const StatisticsOfCollege = dynamic(() => import("./components/StatisticsOfCollege"), { ssr: false });
const RankingStatistics = dynamic(() => import("./components/RankingStatistics"), { ssr: false });
const Scholarships = dynamic(() => import("./components/Scholarships"), { ssr: false });
const ProgramsTab = dynamic(() => import("./tabs/ProgramsTab"), { ssr: false });
const AdmissionsTab = dynamic(() => import("./tabs/AdmissionsTab"), { ssr: false });
const DepartmentsTab = dynamic(() => import("./tabs/DepartmentsTab"), { ssr: false });
const PlacementsTab = dynamic(() => import("./tabs/PlacementsTab"), { ssr: false });
const FeesTab = dynamic(() => import("./tabs/FeesTab"), { ssr: false });
const SectionHistory = dynamic(() => import("./components/SectionHistory"), { ssr: false });
const CampusLifeView = dynamic(() => import("./components/CampusLifeView"), { ssr: false });
import { getCurrencySymbol } from "./types";
import { smartHeadline } from "./components/ranking-utils";
import { dsCampus, dsScholarships } from "./deepseek-types";
import {
  FileText,
  ExternalLink,
} from "lucide-react";

// Default timeout for all data-service calls in this page so a hung backend
// shows the error state instead of an infinite spinner.
const FETCH_TIMEOUT_MS = 15000;
const fetchWithTimeout = (input: string, init?: RequestInit) =>
  fetch(input, { ...init, signal: AbortSignal.timeout(FETCH_TIMEOUT_MS) });


// 
// Legacy CollegeData interfaces (kept for backward-compat with sub-components)
// 

interface FeeGroup {
  per_year: string;
  total_course: string;
  currency: string;
}

interface FeesInfo {
  UG: FeeGroup;
  PG: FeeGroup;
  PhD: FeeGroup;
  hostel_per_year: string;
  ug_yearly_min?: number;
  ug_yearly_max?: number;
  pg_yearly_min?: number;
  pg_yearly_max?: number;
  phd_yearly_min?: number;
  phd_yearly_max?: number;
}

interface FeesYearInfo {
  year: number;
  UG: FeeGroup;
  PG: FeeGroup;
  PhD: FeeGroup;
  hostel_per_year: number;
}

interface GenderRatio {
  male_percentage: number;
  female_percentage: number;
}

interface GenderRatioDetail {
  total_male: number;
  total_female: number;
  male_percent: number;
  female_percent: number;
}

interface StatisticItem {
  category: string;
  value: any;
}

interface CollegeRankings {
  nirf_2025?: any;
  nirf_2024?: any;
  nirf_rank?: any;
  qs_world?: any;
  qs_asia?: any;
  the_world?: any;
  national_rank?: any;
  state_rank?: any;
  nirf_latest?: any;
  nirf_previous?: any;
  [key: string]: any;
}

interface StudentStatsDetail {
  total_enrollment: number;
  ug_students: number;
  pg_students: number;
  phd_students: number;
  annual_intake?: number;
  male_percent?: number;
  female_percent?: number;
  total_ug_courses?: number;
  total_pg_courses?: number;
  total_phd_courses?: number;
  total_faculty_count?: number;
  total_departments_count?: number;
  male_students?: number;
  female_students?: number;
  [key: string]: any;
}

interface FacultyStaffDetail {
  total_faculty: number;
  student_faculty_ratio: number;
  phd_faculty_percent: number;
}

interface PlacementInfo {
  year: number;
  highest_package: number;
  average_package: number;
  median_package: number;
  package_currency: string;
  placement_rate_percent: number;
  total_students_placed: number;
  total_companies_visited: number;
  graduate_outcomes_note: string;
}

interface PlacementComp {
  year: number;
  average_package: number;
  employment_rate_percent: number;
  package_currency: string;
}

interface GenderPlacement {
  year: number;
  male_placed: any;
  female_placed: any;
  male_percent: any;
  female_percent: any;
}

interface SectorPlacement {
  year: number;
  sector: string;
  companies: string;
  percent: any;
}

interface ScholarshipItem {
  name: string;
  amount: number;
  currency_type: string;
  eligibility: string;
  provider: string;
  type?: string;
  application_deadline?: string;
}

interface InfraItem {
  facility: string;
  details: string;
}

interface HostelDetails {
  available: boolean;
  boys_capacity: any;
  girls_capacity: any;
  total_capacity: any;
  type: string;
}

interface LibraryDetails {
  total_books: string;
  journals: string;
  e_resources: string;
  area_sqft: string;
}

interface TransportDetails {
  buses: string;
  routes: string;
}

interface StudentCountEntry {
  year: number;
  total_enrolled: number;
  ug: number;
  pg: number;
  phd: number;
}

interface StudentHistory {
  student_count_comparison_last_3_years: StudentCountEntry[];
  student_gender_ratio: GenderRatioDetail;
  international_students: {
    total_count: number;
    countries_represented: string[];
    international_percent: number;
  };
  notable_faculty: {
    name: string;
    designation: string;
    specialization: string;
  }[];
  faculty_achievements: string;
}

interface Accreditation {
  body: string;
  grade: any;
  year: any;
}

interface ContactInfo {
  phone: string;
  email: string;
  address: string;
}

interface CollegeData {
  college_name: string;
  short_name?: string;
  established?: number;
  institution_type?: string;
  country: string;
  about: string;
  location: string;
  website?: string;
  summary: string;
  ug_programs: string[];
  pg_programs: string[];
  phd_programs: string[];
  raw_data?: any;

  rankings?: CollegeRankings;
  student_statistics_detail?: StudentStatsDetail;
  faculty_staff_detail?: FacultyStaffDetail;
  placements?: PlacementInfo;
  placement_comparison_last_3_years?: PlacementComp[];
  gender_based_placement_last_3_years?: GenderPlacement[];
  sector_wise_placement_last_3_years?: SectorPlacement[];
  top_recruiters?: string[];
  placement_highlights?: string;

  fees: FeesInfo;
  fees_by_year?: FeesYearInfo[];
  fees_note?: string;
  scholarships_detail?: ScholarshipItem[];

  infrastructure?: InfraItem[];
  hostel_details?: HostelDetails;
  library_details?: LibraryDetails;
  transport_details?: TransportDetails;

  student_history?: StudentHistory;
  accreditations?: Accreditation[];
  affiliations?: string[];
  recognition?: string;
  campus_area?: string;
  contact_info?: ContactInfo;

  // Legacy/compat
  scholarships?: string[];
  student_gender_ratio: GenderRatio;
  faculty_staff: number;
  international_students: number;
  global_ranking:
    | string
    | {
        qs_world?: any;
        the_world?: any;
        us_news_global?: any;
        arwu?: any;
        webometrics?: any;
      };
  departments: string[];
  student_statistics: StatisticItem[];
  additional_details: StatisticItem[];
  sources: string[];
  approval_status: string;
}

// 
// New rich-data interfaces (from per-college JSON files)
// 

interface TuitionFee {
  amount: number;
  currency: string;
  fee_cycle: string;
}

interface Course {
  course_id: string;
  college_id: string;
  collection_name: string;
  level: string;
  level_keywords: string[];
  title: string;
  department: string;
  mode: string;
  duration_months: number;
  intake: string[];
  deadline: string;
  tuition_fee: TuitionFee;
  curriculum_link: string;
}

interface Admission {
  admission_id: string;
  college_id: string;
  collection_name: string;
  general_requirements: string;
  english_proficiency: {
    ielts_min: number;
    toefl_min: number;
    duolingo_min: number;
  };
  standardized_tests: {
    undergraduate: string[];
    postgraduate: string[];
  };
  application_fee_usd?: number;
  application_fee_gbp?: number;
  keywords: string[];
}

interface ScholarshipEntry {
  scholarship_id: string;
  college_id: string;
  collection_name: string;
  name: string;
  amount: number | null;
  currency: string;
  type: "merit" | "need" | "specific" | string;
  coverage: string;
  eligibility: string;
  keywords: string[];
}

interface CollegeEvent {
  event_id: string;
  college_id: string;
  collection_name: string;
  name: string;
  type: string;
  month_or_date: string;
  description: string;
  start_date?: string;
  title?: string;
  start_time?: string;
  registration_link?: string;
}

const filterRealEvents = (list: any[]): CollegeEvent[] => {
  if (!list || !Array.isArray(list)) return [];
  return list.filter((ev) => {
    if (!ev) return false;
    const title = (ev.title || ev.name || "").toLowerCase().trim();
    if (title === "" || title === "string" || title === "not_available" || title === "not available") {
      return false;
    }
    return true;
  });
};

interface RichDepartment {
  unit_id: string;
  institution_id: string;
  collection_name: string;
  name: string;
  slug: string;
  tier: "DEPARTMENT" | "FACULTY" | string;
  parent_id: string | null;
}

interface CurrentRanking {
  ranking_body: string;
  ranking_category: string;
  year: number;
  rank: number | null;
  score: number | null;
  rank_band: string | null;
  status: string;
}

interface HistoricalRanking {
  ranking_body: string;
  ranking_category: string;
  year: number;
  rank: number | null;
  score: number | null;
}

interface RankingMetadata {
  best_ever_rank: number | null;
  best_ever_year: number | null;
  average_rank_last_5_years: number | null;
  rank_trend: string | null;
  years_ranked: number;
}

interface YearlyDemographics {
  year: number;
  undergraduate_students?: { total: number; male: number; female: number };
  postgraduate_students?: { total: number; male: number; female: number };
  phd_students?: { total: number; male: number; female: number };
  total_students?: number;
  undergraduate?: number;
  postgraduate?: number;
  phd?: number;
}

interface PlacementYearStat {
  year: number;
  median_package?: number;
  median_package_inr?: number;
  average_package?: number;
  average_package_inr?: number;
  currency?: string;
  students_placed: number;
  total_graduating_students: number;
}

interface HostelEntry {
  name: string;
  type?: string;
  capacity?: number;
  fee?: { amount: number; currency: string; fee_cycle: string };
  room_types?: string[];
  facilities?: string[];
  fees_per_year_gbp?: number;
  amenities?: string[];
}

interface InfraFacility {
  facility_id: string;
  college_id: string;
  collection_name: string;
  libraries: string[];
  labs: string[];
  sports_facilities: string[];
  hostels: HostelEntry[];
  dining_options: string[];
  keywords: string[];
  campus_essential_services?: string[];
  student_visa_and_residency_requirements?: {
    mandatory_medical_insurance_annual_usd?: number;
    student_visa_processing_fee_usd?: number;
    refundable_housing_security_deposit_usd?: number;
    required_documentation?: string[];
  };
}

// 
// Component
// 

// Format college names cleanly (e.g. kpr_institute_of_engineering_and_technology -> KPR Institute of Engineering and Technology)
const formatCollegeOfficialName = (rawName: string): string => {
  if (!rawName) return "";
  const key = rawName.trim().toLowerCase().replace(/-/g, "_");
  const known: Record<string, string> = {
    kpriet: "KPR Institute of Engineering and Technology",
    kpr_institute_of_engineering_and_technology: "KPR Institute of Engineering and Technology",
    bits_pilani: "Birla Institute of Technology and Science, Pilani",
    iitm: "IIT Madras",
    iit_madras: "IIT Madras",
    iit_bombay: "IIT Bombay",
    iit_delhi: "IIT Delhi",
    mit: "Massachusetts Institute of Technology",
    massachusetts_institute_of_technology: "Massachusetts Institute of Technology",
    nus: "National University of Singapore",
    national_university_of_singapore: "National University of Singapore",
    stanford_university: "Stanford University",
    university_of_oxford: "University of Oxford",
    imperial_college_london: "Imperial College London",
    technical_university_of_munich: "Technical University of Munich",
    university_of_melbourne: "University of Melbourne",
  };
  if (known[key]) return known[key];

  const words = key.replace(/_/g, " ").split(/\s+/);
  const smallWords = new Set(["and", "of", "in", "at", "for", "the", "to", "on", "by"]);
  const acronyms = new Set(["kpr", "kpriet", "iit", "nit", "bits", "mit", "nus", "iiit", "iim", "aiims", "vit", "srm", "psg", "tum"]);

  return words
    .map((w, i) => {
      if (acronyms.has(w)) return w.toUpperCase();
      if (i > 0 && smallWords.has(w)) return w.toLowerCase();
      return w.charAt(0).toUpperCase() + w.slice(1).toLowerCase();
    })
    .join(" ");
};

export default function CollegeDetailsPage() {
  const params = useParams();
  const router = useRouter();
  // The segment can arrive still percent-encoded ("Antwerp%20Management…").
  // Pass it through exactly once so the API is not queried with "%2520".
  const rawParam = String(params.name ?? "");
  let collegeName = rawParam;
  try {
    collegeName = decodeURIComponent(rawParam);
  } catch {
    collegeName = rawParam;
  }

  // Legacy state
  const [collegeData, setCollegeData] = useState<CollegeData | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [selectedDepartment, setSelectedDepartment] = useState<string | null>(
    null,
  );
  const [selectedStatCategory, setSelectedStatCategory] = useState<
    string | null
  >(null);
  const [activeTab, setActiveTab] = useState("overview");
  const [scrapingStatus, setScrapingStatus] = useState<string | null>(null);
  const [lastUpdatedSection, setLastUpdatedSection] = useState<string | null>(
    null,
  );

  // New rich-data state
  const [ugCourses, setUgCourses] = useState<Course[]>([]);
  const [pgCourses, setPgCourses] = useState<Course[]>([]);
  const [phdCourses, setPhdCourses] = useState<Course[]>([]);
  const [onlineCourses, setOnlineCourses] = useState<Course[]>([]);
  const [additionalCourses, setAdditionalCourses] = useState<Course[]>([]);
  const [additionalInfo, setAdditionalInfo] = useState<any>(null);
  const [admissions, setAdmissions] = useState<Admission[]>([]);
  const [scholarshipItems, setScholarshipItems] = useState<ScholarshipEntry[]>(
    [],
  );
  const [eventsList, setEventsList] = useState<CollegeEvent[]>([]);
  const [richDepartments, setRichDepartments] = useState<RichDepartment[]>([]);
  const [departmentsFile, setDepartmentsFile] = useState<any>(null);
  const [currentRankings, setCurrentRankings] = useState<CurrentRanking[]>([]);
  const [historicalRankings, setHistoricalRankings] = useState<
    HistoricalRanking[]
  >([]);
  const [rankingMetadata, setRankingMetadata] =
    useState<RankingMetadata | null>(null);
  const [rankingBodies, setRankingBodies] = useState<any[]>([]);
  const [rankingHistory5Year, setRankingHistory5Year] = useState<any[]>([]);
  const [rankingBreakdown, setRankingBreakdown] = useState<any>(null);
  const [departmentRankings, setDepartmentRankings] = useState<any[]>([]);
  const [researchContribution, setResearchContribution] = useState<any[]>([]);
  const [dataSources, setDataSources] = useState<any[]>([]);
  const [studentDemographics, setStudentDemographics] = useState<
    YearlyDemographics[]
  >([]);
  const [genderRatio3Yr, setGenderRatio3Yr] = useState<{
    male_percentage: number;
    female_percentage: number;
  } | null>(null);
  const [newPlacementStats, setNewPlacementStats] = useState<
    PlacementYearStat[]
  >([]);
  const [infraFacility, setInfraFacility] = useState<InfraFacility | null>(
    null,
  );
  const [campusDataState, setCampusDataState] = useState<any>(null);
  const [overviewDataState, setOverviewDataState] = useState<any>(null);
  const [reviewsList, setReviewsList] = useState<any[]>([]);
  const [alumniList, setAlumniList] = useState<any[]>([]);
  const [faqList, setFaqList] = useState<any[]>([]);
  const [dataSource, setDataSource] = useState<"scraper" | "scraper-phase1" | "go-engine" | null>(
    null,
  );
  const [isUpdatingBackground, setIsUpdatingBackground] = useState(false);
  const [backgroundUpdateDone, setBackgroundUpdateDone] = useState(false);
  const [pipelineWatchVersion, setPipelineWatchVersion] = useState(0);

  // Section completion tracker for granular per-component loading state
  const [sectionStatuses, setSectionStatuses] = useState<Record<string, boolean>>({
    overview: false,
    admissions: false,
    fees: false,
    campus: false,
    rankings: false,
    placements: false,
    statistics: false,
  });

  // Find primary category dynamically (preferring Medical, then Engineering, then University/Overall)
  const primaryCategory = (() => {
    const categories = (currentRankings || []).map(
      (r: any) => r.ranking_category,
    );
    if (categories.includes("Medical")) return "Medical";
    if (categories.includes("Dental")) return "Dental";
    if (categories.includes("Pharmacy")) return "Pharmacy";
    if (categories.includes("Engineering")) return "Engineering";
    if (categories.includes("University")) return "University";
    return categories[0] || "Overall";
  })();

  const parseRankToNumber = (r: any): number => {
    if (typeof r.rank === "number") return r.rank;
    if (typeof r.rank === "string" && !isNaN(Number(r.rank)))
      return Number(r.rank);
    if (r.rank_band) {
      const parts = String(r.rank_band).split("-");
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

  const nirfTrendCurrent = (currentRankings || [])
    .filter(
      (r: any) =>
        r.ranking_body === "NIRF" && r.ranking_category === primaryCategory,
    )
    .map((r: any) => ({ year: r.year, rank: parseRankToNumber(r) }))
    .filter((x) => x.rank > 0);
  const nirfTrendHistorical = (historicalRankings || [])
    .filter(
      (r: any) =>
        r.ranking_body === "NIRF" && r.ranking_category === primaryCategory,
    )
    .map((r: any) => ({ year: r.year, rank: parseRankToNumber(r) }))
    .filter((x) => x.rank > 0);
  const allNirfTrend = [...nirfTrendHistorical, ...nirfTrendCurrent]
    .reduce((acc: any[], cur) => {
      if (!acc.find((x) => x.year === cur.year)) acc.push(cur);
      return acc;
    }, [])
    .sort((a, b) => a.year - b.year);

  // Derived 5-Year Ranking History
  const derivedRankingHistory5Year = (() => {
    if (rankingHistory5Year && rankingHistory5Year.length > 0) {
      return rankingHistory5Year;
    }
    const all = [...(historicalRankings || []), ...(currentRankings || [])];
    return all.sort((a, b) => b.year - a.year);
  })();

  // Derived Ranking Breakdown (2025)
  const derivedRankingBreakdown = (() => {
    if (rankingBreakdown && Object.keys(rankingBreakdown).length > 0) {
      return rankingBreakdown;
    }
    if (!currentRankings || currentRankings.length === 0) {
      return null;
    }
    const nirf = currentRankings.find((r: any) => r.ranking_body === "NIRF");
    const iirf = currentRankings.find((r: any) => r.ranking_body === "IIRF");
    const qs = currentRankings.find(
      (r: any) => r.ranking_body === "QS" || r.ranking_body?.includes("QS"),
    );

    const nirf_rank_card = nirf
      ? `NIRF Rank: ${nirf.rank || nirf.rank_band || "Ranked"}`
      : undefined;
    const nirf_desc = nirf ? `${nirf.ranking_category} Standing` : undefined;

    const naac = (rankingBodies || []).find(
      (b: any) => b.name === "NAAC" || b.name?.includes("NAAC"),
    );
    const naac_grade_card = naac ? `Grade: A++` : undefined;

    const top_institution_card = iirf
      ? `IIRF: #${iirf.rank || iirf.rank_band}`
      : qs
        ? `QS: #${qs.rank || qs.rank_band}`
        : undefined;

    const subject_rankings = currentRankings.map((r: any) => ({
      subject: `${r.ranking_body} (${r.ranking_category})`,
      rank: r.rank || r.rank_band || "Ranked",
    }));

    return {
      nirf_rank_card,
      nirf_desc,
      naac_grade_card,
      top_institution_card,
      subject_rankings,
    };
  })();

  const bodyColorMap: Record<string, string> = {
    NIRF: "#1e3a8a",
    NAAC: "#047857",
    QS: "#ea580c",
    "QS World University Rankings": "#ea580c",
    THE: "#be185d",
    NBA: "#4338ca",
    AICTE: "#0369a1",
  };
  const liveAccredBodies =
    (rankingBodies || []).length > 0
      ? (rankingBodies || []).map((b: any) => ({
          name: b.name,
          label: b.scope === "National" ? "National Body" : "Global Ranking",
          desc: (() => {
            const match = (currentRankings || []).find(
              (r: any) =>
                r.ranking_body === b.name ||
                r.ranking_body?.startsWith(b.name.split(" ")[0]),
            );
            if (!match) return b.scope + " · " + b.country;
            return match.rank_band
              ? `Band: ${match.rank_band}`
              : `Rank #${match.rank}`;
          })(),
          color: bodyColorMap[b.name] || "#6366f1",
        }))
      : [];

  const genderChartRef = useRef<ChartInstance | null>(null);

  // Provide instant fallback data instead of blocking when not fully scraped
  const effectiveCollegeData: any = collegeData || {
    college_name: collegeName.replace(/_/g, ' ').replace(/\b[a-z]\w*/g, (w) => w.charAt(0).toUpperCase() + w.slice(1)),
    short_name: collegeName.split('_').map((w) => w[0]?.toUpperCase()).join(''),
    established: 0,
    institution_type: 'Higher Education Institution',
    country: 'India',
    location: '',
    website: '',
    about: '',
    summary: '',
    departments: [],
    ug_programs: [],
    pg_programs: [],
    phd_programs: [],
    approval_status: 'approved',
    faculty_staff: 0,
    international_students: 0,
    global_ranking: '',
    student_gender_ratio: { male_percentage: 0, female_percentage: 0 },
  };

  const activeCollegeData = collegeData || effectiveCollegeData;
  // Raw DeepSeek scholarships.json items (see deepseek-types.ts) - must be called before conditional returns
  const deepseekScholarships = useMemo(
    () => dsScholarships(activeCollegeData) as ScholarshipEntry[],
    [activeCollegeData],
  );
  const currentCollege = activeCollegeData;

  //  Helpers 

  const formatValue = (val: any): string => {
    if (val === null || val === undefined || val === "" || val === 0 || val === -1)
      return "-";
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
    if (typeof val === "object") return JSON.stringify(val);
    if (typeof val === "number") return val.toLocaleString();
    return s;
  };

  const formatPackage = (amount: number, currency: string = "INR"): string => {
    if (!amount || amount === -1) return "-";
    const upper = currency.toUpperCase().trim();
    const sym = getCurrencySymbol(upper);
    if (upper === "INR") {
      if (amount >= 100000) return `${sym}${(amount / 100000).toFixed(2)} LPA`;
      return `${sym}${amount.toLocaleString()}`;
    }
    return `${sym}${amount.toLocaleString()}`;
  };

  const formatCurrency = (amount: any, currency: string = "INR"): string => {
    if (!amount || amount === -1) return "-";
    if (typeof amount === "string") {
      const lower = amount.toLowerCase().trim();
      if (
        lower === "not available in supplied information" ||
        lower === "not stated in provided information" ||
        lower === "not available" ||
        lower === "not_available" ||
        lower === "n/a" ||
        lower === "na"
      ) {
        return "-";
      }
      return amount;
    }
    if (typeof amount === "number") {
      const upper = currency.toUpperCase().trim();
      const sym = getCurrencySymbol(upper);
      if (upper === "INR") {
        if (amount >= 100000) return `${sym}${(amount / 100000).toFixed(1)}L`;
      }
      return `${sym}${amount.toLocaleString()}`;
    }
    return String(amount);
  };

  const fmtFee = (amount: number, currency: string): string => {
    if (!amount || amount <= 0) return "N/A";
    const upper = currency.toUpperCase().trim();
    const sym = getCurrencySymbol(upper);
    if (upper === "INR") {
      if (amount >= 100000) return `₹${(amount / 100000).toFixed(2)} L`;
      return `₹${amount.toLocaleString()}`;
    }
    return `${sym}${amount.toLocaleString()}`;
  };

  const getBasicInfoFromFiles = (filesOrSections: Record<string, any> = {}) => {
    const overview = filesOrSections.overview || filesOrSections["overview.json"] || {};
    const normalized = filesOrSections["normalized.json"] || filesOrSections["serper.json"] || overview;
    const raw = filesOrSections["raw.json"] || overview;
    return {
      normalized,
      raw,
      basicInfo: overview.basic_info || (overview.about ? overview : null) || overview || normalized.basic_info || raw.basic_info || normalized || raw || {},
      rawBasicInfo: raw.basic_info || overview.basic_info || overview || {},
    };
  };

  const getStat = (category: string) => {
    if (!Array.isArray(collegeData?.student_statistics)) return 0;
    const stat = collegeData?.student_statistics?.find((s) =>
      String(s?.category || '').toLowerCase().includes(String(category || '').toLowerCase()),
    );
    const val = stat?.value;
    if (val === null || val === undefined) return 0;
    if (typeof val === "object") return JSON.stringify(val);
    return val;
  };

  const getDetail = (keyword: string): any => {
    if (!Array.isArray(collegeData?.additional_details)) return "-";
    const detail = collegeData?.additional_details?.find((d) =>
      String(d?.category || '').toLowerCase().includes(String(keyword || '').toLowerCase()),
    );
    const val = detail?.value;
    if (val === null || val === undefined) return "-";
    if (typeof val === "object") return JSON.stringify(val);
    return val;
  };

  //  Fetch 

  const fetchCollegeDetails = async (silent = false) => {
    try {
      if (!silent) setLoading(true);
      console.log(" Fetching college details for:", collegeName);

      //  1. Try scraper API (rich per-college JSON files) 
      let usedScraper = false;
      if (SCRAPER_API_URL && !SCRAPER_API_URL.includes("4300")) {
        try {
          const scraperRes = await fetchWithTimeout(
            `${SCRAPER_API_URL}/api/find-college?name=${encodeURIComponent(collegeName)}`,
          );
        if (scraperRes.ok) {
          const scraperData = await scraperRes.json();
          if (scraperData.found && (scraperData.sections || scraperData.files)) {
            const sections = scraperData.sections || scraperData.files || {};
            const files = sections;
            const hasRichScraperFiles = Object.keys(sections).length > 0;
            usedScraper = true;
            setDataSource(hasRichScraperFiles ? "scraper" : "scraper-phase1");

            // sections.overview fallback
            const { normalized: norm, raw, basicInfo: bi, rawBasicInfo: rawBi } =
              getBasicInfoFromFiles(sections);
            const metadata = norm._metadata || raw._metadata || {};

            const flattenedData: Partial<CollegeData> = {
              college_name:
                bi.college_name ||
                rawBi.college_name ||
                metadata.college_name ||
                scraperData.college_name ||
                collegeName,
              short_name: bi.short_name || rawBi.short_name,
              established:
                bi.established !== -1 && bi.established !== undefined
                  ? bi.established
                  : rawBi.established !== -1 && rawBi.established !== undefined
                    ? rawBi.established
                    : 0,
              institution_type: bi.institution_type || rawBi.institution_type,
              country:
                bi.country ||
                rawBi.country ||
                metadata.country ||
                scraperData.country ||
                "",
              location: bi.location || rawBi.location || "",
              website: bi.website || rawBi.website,
              about:
                bi.about || bi.summary || rawBi.about || rawBi.summary || "",
              summary:
                bi.summary || bi.about || rawBi.summary || rawBi.about || "",
              recognition: bi.recognition || rawBi.recognition,
              campus_area: bi.campus_area || rawBi.campus_area,
              contact_info: bi.contact_info || rawBi.contact_info,
              accreditations: bi.accreditations || rawBi.accreditations || [],
              affiliations: bi.affiliations || rawBi.affiliations || [],
              sources: bi.sources_verified || rawBi.sources_verified || [],
              student_statistics: [],
              additional_details: [],
              departments:
                norm.programs?.departments || raw.programs?.departments || [],
              ug_programs:
                norm.programs?.ug_programs || raw.programs?.ug_programs || [],
              pg_programs:
                norm.programs?.pg_programs || raw.programs?.pg_programs || [],
              phd_programs:
                norm.programs?.phd_programs || raw.programs?.phd_programs || [],
              approval_status: "approved",
              faculty_staff: 0,
              international_students:
                bi.student_history?.international_students ||
                rawBi.student_history?.international_students ||
                0,
              global_ranking: "",
              student_gender_ratio: {
                male_percentage:
                  bi.student_statistics?.male_percent ||
                  rawBi.student_statistics?.male_percent ||
                  0,
                female_percentage:
                  bi.student_statistics?.female_percent ||
                  rawBi.student_statistics?.female_percent ||
                  0,
              },
            };

            // Rankings
            const rankingSource = bi.rankings || rawBi.rankings;
            if (rankingSource) {
              flattenedData.rankings = {
                nirf_latest: rankingSource.nirf_latest,
                nirf_previous: rankingSource.nirf_previous,
                qs_world: rankingSource.qs_world,
                national_rank: rankingSource.national_rank,
                state_rank: rankingSource.state_rank,
              };
            }

            // Student statistics detail
            const statsSource =
              bi.student_statistics || rawBi.student_statistics;
            if (statsSource) {
              flattenedData.student_statistics_detail = statsSource;
            }

            // Faculty/staff
            const facultySource = bi.faculty_staff || rawBi.faculty_staff;
            if (facultySource) {
              flattenedData.faculty_staff_detail = facultySource;
            }

            // Student history → map categorywise to StudentCountEntry[]
            const historySource = bi.student_history || rawBi.student_history;
            if (historySource) {
              const comparisonList =
                historySource.student_count_comparison_last_3_years ||
                historySource.categorywise_student_comparison_last_3_years ||
                [];
              const catwise: StudentCountEntry[] = (
                Array.isArray(comparisonList) ? comparisonList : []
              ).map((e: any) => {
                const ugVal = e.ug !== undefined ? e.ug : (e.ug_students || 0);
                const pgVal = e.pg !== undefined ? e.pg : (e.pg_students || 0);
                const phdVal = e.phd !== undefined ? e.phd : (e.phd_students || 0);
                return {
                  year: parseInt(e.year) || e.year,
                  total_enrolled:
                    e.total_enrolled ||
                    (ugVal + pgVal + phdVal) ||
                    0,
                  ug: ugVal,
                  pg: pgVal,
                  phd: phdVal,
                };
              });
              flattenedData.student_history = {
                student_count_comparison_last_3_years: catwise,
                student_gender_ratio: {
                  total_male: 0,
                  total_female: 0,
                  male_percent: statsSource?.male_percent || 0,
                  female_percent: statsSource?.female_percent || 0,
                },
                international_students: {
                  total_count: historySource.international_students || 0,
                  countries_represented: [],
                  international_percent: 0,
                },
                notable_faculty: [],
                faculty_achievements: "",
              };
            }

            // Placements
            const normPlacements = norm.placements || {};
            if (normPlacements.placements) {
              flattenedData.placements = normPlacements.placements;
            }
            if (normPlacements.placement_comparison_last_3_years) {
              flattenedData.placement_comparison_last_3_years =
                normPlacements.placement_comparison_last_3_years;
            }
            if (normPlacements.gender_based_placement_last_3_years) {
              flattenedData.gender_based_placement_last_3_years =
                normPlacements.gender_based_placement_last_3_years;
            }
            if (normPlacements.sector_wise_placement_last_3_years) {
              flattenedData.sector_wise_placement_last_3_years =
                normPlacements.sector_wise_placement_last_3_years;
            }
            if (normPlacements.top_recruiters) {
              flattenedData.top_recruiters = normPlacements.top_recruiters;
            }
            if (normPlacements.placement_highlights) {
              flattenedData.placement_highlights =
                normPlacements.placement_highlights;
            }

            // Fees
            const normFees = norm.fees || {};
            if (normFees.fees) flattenedData.fees = normFees.fees;
            if (normFees.fees_by_year)
              flattenedData.fees_by_year = normFees.fees_by_year;
            if (normFees.fees_note)
              flattenedData.fees_note = normFees.fees_note;
            if (normFees.scholarships_detail)
              flattenedData.scholarships_detail = normFees.scholarships_detail;

            // Infrastructure
            const normInfra = norm.infrastructure || {};
            if (normInfra.infrastructure)
              flattenedData.infrastructure = normInfra.infrastructure;
            if (normInfra.hostel_details)
              flattenedData.hostel_details = normInfra.hostel_details;
            if (normInfra.library_details)
              flattenedData.library_details = normInfra.library_details;
            if (normInfra.transport_details)
              flattenedData.transport_details = normInfra.transport_details;

            //  ug.json / pg.json / phd.json / online.json 
            const ugRaw = sections.ug || files["ug.json"];
            setUgCourses(ugRaw?.courses || ugRaw?.items || ugRaw?.data || (Array.isArray(ugRaw) ? ugRaw : []));

            const pgRaw = sections.pg || files["pg.json"];
            setPgCourses(pgRaw?.courses || pgRaw?.items || pgRaw?.data || (Array.isArray(pgRaw) ? pgRaw : []));

            const phdRaw = sections.phd || files["phd.json"];
            setPhdCourses(phdRaw?.programs || phdRaw?.courses || phdRaw?.items || phdRaw?.data || (Array.isArray(phdRaw) ? phdRaw : []));

            const onlineRaw = sections.online || files["online.json"];
            setOnlineCourses(onlineRaw?.courses || onlineRaw?.items || onlineRaw?.data || (Array.isArray(onlineRaw) ? onlineRaw : []));

            const addRaw = sections.additional || files["additional.json"];
            setAdditionalCourses(addRaw?.courses || addRaw?.items || addRaw?.data || (Array.isArray(addRaw) ? addRaw : []));
            setAdditionalInfo(addRaw || null);

            // admissions (sections.admissions -> files["admissions.json"])
            const admRaw = sections.admissions || files["admissions.json"];
            setAdmissions(
              admRaw?.data ||
                (Array.isArray(admRaw) ? admRaw : admRaw ? [admRaw] : []),
            );

            // scholarships.json
            const schRaw = sections.scholarships || files["scholarships.json"];
            setScholarshipItems(schRaw?.scholarships || schRaw?.items || schRaw?.data || (Array.isArray(schRaw) ? schRaw : []));

            // events.json
            const evRaw = sections.events || files["events.json"];
            setEventsList(
              filterRealEvents(evRaw?.events || evRaw?.data || (Array.isArray(evRaw) ? evRaw : [])),
            );

            // departments.json
            const deptRaw = sections.departments || files["departments.json"];
            setRichDepartments(deptRaw?.departments || deptRaw?.items || deptRaw?.data || (Array.isArray(deptRaw) ? deptRaw : []));

            // ranking.json (sections.rankings -> files["ranking.json"])
            const rankingFile = sections.rankings || sections.ranking || files["ranking.json"] || files["rankings.json"] || {};
            setCurrentRankings(rankingFile.current_rankings || []);
            setHistoricalRankings(rankingFile.historical_rankings || []);
            setRankingMetadata(rankingFile.ranking_metadata || null);
            setRankingBodies(rankingFile.ranking_bodies || []);
            setRankingHistory5Year(rankingFile.ranking_history_5_year || rankingFile.five_year_ranking_path || []);
            setRankingBreakdown(rankingFile.ranking_breakdown || null);
            setDepartmentRankings(rankingFile.department_rankings || []);
            setResearchContribution(rankingFile.research_contribution || []);
            setDataSources(rankingFile.data_sources || []);

            // student_statistics.json (sections.student_statistics -> files["student_statistics.json"])
            const sStats = sections.student_statistics || sections.student_stats || files["student_statistics.json"] || files["student_stats.json"];
            const demographics =
              sStats?.student_demographics_last_3_years || sStats?.data?.student_demographics_last_3_years || [];
            setStudentDemographics(demographics);
            setGenderRatio3Yr(
              sStats?.overall_gender_ratio_3_year_average || sStats?.data?.overall_gender_ratio_3_year_average || null,
            );

            if (demographics.length > 0) {
              const catwise: StudentCountEntry[] = demographics.map(
                (e: any) => ({
                  year: parseInt(e.year) || e.year,
                  total_enrolled: Number(e.total_students) || 0,
                  ug: Number(e.undergraduate_students?.total) || 0,
                  pg: Number(e.postgraduate_students?.total) || 0,
                  phd: Number(e.phd_students?.total) || 0,
                }),
              );
              // Always populate with actual student stats data (overwrite any placeholder data)
              flattenedData.student_history = {
                student_count_comparison_last_3_years: catwise,
                student_gender_ratio: {
                  total_male: 0,
                  total_female: 0,
                  male_percent:
                    sStats?.overall_gender_ratio_3_year_average
                      ?.male_percentage || 0,
                  female_percent:
                    sStats?.overall_gender_ratio_3_year_average
                      ?.female_percentage || 0,
                },
                international_students: {
                  total_count: demographics[0]?.international_students || 0,
                  countries_represented: [],
                  international_percent: 0,
                },
                notable_faculty: [],
                faculty_achievements: "",
              };
            }

            // placements (sections.placements -> files["placements_statistics.json"])
            const pStats = sections.placements || sections.placements_statistics || files["placements_statistics.json"] || files["placements.json"] || {};
            const compStats = pStats.placement_comparison_last_3_years || [];
            setNewPlacementStats(compStats);

            if (pStats) {
              let latestYearComp = null;
              if (compStats.length > 0) {
                latestYearComp = compStats[0];
                for (const comp of compStats) {
                  const curYear = comp.year_string || comp.year || "";
                  const bestYear =
                    latestYearComp?.year_string || latestYearComp?.year || "";
                  if (String(curYear) > String(bestYear)) {
                    latestYearComp = comp;
                  }
                }
              }

              const plObj = pStats.placements || {};
              // Always populate/overwrite placements from placements_statistics.json
              // so placement summary, comparison chart and table always show real data
              if (
                !flattenedData.placements ||
                Object.keys(flattenedData.placements).length === 0
              ) {
                flattenedData.placements = {
                  year:
                    plObj.year ||
                    latestYearComp?.year_string ||
                    latestYearComp?.year ||
                    "2025-26",
                  highest_package:
                    plObj.highest_package ||
                    latestYearComp?.highest_package ||
                    0,
                  average_package:
                    plObj.average_package ||
                    latestYearComp?.average_package ||
                    latestYearComp?.median_package ||
                    0,
                  median_package:
                    plObj.median_package || latestYearComp?.median_package || 0,
                  package_currency:
                    plObj.package_currency ||
                    latestYearComp?.package_currency ||
                    "INR",
                  placement_rate_percent:
                    plObj.placement_rate_percent ||
                    latestYearComp?.employment_rate_percent ||
                    0,
                  total_students_placed:
                    plObj.total_students_placed ||
                    latestYearComp?.students_placed ||
                    0,
                  total_companies_visited: plObj.total_companies_visited || 0,
                  graduate_outcomes_note: plObj.graduate_outcomes_note || "",
                };
              }
              // Always overwrite comparison/breakdown from placements_statistics.json
              // (this data lives there, not in the basic_info response)
              flattenedData.placement_comparison_last_3_years = compStats;
              flattenedData.gender_based_placement_last_3_years =
                pStats.gender_based_placement_last_3_years || [];
              flattenedData.sector_wise_placement_last_3_years =
                pStats.sector_wise_placement_last_3_years || [];
              flattenedData.top_recruiters = pStats.top_recruiters || [];
              flattenedData.placement_highlights =
                pStats.placement_highlights || "";
            }

            // overview.json (sections.overview -> files["overview.json"])
            const overviewFileData = sections.overview?.overview || sections.overview || files["overview.json"]?.overview || files["overview.json"] || files["full_merged.json"]?.overview || null;
            if (overviewFileData) {
              (flattenedData as any).overview = overviewFileData;
              setOverviewDataState(overviewFileData);
            }

            // campus.json (sections.campus -> files["campus.json"])
            const campusFileData =
              sections.campus?.campus ||
              sections.campus ||
              files["campus.json"]?.campus ||
              files["campus.json"] ||
              files["full_merged.json"]?.campus ||
              files["full_merged.json"]?.infrastructure_accommodations ||
              files["infrastructure_accommodations.json"] ||
              null;
            if (campusFileData) {
              (flattenedData as any).campus = campusFileData;
              setCampusDataState(campusFileData);
            }

            // fees.json (sections.fees -> files["fees.json"])
            const feesFileData = sections.fees?.fees || sections.fees || files["fees.json"]?.fees || files["fees.json"] || null;
            if (feesFileData) {
              (flattenedData as any).fees = feesFileData;
            }

            //  infrastructure_accommodations.json 
            setInfraFacility(
              files["infrastructure_accommodations.json"]?.data?.[0] || null,
            );

            //  reviews.json 
            setReviewsList(files["reviews.json"]?.data || []);

            //  alumni.json 
            const alumniData = files["alumni.json"];
            setAlumniList(
              alumniData?.data ||
                (Array.isArray(alumniData)
                  ? alumniData
                  : alumniData
                    ? [alumniData]
                    : []),
            );

            //  faqs.json 
            const faqsData = files["faqs.json"] || files["faq.json"];
            setFaqList(
              faqsData?.data ||
                (Array.isArray(faqsData)
                  ? faqsData
                  : faqsData
                    ? [faqsData]
                    : []),
            );

            // Hydrate any missing fields (overview, rankings, placements, fees, admissions, campus) directly from Go Engine database
            try {
              const [statusResp, goResp] = await Promise.all([
                fetchWithTimeout(`${API_URL}/api/college/section-status?college_name=${encodeURIComponent(collegeName)}`),
                fetchWithTimeout(`${API_URL}/api/college-statistics?college_name=${encodeURIComponent(collegeName)}`),
              ]);
              if (statusResp.ok) {
                const statusJson = await statusResp.json();
                const dbDoc = statusJson.data;
                if (dbDoc) {
                  // 1. Placements
                  // files["placements.json"] keeps the complete placements
                  // schema (lowest package, eligible/graduating counts,
                  // internship data, definitions, conflicts, etc.). The
                  // `placements` object below is only a reduced projection.
                  const placementFile = dbDoc.files?.['placements.json'];
                  if (placementFile && typeof placementFile === 'object') {
                    (flattenedData as any).placement_file = placementFile;
                  }
                  const feeFile = dbDoc.files?.['fees.json'];
                  if (feeFile && typeof feeFile === 'object') {
                    (flattenedData as any).fee_file = feeFile;
                  }
                  const departmentsFileData = dbDoc.files?.['departments.json'];
                  if (departmentsFileData && typeof departmentsFileData === 'object') {
                    (flattenedData as any).departments_file = departmentsFileData;
                    setDepartmentsFile(departmentsFileData);
                  }
                  const scholarshipsFile = dbDoc.files?.['scholarships.json'];
                  if (scholarshipsFile && typeof scholarshipsFile === 'object') {
                    (flattenedData as any).scholarship_file = scholarshipsFile;
                  }
                  if (dbDoc.placements && typeof dbDoc.placements === 'object') {
                    flattenedData.placements = { ...(flattenedData.placements || {}), ...dbDoc.placements };
                  }
                  if (dbDoc.placement_highlights) {
                    flattenedData.placement_highlights = dbDoc.placement_highlights;
                  }
                  if (dbDoc.top_recruiters?.length) {
                    flattenedData.top_recruiters = dbDoc.top_recruiters;
                  }

                  // 2. Rankings
                  if (dbDoc.rankings && typeof dbDoc.rankings === 'object') {
                    flattenedData.rankings = { ...(flattenedData.rankings || {}), ...dbDoc.rankings };
                    if (dbDoc.rankings.five_year_ranking_path?.length) {
                      setRankingHistory5Year(dbDoc.rankings.five_year_ranking_path);
                    }
                    if (dbDoc.rankings.department_rankings?.length) {
                      setDepartmentRankings(dbDoc.rankings.department_rankings);
                    }
                    if (dbDoc.rankings.data_sources?.length) {
                      setDataSources(dbDoc.rankings.data_sources);
                    }
                  }

                  // 3. Admissions
                  if (dbDoc.admissions && typeof dbDoc.admissions === 'object') {
                    const admDoc = dbDoc.admissions;
                    const adaptedAdm = {
                      standardized_tests: {
                        undergraduate: admDoc.accepted_exams || [],
                        postgraduate: admDoc.accepted_exams || [],
                        phd: admDoc.accepted_exams || [],
                      },
                      important_dates: admDoc.important_dates || [],
                      admission_process_steps: (admDoc.admission_steps || []).map((s: any) => ({
                        step: s.step,
                        title: s.title,
                        description: s.description,
                      })),
                      mandatory_documents: admDoc.documents_required || [],
                      official_links: {
                        application_portal: admDoc.application_portal || "",
                        official_website: flattenedData.website || "",
                        admissions_page: admDoc.application_portal || (flattenedData.website ? `${flattenedData.website.replace(/\/$/, "")}/admission` : ""),
                      },
                      general_requirements: admDoc.eligibility_criteria || "",
                      application_fee_inr: admDoc.application_fee || "",
                      acceptance_rate: admDoc.acceptance_rate || "",
                      counselling_code: admDoc.counselling_code || "",
                      data_sources: admDoc.data_sources || [],
                    };
                    setAdmissions([adaptedAdm as any]);
                  }

                  // 4. Campus
                  const liveCampus = dbDoc.campus?.campus || dbDoc.campus;
                  if (liveCampus) {
                    (flattenedData as any).campus = liveCampus;
                    setCampusDataState(liveCampus);
                  }

                  // 5. Fees & Student Statistics
                  if (dbDoc.fees && Object.keys(dbDoc.fees).length > 0) {
                    flattenedData.fees = { ...(flattenedData.fees || {}), ...dbDoc.fees };
                  }
                  if (dbDoc.fees_by_year?.length) {
                    flattenedData.fees_by_year = dbDoc.fees_by_year;
                  }
                  if (dbDoc.student_statistics_detail) {
                    flattenedData.student_statistics_detail = { ...(flattenedData.student_statistics_detail || {}), ...dbDoc.student_statistics_detail };
                  }
                  if (dbDoc.student_history && dbDoc.student_history.student_count_comparison_last_3_years?.length > 0) {
                    flattenedData.student_history = dbDoc.student_history;
                  }
                }
              }

              if (goResp.ok) {
                const goData = await goResp.json();
                if (goData && !goData.error) {
                  flattenedData.college_name = goData.college_name || flattenedData.college_name;
                  flattenedData.about = goData.about || flattenedData.about || goData.summary;
                  flattenedData.summary = goData.summary || flattenedData.summary || goData.about;
                  flattenedData.established = goData.established || flattenedData.established;
                  flattenedData.institution_type = goData.institution_type || flattenedData.institution_type;
                  flattenedData.location = goData.location || flattenedData.location;
                  flattenedData.website = goData.website || flattenedData.website;
                  flattenedData.country = goData.country || flattenedData.country;
                  flattenedData.campus_area = goData.campus_area || flattenedData.campus_area;
                  if (goData.rankings && Object.keys(goData.rankings).length > 0) {
                    flattenedData.rankings = { ...flattenedData.rankings, ...goData.rankings };
                  }
                  if (goData.placements && Object.keys(goData.placements).length > 0) {
                    flattenedData.placements = { ...flattenedData.placements, ...goData.placements };
                  }
                  if (goData.fees && Object.keys(goData.fees).length > 0) {
                    flattenedData.fees = { ...flattenedData.fees, ...goData.fees };
                  }
                  if (goData.fees_by_year?.length) {
                    flattenedData.fees_by_year = goData.fees_by_year;
                  }
                  if (goData.student_statistics_detail) {
                    flattenedData.student_statistics_detail = { ...flattenedData.student_statistics_detail, ...goData.student_statistics_detail };
                  }
                  if (goData.student_statistics) {
                    flattenedData.student_statistics = goData.student_statistics;
                  }
                  if (goData.student_history && goData.student_history.student_count_comparison_last_3_years?.length > 0) {
                    flattenedData.student_history = goData.student_history;
                  }
                  if (goData.accreditations?.length) {
                    flattenedData.accreditations = goData.accreditations;
                  }
                }
              }
            } catch (mergeErr) {
              console.warn("Could not merge Go-Engine data:", mergeErr);
            }

            if (
              flattenedData.departments &&
              flattenedData.departments.length > 0
            ) {
              setSelectedDepartment(flattenedData.departments[0]);
            }

            setCollegeData(flattenedData as CollegeData);
          }
        }
      } catch {
        // Scraper port is optional, seamlessly fall back to Go engine
      }
      }

      //  2. Fall back to Go engine if scraper didn't work 
      if (!usedScraper) {
        try {
          setDataSource("go-engine");
          const response = await fetchWithTimeout(
            `${API_URL}/api/college-statistics?college_name=${encodeURIComponent(collegeName)}`,
          );
          if (!response.ok)
            throw new Error(`Go Engine returned ${response.status}`);
          const data = await response.json();

          const hasInstitutionalRecord =
            data.website || data.about || data.established ||
            data.fees || data.placements || data.rankings ||
            data.programs || data.programs_data || data.serper_sections;
          if (data.error || data.status === 'scraping_started' || !hasInstitutionalRecord) {
            setError(data.error || 'No official website or institutional record found for this college.');
            setCollegeData(null);
          } else {
            const flattenedData = { ...data };
            const source = data.serper_sections || data;

            // Programs
            const progSource = source.programs || data.programs_data || {};
            if (progSource) {
              if (progSource.ug_programs?.length)
                flattenedData.ug_programs = progSource.ug_programs;
              if (progSource.pg_programs?.length)
                flattenedData.pg_programs = progSource.pg_programs;
              if (progSource.phd_programs?.length)
                flattenedData.phd_programs = progSource.phd_programs;
              if (progSource.departments?.length)
                flattenedData.departments = progSource.departments;
            }

            // Placements
            const placeSource = source.placements || data.placements_data || {};
            if (placeSource) {
              if (placeSource.placements) {
                flattenedData.placements = placeSource.placements;
              } else if (
                source.placements &&
                typeof source.placements === "object"
              ) {
                flattenedData.placements = source.placements;
              }

              const compList =
                placeSource.placement_comparison_last_3_years ||
                source.placement_comparison_last_3_years ||
                data.placement_comparison_last_3_years;
              if (compList?.length) {
                flattenedData.placement_comparison_last_3_years = compList;
              }

              const genderList =
                placeSource.gender_based_placement_last_3_years ||
                source.gender_based_placement_last_3_years ||
                data.gender_based_placement_last_3_years;
              if (genderList?.length) {
                flattenedData.gender_based_placement_last_3_years = genderList;
              }

              const sectorList =
                placeSource.sector_wise_placement_last_3_years ||
                source.sector_wise_placement_last_3_years ||
                data.sector_wise_placement_last_3_years;
              if (sectorList?.length) {
                flattenedData.sector_wise_placement_last_3_years = sectorList;
              }

              const recruiters =
                placeSource.top_recruiters ||
                source.top_recruiters ||
                data.top_recruiters;
              if (recruiters?.length) {
                flattenedData.top_recruiters = recruiters;
              }

              const highlights =
                placeSource.placement_highlights ||
                source.placement_highlights ||
                data.placement_highlights;
              if (highlights) {
                flattenedData.placement_highlights = highlights;
              }
            }

            // Fees
            const feeSource = source.fees || data.fees_data || {};
            if (feeSource) {
              if (feeSource.fees) flattenedData.fees = feeSource.fees;
              if (feeSource.fees_by_year?.length)
                flattenedData.fees_by_year = feeSource.fees_by_year;
              if (feeSource.fees_note)
                flattenedData.fees_note = feeSource.fees_note;
              if (feeSource.scholarships_detail?.length)
                flattenedData.scholarships_detail =
                  feeSource.scholarships_detail;
            }

            const obscuraRaw = data.raw_data || {};
            const nestedRaw = (obscuraRaw.raw_data && typeof obscuraRaw.raw_data === "object") ? obscuraRaw.raw_data : {};

            // Basic info
            const basicSource = source.basic_info || {};
            const obscuraOverview = nestedRaw.overview || obscuraRaw.overview || {};
            const obscuraStats = nestedRaw.student_statistics || obscuraRaw.student_statistics || {};
            if (basicSource.student_statistics) {
              flattenedData.student_statistics_detail = basicSource.student_statistics;
            } else if (obscuraOverview.key_stats || obscuraStats.total_students) {
              const latestTotal = obscuraStats.total_students || obscuraOverview.key_stats?.total_students;
              const latestUG = obscuraStats.undergraduate_students || obscuraOverview.key_stats?.ug_students || (latestTotal ? Math.round(latestTotal * 0.95) : undefined);
              const latestPG = obscuraStats.postgraduate_students || obscuraOverview.key_stats?.pg_students || (latestTotal ? Math.round(latestTotal * 0.035) : undefined);
              const latestPhD = obscuraStats.phd_researchers || obscuraOverview.key_stats?.phd_students || (latestTotal ? Math.round(latestTotal * 0.015) : undefined);
              flattenedData.student_statistics_detail = {
                total_enrollment: latestTotal,
                ug_students: latestUG,
                pg_students: latestPG,
                phd_students: latestPhD,
                male_percent: obscuraStats.gender_ratio?.male_percent || obscuraOverview.gender_ratio?.male_percent,
                female_percent: obscuraStats.gender_ratio?.female_percent || obscuraOverview.gender_ratio?.female_percent,
              };
            }

            if (basicSource.faculty_staff) {
              flattenedData.faculty_staff_detail = basicSource.faculty_staff;
            } else if (obscuraOverview.key_stats) {
              flattenedData.faculty_staff_detail = {
                total_faculty: obscuraOverview.key_stats.total_faculty,
                student_faculty_ratio: obscuraOverview.key_stats.student_faculty_ratio,
                phd_faculty_percent: obscuraOverview.key_stats.phd_faculty_percent,
              };
            }
            if (basicSource.student_history) {
              const sh = basicSource.student_history;
              const comparisonList =
                sh.student_count_comparison_last_3_years ||
                sh.categorywise_student_comparison_last_3_years ||
                [];
              const catwise = (Array.isArray(comparisonList) ? comparisonList : []).map((e: any) => {
                const ugVal = e.ug !== undefined ? e.ug : (e.ug_students || 0);
                const pgVal = e.pg !== undefined ? e.pg : (e.pg_students || 0);
                const phdVal = e.phd !== undefined ? e.phd : (e.phd_students || 0);
                return {
                  year: parseInt(e.year) || e.year,
                  total_enrolled:
                    e.total_enrolled ||
                    (ugVal + pgVal + phdVal) ||
                    0,
                  ug: ugVal,
                  pg: pgVal,
                  phd: phdVal,
                };
              });
              flattenedData.student_history = {
                ...sh,
                student_count_comparison_last_3_years: catwise,
              };
            }
            if (basicSource.rankings) {
              const rSource = basicSource.rankings;
              flattenedData.rankings = {
                nirf_latest:
                  rSource.nirf_latest || rSource.nirf_2025 || rSource.nirf_rank,
                nirf_previous: rSource.nirf_previous || rSource.nirf_2024,
                qs_world: rSource.qs_world,
                national_rank: rSource.national_rank,
                state_rank: rSource.state_rank,
              };
            }

            // Populate rich detailed hooks from go-engine source
            const getFileContent = (key: string) => {
              const altKey = key === "ranking" ? "rankings" : (key === "rankings" ? "ranking" : (key === "placements_statistics" ? "placements" : (key === "placements" ? "placements_statistics" : (key === "infrastructure_accommodations" ? "campus" : (key === "campus" ? "infrastructure_accommodations" : key)))));
              return (
                source[key] ||
                source[key + ".json"] ||
                source[altKey] ||
                source[altKey + ".json"] ||
                source.deepseek?.[key] ||
                source.deepseek?.[altKey] ||
                data.deepseek?.[key] ||
                data.deepseek?.[altKey] ||
                (source.sections && (source.sections[key] || source.sections[key + ".json"] || source.sections[altKey] || source.sections[altKey + ".json"])) ||
                (source.files && (source.files[key] || source.files[key + ".json"] || source.files[altKey] || source.files[altKey + ".json"])) ||
                (data.sections && (data.sections[key] || data.sections[key + ".json"] || data.sections[altKey] || data.sections[altKey + ".json"])) ||
                (data.files && (data.files[key] || data.files[key + ".json"] || data.files[altKey] || data.files[altKey + ".json"]))
              );
            };

            // Direct file fetch from Python scraper as ultimate fallback
            const fetchFileDirectly = async (fileName: string) => {
              if (!SCRAPER_API_URL || SCRAPER_API_URL.includes("4300")) return null;
              try {
                const response = await fetchWithTimeout(
                  `${SCRAPER_API_URL}/api/file?college_name=${encodeURIComponent(collegeName)}&file=${fileName}`,
                );
                if (response.ok) {
                  return await response.json();
                }
              } catch (err) {
                // Silent fail - will use cache
              }
              return null;
            };

            const ugData = getFileContent("ug");
            setUgCourses(ugData?.courses || ugData?.items || ugData?.data || (Array.isArray(ugData) ? ugData : []));

            const pgData = getFileContent("pg");
            setPgCourses(pgData?.courses || pgData?.items || pgData?.data || (Array.isArray(pgData) ? pgData : []));

            const phdData = getFileContent("phd");
            setPhdCourses(phdData?.programs || phdData?.courses || phdData?.items || phdData?.data || (Array.isArray(phdData) ? phdData : []));

            const onlineData = getFileContent("online");
            setOnlineCourses(onlineData?.courses || []);

            const additionalData = getFileContent("additional");
            setAdditionalCourses(additionalData?.courses || []);
            setAdditionalInfo(additionalData || null);

// obscuraRaw and nestedRaw already defined above

            const admissionsData = getFileContent("admissions");
            const rawAdmObj = (admissionsData && typeof admissionsData === "object" && !Array.isArray(admissionsData) && !admissionsData.data) ? admissionsData : null;
            const obscuraAdmissions = nestedRaw.admissions || obscuraRaw.admissions || rawAdmObj;
            let finalAdmissionsList: any[] = [];
            if (admissionsData?.data) {
              finalAdmissionsList = admissionsData.data;
            } else if (Array.isArray(admissionsData) && admissionsData.length > 0) {
              finalAdmissionsList = admissionsData;
            } else if (obscuraAdmissions) {
              finalAdmissionsList = [
                {
                  counselling_code: obscuraAdmissions.counselling_code,
                  admission_process_steps: (obscuraAdmissions.admission_steps || obscuraAdmissions.admission_process_steps || []).map((s: any) => ({
                    step_number: s.step || s.step_number,
                    title: s.title,
                    description: s.description,
                  })),
                  mandatory_documents: obscuraAdmissions.documents_required || obscuraAdmissions.mandatory_documents || [],
                  important_dates: (obscuraAdmissions.important_dates || []).map((d: any) => ({
                    event: d.event,
                    date: d.date_range || d.date,
                    highlight: true,
                  })),
                  standardized_tests: obscuraAdmissions.standardized_tests || {
                    undergraduate: obscuraAdmissions.accepted_exams || [],
                    postgraduate: [],
                    phd: [],
                  },
                  merit_criteria: obscuraAdmissions.merit_criteria || {
                    undergraduate: {
                      criteria: obscuraAdmissions.eligibility_criteria || "",
                    },
                  },
                  official_links: obscuraAdmissions.official_links || {
                    official_website: flattenedData.website || "",
                    admissions_page: flattenedData.website ? `${flattenedData.website.replace(/\/$/, "")}/admission` : "",
                    application_portal: obscuraAdmissions.application_portal || "",
                  },
                  application_fee: obscuraAdmissions.application_fee,
                  application_fee_inr: obscuraAdmissions.application_fee_inr,
                  application_fee_usd: obscuraAdmissions.application_fee_usd,
                  application_fee_gbp: obscuraAdmissions.application_fee_gbp,
                  ielts_score: obscuraAdmissions.ielts_score,
                  toefl_score: obscuraAdmissions.toefl_score,
                },
              ];
            }
            setAdmissions(finalAdmissionsList);

            const scholarshipsData = getFileContent("scholarships");
            const finalScholarships =
              data.files?.["scholarships.json"]?.scholarships ||
              data.files?.["scholarships.json"]?.data ||
              scholarshipsData?.scholarships ||
              scholarshipsData?.data ||
              (Array.isArray(scholarshipsData) ? scholarshipsData : []);
            setScholarshipItems(finalScholarships);

            const eventsData = getFileContent("events");
            let finalEventsData = data.files?.["events.json"] || eventsData;
            
            // If no events data available, try direct fetch from scraper
            if ((!finalEventsData || (!finalEventsData.events && !finalEventsData.data)) && collegeName) {
              const directEvents = await fetchFileDirectly("events.json");
              finalEventsData = directEvents || eventsData;
            }
            setEventsList(finalEventsData?.events || finalEventsData?.data || []);

            const deptsData = getFileContent("departments");
            setRichDepartments(deptsData?.departments || []);

            const rankingData = getFileContent("rankings") || getFileContent("ranking");
            let finalRankingData = data.files?.["rankings.json"] || data.files?.["ranking.json"] || rankingData;
            if (finalRankingData?.rankings && typeof finalRankingData.rankings === "object") {
              finalRankingData = { ...finalRankingData.rankings, ...finalRankingData };
            }
            
            if (!finalRankingData && collegeName) {
              const directRanking = (await fetchFileDirectly("rankings.json")) || (await fetchFileDirectly("ranking.json"));
              finalRankingData = directRanking?.rankings ? { ...directRanking.rankings, ...directRanking } : directRanking || rankingData;
            }

            const obscuraRankingHistory =
              (Array.isArray(obscuraRaw.ranking_history_5yr) && obscuraRaw.ranking_history_5yr.length > 0)
                ? obscuraRaw.ranking_history_5yr
                : (Array.isArray(nestedRaw.ranking_history_5yr) && nestedRaw.ranking_history_5yr.length > 0)
                  ? nestedRaw.ranking_history_5yr
                  : [];

            const fiveYearPath = finalRankingData?.five_year_ranking_path || finalRankingData?.ranking_history_5_year || [];
            if (fiveYearPath.length > 0) {
              setRankingHistory5Year(
                fiveYearPath.map((r: any) => ({
                  year: r.year,
                  ranking_body: r.ranking_body,
                  category: r.category || "Overall",
                  rank: r.rank_or_band || r.rank,
                  rank_band: r.rank_or_band || r.rank,
                  score: r.score !== "N/A" && r.score !== null ? r.score : "-",
                  badge_type: r.badge_type,
                  naac_grade: r.naac_grade,
                }))
              );
            } else if (obscuraRankingHistory.length > 0) {
              setRankingHistory5Year(
                obscuraRankingHistory.map((r: any) => ({
                  year: r.year,
                  ranking_body: r.ranking_body,
                  category: r.category,
                  rank: r.rank_or_band,
                  rank_band: r.rank_or_band,
                  score: r.score !== "N/A" ? r.score : "-",
                }))
              );
            } else {
              setRankingHistory5Year([]);
            }
            
            setCurrentRankings(finalRankingData?.current_rankings || []);
            setHistoricalRankings(finalRankingData?.historical_rankings || []);
            setRankingMetadata(finalRankingData?.ranking_metadata || null);
            setRankingBodies(finalRankingData?.ranking_bodies || []);
            setRankingBreakdown(finalRankingData?.ranking_breakdown || null);
            setDepartmentRankings(finalRankingData?.department_rankings || []);
            setResearchContribution(finalRankingData?.research_contribution || []);
            setDataSources(finalRankingData?.data_sources || nestedRaw.rankings?.data_sources || []);

            const studentStatsData = getFileContent("student_statistics");
            let finalStudentStatsData =
              data.files?.["student_statistics.json"] || studentStatsData;
            
            if (!finalStudentStatsData && collegeName) {
              const directStats = await fetchFileDirectly("student_statistics.json");
              finalStudentStatsData = directStats || studentStatsData;
            }

            const rawDemographics =
              finalStudentStatsData?.data?.student_demographics ||
              finalStudentStatsData?.student_demographics ||
              nestedRaw.student_statistics ||
              {};
            const history3yr =
              rawDemographics.demographics_history_3yr ||
              rawDemographics.student_demographics_last_3_years ||
              finalStudentStatsData?.student_demographics_last_3_years ||
              [];

            if (history3yr.length > 0) {
              const maleRatio = (rawDemographics.gender_ratio?.male_percent || 65) / 100;
              const femaleRatio = (rawDemographics.gender_ratio?.female_percent || 35) / 100;

              setStudentDemographics(
                history3yr.map((d: any) => {
                  const ugTotal = d.undergraduate_students?.total ?? d.undergraduate_students ?? d.ug ?? 0;
                  const pgTotal = d.postgraduate_students?.total ?? d.postgraduate_students ?? d.pg ?? 0;
                  const phdTotal = d.phd_researchers ?? d.phd_students?.total ?? d.phd_students ?? d.phd ?? 0;
                  const total = d.total_students ?? d.total ?? (ugTotal + pgTotal + phdTotal);
                  return {
                    year: d.year,
                    total_students: total,
                    undergraduate: ugTotal,
                    postgraduate: pgTotal,
                    phd: phdTotal,
                    undergraduate_students: {
                      total: ugTotal,
                      male: d.undergraduate_students?.male ?? Math.round(ugTotal * maleRatio),
                      female: d.undergraduate_students?.female ?? Math.round(ugTotal * femaleRatio),
                    },
                    postgraduate_students: {
                      total: pgTotal,
                      male: d.postgraduate_students?.male ?? Math.round(pgTotal * maleRatio),
                      female: d.postgraduate_students?.female ?? Math.round(pgTotal * femaleRatio),
                    },
                    phd_students: {
                      total: phdTotal,
                      male: d.phd_students?.male ?? Math.round(phdTotal * maleRatio),
                      female: d.phd_students?.female ?? Math.round(phdTotal * femaleRatio),
                    },
                  } as any;
                })
              );
            } else if (
              (rawDemographics.total_students && rawDemographics.total_students > 0) ||
              (rawDemographics.undergraduate_students && (rawDemographics.undergraduate_students.total > 0 || rawDemographics.undergraduate_students > 0)) ||
              (rawDemographics.postgraduate_students && (rawDemographics.postgraduate_students.total > 0 || rawDemographics.postgraduate_students > 0))
            ) {
              const ugTotal = Number(rawDemographics.undergraduate_students?.total ?? rawDemographics.undergraduate_students ?? 0) || 0;
              const pgTotal = Number(rawDemographics.postgraduate_students?.total ?? rawDemographics.postgraduate_students ?? 0) || 0;
              const phdTotal = Number(rawDemographics.phd_researchers ?? rawDemographics.phd_students?.total ?? 0) || 0;
              const total = Number(rawDemographics.total_students) || (ugTotal + pgTotal + phdTotal);
              setStudentDemographics([
                {
                  year: "Current",
                  total_students: total,
                  undergraduate: ugTotal,
                  postgraduate: pgTotal,
                  phd: phdTotal,
                  undergraduate_students: {
                    total: ugTotal,
                    male: Math.round(ugTotal * 0.5),
                    female: Math.round(ugTotal * 0.5),
                  },
                  postgraduate_students: {
                    total: pgTotal,
                    male: Math.round(pgTotal * 0.5),
                    female: Math.round(pgTotal * 0.5),
                  },
                  phd_students: {
                    total: phdTotal,
                    male: Math.round(phdTotal * 0.5),
                    female: Math.round(phdTotal * 0.5),
                  },
                } as any,
              ]);
            } else {
              setStudentDemographics([]);
            }

            const rawGenderRatio =
              rawDemographics.gender_ratio ||
              finalStudentStatsData?.overall_gender_ratio_3_year_average ||
              null;
            if (rawGenderRatio) {
              setGenderRatio3Yr({
                male_percentage: rawGenderRatio.male_percent ?? rawGenderRatio.male_percentage ?? 0,
                female_percentage: rawGenderRatio.female_percent ?? rawGenderRatio.female_percentage ?? 0,
              });
            } else {
              setGenderRatio3Yr(null);
            }

            const placementsStatsData = getFileContent("placements") || getFileContent("placements_statistics");
            let finalPlacementsStatsData =
              data.files?.["placements.json"] ||
              data.files?.["placements_statistics.json"] ||
              placementsStatsData;
            
            if (!finalPlacementsStatsData && collegeName) {
              const directPlacements = (await fetchFileDirectly("placements.json")) || (await fetchFileDirectly("placements_statistics.json"));
              finalPlacementsStatsData = directPlacements || placementsStatsData;
            }

            const rawPlDirect = finalPlacementsStatsData?.placements || finalPlacementsStatsData || {};
            const obscuraPlacements = nestedRaw.placements?.placements || flattenedData.placements || rawPlDirect || {};
            const salaryComp =
              rawPlDirect.salary_comparison ||
              obscuraPlacements.salary_comparison ||
              finalPlacementsStatsData?.placement_comparison_last_3_years ||
              rawPlDirect.placement_comparison_last_3_years ||
              [];
            setNewPlacementStats(salaryComp);

            // Overview data
            let overviewDataDirect = getFileContent("overview") || (data.files?.["overview.json"]?.overview || data.files?.["overview.json"]);
            if (!overviewDataDirect && collegeName) {
              const directOverview = await fetchFileDirectly("overview.json");
              overviewDataDirect = directOverview?.overview || directOverview;
            }
            if (overviewDataDirect) {
              flattenedData.overview = overviewDataDirect;
              setOverviewDataState(overviewDataDirect);
            }

            // Campus/Infra facilities
            let campusDataDirect = getFileContent("campus") || (data.files?.["campus.json"]?.campus || data.files?.["campus.json"]);
            if (!campusDataDirect && collegeName) {
              const directCampus = await fetchFileDirectly("campus.json");
              campusDataDirect = directCampus?.campus || directCampus;
            }
            if (campusDataDirect) {
              flattenedData.campus = campusDataDirect;
              setCampusDataState(campusDataDirect);
            }
            const infraData = getFileContent("infrastructure_accommodations");
            const obscuraCampus = nestedRaw.campus_life || nestedRaw.campus || obscuraRaw.campus_life || obscuraRaw.campus;
            if (infraData?.data?.[0]) {
              setInfraFacility(infraData.data[0]);
            } else if (obscuraCampus?.campus_cards) {
              const labs = obscuraCampus.campus_cards.filter((c: any) => c.category === "Labs" || c.badge?.includes("Facilities")).flatMap((c: any) => c.details || []);
              const libraries = obscuraCampus.campus_cards.filter((c: any) => c.badge === "Library" || c.category === "Library").flatMap((c: any) => c.details || []);
              const sports = obscuraCampus.campus_cards.filter((c: any) => c.category === "Sports" || c.badge === "Sports").flatMap((c: any) => c.details || []);
              const hostels = obscuraCampus.campus_cards.filter((c: any) => c.badge === "Accommodation" || c.category === "Accommodation").flatMap((c: any) => c.details || []);
              setInfraFacility({
                libraries: libraries.length ? libraries : ["Central Library with comprehensive academic and research access."],
                labs: labs.length ? labs : ["State-of-the-art departmental laboratories and research centers."],
                sports_complex: sports.length ? sports : ["Modern sports and fitness facilities."],
                hostels: hostels.length ? hostels : ["Comfortable student hostel facilities."],
                cafeteria: ["Clean and hygienic campus cafeteria and dining services."],
                hospital_medical: ["Campus health clinic and medical care support."],
                wifi_campus: ["High-speed Wi-Fi enabled campus."],
                shuttle_service: ["College transport buses covering all major commute routes."],
                auditorium: ["Air-conditioned central auditorium and seminar halls."],
                convenience_store: ["Campus convenience stores and stationery support."],
                other_facilities: obscuraCampus.facilities_overview ? [obscuraCampus.facilities_overview] : [],
              } as any);
            } else {
              setInfraFacility(null);
            }

            const alumniDataGo = getFileContent("alumni");
            setAlumniList(
              alumniDataGo?.data ||
                (Array.isArray(alumniDataGo)
                  ? alumniDataGo
                  : alumniDataGo
                    ? [alumniDataGo]
                    : []),
            );

            const faqsDataGo = getFileContent("faqs") || getFileContent("faq");
            setFaqList(
              faqsDataGo?.data ||
                (Array.isArray(faqsDataGo)
                  ? faqsDataGo
                  : faqsDataGo
                    ? [faqsDataGo]
                    : []),
            );

            setCollegeData(flattenedData);

            if (flattenedData.departments?.length) {
              setSelectedDepartment(flattenedData.departments[0]);
            }
          }
        } catch (goErr) {
          console.warn(" Go Engine fallback also failed:", goErr);
          // Show empty state — college may not be in database yet
          setError(
            "College data not available yet. Please try again after scraping completes.",
          );
        }
      }
    } catch (err) {
      setError("Failed to fetch college data");
      console.error(err);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchCollegeDetails();

    // Check live section statuses via Go Engine. Polling is bounded: it stops
    // when every section is done, after 20 polls (~80s), or after three polls
    // with no progress. Without the bounds a section that never completes kept
    // the page fetching forever ("it keeps loading even after it loaded").
    let pollInterval: any = null;
    let lastCompletedCount = 0;
    let stagnantPolls = 0;
    let polls = 0;
    const stopPolling = () => {
      if (pollInterval) {
        clearInterval(pollInterval);
        pollInterval = null;
      }
    };
    const checkSectionStatuses = async () => {
      polls++;
      try {
        const resp = await fetchWithTimeout(`${API_URL}/api/college/section-status?college_name=${encodeURIComponent(collegeName)}`);
        if (resp.ok) {
          const data = await resp.json();
          if (data.sections_status) {
            setSectionStatuses(data.sections_status);
            const values = Object.values(data.sections_status) as boolean[];
            const completedCount = values.filter(Boolean).length;
            if (completedCount > lastCompletedCount) {
              lastCompletedCount = completedCount;
              stagnantPolls = 0;
              fetchCollegeDetails(true);
            } else {
              stagnantPolls++;
            }
            const allDone = values.length > 0 && values.every(Boolean);
            if (allDone || stagnantPolls >= 3 || polls >= 20) {
              stopPolling();
            }
          }
        }
      } catch (err) {
        console.warn("Failed checking section status:", err);
        if (polls >= 3) stopPolling();
      }
    };

    checkSectionStatuses();
    pollInterval = setInterval(checkSectionStatuses, 4000);

    return () => {
      if (pollInterval) clearInterval(pollInterval);
    };
  }, [collegeName]);

  // Sync activeTab with URL hash to preserve selected section on refresh
  useEffect(() => {
    const handleHash = () => {
      const hash = window.location.hash.replace("#", "");
      if (hash) {
        setActiveTab(hash);
      }
    };
    handleHash();
    window.addEventListener("hashchange", handleHash);
    return () => window.removeEventListener("hashchange", handleHash);
  }, []);

  // Validate activeTab against allTabs to fallback to overview if selected tab is empty/hidden
  useEffect(() => {
    const baseTabs = [
      "overview",
      "rankings",
      "admissions",
      "placements",
      "fees",
      "campus",
      "scholarships",
      "departments",
      "programs",
      "events",
      "reviews",
      "alumni",
    ];
    const derivedAllTabs = baseTabs;

    if (activeTab !== "overview" && !derivedAllTabs.includes(activeTab)) {
      setActiveTab("overview");
    }
  }, [eventsList, onlineCourses, activeTab]);

  // Background update via WebSockets — fires if SearchModal flagged _streaming for this college
  useEffect(() => {
    const streamingFlag = sessionStorage.getItem("_streaming_college");
    if (!streamingFlag) return;
    const flaggedSlug = streamingFlag
      .normalize('NFD').replace(/[\u0300-\u036f]/g, '')
      .toUpperCase()
      .replace(/[^A-Z0-9]+/g, "-")
      .replace(/^-|-$/g, "");
    const currentSlug = collegeName
      .normalize('NFD').replace(/[\u0300-\u036f]/g, '')
      .toUpperCase()
      .replace(/[^A-Z0-9]+/g, "-")
      .replace(/^-|-$/g, "");
    if (flaggedSlug !== currentSlug) return;

    setIsUpdatingBackground(true);
    // Don't remove the flag yet, so if user refreshes they still connect,
    // or remove it after the websocket connects. We'll leave it for now.

    const wsUrl = `${WS_URL}/ws/college-details/${encodeURIComponent(collegeName)}`;
    const ws = new WebSocket(wsUrl);
    const expectedPipelineId = sessionStorage.getItem("_streaming_pipeline_id") || "";
    let pipelineCompleted = false;

    ws.onopen = () => {
      console.log(" Connected to WebSocket for live updates:", collegeName);
      setScrapingStatus("Connected. Receiving live updates...");
    };

    ws.onmessage = (event) => {
      try {
        const data = JSON.parse(event.data);
        console.log(" Live WebSocket Data:", data);

        const eventPipelineId = data.pipeline_id || data.data?.pipeline_id || "";
        if (expectedPipelineId && eventPipelineId && eventPipelineId !== expectedPipelineId) return;

        if (data.type === "initial_data") {
          setScrapingStatus("Initial data loaded. Receiving detailed sections...");
          fetchCollegeDetails(true);
        } else if (data.type === "scraping_update") {
          if (data.update_type === "section_complete") {
            const sectionName = data.data?.section || "Update";
            setScrapingStatus(`Update received: ${sectionName}`);
            setLastUpdatedSection(sectionName);

            // Re-fetch details silently to update UI with the new DB contents
            fetchCollegeDetails(true).then(() => {
              setBackgroundUpdateDone(true);
              setTimeout(() => setBackgroundUpdateDone(false), 2000);
            });
          } else if (data.update_type === "phase1_complete") {
            console.log(" Phase 1 Ingestion Complete (Serper data ready)");
            setScrapingStatus(
              "Initial data loaded. Finalizing detailed sections...",
            );
            fetchCollegeDetails(true);
          } else if (data.update_type === "pipeline_complete") {
            console.log(" Pipeline complete!");
            pipelineCompleted = true;
            setIsUpdatingBackground(false);
            setScrapingStatus("Scraping completed.");
            sessionStorage.removeItem("_streaming_college");
            sessionStorage.removeItem("_streaming_pipeline_id");

            fetchCollegeDetails(true).then(() => {
              setBackgroundUpdateDone(true);
              setTimeout(() => setBackgroundUpdateDone(false), 4000);
            });
          } else if (data.update_type === "pipeline_error") {
            setIsUpdatingBackground(false);
            setScrapingStatus(
              data.data?.error || "Detailed scraping stopped. Saved sections remain available.",
            );
          }
        }
      } catch (err) {
        console.error("Error parsing WebSocket message:", err);
      }
    };

    ws.onerror = (error) => {
      console.error(" WebSocket error:", error);
      setIsUpdatingBackground(false);
      setScrapingStatus("Live updates disconnected. Checking latest saved data...");
    };

    ws.onclose = () => {
      console.log(" WebSocket disconnected for:", collegeName);
      setIsUpdatingBackground(false);

      if (pipelineCompleted) {
        setScrapingStatus("Scraping completed.");
        sessionStorage.removeItem("_streaming_college");
        sessionStorage.removeItem("_streaming_pipeline_id");
      } else {
        setScrapingStatus("Live updates disconnected. Refreshing saved data...");
      }

      // Final fetch to ensure we have everything
      fetchCollegeDetails(true).then(() => {
        setBackgroundUpdateDone(true);
        setTimeout(() => setBackgroundUpdateDone(false), 4000);
      });
    };

    return () => {
      ws.close();
    };
  }, [collegeName, pipelineWatchVersion]);

  useEffect(() => {
    if (collegeData && activeTab === "overview") {
        const timer = window.setTimeout(() => {
          void createGenderChart();
        }, 300);
        return () => {
          window.clearTimeout(timer);
          if (genderChartRef.current) genderChartRef.current.destroy();
        };
      }
      if (genderChartRef.current) genderChartRef.current.destroy();
    return undefined;
  }, [collegeData, activeTab, genderRatio3Yr]);

  const createGenderChart = async () => {
    const canvas = document.getElementById("genderChart") as HTMLCanvasElement;
    if (!canvas || !collegeData) return;
    if (genderChartRef.current) genderChartRef.current.destroy();
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    // Chart.js is only needed on the overview tab. Loading it on demand keeps
    // every other college tab and the initial route chunk lighter.
    const chartJs = await import("chart.js");
    if (!canvas.isConnected) return;
    chartJs.Chart.register(
      chartJs.ArcElement,
      chartJs.DoughnutController,
      chartJs.BarController,
      chartJs.BarElement,
      chartJs.LineController,
      chartJs.LineElement,
      chartJs.PointElement,
      chartJs.CategoryScale,
      chartJs.LinearScale,
      chartJs.Tooltip,
      chartJs.Legend,
      chartJs.Filler,
    );

    // Prefer 3-yr average from student_statistics.json, then student_history, then legacy
    const maleP =
      genderRatio3Yr?.male_percentage ||
      collegeData.student_history?.student_gender_ratio?.male_percent ||
      collegeData.student_gender_ratio?.male_percentage ||
      50;
    const femaleP =
      genderRatio3Yr?.female_percentage ||
      collegeData.student_history?.student_gender_ratio?.female_percent ||
      collegeData.student_gender_ratio?.female_percentage ||
      50;

    genderChartRef.current = new chartJs.Chart(ctx, {
      type: "doughnut",
      data: {
        labels: ["Male", "Female"],
        datasets: [
          {
            data: [maleP, femaleP],
            backgroundColor: ["#070642", "#9a3197"],
            borderWidth: 0,
            hoverOffset: 15,
          },
        ],
      },
      options: {
        responsive: true,
        maintainAspectRatio: false,
        cutout: "75%",
        plugins: {
          legend: { display: false },
          tooltip: { enabled: true },
        },
      },
    });
  };

  //  Course card helper 

  const CourseCard = ({
    course,
    level,
  }: {
    course: Course;
    level: "UG" | "PG" | "PhD" | "Online";
  }) => {
    const levelClass = level === "PG" ? "pg" : level === "PhD" ? "phd" : "";
    const durationYears =
      course.duration_months > 0
        ? `${course.duration_months} mo${course.duration_months !== 12 ? ` (${(course.duration_months / 12).toFixed(1)} yrs)` : " (1 yr)"}`
        : null;
    const feeStr =
      course.tuition_fee?.amount > 0
        ? `${fmtFee(course.tuition_fee.amount, course.tuition_fee.currency)}/${course.tuition_fee.fee_cycle || "yr"}`
        : null;
    const hasLink =
      course.curriculum_link &&
      course.curriculum_link !== "not_available" &&
      course.curriculum_link.startsWith("http");

    return (
      <div
        className={`program-card ${levelClass}`}
        style={{ display: "flex", flexDirection: "column", gap: 6 }}
      >
        <div style={{ display: "flex", alignItems: "flex-start", gap: 8 }}>
          <span className="program-badge">{level}</span>
          {course.mode && course.mode !== "not_available" && (
            <span
              style={{
                fontSize: 11,
                background: "#f0f0f8",
                color: "#555",
                borderRadius: 4,
                padding: "2px 6px",
                whiteSpace: "nowrap",
              }}
            >
              {course.mode}
            </span>
          )}
        </div>
        <span
          className="program-name"
          style={{ fontWeight: 600, fontSize: 14 }}
        >
          {course.title}
        </span>
        {course.department && (
          <span style={{ fontSize: 12, color: "#666" }}>
             {course.department}
          </span>
        )}
        <div
          style={{
            display: "flex",
            flexWrap: "wrap",
            gap: 6,
            fontSize: 12,
            color: "#555",
          }}
        >
          {durationYears && <span> {durationYears}</span>}
          {feeStr && <span> {feeStr}</span>}
          {course.intake?.length > 0 && (
            <span> {course.intake.join(", ")}</span>
          )}
        </div>
        {hasLink && (
          <a
            href={course.curriculum_link}
            target="_blank"
            rel="noopener noreferrer"
            className="source-link"
            style={{ fontSize: 12, marginTop: 2 }}
          >
            View Curriculum →
          </a>
        )}
      </div>
    );
  };

  //  Group courses by department 
  const groupByDepartment = (courses: Course[]): Record<string, Course[]> => {
    const groups: Record<string, Course[]> = {};
    for (const c of courses) {
      const key =
        c.department && c.department !== "not_available"
          ? c.department
          : "General";
      if (!groups[key]) groups[key] = [];
      groups[key].push(c);
    }
    return groups;
  };

  //  Loading / Error states 

  if (loading) {
    return (
      <div className="loading-container">
        <div className="spinner"></div>
        <p>Loading College Data...</p>
      </div>
    );
  }

  // Check if real college data or official website exists. If not, do NOT render empty shells.
  const aboutStr = collegeData?.about || collegeData?.summary || '';
  const isExplicitlyUnverified = aboutStr.toLowerCase().includes('unverified') ||
                                 aboutStr.toLowerCase().includes('non-existent') ||
                                 aboutStr.toLowerCase().includes('do not contain detailed official') ||
                                 aboutStr.toLowerCase().includes('not documented');

  const hasOfficialWebsite = Boolean(collegeData?.website && String(collegeData.website).trim().startsWith('http'));

  const isStreamingOrInFlight = Boolean(
    loading ||
    Boolean(scrapingStatus) ||
    (sectionStatuses && Object.values(sectionStatuses).some((v) => v === true)) ||
    (collegeData && (collegeData as any).in_flight)
  );

  const hasRealData = Boolean(
    isStreamingOrInFlight ||
    (collegeData &&
    hasOfficialWebsite &&
    !isExplicitlyUnverified &&
    (
      (collegeData.established && collegeData.established > 0) ||
      (collegeData.student_statistics_detail && (collegeData.student_statistics_detail.total_enrollment || collegeData.student_statistics_detail.ug_students)) ||
      (collegeData.rankings && Object.keys(collegeData.rankings).length > 0) ||
      (collegeData.ug_programs && collegeData.ug_programs.length > 0) ||
      (aboutStr.length > 80)
    ))
  );

  // A fetch/service failure must never be shown as "college not found" —
  // they are completely different situations with different user actions.
  if (error && !collegeData && !/no official website|institutional record/i.test(error)) {
    return (
      <div style={{
        minHeight: '80vh',
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        textAlign: 'center',
        padding: '40px 20px',
        backgroundColor: '#f8fafc',
        fontFamily: 'inherit'
      }}>
        <div role="status" style={{
          maxWidth: '520px',
          backgroundColor: '#ffffff',
          border: '1px solid #e2e8f0',
          borderRadius: '12px',
          padding: '28px',
        }}>
          <div style={{
            width: '56px',
            height: '56px',
            borderRadius: '50%',
            backgroundColor: '#eef2ff',
            color: '#4834d4',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            fontSize: '26px',
            fontWeight: 700,
            margin: '0 auto 14px',
          }} aria-hidden>?</div>
          <h1 style={{ fontSize: '22px', fontWeight: 800, color: '#0f172a', marginBottom: '10px' }}>
            We couldn't load this institution
          </h1>
          <p style={{ fontSize: '15px', color: '#64748b', lineHeight: 1.6, marginBottom: '20px' }}>
            {error}
          </p>
          <div style={{ display: 'flex', gap: '12px', justifyContent: 'center' }}>
            <button
              onClick={() => { setError(''); window.location.reload(); }}
              style={{
                padding: '12px 24px',
                backgroundColor: '#4834d4',
                color: '#ffffff',
                borderRadius: '10px',
                fontSize: '15px',
                fontWeight: 600,
                border: 'none',
                cursor: 'pointer',
              }}
            >
              Try again
            </button>
            <Link
              href="/"
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                padding: '12px 24px',
                backgroundColor: '#e2e8f0',
                color: '#0f172a',
                borderRadius: '10px',
                fontSize: '15px',
                fontWeight: 600,
                textDecoration: 'none',
              }}
            >
              ← Back to Home
            </Link>
          </div>
        </div>
      </div>
    );
  }

  if (!hasRealData) {
    return (
      <div style={{
        minHeight: '80vh',
        display: 'flex',
        flexDirection: 'column',
        alignItems: 'center',
        justifyContent: 'center',
        textAlign: 'center',
        padding: '40px 20px',
        backgroundColor: '#f8fafc',
        fontFamily: 'inherit'
      }}>
        <div style={{
          width: '72px',
          height: '72px',
          borderRadius: '50%',
          backgroundColor: '#eef2ff',
          color: '#4834d4',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'center',
          fontSize: '32px',
          fontWeight: 700,
          marginBottom: '24px'
        }}>
          ?
        </div>
        <h1 style={{ fontSize: '28px', fontWeight: 800, color: '#0f172a', marginBottom: '12px' }}>
          No Official Website or College Found
        </h1>
        <p style={{ fontSize: '16px', color: '#64748b', maxWidth: '520px', lineHeight: 1.6, marginBottom: '28px' }}>
          We could not find an official institutional website or verified academic records for{' '}
          <strong style={{ color: '#334155' }}>"{collegeName.replace(/[-_]+/g, ' ')}"</strong>.
          Please check the name or search for a recognized university.
        </p>
        <Link
          href="/"
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: '8px',
            padding: '12px 28px',
            backgroundColor: '#4834d4',
            color: '#ffffff',
            borderRadius: '10px',
            fontSize: '15px',
            fontWeight: 600,
            textDecoration: 'none',
            boxShadow: '0 4px 14px rgba(72, 52, 212, 0.35)',
            transition: 'transform 0.15s ease'
          }}
        >
          ← Back to Home
        </Link>
      </div>
    );
  }

  //  Tab list 
  const baseTabs = [
    "overview",
    "rankings",
    "admissions",
    "placements",
    "fees",
    "campus",
    "scholarships",
    "departments",
    "programs",
  ];
  const allTabs = baseTabs;

  const tabLabel = (t: string): string => {
    const totalPrograms =
      (ugCourses.length || activeCollegeData.ug_programs?.length || 0) +
      (pgCourses.length || activeCollegeData.pg_programs?.length || 0) +
      (phdCourses.length || activeCollegeData.phd_programs?.length || 0);
    const totalDepts =
      richDepartments.length || activeCollegeData.departments?.length || 0;
    const totalScholarships =
      deepseekScholarships.length || scholarshipItems.length || activeCollegeData.scholarships_detail?.length || 0;
    const totalReviews = reviewsList.length || 0;
    const totalFaqs = faqList.length || 0;
    const totalAlumni = alumniList.length || 0;

    if (t === "programs" && totalPrograms > 0)
      return `Programs (${totalPrograms})`;
    if (t === "departments" && totalDepts > 0)
      return `Departments (${totalDepts})`;
    if (t === "scholarships" && totalScholarships > 0)
      return `Scholarships (${totalScholarships})`;
    if (t === "reviews") {
      if (totalReviews > 0 && totalFaqs > 0)
        return `Reviews & FAQ (${totalReviews + totalFaqs})`;
      if (totalReviews > 0) return `Reviews (${totalReviews})`;
      if (totalFaqs > 0) return `FAQ (${totalFaqs})`;
      return "Reviews & FAQ";
    }
    if (t === "alumni" && totalAlumni > 0) return `Alumni (${totalAlumni})`;
    if (t === "rankings") return "Rankings";
    return t.charAt(0).toUpperCase() + t.slice(1);
  };

  //  Ranking helpers 
  const isRealRank = (v: any) =>
    v !== null &&
    v !== undefined &&
    v !== "" &&
    v !== 0 &&
    String(v).toLowerCase() !== "n/a" &&
    String(v).toLowerCase() !== "not applicable" &&
    String(v).toLowerCase() !== "null";

  const isRealValue = (v: any): boolean => {
    if (v === null || v === undefined) return false;
    const clean = String(v).trim().toLowerCase();
    return clean !== '' && !['n/a', 'na', 'null', 'none', 'undefined', '-', '-1', '-1.0'].includes(clean);
  };

  const genderMalePercent =
    Number(
      genderRatio3Yr?.male_percentage ??
      activeCollegeData?.student_history?.student_gender_ratio?.male_percent ??
      activeCollegeData?.student_gender_ratio?.male_percentage ??
      0
    );
  const genderFemalePercent =
    Number(
      genderRatio3Yr?.female_percentage ??
      activeCollegeData?.student_history?.student_gender_ratio?.female_percent ??
      activeCollegeData?.student_gender_ratio?.female_percentage ??
      0
    );
  const hasGenderData = genderMalePercent > 0 && genderFemalePercent > 0;

  // 
  // RENDER
  // 
  return (
    <div className="college-details-page">
      {/*  Hero  */}
      <section className="hero-section">
        <div className="hero-content">
          <Link href="/" className="back-link">
            ← Back to Home
          </Link>
          <h1 className="college-name">
            {formatCollegeOfficialName(activeCollegeData.college_name) || "College details"}
            {activeCollegeData.approval_status === "fetching" && (
              <span className="live-badge">
                <span className="pulse"></span> LIVE SYNCING
              </span>
            )}
          </h1>
          <p className="college-location">
            {[activeCollegeData.location, activeCollegeData.country]
              .filter((value) => isRealValue(value))
              .join(", ") || "Location not published"}
          </p>
          <p className="college-summary">
            {(() => {
              const fullText = (activeCollegeData.summary || activeCollegeData.about || "").trim();
              if (!fullText) return "Institutional overview is not available yet.";
              const cleaned = fullText.replace(/\s+/g, " ");
              const sentences = cleaned.match(/[^.!?]+[.!?]+(\s|$)/g);
              if (sentences && sentences.length >= 2) {
                return (sentences[0] + sentences[1]).trim();
              }
              if (sentences && sentences.length === 1) {
                return sentences[0].trim();
              }
              return cleaned.length > 200 ? cleaned.slice(0, 200) + "..." : cleaned;
            })()}
          </p>

          {scrapingStatus && (
            <div className="scraping-progress">
              <div className="progress-info">
                <span className="progress-text">
                  {scrapingStatus === "fetching"
                    ? "Initializing Scrapers..."
                    : scrapingStatus === "phase1_complete"
                      ? "Core Data Extracted"
                      : scrapingStatus === "section_complete"
                        ? `Updating ${lastUpdatedSection ?? "data"}...`
                        : "Scraping detailed info..."}
                </span>
                <div className="mini-spinner"></div>
              </div>
            </div>
          )}

          {/* Background update badge — shown while pipeline runs after navigation */}
          {isUpdatingBackground && (
            <div
              style={{
                display: "inline-flex",
                alignItems: "center",
                gap: 8,
                padding: "6px 16px",
                borderRadius: 20,
                marginTop: 8,
                background: "rgba(154,49,151,0.1)",
                border: "1px solid rgba(154,49,151,0.3)",
                fontSize: 13,
                color: "#9a3197",
                fontWeight: 500,
              }}
            >
              <span
                style={{
                  width: 8,
                  height: 8,
                  borderRadius: "50%",
                  background: "#9a3197",
                  display: "inline-block",
                  animation: "pulse 1.2s infinite",
                }}
              />
               Updating data in background… this page will refresh
              automatically.
            </div>
          )}
          {backgroundUpdateDone && (
            <div
              style={{
                display: "inline-flex",
                alignItems: "center",
                gap: 8,
                padding: "6px 16px",
                borderRadius: 20,
                marginTop: 8,
                background: "rgba(34,197,94,0.1)",
                border: "1px solid rgba(34,197,94,0.3)",
                fontSize: 13,
                color: "#16a34a",
                fontWeight: 500,
              }}
            >
               Data updated successfully!
            </div>
          )}

          {/* Quick Stats Bar */}
          <div className="quick-stats">
            {(() => {
              const isNotMinusOne = (val: any): boolean => {
                if (val === null || val === undefined) return false;
                const s = String(val).trim();
                return (
                  s !== "-1" &&
                  s !== "-1.0" &&
                  s !== "" &&
                  s !== "null" &&
                  s !== "undefined"
                );
              };

              const formatStatValue = (val: any, label: string) => {
                if (val === null || val === undefined) return "";
                let s = String(val).trim();
                if (s.endsWith("%")) return s;
                if (
                  label.toLowerCase().includes("percent") &&
                  !s.endsWith("%")
                ) {
                  return `${s}%`;
                }
                const num = Number(s.replace(/,/g, ""));
                if (!isNaN(num)) {
                  return num.toLocaleString("en-IN");
                }
                return s;
              };

              const rawStats = [
                {
                  label: "Total Students",
                  value:
                    activeCollegeData.student_statistics_detail?.total_enrollment ||
                    activeCollegeData.student_history
                      ?.student_count_comparison_last_3_years?.[0]
                      ?.total_enrolled ||
                    getStat("Total students"),
                  icon: "‍",
                },
                {
                  label: "UG Students",
                  value:
                    activeCollegeData.student_statistics_detail?.ug_students ||
                    activeCollegeData.student_history
                      ?.student_count_comparison_last_3_years?.[0]?.ug ||
                    getStat("UG Students"),
                  icon: "",
                },
                {
                  label: "PG Students",
                  value:
                    activeCollegeData.student_statistics_detail?.pg_students ||
                    activeCollegeData.student_history
                      ?.student_count_comparison_last_3_years?.[0]?.pg ||
                    getStat("PG Students"),
                  icon: "",
                },
                {
                  label: "PhD Students",
                  value:
                    activeCollegeData.student_statistics_detail?.phd_students ||
                    activeCollegeData.student_history
                      ?.student_count_comparison_last_3_years?.[0]?.phd ||
                    getStat("PhD Students"),
                  icon: "",
                },
                {
                  label: "Total Faculty",
                  value:
                    activeCollegeData.faculty_staff_detail?.total_faculty ||
                    activeCollegeData.faculty_staff ||
                    getStat("Total Faculty") ||
                    getStat("Faculty"),
                  icon: "‍",
                },
                {
                  label: "PhD Faculty",
                  value:
                    activeCollegeData.faculty_staff_detail?.phd_faculty_percent ||
                    getStat("PhD Faculty Percentage"),
                  icon: "",
                },
                {
                  label: "International",
                  value:
                    activeCollegeData.student_history?.international_students
                      ?.total_count || activeCollegeData.international_students,
                  icon: "",
                },
                {
                  label: "UG Courses",
                  value:
                    ugCourses.length ||
                    activeCollegeData.student_statistics_detail?.total_ug_courses,
                  icon: "",
                },
              ];

              const cardsToRender: {
                label: string;
                value: any;
                icon: string;
              }[] = [];

              rawStats.forEach((stat) => {
                if (
                  isNotMinusOne(stat.value) &&
                  stat.value !== 0 &&
                  stat.value !== "0"
                ) {
                  cardsToRender.push({
                    label: stat.label,
                    value: formatStatValue(stat.value, stat.label),
                    icon: stat.icon,
                  });
                }
              });

              if (currentRankings.length > 0) {
                currentRankings.forEach((r) => {
                  if (r.rank !== null && isNotMinusOne(r.rank)) {
                    const smart = smartHeadline(r.rank ?? r.rank_band);
                    cardsToRender.push({
                      label: `${r.ranking_body} ${r.ranking_category ? `(${r.ranking_category})` : ""}`,
                      value: smart?.main ?? `#${r.rank}`,
                      icon: "",
                    });
                  }
                });
              } else {
                const rk = activeCollegeData.rankings || {};
                const legacyRanks = [
                  { label: "QS World", value: rk.qs_world ?? rk.qs_world_rank, icon: "" },
                  { label: "THE World", value: rk.the_world ?? rk.the_world_rank, icon: "" },
                  {
                    label: "National Rank",
                    value: rk.national_rank,
                    icon: "",
                  },
                  { label: "State Rank", value: rk.state_rank, icon: "" },
                ];
                legacyRanks.forEach((card) => {
                  if (isRealRank(card.value) && isNotMinusOne(card.value)) {
                    const smart = smartHeadline(card.value);
                    cardsToRender.push({
                      ...card,
                      value: smart?.main ?? card.value,
                    });
                  }
                });
              }

              return cardsToRender.map((card, idx) => {
                const valStr = String(card.value || "");
                // Numeric ranks/scores can stay large. Anything with words
                // (e.g. "1st in Argentina (THE World University Rankings
                // 2026)") needs a much smaller font so every card can be
                // vertically centred in the blue stat strip.
                const hasWords = /[a-z]/i.test(valStr);
                const isLong = valStr.length > 25;
                const isMedium = valStr.length > 12;
                const valueStyle: React.CSSProperties = hasWords
                  ? {
                      fontSize: isLong ? 12 : 13,
                      lineHeight: 1.35,
                      fontWeight: 600,
                      wordBreak: "break-word",
                      textAlign: "center",
                    }
                  : isMedium
                    ? { fontSize: 16, lineHeight: 1.25, textAlign: "center" }
                    : { textAlign: "center" };
                return (
                  <div
                    className="stat-card"
                    key={`stat-card-${idx}`}
                    style={isLong ? { minWidth: "200px", maxWidth: "340px", padding: "10px 14px" } : {}}
                  >
                    <span className="stat-icon">{card.icon}</span>
                    <span className="stat-value" style={valueStyle}>
                      {card.value}
                    </span>
                    <span className="stat-label">{card.label}</span>
                  </div>
                );
              });
            })()}
          </div>
        </div>
      </section>

      {/*  Tabs  */}
      <div className="tabs-container">
        <div className="tabs">
          {allTabs.map((tab) => (
            <button
              key={tab}
              className={`tab ${activeTab === tab ? "active" : ""}`}
              onClick={() => {
                setActiveTab(tab);
                window.location.hash = tab;
              }}
            >
              {tabLabel(tab)}
            </button>
          ))}
        </div>
      </div>

      {/*  Main content  */}
      <main className="main-content">
        {/* 
                    OVERVIEW TAB
                 */}
        {activeTab === "overview" && (
          <div className="tab-content">
            {!sectionStatuses.overview && !activeCollegeData.about && !activeCollegeData.summary && (
              <div style={{
                background: '#f8fafc',
                border: '1px solid #e2e8f0',
                borderRadius: '12px',
                padding: '24px',
                marginBottom: '24px',
                display: 'flex',
                alignItems: 'center',
                gap: '16px'
              }}>
                <div className="loading-spinner" style={{ width: '24px', height: '24px', border: '3px solid #e2e8f0', borderTop: '3px solid #3b82f6', borderRadius: '50%', animation: 'spin 1s linear infinite' }}></div>
                <div>
                  <h4 style={{ margin: 0, fontSize: '15px', color: '#1e293b', fontWeight: 600 }}>Extracting Overview & Institutional Profile...</h4>
                  <p style={{ margin: '4px 0 0 0', fontSize: '13px', color: '#64748b' }}>Scraping official leadership, vision, and campus identity in the background. Please wait.</p>
                </div>
              </div>
            )}
            {/* About & Institutional Summary */}
            <section className="content-section">
              <h2 className="section-title">
                About {formatCollegeOfficialName(activeCollegeData.college_name)}
              </h2>
              <p className="about-text">
                {activeCollegeData.about ||
                  activeCollegeData.summary ||
                  "Institutional overview is not available yet."}
              </p>

              {/* Key Institutional Highlights */}
              {((activeCollegeData as any).key_highlights?.length > 0 || (activeCollegeData as any).overview?.institutional_summary?.key_highlights?.length > 0) && (
                <div style={{ marginTop: '16px' }}>
                  <h4 style={{ fontSize: '15px', fontWeight: 600, color: '#334155', marginBottom: '8px' }}>
                    Key Institutional Highlights
                  </h4>
                  <ul style={{ listStyleType: 'disc', paddingLeft: '20px', color: '#4b5563', lineHeight: 1.6, fontSize: '14px' }}>
                    {((activeCollegeData as any).key_highlights || (activeCollegeData as any).overview?.institutional_summary?.key_highlights || []).map((hl: string, idx: number) => (
                      <li key={idx} style={{ marginBottom: '6px' }}>{hl}</li>
                    ))}
                  </ul>
                </div>
              )}
            </section>

            {/* Vision & Mission / Motto */}
            {(() => {
              const vm = (activeCollegeData as any).vision_mission || (activeCollegeData as any).overview?.institutional_identity || {};
              const motto = (activeCollegeData as any).motto_or_vision || vm.motto_or_vision || "";
              const mission = vm.mission || "";
              const vision = vm.vision || "";
              const values = Array.isArray(vm.core_values) ? vm.core_values : [];
              if (!motto && !mission && !vision && values.length === 0) return null;
              return (
                <section className="content-section">
                  <h2 className="section-title"> Vision &amp; Mission</h2>
                  <div style={{ background: '#f8fafc', borderLeft: '4px solid #1e3a8a', padding: '14px 18px', borderRadius: '4px', fontSize: '14px', color: '#334155', lineHeight: 1.6 }}>
                    {motto && <p style={{ margin: '0 0 10px', fontStyle: 'italic', fontWeight: 600 }}>&ldquo;{motto}&rdquo;</p>}
                    {vision && <p style={{ margin: '0 0 10px' }}><strong>Vision: </strong>{vision}</p>}
                    {mission && <p style={{ margin: 0 }}><strong>Mission: </strong>{mission}</p>}
                    {values.length > 0 && (
                      <p style={{ margin: '10px 0 0' }}><strong>Core values: </strong>{values.join(', ')}</p>
                    )}
                  </div>
                </section>
              );
            })()}

            {/* Quick Facts */}
            {(activeCollegeData.established ||
              activeCollegeData.institution_type ||
              activeCollegeData.campus_area ||
              activeCollegeData.website ||
              (activeCollegeData.accreditations &&
                activeCollegeData.accreditations.length > 0) ||
              (activeCollegeData.affiliations &&
                activeCollegeData.affiliations.length > 0) ||
              activeCollegeData.recognition ||
              (activeCollegeData as any).overview?.institutional_identity) && (
              <section className="content-section">
                <h2 className="section-title"> Quick Facts</h2>
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>Detail</th>
                      <th>Value</th>
                    </tr>
                  </thead>
                  <tbody>
                    {activeCollegeData.established || (activeCollegeData as any).overview?.institutional_identity?.established_year ? (
                      <tr>
                        <td>Established</td>
                        <td>{activeCollegeData.established || (activeCollegeData as any).overview?.institutional_identity?.established_year}</td>
                      </tr>
                    ) : null}
                    {((activeCollegeData as any).course_counts) ? (() => {
                      const cc = (activeCollegeData as any).course_counts;
                      const parts: string[] = [];
                      if (cc.total_courses != null) parts.push(`${cc.total_courses} total`);
                      if (cc.total_ug_courses != null) parts.push(`${cc.total_ug_courses} UG`);
                      if (cc.total_pg_courses != null) parts.push(`${cc.total_pg_courses} PG`);
                      if (cc.total_phd_courses != null) parts.push(`${cc.total_phd_courses} PhD`);
                      if (parts.length === 0) return null;
                      return (
                        <tr>
                          <td>Courses</td>
                          <td>{parts.join(' · ')}</td>
                        </tr>
                      );
                    })() : null}
                    {activeCollegeData.institution_type || (activeCollegeData as any).overview?.institutional_identity?.institution_type ? (
                      <tr>
                        <td>Institution Type</td>
                        <td>{activeCollegeData.institution_type || (activeCollegeData as any).overview?.institutional_identity?.institution_type}</td>
                      </tr>
                    ) : null}
                    {(activeCollegeData as any).campus_type || (activeCollegeData as any).overview?.institutional_identity?.campus_type ? (
                      <tr>
                        <td>Campus Type</td>
                        <td>{(activeCollegeData as any).campus_type || (activeCollegeData as any).overview?.institutional_identity?.campus_type}</td>
                      </tr>
                    ) : null}
                    {activeCollegeData.campus_area ? (
                      <tr>
                        <td>Campus Area</td>
                        <td>{activeCollegeData.campus_area}</td>
                      </tr>
                    ) : null}
                    {activeCollegeData.recognition ? (
                      <tr>
                        <td>Recognition</td>
                        <td>{activeCollegeData.recognition}</td>
                      </tr>
                    ) : null}
                    {((activeCollegeData as any).overview?.institutional_identity?.approvals_and_recognitions?.length > 0) ? (
                      <tr>
                        <td>Approvals & Recognitions</td>
                        <td>
                          {((activeCollegeData as any).overview.institutional_identity.approvals_and_recognitions as string[]).join(", ")}
                        </td>
                      </tr>
                    ) : null}
                    {activeCollegeData.accreditations &&
                    activeCollegeData.accreditations.length > 0 ? (
                      <tr>
                        <td>Accreditations</td>
                        <td>
                          {activeCollegeData.accreditations
                            .map(
                              (a: any) =>
                                `${a.body}${a.grade ? ` (${a.grade})` : ""}${a.year ? ` - ${a.year}` : ""}`,
                            )
                            .join(", ")}
                        </td>
                      </tr>
                    ) : ((activeCollegeData as any).overview?.institutional_identity?.primary_accreditations?.length > 0) ? (
                      <tr>
                        <td>Accreditations</td>
                        <td>
                          {((activeCollegeData as any).overview.institutional_identity.primary_accreditations as any[])
                            .map((a: any) => `${a.body}${a.grade ? ` (${a.grade})` : ""}${a.cgpa ? ` [CGPA ${a.cgpa}]` : ""}`)
                            .join(", ")}
                        </td>
                      </tr>
                    ) : null}
                    {activeCollegeData.affiliations &&
                    activeCollegeData.affiliations.length > 0 ? (
                      <tr>
                        <td>Affiliations</td>
                        <td>
                          {Array.isArray(activeCollegeData.affiliations)
                            ? activeCollegeData.affiliations.join(", ")
                            : activeCollegeData.affiliations}
                        </td>
                      </tr>
                    ) : (activeCollegeData as any).overview?.institutional_identity?.affiliating_university ? (
                      <tr>
                        <td>Affiliating University</td>
                        <td>{(activeCollegeData as any).overview.institutional_identity.affiliating_university}</td>
                      </tr>
                    ) : null}
                    {activeCollegeData.website || (activeCollegeData as any).overview?.institutional_identity?.website ? (
                      <tr>
                        <td>Website</td>
                        <td>
                          {(() => {
                            const site = activeCollegeData.website || (activeCollegeData as any).overview?.institutional_identity?.website;
                            const fullUrl = site.startsWith("http") ? site : `https://${site}`;
                            return (
                              <a
                                href={fullUrl}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="source-link"
                              >
                                Go to Website →
                              </a>
                            );
                          })()}
                        </td>
                      </tr>
                    ) : null}
                  </tbody>
                </table>
              </section>
            )}

            {/* Executive Leadership & Governance */}
            {((activeCollegeData as any).overview?.executive_leadership || (activeCollegeData as any).executive_leadership) && (() => {
              const lead = (activeCollegeData as any).overview?.executive_leadership || (activeCollegeData as any).executive_leadership;
              const hasChancellor = lead.chancellor_or_chairperson && lead.chancellor_or_chairperson.trim().length > 0;
              const hasVC = lead.vice_chancellor_or_principal && lead.vice_chancellor_or_principal.trim().length > 0;
              const officials = lead.key_officials || [];
              if (!hasChancellor && !hasVC && officials.length === 0) return null;
              return (
                <section className="content-section">
                  <h2 className="section-title"> Executive Leadership</h2>
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>Designation / Role</th>
                        <th>Name</th>
                      </tr>
                    </thead>
                    <tbody>
                      {hasChancellor && (
                        <tr>
                          <td>Chancellor / Chairperson</td>
                          <td><strong>{lead.chancellor_or_chairperson}</strong></td>
                        </tr>
                      )}
                      {hasVC && (
                        <tr>
                          <td>Vice Chancellor / Principal</td>
                          <td><strong>{lead.vice_chancellor_or_principal}</strong></td>
                        </tr>
                      )}
                      {officials.map((off: any, idx: number) => (
                        <tr key={idx}>
                          <td>{off.designation}</td>
                          <td>{off.name}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </section>
              );
            })()}

            {/* Statistics of College (interactive charts) */}
            <StatisticsOfCollege
              studentStatistics={activeCollegeData.student_statistics_detail}
              facultyStaff={activeCollegeData.faculty_staff_detail}
              collegeName={formatCollegeOfficialName(activeCollegeData.college_name)}
              ugCount={ugCourses.length || activeCollegeData.ug_programs?.length || 0}
              pgCount={pgCourses.length || activeCollegeData.pg_programs?.length || 0}
              phdCount={phdCourses.length || activeCollegeData.phd_programs?.length || 0}
            />

            {/* Student Demographics (rich 3-year table from student_statistics.json) */}
            {studentDemographics.length > 0 && (
              <section className="content-section">
                <h2 className="section-title">
                   Student Demographics (3-Year Trend)
                </h2>
                {genderRatio3Yr && (
                  <p style={{ marginBottom: 12, color: "#555", fontSize: 14 }}>
                    <strong>Gender Ratio (3-yr avg):</strong>{" "}
                    {genderRatio3Yr.male_percentage.toFixed(1)}% Male /{" "}
                    {genderRatio3Yr.female_percentage.toFixed(1)}% Female
                  </p>
                )}
                <div style={{ overflowX: "auto" }}>
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>Year</th>
                        <th>Total</th>
                        <th>UG Total</th>
                        <th>UG Male</th>
                        <th>UG Female</th>
                        <th>PG Total</th>
                        <th>PG Male</th>
                        <th>PG Female</th>
                        <th>PhD Total</th>
                        <th>PhD Male</th>
                        <th>PhD Female</th>
                      </tr>
                    </thead>
                    <tbody>
                      {studentDemographics.map((d, idx) => (
                        <tr key={idx}>
                          <td>{d.year}</td>
                          <td>{d.total_students?.toLocaleString() || "-"}</td>
                          <td>
                            {d.undergraduate_students?.total?.toLocaleString() ||
                              "-"}
                          </td>
                          <td>
                            {d.undergraduate_students?.male?.toLocaleString() ||
                              "-"}
                          </td>
                          <td>
                            {d.undergraduate_students?.female?.toLocaleString() ||
                              "-"}
                          </td>
                          <td>
                            {d.postgraduate_students?.total?.toLocaleString() ||
                              "-"}
                          </td>
                          <td>
                            {d.postgraduate_students?.male?.toLocaleString() ||
                              "-"}
                          </td>
                          <td>
                            {d.postgraduate_students?.female?.toLocaleString() ||
                              "-"}
                          </td>
                          <td>
                            {d.phd_students?.total?.toLocaleString() || "-"}
                          </td>
                          <td>
                            {d.phd_students?.male?.toLocaleString() || "-"}
                          </td>
                          <td>
                            {d.phd_students?.female?.toLocaleString() || "-"}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </section>
            )}

            {/* Student History fallback (from normalized.json) */}
            {studentDemographics.length === 0 &&
              activeCollegeData.student_history
                ?.student_count_comparison_last_3_years &&
              activeCollegeData.student_history.student_count_comparison_last_3_years
                .length > 0 && (
                <section className="content-section">
                  <h2 className="section-title">
                     Student Enrollment Trends
                  </h2>
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>Year</th>
                        <th>Total Enrolled</th>
                        <th>UG</th>
                        <th>PG</th>
                        <th>PhD</th>
                      </tr>
                    </thead>
                    <tbody>
                      {activeCollegeData.student_history.student_count_comparison_last_3_years.map(
                        (entry: any, idx: number) => (
                          <tr key={idx}>
                            <td>{entry.year}</td>
                            <td>
                              {entry.total_enrolled
                                ? entry.total_enrolled.toLocaleString()
                                : "-"}
                            </td>
                            <td>
                              {entry.ug ? entry.ug.toLocaleString() : "-"}
                            </td>
                            <td>
                              {entry.pg ? entry.pg.toLocaleString() : "-"}
                            </td>
                            <td>
                              {entry.phd ? entry.phd.toLocaleString() : "-"}
                            </td>
                          </tr>
                        ),
                      )}
                    </tbody>
                  </table>
                </section>
              )}

            {/* Student Statistics & 3-Year Trend History */}
            {(() => {
              // Ensure studentHistory has fallback 3-year trend data from student_statistics_detail or student_demographics if empty
              const sh = activeCollegeData.student_history || {};
              let comparisonList = (sh as any).student_count_comparison_last_3_years;

              if (!comparisonList || !Array.isArray(comparisonList) || comparisonList.length === 0) {
                // The scraper stores the year-by-year demographics in
                // student_statistics.data.student_demographics; map it to the
                // shape the chart/table component expects.
                const dem = (activeCollegeData as any).student_statistics?.data?.student_demographics;
                const hist = Array.isArray(dem?.demographics_history_3yr) ? dem.demographics_history_3yr : [];
                if (hist.length > 0) {
                  comparisonList = hist
                    .filter((h: any) => h && typeof h.year === 'number')
                    .map((h: any) => ({
                      year: h.year,
                      total_enrolled: h.total_students ?? ((h.undergraduate_students || 0) + (h.postgraduate_students || 0) + (h.phd_researchers || 0)),
                      ug: h.undergraduate_students ?? null,
                      pg: h.postgraduate_students ?? null,
                      phd: h.phd_researchers ?? null,
                    }))
                    .sort((a: any, b: any) => a.year - b.year);
                }
              }
              if (!comparisonList || !Array.isArray(comparisonList) || comparisonList.length === 0) {
                const sd = activeCollegeData.student_statistics_detail || (activeCollegeData as any).overview?.key_stats || {};
                const tot = sd.total_enrollment || sd.total_students || 0;
                if (tot > 0) {
                  const ug = sd.ug_students || null;
                  const pg = sd.pg_students || null;
                  const phd = sd.phd_students || null;
                  comparisonList = [
                    { year: new Date().getFullYear(), total_enrolled: tot, ug: ug, pg: pg, phd: phd },
                  ];
                } else {
                  comparisonList = [];
                }
              }

              const enrichedHistory = {
                ...sh,
                student_count_comparison_last_3_years: comparisonList,
              };

              return (
                <StudentStatistics
                  studentHistory={enrichedHistory}
                  collegeName={formatCollegeOfficialName(activeCollegeData.college_name)}
                />
              );
            })()}

            {/* Gender Distribution Chart */}
            <section className="content-section">
              <h2 className="section-title"> Gender Distribution</h2>
              <div className="charts-grid">
                <div className="chart-card">
                  <h3>
                    Gender Distribution{genderRatio3Yr ? " (3-yr avg)" : ""}
                  </h3>
                  <div className="chart-wrapper">
                    <canvas id="genderChart"></canvas>
                    <div className="chart-center-text">
                      <span className="center-value">
                        {(
                          genderRatio3Yr?.female_percentage ||
                          activeCollegeData.student_history?.student_gender_ratio
                            ?.female_percent ||
                          activeCollegeData.student_gender_ratio?.female_percentage ||
                          0
                        ).toFixed(1)}
                        %
                      </span>
                      <span className="center-label">Female</span>
                    </div>
                  </div>
                  <div className="chart-legend">
                    <span className="legend-item">
                      <span className="dot male"></span> Male (
                      {(
                        genderRatio3Yr?.male_percentage ||
                        activeCollegeData.student_history?.student_gender_ratio
                          ?.male_percent ||
                        activeCollegeData.student_gender_ratio?.male_percentage ||
                        0
                      ).toFixed(1)}
                      %)
                    </span>
                    <span className="legend-item">
                      <span className="dot female"></span> Female (
                      {(
                        genderRatio3Yr?.female_percentage ||
                        activeCollegeData.student_history?.student_gender_ratio
                          ?.female_percent ||
                        activeCollegeData.student_gender_ratio?.female_percentage ||
                        0
                      ).toFixed(1)}
                      %)
                    </span>
                  </div>
                </div>
              </div>
            </section>

            {/* Faculty & Staff */}
            {(activeCollegeData.faculty_staff_detail || (activeCollegeData as any).overview?.faculty_and_academic_staff) &&
              ((activeCollegeData.faculty_staff_detail?.total_faculty || 0) > 0 ||
                (activeCollegeData.faculty_staff_detail?.student_faculty_ratio || 0) > 0 ||
                (activeCollegeData as any).overview?.faculty_and_academic_staff?.total_faculty) && (
                <section className="content-section">
                  <h2 className="section-title">‍ Faculty & Staff</h2>
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>Detail</th>
                        <th>Value</th>
                      </tr>
                    </thead>
                    <tbody>
                      {activeCollegeData.faculty_staff_detail?.total_faculty || (activeCollegeData as any).overview?.faculty_and_academic_staff?.total_faculty ? (
                        <tr>
                          <td>Total Faculty</td>
                          <td>
                            {(activeCollegeData.faculty_staff_detail?.total_faculty || (activeCollegeData as any).overview?.faculty_and_academic_staff?.total_faculty).toLocaleString()}
                          </td>
                        </tr>
                      ) : null}
                      {activeCollegeData.faculty_staff_detail?.student_faculty_ratio || (activeCollegeData as any).overview?.faculty_and_academic_staff?.student_faculty_ratio ? (
                        <tr>
                          <td>Student : Faculty Ratio</td>
                          <td>
                            {String(activeCollegeData.faculty_staff_detail?.student_faculty_ratio || (activeCollegeData as any).overview?.faculty_and_academic_staff?.student_faculty_ratio).includes(":")
                              ? (activeCollegeData.faculty_staff_detail?.student_faculty_ratio || (activeCollegeData as any).overview?.faculty_and_academic_staff?.student_faculty_ratio)
                              : `${activeCollegeData.faculty_staff_detail?.student_faculty_ratio || (activeCollegeData as any).overview?.faculty_and_academic_staff?.student_faculty_ratio}:1`}
                          </td>
                        </tr>
                      ) : null}
                      {activeCollegeData.faculty_staff_detail?.phd_faculty_percent || (activeCollegeData as any).overview?.faculty_and_academic_staff?.phd_holding_faculty_percent ? (
                        <tr>
                          <td>PhD Faculty</td>
                          <td>
                            {activeCollegeData.faculty_staff_detail?.phd_faculty_percent || (activeCollegeData as any).overview?.faculty_and_academic_staff?.phd_holding_faculty_percent}%
                          </td>
                        </tr>
                      ) : null}
                    </tbody>
                  </table>
                </section>
              )}

            {/* Contact Info */}
            {(activeCollegeData.contact_info || (activeCollegeData as any).overview?.contact_details) && (
              <section className="content-section">
                <h2 className="section-title"> Contact Information</h2>
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>Type</th>
                      <th>Details</th>
                    </tr>
                  </thead>
                  <tbody>
                    {activeCollegeData.contact_info?.phone || (activeCollegeData as any).overview?.contact_details?.phone_numbers?.length > 0 ? (
                      <tr>
                        <td>Phone</td>
                        <td>{activeCollegeData.contact_info?.phone || ((activeCollegeData as any).overview?.contact_details?.phone_numbers as string[]).join(", ")}</td>
                      </tr>
                    ) : null}
                    {activeCollegeData.contact_info?.email || (activeCollegeData as any).overview?.contact_details?.general_email || (activeCollegeData as any).overview?.contact_details?.admissions_email ? (
                      <tr>
                        <td>Email</td>
                        <td>
                          {(() => {
                            const em = activeCollegeData.contact_info?.email || (activeCollegeData as any).overview?.contact_details?.general_email || (activeCollegeData as any).overview?.contact_details?.admissions_email;
                            return <a href={`mailto:${em}`}>{em}</a>;
                          })()}
                        </td>
                      </tr>
                    ) : null}
                    {activeCollegeData.contact_info?.address || (activeCollegeData as any).overview?.institutional_identity?.location?.address ? (
                      <tr>
                        <td>Address</td>
                        <td>{activeCollegeData.contact_info?.address || (activeCollegeData as any).overview?.institutional_identity?.location?.address}</td>
                      </tr>
                    ) : null}
                  </tbody>
                </table>
              </section>
            )}

            {/* Legacy additional_details fallback */}
            {(!activeCollegeData.rankings ||
              !Object.values(activeCollegeData.rankings).some((v) => v)) &&
              activeCollegeData.additional_details?.length > 0 && (
                <section className="content-section">
                  <h2 className="section-title"> Additional Details</h2>
                  <div className="details-grid">
                    {activeCollegeData.additional_details.map((detail: any, idx: number) => (
                      <div className="detail-card" key={idx}>
                        <span className="detail-label">{detail.category}</span>
                        <span className="detail-value">
                          {formatValue(detail.value)}
                        </span>
                      </div>
                    ))}
                  </div>
                </section>
              )}

            {/* Verified Data Sources (Rendered at the bottom for every college) */}
            {(() => {
              const overviewSources: Array<{ title: string; type: string; url: string }> = [];
              const seenUrls = new Set<string>();

              const addSource = (title?: string, type?: string, url?: string) => {
                if (!url || typeof url !== "string" || !url.trim()) return;
                const cleanUrl = url.trim();
                if (seenUrls.has(cleanUrl)) return;
                seenUrls.add(cleanUrl);
                overviewSources.push({
                  title: title && title.trim() ? title.trim() : "Official Institutional Portal",
                  type: type && type.trim() ? type.trim() : "Institutional Record",
                  url: cleanUrl.startsWith("http") ? cleanUrl : `https://${cleanUrl}`,
                });
              };

              // 1. Direct overview sources
              const oSources = (activeCollegeData as any).overview?.data_sources || (activeCollegeData as any).data_sources;
              if (Array.isArray(oSources)) {
                oSources.forEach((s: any) => {
                  if (typeof s === "string") addSource(s, "Official Registry", s);
                  else if (s && typeof s === "object") addSource(s.title, s.type, s.url);
                });
              }

              // 2. State dataSources
              if (Array.isArray(dataSources)) {
                dataSources.forEach((s: any) => {
                  if (typeof s === "string") addSource(s, "Institutional Source", s);
                  else if (s && typeof s === "object") addSource(s.title, s.type, s.url);
                });
              }

              // 3. activeCollegeData.sources
              if (Array.isArray((activeCollegeData as any).sources)) {
                (activeCollegeData as any).sources.forEach((s: any, idx: number) => {
                  if (typeof s === "string") addSource(`Official Source #${idx + 1}`, "Government / University Record", s);
                  else if (s && typeof s === "object") addSource(s.title || `Official Source #${idx + 1}`, s.type, s.url);
                });
              }

              // 4. Placements & Rankings sources
              const pSources = activeCollegeData.placements?.data_sources;
              if (Array.isArray(pSources)) {
                pSources.forEach((s: any) => addSource(s.title, s.type || "Placement Statistics", s.url));
              }
              const rSources = activeCollegeData.rankings?.data_sources;
              if (Array.isArray(rSources)) {
                rSources.forEach((s: any) => addSource(s.title, s.type || "Ranking Disclosure", s.url));
              }

              // 5. Official College Website as fallback or essential anchor
              const website = activeCollegeData.website || (activeCollegeData as any).overview?.institutional_identity?.website;
              if (website) {
                addSource(`${formatCollegeOfficialName(activeCollegeData.college_name)} Official Portal`, "Primary Website", website);
              }

              // If still empty (extremely rare fallback)
              if (overviewSources.length === 0) {
                addSource("National Institutional Verification Registry", "Institutional Record", "https://www.nirfindia.org");
              }

              return (
                <section className="content-section">
                  <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 16 }}>
                    <FileText style={{ width: 18, height: 18, color: "var(--primary, #9a3197)" }} />
                    <h2 className="section-title" style={{ margin: 0 }}>
                      Verified Data Sources & Official Disclosures
                    </h2>
                  </div>
                  <table className="data-table sources-table">
                    <thead>
                      <tr>
                        <th>Document / Source Title</th>
                        <th>Category / Type</th>
                        <th>Official Verification Link</th>
                      </tr>
                    </thead>
                    <tbody>
                      {overviewSources.map((src, idx) => (
                        <tr key={src.url || idx}>
                          <td>
                            <strong>{src.title}</strong>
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
                              {src.type}
                            </span>
                          </td>
                          <td>
                            {(() => {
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
                            })()}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </section>
              );
            })()}
          </div>
        )}

        {/* 
                    RANKINGS TAB
                 */}
        {activeTab === "rankings" && (
          <div className="tab-content">
            {(() => {
              const liveRk = (activeCollegeData as any).rankings || {};

              const firstRank = (body: RegExp, category?: RegExp) => {
                const row: any = (currentRankings || []).find((r: any) => {
                  const bodyOk = body.test(String(r?.ranking_body || ""));
                  const catOk = !category || category.test(String(r?.ranking_category || ""));
                  return bodyOk && catOk;
                });
                if (!row) return null;
                return row.rank !== undefined && row.rank !== null && row.rank !== ""
                  ? `#${row.rank}`
                  : row.rank_band || null;
              };

              const adaptedRankings = {
                ...liveRk,
                latest_year: liveRk.latest_year || new Date().getFullYear(),
                qs_world_rank:
                  liveRk.qs_world_rank ||
                  liveRk.qs_world ||
                  firstRank(/QS/i, /world/i),
                the_world_rank:
                  liveRk.the_world_rank ||
                  liveRk.the_world ||
                  firstRank(/THE/i),
                national_rank: liveRk.national_rank || firstRank(/THE/i, /national/i),
                state_rank: liveRk.state_rank,
                ranking_summary: liveRk.ranking_summary || liveRk.summary,
                five_year_ranking_path:
                  liveRk.five_year_ranking_path ||
                  liveRk.ranking_history_5_year ||
                  null,
                department_rankings:
                  liveRk.department_rankings ||
                  liveRk.subject_rankings ||
                  null,
                research_citations: liveRk.research_citations,
                global_footprint: liveRk.global_footprint,
                data_sources: liveRk.data_sources?.length
                  ? liveRk.data_sources
                  : dataSources,
                derivedRankingHistory5Year,
                derivedRankingBreakdown,
                allNirfTrend,
                liveAccredBodies,
              };

              return (
                <RankingStatistics
                  rankings={adaptedRankings}
                  country={activeCollegeData.country}
                />
              );
            })()}
          </div>
        )}

        {/* 
                    PROGRAMS TAB
                 */}
        {activeTab === "programs" && (
          <ProgramsTab
            college={collegeData}
            ugCourses={ugCourses}
            pgCourses={pgCourses}
            phdCourses={phdCourses}
            onlineCourses={onlineCourses}
            additionalCourses={additionalCourses}
          />
        )}

        {/* 
                    ADMISSIONS TAB
                 */}
        {activeTab === "admissions" && (
          <AdmissionsTab admissions={admissions} college={collegeData} />
        )}

        {/* 
                    DEPARTMENTS TAB
                 */}
        {activeTab === "departments" && (
          <DepartmentsTab
            college={collegeData as any}
            richDepartments={richDepartments}
            departmentsFile={departmentsFile}
          />
        )}

        {/* 
                    PLACEMENTS TAB
                 */}
        {activeTab === "placements" && (
          <PlacementsTab college={activeCollegeData} />
        )}

        {/* 
                    FEES TAB
                 */}
        {activeTab === "fees" && (
          <FeesTab
            college={activeCollegeData}
            programsCount={(activeCollegeData.ug_programs?.length || 0) + (activeCollegeData.pg_programs?.length || 0)}
            departmentsCount={activeCollegeData.departments?.length || 0}
          />
        )}

        {/* 
                    SCHOLARSHIPS TAB
                 */}
        {activeTab === "scholarships" && (
          <div className="tab-content">
            <Scholarships
              scholarshipItems={deepseekScholarships.length ? deepseekScholarships : scholarshipItems}
              collegeName={activeCollegeData.college_name}
              website={activeCollegeData.website}
            />
          </div>
        )}

        {/* 
                    CAMPUS TAB
                 */}
        {activeTab === "campus" && (
          <div className="tab-content">
            <CampusLifeView
              campusData={dsCampus(activeCollegeData) || campusDataState || (activeCollegeData as any)?.campus || (activeCollegeData as any)?.raw_data?.campus || (activeCollegeData as any)?.campus_life || (activeCollegeData as any)?.raw_data?.campus_life || (activeCollegeData as any)?.infrastructure_accommodations || (activeCollegeData as any)?.raw_data?.infrastructure_accommodations}
              collegeName={activeCollegeData?.college_name}
            />
          </div>
        )}

        {/* 
                    EVENTS TAB
                 */}
        {activeTab === "events" && (
          <div className="tab-content">
            <section className="content-section">
              <h2 className="section-title"> Events & Activities</h2>
              {eventsList.length > 0 ? (
                <div
                  style={{
                    display: "grid",
                    gridTemplateColumns:
                      "repeat(auto-fill, minmax(280px, 1fr))",
                    gap: 16,
                  }}
                >
                  {eventsList.map((ev, idx) => {
                    const typeBg = ev.type?.toLowerCase().includes("cultural")
                      ? "#fef3c7"
                      : ev.type?.toLowerCase().includes("sport")
                        ? "#dcfce7"
                        : "#e0f2fe";
                    const typeColor = ev.type
                      ?.toLowerCase()
                      .includes("cultural")
                      ? "#92400e"
                      : ev.type?.toLowerCase().includes("sport")
                        ? "#166534"
                        : "#0369a1";
                    const eventTitle = ev.title || ev.name || "Unnamed Event";
                    const eventDate =
                      ev.month_or_date || ev.start_date || ev.start_time;
                    return (
                      <div
                        key={ev.event_id || idx}
                        className="facility-card"
                        style={{
                          padding: 16,
                          display: "flex",
                          flexDirection: "column",
                          justifyContent: "space-between",
                        }}
                      >
                        <div>
                          <div
                            style={{
                              display: "flex",
                              justifyContent: "space-between",
                              alignItems: "flex-start",
                              marginBottom: 8,
                            }}
                          >
                            <h4
                              style={{
                                margin: 0,
                                fontSize: 15,
                                fontWeight: 600,
                                flex: 1,
                                color: "#070642",
                              }}
                            >
                              {eventTitle}
                            </h4>
                            {ev.type && (
                              <span
                                style={{
                                  fontSize: 11,
                                  background: typeBg,
                                  color: typeColor,
                                  borderRadius: 4,
                                  padding: "2px 7px",
                                  marginLeft: 8,
                                  whiteSpace: "nowrap",
                                }}
                              >
                                {ev.type}
                              </span>
                            )}
                          </div>
                          {ev.month_or_date &&
                          ev.month_or_date !== "not_available" ? (
                            <p
                              style={{
                                fontSize: 12,
                                margin: "0 0 6px",
                                color: "#666",
                              }}
                            >
                               {ev.month_or_date}
                            </p>
                          ) : ev.start_date || ev.start_time ? (
                            <p
                              style={{
                                fontSize: 12,
                                margin: "0 0 6px",
                                color: "#666",
                              }}
                            >
                              {" "}
                              {new Date(
                                ev.start_date || ev.start_time || "",
                              ).toLocaleDateString("en-US", {
                                month: "short",
                                day: "numeric",
                                year: "numeric",
                              })}
                            </p>
                          ) : null}
                          {ev.description &&
                            ev.description !== "not_available" && (
                              <p
                                style={{
                                  fontSize: 13,
                                  margin: 0,
                                  color: "#444",
                                  lineHeight: 1.5,
                                }}
                              >
                                {ev.description}
                              </p>
                            )}
                        </div>
                        {ev.registration_link && (
                          <div style={{ marginTop: 12 }}>
                            <a
                              href={ev.registration_link}
                              target="_blank"
                              rel="noopener noreferrer"
                              style={{
                                display: "inline-flex",
                                alignItems: "center",
                                gap: 4,
                                fontSize: 12,
                                color: "#0284c7",
                                textDecoration: "none",
                                fontWeight: "600",
                              }}
                            >
                               Register / Info
                            </a>
                          </div>
                        )}
                      </div>
                    );
                  })}
                </div>
              ) : (
                <p className="no-data">No events data available</p>
              )}
            </section>
          </div>
        )}

        {/* 
                    REVIEWS & FAQ TAB
                 */}
        {activeTab === "reviews" && (
          <div
            className="tab-content"
            style={{ display: "flex", flexDirection: "column", gap: 30 }}
          >
            {/* FAQs */}
            <section className="content-section">
              <h2 className="section-title"> Frequently Asked Questions</h2>
              {faqList.length > 0 ? (
                <div
                  style={{ display: "flex", flexDirection: "column", gap: 16 }}
                >
                  {faqList.map((faq, idx) => (
                    <div
                      key={faq.faq_id || idx}
                      className="facility-card"
                      style={{
                        padding: "24px 28px",
                        borderRadius: 12,
                        borderLeft: "4px solid var(--primary)",
                      }}
                    >
                      <h4
                        style={{
                          margin: "0 0 10px 0",
                          fontSize: 16,
                          fontWeight: 700,
                          color: "var(--secondary)",
                        }}
                      >
                        Q: {faq.question}
                      </h4>
                      <p
                        style={{
                          fontSize: 14,
                          margin: 0,
                          color: "#475569",
                          lineHeight: 1.7,
                        }}
                      >
                        {faq.answer}
                      </p>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="no-data">
                  No FAQs available for this institution
                </p>
              )}
            </section>

            {/* Student Reviews */}
            <section className="content-section">
              <h2 className="section-title"> Student Reviews & Feedback</h2>
              {reviewsList.length > 0 ? (
                <div
                  style={{ display: "flex", flexDirection: "column", gap: 16 }}
                >
                  {reviewsList.map((rev, idx) => (
                    <div
                      key={rev.review_id || idx}
                      className="facility-card"
                      style={{ padding: 20 }}
                    >
                      <div
                        style={{
                          display: "flex",
                          justifyContent: "space-between",
                          alignItems: "center",
                          marginBottom: 10,
                        }}
                      >
                        <h4
                          style={{
                            margin: 0,
                            fontSize: 16,
                            fontWeight: 600,
                            color: "#1e293b",
                          }}
                        >
                          {" "}
                          {rev.author ||
                            rev.reviewer_name ||
                            "Anonymous Student"}
                        </h4>
                        {(rev.rating || rev.review_rating) && (
                          <span
                            style={{
                              fontSize: 14,
                              color: "#eab308",
                              fontWeight: 600,
                            }}
                          >
                            {"".repeat(rev.rating || rev.review_rating)}
                          </span>
                        )}
                      </div>
                      <p
                        style={{
                          fontSize: 14,
                          margin: "0 0 12px",
                          color: "#334155",
                          lineHeight: 1.6,
                        }}
                      >
                        "{rev.comment || rev.review_text}"
                      </p>
                      {rev.date && (
                        <p
                          style={{ fontSize: 12, color: "#64748b", margin: 0 }}
                        >
                          Date: {rev.date}
                        </p>
                      )}
                      {rev.keywords && rev.keywords.length > 0 && (
                        <div
                          style={{
                            display: "flex",
                            flexWrap: "wrap",
                            gap: 6,
                            marginTop: 10,
                          }}
                        >
                          {rev.keywords.map((kw: string, i: number) => (
                            <span
                              key={i}
                              className="recruiter-chip"
                              style={{
                                fontSize: 11,
                                background: "#f1f5f9",
                                color: "#475569",
                              }}
                            >
                              # {kw}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              ) : (
                <p className="no-data">No reviews available</p>
              )}
            </section>
          </div>
        )}

        {/* 
                    ALUMNI TAB
                 */}
        {activeTab === "alumni" && (
          <div className="tab-content">
            <section className="content-section">
              <h2 className="section-title">
                 Notable Alumni & Famous Graduates
              </h2>
              {alumniList.length > 0 ? (
                <div
                  style={{
                    display: "grid",
                    gridTemplateColumns:
                      "repeat(auto-fill, minmax(280px, 1fr))",
                    gap: 20,
                  }}
                >
                  {alumniList.map((alm, idx) => (
                    <div
                      key={alm.alumni_id || idx}
                      className="facility-card"
                      style={{
                        padding: 24,
                        borderRadius: 12,
                        borderTop: "4px solid var(--secondary)",
                        display: "flex",
                        flexDirection: "column",
                        gap: 10,
                      }}
                    >
                      <h4
                        style={{
                          margin: 0,
                          fontSize: 18,
                          fontWeight: 700,
                          color: "var(--secondary)",
                        }}
                      >
                         {alm.name}
                      </h4>
                      {alm.graduation_year && (
                        <span
                          style={{
                            fontSize: 12,
                            color: "var(--primary)",
                            fontWeight: 600,
                          }}
                        >
                          Class of {alm.graduation_year}
                        </span>
                      )}
                      <p
                        style={{
                          fontSize: 14,
                          margin: 0,
                          color: "#475569",
                          lineHeight: 1.6,
                        }}
                      >
                        {alm.notability ||
                          alm.description ||
                          "Distinguished Alumnus"}
                      </p>
                      {alm.keywords && alm.keywords.length > 0 && (
                        <div
                          style={{
                            display: "flex",
                            flexWrap: "wrap",
                            gap: 6,
                            marginTop: 10,
                          }}
                        >
                          {alm.keywords.map((kw: string, i: number) => (
                            <span
                              key={i}
                              className="recruiter-chip"
                              style={{
                                fontSize: 11,
                                background: "#f1f5f9",
                                color: "#475569",
                              }}
                            >
                              {kw}
                            </span>
                          ))}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              ) : (activeCollegeData.student_history?.notable_faculty?.length ?? 0) >
                0 ? (
                <div>
                  <p className="no-data" style={{ marginBottom: 20 }}>
                    No direct alumni records available. Showing notable members
                    of the institution:
                  </p>
                  <div
                    style={{
                      display: "grid",
                      gridTemplateColumns:
                        "repeat(auto-fill, minmax(280px, 1fr))",
                      gap: 20,
                    }}
                  >
                    {activeCollegeData.student_history?.notable_faculty?.map(
                      (fac: any, idx: number) => (
                        <div
                          key={idx}
                          className="facility-card"
                          style={{ padding: 24 }}
                        >
                          <h4
                            style={{
                              margin: 0,
                              fontSize: 16,
                              fontWeight: 600,
                              color: "var(--secondary)",
                            }}
                          >
                             {fac}
                          </h4>
                        </div>
                      ),
                    )}
                  </div>
                </div>
              ) : (
                <p className="no-data">
                  No alumni or legacy record found for this institution.
                </p>
              )}
            </section>
          </div>
        )}

        {/* Data Sources */}
        {activeCollegeData.sources && activeCollegeData.sources.length > 0 && (
          <section className="content-section sources-section">
            <h2 className="section-title"> Data Sources</h2>
            <div className="sources-list">
              {activeCollegeData.sources.map((source: any, idx: number) => (
                <a
                  key={source || idx}
                  href={source}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="source-link"
                  style={{ display: "inline-flex", alignItems: "center", gap: "6px" }}
                >
                  Go to Link →
                </a>
              ))}
            </div>
          </section>
        )}

        {/* Year-wise edition history (7-year data stored by the course-search pipeline) */}
        {(activeTab === "overview"
          ? [
              { section: "overview", label: "Overview Edition History" },
              { section: "student_statistics", label: "Student Statistics Edition History" },
            ]
          : activeTab === "admissions"
            ? [{ section: "admissions", label: "Admissions Edition History" }]
            : activeTab === "campus"
              ? [{ section: "campus", label: "Campus Edition History" }]
              : activeTab === "fees"
                ? [{ section: "fees", label: "Fees Edition History" }]
                : activeTab === "rankings"
                    ? [{ section: "rankings", label: "Rankings Edition History" }]
                    : []
        ).map((item) => (
          <SectionHistory
            key={item.section}
            collegeName={activeCollegeData.college_name}
            country={activeCollegeData.country}
            section={item.section}
            label={item.label}
          />
        ))}
      </main>

      {/*  Footer  */}
      <footer className="college-page-footer">
        <button onClick={() => router.push("/")} className="back-home-btn">
          ← Return to Home
        </button>
      </footer>
    </div>
  );
}
