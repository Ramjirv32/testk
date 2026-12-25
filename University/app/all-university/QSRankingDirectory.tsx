'use client';

import { useCallback, useEffect, useMemo, useRef, useState, type SyntheticEvent } from 'react';
import Image from 'next/image';
import styles from './all-university.module.css';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

type Ranking = {
  ranking_year: number;
  rank: string;
  rank_order: number;
  score: string;
  name: string;
  inner_url: string;
  location: string;
  country: string;
  logo_url: string;
  logo_path: string;
  is_qs_ranked?: boolean;
  // QS publishes "=2" for a shared rank; the API splits it into rank + tied.
  tied?: boolean;
  // "college" rows come from college_details (shown first); "qs" rows are the
  // selected edition's ranking rows.
  source?: 'qs' | 'college';
  // College profiles can fall back to another ranking body (THE, ARWU, a
  // regional/subject table) when the QS overall table has no row for them.
  rank_label?: string;
  rank_detail?: string;
  score_label?: string;
};

export type RankingResponse = {
  items: Ranking[];
  countries: string[];
  page: number;
  per_page: number;
  total_items: number;
  college_total?: number;
  qs_total?: number;
  total_pages: number;
  ranking_year: number;
  available_years?: number[];
  cache: string;
};

export type DirectoryInitialQuery = {
  dataset: 'qs' | 'all';
  page: number;
  search: string;
  country: string;
  year: string;
  rankBand: string;
  scoreMin: string;
  discipline: string;
  format: string;
  degree: string;
  special_program: string;
};

const PAGE_SIZE = 25;
const DEFAULT_LOGO = '/images/qs-universities/qs-university-default.jpg';
// Tuition Fee and University Type are intentionally absent: the profile
// collection only carries those fields for ~14 of 1,504 ranked universities, so
// every selection returned an empty page.
const FILTER_OPTIONS = {
  discipline: ['Business & Management', 'Engineering & Technology', 'Computer Science', 'Medicine & Health', 'Arts & Humanities', 'Natural Sciences', 'Social Sciences', 'Law', 'Education'],
  format: ['On-Campus', 'Blended'],
  degree: ['Undergraduate', 'Postgraduate', 'PhD'],
  special_program: ['Executive', 'Joint'],
} as const;

type ProfileFilterKey = keyof typeof FILTER_OPTIONS;
type ProfileFilters = Record<ProfileFilterKey, string>;
const EMPTY_PROFILE_FILTERS: ProfileFilters = {
  discipline: '', format: '', degree: '', special_program: '',
};

// QS marks a shared rank with a leading "=". The marker is stored separately as
// `tied`, so the number prints plainly and the badge carries the tie.
function displayRank(rank: string) {
  const cleaned = String(rank ?? '').trim().replace(/^=+\s*/, '');
  if (!cleaned || cleaned === 'n/a') return '—';
  return cleaned;
}

function hasPublishedRank(university: Ranking) {
  return /\d/.test(String(university.rank ?? ''));
}

function visiblePages(current: number, total: number) {
  const pages = new Set([1, total]);
  for (let page = current - 2; page <= current + 2; page += 1) {
    if (page > 0 && page <= total) pages.add(page);
  }
  return [...pages].sort((a, b) => a - b);
}

export default function QSRankingDirectory({
  initialData = null,
  initialQuery,
}: {
  initialData?: RankingResponse | null;
  initialQuery?: DirectoryInitialQuery;
} = {}) {
  const [dataset, setDataset] = useState<'qs' | 'all'>(initialQuery?.dataset || 'qs');
  const [data, setData] = useState<RankingResponse | null>(initialData ?? null);
  const [page, setPage] = useState(initialQuery?.page || 1);
  const [searchInput, setSearchInput] = useState(initialQuery?.search || '');
  const [search, setSearch] = useState(initialQuery?.search || '');
  const [country, setCountry] = useState(initialQuery?.country || '');
  const [year, setYear] = useState(initialQuery?.dataset === 'all' ? '' : initialQuery?.year || '');
  const [rankBand, setRankBand] = useState(initialQuery?.dataset === 'all' ? '' : initialQuery?.rankBand || '');
  const [scoreMin, setScoreMin] = useState(initialQuery?.dataset === 'all' ? '' : initialQuery?.scoreMin || '');
  const [profileFilters, setProfileFilters] = useState<ProfileFilters>(() => ({
    discipline: initialQuery?.discipline || '',
    format: initialQuery?.dataset === 'all' ? initialQuery?.format || '' : '',
    degree: initialQuery?.dataset === 'all' ? initialQuery?.degree || '' : '',
    special_program: initialQuery?.dataset === 'all' ? initialQuery?.special_program || '' : '',
  }));
  const [loading, setLoading] = useState(!initialData);
  const [error, setError] = useState('');
  const [refreshTick, setRefreshTick] = useState(0);
  const [urlReady, setUrlReady] = useState(Boolean(initialData));
  const initialFetchSkippedRef = useRef(false);

  const writeURL = useCallback((
    method: 'pushState' | 'replaceState' = 'replaceState',
    overrides: { dataset?: 'qs' | 'all'; page?: number; year?: string } = {},
  ) => {
    const selectedDataset = overrides.dataset ?? dataset;
    const selectedPage = overrides.page ?? page;
    const selectedYear = overrides.year ?? year;
    const params = new URLSearchParams();
    params.set('dataset', selectedDataset);
    params.set('page', String(selectedPage));
    if (search) params.set('q', search);
    if (country) params.set('country', country);
    if (selectedDataset === 'qs') {
      if (selectedYear) params.set('year', selectedYear);
      if (rankBand) params.set('rank', rankBand);
      if (scoreMin) params.set('score', scoreMin);
      if (profileFilters.discipline) params.set('discipline', profileFilters.discipline);
    } else {
      // All colleges has no year selector; the QS part always follows the
      // latest edition. The programme filters are the ones that belong here.
      (['discipline', 'format', 'degree', 'special_program'] as const).forEach((key) => {
        if (profileFilters[key]) params.set(key, profileFilters[key]);
      });
    }
    window.history[method](null, '', `/all-university?${params.toString()}`);
  }, [dataset, page, search, country, year, rankBand, scoreMin, profileFilters]);

  useEffect(() => {
    const restoreFromURL = () => {
      const params = new URLSearchParams(window.location.search);
      const restoredDataset = params.get('dataset') === 'all' ? 'all' : 'qs';
      const restoredPage = Math.max(1, Number(params.get('page')) || 1);
      const restoredSearch = params.get('q') || '';
      setDataset(restoredDataset);
      setPage(restoredPage);
      setSearchInput(restoredSearch);
      setSearch(restoredSearch);
      setCountry(params.get('country') || '');
      setYear(restoredDataset === 'qs' ? params.get('year') || '' : '');
      setRankBand(restoredDataset === 'qs' ? params.get('rank') || '' : '');
      setScoreMin(restoredDataset === 'qs' ? params.get('score') || '' : '');
      setProfileFilters({
        discipline: params.get('discipline') || '',
        format: restoredDataset === 'all' ? params.get('format') || '' : '',
        degree: restoredDataset === 'all' ? params.get('degree') || '' : '',
        special_program: restoredDataset === 'all' ? params.get('special_program') || '' : '',
      });
      setData(null);
      setLoading(true);
      setUrlReady(true);
    };
    if (!initialData) {
      // Server preload failed (e.g. API down) — fall back to the previous
      // client-side restore + fetch flow so the page can still recover.
      restoreFromURL();
    }
    window.addEventListener('popstate', restoreFromURL);
    return () => window.removeEventListener('popstate', restoreFromURL);
  }, []);

  useEffect(() => {
    if (urlReady) writeURL('replaceState');
  }, [urlReady, writeURL]);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      const nextSearch = searchInput.trim();
      if (nextSearch !== search) {
        setLoading(true);
        setError('');
        setSearch(nextSearch);
        setPage(1);
      }
    }, 350);
    return () => window.clearTimeout(timer);
  }, [searchInput, search]);

  useEffect(() => {
    if (!urlReady) return;
    // The first render is already populated by the server component — skip
    // the duplicate client fetch on initial mount.
    if (!initialFetchSkippedRef.current && initialData) {
      initialFetchSkippedRef.current = true;
      return;
    }
    const controller = new AbortController();
    const params = new URLSearchParams({ page: String(page), limit: String(PAGE_SIZE) });
    if (search) params.set('search', search);
    if (country) params.set('country', country);
    if (dataset === 'qs' && year) params.set('year', year);
    if (dataset === 'qs' && rankBand) {
      const [rankMin, rankMax] = rankBand.split('-');
      params.set('rank_min', rankMin);
      if (rankMax) params.set('rank_max', rankMax);
    }
    if (dataset === 'qs' && scoreMin) params.set('score_min', scoreMin);
    if (dataset === 'qs') {
      if (profileFilters.discipline) params.set('discipline', profileFilters.discipline);
    } else {
      (['discipline', 'format', 'degree', 'special_program'] as const).forEach((key) => {
        if (profileFilters[key]) params.set(key, profileFilters[key]);
      });
    }

    fetch(`${dataset === 'qs' ? '/api/qs-rankings' : '/api/all-universities'}?${params}`, {
                credentials: 'include', signal: controller.signal, cache: 'no-store' })
      .then(async (response) => {
        if (!response.ok) throw new Error(safeApiErrorMessage(response.status));
        const body = await response.json();
        return body as RankingResponse;
      })
      .then(setData)
      .catch((reason) => {
        if (reason.name !== 'AbortError') {
          setError('Could not load universities. Please check your connection and try again.');
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [urlReady, dataset, page, search, country, year, rankBand, scoreMin, profileFilters, refreshTick]);

  // Only count filters that are actually rendered for the active dataset.
  const activeFilterCount = (dataset === 'qs'
    ? [country, rankBand, scoreMin, profileFilters.discipline]
    : [country, profileFilters.discipline, profileFilters.format, profileFilters.degree, profileFilters.special_program]
  ).filter(Boolean).length;

  const selectCountry = (value: string) => {
    setLoading(true);
    setError('');
    setCountry(value);
    setPage(1);
  };

  const selectRankBand = (value: string) => {
    setLoading(true);
    setError('');
    setRankBand(value);
    setPage(1);
  };

  const selectScoreMin = (value: string) => {
    setLoading(true);
    setError('');
    setScoreMin(value);
    setPage(1);
  };

  const clearFilters = () => {
    setLoading(true);
    setError('');
    setSearchInput('');
    setSearch('');
    setCountry('');
    setRankBand('');
    setScoreMin('');
    setProfileFilters(EMPTY_PROFILE_FILTERS);
    setPage(1);
  };

  const selectYear = (nextYear: string) => {
    if (nextYear === year) return;
    setLoading(true);
    setError('');
    setYear(nextYear);
    setPage(1);
    writeURL('pushState', { page: 1, year: nextYear });
  };

  const setProfileFilter = (key: ProfileFilterKey, value: string) => {
    setLoading(true);
    setError('');
    setProfileFilters((current) => ({ ...current, [key]: value }));
    setPage(1);
  };

  const pages = useMemo(
    () => visiblePages(data?.page || 1, data?.total_pages || 1),
    [data?.page, data?.total_pages],
  );

  const goToPage = (nextPage: number) => {
    setLoading(true);
    setError('');
    setPage(nextPage);
    writeURL('pushState', { page: nextPage });
  };

  const selectDataset = (nextDataset: 'qs' | 'all') => {
    if (nextDataset === dataset) return;
    // QS-only filters do not exist on the directory endpoint; keeping them
    // selected silently returned an empty page after switching datasets.
    writeURL('pushState', { dataset: nextDataset, page: 1, year: '' });
    setDataset(nextDataset);
    setPage(1);
    setData(null);
    setLoading(true);
    setError('');
    setCountry('');
    setYear('');
    setRankBand('');
    setScoreMin('');
    setProfileFilters(EMPTY_PROFILE_FILTERS);
  };

  return (
    <main className={styles.page}>
      <section className={styles.hero}>
        <div className={styles.heroInner}>
          <p className={styles.eyebrow}>{dataset === 'qs' ? 'QS WORLD UNIVERSITY RANKINGS' : 'COLLEGE DIRECTORY'}</p>
          <h1>{dataset === 'qs' ? "Explore the world's ranked universities" : 'Explore all colleges'}</h1>
          <p>{dataset === 'qs' ? `Search all ${data?.total_items?.toLocaleString() || '1,504'} ranked institutions, with official QS rank, score, location and logo.` : `Our ${data?.college_total?.toLocaleString() || '—'} detailed college profiles come first, followed by ${data?.qs_total?.toLocaleString() || '—'} QS-ranked universities for QS ${data?.ranking_year || year || '—'}.`}</p>
        </div>
      </section>

      <section className={styles.directory}>
        <div className={styles.datasetTabs} aria-label="University dataset">
          <button className={dataset === 'qs' ? styles.activeDataset : ''} onClick={() => selectDataset('qs')}>QS ranked</button>
          <button className={dataset === 'all' ? styles.activeDataset : ''} onClick={() => selectDataset('all')}>All colleges</button>
        </div>
        <div className={styles.toolbar}>
          <label className={styles.searchBox}>
            <span className={styles.srOnly}>Search universities</span>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m21 21-4.4-4.4m2.4-5.1a7.5 7.5 0 1 1-15 0 7.5 7.5 0 0 1 15 0Z" /></svg>
            <input
              value={searchInput}
              onChange={(event) => setSearchInput(event.target.value)}
              placeholder="Search university or location"
            />
          </label>
          <select
            className={styles.countrySelect}
            value={country}
            onChange={(event) => selectCountry(event.target.value)}
            aria-label="Filter by country"
          >
            <option value="">All countries</option>
            {(data?.countries || []).map((name) => <option key={name} value={name}>{name}</option>)}
          </select>
          {dataset === 'qs' && (
            <select
              className={styles.countrySelect}
              value={year || (data?.ranking_year ? String(data.ranking_year) : '')}
              onChange={(event) => selectYear(event.target.value)}
              aria-label="Filter by ranking year"
              title="Ranking year"
            >
              {(data?.available_years?.length
                ? data.available_years
                : data?.ranking_year
                  ? [data.ranking_year]
                  : []
              ).map((value) => (
                <option key={value} value={String(value)}>QS {value}</option>
              ))}
            </select>
          )}
          <div className={styles.resultCount}>
            <strong>{data?.total_items?.toLocaleString() || 0}</strong>
            <span>results</span>
          </div>
        </div>

        <div className={styles.content}>
          <aside className={styles.sidebar}>
            <div className={styles.filterHeading}>
              <div><span>All filters</span>{activeFilterCount > 0 && <b>{activeFilterCount}</b>}</div>
              <button type="button" onClick={clearFilters} disabled={!activeFilterCount && !search}>Clear all</button>
            </div>

            {dataset === 'qs' && <details open className={styles.filterGroup}>
              <summary>QS ranking</summary>
              <label>Rank range<select value={rankBand} onChange={(event) => selectRankBand(event.target.value)}>
                <option value="">All ranks</option><option value="1-100">Top 100</option><option value="101-250">101–250</option><option value="251-500">251–500</option><option value="501-1000">501–1000</option><option value="1001-">1001+</option>
              </select></label>
              <label>Minimum score<select value={scoreMin} onChange={(event) => selectScoreMin(event.target.value)}>
                <option value="">Any score</option><option value="90">90+</option><option value="80">80+</option><option value="70">70+</option><option value="60">60+</option><option value="50">50+</option>
              </select></label>
            </details>}

            <details open className={styles.filterGroup}>
              <summary>Discipline</summary>
              <select aria-label="Discipline" value={profileFilters.discipline} onChange={(event) => setProfileFilter('discipline', event.target.value)}>
                <option value="">All disciplines</option>{FILTER_OPTIONS.discipline.map((value) => <option key={value}>{value}</option>)}
              </select>
            </details>

            <details open className={styles.filterGroup}>
              <summary>Location</summary>
              <select aria-label="Location" value={country} onChange={(event) => selectCountry(event.target.value)}>
                <option value="">All countries</option>{(data?.countries || []).map((value) => <option key={value}>{value}</option>)}
              </select>
            </details>

            {dataset === 'all' && ([
              ['format', 'Format', 'All formats'],
              ['degree', 'Degree', 'All degrees'],
              ['special_program', 'Special Programmes', 'All programmes'],
            ] as const).map(([key, label, emptyLabel]) => (
              <details className={styles.filterGroup} key={key}>
                <summary>{label}</summary>
                <select aria-label={label} value={profileFilters[key]} onChange={(event) => setProfileFilter(key, event.target.value)}>
                  <option value="">{emptyLabel}</option>
                  {FILTER_OPTIONS[key].map((value) => <option key={value} value={value}>{value === 'PhD' ? 'Doctorate/PhD' : value === 'Executive' ? 'Executive Programmes' : value === 'Joint' ? 'Joint Programmes' : value}</option>)}
                </select>
              </details>
            ))}

            <div className={styles.filterMeta}><span>{dataset === 'qs' ? `QS ${data?.ranking_year || 2027}` : 'College profiles + QS rankings'}</span><span>{PAGE_SIZE} per page</span></div>
          </aside>

          <div className={styles.results} aria-live="polite">
            {error && <div className={styles.error} role="alert">{error} <button type="button" onClick={() => { setLoading(true); setError(''); setRefreshTick((tick) => tick + 1); }}>Retry</button></div>}
            {loading ? (
              <div className={styles.loading}>Loading {dataset === 'qs' ? 'QS ranked universities' : 'colleges'}…</div>
            ) : data?.items.length ? (
              <>
                <div className={styles.cards}>
                  {data.items.map((university) => {
                    const isCollege = university.source === 'college';
                    const published = hasPublishedRank(university);
                    const hasScore = Boolean(university.score && university.score !== 'n/a');
                    const rankLabel = isCollege
                      ? (university.rank_label || 'College rank')
                      : published ? 'Rank' : 'Directory';
                    const scoreLabel = isCollege
                      ? (university.score_label || 'Overall score')
                      : 'Overall score';
                    const rankText = published ? displayRank(university.rank) : '—';
                    return (
                      <article className={styles.card} key={`${university.source || 'qs'}-${university.ranking_year}-${university.inner_url || university.name}`}>
                        <div className={styles.rankPanel}>
                          <span>{rankLabel}</span>
                          <strong className={rankText.length >= 6 ? styles.rankBand : undefined}>{rankText}</strong>
                          {isCollege
                            ? <em className={styles.tieBadge}>College profile</em>
                            : university.tied && published && <em className={styles.tieBadge}>tied</em>}
                          <div>
                            <small>{isCollege ? scoreLabel : published ? 'Overall score' : 'Ranking status'}</small>
                            <b>{isCollege
                              ? (hasScore ? university.score : 'Not published')
                              : published ? (hasScore ? university.score : '—') : 'Not ranked'}</b>
                          </div>
                        </div>
                        <div className={styles.cardBody}>
                          <div className={styles.identity}>
                            <Image
                              src={university.logo_path || DEFAULT_LOGO}
                              alt={`${university.name} logo`}
                              width={80}
                              height={80}
                              onError={(event: SyntheticEvent<HTMLImageElement>) => { event.currentTarget.src = DEFAULT_LOGO; }}
                            />
                            <div>
                              <h2>{university.name}</h2>
                              <p><span aria-hidden="true">⌖</span> {university.location || university.country || 'Location unavailable'}</p>
                              {isCollege && university.rank_detail && (
                                <p className={styles.rankDetail}>{university.rank_detail}</p>
                              )}
                              <div className={styles.cardActions}>
                                {university.inner_url && (
                                  <a
                                    href={university.inner_url}
                                    target={isCollege ? undefined : '_blank'}
                                    rel={isCollege ? undefined : 'noreferrer'}
                                  >
                                    {isCollege ? 'View college profile ↗' : 'Explore QS ↗'}
                                  </a>
                                )}
                              </div>
                            </div>
                          </div>
                          <div className={styles.scoreStrip}>
                            <div><span>{isCollege ? rankLabel : 'QS world rank'}</span><strong>{published ? displayRank(university.rank) : 'Not published'}</strong></div>
                            <div><span>{scoreLabel}</span><strong>{hasScore ? university.score : 'Not published'}</strong></div>
                            <div><span>Country</span><strong>{university.country || '—'}</strong></div>
                          </div>
                        </div>
                      </article>
                    );
                  })}
                </div>

                {data.total_pages > 1 && (
                  <nav className={styles.pagination} aria-label="University pages">
                    <button disabled={page <= 1} onClick={() => goToPage(page - 1)}>Previous</button>
                    {pages.map((number, index) => (
                      <span key={number} className={styles.pageSlot}>
                        {index > 0 && number - pages[index - 1] > 1 && <i>…</i>}
                        <button className={number === page ? styles.activePage : ''} onClick={() => goToPage(number)}>{number}</button>
                      </span>
                    ))}
                    <button disabled={page >= data.total_pages} onClick={() => goToPage(page + 1)}>Next</button>
                  </nav>
                )}
              </>
            ) : (
              <div className={styles.empty}>No universities match these filters.</div>
            )}
          </div>
        </div>
      </section>
    </main>
  );
}
