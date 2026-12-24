import { describe, expect, test } from 'vitest';
import {
  buildChartSeries,
  buildHeadlineCards,
  filterDepartments,
  getAvailableYears,
  normalizeDepartments,
  normalizePath,
  parseRank,
  rankingFamily,
  resolveSelection,
  smartHeadline,
} from './ranking-utils';

describe('ranking-utils', () => {
  test('parseRank handles ranks, ties, bands and plus values', () => {
    expect(parseRank('54')).toMatchObject({ point: 54, isBand: false, isPlus: false });
    expect(parseRank('#8')).toMatchObject({ point: 8 });
    expect(parseRank('=634')).toMatchObject({ point: 634 });
    expect(parseRank('#=474')).toMatchObject({ point: 474 });
    expect(parseRank('651-700')).toMatchObject({ low: 651, high: 700, isBand: true, point: 676 });
    expect(parseRank('401-450th')).toMatchObject({ low: 401, high: 450, isBand: true });
    expect(parseRank('1801–2000')).toMatchObject({ low: 1801, high: 2000, isBand: true });
    expect(parseRank('1401+')).toMatchObject({ point: 1401, isPlus: true });
    expect(parseRank('2001+')).toMatchObject({ point: 2001, isPlus: true });
    expect(parseRank('Top 30')).toMatchObject({ point: 30 });
    expect(parseRank('Top tier; #1 in Sydney')).toBeNull();
    expect(parseRank('1 in Australia; #1 globally')).toBeNull();
    expect(parseRank('A++')).toBeNull();
  });

  test('smartHeadline keeps main compact and never produces double hash', () => {
    expect(smartHeadline('33 (QS Global MBA Rankings 2025); 54 (QS International Trade Ranking)')).toMatchObject({
      main: '#33',
    });
    expect(smartHeadline('#1 Business School in Sydney / New South Wales')).toMatchObject({
      main: '#1',
    });
    expect(smartHeadline('8th in India (NIRF 2025 University ranking)')).toMatchObject({
      main: '#8',
    });
    expect(smartHeadline('#=87 (QS Asian University Rankings - Eastern Asia)')).toMatchObject({
      main: '#87',
    });
    expect(smartHeadline('Top 30 globally')).toMatchObject({ main: 'Top 30', detail: 'globally' });
    expect(smartHeadline('Top tier; #1 in Sydney')).toMatchObject({
      main: 'Top tier',
      detail: '#1 in Sydney',
    });
    expect(smartHeadline('A++')?.main).toBe('A++');
    for (const raw of ['#=474', '##1 thing', '#1 Business School', '=634']) {
      expect(smartHeadline(raw)?.main || '').not.toContain('##');
    }
  });

  test('path normalization supports rank_or_band and legacy rank/rank_band fields', () => {
    const path = normalizePath([
      { year: 2025, ranking_body: 'QS World', category: 'Overall', rank: 33 },
      { year: 2024, ranking_body: 'QS World', category: 'Overall', rank_band: '601-700' },
      { year: 2023, ranking_body: 'THE', category: 'World', rank_or_band: '651-700' },
    ]);
    expect(path).toHaveLength(3);
    expect(path[0]).toMatchObject({ year: 2025, body: 'QS World', rankDisplay: '33' });
    expect(path[1].parsed).toMatchObject({ isBand: true, low: 601, high: 700 });
  });

  test('chart series group by body/category, merge generic Overall, and need 2+ points', () => {
    const path = normalizePath([
      { year: 2027, ranking_body: 'QS World', category: 'Overall', rank_or_band: '1201-1400' },
      { year: 2025, ranking_body: 'QS World', category: 'Overall', rank_or_band: '1001-1200' },
      { year: 2024, ranking_body: 'QS World', category: 'World University Rankings', rank_or_band: '1001-1200' },
      { year: 2025, ranking_body: 'NIRF', category: 'University', rank_or_band: '8' },
      { year: 2024, ranking_body: 'NIRF', category: 'University', rank_or_band: '7' },
      { year: 2025, ranking_body: 'THE', category: 'World', rank_or_band: 'single' },
    ]);
    const series = buildChartSeries(path, [2027, 2026, 2025, 2024], 5);
    const qs = series.find((s) => s.body === 'QS World');
    expect(qs?.points.map((p) => p.year)).toEqual([2024, 2025, 2027]);
    expect(qs).toBeDefined();
    expect(series.find((s) => s.body === 'THE')).toBeUndefined();
    expect(series.find((s) => s.body === 'NIRF' && s.category === 'University')?.points).toHaveLength(2);
  });

  test('Antwerp-like college with no scalar ranks falls back to newest path entries for cards', () => {
    const path = normalizePath([
      { year: 2027, ranking_body: 'QS Subject', category: 'Master in Management', rank_or_band: '69' },
      { year: 2026, ranking_body: 'Other', category: 'FT Masters in Management', rank_or_band: '64' },
    ]);
    const cards = buildHeadlineCards({}, path);
    expect(cards.length).toBeGreaterThan(0);
    expect(cards[0].main).toBe('#69');
  });

  test('departments read the rank field, not just rank_or_band, and filter by year', () => {
    const depts = normalizeDepartments([
      { department: 'Medicine', rank: '9', ranking_body: 'NIRF', year: 2025 },
      { department: 'Medicine', rank: '11', ranking_body: 'NIRF', year: 2024 },
      { department: 'Engineering', rank: '23', ranking_body: 'NIRF', year: 2024 },
    ]);
    expect(depts.every((d) => d.rankDisplay && d.rankDisplay !== '-')).toBe(true);
    const latest = filterDepartments(depts, 'latest3', [2025, 2024, 2023]);
    expect(latest.find((d) => d.department === 'Medicine')?.rankDisplay).toBe('9');
    const only2024 = filterDepartments(depts, 2024, [2025, 2024, 2023]);
    expect(only2024.map((d) => d.department).sort()).toEqual(['Engineering', 'Medicine']);
  });

  test('rankingFamily groups QS/THE/NIRF variants and keeps unknown bodies', () => {
    expect(rankingFamily('QS World')).toBe('QS');
    expect(rankingFamily('QS Subject')).toBe('QS');
    expect(rankingFamily('QS Rankings 2027')).toBe('QS');
    expect(rankingFamily('THE')).toBe('THE');
    expect(rankingFamily('THE Subject')).toBe('THE');
    expect(rankingFamily('NIRF')).toBe('NIRF');
    expect(rankingFamily('ARWU')).toBe('ARWU');
    expect(rankingFamily('US News')).toBe('US News');
    expect(rankingFamily('Other')).toBe('Other');
    expect(rankingFamily('Financial Times')).toBe('FT');
    expect(rankingFamily('National')).toBe('National');
    expect(rankingFamily('EduRank')).toBe('EduRank');
    expect(rankingFamily('')).toBe('Other');

    // AGSM-style mixed path filtered down to QS alone
    const path = normalizePath([
      { year: 2027, ranking_body: 'QS Subject', category: 'International Trade', rank_or_band: '54' },
      { year: 2025, ranking_body: 'QS Subject', category: 'Global MBA', rank_or_band: '33' },
      { year: 2026, ranking_body: 'Other', category: 'FT Full-Time MBA', rank_or_band: '48' },
      { year: 2025, ranking_body: 'Other', category: 'FT Full-Time MBA', rank_or_band: '67' },
      { year: 2026, ranking_body: 'National', category: 'AFR BOSS', rank_or_band: 'Top tier' },
    ]);
    const qsOnly = path.filter((p) => rankingFamily(p.body) === 'QS');
    expect(qsOnly).toHaveLength(2);
    expect(qsOnly.every((p) => p.parsed !== null)).toBe(true);
  });

  test('available years come from path + departments, and chart years cap at 6 for All', () => {
    const path = normalizePath([{ year: 2027, ranking_body: 'QS', rank_or_band: '10' }]);
    const depts = normalizeDepartments([{ department: 'Law', rank: '8', year: 2021 }]);
    const years = getAvailableYears(path, depts, 2027);
    expect(years).toEqual([2027, 2021]);
    const tenYears = [2030, 2029, 2028, 2027, 2026, 2025, 2024, 2023, 2022, 2021];
    expect(resolveSelection('latest3', tenYears).chartYears).toHaveLength(3);
    expect(resolveSelection('all', tenYears).chartYears).toHaveLength(6);
    expect(resolveSelection('all', tenYears).listYears).toHaveLength(10);
  });
});
