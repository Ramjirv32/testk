/**
 * Pure helpers for the Rankings tab. Kept free of React so the same logic can
 * be unit-tested against every college's rankings payload shape:
 *
 *  - rankings payloads vary a lot between colleges (sentence values, band
 *    values such as "1001-1200", ties "=634", "Top 30", sparse years);
 *  - path entries mix multiple ranking bodies and categories per year;
 *  - department rows use `rank` on some colleges and `rank_or_band` on others.
 */

export type SelectionMode = 'latest3' | 'all' | number;

export interface ParsedRank {
  low: number;
  high: number;
  /** Value used to plot on the chart (band midpoint, plus value, exact rank). */
  point: number;
  isBand: boolean;
  isPlus: boolean;
  display: string;
}

export interface NormalizedPathItem {
  year: number;
  body: string;
  category: string;
  rankDisplay: string;
  rawRank: string;
  parsed: ParsedRank | null;
  score: string | number | null;
  naacGrade: string | null;
  sourceUrl: string | null;
}

export interface NormalizedDepartment {
  department: string;
  rankDisplay: string;
  rawRank: string;
  body: string;
  year: number | null;
  score: string | number | null;
  grade: string | null;
  sourceUrl: string | null;
  parsed: ParsedRank | null;
}

export interface SmartHeadline {
  main: string;
  detail?: string;
  isRankLike: boolean;
}

export interface HeadlineCard extends SmartHeadline {
  label: string;
  sourceUrl?: string | null;
}

export interface ChartPoint {
  year: number;
  parsed: ParsedRank;
  score?: string | number | null;
}

export interface ChartSeries {
  key: string;
  name: string;
  shortName: string;
  body: string;
  category: string;
  points: ChartPoint[];
}

const MISSING_WORDS = new Set([
  '',
  '-',
  '—',
  '–',
  'n/a',
  'na',
  'null',
  'undefined',
  'not available',
  'not_available',
  'not ranked',
  'not_ranked',
  'not stated in provided information',
  'not available in supplied information',
]);

export function isBlankRank(value: any): boolean {
  if (value === null || value === undefined) return true;
  if (typeof value === 'number') return !Number.isFinite(value) || value === 0;
  if (typeof value === 'string') return MISSING_WORDS.has(value.trim().toLowerCase());
  return false;
}

export function cleanRankText(value: any): string {
  if (isBlankRank(value)) return '';
  return String(value).replace(/\s+/g, ' ').trim();
}

export function isHttpUrl(value: any): value is string {
  return typeof value === 'string' && /^https?:\/\//i.test(value.trim());
}

export function yearNumber(value: any): number {
  if (typeof value === 'number' && Number.isFinite(value)) return value;
  const match = String(value ?? '').match(/\d{4}/);
  if (!match) return 0;
  const n = parseInt(match[0], 10);
  return Number.isFinite(n) ? n : 0;
}

/** Human-readable rank text, with duplicated "#=" / "# " prefixes normalised. */
export function formatRankDisplay(value: any): string {
  let s = cleanRankText(value);
  if (!s) return '';
  s = s.replace(/^#\s*=\s*/, '#').replace(/^#\s+(?=\d)/, '#');
  return s;
}

/**
 * Parse a rank or band into a plottable numeric range.
 * Handles: "54", "#8", "=634", "#=474", "651-700", "401-450th", "1801–2000",
 * "1401+", "2001+", "Top 30". Returns null for sentence values.
 */
export function parseRank(value: any): ParsedRank | null {
  let s = cleanRankText(value);
  if (!s) return null;
  s = s.replace(/^[#=\s]+/, '');

  const band = s.match(/^(\d{1,4})\s*[-–—]\s*(\d{1,4})(?:\s*(?:th|st|nd|rd))?$/i);
  if (band) {
    const low = Number(band[1]);
    const high = Number(band[2]);
    if (low > 0 && high >= low) {
      return {
        low,
        high,
        point: Math.round((low + high) / 2),
        isBand: true,
        isPlus: false,
        display: `${low}-${high}`,
      };
    }
    return null;
  }

  const plus = s.match(/^(\d{1,4})(?:\s*(?:th|st|nd|rd))?\s*\+$/i);
  if (plus) {
    const n = Number(plus[1]);
    if (n > 0) {
      return { low: n, high: n, point: n, isBand: false, isPlus: true, display: `${n}+` };
    }
    return null;
  }

  const num = s.match(/^(\d{1,4})(?:\s*(?:th|st|nd|rd))?$/i);
  if (num) {
    const n = Number(num[1]);
    if (n > 0) {
      return { low: n, high: n, point: n, isBand: false, isPlus: false, display: String(n) };
    }
    return null;
  }

  const top = s.match(/^top\s+(\d{1,4})$/i);
  if (top) {
    const n = Number(top[1]);
    if (n > 0) {
      return { low: n, high: n, point: n, isBand: false, isPlus: false, display: `Top ${n}` };
    }
  }
  return null;
}

/**
 * Turn a raw scalar ranking value into a compact headline + optional detail.
 * Examples:
 *   "33 (QS Global MBA Rankings 2025); 54 (...)"     -> main "#33", detail "(QS ...)"
 *   "#1 Business School in Sydney / New South Wales" -> main "#1", detail "Business School..."
 *   "8th in India (NIRF 2025 University ranking)"     -> main "#8", detail "in India (NIRF...)"
 *   "1201-1400"                                       -> main "#1201-1400"
 *   "Top tier; #1 in Sydney"                          -> main "Top tier", detail "#1 in Sydney"
 */
export function smartHeadline(raw: any): SmartHeadline | null {
  let s = cleanRankText(raw);
  if (!s) return null;
  // "#=87 (...)" / "##1 thing" are malformed/tied prefixes — normalise so the
  // number is parsed as the headline and never rendered as "##=87" / "##1".
  s = s.replace(/^[#=\s]+/, '');

  const pure = parseRank(s);
  if (pure) {
    const prefix = /^top\s/i.test(pure.display) ? '' : '#';
    return { main: `${prefix}${pure.display}`, isRankLike: true };
  }

  const lead = s.match(
    /^[#=]?\s*(\d{1,4})(?:\s*[-–—]\s*(\d{1,4}))?(?:\s*(?:th|st|nd|rd))?(\s*\+)?(?=\s|\(|\)|,|;|[-–—]|$)/i,
  );
  if (lead) {
    const low = lead[1];
    const high = lead[2];
    const plus = lead[3] ? '+' : '';
    const token = high ? `${low}–${high}${plus}` : `${low}${plus}`;
    const rest = s.slice(lead[0].length).replace(/^[\s,;:–—-]+/, '').trim();
    return { main: `#${token}`, detail: rest || undefined, isRankLike: true };
  }

  const topNumber = s.match(/^(top\s+\d{1,4})\b(.*)$/i);
  if (topNumber) {
    const rest = topNumber[2].replace(/^[\s,;:–—(]+/, '').trim();
    return { main: topNumber[1], detail: rest || undefined, isRankLike: false };
  }

  const top = s.match(/^(top[^;,(]*)(.*)$/i);
  if (top) {
    const main = top[1].trim();
    const rest = top[2].replace(/^[\s,;:–—(]+/, '').trim();
    return {
      main: main.length > 28 ? `${main.slice(0, 26)}…` : main,
      detail: rest || undefined,
      isRankLike: false,
    };
  }

  if (s.length <= 8 && !/\s/.test(s)) return { main: s, isRankLike: false };

  const seg = s.split(/[;(]/)[0].trim();
  if (seg && seg.length <= 40) {
    const idx = s.indexOf(seg) + seg.length;
    const rest = s.slice(idx).replace(/^[\s,;:(]+/, '').trim();
    return { main: seg, detail: rest || undefined, isRankLike: false };
  }
  return { main: `${s.slice(0, 28)}…`, detail: s, isRankLike: false };
}

/** Normalize any path array shape into year-sorted entries (newest first later). */
export function normalizePath(rawPath: any): NormalizedPathItem[] {
  if (!Array.isArray(rawPath)) return [];
  const out: NormalizedPathItem[] = [];
  for (const r of rawPath) {
    if (!r || typeof r !== 'object') continue;
    const year = yearNumber(r.year);
    if (!year) continue;
    const rawRank = r.rank_or_band ?? r.rank ?? r.rank_band ?? '';
    const rankDisplay = formatRankDisplay(rawRank);
    const body = String(r.ranking_body || r.body || 'Ranking').trim() || 'Ranking';
    const category = String(r.category || r.ranking_category || '').trim();
    const score = r.score === '' || r.score === undefined ? null : r.score;
    const naacGrade = r.naac_grade ? String(r.naac_grade) : null;
    if (!rankDisplay && score === null && !naacGrade) continue;
    const rawSource = r.source_url || r.source;
    out.push({
      year,
      body,
      category,
      rankDisplay,
      rawRank: String(rawRank ?? ''),
      parsed: parseRank(rawRank),
      score,
      naacGrade,
      sourceUrl: isHttpUrl(rawSource) ? rawSource.trim() : null,
    });
  }
  return out;
}

export function normalizeDepartments(raw: any): NormalizedDepartment[] {
  if (!Array.isArray(raw)) return [];
  const out: NormalizedDepartment[] = [];
  for (const d of raw) {
    if (!d || typeof d !== 'object') continue;
    const name = String(d.department || d.subject || d.name || '').trim();
    if (!name) continue;
    const rawRank = d.rank_or_band ?? d.rank ?? d.rank_band ?? '';
    const rankDisplay = formatRankDisplay(rawRank);
    const grade = d.grade ?? d.naac_grade ?? null;
    const score = d.score === '' || d.score === undefined ? null : d.score;
    if (!rankDisplay && !grade && score === null) continue;
    const rawSource = d.source_url || d.source || d.url;
    out.push({
      department: name,
      rankDisplay: rankDisplay || (grade ? String(grade) : ''),
      rawRank: String(rawRank ?? ''),
      body: String(d.ranking_body || d.body || '').trim(),
      year: d.year ? yearNumber(d.year) || null : null,
      score,
      grade: grade ? String(grade) : null,
      sourceUrl: isHttpUrl(rawSource) ? rawSource.trim() : null,
      parsed: parseRank(rawRank),
    });
  }
  return out;
}

export function getAvailableYears(
  path: NormalizedPathItem[],
  departments: NormalizedDepartment[],
  latestYear?: any,
): number[] {
  const set = new Set<number>();
  path.forEach((p) => set.add(p.year));
  departments.forEach((d) => {
    if (d.year) set.add(d.year);
  });
  const years = Array.from(set)
    .filter((y) => y >= 1990 && y <= 2100)
    .sort((a, b) => b - a);
  if (!years.length) {
    const fallback = yearNumber(latestYear);
    if (fallback >= 1990 && fallback <= 2100) years.push(fallback);
  }
  return years;
}

export interface SelectionRange {
  /** Years to draw on the trend chart (at most 6). */
  chartYears: number[];
  /** Years to list in the year-by-year results section. */
  listYears: number[];
  /** Years considered "current" for department filtering. */
  scopeYears: Set<number>;
}

export function resolveSelection(selection: SelectionMode, years: number[]): SelectionRange {
  if (selection === 'latest3') {
    const list = years.slice(0, 3);
    return { chartYears: list, listYears: list, scopeYears: new Set(list) };
  }
  if (selection === 'all') {
    return {
      chartYears: years.slice(0, 6),
      listYears: years,
      scopeYears: new Set(years),
    };
  }
  return {
    chartYears: years.slice(0, 6),
    listYears: [selection],
    scopeYears: new Set([selection]),
  };
}

export function filterDepartments(
  items: NormalizedDepartment[],
  selection: SelectionMode,
  years: number[],
): NormalizedDepartment[] {
  const scope = resolveSelection(selection, years).scopeYears;
  const eligible = items.filter((d) => d.year === null || scope.has(d.year));
  const map = new Map<string, NormalizedDepartment>();
  for (const d of eligible) {
    const key = d.department.toLowerCase();
    const prev = map.get(key);
    if (!prev) {
      map.set(key, d);
      continue;
    }
    const prevYear = prev.year ?? 0;
    const curYear = d.year ?? 0;
    if (curYear > prevYear) map.set(key, d);
    else if (curYear === prevYear && !prev.parsed && d.parsed) map.set(key, d);
  }
  return Array.from(map.values());
}

function nirfPathEntry(path: NormalizedPathItem[]): NormalizedPathItem | undefined {
  return [...path]
    .filter((p) => /nirf/i.test(p.body) && p.rankDisplay)
    .sort((a, b) => b.year - a.year)[0];
}

export function buildHeadlineCards(
  payload: Record<string, any>,
  path: NormalizedPathItem[],
): HeadlineCard[] {
  const cards: HeadlineCard[] = [];

  const addScalar = (label: string, raw: any) => {
    const smart = smartHeadline(raw);
    if (!smart) return;
    cards.push({ label, ...smart, sourceUrl: null });
  };

  addScalar('QS World Rank', payload.qs_world_rank);
  addScalar('THE World Rank', payload.the_world_rank);
  addScalar('ARWU / Shanghai Rank', payload.arwu_shanghai_rank);
  addScalar('US News Global Rank', payload.us_news_global_rank);
  addScalar('QS Regional Rank', payload.qs_regional_rank);

  const nirfScalar = payload.nirf_rank_or_band ?? payload.nirf_rank ?? null;
  if (cleanRankText(nirfScalar)) {
    const smart = smartHeadline(nirfScalar);
    if (smart) {
      cards.push({
        label: 'NIRF Ranking',
        ...smart,
        detail:
          smart.detail ||
          (payload.nirf_score !== null && payload.nirf_score !== undefined && payload.nirf_score !== ''
            ? `Score ${payload.nirf_score}`
            : undefined),
        sourceUrl: null,
      });
    }
  } else {
    const nirf = nirfPathEntry(path);
    if (nirf) {
      const smart = smartHeadline(nirf.rankDisplay);
      if (smart) {
        const detail = [
          nirf.category,
          String(nirf.year),
          nirf.score !== null && nirf.score !== '' ? `Score ${nirf.score}` : '',
        ]
          .filter(Boolean)
          .join(' · ');
        cards.push({
          label: 'NIRF Ranking',
          main: smart.main,
          detail,
          isRankLike: smart.isRankLike,
          sourceUrl: nirf.sourceUrl,
        });
      }
    }
  }

  if (cleanRankText(payload.naac_grade) || cleanRankText(payload.naac_cgpa)) {
    cards.push({
      label: 'NAAC Accreditation',
      main: cleanRankText(payload.naac_grade) || 'Accredited',
      detail: cleanRankText(payload.naac_cgpa) ? `CGPA: ${payload.naac_cgpa}` : 'Institutional Grade',
      isRankLike: false,
      sourceUrl: null,
    });
  } else {
    const naac = [...path]
      .filter((p) => /naac/i.test(p.body) && p.rankDisplay)
      .sort((a, b) => b.year - a.year)[0];
    if (naac) {
      cards.push({
        label: 'NAAC Accreditation',
        main: naac.rankDisplay,
        detail: [naac.category, String(naac.year)].filter(Boolean).join(' · '),
        isRankLike: false,
        sourceUrl: naac.sourceUrl,
      });
    }
  }

  const national = smartHeadline(payload.national_rank);
  if (national) {
    const nirfCard = cards.find((c) => c.label === 'NIRF Ranking');
    const duplicateOfNirf =
      !!nirfCard &&
      nirfCard.main === national.main &&
      !/qs|the|world|shanghai|arwu|us news/i.test(national.detail || '');
    if (!duplicateOfNirf) {
      cards.push({ label: 'National Standing', ...national, sourceUrl: null });
    }
  }

  addScalar('State Standing', payload.state_rank);

  // Some colleges (e.g. business schools) publish no scalar headline fields
  // at all — fall back to the newest path entries so the section still leads
  // with their real ranking results instead of an empty space.
  if (cards.length === 0 && path.length > 0) {
    const newestYear = Math.max(...path.map((p) => p.year));
    const newest = path
      .filter((p) => p.year === newestYear && p.rankDisplay)
      .slice(0, 3);
    for (const entry of newest) {
      const smart = smartHeadline(entry.rankDisplay);
      if (!smart) continue;
      const detail = [
        entry.category && !/^overall$/i.test(entry.category) ? entry.category : '',
        String(entry.year),
        entry.score !== null && entry.score !== '' ? `Score ${entry.score}` : '',
      ]
        .filter(Boolean)
        .join(' · ');
      cards.push({
        label: entry.body,
        main: smart.main,
        detail: smart.detail || detail,
        isRankLike: smart.isRankLike,
        sourceUrl: entry.sourceUrl,
      });
    }
  }

  return cards;
}

/**
 * Build chart series grouped by ranking body + category. Each series needs at
 * least two numeric points inside the selected chart years; single-year values
 * stay in the results cards below the chart.
 */
export function buildChartSeries(
  path: NormalizedPathItem[],
  chartYears: number[],
  maxSeries = 5,
): ChartSeries[] {
  const yearSet = new Set(chartYears);
  const groups = new Map<
    string,
    {
      name: string;
      shortName: string;
      body: string;
      category: string;
      points: Map<number, ChartPoint>;
    }
  >();

  for (const item of path) {
    if (!item.parsed || !yearSet.has(item.year)) continue;
    const rawCategory = item.category.trim();
    const isGenericCategory =
      !rawCategory ||
      /^overall\b/i.test(rawCategory) ||
      /^world university rankings\b/i.test(rawCategory) ||
      /^qs world university rankings\b/i.test(rawCategory);
    const category = isGenericCategory ? '' : rawCategory;
    const key = `${item.body}||${category.toLowerCase()}`;
    let g = groups.get(key);
    if (!g) {
      const name = category ? `${item.body} — ${category}` : item.body;
      const shortName = name.length > 34 ? `${name.slice(0, 32)}…` : name;
      g = { name, shortName, body: item.body, category, points: new Map() };
      groups.set(key, g);
    }
    const existing = g.points.get(item.year);
    if (!existing) {
      g.points.set(item.year, { year: item.year, parsed: item.parsed, score: item.score });
    } else if (existing.parsed.isBand && !item.parsed.isBand) {
      g.points.set(item.year, { year: item.year, parsed: item.parsed, score: item.score });
    }
  }

  const series: ChartSeries[] = [];
  groups.forEach((g, key) => {
    const points = Array.from(g.points.values()).sort((a, b) => a.year - b.year);
    if (points.length >= 2) {
      series.push({
        key,
        name: g.name,
        shortName: g.shortName,
        body: g.body,
        category: g.category,
        points,
      });
    }
  });

  series.sort((a, b) => {
    if (b.points.length !== a.points.length) return b.points.length - a.points.length;
    const aLatest = a.points[a.points.length - 1]?.year ?? 0;
    const bLatest = b.points[b.points.length - 1]?.year ?? 0;
    if (bLatest !== aLatest) return bLatest - aLatest;
    return a.name.localeCompare(b.name);
  });

  // maxSeries <= 0 means "no cap" (split view needs every series).
  return maxSeries > 0 ? series.slice(0, maxSeries) : series;
}

/** Human-readable text for arbitrary nested data in the catch-all section. */
/**
 * Ranking family for one body name, so QS World / QS Subject / QS Regional
 * can be selected together as "QS", THE + THE Subject as "THE", and so on.
 * Unknown bodies keep their own cleaned name as the family label.
 */
export function rankingFamily(body: any): string {
  const b = String(body || '').trim();
  if (!b) return 'Other';
  if (/\bQS\b/i.test(b)) return 'QS';
  if (/\bTHE\b|Times Higher Education/i.test(b)) return 'THE';
  if (/NIRF/i.test(b)) return 'NIRF';
  if (/ARWU|Shanghai/i.test(b)) return 'ARWU';
  if (/US\s*News/i.test(b)) return 'US News';
  if (/\bFT\b|Financial Times/i.test(b)) return 'FT';
  if (/^NAAC\b/i.test(b)) return 'NAAC';
  if (/^Other$/i.test(b)) return 'Other';
  if (/National/i.test(b)) return 'National';
  if (/Regional/i.test(b)) return 'Regional';
  return b.replace(/\s+/g, ' ');
}

export function valueText(value: any): string {
  if (value === null || value === undefined || value === '') return '—';
  if (Array.isArray(value)) return value.map((v) => valueText(v)).join(', ');
  if (typeof value === 'object') {
    const parts = Object.entries(value)
      .filter(([, v]) => v !== null && v !== undefined && v !== '' && !(Array.isArray(v) && v.length === 0))
      .map(([k, v]) => `${titleLabel(k)}: ${valueText(v)}`);
    return parts.length ? parts.join(' · ') : '—';
  }
  return String(value).trim();
}

export function titleLabel(key: string): string {
  return key
    .replace(/[_-]+/g, ' ')
    .replace(/\b\w/g, (c) => c.toUpperCase())
    .replace(/\bId\b/g, 'ID')
    .replace(/\bUrl\b/g, 'URL')
    .replace(/\bUg\b/g, 'UG')
    .replace(/\bPg\b/g, 'PG')
    .replace(/\bPhd\b/g, 'PhD');
}

export function isPlainEmpty(value: any): boolean {
  if (value === null || value === undefined) return true;
  if (typeof value === 'string') return value.trim() === '';
  if (Array.isArray(value)) return value.length === 0;
  if (typeof value === 'object') return Object.keys(value).length === 0;
  return false;
}

export function toStringList(value: any): string[] {
  if (Array.isArray(value)) {
    return value
      .map((v) => (typeof v === 'string' ? v.trim() : valueText(v)))
      .filter((v) => v && v !== '—' && v.toLowerCase() !== 'null');
  }
  if (typeof value === 'string' && value.trim()) return [value.trim()];
  return [];
}
