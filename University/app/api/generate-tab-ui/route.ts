/* eslint-disable @typescript-eslint/no-explicit-any */
import { NextRequest, NextResponse } from "next/server";
import OpenAI from "openai";

// ─── Configuration ───
const OMNIROUTE_URL = process.env.OPENAI_BASE_URL || "http://localhost:20128/v1";
const OMNIROUTE_KEY = process.env.OPENAI_API_KEY || "dummy-omniroute-key";
const OMNIROUTE_MODEL = process.env.OMNIROUTE_MODEL || "codex/gpt-5.6-sol";
const ORCHESTRATOR_URL = process.env.SCRAPER_API_URL || "http://localhost:4300";

const openai = new OpenAI({
  baseURL: OMNIROUTE_URL,
  apiKey: OMNIROUTE_KEY,
  maxRetries: 0,
});

const PLACEMENT_KEY = /placement|career.?outcome|salary|package|ctc|recruiter|employer|offer(?!ed)|students?[_\s-]*placed|eligible[_\s-]*students?|companies?[_\s-]*visited/i;

function pruneForContext(doc: any, maxItems = 15): any {
  if (Array.isArray(doc)) {
    const cleanList: any[] = [];
    const seen = new Set<string>();
    for (const item of doc) {
      if (typeof item !== "object" || item === null) {
        cleanList.push(item);
      } else {
        const title = item.title || item.name || item.course_name || item.facility;
        const key = String(title || "").toLowerCase();
        if (key && seen.has(key)) continue;
        if (key) seen.add(key);
        const clean: Record<string, any> = {};
        for (const [k, v] of Object.entries(item)) {
          if (v == null || v === "" || v === "Not specified" || v === "Not applicable") continue;
          if (/description|overview|content/i.test(k) && typeof v === "string") {
            clean[k] = v.slice(0, 240);
          } else if (typeof v === "object" && !Array.isArray(v)) {
            clean[k] = pruneForContext(v, 3);
          } else {
            clean[k] = v;
          }
        }
        cleanList.push(clean);
      }
      if (cleanList.length >= maxItems) break;
    }
    return cleanList;
  }
  if (typeof doc === "object" && doc !== null) {
    const clean: Record<string, any> = {};
    for (const [k, v] of Object.entries(doc)) {
      if (/reviews?|ratings?|batches|input_files/i.test(k)) continue;
      if (v == null || v === "" || v === "Not specified" || v === "Not applicable") continue;
      if (Array.isArray(v)) {
        clean[k] = pruneForContext(v, maxItems);
      } else if (typeof v === "object") {
        clean[k] = pruneForContext(v, maxItems);
      } else if (typeof v === "string" && v.length > 400) {
        clean[k] = v.slice(0, 400) + "...";
      } else {
        clean[k] = v;
      }
    }
    return clean;
  }
  return doc;
}

/** Keep complete placement records and extract placement-shaped records from
 * verified portal and official documents without schema pollution. */
function collectPlacementContext(files: Record<string, any>) {
  const sources: Record<string, any> = {};

  // 1. Official placement file
  const official = files["placements.json"];
  if (official && typeof official === "object") {
    const srcUrls = { ...official.source_urls };
    if (srcUrls.qs && (String(srcUrls.qs).includes("kharagpur") || String(srcUrls.qs).includes("%22"))) {
      delete srcUrls.qs;
    }
    sources["official_placements"] = {
      overview: official.placement_overview,
      statistics: official.placement_statistics,
      course_wise_packages: official.course_wise_packages,
      top_recruiters: official.top_recruiters,
      source_urls: srcUrls,
    };
  }

  // 2. Shiksha verified placement trends & multi-year stats
  const shiksha = files["shiksha_profile.json"];
  if (shiksha?.placements && typeof shiksha.placements === "object") {
    const sp = shiksha.placements;
    sources["shiksha_placement_trends"] = {
      batch_year: sp.batch_year,
      highest_package: sp.highest_package,
      average_package: sp.average_package,
      median_package: sp.median_package,
      placement_percentage: sp.placement_percentage,
      total_recruiters: sp.total_recruiters,
      students_placed: sp.students_placed,
      institute_trends: sp.institute_trends,
      course_wise_placements: sp.course_wise_placements,
      top_recruiters: sp.top_recruiters,
      report_url: sp.report_url,
    };
  }

  // 3. NIRF / Careers360 verified outcomes
  const stats = files["student_stats.json"] || files["studentstats.json"];
  if (stats?.careers360 && typeof stats.careers360 === "object") {
    const c360 = stats.careers360;
    sources["nirf_careers360_outcomes"] = {
      median_salary: c360.stats?.median_salary,
      placement_percentage: c360.stats?.placement_percentage,
      students_placed: c360.stats?.students_placed,
      graduated_students: c360.stats?.graduated_students,
      source_url: c360.source_url,
    };
  }

  // 4. Collegedunia placements if present
  const cd = files["collegedunia.json"];
  if (cd?.placements && typeof cd.placements === "object" && Object.keys(cd.placements).length > 0) {
    sources["collegedunia"] = cd.placements;
  }

  return { source_policy: "Verified records grouped by source: Official, Shiksha, NIRF/Careers360", sources };
}

const TAB_SOURCE_RULES: Record<string, { primaryFiles: RegExp[]; relatedFiles: RegExp; relatedFields: RegExp }> = {
  overview: {
    primaryFiles: [/^about\.json$/i, /^student[_-]?stats\.json$/i, /^studentstats\.json$/i, /^meta\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|the|qs|arwu|full_merged)\.json$/i,
    relatedFields: /about|description|mission|vision|overview|key_stats|student.?stats|institution|contact|established|campus|faculty|students?|enrollment|enrolment|intake|graduat|institution_type/i,
  },
  programs: {
    primaryFiles: [/^courses\.json$/i, /^(ug|pg|phd)\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|qs|departments|full_merged)\.json$/i,
    relatedFields: /courses?|programs?|degrees?|specializations?|departments?/i,
  },
  admissions: {
    primaryFiles: [/^admissions\.json$/i, /^courses\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|about|full_merged)\.json$/i,
    relatedFields: /admission|eligib|entrance|cut.?off|selection|application|deadline|seat|intake|fee|course/i,
  },
  rankings: {
    primaryFiles: [/^rankings?\.json$/i, /^(the|qs|arwu)\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|full_merged)\.json$/i,
    relatedFields: /ranking|rank|nirf|qs|arwu|impact_rank|pillar_score/i,
  },
  fees: {
    primaryFiles: [/^courses\.json$/i, /^fees?\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|placements|full_merged)\.json$/i,
    relatedFields: /fee|tuition|cost|expense|charges|course|program/i,
  },
  campus: {
    primaryFiles: [/^infrastructure_accommodations\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|about|student_stats|full_merged)\.json$/i,
    relatedFields: /campus|facilit|infrastructure|hostel|accommodation|library|lab|sports|transport|amenit/i,
  },
  scholarships: {
    primaryFiles: [/^scholarships?\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|full_merged)\.json$/i,
    relatedFields: /scholarship|financial.?aid|grant|fellowship|waiver/i,
  },
  departments: {
    primaryFiles: [/^departments?\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|qs|courses|full_merged)\.json$/i,
    relatedFields: /department|faculty|school|course|program|specialization/i,
  },
  reviews: {
    primaryFiles: [/^reviews?\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|student_stats|full_merged)\.json$/i,
    relatedFields: /review|rating|feedback|testimonial/i,
  },
  events: {
    primaryFiles: [/^events?\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|about|full_merged)\.json$/i,
    relatedFields: /event|calendar|activity|announcement|news/i,
  },
  online: {
    primaryFiles: [/^online\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|courses|full_merged)\.json$/i,
    relatedFields: /online|distance|remote|e.?learning|virtual|course|program/i,
  },
  "student-statistics": {
    primaryFiles: [/^student[_-]?stats\.json$/i, /^studentstats\.json$/i, /^student_statistics\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|the|qs|full_merged)\.json$/i,
    relatedFields: /student.?stats|demographics|enrollment|enrolment|intake|gender_ratio|international|faculty|staff/i,
  },
  student_stats: {
    primaryFiles: [/^student[_-]?stats\.json$/i, /^studentstats\.json$/i, /^student_statistics\.json$/i],
    relatedFiles: /^(portals|shiksha_profile|collegedunia|the|qs|full_merged)\.json$/i,
    relatedFields: /student.?stats|demographics|enrollment|enrolment|intake|gender_ratio|international|faculty|staff/i,
  },
};

/** Build section context from primary files plus matching records in every
 * portal/merged JSON, preserving the original filename and field path. */
function collectTabContext(files: Record<string, any>, tab: string) {
  const rules = TAB_SOURCE_RULES[tab];
  if (!rules) return { sources: {} };
  const sources: Record<string, any> = {};
  for (const [fileName, document] of Object.entries(files)) {
    if (/^generated_ui_/i.test(fileName) || !document || typeof document !== "object") continue;
    if (fileName === "full_merged.json" || fileName === "portals.json") {
      // Don't duplicate huge merged bundles when individual section files are present
      continue;
    }
    const primary = rules.primaryFiles.some((pattern) => pattern.test(fileName));
    if (primary) {
      const hasData = Array.isArray(document) ? document.length > 0 : Object.keys(document).length > 0;
      if (hasData) sources[fileName] = pruneForContext(document, 20);
      continue;
    }
    if (!rules.relatedFiles.test(fileName)) continue;

    const matches: Record<string, any> = {};
    const visited = new WeakSet<object>();
    const walk = (value: any, path: string, depth: number) => {
      if (!value || typeof value !== "object" || depth > 8 || visited.has(value)) return;
      visited.add(value);
      if (Array.isArray(value)) {
        value.slice(0, 10).forEach((item, index) => walk(item, `${path}[${index}]`, depth + 1));
        return;
      }
      for (const [key, child] of Object.entries(value)) {
        const childPath = path ? `${path}.${key}` : key;
        if (/^(batches|input_files)$/i.test(key)) continue;
        if (tab !== "reviews" && /reviews?|ratings?|feedback/i.test(key)) continue;
        const nonEmpty = child != null && (typeof child !== "object" || (Array.isArray(child) ? child.length > 0 : Object.keys(child).length > 0));
        if (rules.relatedFields.test(key) && nonEmpty) {
          matches[childPath] = pruneForContext(child, 10);
          continue;
        }
        walk(child, childPath, depth + 1);
      }
    };
    walk(document, "", 0);
    if (Object.keys(matches).length) {
      const sourceUrls = document.source_urls || document.source_url || document.metadata?.source_url;
      sources[fileName] = {
        source_file: fileName,
        ...(sourceUrls ? { source_urls: sourceUrls } : {}),
        extracted_section_records: matches,
      };
    }
  }
  return { source_policy: "Records grouped by verified source files; empty sources omitted.", sources };
}

function parseGeneratedSchema(content: string): any {
  const cleaned = content.trim().replace(/^```(?:json)?\s*/i, "").replace(/\s*```$/, "");
  try {
    return JSON.parse(cleaned);
  } catch {
    // Some reasoning routes prepend a summary despite JSON mode. Recover the
    // first complete JSON object that is actually a tab schema.
    for (let start = cleaned.indexOf("{"); start >= 0; start = cleaned.indexOf("{", start + 1)) {
      let depth = 0;
      let inString = false;
      let escaped = false;
      for (let i = start; i < cleaned.length; i++) {
        const char = cleaned[i];
        if (inString) {
          if (escaped) escaped = false;
          else if (char === "\\") escaped = true;
          else if (char === '"') inString = false;
          continue;
        }
        if (char === '"') inString = true;
        else if (char === "{") depth++;
        else if (char === "}" && --depth === 0) {
          try {
            const parsed = JSON.parse(cleaned.slice(start, i + 1));
            if (Array.isArray(parsed?.blocks)) return parsed;
          } catch {
            // Continue scanning in case this brace belonged to a prose example.
          }
          break;
        }
      }
    }
    throw new Error("The model did not return a valid UI JSON schema.");
  }
}

function buildPlacementFallback(context: Record<string, any>, collegeName: string) {
  return {
    tabTitle: "Placements",
    tabSubtitle: `Placement records for ${collegeName}`,
    blocks: [],
  };
}

function buildSectionFallback(context: Record<string, any>, tab: string, collegeName: string) {
  return {
    tabTitle: `${tab.charAt(0).toUpperCase()}${tab.slice(1)} · ${collegeName}`,
    tabSubtitle: `Records for ${collegeName}`,
    blocks: [],
  };
}

function isRenderableSchema(schema: any) {
  if (!schema || !Array.isArray(schema.blocks) || schema.blocks.length === 0) return false;
  return schema.blocks.every((block: any) => {
    switch (block?.type) {
      case "stat_cards": return Array.isArray(block.cards);
      case "bar_chart":
      case "line_chart": return Array.isArray(block.data) && Array.isArray(block.series);
      case "pie_chart": return Array.isArray(block.data);
      case "data_table": return Array.isArray(block.columns) && Array.isArray(block.rows || block.data);
      case "timeline": return Array.isArray(block.events || block.items || block.data);
      case "bento_grid":
      case "info_accordion": return Array.isArray(block.items);
      default: return false;
    }
  });
}

// Replace raw source paths emitted by the model with readable source labels,
// and render bare rupee amounts as LPA so the UI never shows "5400000".
function readableSource(path: string): string {
  if (!path) return "";
  const str = String(path).trim();
  const lower = str.toLowerCase();
  if (lower.includes("official") || lower.includes("institutional_records")) return "Official Institutional Records";
  if (lower.includes("shiksha")) return "Shiksha";
  if (lower.includes("nirf") || lower.includes("careers360") || lower.includes("c360")) return "NIRF / Careers360";
  if (lower.includes("collegedunia")) return "Collegedunia";
  if (lower.includes("qs")) return "QS";
  if (lower.includes("the_world") || lower.includes("the_impact") || lower.includes("times_higher") || lower.startsWith("the.") || lower.startsWith("the_")) return "THE";
  if (lower.includes("study_portals") || lower.includes("studyportals")) return "Study Portals";
  if (lower.includes("arwu") || lower.includes("shanghai")) return "ARWU / Shanghai";
  if (str.includes(".") || str.includes("_")) {
    const parts = str.split(/[._]/).filter(Boolean);
    const last = parts[parts.length - 1];
    return last.charAt(0).toUpperCase() + last.slice(1);
  }
  return str;
}

function formatLpa(value: unknown): string | null {
  if (value === null || value === undefined) return null;
  const raw = String(value).trim();
  if (!/^\d+(\.\d+)?$/.test(raw)) return null;
  const num = Number(raw);
  if (!Number.isFinite(num) || num < 100000) return null;
  return `INR ${(num / 100000).toFixed(2).replace(/\.00$/, "")} LPA`;
}

function sanitizeGeneratedSchema(schema: any) {
  if (!schema || !Array.isArray(schema.blocks)) return schema;
  schema.blocks.forEach((block: any) => {
    if (!block) return;

    if (block.type === "stat_cards" && Array.isArray(block.cards)) {
      const seenLabels = new Set<string>();
      block.cards.forEach((card: any, idx: number) => {
        if (!card) return;
        // D2: sanitize subValue if it's a leaked data path
        if (typeof card.subValue === "string" && /[._\[\]]/.test(card.subValue)) {
          card.subValue = readableSource(card.subValue);
        }
        // D1: format package/salary/fee amounts
        const formatted = formatLpa(card.value);
        if (formatted) {
          card.value = formatted;
        } else if (typeof card.value === "string" && /^\d{5,}$/.test(card.value.trim())) {
          const num = Number(card.value.trim());
          if (num >= 100000) {
            card.value = `INR ${(num / 100000).toFixed(2).replace(/\.00$/, "")} LPA`;
          }
        }
        // D3: deduplicate identical labels
        const rawLabel = String(card.label || "Metric").trim();
        if (seenLabels.has(rawLabel.toLowerCase())) {
          const suffix = card.subValue && !/[._\[\]]/.test(card.subValue)
            ? ` (${card.subValue})`
            : ` (${idx + 1})`;
          card.label = `${rawLabel}${suffix}`;
        }
        seenLabels.add(String(card.label).toLowerCase());
      });
    }

    if (block.type === "data_table") {
      if (Array.isArray(block.columns)) {
        block.columns.forEach((col: any) => {
          if (col && typeof col.header === "string") {
            col.header = readableSource(col.header);
          }
        });
      }
      const rows = Array.isArray(block.rows) ? block.rows : Array.isArray(block.data) ? block.data : [];
      rows.forEach((row: any) => {
        if (!row || typeof row !== "object") return;
        Object.keys(row).forEach((k) => {
          const cellVal = row[k];
          if (typeof cellVal === "string" && (cellVal.includes(".") || cellVal.includes("_")) && /[a-z]/i.test(cellVal)) {
            row[k] = readableSource(cellVal);
          } else {
            const formatted = formatLpa(cellVal);
            if (formatted) row[k] = formatted;
          }
        });
      });
    }

    if ((block.type === "bar_chart" || block.type === "line_chart") && Array.isArray(block.series)) {
      block.series.forEach((s: any) => {
        if (s && typeof s.name === "string") {
          s.name = readableSource(s.name);
        }
      });
    }
  });
  return schema;
}

// Allowed tabs whitelist to prevent path traversal
const ALLOWED_TABS = new Set([
  "overview",
  "rankings",
  "programs",
  "admissions",
  "departments",
  "placements",
  "fees",
  "scholarships",
  "campus",
  "reviews",
  "events",
  "online",
  "student-statistics",
  "student_stats",
]);

export async function POST(req: NextRequest) {
  try {
    const body = await req.json();
    const { collegeName, tab, country, year, refresh = false } = body;

    if (!collegeName || !tab) {
      return NextResponse.json(
        { error: "collegeName and tab parameters are required" },
        { status: 400 }
      );
    }

    const cleanTab = String(tab).toLowerCase().trim();
    if (!ALLOWED_TABS.has(cleanTab)) {
      return NextResponse.json(
        { error: "Invalid tab name specified" },
        { status: 400 }
      );
    }

    const safeCountry = country ? String(country).replace(/[^a-zA-Z0-9_\s-]/g, "").trim() : undefined;
    const safeYear = year ? String(year).replace(/[^0-9]/g, "").trim() : undefined;
    const cacheParams = new URLSearchParams({ name: String(collegeName), tab: cleanTab });
    if (safeCountry) cacheParams.set("country", safeCountry);
    if (safeYear) cacheParams.set("year", safeYear);
    const cacheUrl = `${ORCHESTRATOR_URL}/api/college/generated-ui?${cacheParams.toString()}`;

    // ─── 1. Ask the Go orchestrator for its year-specific disk cache ───
    if (!refresh) {
      try {
        const cacheRes = await fetch(cacheUrl, { signal: AbortSignal.timeout(8000) });
        if (cacheRes.ok) {
          const cachedData = await cacheRes.json();
          if (isRenderableSchema(cachedData)) {
            return NextResponse.json({
              success: true,
              cached: true,
              tab: cleanTab,
              collegeName,
              resolved_year: cacheRes.headers.get("X-Resolved-Year") || safeYear,
              data: sanitizeGeneratedSchema(cachedData),
            });
          }
        }
      } catch (e) {
        console.warn(`[GenerativeUI] Orchestrator cache read failed for ${cleanTab}; regenerating...`, e);
      }
    }

    // ─── 2. Fetch raw files from Go Orchestrator ───
    const findParams = new URLSearchParams({ name: String(collegeName), slim: "1" });
    if (safeCountry) findParams.set("country", safeCountry);
    if (safeYear) findParams.set("year", safeYear);
    const orchRes = await fetch(
      `${ORCHESTRATOR_URL}/api/find-college?${findParams.toString()}`,
      { signal: AbortSignal.timeout(8000) }
    );
    if (!orchRes.ok) {
      return NextResponse.json(
        { error: "Failed to fetch college records from Go Orchestrator" },
        { status: 502 }
      );
    }

    const orchData = await orchRes.json();
    if (!orchData.found || !orchData.files) {
      return NextResponse.json(
        { error: "College records not found in orchestrator cache" },
        { status: 404 }
      );
    }

    const files = orchData.files;

    // ─── 3. Filter relevant datasets per tab ───
    let relevantContext: Record<string, any> = {};

    switch (cleanTab) {
      case "placements":
        relevantContext = collectPlacementContext(files);
        break;
      default:
        relevantContext = collectTabContext(files, cleanTab);
        break;
    }

    // ─── 4. Instruct Omniroute / GPT-5.6 Combo Model ───
    const systemPrompt = `You are the Principal Generative UI/UX Architect for Top Ranking University (TRU).
Your job is to analyze verified scraped institutional data files and generate a structured JSON specification for the "${tab}" tab.

STRICT DESIGN SYSTEM RULES:
1. Palette:
   - Primary: #070642 (Navy)
   - Accent: #9a3197 (Purple)
   - Soft accent: #e084cd
   - Success: #4ade80
   - Backgrounds: #f8fafc, #ffffff
   - Use only these colors. Do not introduce blue, amber, orange, or other palettes.
2. Accuracy:
   - ONLY use verified numbers, dates, and CTC amounts from the provided context.
   - NEVER hallucinate or invent fake rankings, package figures, or eligibility cutoffs.
   - Preserve each source file, year/batch, category, and metric definition. Show conflicting source reports as separate, labeled entries; never average or silently choose between them.
   - Do not treat similar-sounding counts, categories, or date ranges as interchangeable. Do not infer a metric from counts unless the source explicitly defines the calculation.
   - Include all relevant available records, trends, entities, and source URLs. Empty or missing source files should be omitted.
   - If a specific metric is missing, omit it or state "Not Available".
3. Return ONLY a valid JSON object matching the exact schema below:

{
  "tabTitle": string,
  "tabSubtitle": string,
  "blocks": [
    {
      "type": "stat_cards",
      "title": string,
      "cards": [
        {
          "label": string,
          "value": string | number,
          "subValue": string,
          "highlight": boolean,
          "icon": "Award" | "GraduationCap" | "Briefcase" | "DollarSign" | "Users" | "Building" | "Calendar" | "CheckCircle"
        }
      ]
    },
    {
      "type": "bar_chart",
      "title": string,
      "xKey": string,
      "unit": string,
      "series": [{ "key": string, "name": string, "color": string }],
      "data": [{ "...": "..." }]
    },
    {
      "type": "line_chart",
      "title": string,
      "xKey": string,
      "unit": string,
      "series": [{ "key": string, "name": string, "color": string }],
      "data": [{ "...": "..." }]
    },
    {
      "type": "pie_chart",
      "title": string,
      "data": [{ "name": string, "value": number, "color": string }]
    },
    {
      "type": "data_table",
      "title": string,
      "columns": [{ "header": string, "accessorKey": string }],
      "rows": [{ "...": "..." }]
    },
    {
      "type": "timeline",
      "title": string,
      "events": [{ "event": string, "date": string, "description": string }]
    },
    {
      "type": "bento_grid",
      "title": string,
      "items": [{ "title": string, "category": string, "description": string, "badge": string, "metrics": string }]
    }
  ]
}`;

    const placementSystemPrompt = `You are the Principal Generative UI/UX Architect for Top Ranking University (TRU).
Create a verified placements UI schema from the supplied source records. Return ONLY valid JSON: {"tabTitle":string,"tabSubtitle":string,"blocks":[...]}.
Build each block only when the records contain the data for it; omit any block whose data is absent.
1. "stat_cards" (title: "Placement Highlights" plus the latest batch year when known): one card per reported metric — Highest Package, Average Package, Median Package, Placement Percentage, Students Placed, Companies Visited / Total Recruiters. Use the exact figure with the source's own unit (e.g. "INR 47.5 LPA"), never a bare number. When the same metric has values from different sources, label each card with its source and year (e.g. "Highest Package (Official)", "Highest Package (Shiksha 2024)") so no two cards share a label.
2. "line_chart" or "bar_chart" (title: "Salary Package Trends" plus the year range): one point per year using only the metrics available for that year (highestSalary, averageSalary, medianSalary), with a series entry only for keys that exist.
3. "data_table": Course-wise Placement Packages (columns: Course / Stream, Package / Highest CTC, Source) built from the course-wise package records.
4. "data_table": Top Institutional Recruiters (columns: Recruiter Company, Status / Source) built from the recruiter lists.

STRICT DATA RULES:
- Every figure must come from the supplied records for THIS institution. Never invent numbers and never reuse figures from another institution.
- When sources disagree (e.g. official portal vs Shiksha vs NIRF), keep each value as a separate, labelled card or row; never average or silently choose between them.
- Omit metrics and blocks that are not present rather than filling them with defaults.
- Never output raw stringified JSON in any cell or value.
- Color palette: #070642, #9a3197, #e084cd, #4ade80, #f8fafc, #ffffff.`;

    const userPrompt = `Generate the ${tab} UI for ${collegeName}. Source records are grouped by original file name and field path; preserve those source labels.\n${JSON.stringify(relevantContext, null, 2)}`;

    let generatedUI: any;
    try {
      const completion = await openai.chat.completions.create({
        model: OMNIROUTE_MODEL,
        messages: [
          { role: "system", content: cleanTab === "placements" ? placementSystemPrompt : systemPrompt },
          { role: "user", content: userPrompt },
        ],
        response_format: { type: "json_object" },
        temperature: 0.1,
      }, { timeout: 35000 });
      const rawContent = completion.choices[0]?.message?.content || "{}";
      generatedUI = parseGeneratedSchema(rawContent);
      if (!isRenderableSchema(generatedUI)) throw new Error("The model returned an empty or unsupported UI schema.");
    } catch (error) {
      console.warn(`[GenerativeUI] Model output unusable for ${cleanTab}; returning empty blocks for native UI fallback:`, error);
      return NextResponse.json({
        success: false,
        cached: false,
        tab: cleanTab,
        collegeName,
        data: { tabTitle: cleanTab, tabSubtitle: "", blocks: [] },
      });
    }

    // ─── 5. Delegate durable disk storage to the Go orchestrator ONLY for valid schemas ───
    if (isRenderableSchema(generatedUI)) {
      sanitizeGeneratedSchema(generatedUI);
      try {
        const cacheWrite = await fetch(cacheUrl, {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ data: generatedUI }),
          signal: AbortSignal.timeout(8000),
        });
        if (!cacheWrite.ok) {
          console.warn(`[GenerativeUI] Orchestrator cache write failed for ${cleanTab}: HTTP ${cacheWrite.status}`);
        }
      } catch (err) {
        console.warn("[GenerativeUI] Orchestrator cache write failed:", err);
      }
    }

    return NextResponse.json({
      success: true,
      cached: false,
      tab: cleanTab,
      collegeName,
      data: generatedUI,
    });
  } catch (error: any) {
    console.error("[GenerativeUI Error]:", error);
    return NextResponse.json(
      {
        error: "Failed to generate UI schema",
        details: error?.message || String(error),
      },
      { status: 500 }
    );
  }
}
