'use client';

import { useState, useEffect, useRef } from 'react';
import FilterSection from '@/components/home/dontsettle/com/FilterSection';
import UniversityList from '@/components/home/dontsettle/com/UniversityList';
import Pagination from '@/components/home/dontsettle/com/Pagination';

const FILTER_KEYS = ['disciplines', 'countries', 'formats', 'degrees', 'universityType', 'specialPrograms', 'attendances'] as const;

function filtersFromURL(): any {
  if (typeof window === 'undefined') return {};
  const params = new URLSearchParams(window.location.search);
  const out: any = {};
  FILTER_KEYS.forEach((key) => {
    const value = params.get(key);
    if (value) out[key] = value.split(',').filter(Boolean);
  });
  return out;
}

function pageFromURL(): number {
  if (typeof window === 'undefined') return 1;
  return Math.max(1, Number(new URLSearchParams(window.location.search).get('page')) || 1);
}

export type DraftFilterOptions = {
  countries: string[];
  disciplines: string[];
  locations: string[];
  attendances: { id: string; name: string }[];
};

type FetchUniversitiesProps = {
  initialData?: any | null;
  initialFilters?: any;
  initialPage?: number;
  initialOptions?: DraftFilterOptions;
};

export default function AllUniversityPage({
  initialData,
  initialFilters,
  initialPage,
  initialOptions,
}: FetchUniversitiesProps = {}) {
  const [universities, setUniversities] = useState<any[]>(initialData?.universities?.data || []);
  const [filters, setFilters] = useState<any>(initialFilters || {});
  const [currentPage, setCurrentPage] = useState(initialData?.universities?.current_page || initialPage || 1);
  const [totalPages, setTotalPages] = useState(initialData?.universities?.last_page || 1);
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState('');
  const [searchQuery, setSearchQuery] = useState('');
  const [filtersInitialized, setFiltersInitialized] = useState(Boolean(initialData));
  const initializedRef = useRef(false);
  const initialFetchSkippedRef = useRef(false);

  // Restore state from the URL so deep links / back-forward reproduce the view.
  useEffect(() => {
    if (initializedRef.current) return;
    initializedRef.current = true;

    const onPop = () => {
      setFilters(filtersFromURL());
      setCurrentPage(pageFromURL());
      setFiltersInitialized(true);
    };
    window.addEventListener('popstate', onPop);

    // When the server component already rendered page 1 for this URL we only
    // need the popstate listener; skip the redundant client-side restore/fetch.
    if (initialData) {
      return () => window.removeEventListener('popstate', onPop);
    }

    const urlFilters = filtersFromURL();
    const program = new URLSearchParams(window.location.search).get('program');
    if (program) urlFilters.program = program;
    const urlPage = pageFromURL();
    if (Object.keys(urlFilters).length > 0) {
      setFilters(urlFilters);
    }
    if (urlPage > 1) {
      setCurrentPage(urlPage);
    }
    setFiltersInitialized(true);
    return () => window.removeEventListener('popstate', onPop);
  }, []);

  // Reflect the active filters + page in the URL (replaceState so we don't spam history).
  useEffect(() => {
    if (!filtersInitialized || typeof window === 'undefined') return;
    const params = new URLSearchParams();
    if (currentPage > 1) params.set('page', String(currentPage));
    (Object.keys(filters) as string[]).forEach((key) => {
      const value = filters[key];
      if (Array.isArray(value) && value.length > 0) params.set(key, value.join(','));
      else if (key === 'program' && typeof value === 'string' && value) params.set('program', value);
    });
    const query = params.toString();
    window.history.replaceState(window.history.state, '', `${window.location.pathname}${query ? `?${query}` : ''}`);
  }, [filters, currentPage, filtersInitialized]);

  useEffect(() => {
    if (!filtersInitialized) return;
    if (!initialFetchSkippedRef.current && initialData) {
      initialFetchSkippedRef.current = true;
      return;
    }
    fetchUniversities(filters, currentPage);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  }, [filters, currentPage, filtersInitialized]);

  const handleFilterChange = (updatedFilters: any) => {
    setFilters(updatedFilters);
    setCurrentPage(1);
  };

  // A failed fetch must never look like "no universities exist" — the empty
  // state and the error state are different things with different user actions.
  const fetchUniversities = async (selectedFilters: any, page: number = 1) => {
    setLoading(true);
    setLoadError('');
    try {
      const response = await fetch(`/api/dontsettle?page=${page}`, {
        credentials: 'include',
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        signal: AbortSignal.timeout(20000),
        body: JSON.stringify(selectedFilters),
      });

      if (!response.ok) {
        const body = await response.json().catch(() => null);
        setUniversities([]);
        setTotalPages(1);
        setLoadError(
          body && typeof body.error === 'string' && body.error
            ? body.error
            : "We couldn't load universities right now. Please try again."
        );
        return;
      }

      const data = await response.json();

      if (data.universities) {
        setUniversities(data.universities.data || []);
        setTotalPages(data.universities.last_page || 1);
        setCurrentPage(data.universities.current_page || 1);
      } else {
        // Valid response, genuinely no matches.
        setUniversities([]);
        setTotalPages(1);
        setCurrentPage(1);
      }
    } catch (error) {
      console.error('Error fetching universities:', error);
      setUniversities([]);
      setTotalPages(1);
      setLoadError("We couldn't load universities. Please check your connection and try again.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <section className="section1">
        <div className="container">
          <div className="row">
            <div className="col-lg-12 col-md-12 col-sm-12 subpage_coloum">
              <div className="subpage_heading">
                <h1>INSTITUTE</h1>
              </div>
              <div className="ranking_section">
                <div className="container">
                  <div className="row">
                    <div className="col-lg-12 col-md-12 col-sm-12">
                      <ul className="select_ul_li">
                        <li>
                          <form className="input-group" style={{ position: 'relative' }} onSubmit={(e) => {
                            e.preventDefault();
                            setFilters({});
                            setCurrentPage(1);
                          }}>
                            <input
                              style={{
                                border: '2px solid #9a3197 !important',
                                paddingRight: '45px'
                              }}
                              type="text"
                              className="form-control rounded-pill"
                              name="search"
                              id="searchInput"
                              placeholder="Search.."
                              value={searchQuery}
                              onChange={(e) => setSearchQuery(e.target.value)}
                            />
                            <div style={{
                              position: 'absolute',
                              right: '15px',
                              top: '50%',
                              transform: 'translateY(-50%)',
                              color: '#9a3197',
                              pointerEvents: 'none',
                              zIndex: 10
                            }}>
                              <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z" />
                              </svg>
                            </div>
                          </form>
                        </li>
                      </ul>
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section className="fillter_institute">
        <div className="container">
          <div className="row" style={{ position: 'relative' }}>
            <div className="col-lg-4 col-md-4 col-sm-12" style={{ position: 'sticky', height: '100%', top: 0 }}>
              <FilterSection onFilterChange={handleFilterChange} initialFilters={filters} initialOptions={initialOptions} />
            </div>
            <div className="col-lg-8 col-md-8 col-sm-12">
              {loading ? (
                <div className="loading-container">
                  {[1, 2, 3].map((n) => (
                    <div key={n} className="university-card-skeleton">
                      <div className="skeleton-header">
                        <div className="skeleton-logo"></div>
                        <div className="skeleton-title"></div>
                      </div>
                      <div className="skeleton-content">
                        <div className="skeleton-line"></div>
                        <div className="skeleton-line short"></div>
                      </div>
                      <div className="skeleton-footer">
                        <div className="skeleton-button"></div>
                        <div className="skeleton-button"></div>
                      </div>
                    </div>
                  ))}
                </div>
              ) : loadError ? (
                <div role="alert" style={{
                  background: '#fef2f2',
                  border: '1px solid #fecaca',
                  borderRadius: '12px',
                  padding: '24px',
                  textAlign: 'center',
                }}>
                  <p style={{ color: '#b91c1c', marginBottom: '16px', fontSize: '15px' }}>{loadError}</p>
                  <button
                    onClick={() => fetchUniversities(filters, currentPage)}
                    style={{
                      padding: '10px 24px',
                      backgroundColor: '#9a3197',
                      color: '#fff',
                      border: 'none',
                      borderRadius: '8px',
                      fontWeight: 600,
                      cursor: 'pointer',
                    }}
                  >
                    Try again
                  </button>
                </div>
              ) : (
                <>
                  <UniversityList universities={universities} />
                  <Pagination
                    currentPage={currentPage}
                    totalPages={totalPages}
                    onPageChange={setCurrentPage}
                  />
                </>
              )}
            </div>
          </div>
        </div>
      </section>
    </>
  );
}
