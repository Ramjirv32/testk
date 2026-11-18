/**
 * Universal Data Adapter for College Data
 * Normalizes 14 backend JSON files (Ground Truth + Enriched Portals)
 * into a unified CollegeData object for the Next.js University frontend.
 */

export interface NormalizedCollegeData {
  college_name: string;
  short_name: string;
  established: number | string;
  institution_type: string;
  country: string;
  location: string;
  website: string;
  about: string;
  summary: string;
  short_summary: string;
  executive_highlights: Array<{ label: string; value: string; icon?: string; highlight?: boolean }>;
  campus_area: string;
  contact_info: any;
  accreditations: Array<{ body: string; grade?: string; year?: string }>;
  affiliations: string[];
  sources: string[];
  faculty_staff: number;
  total_enrollment: number;
  ug_students: number;
  pg_students: number;
  phd_students: number;
  placement_percentage: string;
  median_salary: string;

  // Placements detail
  placements_detail: {
    year: number;
    highest_package: number;
    average_package: number;
    median_package: number;
    package_currency: string;
    placement_rate_percent: number;
    total_students_placed: number;
    total_companies_visited: number;
    total_recruiters: number;
    metric_sources: {
      highest_package: string;
      average_package: string;
      median_package: string;
      placement_rate: string;
      students_placed: string;
      companies_visited: string;
      recruiters?: string;
    };
    graduate_outcomes_note: string;
    placement_highlights: string;
    official_report?: {
      highest_package: number | null;
      highest_package_display: string;
      placement_rate_percent: number | null;
      course_wise_packages?: Record<string, string>;
      source: string;
      source_url?: string;
    };
    shiksha_report?: {
      batch_year: number;
      highest_package: number | null;
      highest_package_display: string;
      average_package: number | null;
      average_package_display: string;
      median_package: number | null;
      median_package_display: string;
      placement_rate_percent: number | null;
      source: string;
      source_url?: string;
    };
    nirf_c360_report?: {
      median_salary: number | null;
      median_salary_display: string;
      students_placed: number | null;
      graduated_students: number | null;
      placement_rate_percent: number | null;
      source: string;
      source_url?: string;
    };
    conflicting_reports_summary: Array<{
      source: string;
      metric: string;
      value: string;
      cohort: string;
      source_url?: string;
    }>;
  };
  placement_comparison_3yr: Array<{
    year: number;
    average_package: number;
    highest_package?: number;
    employment_rate_percent: number;
    package_currency: string;
  }>;
  top_recruiters_list: Array<{
    company: string;
    highest_package?: string;
    students_placed?: number;
  }>;

  // Fees detail
  fees_detail: {
    UG: { per_year: string; total_course: string; currency: string };
    PG: { per_year: string; total_course: string; currency: string };
    PhD: { per_year: string; total_course: string; currency: string };
    hostel_per_year: string;
    ug_yearly_min?: number;
    ug_yearly_max?: number;
    pg_yearly_min?: number;
    pg_yearly_max?: number;
    fees_note?: string;
    fees_by_year?: any[];
  };
  fees_by_year_trend: Array<{
    year: string;
    program_type: string;
    per_year_local: string;
    total_course_local: string;
    hostel_per_year_local: string;
    currency: string;
  }>;
  fees_structure_chart: Array<{
    year: number;
    UG: { per_year: number; total_course?: number; currency?: string };
    PG: { per_year: number; total_course?: number; currency?: string };
    PhD?: { per_year: number; total_course?: number; currency?: string };
    hostel_per_year?: number;
  }>;

  // Rankings
  rankings: {
    nirf_latest?: string;
    nirf_previous?: string;
    qs_world?: string;
    the_world?: string;
    national_rank?: string;
    state_rank?: string;
    student_rating?: string;
  };
  current_rankings_list: Array<{
    ranking_body: string;
    ranking_category: string;
    year: number;
    rank: number | null;
    rank_band: string | null;
    score: number | null;
    status: string;
  }>;
  rankings_history_5yr: Array<{
    year: number;
    ranking_body: string;
    ranking_category: string;
    rank?: number | null;
    rank_band: string | null;
    score?: number | null;
  }>;

  // Scholarships
  scholarships_list: Array<{
    scholarship_id: string;
    name: string;
    amount: string | number | null;
    currency: string;
    type: string;
    coverage: string;
    eligibility: string;
    keywords?: string[];
  }>;

  // Admissions
  admissions_detail?: any;

  // Facilities
  facilities_clean: {
    libraries: string[];
    labs: string[];
    sports_facilities: string[];
    hostels: Array<{ name: string; type: string; facilities: string[] }>;
    dining_options: string[];
    transport_details: string[];
  };

  student_statistics_detail: {
    total_enrollment: number;
    ug_students: number;
    pg_students: number;
    phd_students: number;
    annual_intake: number;
    male_percent: number;
    female_percent: number;
    total_ug_courses: number;
    total_pg_courses: number;
    total_phd_courses: number;
  };
  faculty_staff_detail: {
    total_faculty: number;
    phd_faculty_percent: number;
  };
  student_history: {
    student_count_comparison_last_3_years: Array<{
      year: number;
      total_enrolled: number;
      ug: number;
      pg: number;
      phd: number;
    }>;
  };
  reviews: Array<{
    author: string;
    rating: string;
    review_text: string;
    date: string;
    batch: string;
    course: string;
    source: string;
  }>;
  overall_rating: string;
  rating_breakdown: {
    infrastructure?: string;
    academics?: string;
    placements?: string;
    value_for_money?: string;
    campus_life?: string;
  };
  sources_verified: string[];
}

function cleanVal(v: any): any {
  if (v === null || v === undefined) return null;
  const s = String(v).trim();
  if (["-1", "-1.0", "n/a", "na", "null", "none", "undefined", ""].includes(s.toLowerCase())) {
    return null;
  }
  return v;
}

function parseNum(v: any, fallback = 0): number {
  if (v === null || v === undefined) return fallback;
  const s = String(v).replace(/[^0-9.]/g, "");
  const num = parseFloat(s);
  return isNaN(num) ? fallback : num;
}

const PLACEHOLDER = /^(n\/?a|na|null|none|undefined|-1(\.0)?|not\s+(specified|available|provided).*|details\s+not\s+provided.*|unknown|tbd)$/i;

function isBlank(v: any): boolean {
  if (v === null || v === undefined) return true;
  if (typeof v === "number") return !isFinite(v) || v <= 0;
  if (typeof v === "boolean") return true;
  const s = String(v).trim();
  return s === "" || PLACEHOLDER.test(s);
}

function pickStr(...vals: any[]): string {
  for (const v of vals) {
    if (Array.isArray(v)) {
      const joined = v.filter((x) => !isBlank(x)).map((x) => String(x).trim()).join(", ");
      if (joined) return joined;
      continue;
    }
    if (!isBlank(v)) return String(v).trim();
  }
  return "";
}

function asArray(v: any): any[] {
  if (Array.isArray(v)) return v;
  if (v && typeof v === "object") {
    for (const key of ["courses", "data", "items", "facilities", "scholarships", "admissions", "departments", "list", "records"]) {
      if (Array.isArray(v[key])) return v[key];
    }
  }
  return [];
}

/** Prefer the dedicated section file, while filling blanks from merged and
 * portal documents. Arrays are unioned so alternate source records survive. */
function mergeAvailableData(primary: any, fallback: any): any {
  if (primary === null || primary === undefined || primary === "") return fallback;
  if (fallback === null || fallback === undefined || fallback === "") return primary;
  if (Array.isArray(primary) && Array.isArray(fallback)) {
    const seen = new Set<string>();
    return [...primary, ...fallback].filter((item) => {
      const key = JSON.stringify(item);
      if (seen.has(key)) return false;
      seen.add(key);
      return true;
    });
  }
  if (Array.isArray(primary)) return primary.length ? primary : fallback;
  if (Array.isArray(fallback)) return fallback.length ? fallback : primary;
  if (typeof primary === "object" && typeof fallback === "object") {
    const merged: Record<string, any> = { ...fallback, ...primary };
    for (const key of Object.keys(fallback)) {
      if (key in primary) merged[key] = mergeAvailableData(primary[key], fallback[key]);
    }
    return merged;
  }
  return isBlank(primary) ? fallback : primary;
}

function moneyValues(v: any): number[] {
  if (isBlank(v)) return [];
  if (typeof v === "number") return [Math.round(v)];
  const s = String(v);
  const out: number[] = [];
  const re = /(?:([£$€₹]|rs\.?|inr|usd|gbp|eur)\s*)?(\d[\d,]*(?:\.\d+)?)\s*(lpa|lakhs?|lacs?|l|crores?|cr|k|thousand)?/gi;
  let m: RegExpExecArray | null;
  while ((m = re.exec(s)) !== null) {
    const hasCurrency = Boolean(m[1]);
    const hasUnit = Boolean(m[3]);
    const raw = m[2];
    const hasSeparator = /[.,]/.test(raw);
    const n = parseFloat(raw.replace(/,/g, ""));
    if (!isFinite(n) || n <= 0) continue;
    const unit = (m[3] || "").toLowerCase();
    let mult = 1;
    if (unit === "lpa" || unit === "lakh" || unit === "lakhs" || unit === "lac" || unit === "lacs" || unit === "l") mult = 100000;
    else if (unit === "crore" || unit === "crores" || unit === "cr") mult = 10000000;
    else if (unit === "k" || unit === "thousand") mult = 1000;

    const trailing = s.slice(re.lastIndex, re.lastIndex + 10).trim().toLowerCase();
    const looksLikeYear = !hasCurrency && !hasUnit && !hasSeparator && Number.isInteger(n) && n >= 1900 && n <= 2100;
    const looksLikeCount = /^(%|credit|module|student|month|acre|sq|seat|year)/.test(trailing);
    const tooSmall = !hasCurrency && !hasUnit && !hasSeparator && n < 1000;
    if (looksLikeYear || looksLikeCount || tooSmall) continue;

    out.push(Math.round(n * mult));
  }
  return out;
}

function moneyFirst(...vals: any[]): number {
  for (const v of vals) {
    const nums = moneyValues(v);
    if (nums.length) return Math.min(...nums);
  }
  return 0;
}

function moneyMax(...vals: any[]): number {
  for (const v of vals) {
    const nums = moneyValues(v);
    if (nums.length) return Math.max(...nums);
  }
  return 0;
}

function parseScore(v: any): number | null {
  if (isBlank(v)) return null;
  const first = String(v).split(/[-–—]/)[0];
  const n = parseNum(first);
  return n > 0 ? n : null;
}

function parseRate(v: any): number {
  if (isBlank(v)) return 0;
  const m = String(v).match(/(\d+(?:\.\d+)?)\s*%/);
  if (m) return parseFloat(m[1]);
  const n = parseNum(v);
  return n > 0 && n <= 100 ? n : 0;
}

function detectCurrency(...vals: any[]): string {
  const s = vals.map((v) => (isBlank(v) ? "" : String(v))).join(" ");
  if (!s.trim()) return "";
  if (/(usd|us\$|\$)/i.test(s)) return "USD";
  if (/(gbp|£)/i.test(s)) return "GBP";
  if (/(eur|€)/i.test(s)) return "EUR";
  if (/(inr|₹|lpa|lakh|lac|rs\.?\s|rupees)/i.test(s)) return "INR";
  return "";
}

function formatMoney(n: number, currency: string): string {
  if (!n || n <= 0) return "";
  const symbol = currency === "INR" ? "₹" : currency === "USD" ? "$" : currency === "GBP" ? "£" : currency === "EUR" ? "€" : "";
  if (currency === "INR" || currency === "") {
    if (n >= 10000000) return `${symbol}${(n / 10000000).toFixed(2)} Cr`;
    if (n >= 100000) return `${symbol}${(n / 100000).toFixed(2)} LPA`;
    return `${symbol}${n.toLocaleString("en-IN")}`;
  }
  return `${symbol}${n.toLocaleString()}`;
}

function trendSeries(arr: any): Array<{ year: number; value: number }> {
  if (!Array.isArray(arr)) return [];
  return arr
    .map((e: any) => ({ year: parseNum(e?.year), value: parseNum(e?.value) }))
    .filter((e) => e.value > 0)
    .sort((a, b) => a.year - b.year);
}

function latestTrend(arr: any): number {
  const s = trendSeries(arr);
  return s.length ? s[s.length - 1].value : 0;
}

function trendByYear(arr: any): Map<number, number> {
  const map = new Map<number, number>();
  trendSeries(arr).forEach((e) => {
    if (e.year > 0) map.set(e.year, e.value);
  });
  return map;
}

function latestYearIn(node: any, depth = 3): number {
  if (!node || typeof node !== "object" || depth < 0) return 0;
  let max = 0;
  if (Array.isArray(node)) {
    node.forEach((e) => {
      const y = parseNum(e?.year);
      if (y > max) max = y;
      const nested = latestYearIn(e, depth - 1);
      if (nested > max) max = nested;
    });
    return max;
  }
  Object.values(node).forEach((v) => {
    const y = latestYearIn(v, depth - 1);
    if (y > max) max = y;
  });
  return max;
}

function findNumericByKey(obj: any, re: RegExp, depth = 2): number {
  if (!obj || typeof obj !== "object" || depth < 0) return 0;
  for (const [k, v] of Object.entries(obj)) {
    if (re.test(k)) {
      const n = parseNum(v);
      if (n > 0) return n;
    }
    if (v && typeof v === "object" && !Array.isArray(v)) {
      const n = findNumericByKey(v, re, depth - 1);
      if (n > 0) return n;
    }
  }
  return 0;
}

type DegreeLevel = "UG" | "PG" | "PhD" | "";

function degreeLevelFromName(name: any): DegreeLevel {
  const n = String(name ?? "").trim();
  if (!n) return "";
  if (/\bph\.?\s?d\b/i.test(n) || /^(d\.?phil|doctora)/i.test(n)) return "PhD";
  if (/^(m\.?\s?(e|tech|sc|ca|arch|plan|com|b\.?a)\b|master|mba|pgdm|post\s?graduate)/i.test(n)) return "PG";
  if (/^(b\.?\s?(e|tech|sc|arch|com|plan|ca|ed|a)\b|bachelor|undergraduate)/i.test(n)) return "UG";
  return "";
}

function levelOf(c: any): DegreeLevel {
  const lvl = String(c?.degree_level || c?.level || c?.program_level || "").toLowerCase();
  if (/phd|doctor/.test(lvl)) return "PhD";
  if (/^(pg|post|master)/.test(lvl)) return "PG";
  if (/^(ug|under|bachelor)/.test(lvl)) return "UG";
  return degreeLevelFromName(c?.canonical_name || c?.course_name || c?.name || c?.title || c?.base_course);
}

function sumIntake(list: any[]): number {
  return list.reduce((acc, c) => {
    const o = c?.official || c;
    return acc + parseNum(o?.intake ?? o?.seats ?? c?.intake ?? c?.seats);
  }, 0);
}

function parseRankValue(v: any): { rank: number | null; rank_band: string | null } {
  if (isBlank(v)) return { rank: null, rank_band: null };
  const s = String(v).replace(/\(\s*\d{4}\s*\)/g, " ").trim();
  const band = s.match(/#?\s*(\d+)\s*[-–—]\s*(\d+)/);
  if (band) return { rank: null, rank_band: `${band[1]}-${band[2]}` };
  if (/^\d{7,8}$/.test(s)) {
    const half = Math.floor(s.length / 2);
    const low = parseInt(s.slice(0, half), 10);
    const high = parseInt(s.slice(half), 10);
    if (low > 0 && high > low && high - low <= 2000) {
      return { rank: null, rank_band: `${low}-${high}` };
    }
  }
  const single = s.match(/#?\s*=?\s*(\d+)/);
  if (single) return { rank: parseInt(single[1], 10), rank_band: null };
  return { rank: null, rank_band: s || null };
}

function rankYear(v: any): number {
  const s = String(v ?? "");
  const paren = s.match(/\(\s*(\d{4})\s*\)/);
  if (paren) return parseInt(paren[1], 10);
  const loose = s.match(/\b(19|20)\d{2}\b/g);
  return loose && loose.length ? parseInt(loose[loose.length - 1], 10) : 0;
}

type RankEntry = {
  ranking_body: string;
  ranking_category: string;
  year: number;
  rank: number | null;
  rank_band: string | null;
  score: number | null;
  status: string;
};

function rankDisplay(e?: RankEntry): string {
  if (!e) return "";
  if (e.rank_band) return e.rank_band;
  if (e.rank !== null && e.rank !== undefined) return String(e.rank);
  return "";
}

function dedupeRanks(list: RankEntry[]): RankEntry[] {
  const seen = new Set<string>();
  const out: RankEntry[] = [];
  list.forEach((e) => {
    if (!e.ranking_body && !e.ranking_category) return;
    const key = `${e.ranking_body}|${e.ranking_category}|${e.year}|${e.rank ?? ""}|${e.rank_band ?? ""}`.toLowerCase();
    if (seen.has(key)) return;
    seen.add(key);
    out.push(e);
  });
  return out.sort((a, b) => b.year - a.year);
}

function ranksFromCollegedunia(cd: any): RankEntry[] {
  const out: RankEntry[] = [];
  const map = cd?.rankings;
  if (!map || typeof map !== "object" || Array.isArray(map)) return out;
  Object.entries(map).forEach(([key, val]) => {
    if (isBlank(val)) return;
    const sep = key.indexOf("_");
    const body = sep > 0 ? key.slice(0, sep) : key;
    const category = sep > 0 ? key.slice(sep + 1) : "Overall";
    const { rank, rank_band } = parseRankValue(val);
    out.push({
      ranking_body: body,
      ranking_category: category,
      year: rankYear(val),
      rank,
      rank_band,
      score: null,
      status: "",
    });
  });
  return out;
}

function ranksFromShiksha(sh: any): RankEntry[] {
  const out: RankEntry[] = [];
  asArray(sh?.rankings?.course_wise_rankings).forEach((r: any) => {
    const { rank, rank_band } = parseRankValue(r?.rank);
    out.push({
      ranking_body: pickStr(r?.agency, r?.ranking_body),
      ranking_category: pickStr(r?.category, r?.ranking_category, "Overall"),
      year: parseNum(r?.year),
      rank,
      rank_band,
      score: parseScore(r?.score),
      status: "",
    });
  });
  return out;
}

function ranksFromThe(th: any): RankEntry[] {
  const out: RankEntry[] = [];
  const push = (body: string, category: string, year: any, value: any, score: any) => {
    if (isBlank(value)) return;
    const { rank, rank_band } = parseRankValue(value);
    out.push({
      ranking_body: body,
      ranking_category: category,
      year: parseNum(year),
      rank,
      rank_band,
      score: parseScore(score),
      status: "",
    });
  };
  const latest = th?.the_rankings;
  if (latest && typeof latest === "object") {
    push("THE", pickStr(latest.ranking_edition, "World University Rankings"), latest.year, latest.world_rank, latest.overall_score);
  }
  asArray(th?.historical_rankings).forEach((h: any) => {
    push("THE", pickStr(h?.ranking_edition, "World University Rankings"), h?.year, h?.world_rank, h?.overall_score);
  });
  asArray(th?.impact_rankings?.historical_impact_rankings).forEach((h: any) => {
    push("THE", pickStr(h?.edition, "Impact Rankings"), h?.year, h?.overall_rank, h?.overall_score);
  });
  return out;
}

function ranksFromQs(q: any): RankEntry[] {
  const out: RankEntry[] = [];
  const value = pickStr(q?.rank, q?.rankings?.qs_world_rank, q?.qs_profile?.rank);
  if (!value) return out;
  const { rank, rank_band } = parseRankValue(value);
  out.push({
    ranking_body: "QS",
    ranking_category: "World University Rankings",
    year: parseNum(q?.ranking_year) || rankYear(value),
    rank,
    rank_band,
    score: parseScore(q?.score ?? q?.rankings?.overall_score),
    status: "",
  });
  return out;
}

function ranksFromRankingFile(source: any): RankEntry[] {
  const out: RankEntry[] = [];
  asArray(source?.rankings).forEach((group: any) => {
    const entries = Array.isArray(group?.rank) ? group.rank : [group];
    entries.forEach((entry: any) => {
      if (!entry || typeof entry !== "object") return;
      const value = entry.rank ?? entry.rank_band ?? group.rank;
      if (isBlank(value) || /unranked|not ranked/i.test(String(value))) return;
      const { rank, rank_band } = parseRankValue(value);
      if (rank === null && !rank_band) return;
      out.push({
        ranking_body: pickStr(entry.agency, entry.ranking_body, group.agency),
        ranking_category: pickStr(entry.category, entry.ranking_category, group.category, "Overall"),
        year: rankYear(entry.year) || rankYear(group.year),
        rank,
        rank_band,
        score: parseScore(entry.score ?? group.score),
        status: "",
      });
    });
  });
  return out;
}

function ranksFromArwu(source: any): RankEntry[] {
  const values = source?.arwu_rankings || {};
  const year = parseNum(source?.metadata?.year);
  return Object.entries(values).flatMap(([category, value]) => {
    if (isBlank(value) || /unranked|not ranked/i.test(String(value))) return [];
    const { rank, rank_band } = parseRankValue(value);
    if (rank === null && !rank_band) return [];
    return [{
      ranking_body: "ARWU",
      ranking_category: category.replace(/_/g, " "),
      year,
      rank,
      rank_band,
      score: parseScore(source?.scores_and_indicators?.total_score),
      status: "",
    }];
  });
}

function comparisonFromCourseWise(
  cwp: any,
  currency: string
): NormalizedCollegeData["placement_comparison_3yr"] {
  if (!cwp || typeof cwp !== "object" || Array.isArray(cwp)) return [];
  const byYear = new Map<
    number,
    { placed: number; total: number; salaryWeighted: number; salaryWeight: number; highest: number }
  >();

  Object.values(cwp).forEach((group: any) => {
    if (!group || typeof group !== "object" || Array.isArray(group)) return;
    const placedMap = trendByYear(group["Students Placed"]);
    const totalMap = trendByYear(group["Total Students"] ?? group["Eligible Students"]);
    const salaryMap = trendByYear(group["Median Salary"] ?? group["Average Salary"]);
    const highMap = trendByYear(group["Highest Salary"]);
    const years = new Set<number>([
      ...placedMap.keys(),
      ...totalMap.keys(),
      ...salaryMap.keys(),
      ...highMap.keys(),
    ]);

    years.forEach((year) => {
      const row =
        byYear.get(year) || { placed: 0, total: 0, salaryWeighted: 0, salaryWeight: 0, highest: 0 };
      const placed = placedMap.get(year) || 0;
      const salary = salaryMap.get(year) || 0;
      const highest = highMap.get(year) || 0;
      row.placed += placed;
      row.total += totalMap.get(year) || 0;
      if (salary > 0) {
        row.salaryWeighted += salary * (placed || 1);
        row.salaryWeight += placed || 1;
      }
      if (highest > row.highest) row.highest = highest;
      byYear.set(year, row);
    });
  });

  return Array.from(byYear.entries())
    .filter(([, r]) => r.placed > 0 || r.salaryWeight > 0)
    .sort((a, b) => b[0] - a[0])
    .slice(0, 3)
    .map(([year, r]) => ({
      year,
      average_package: r.salaryWeight > 0 ? Math.round(r.salaryWeighted / r.salaryWeight) : 0,
      highest_package: r.highest || undefined,
      employment_rate_percent: r.total > 0 ? Math.round((r.placed / r.total) * 10000) / 100 : 0,
      package_currency: currency,
    }));
}

function extractAffiliation(text: any): string {
  let val = String(text ?? "").replace(/\s+/g, " ").trim().slice(0, 70);
  const keyword = /\b(University|College|Institute|Board|Council|Trust|Academy|School|Vidyapeeth|Viswavidyalaya)\b/i.exec(val);
  if (keyword) {
    let end = keyword.index + keyword[0].length;
    const after = val.slice(end);
    const ofMatch = /^\s+of\s+([A-Z][A-Za-z.&'’\-]*(?:\s+(?:of\s+)?[A-Z][A-Za-z.&'’\-]*){0,3})/.exec(after);
    if (ofMatch) end += ofMatch[0].length;
    else {
      const placeMatch = /^\s*,\s*[A-Z][A-Za-z.'’\-]{2,30}/.exec(after);
      if (placeMatch) end += placeMatch[0].length;
    }
    val = val.slice(0, end);
  }
  return val.replace(/^(the|an?)\s+/i, "").trim();
}

function titleFromText(text: any, fallback = ""): string {
  const t = String(text ?? "").split(/[.\n]/)[0].replace(/\s+/g, " ").trim();
  if (!t) return fallback;
  return t.length > 70 ? `${t.slice(0, 67).trim()}…` : t;
}

export function normalizeCollegeData(
  files: Record<string, any>,
  fallbackName = ""
): Partial<NormalizedCollegeData> {
  const fullMerged = files["full_merged.json"] || {};
  const portals = files["portals.json"] || fullMerged.portals || {};
  const about = mergeAvailableData(files["about.json"], fullMerged.about) || {};
  const studentStats = mergeAvailableData(files["student_stats.json"], fullMerged.student_stats) || {};
  const coursesRaw = mergeAvailableData(files["courses.json"], fullMerged.courses) || [];
  const placements = mergeAvailableData(files["placements.json"], fullMerged.placements) || {};
  const collegedunia = mergeAvailableData(
    files["collegedunia.json"],
    mergeAvailableData(portals.collegedunia, fullMerged.collegedunia),
  ) || {};
  const shiksha = mergeAvailableData(
    files["shiksha_profile.json"],
    mergeAvailableData(portals.shiksha, fullMerged.shiksha_profile),
  ) || {};
  const qs = mergeAvailableData(files["qs.json"], mergeAvailableData(portals.qs, fullMerged.qs)) || {};
  const the = mergeAvailableData(files["the.json"], mergeAvailableData(portals.the, fullMerged.the)) || {};
  const arwu = mergeAvailableData(files["arwu.json"], mergeAvailableData(portals.arwu, fullMerged.arwu)) || {};
  const rankingsRaw = mergeAvailableData(files["rankings.json"], fullMerged.rankings) || {};
  const admissionsRaw = mergeAvailableData(files["admissions.json"], fullMerged.admissions) || {};
  const scholarshipsRaw = mergeAvailableData(files["scholarships.json"], fullMerged.scholarships) || [];
  const infraRaw = mergeAvailableData(files["infrastructure_accommodations.json"], fullMerged.infrastructure_accommodations) || [];

  const careers360 = studentStats.careers360 || {};
  const c360Stats = careers360.stats || {};
  const officialStats = studentStats.official_statistics || {};
  const qsStats = studentStats.qs?.stats || {};
  const shikshaPlacements = shiksha.placements || {};
  const cdPlacements = collegedunia.placements || {};
  const placementStats = placements.placement_statistics || {};
  const shikshaTrends = shikshaPlacements.institute_trends || {};
  const dataYear = parseNum(fullMerged.year) || 0;

  const coursesList: any[] = Array.isArray(coursesRaw)
    ? coursesRaw
    : Array.isArray(coursesRaw?.courses)
      ? coursesRaw.courses
      : ["ug_courses", "ug", "pg_courses", "pg", "phd_courses", "phd"].flatMap((k) => asArray(coursesRaw?.[k]));

  const ugCoursesList = coursesList.filter((c) => levelOf(c) === "UG");
  const pgCoursesList = coursesList.filter((c) => levelOf(c) === "PG");
  const phdCoursesList = coursesList.filter((c) => levelOf(c) === "PhD");

  // Prefer the dedicated degree-level scrape totals. The merged courses.json is
  // an enrichment union and can contain duplicate rows or non-program pages.
  const declaredCourseCount = (section: any): number | null => {
    const raw = section?.total_courses ?? section?.total_count;
    if (raw === null || raw === undefined || raw === "") return null;
    const count = Number(raw);
    return Number.isFinite(count) && count >= 0 ? count : null;
  };
  const uniqueCourseCount = (list: any[]): number => {
    const ignoredTitle = /^(not available|n\/a|na|log in\b|research facilities\b|people at\b|thrust areas\b|kpr merit scholarships\b|research scholarship\b|top\s+\d+%\s+scientist\b)/i;
    const names = new Set<string>();
    for (const course of list) {
      const title = pickStr(course?.canonical_name, course?.course_name, course?.title, course?.name, course?.base_course);
      if (!title || ignoredTitle.test(title) || /\(\s*\d+\s+courses?\s*\)/i.test(title)) continue;
      names.add(title.toLowerCase().replace(/[^a-z0-9]+/g, " ").trim());
    }
    return names.size;
  };
  const ugCourseCount = declaredCourseCount(files["ug.json"] || fullMerged.ug) ?? uniqueCourseCount(ugCoursesList);
  const pgCourseCount = declaredCourseCount(files["pg.json"] || fullMerged.pg) ?? uniqueCourseCount(pgCoursesList);
  // PhD section files often contain research-site pages rather than degree
  // programmes, so count only actual degree-level course records here.
  const phdCourseCount = uniqueCourseCount(phdCoursesList);

  // 1. College Name & Location
  const college_name =
    pickStr(
      about.university_name,
      about.institution_name,
      studentStats.university_name,
      fullMerged.institution_name,
      collegedunia.institution_name,
      shiksha.institution_name,
      the.institution_name,
      qs.institution_name,
      fallbackName
    ) || "";

  const location = pickStr(
    about.location,
    about.city_state_country,
    shiksha.location,
    collegedunia.location,
    the.location,
    qs.location,
    about.key_statistics?.location
  );

  const country = pickStr(
    about.country,
    studentStats.country,
    fullMerged.country,
    placements.country,
    collegedunia.key_facts?.country,
    about.key_facts?.country
  );

  const established = pickStr(
    c360Stats.established_year,
    about.established_year,
    about.key_statistics?.established_year,
    about.careers360_about?.key_facts?.established,
    about.collegedunia_about?.key_facts?.established,
    about.shiksha_about?.key_facts?.established,
    about.official_about?.key_facts?.established,
    about.times_higher_education_about?.key_facts?.established,
    collegedunia.key_facts?.established,
    the.key_facts?.established
  );

  const institution_type = pickStr(
    c360Stats.institution_type,
    about.key_statistics?.institution_type,
    about.usnews_about?.key_facts?.institution_type,
    shiksha.key_facts?.ownership,
    collegedunia.key_facts?.ownership,
    the.key_facts?.ownership
  );

  const campus_area = pickStr(
    c360Stats.campus_size,
    about.key_statistics?.campus_area,
    shiksha.key_facts?.campus_size,
    the.key_statistics?.campus_size
  );

  const website = pickStr(
    collegedunia.key_facts?.website,
    shiksha.contact_details?.website,
    the.key_facts?.website,
    the.website,
    about.website,
    qs.key_facts?.website
  );

  const short_name = pickStr(
    collegedunia.key_facts?.short_name,
    about.key_facts?.short_name,
    the.key_facts?.short_name,
    shiksha.key_facts?.short_name
  );

  // 2. Faculty & Enrolled Students
  const total_faculty =
    parseNum(c360Stats.faculty_count) ||
    parseNum(about.key_statistics?.total_faculty) ||
    parseNum(qsStats.faculty_staff) ||
    parseNum(the.key_statistics?.total_faculty) ||
    0;

  const total_students =
    parseNum(officialStats.total_students) ||
    parseNum(studentStats.consensus_total_students) ||
    parseNum(qsStats.total_students) ||
    parseNum(c360Stats.total_enrolment) ||
    parseNum(the.key_statistics?.fte_students) ||
    0;

  const phdRaw =
    findNumericByKey(officialStats, /^(phd|doctoral|research_scholar)[a-z_]*$/i) ||
    findNumericByKey(studentStats, /^(phd_students|doctoral_students|phd_enrolment|research_scholars)$/i);

  const qsTotalForPg = parseNum(qsStats.total_students) || total_students;
  const pgFromPercent =
    parseNum(qsStats.pg_students_percentage) > 0 && qsTotalForPg > 0
      ? Math.round((parseNum(qsStats.pg_students_percentage) / 100) * qsTotalForPg)
      : 0;

  const pgRaw =
    findNumericByKey(officialStats, /^(pg_students|post_?graduate_students|pg_enrolment)$/i) ||
    pgFromPercent ||
    0;

  const phd_students = phdRaw > 0 && total_students > 0
    ? Math.min(phdRaw, total_students)
    : phdRaw;
  const pg_students = pgRaw > 0 && total_students > 0
    ? Math.min(pgRaw, Math.max(0, total_students - phd_students))
    : pgRaw;
  const reportedUg = findNumericByKey(
    officialStats,
    /^(ug_students|undergraduate_students|ug_enrolment)$/i,
  );
  const ug_students = reportedUg > 0
    ? Math.min(reportedUg, Math.max(0, total_students - pg_students - phd_students))
    : pgRaw > 0 && phdRaw > 0 && total_students > 0
      ? Math.max(0, total_students - pg_students - phd_students)
      : 0;

  const annual_intake =
    parseNum(c360Stats.first_year_intake) ||
    parseNum(c360Stats.students_admitted) ||
    sumIntake(ugCoursesList);

  const femaleToMaleRatio = pickStr(
    the.key_statistics?.female_to_male_ratio,
    asArray(the.historical_rankings).slice(-1)[0]?.key_statistics?.female_to_male_ratio
  );
  const genderRatioRaw =
    femaleToMaleRatio ||
    pickStr(
      the.key_statistics?.male_to_female_ratio,
      about.key_statistics?.gender_ratio,
      shiksha.key_facts?.gender_ratio,
      collegedunia.key_facts?.gender_ratio
    );
  let male_percent = parseNum(c360Stats.male_percent) || parseNum(qsStats.male_percentage);
  let female_percent = parseNum(c360Stats.female_percent) || parseNum(qsStats.female_percentage);
  if (!male_percent && !female_percent && genderRatioRaw) {
    const parts = genderRatioRaw.match(/\d+(?:\.\d+)?/g);
    if (parts && parts.length >= 2) {
      const isFemaleFirst =
        Boolean(femaleToMaleRatio) || /^\s*\d+(?:\.\d+)?\s*f\b/i.test(genderRatioRaw) || /^female/i.test(genderRatioRaw);
      const first = parseFloat(parts[0]);
      const second = parseFloat(parts[1]);
      female_percent = isFemaleFirst ? first : second;
      male_percent = isFemaleFirst ? second : first;
    }
  }

  // 3. Placements Extraction (placements.json -> shiksha -> collegedunia -> careers360)
  // The highest package must consider the shiksha year series as well: its top-level
  // `highest_package` is often a stale edition (2.12 LPA) while the 2024 series row
  // carries the real 54 LPA offer.
  const highest_package_val = Math.max(
    moneyMax(
      placementStats.highest_package,
      placements.highest_package,
      shikshaPlacements.highest_package,
      cdPlacements.highest_package
    ),
    latestTrend(shikshaTrends["Highest Salary"]) || 0
  );

  const avg_package_val =
    moneyFirst(
      placementStats.average_package,
      placements.average_package,
      shikshaPlacements.average_package,
      cdPlacements.average_package
    ) ||
    latestTrend(shikshaTrends["Average Salary"]) ||
    0;

  const median_package_val =
    moneyFirst(
      placementStats.median_package,
      shikshaPlacements.median_package,
      cdPlacements.median_package,
      placements.median_package
    ) ||
    latestTrend(shikshaTrends["Median Salary"]) ||
    moneyFirst(c360Stats.median_salary) ||
    0;

  const placement_rate_val =
    parseRate(placementStats.overall_placement_rate) ||
    parseRate(placements.overall_placement_rate) ||
    parseRate(placements.placement_rate) ||
    parseRate(shikshaPlacements.placement_percentage) ||
    parseRate(cdPlacements.placement_rate) ||
    parseRate(c360Stats.placement_percentage) ||
    latestTrend(shikshaTrends["Placement Percentage"]) ||
    0;

  const students_placed_val =
    parseNum(placementStats.students_placed) ||
    parseNum(c360Stats.students_placed) ||
    latestTrend(shikshaTrends["Students Placed"]) ||
    0;

  const companies_visited_val =
    parseNum(placementStats.total_companies_visited) ||
    parseNum(placements.total_companies_visited) ||
    latestTrend(shikshaTrends["Companies Visited"]) ||
    0;

  const package_currency = detectCurrency(
    placementStats.highest_package,
    placements.highest_package,
    shikshaPlacements.highest_package,
    shikshaPlacements.average_package,
    cdPlacements.highest_package,
    cdPlacements.average_package,
    c360Stats.median_salary
  );

  const placement_year =
    parseNum(shikshaPlacements.batch_year) ||
    latestYearIn(shikshaPlacements.institute_trends) ||
    latestYearIn(shikshaPlacements.course_wise_placements) ||
    latestYearIn(placements.institute_trends) ||
    0;

  // Keep the origin visible when values from different portal editions are
  // combined into the summary cards. This avoids presenting mixed cohorts as
  // if they came from one report.
  const metric_sources = {
    highest_package: highest_package_val > 0 && moneyMax(placementStats.highest_package, placements.highest_package, shikshaPlacements.highest_package, cdPlacements.highest_package) >= (latestTrend(shikshaTrends["Highest Salary"]) || 0)
      ? (placementStats.highest_package || placements.highest_package ? "Official placement data" : shikshaPlacements.highest_package ? "Shiksha profile" : "Collegedunia profile")
      : highest_package_val > 0 ? "Shiksha placement trends" : "",
    average_package: avg_package_val > 0 && moneyFirst(placementStats.average_package, placements.average_package, shikshaPlacements.average_package, cdPlacements.average_package)
      ? (placementStats.average_package || placements.average_package ? "Official placement data" : shikshaPlacements.average_package ? "Shiksha profile" : "Collegedunia profile")
      : avg_package_val > 0 ? "Shiksha placement trends" : "",
    median_package: median_package_val > 0 && moneyFirst(placementStats.median_package, shikshaPlacements.median_package, cdPlacements.median_package, placements.median_package)
      ? (placementStats.median_package || placements.median_package ? "Official placement data" : shikshaPlacements.median_package ? "Shiksha profile" : "Collegedunia profile")
      : median_package_val > 0 ? (c360Stats.median_salary ? "Careers360 profile" : "Shiksha placement trends") : "",
    placement_rate: placement_rate_val > 0 && (parseRate(placementStats.overall_placement_rate) || parseRate(placements.overall_placement_rate) || parseRate(placements.placement_rate))
      ? "Official placement data"
      : placement_rate_val > 0 ? (shikshaPlacements.placement_percentage ? "Shiksha profile" : cdPlacements.placement_rate ? "Collegedunia profile" : c360Stats.placement_percentage ? "Careers360 profile" : "Shiksha placement trends") : "",
    students_placed: students_placed_val > 0 ? (parseNum(placementStats.students_placed) ? "Official placement data" : parseNum(c360Stats.students_placed) ? "Careers360 profile" : "Shiksha placement trends") : "",
    companies_visited: companies_visited_val > 0 && (parseNum(placementStats.total_companies_visited) || parseNum(placements.total_companies_visited))
      ? "Official placement data"
      : companies_visited_val > 0 && latestTrend(shikshaTrends["Companies Visited"]) ? "Shiksha placement trends" : "",
  };

  const placement_comparison_3yr: NormalizedCollegeData["placement_comparison_3yr"] = (() => {
    const avgMap = trendByYear(shikshaTrends["Average Salary"]);
    const highMap = trendByYear(shikshaTrends["Highest Salary"]);
    const rateMap = trendByYear(shikshaTrends["Placement Percentage"]);
    const years = Array.from(new Set([...avgMap.keys(), ...highMap.keys(), ...rateMap.keys()]))
      .sort((a, b) => b - a)
      .slice(0, 3);
    if (years.length > 0) {
      return years.map((year) => ({
        year,
        average_package: avgMap.get(year) || 0,
        highest_package: highMap.get(year) || 0,
        employment_rate_percent: rateMap.get(year) || 0,
        package_currency,
      }));
    }
    return comparisonFromCourseWise(shikshaPlacements.course_wise_placements, package_currency);
  })();

  const recruiterNames: string[] = [];
  const recruiterMeta = new Map<string, { highest_package?: string; students_placed?: number }>();
  const addRecruiter = (r: any) => {
    const name = typeof r === "string" ? r.trim() : pickStr(r?.company, r?.name, r?.recruiter);
    if (!name) return;
    const key = name.toLowerCase();
    if (!recruiterNames.some((n) => n.toLowerCase() === key)) recruiterNames.push(name);
    if (typeof r === "object" && r !== null) {
      const pkg = pickStr(r.highest_package, r.package);
      const placed = parseNum(r.students_placed ?? r.offers);
      if (pkg || placed) {
        recruiterMeta.set(key, {
          highest_package: pkg || undefined,
          students_placed: placed > 0 ? placed : undefined,
        });
      }
    }
  };
  asArray(placements.top_recruiters).forEach(addRecruiter);
  asArray(shikshaPlacements.top_recruiters).forEach(addRecruiter);
  asArray(cdPlacements.top_recruiters).forEach(addRecruiter);

  const top_recruiters_list: NormalizedCollegeData["top_recruiters_list"] = recruiterNames.map((company) => {
    const meta = recruiterMeta.get(company.toLowerCase());
    return {
      company,
      highest_package: meta?.highest_package,
      students_placed: meta?.students_placed,
    };
  });

  const outcomesBits: string[] = [];
  if (placement_rate_val > 0) outcomesBits.push(`${placement_rate_val}% placement rate${metric_sources.placement_rate ? ` (${metric_sources.placement_rate})` : ""}`);
  if (students_placed_val > 0) outcomesBits.push(`${students_placed_val} students placed${metric_sources.students_placed ? ` (${metric_sources.students_placed})` : ""}`);
  if (companies_visited_val > 0) outcomesBits.push(`${companies_visited_val} companies visited${metric_sources.companies_visited ? ` (${metric_sources.companies_visited})` : ""}`);
  const graduate_outcomes_note = outcomesBits.length ? `${outcomesBits.join("; ")}.` : "";

  const highlightBits: string[] = [];
  if (highest_package_val > 0) highlightBits.push(`highest CTC ${formatMoney(highest_package_val, package_currency)}`);
  if (avg_package_val > 0) highlightBits.push(`average CTC ${formatMoney(avg_package_val, package_currency)}`);
  if (median_package_val > 0) highlightBits.push(`median CTC ${formatMoney(median_package_val, package_currency)}`);
  if (recruiterNames.length) highlightBits.push(`recruiters include ${recruiterNames.slice(0, 4).join(", ")}`);
  const highlightText = highlightBits.join("; ");
  const placement_highlights = highlightText
    ? `${highlightText.charAt(0).toUpperCase()}${highlightText.slice(1)}.`
    : "";

  // Dedicated source reports for transparent reconciliation
  const official_highest_package = moneyMax(placementStats.highest_package, placements.highest_package) || null;
  const official_placement_rate = parseRate(placementStats.overall_placement_rate) || parseRate(placements.overall_placement_rate) || parseRate(placements.placement_rate) || null;
  const official_source_url = pickStr(placements.source_urls?.official, about.website, "https://www.kpriet.ac.in/placement");

  const shiksha_highest_package = latestTrend(shikshaTrends["Highest Salary"]) || moneyMax(shikshaPlacements.highest_package) || null;
  const shiksha_avg_package = latestTrend(shikshaTrends["Average Salary"]) || moneyFirst(shikshaPlacements.average_package) || null;
  const shiksha_median_package = latestTrend(shikshaTrends["Median Salary"]) || moneyFirst(shikshaPlacements.median_package) || null;
  const shiksha_placement_rate = latestTrend(shikshaTrends["Placement Percentage"]) || parseRate(shikshaPlacements.placement_percentage) || null;
  const shiksha_batch_year = parseNum(shikshaPlacements.batch_year) || latestYearIn(shikshaTrends) || 2024;
  const shiksha_source_url = pickStr(shiksha.source_url, placements.source_urls?.shiksha, "https://www.shiksha.com");

  const c360_median_salary = moneyFirst(c360Stats.median_salary) || null;
  const c360_students_placed = parseNum(c360Stats.students_placed) || null;
  const c360_graduated_students = parseNum(c360Stats.graduated_students) || null;
  const c360_placement_rate = parseRate(c360Stats.placement_percentage) || null;
  const c360_source_url = pickStr(careers360.source_url, placements.source_urls?.careers360, "https://www.careers360.com");

  const conflicting_reports_summary: Array<{
    source: string;
    metric: string;
    value: string;
    cohort: string;
    source_url?: string;
  }> = [];

  if (official_highest_package) {
    conflicting_reports_summary.push({
      source: "Official Institutional Records",
      metric: "Highest CTC Package",
      value: formatMoney(official_highest_package, package_currency),
      cohort: "Official Portal (B.E CSE, ECE, IT)",
      source_url: official_source_url,
    });
  }
  if (official_placement_rate) {
    conflicting_reports_summary.push({
      source: "Official Institutional Records",
      metric: "Overall Placement Rate",
      value: `${official_placement_rate}%`,
      cohort: "Official Institutional Portal",
      source_url: official_source_url,
    });
  }
  if (shiksha_highest_package) {
    conflicting_reports_summary.push({
      source: "Shiksha Academic Trends",
      metric: "Highest CTC Package",
      value: formatMoney(shiksha_highest_package, package_currency),
      cohort: `${shiksha_batch_year} Placement Batch`,
      source_url: shiksha_source_url,
    });
  }
  if (shiksha_avg_package) {
    conflicting_reports_summary.push({
      source: "Shiksha Academic Trends",
      metric: "Average Salary Package",
      value: formatMoney(shiksha_avg_package, package_currency),
      cohort: `${shiksha_batch_year} Placement Batch`,
      source_url: shiksha_source_url,
    });
  }
  if (shiksha_median_package) {
    conflicting_reports_summary.push({
      source: "Shiksha Academic Trends",
      metric: "Median Salary Package",
      value: formatMoney(shiksha_median_package, package_currency),
      cohort: `${shiksha_batch_year} Placement Batch`,
      source_url: shiksha_source_url,
    });
  }
  if (shiksha_placement_rate) {
    conflicting_reports_summary.push({
      source: "Shiksha Academic Trends",
      metric: "Placement Percentage",
      value: `${shiksha_placement_rate}%`,
      cohort: `${shiksha_batch_year} Placement Batch`,
      source_url: shiksha_source_url,
    });
  }
  if (c360_median_salary) {
    conflicting_reports_summary.push({
      source: "Careers360 / NIRF Data",
      metric: "Median Salary Package",
      value: formatMoney(c360_median_salary, package_currency),
      cohort: `NIRF Verified${c360_students_placed ? ` (${c360_students_placed} Placed)` : ""}`,
      source_url: c360_source_url,
    });
  }
  if (c360_placement_rate && !official_placement_rate) {
    conflicting_reports_summary.push({
      source: "Careers360 Reported Outcome",
      metric: "Placement Percentage",
      value: `${c360_placement_rate}%`,
      cohort: `${c360_students_placed || ""} Placed of ${c360_graduated_students || ""} Graduates`,
      source_url: c360_source_url,
    });
  }

  const placements_detail: NormalizedCollegeData["placements_detail"] = {
    year: placement_year,
    highest_package: highest_package_val,
    average_package: avg_package_val,
    median_package: median_package_val,
    package_currency,
    placement_rate_percent: placement_rate_val,
    total_students_placed: students_placed_val,
    total_companies_visited: companies_visited_val,
    total_recruiters: recruiterNames.length,
    metric_sources,
    graduate_outcomes_note,
    placement_highlights,
    official_report: official_highest_package || official_placement_rate ? {
      highest_package: official_highest_package,
      highest_package_display: official_highest_package ? formatMoney(official_highest_package, package_currency) : "",
      placement_rate_percent: official_placement_rate,
      course_wise_packages: placements.course_wise_packages || undefined,
      source: "Official Institutional Records",
      source_url: official_source_url,
    } : undefined,
    shiksha_report: shiksha_highest_package || shiksha_placement_rate ? {
      batch_year: shiksha_batch_year,
      highest_package: shiksha_highest_package,
      highest_package_display: shiksha_highest_package ? formatMoney(shiksha_highest_package, package_currency) : "",
      average_package: shiksha_avg_package,
      average_package_display: shiksha_avg_package ? formatMoney(shiksha_avg_package, package_currency) : "",
      median_package: shiksha_median_package,
      median_package_display: shiksha_median_package ? formatMoney(shiksha_median_package, package_currency) : "",
      placement_rate_percent: shiksha_placement_rate,
      source: "Shiksha Placement Trends",
      source_url: shiksha_source_url,
    } : undefined,
    nirf_c360_report: c360_median_salary || c360_students_placed ? {
      median_salary: c360_median_salary,
      median_salary_display: c360_median_salary ? formatMoney(c360_median_salary, package_currency) : "",
      students_placed: c360_students_placed,
      graduated_students: c360_graduated_students,
      placement_rate_percent: c360_placement_rate,
      source: "Careers360 / NIRF",
      source_url: c360_source_url,
    } : undefined,
    conflicting_reports_summary,
  };

  // 4. Fees Extraction (shiksha.fee_components -> shiksha courses_and_fees -> courses.json tuition_fee)
  const feeComponents = asArray(shiksha.fee_components);
  const componentAmounts = (re: RegExp) =>
    feeComponents
      .filter((c: any) => re.test(pickStr(c?.component, c?.name, c?.label)))
      .flatMap((c: any) => moneyValues(c?.amount ?? c?.value));

  const tuitionComponentValues = componentAmounts(/tuition/i);
  const hostelComponentValues = componentAmounts(/hostel|accommodation/i);
  const totalComponentValues = componentAmounts(/total\s*fee/i);

  const caf = asArray(shiksha.courses_and_fees);
  const cafRaw = (level: DegreeLevel) =>
    caf
      .filter((c: any) => levelOf(c) === level)
      .map((c: any) => c?.tuition_fee ?? c?.fees ?? c?.annual_fee)
      .filter((v: any) => !isBlank(v));

  const summaries = asArray(shiksha.course_summaries);
  const summaryRaw = (level: DegreeLevel) =>
    summaries
      .filter((s: any) => levelOf(s) === level)
      .map((s: any) => s?.tuition_fee_range ?? s?.tuition_fee)
      .filter((v: any) => !isBlank(v));

  const courseFileRaw = (list: any[]) =>
    list
      .map((c: any) => c?.official?.tuition_fee?.amount ?? c?.tuition_fee?.amount ?? c?.tuition_fee ?? c?.fee)
      .filter((v: any) => !isBlank(v));

  const feeTier = (...tiers: any[][]): { raw: any[]; values: number[] } => {
    for (const tier of tiers) {
      const values = tier.flatMap((v) => moneyValues(v));
      if (values.length) return { raw: tier, values };
    }
    return { raw: [], values: [] };
  };

  const ugTier = feeTier(summaryRaw("UG"), cafRaw("UG"), courseFileRaw(ugCoursesList));
  const pgTier = feeTier(summaryRaw("PG"), cafRaw("PG"), courseFileRaw(pgCoursesList));
  const phdTier = feeTier(summaryRaw("PhD"), cafRaw("PhD"), courseFileRaw(phdCoursesList));

  const ug_yearly_min = ugTier.values.length ? Math.min(...ugTier.values) : tuitionComponentValues.length ? Math.min(...tuitionComponentValues) : 0;
  const ug_yearly_max = ugTier.values.length ? Math.max(...ugTier.values) : tuitionComponentValues.length ? Math.max(...tuitionComponentValues) : 0;
  const pg_yearly_min = pgTier.values.length ? Math.min(...pgTier.values) : 0;
  const pg_yearly_max = pgTier.values.length ? Math.max(...pgTier.values) : 0;
  const phd_yearly_min = phdTier.values.length ? Math.min(...phdTier.values) : 0;
  const phd_yearly_max = phdTier.values.length ? Math.max(...phdTier.values) : 0;
  const hostel_min = hostelComponentValues.length ? Math.min(...hostelComponentValues) : 0;
  const hostel_max = hostelComponentValues.length ? Math.max(...hostelComponentValues) : 0;
  const total_min = totalComponentValues.length ? Math.min(...totalComponentValues) : 0;

  const ug_currency =
    detectCurrency(...ugTier.raw) ||
    detectCurrency(...feeComponents.map((c: any) => c?.amount)) ||
    detectCurrency(...coursesList.map((c: any) => c?.official?.tuition_fee?.amount ?? c?.tuition_fee));
  const pg_currency = detectCurrency(...pgTier.raw) || ug_currency;
  const phd_currency = detectCurrency(...phdTier.raw) || ug_currency;
  const fee_currency = ug_currency;

  // A "total course fee" identical to the annual fee is a parsing artifact, not a
  // 4-year total — surface it as unknown rather than as a wrong number.
  const ugTotal = total_min > 0 && total_min !== ug_yearly_min ? String(total_min) : "";

  const fees_detail: NormalizedCollegeData["fees_detail"] = {
    UG: {
      per_year: ug_yearly_min > 0 ? String(ug_yearly_min) : "",
      total_course: ugTotal,
      currency: fee_currency,
    },
    PG: {
      per_year: pg_yearly_min > 0 ? String(pg_yearly_min) : "",
      total_course: "",
      currency: pg_currency,
    },
    PhD: {
      per_year: phd_yearly_min > 0 ? String(phd_yearly_min) : "",
      total_course: "",
      currency: phd_currency,
    },
    hostel_per_year: hostel_min > 0 ? String(hostel_min) : "",
    ug_yearly_min,
    ug_yearly_max,
    pg_yearly_min,
    pg_yearly_max,
    fees_note: "",
  };

  const feeYearSources = [
    ...asArray(shiksha.fees_by_year),
    ...asArray(shiksha.fee_trends),
    ...asArray(collegedunia.fees_by_year),
    ...asArray(collegedunia.fee_trends),
    ...asArray(placements.fees_by_year),
  ].filter((e: any) => e && typeof e === "object");

  const fees_by_year_trend: NormalizedCollegeData["fees_by_year_trend"] = feeYearSources
    .map((e: any) => {
      const perYear = moneyFirst(e.per_year ?? e.tuition_fee ?? e.annual_fee ?? e.amount);
      const total = moneyMax(e.total_course ?? e.total_fee ?? e.total);
      const hostel = moneyFirst(e.hostel_per_year ?? e.hostel_fee ?? e.hostel);
      return {
        year: String(parseNum(e.year) || ""),
        program_type: pickStr(e.program_type, e.degree_level, e.level),
        per_year_local: perYear > 0 ? String(perYear) : "",
        total_course_local: total > 0 ? String(total) : "",
        hostel_per_year_local: hostel > 0 ? String(hostel) : "",
        currency: detectCurrency(e.per_year, e.amount, e.currency),
      };
    })
    .filter((e) => e.year !== "" && (e.per_year_local !== "" || e.total_course_local !== ""));

  const feeChartYears = Array.from(new Set(fees_by_year_trend.map((f) => f.year))).filter(Boolean);
  const fees_structure_chart: NormalizedCollegeData["fees_structure_chart"] = feeChartYears.map((y) => {
    const rows = fees_by_year_trend.filter((f) => f.year === y);
    const rowFor = (level: string) =>
      rows.find((r) => r.program_type.toUpperCase().replace(/[^A-Z]/g, "").includes(level));
    const ugRow = rowFor("UG");
    const pgRow = rowFor("PG");
    const phdRow = rowFor("PHD");
    return {
      year: parseNum(y),
      UG: {
        per_year: parseNum(ugRow?.per_year_local),
        total_course: parseNum(ugRow?.total_course_local),
        currency: ugRow?.currency || fee_currency,
      },
      PG: {
        per_year: parseNum(pgRow?.per_year_local),
        total_course: parseNum(pgRow?.total_course_local),
        currency: pgRow?.currency || fee_currency,
      },
      PhD: phdRow
        ? {
            per_year: parseNum(phdRow.per_year_local),
            total_course: parseNum(phdRow.total_course_local),
            currency: phdRow.currency || fee_currency,
          }
        : undefined,
      hostel_per_year: parseNum(ugRow?.hostel_per_year_local) || 0,
    };
  });

  // 5. Rankings Extraction
  const cdReviews = collegedunia.reviews || {};
  const careers360Rankings = careers360.rankings || {};
  const cdRating = parseNum(cdReviews.rating);
  const cdRatingStr = cdRating > 0 ? `${cdRating}/5` : "";

  const allRanks = dedupeRanks([
    ...ranksFromCollegedunia(collegedunia),
    ...ranksFromShiksha(shiksha),
    ...ranksFromThe(the),
    ...ranksFromQs(qs),
    ...ranksFromRankingFile(rankingsRaw),
    ...ranksFromArwu(arwu),
  ]);

  const nirfRanks = allRanks.filter((e) => /nirf/i.test(e.ranking_body));
  const nirfOverallRanks = nirfRanks.filter((e) => /overall|university/i.test(e.ranking_category));
  const nirfLatestEntry = nirfRanks[0];
  const nirfPreviousEntry = nirfRanks
    .filter(
      (e) =>
        e !== nirfLatestEntry &&
        e.ranking_category === nirfLatestEntry?.ranking_category &&
        e.year < nirfLatestEntry.year
    )[0];

  const current_rankings_list: NormalizedCollegeData["current_rankings_list"] = allRanks;
  const rankings_history_5yr: NormalizedCollegeData["rankings_history_5yr"] = (() => {
    const groups = new Map<string, RankEntry[]>();
    allRanks.forEach((e) => {
      const key = `${e.ranking_body}|${e.ranking_category}`.toLowerCase();
      const list = groups.get(key) || [];
      list.push(e);
      groups.set(key, list);
    });
    return Array.from(groups.values())
      .flatMap((list) => list.sort((a, b) => b.year - a.year).slice(0, 5))
      .sort((a, b) => b.year - a.year)
      .map((e) => ({
        year: e.year,
        ranking_body: e.ranking_body,
        ranking_category: e.ranking_category,
        rank: e.rank,
        rank_band: e.rank_band,
        score: e.score,
      }));
  })();

  const ratingString = (v: any): string => {
    if (isBlank(v)) return "";
    const s = String(v).trim();
    if (/\/\s*5/.test(s)) return s;
    const n = parseNum(s);
    return n > 0 ? `${n}/5` : s;
  };

  const student_rating = (() => {
    const fromCareers360 = ratingString(careers360Rankings.student_rating);
    if (fromCareers360) return fromCareers360;
    const fromShiksha = ratingString(shiksha.reviews?.overall_rating);
    if (fromShiksha) return fromShiksha;
    return cdRatingStr;
  })();

  // 6. Accreditations & Affiliations
  const accreditations: NormalizedCollegeData["accreditations"] = [];
  const accreditationRaw = pickStr(
    collegedunia.key_facts?.naac_accreditation,
    about.key_statistics?.naac_accreditation,
    about.careers360_about?.key_facts?.accreditation,
    about.collegedunia_about?.key_facts?.accreditation,
    about.shiksha_about?.key_facts?.accreditation,
    about.qs_about?.key_facts?.accreditation,
    about.official_about?.key_facts?.accreditation,
    shiksha.key_facts?.accreditation,
    collegedunia.key_facts?.accreditation
  );
  if (accreditationRaw) {
    const gradeMatch = accreditationRaw.match(/\b(A\+\+|A\+|B\+\+|B\+|A|B|C)\b/);
    accreditations.push({
      body: /naac/i.test(accreditationRaw) ? "NAAC" : accreditationRaw,
      grade: gradeMatch ? gradeMatch[1] : undefined,
    });
  }
  const approvedBy = pickStr(collegedunia.key_facts?.approved_by, about.key_statistics?.approved_by, shiksha.key_facts?.approved_by);
  approvedBy
    .split(/[,;/]/)
    .map((s) => s.trim())
    .filter(Boolean)
    .forEach((body) => {
      if (!accreditations.some((a) => a.body.toLowerCase() === body.toLowerCase())) {
        accreditations.push({ body });
      }
    });

  const affiliations: string[] = [];
  const addAffiliation = (v: any) => {
    if (isBlank(v)) return;
    const val = String(v).trim();
    if (!val) return;
    if (affiliations.some((a) => a.toLowerCase() === val.toLowerCase())) return;
    if (affiliations.length < 3) affiliations.push(val);
  };
  addAffiliation(about.key_statistics?.affiliation);
  addAffiliation(about.key_statistics?.affiliated_to);
  addAffiliation(collegedunia.key_facts?.affiliation);
  addAffiliation(shiksha.key_facts?.affiliation);
  const affiliationProse = [
    about.careers360_about?.overview,
    about.official_about?.overview,
    about.overview_summary,
    shiksha.overview_summary,
    about.shiksha_about?.overview,
  ]
    .filter((v) => typeof v === "string")
    .join("\n");
  const affiliationRe = /affiliated\s+(?:to|with)\s+([A-Z][^\n.;]{2,60})/gi;
  let affiliationMatch: RegExpExecArray | null;
  while ((affiliationMatch = affiliationRe.exec(affiliationProse)) !== null && affiliations.length < 3) {
    addAffiliation(extractAffiliation(affiliationMatch[1]));
  }

  // 7. Scholarships Extraction
  const scholarships_list: NormalizedCollegeData["scholarships_list"] = [];

  // Prose blobs scraped from a "scholarships" section are not schemes. They arrive
  // as one long sentence with no amount, which produced entries such as
  // "Following scholarships are given below- Academic Scholarships: Cut…".
  // Prose blobs scraped from a "scholarships" section are not schemes. They arrive
  // as one long sentence with no name, so the name gets derived from the text and
  // ends up as "Following scholarships are given below- Academic Scholarships: Cut…".
  const isDerivedNameBlob = (name: string) => {
    if (name.length > 90) return true;
    if (/following scholarships|given below|are as follows|read more/i.test(name)) return true;
    if (name.split(/\s+/).length > 12) return true;
    if (/:-|…|\.\.\./.test(name)) return true;
    return false;
  };

  // The scraper's scholarship rows carry a breadcrumb description
  // ("<Name>, <Institution>, Autonomous Engineering Institution, <City>"). That is
  // expected, so only reject such a row when its name is not scholarship-shaped —
  // e.g. the "Research, Grants Received" page that lands in scholarships.json.
  const SCHOLARSHIP_TOKEN =
    /scholarship|merit|waiver|concession|fellowship|stipend|freeship|financial aid/i;
  const isNonScholarshipBreadcrumb = (name: string, eligibility: string) => {
    const head = name.toLowerCase().replace(/[^a-z0-9]+/g, " ").trim();
    const desc = eligibility.toLowerCase().replace(/[^a-z0-9]+/g, " ").trim();
    if (!head || !desc.startsWith(head)) return false;
    if (!/institute|institution|college|university|india/i.test(desc)) return false;
    return !SCHOLARSHIP_TOKEN.test(name);
  };

  const addScholarship = (s: any) => {
    const eligibility = pickStr(s?.eligibility, s?.description, s?.details, s?.course_description);
    const typeName = pickStr(s?.type, s?.category, s?.scholarship_type);
    const explicitName = pickStr(s?.scholarship_name, s?.name, s?.title, s?.course_name);
    const name =
      explicitName ||
      (typeName && !/^scholarships?$/i.test(typeName) ? typeName : "") ||
      titleFromText(eligibility);
    if (!name) return;
    if (!explicitName && isDerivedNameBlob(name)) return;
    if (isNonScholarshipBreadcrumb(name, eligibility)) return;
    if (scholarships_list.some((x) => x.name.toLowerCase() === name.toLowerCase())) return;
    const amountRaw = s?.award_amount ?? s?.amount ?? s?.tuition_fee?.amount ?? s?.course_fees;
    const amountNums = moneyValues(amountRaw);
    const amount = amountNums.length ? amountNums[0] : isBlank(amountRaw) ? null : String(amountRaw);
    scholarships_list.push({
      scholarship_id: pickStr(s?.scholarship_id, s?.course_id, s?.id) || `SCH-${scholarships_list.length + 1}`,
      name,
      amount,
      currency: pickStr(s?.currency, s?.tuition_fee?.currency) || detectCurrency(amountRaw),
      type: typeName,
      coverage: pickStr(s?.coverage, s?.benefits),
      eligibility,
      keywords: asArray(s?.keywords || s?.level_keywords).map((k: any) => String(k)),
    });
  };
  asArray(scholarshipsRaw).forEach(addScholarship);
  asArray(shiksha.scholarships).forEach(addScholarship);

  // 8. Clean Deduplicated Facilities
  const seenTitles = new Set<string>();
  const cleanLibList: string[] = [];
  const cleanLabList: string[] = [];
  const cleanSportsList: string[] = [];
  const cleanHostelList: Array<{ name: string; type: string; facilities: string[] }> = [];
  const cleanDiningList: string[] = [];
  const cleanTransportList: string[] = [];

  const facilityKey = (s: string) =>
    s.toLowerCase().replace(/[^a-z0-9]+/g, " ").trim();

  // Drops breadcrumb-shaped entries such as
  // "Central Library - Central Library, <Institution>, Autonomous Engineering Institution, <City>"
  // and comma chains that repeat the same token.
  const isBreadcrumbFacility = (value: string) => {
    const parts = value.split(" - ");
    if (parts.length > 1) {
      const head = facilityKey(parts[0]);
      const tail = facilityKey(parts.slice(1).join(" "));
      // Breadcrumbs repeat the name immediately after the dash
      // ("Central Library - Central Library, <Institution>, <City>"). A generic
      // head such as "Library" merely appearing later in a description is not a
      // breadcrumb.
      if (head && tail.startsWith(head)) return true;
    }
    const tokens = facilityKey(value).split(" ").filter(Boolean);
    if (tokens.length >= 12 && new Set(tokens).size / tokens.length < 0.6) return true;
    return false;
  };

  const pushUnique = (list: string[], value: string) => {
    const val = String(value ?? "").trim();
    if (!val || isBreadcrumbFacility(val)) return;
    const key = facilityKey(val);
    if (!key) return;
    const idx = list.findIndex((x) => {
      const existing = facilityKey(x);
      return existing === key || existing.includes(key) || key.includes(existing);
    });
    if (idx >= 0) {
      if (val.length > list[idx].length) list[idx] = val;
      return;
    }
    list.push(val);
  };

  const GENERIC_FACILITY_NAME = /^(labs?|laboratories|facilities|research facilities|other amenities|infrastructure)$/i;

  const shikshaFacilities = asArray(shiksha.campus_facilities);
  shikshaFacilities.forEach((sf: any) => {
    const facName = pickStr(sf.facility, sf.name, sf.title);
    if (!facName) return;
    const desc = pickStr(sf.description);
    const subFacilities = asArray(sf.sub_facilities).map((s: any) => String(s).trim()).filter(Boolean);
    const fullStr = desc && desc.toLowerCase() !== facName.toLowerCase() ? `${facName} - ${desc}` : facName;

    if (/library/i.test(facName)) {
      pushUnique(cleanLibList, fullStr);
    } else if (/\b(sports?|gym|fitness|cricket|football|swimming|athletics?)\b/i.test(facName)) {
      subFacilities.forEach((s) => pushUnique(cleanSportsList, s));
      pushUnique(cleanSportsList, facName);
    } else if (/hostel|accommodation|residence/i.test(facName)) {
      if (!cleanHostelList.some((h) => h.name.toLowerCase() === facName.toLowerCase())) {
        cleanHostelList.push({ name: facName, type: pickStr(sf.type) || "Hostel", facilities: subFacilities });
      }
    } else if (/dining|cafeteria|mess|canteen|food/i.test(facName)) {
      pushUnique(cleanDiningList, fullStr);
    } else if (/transport|shuttle|bus/i.test(facName)) {
      pushUnique(cleanTransportList, fullStr);
    } else if (/lab|laborator/i.test(facName)) {
      subFacilities.forEach((s) => pushUnique(cleanLabList, s));
      if (!GENERIC_FACILITY_NAME.test(facName)) pushUnique(cleanLabList, fullStr);
    }
  });

  const infraItems: any[] = Array.isArray(infraRaw) ? infraRaw : asArray(infraRaw?.facilities);
  infraItems.forEach((f: any) => {
    const rawName = pickStr(f.course_name, f.title, f.name);
    if (!rawName) return;
    const descRaw = pickStr(f.course_description, f.description);
    // Key on title + description so a rejected breadcrumb entry does not block a
    // later, genuinely useful entry that shares the same title.
    const normKey = `${rawName}|${descRaw.slice(0, 80)}`.toLowerCase().replace(/[^a-z0-9]/g, "");
    if (!normKey || seenTitles.has(normKey)) return;
    seenTitles.add(normKey);

    const desc = descRaw;
    const fullStr = desc && desc !== rawName ? `${rawName} - ${desc}` : rawName;

    if (/library/i.test(rawName)) {
      pushUnique(cleanLibList, fullStr);
    } else if (/\b(sports?|gym|fitness|cricket|football|swimming)\b/i.test(rawName)) {
      pushUnique(cleanSportsList, rawName);
    } else if (/hostel|accommodation/i.test(rawName)) {
      if (!cleanHostelList.some((h) => h.name.toLowerCase().includes(rawName.toLowerCase()))) {
        cleanHostelList.push({ name: rawName, type: pickStr(f.category) || "Hostel", facilities: [] });
      }
    } else if (/dining|cafeteria|mess|canteen/i.test(rawName)) {
      pushUnique(cleanDiningList, fullStr);
    } else if (/transport|bus/i.test(rawName)) {
      pushUnique(cleanTransportList, fullStr);
    } else if (/lab|laborator|centre|center|cell|facilit/i.test(rawName)) {
      if (!GENERIC_FACILITY_NAME.test(rawName)) pushUnique(cleanLabList, fullStr);
    }
  });

  const facilities_clean: NormalizedCollegeData["facilities_clean"] = {
    libraries: cleanLibList,
    labs: cleanLabList.slice(0, 10),
    sports_facilities: cleanSportsList,
    hostels: cleanHostelList,
    dining_options: cleanDiningList,
    transport_details: cleanTransportList,
  };

  // 9. Summary & Highlights (built only from parsed facts)
  const accreditationLabel = accreditations
    .map((a) => (a.grade ? `${a.body} (${a.grade})` : a.body))
    .join(", ");

  let short_summary = "";
  if (college_name) {
    const typePhrase = institution_type
      ? ` is ${/^[aeiou]/i.test(institution_type) ? "an" : "a"} ${institution_type}`
      : "";
    short_summary = `${college_name}${typePhrase}${location ? ` located in ${location}` : ""}${
      established ? `, established in ${established}` : ""
    }.`;
    if (affiliations.length) short_summary += ` Affiliated with ${affiliations.join(", ")}.`;
    if (accreditationLabel) short_summary += ` Accredited / approved by ${accreditationLabel}.`;
    if (campus_area) short_summary += ` Campus area: ${campus_area}.`;
    if (placement_rate_val > 0) short_summary += ` Reported placement rate: ${placement_rate_val}%.`;
    if (recruiterNames.length) short_summary += ` Recruiters include ${recruiterNames.slice(0, 3).join(", ")}.`;
  }

  const placementHighlightCards: Array<{ label: string; value: string; highlight: boolean }> = [];
  if (official_highest_package && shiksha_highest_package && Math.abs(official_highest_package - shiksha_highest_package) > 10000) {
    placementHighlightCards.push({ label: `Highest CTC (Shiksha ${shiksha_batch_year})`, value: formatMoney(shiksha_highest_package, package_currency), highlight: true });
    placementHighlightCards.push({ label: "Highest CTC (Official)", value: formatMoney(official_highest_package, package_currency), highlight: false });
  } else if (highest_package_val > 0) {
    placementHighlightCards.push({ label: "Highest CTC", value: formatMoney(highest_package_val, package_currency), highlight: true });
  }

  if (avg_package_val > 0) {
    placementHighlightCards.push({ label: "Average CTC", value: formatMoney(avg_package_val, package_currency), highlight: false });
  }

  if (official_placement_rate && shiksha_placement_rate && Math.abs(official_placement_rate - shiksha_placement_rate) >= 0.5) {
    placementHighlightCards.push({ label: "Placement Rate (Official)", value: `${official_placement_rate}%`, highlight: true });
    placementHighlightCards.push({ label: `Placement Rate (Shiksha ${shiksha_batch_year})`, value: `${shiksha_placement_rate}%`, highlight: false });
  } else if (placement_rate_val > 0) {
    placementHighlightCards.push({ label: "Placement Rate", value: `${placement_rate_val}%`, highlight: true });
  }

  const executive_highlights: NormalizedCollegeData["executive_highlights"] = [
    { label: "Type", value: institution_type, highlight: false },
    { label: "Established", value: established, highlight: false },
    { label: "NIRF", value: rankDisplay(nirfLatestEntry), highlight: true },
    { label: "Accreditation", value: accreditationLabel, highlight: false },
    ...placementHighlightCards,
    { label: "Campus Area", value: campus_area, highlight: false },
    { label: "Location", value: location, highlight: false },
  ].filter((h) => h.value !== "" && h.value !== undefined && h.value !== null);

  // 10. Admissions Detail Extraction
  const rawCaf = caf;
  const course_wise_eligibility: Array<{
    course_name: string;
    degree_level: string;
    duration: string;
    seats: number | string;
    eligibility: string;
    exams_accepted: string[];
  }> = [];

  rawCaf.forEach((c: any) => {
    const name = pickStr(c.course_name, c.base_course, c.program_stream);
    if (!name || course_wise_eligibility.some((x) => x.course_name === name)) return;
    const exams = asArray(c.exams_accepted).map((e: any) => String(e));
    const seats = c.seats ?? c.intake;
    const eligibility = pickStr(c.eligibility);
    const duration = pickStr(c.duration);
    const tuition = pickStr(c.tuition_fee);
    if (!seats && !eligibility && !exams.length && !duration && !tuition) return;
    course_wise_eligibility.push({
      course_name: name,
      degree_level: levelOf(c),
      duration,
      seats: seats === undefined || seats === null ? "" : seats,
      eligibility,
      exams_accepted: exams,
    });
  });

  const admissionsItems = asArray(admissionsRaw);
  const shikshaAdmissions = shiksha.admissions || {};

  // Portal-shaped admissions files keep requirements under
  // data.<portal>_admissions.details[] (QS, THE, ARWU, Shiksha, Collegedunia).
  const portalAdmissionDetails: string[] = [];
  const admissionsData = (admissionsRaw as any)?.data;
  if (admissionsData && typeof admissionsData === "object") {
    Object.values(admissionsData).forEach((portal: any) => {
      const details = portal?.details ?? portal?.requirements ?? portal?.eligibility;
      if (Array.isArray(details)) {
        details.forEach((d: any) => {
          if (typeof d === "string" && d.trim()) portalAdmissionDetails.push(d.trim());
        });
      } else if (typeof details === "string" && details.trim()) {
        portalAdmissionDetails.push(details.trim());
      }
    });
  }

  const admissionsText = [
    ...admissionsItems
      .map((a: any) => pickStr(a.course_description, a.description, a.eligibility, a.details))
      .filter(Boolean),
    ...portalAdmissionDetails,
  ];

  const counsellingCodeMatch = admissionsText.join(" ").match(/(?:TNEA|college|counselling)\s*code\s*[:\-]?\s*(\d{3,6})/i);
  const counselling_code = counsellingCodeMatch ? `TNEA Code: ${counsellingCodeMatch[1]}` : "";

  // English proficiency / minimum aggregate stated in the portal requirement text.
  const requirementText = portalAdmissionDetails.join(" ") || admissionsText.join(" ");
  const scoreAfter = (pattern: RegExp): number => {
    const match = requirementText.match(pattern);
    return match ? parseFloat(match[1]) : 0;
  };
  const english_proficiency = {
    ielts_min: scoreAfter(/IELTS[^0-9]{0,12}(\d+(?:\.\d+)?)/i),
    toefl_min: scoreAfter(/TOEFL[^0-9]{0,18}(\d+(?:\.\d+)?)/i),
    duolingo_min: scoreAfter(/Duolingo[^0-9]{0,24}(\d+(?:\.\d+)?)/i),
    pte_min: scoreAfter(/PTE[^0-9]{0,24}(\d+(?:\.\d+)?)/i),
  };
  const gpaMatch = requirementText.match(/GPA[^0-9]{0,8}(\d+(?:\.\d+)?)/i);
  const min_ug_aggregate = gpaMatch ? `GPA ${gpaMatch[1]}+` : "";

  const examsByLevel = (level: DegreeLevel) =>
    Array.from(
      new Set(
        course_wise_eligibility
          .filter((c) => c.degree_level === level)
          .flatMap((c) => c.exams_accepted)
          .filter(Boolean)
      )
    );

  const important_dates = asArray(shikshaAdmissions.important_dates).map((d: any) => ({
    event: pickStr(d.event_name, d.event, d.title),
    date: [pickStr(d.start_date), pickStr(d.end_date)].filter(Boolean).join(" – "),
    description: pickStr(d.status),
  }));

  const admission_process_steps = admissionsItems
    .map((a: any, idx: number) => ({
      step: idx + 1,
      title: pickStr(a.title, a.course_name, a.name),
      description: pickStr(a.course_description, a.description, a.eligibility),
    }))
    .filter((s) => s.title || s.description);

  const admissionsUrl = pickStr(shikshaAdmissions.url);
  const hasAdmissionsData =
    Boolean(admissionsText.length) ||
    course_wise_eligibility.length > 0 ||
    important_dates.length > 0 ||
    Boolean(counselling_code);

  const admissions_detail = hasAdmissionsData
    ? {
        general_requirements: admissionsText.slice(0, 3).join(" "),
        counselling_code,
        standardized_tests: {
          undergraduate: examsByLevel("UG"),
          postgraduate: examsByLevel("PG"),
          phd: examsByLevel("PhD"),
        },
        admission_process_steps,
        important_dates,
        english_proficiency,
        min_ug_aggregate,
        merit_criteria: {},
        mandatory_documents: [],
        additional_documents_pg: [],
        payment_methods: [],
        official_links: {
          official_website: website,
          admissions_page: admissionsUrl
            ? admissionsUrl.startsWith("http")
              ? admissionsUrl
              : website
                ? `${website.replace(/\/$/, "")}${admissionsUrl}`
                : ""
            : "",
          application_portal: "",
        },
        course_wise_eligibility,
      }
    : null;

  // 11. Reviews & Ratings
  const reviews: NormalizedCollegeData["reviews"] = [];
  const careers360ReviewText = typeof careers360.reviews === "string" ? careers360.reviews : "";
  const careers360Overall = (() => {
    const m = careers360ReviewText.match(/^\s*(\d(?:\.\d+)?)\s*\/\s*5/);
    return m ? `${m[1]}/5` : "";
  })();

  if (careers360ReviewText) {
    const posts = careers360ReviewText.split(/Posted on\s+/);
    posts.forEach((post: string, idx: number) => {
      if (idx === 0) return;
      const lines = post.split("\n").map((l) => l.trim()).filter(Boolean);
      const dateMatch = post.match(/(\d{1,2}\s+[A-Za-z]+'?\d{2,4})/);
      const authorMatch = post.match(/by\s+([^\n]+)/);
      const batchMatch = post.match(/Batch of\s+([^\n|]+)/);
      const courseMatch = post.match(/\|\s*([^\n]+)/);
      const bodyStart = lines.findIndex((l) => /^college infrastructure$/i.test(l));
      const body = (bodyStart >= 0 ? lines.slice(bodyStart + 1) : lines.slice(4)).join(" ").slice(0, 600);
      if (!body) return;

      reviews.push({
        author: authorMatch ? authorMatch[1].trim() : "",
        rating: "",
        review_text: body,
        date: dateMatch ? dateMatch[1] : "",
        batch: batchMatch ? batchMatch[1].trim() : "",
        course: courseMatch ? courseMatch[1].trim() : "",
        source: "Careers360",
      });
    });
  }

  asArray(shiksha.reviews?.featured_reviews).forEach((r: any) => {
    const text = pickStr(r.title, r.overall, r.infrastructure, r.faculty, r.placements, r.review_text);
    if (!text) return;
    const ratingNum = parseNum(r.rating);
    reviews.push({
      author: pickStr(r.author, r.reviewer),
      rating: ratingNum > 0 ? `${ratingNum}/5` : "",
      review_text: text.slice(0, 600),
      date: pickStr(r.date, r.posted_on),
      batch: parseNum(r.graduation_year) > 0 ? String(parseNum(r.graduation_year)) : "",
      course: pickStr(r.course, r.program, r.stream),
      source: "Shiksha",
    });
  });

  const overall_rating =
    ratingString(careers360Rankings.student_rating) ||
    ratingString(careers360Overall) ||
    ratingString(shiksha.reviews?.overall_rating) ||
    cdRatingStr;

  const ratingFromCareers360 = (label: string): string => {
    if (!careers360ReviewText) return "";
    const m = careers360ReviewText.match(new RegExp(`${label}\\s*:?\\s*(\\d(?:\\.\\d+)?)`, "i"));
    return m ? `${m[1]}/5` : "";
  };
  const categoryRatings = shiksha.reviews?.category_ratings || {};
  const rating_breakdown: NormalizedCollegeData["rating_breakdown"] = {};
  const breakdownPairs: Array<[keyof NormalizedCollegeData["rating_breakdown"], string, any]> = [
    ["infrastructure", "College Infrastructure", categoryRatings.infrastructure],
    ["academics", "Academics", categoryRatings.faculty_and_curriculum],
    ["placements", "Placements", categoryRatings.placements],
    ["value_for_money", "Value for Money", categoryRatings.value_for_money],
    ["campus_life", "Campus Life", categoryRatings.crowd_and_campus_life],
  ];
  breakdownPairs.forEach(([key, label, fallback]) => {
    const value = ratingFromCareers360(label) || (parseNum(fallback) > 0 ? `${parseNum(fallback)}/5` : "");
    if (value) rating_breakdown[key] = value;
  });

  // 12. Student History
  const theHistory = [...asArray(the.historical_rankings), ...asArray(the.impact_rankings?.historical_impact_rankings)];
  const historyRows: Array<{ year: number; total_enrolled: number; ug: number; pg: number; phd: number }> = [];
  const seenHistoryYears = new Set<number>();
  theHistory.forEach((h: any) => {
    const year = parseNum(h?.year);
    const total = parseNum(h?.key_statistics?.fte_students ?? h?.key_statistics?.total_students);
    if (year > 0 && total > 0 && !seenHistoryYears.has(year)) {
      seenHistoryYears.add(year);
      historyRows.push({ year, total_enrolled: total, ug: 0, pg: 0, phd: 0 });
    }
  });
  historyRows.sort((a, b) => b.year - a.year);
  if (historyRows.length === 0 && total_students > 0 && dataYear > 0) {
    historyRows.push({
      year: dataYear,
      total_enrolled: total_students,
      ug: ug_students,
      pg: pg_students,
      phd: phd_students,
    });
  }

  // 13. Sources
  const sources_verified: string[] = [];
  const addSource = (v: any) => {
    if (v === null || v === undefined) return;
    if (Array.isArray(v)) {
      v.forEach(addSource);
      return;
    }
    if (typeof v === "object") {
      Object.values(v).forEach(addSource);
      return;
    }
    if (isBlank(v)) return;
    const s = String(v).trim();
    if (s && !sources_verified.includes(s) && sources_verified.length < 12) sources_verified.push(s);
  };
  addSource(about.source_urls);
  addSource(placements.source_urls);
  addSource(shiksha.source_url);
  addSource(collegedunia.source_url);
  addSource(qs.source_url);
  addSource(the.source_url);
  addSource(arwu.source_url);
  addSource(rankingsRaw.source_urls);
  addSource(rankingsRaw.source_url);
  addSource(asArray(admissionsRaw).map((a: any) => a?.course_url));

  const aboutText = pickStr(
    about.overview_summary,
    about.overview,
    about.official_about?.overview_summary,
    about.qs_about?.overview_summary,
    about.usnews_about?.overview_summary,
    about.qs_about?.overview,
    about.usnews_about?.overview,
    shiksha.overview_summary,
    collegedunia.overview_summary
  );

  return {
    college_name,
    short_name,
    established,
    institution_type,
    country,
    location,
    website,
    about: aboutText || short_summary,
    summary: short_summary,
    short_summary,
    executive_highlights,
    campus_area,
    contact_info: shiksha.contact_details || about.collegedunia_about?.contact || null,
    accreditations,
    affiliations,
    sources: sources_verified,
    faculty_staff: total_faculty,
    total_enrollment: total_students,
    ug_students,
    pg_students,
    phd_students,
    placement_percentage: placement_rate_val > 0 ? `${placement_rate_val}%` : "",
    median_salary: formatMoney(median_package_val, package_currency),

    placements_detail,
    placement_comparison_3yr,
    top_recruiters_list,

    fees_detail,
    fees_by_year_trend,
    fees_structure_chart,

    rankings: {
      nirf_latest: rankDisplay(nirfLatestEntry),
      nirf_previous: rankDisplay(nirfPreviousEntry),
      qs_world: pickStr(qs.rank, qs.rankings?.qs_world_rank, qs.qs_profile?.rank),
      the_world: pickStr(the.the_rankings?.world_rank, the.the_rankings?.rank, the.rank),
      national_rank: rankDisplay(nirfOverallRanks[0]),
      state_rank: pickStr(about.key_statistics?.state_rank),
      student_rating,
    },
    current_rankings_list,
    rankings_history_5yr,

    scholarships_list,
    facilities_clean,
    admissions_detail,

    student_statistics_detail: {
      total_enrollment: total_students,
      ug_students,
      pg_students,
      phd_students,
      annual_intake,
      male_percent,
      female_percent,
      total_ug_courses: ugCourseCount,
      total_pg_courses: pgCourseCount,
      total_phd_courses: phdCourseCount,
    },
    faculty_staff_detail: {
      total_faculty,
      phd_faculty_percent: parseNum(c360Stats.phd_faculty_percent) || parseNum(about.key_statistics?.phd_faculty_percent),
    },
    student_history: {
      student_count_comparison_last_3_years: historyRows.slice(0, 3),
    },
    reviews,
    overall_rating,
    rating_breakdown,
    sources_verified,
  };
}
