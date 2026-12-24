'use client';

import { useState, useEffect, useRef } from 'react';
import { API_URL, WS_URL } from '@/lib/config';

interface SearchModalProps {
  showModal: boolean;
  onClose: () => void;
  searchQuery?: string;
  onSearchChange?: (query: string) => void;
  searchResults?: any[];
  onCollegeSelected?: (collegeName: string, country?: string, collegeData?: any) => void;
  onCountrySelected?: (countryName: string) => void;
  onPipelineStarted?: (streamUrl: string, collegeName: string, country: string) => void;
  scrapingProgress?: {
    active: boolean;
    section: string;
    completed: number;
    total: number;
  };
}

export default function SearchModal({
  showModal,
  onClose,
  onSearchChange,
  onCollegeSelected,
  onCountrySelected,
  onPipelineStarted,
  scrapingProgress,
}: SearchModalProps) {
  const [localQuery, setLocalQuery] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const serviceErrorRef = useRef('');
  const [recentColleges, setRecentColleges] = useState<any[]>([]);
  const [blogs, setBlogs] = useState<any[]>([]);
  const [loadingRecent, setLoadingRecent] = useState(false);
  const [countries, setCountries] = useState<any[]>([]);
  const [cities, setCities] = useState<string[]>([]);
  const [allCities, setAllCities] = useState<string[]>([]);
  const [selectedCountry, setSelectedCountry] = useState('');
  const [selectedCity, setSelectedCity] = useState('');
  const [loadingLocations, setLoadingLocations] = useState(false);
  const [streamingCollege, setStreamingCollege] = useState('');
  const abortControllerRef = useRef<AbortController | null>(null);

  // Close modal on Escape key
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && showModal) {
        if (abortControllerRef.current) {
          abortControllerRef.current.abort();
          abortControllerRef.current = null;
        }
        setLoading(false);
        setStreamingCollege('');
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [showModal, onClose]);

  const handleCancelSearch = () => {
    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
      abortControllerRef.current = null;
    }
    setLoading(false);
    setStreamingCollege('');
    setError('Search cancelled.');
  };

  const getBasicInfoFromFiles = (files: Record<string, any> = {}) => {
    const normalized = files['normalized.json'] || files['serper.json'] || {};
    const raw = files['raw.json'] || {};
    return normalized.basic_info || raw.basic_info || normalized || raw || {};
  };

  // Fetch data when modal opens
  useEffect(() => {
    if (showModal) {
      fetchRecentColleges();
      fetchCountries();
      fetch(`${API_URL}/api/blogs`)
        .then((r) => (r.ok ? r.json() : null))
        .then((body) => {
          const rows = Array.isArray(body?.blogs) ? body.blogs : [];
          setBlogs(rows.map((b: any) => ({ title: b.title, slug: b.slug, description: b.description || '', date: b.date || b.created_at })));
        })
        .catch(() => setBlogs([]));
    } else {
      setLoading(false);
      setLocalQuery('');
      setError('');
    serviceErrorRef.current = '';
    }
  }, [showModal]);

  const fetchCountries = async () => {
    try {
      const resp = await fetch('https://countriesnow.space/api/v0.1/countries/positions');
      const json = await resp.json();
      if (!json.error && Array.isArray(json.data) && json.data.length > 0) {
        setCountries(json.data.sort((a: any, b: any) => a.name.localeCompare(b.name)));
        return;
      }
    } catch { }

    try {
      const resp = await fetch(`${API_URL}/api/countries`);
      const data = await resp.json();
      if (Array.isArray(data) && data.length > 0) {
        setCountries(data.map((c: any) => ({ name: c.name || c.id, iso2: c.id || c.name })));
        return;
      }
    } catch { }

    const defaultList = [
      "India", "United States", "United Kingdom", "Canada", "Australia",
      "Germany", "France", "China", "Japan", "Singapore", "Netherlands",
      "Switzerland", "Sweden", "New Zealand", "South Korea", "Ireland",
      "Italy", "Spain", "Malaysia", "United Arab Emirates", "Russia", "Brazil"
    ];
    setCountries(defaultList.map(name => ({ name, iso2: name })));
  };

  const handleCountryChange = async (e: React.ChangeEvent<HTMLSelectElement>) => {
    const c = e.target.value;
    setSelectedCountry(c);
    setSelectedCity('');
    setCities([]);
    setAllCities([]);
    if (c) {
      setLoadingLocations(true);
      try {
        const resp = await fetch(`https://countriesnow.space/api/v0.1/countries/cities/q?country=${encodeURIComponent(c)}`);
        const json = await resp.json();
        if (!json.error) {
          const sorted = json.data.sort();
          setAllCities(sorted);
          setCities(sorted.slice(0, 100)); // Initially show first 100 cities to prevent UI freezing
        }
      } catch { } finally { setLoadingLocations(false); }
    }
  };

  const fetchRecentColleges = async () => {
    setLoadingRecent(true);
    try {
      const resp = await fetch(`${API_URL}/api/all-colleges`);
      const data = await resp.json();
      if (Array.isArray(data)) {
        setRecentColleges(data.slice(0, 6).map((u: any) => ({
          college_name: u.college_name,
          country: u.country || 'Unknown',
          files_completed: 1, // Optional: adjust based on actual progress if tracked
          total_files: 13,
        })));
      } else if (data.universities) {
        setRecentColleges(data.universities.slice(0, 6).map((u: any) => ({
          college_name: u.display_name || u.college_name,
          country: u.country,
          files_completed: u.files_completed,
          total_files: u.total_files,
        })));
      }
    } catch { } finally { setLoadingRecent(false); }
  };

  const handleSearch = async (e?: React.FormEvent | React.KeyboardEvent) => {
    if (e && e.type === 'keypress' && (e as React.KeyboardEvent).key !== 'Enter') return;
    if (e) e.preventDefault();
    if (loading) return; // Prevent double-submit race
    if (!localQuery.trim()) return;

    if (abortControllerRef.current) {
      abortControllerRef.current.abort();
    }
    const controller = new AbortController();
    abortControllerRef.current = controller;

    // Safety timeout for the whole polling loop
    const timeoutId = setTimeout(() => {
      controller.abort();
    }, 200000);

    setLoading(true);
    setError('');
    setStreamingCollege(localQuery.trim());

    try {
      // Flow: Redis HIT -> return, Redis MISS -> MongoDB HIT (hydrated to Redis),
      // both MISS -> Go triggers DeepSeek (fast mode, thinking disabled) and every
      // finished section is stored in MongoDB + Redis. We poll until the first
      // usable section lands (student_statistics drives the pie chart).
      const POLL_INTERVAL_MS = 2500;
      const FIRST_SECTION_TIMEOUT_MS = 180000;

      try {
        let flowData: any = null;
        const pollStart = Date.now();

        while (Date.now() - pollStart < FIRST_SECTION_TIMEOUT_MS) {
          const flowResp = await fetch(`${API_URL}/api/college/search-flow`, {
                credentials: 'include',
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
              college_name: localQuery.trim(),
              country: selectedCountry || 'India',
            }),
            signal: controller.signal,
          });

          if (!flowResp.ok) {
            flowData = null;
            // Remember the server said something went wrong — distinct from
            // "the college does not exist".
            try {
              const errBody = await flowResp.clone().json().catch(() => null);
              if (errBody && typeof errBody.error === 'string') serviceErrorRef.current = errBody.error;
              else serviceErrorRef.current = 'The search service returned an error. Please try again.';
            } catch { serviceErrorRef.current = 'The search service returned an error. Please try again.'; }
            break;
          }

          flowData = await flowResp.json();
          const isProcessing = Boolean(flowData.in_flight || flowData.status === 'processing');
          const ssDetail = flowData.data?.student_statistics_detail;
          const hasPieData = Boolean(
            ssDetail && (ssDetail.total_enrollment || ssDetail.ug_students || ssDetail.female_percent)
          );

          // Stop loading as soon as the pie-chart data exists, or when the
          // backend reports the college is fully resolved.
          if (!isProcessing || hasPieData) break;

          await new Promise((resolve) => setTimeout(resolve, POLL_INTERVAL_MS));
        }

        clearTimeout(timeoutId);

        if (flowData) {
          const collegeDoc = flowData.data || {};
          const resolvedName = flowData.college_name || collegeDoc.college_name || localQuery.trim();
          const resolvedCountry = flowData.country || collegeDoc.country || selectedCountry || 'India';

          const websiteStr = collegeDoc.website || collegeDoc.overview?.website || '';
          const hasOfficialWebsite = Boolean(websiteStr && String(websiteStr).trim().startsWith('http'));

          const aboutStr = collegeDoc.about || collegeDoc.summary || collegeDoc.overview?.about || collegeDoc.overview?.summary || '';
          const isExplicitlyUnverified = aboutStr.toLowerCase().includes('unverified') ||
                                         aboutStr.toLowerCase().includes('non-existent') ||
                                         aboutStr.toLowerCase().includes('fake') ||
                                         aboutStr.toLowerCase().includes('not documented');

          const isInFlight = Boolean(flowData.in_flight || flowData.status === 'processing');
          const hasStudentStats = Boolean(flowData.student_stats_done);

          const hasRealAcademicProfile = (hasOfficialWebsite || isInFlight || hasStudentStats) && !isExplicitlyUnverified && Boolean(
            isInFlight ||
            hasStudentStats ||
            (collegeDoc.established && collegeDoc.established > 0) ||
            (collegeDoc.student_statistics_detail && (collegeDoc.student_statistics_detail.total_enrollment || collegeDoc.student_statistics_detail.ug_students)) ||
            (collegeDoc.overview && collegeDoc.overview.established > 0) ||
            (aboutStr.length > 50)
          );

          if ((flowData.found || isInFlight || hasStudentStats) && hasRealAcademicProfile) {
            if (onCountrySelected && resolvedCountry) onCountrySelected(resolvedCountry);
            if (onCollegeSelected) {
              onCollegeSelected(resolvedName, resolvedCountry, {
                ...collegeDoc,
                country: resolvedCountry,
                _in_flight: isInFlight,
                _missing_sections: flowData.missing_sections || [],
                _sections_status: flowData.sections_status || {},
              });
            }
            setTimeout(() => {
              setLoading(false);
              setStreamingCollege('');
              setLocalQuery('');
              setError('');
              onClose();
              scrollToPie();
            }, 300);
            return;
          }
        }

        // Nothing usable came back — stay on the previous page.
        setLoading(false);
        setStreamingCollege('');
        setError(serviceErrorRef.current || 'No official website found for this college.');
        serviceErrorRef.current = '';
        return;
      } catch (flowErr: any) {
        clearTimeout(timeoutId);
        if (flowErr.name === 'AbortError') {
          setError('Search timed out or was cancelled. Please try again.');
        } else {
          // A network/service failure is not proof the college does not exist.
          console.warn('search-flow check error:', flowErr);
          setError('We could not reach the search service. Please check your connection and try again.');
        }
        setStreamingCollege('');
        setLoading(false);
        return;
      }
    } catch (err) {
      console.error('Search error:', err);
      setError('Failed to search college. Please try again.');
      setStreamingCollege('');
      setLoading(false);
    }
  };

  const scrollToPie = () => {
    document.getElementById('pieChartSection')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  return (
    <div id="searchModal" className={`modal ${showModal ? 'show' : ''}`} role="dialog" aria-modal="true" aria-label="Search Universities">
      <div className="modal-content">
        <span className="close" onClick={onClose}>&times;</span>
        <div className="search-container">

          {/* Search input */}
          <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
            <input
              type="text" placeholder="Search Universities, Colleges..."
              id="universitySearchInput" value={localQuery}
              onChange={e => { setLocalQuery(e.target.value); setError(''); if (onSearchChange) onSearchChange(e.target.value); }}
              onKeyPress={handleSearch} disabled={loading} autoFocus style={{ flex: 1 }}
            />
          </div>

          {/* Location filters */}
          {!loading && (
            <>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: '12px', marginTop: '12px' }}>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
                  <label style={{ fontSize: '11px', fontWeight: 'bold', color: '#666', marginLeft: '4px' }}>COUNTRY</label>
                  <select value={selectedCountry} onChange={handleCountryChange}
                    style={{ padding: '10px', borderRadius: '6px', border: '1px solid #ddd', fontSize: '14px', backgroundColor: 'white' }}>
                    <option value="">Select Country (Optional)</option>
                    {countries.map((c: any) => <option key={c.iso2} value={c.name}>{c.name}</option>)}
                  </select>
                </div>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '4px' }}>
                  <label style={{ fontSize: '11px', fontWeight: 'bold', color: '#666', marginLeft: '4px' }}>CITY</label>
                  {selectedCountry && allCities.length > 100 && (
                    <input
                      type="text"
                      placeholder="Type to filter cities..."
                      onChange={(e) => {
                        const val = e.target.value;
                        const filtered = allCities
                          .filter(city => city.toLowerCase().includes(val.toLowerCase()))
                          .slice(0, 100);
                        setCities(filtered);
                      }}
                      style={{
                        padding: '6px 10px',
                        borderRadius: '6px',
                        border: '1px solid #ddd',
                        fontSize: '13px',
                        marginBottom: '4px',
                        outline: 'none'
                      }}
                    />
                  )}
                  <select
                    value={selectedCity}
                    onChange={(e) => setSelectedCity(e.target.value)}
                    disabled={!selectedCountry || loadingLocations}
                    style={{
                      padding: '10px',
                      borderRadius: '6px',
                      border: '1px solid #ddd',
                      fontSize: '14px',
                      backgroundColor: !selectedCountry ? '#f5f5f5' : 'white',
                      cursor: 'pointer'
                    }}
                  >
                    <option value="">{loadingLocations ? 'Loading Cities...' : 'Select City (Optional)'}</option>
                    {cities.map((city) => (
                      <option key={city} value={city}>
                        {city}
                      </option>
                    ))}
                  </select>
                </div>
              </div>
              <div style={{ marginTop: '16px' }}>
                <button onClick={handleSearch} disabled={!localQuery.trim()}
                  style={{ width: '100%', padding: '12px', background: 'linear-gradient(135deg, #4834d4 0%, #686de0 100%)', color: 'white', border: 'none', borderRadius: '8px', cursor: 'pointer', fontSize: '16px', fontWeight: 'bold', boxShadow: '0 4px 15px rgba(104,109,224,0.4)' }}>
                   Analyze University
                </button>
              </div>
            </>
          )}

          {/* PIPELINE INITIALIZATION STATUS */}
          {(loading || (scrapingProgress && scrapingProgress.active)) && (
            <div style={{ padding: '30px 10px', display: 'flex', flexDirection: 'column', alignItems: 'center', gap: '16px' }}>
              <span style={{
                width: '44px',
                height: '44px',
                borderRadius: '50%',
                border: '4px solid rgba(72, 52, 212, 0.15)',
                borderTopColor: '#4834d4',
                animation: 'modalSpin 1s linear infinite',
                display: 'inline-block'
              }} />
              <div style={{ textAlign: 'center', width: '100%' }}>
                <div style={{ fontSize: '18px', fontWeight: 700, color: '#1a1a2e', marginBottom: '6px' }}>
                  Analyzing <span style={{ color: '#4834d4' }}>{streamingCollege || 'Institution'}</span>
                </div>
                {scrapingProgress && scrapingProgress.active ? (
                  <div style={{ width: '100%', padding: '0 10px' }}>
                    <div style={{ fontSize: '14px', color: '#4834d4', fontWeight: 600, marginBottom: '8px' }}>
                      Scraping: {scrapingProgress.section || 'In Progress'}...
                    </div>
                    {/* Visual Progress Bar */}
                    <div style={{ width: '100%', height: '8px', backgroundColor: '#e2e8f0', borderRadius: '4px', overflow: 'hidden', marginTop: '10px', marginBottom: '6px' }}>
                      <div style={{ 
                        width: `${Math.min(100, (scrapingProgress.completed / scrapingProgress.total) * 100)}%`, 
                        height: '100%', 
                        backgroundColor: '#4834d4', 
                        transition: 'width 0.4s ease-in-out' 
                      }} />
                    </div>
                    <div style={{ fontSize: '12px', color: '#64748b' }}>
                      Completed {scrapingProgress.completed} of {scrapingProgress.total} sections ({Math.round(Math.min(100, (scrapingProgress.completed / scrapingProgress.total) * 100))}%)
                    </div>
                  </div>
                ) : (
                  <div style={{ fontSize: '13px', color: '#64748b' }}>
                    Starting scraping pipeline. Please wait...
                  </div>
                )}
                <button
                  type="button"
                  onClick={handleCancelSearch}
                  style={{
                    marginTop: '12px',
                    padding: '6px 16px',
                    background: '#f1f5f9',
                    border: '1px solid #cbd5e1',
                    borderRadius: '6px',
                    fontSize: '12px',
                    color: '#475569',
                    cursor: 'pointer',
                    fontWeight: 600
                  }}
                >
                  Cancel Analysis
                </button>
              </div>
            </div>
          )}

          {/* Error */}
          {error && (
            <div style={{
              padding: '12px 16px',
              backgroundColor: '#fee2e2',
              color: '#991b1b',
              borderRadius: '8px',
              marginTop: '12px',
              fontSize: '13px',
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              border: '1px solid #fecaca'
            }}>
              <span>⚠️ {error}</span>
              <button
                type="button"
                onClick={() => { setError(''); handleSearch(); }}
                style={{
                  background: '#dc2626',
                  color: 'white',
                  border: 'none',
                  borderRadius: '6px',
                  padding: '6px 12px',
                  fontSize: '12px',
                  cursor: 'pointer',
                  fontWeight: 600
                }}
              >
                Try Again
              </button>
            </div>
          )}

          {/* Blog results */}
          {!loading && !error && (() => {
            const q = localQuery.trim().toLowerCase();
            const matched = (q
              ? blogs.filter((b) => (b.title || '').toLowerCase().includes(q) || (b.description || '').toLowerCase().includes(q))
              : blogs
            ).slice(0, 4);
            if (matched.length === 0) return null;
            return (
              <div style={{ marginTop: '20px' }}>
                <h4 style={{ fontSize: '14px', fontWeight: '600', color: '#666', marginBottom: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                  {q ? 'Matching Articles' : 'Latest Articles'}
                </h4>
                <div style={{ display: 'grid', gap: '8px' }}>
                  {matched.map((b) => (
                    <a
                      key={b.slug}
                      href={`/blog/${encodeURIComponent(b.slug)}`}
                      style={{ display: 'block', padding: '10px 14px', background: '#fff', border: '1px solid #e5e7eb', borderRadius: 8, textDecoration: 'none', color: '#111827' }}
                    >
                      <div style={{ fontSize: 13, fontWeight: 700 }}>{b.title}</div>
                      {b.description && (
                        <div style={{ fontSize: 11.5, color: '#6b7280', marginTop: 2, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                          {b.description}
                        </div>
                      )}
                    </a>
                  ))}
                </div>
              </div>
            );
          })()}

          {/* Recent colleges */}
          {!loading && !error && (
            <div style={{ marginTop: '20px' }}>
              <h4 style={{ fontSize: '14px', fontWeight: '600', color: '#666', marginBottom: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                {localQuery.trim() ? 'Suggested Colleges' : 'Recently Scraped Colleges'}
              </h4>
              {loadingRecent ? (
                <div style={{ textAlign: 'center', padding: '20px', color: '#999' }}>Loading...</div>
              ) : (() => {
                const filtered = localQuery.trim()
                  ? recentColleges.filter(c => c.college_name.toLowerCase().includes(localQuery.toLowerCase()))
                  : recentColleges;
                return filtered.length > 0 ? (
                  <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill,minmax(240px,1fr))', gap: '10px', maxHeight: '280px', overflowY: 'auto' }}>
                    {filtered.map((college, idx) => {
                      const qLow = localQuery.toLowerCase();
                      const nLow = college.college_name.toLowerCase();
                      const mi = nLow.indexOf(qLow);
                      const displayName = (localQuery.trim() && mi !== -1)
                        ? <>{college.college_name.substring(0, mi)}<span style={{ backgroundColor: '#ffeb3b', fontWeight: 700 }}>{college.college_name.substring(mi, mi + localQuery.length)}</span>{college.college_name.substring(mi + localQuery.length)}</>
                        : college.college_name;
                      const pct = college.total_files ? Math.round((college.files_completed / college.total_files) * 100) : 100;
                      return (
                        <div key={idx} onClick={() => { setLocalQuery(college.college_name); setTimeout(handleSearch, 100); }}
                          style={{ padding: '10px 14px', backgroundColor: '#f8f9fa', borderRadius: '8px', cursor: 'pointer', border: '1px solid #e0e0e0', transition: 'all 0.2s' }}
                          onMouseEnter={e => { e.currentTarget.style.backgroundColor = '#e3f2fd'; e.currentTarget.style.borderColor = '#2196f3'; }}
                          onMouseLeave={e => { e.currentTarget.style.backgroundColor = '#f8f9fa'; e.currentTarget.style.borderColor = '#e0e0e0'; }}>
                          <div style={{ fontSize: '13px', fontWeight: 600, color: '#333', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', marginBottom: '4px' }}>{displayName}</div>
                          <div style={{ fontSize: '11px', color: '#666', display: 'flex', justifyContent: 'space-between' }}>
                            <span> {college.country}</span>
                            <span style={{ color: pct === 100 ? '#16a34a' : '#4834d4', fontWeight: 600 }}>{pct}%</span>
                          </div>
                        </div>
                      );
                    })}
                  </div>
                ) : <div style={{ textAlign: 'center', padding: '20px', color: '#999' }}>No colleges found</div>;
              })()}
            </div>
          )}
        </div>
      </div>

      <style>{`
        @keyframes modalSpin { 0%{transform:rotate(0deg)} 100%{transform:rotate(360deg)} }
      `}</style>
    </div>
  );
}
