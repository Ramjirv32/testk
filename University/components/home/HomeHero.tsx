'use client';

import { useState, useEffect, useRef } from 'react';
import dynamic from 'next/dynamic';
import BannerSection from '@/components/home/BannerSection';
import PieChartSection from '@/components/home/PieChartSection';
import { API_URL, SCRAPER_API_URL } from '@/lib/config';

// SearchModal is only needed after the user clicks the search box; keeping it
// out of the initial home bundle cuts ~580 lines of modal/search code from
// first load and downloads it on first interaction instead.
const SearchModal = dynamic(() => import('@/components/home/SearchModal'), { ssr: false });

export default function HomeHero() {
  const PIPELINE_SECTION_TOTAL = 13;
  const [showSearchModal, setShowSearchModal] = useState(false);
  const [searchModalLoaded, setSearchModalLoaded] = useState(false);
  const [selectedCountry, setSelectedCountry] = useState('');
  const [selectedUniversity, setSelectedUniversity] = useState('');
  const [countries, setCountries] = useState<any[]>([]);
  const pieChartRef = useRef<any>(null);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const [scrapingProgress, setScrapingProgress] = useState<{
    active: boolean;
    section: string;
    completed: number;
    total: number;
  }>({
    active: false,
    section: '',
    completed: 0,
    total: PIPELINE_SECTION_TOTAL,
  });

  const getBasicInfoFromFiles = (files: Record<string, any> = {}) => {
    const normalized = files['normalized.json'] || files['serper.json'] || {};
    const raw = files['raw.json'] || {};
    return normalized.basic_info || raw.basic_info || normalized || raw || {};
  };

  useEffect(() => {
    return () => {
      if (pollRef.current) clearInterval(pollRef.current);
      if (wsRef.current) wsRef.current.close();
    };
  }, []);

  useEffect(() => {
    const fetchCountries = async () => {
      try {
        const response = await fetch('/api/countries');
        const data = await response.json();
        if (Array.isArray(data) && data.length > 0) {
          setCountries(data);
        } else {
          const resp2 = await fetch(`${API_URL}/api/countries`);
          setCountries(await resp2.json());
        }
      } catch (error) {
        console.error('Error fetching countries in Home:', error);
        setCountries([
          { id: 'united-states', name: 'United States' },
          { id: 'united-kingdom', name: 'United Kingdom' },
          { id: 'canada', name: 'Canada' },
          { id: 'australia', name: 'Australia' },
          { id: 'india', name: 'India' },
        ]);
      }
    };
    fetchCountries();
  }, []);

  const handleSearchModal = () => {
    setSearchModalLoaded(true);
    setShowSearchModal(true);
  };

  const closeSearchModal = () => {
    setShowSearchModal(false);
  };

  const handleCountrySelected = (countryName: string) => {
    if (!countryName) return;
    let country = countries.find((c) => c.name.toLowerCase() === countryName.toLowerCase());
    if (!country) {
      const tempId = countryName.toLowerCase().replace(/[^a-z0-9]+/g, '-');
      country = { id: tempId, name: countryName };
      setCountries((prev) => [...prev, country]);
    }
    setSelectedCountry(country.id.toString());
  };

  // Poll /api/find-college every 4 s to load serp data reliably,
  // even if the SSE serp_ready event is delayed or missed.
  const startSerpPoll = (collegeName: string, countryName: string) => {
    if (pollRef.current) clearInterval(pollRef.current);
    let attempts = 0;
    const maxAttempts = 75; // up to 5 minutes
    pollRef.current = setInterval(async () => {
      attempts++;
      if (attempts > maxAttempts) {
        clearInterval(pollRef.current!);
        pollRef.current = null;
        return;
      }
      try {
        const slug = collegeName.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toUpperCase().replace(/[^A-Z0-9]+/g, '-').replace(/^-|-$/g, '');
        const res = await fetch(`${SCRAPER_API_URL}/api/find-college?name=${encodeURIComponent(slug)}`);
        if (!res.ok) return;
        const data = await res.json();
        if (data.found && data.files) {
          const basicInfo = getBasicInfoFromFiles(data.files);
          if (basicInfo.college_name || basicInfo.about || basicInfo.established) {
            if (pieChartRef.current) {
              pieChartRef.current.autoSelectCollege(collegeName, countryName, {
                ...basicInfo,
                files: data.files,
                country: countryName,
              });
            }
            clearInterval(pollRef.current!);
            pollRef.current = null;

            setShowSearchModal(false);
            setTimeout(() => {
              document.getElementById('pieChartSection')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
            }, 100);
          }
        }
      } catch { /* ignore network errors in poll */ }
    }, 4000);
  };

  const handlePipelineStarted = (streamUrl: string, collegeName: string, countryName: string) => {
    if (wsRef.current) {
      wsRef.current.close();
      wsRef.current = null;
    }

    setScrapingProgress({
      active: true,
      section: 'Initializing...',
      completed: 0,
      total: PIPELINE_SECTION_TOTAL,
    });
    startSerpPoll(collegeName, countryName);

    const ws = new WebSocket(streamUrl);
    wsRef.current = ws;
    const expectedPipelineId = sessionStorage.getItem('_streaming_pipeline_id') || '';

    let doneCount = 0;
    let completeCalled = false;
    const completedFiles = new Set<string>();

    if (pieChartRef.current) {
      pieChartRef.current.updateStreamingStatus('Connecting...', 0, 0, false);
    }

    const handleComplete = async () => {
      if (completeCalled) return;
      completeCalled = true;
      console.log(' Frontend Ingestion Complete for:', collegeName);

      try {
        const goRes = await fetch(`${API_URL}/api/college-statistics?college_name=${encodeURIComponent(collegeName)}`);
        if (goRes.ok) {
          const freshData = await goRes.json();
          handleCollegeSelected(collegeName, countryName, freshData);
        }
      } catch (err) {
        console.error('Error fetching final details:', err);
      }

      if (pieChartRef.current) {
        pieChartRef.current.setStreamingDone();
      }

      if (pollRef.current) {
        clearInterval(pollRef.current);
        pollRef.current = null;
      }

      ws.close();
      sessionStorage.removeItem('_streaming_pipeline_id');
      setScrapingProgress({ active: false, section: '', completed: 0, total: PIPELINE_SECTION_TOTAL });
      setShowSearchModal(false);
      setTimeout(() => {
        document.getElementById('pieChartSection')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
      }, 500);
    };

    ws.onmessage = async (event) => {
      try {
        const data = JSON.parse(event.data);
        console.log(' Live WebSocket Data:', data);

        const eventPipelineId = data.pipeline_id || data.data?.pipeline_id || '';
        if (expectedPipelineId && eventPipelineId && eventPipelineId !== expectedPipelineId) return;

        if (data.type === 'initial_data') {
          console.log(' Initial Data loaded from WebSocket for:', collegeName);
          setShowSearchModal(false);
          setScrapingProgress((prev) => ({ ...prev, active: true, section: 'Detailed sections running...' }));

          if (data.data) {
            handleCollegeSelected(collegeName, countryName, data.data);
          }

          setTimeout(() => {
            document.getElementById('pieChartSection')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
          }, 300);
        } else if (data.type === 'scraping_update') {
          if (data.update_type === 'section_complete') {
            const sectionName = data.data?.section || 'Update';
            const updateKey = data.data?.filename || sectionName;
            completedFiles.add(updateKey);
            doneCount = Math.min(completedFiles.size, PIPELINE_SECTION_TOTAL);
            setScrapingProgress((prev) => ({
              ...prev,
              section: sectionName,
              completed: doneCount,
            }));

            if (pieChartRef.current) {
              pieChartRef.current.updateStreamingStatus(sectionName, 1, doneCount, false);
            }
          } else if (data.update_type === 'phase1_complete') {
            console.log(' Phase 1 Ingestion Complete (Serper data ready) for:', collegeName);
            setShowSearchModal(false);
            setScrapingProgress((prev) => ({ ...prev, active: true, section: 'Detailed sections running...' }));

            if (data.data) {
              handleCollegeSelected(collegeName, countryName, data.data);
            }

            if (pieChartRef.current) {
              pieChartRef.current.updateStreamingStatus('Phase 1 Complete', 1, 0, false);
            }

            setTimeout(() => {
              document.getElementById('pieChartSection')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
            }, 300);
          } else if (data.update_type === 'pipeline_complete') {
            await handleComplete();
          } else if (data.update_type === 'pipeline_error') {
            const message = data.data?.error || 'Detailed scraping stopped';
            setScrapingProgress((prev) => ({ ...prev, active: false, section: message }));
            if (pieChartRef.current) pieChartRef.current.setStreamingDone();
          }
        }
      } catch (err) {
        console.error('Error parsing WebSocket message:', err);
      }
    };

    ws.onclose = () => {
      if (pieChartRef.current) {
        pieChartRef.current.setStreamingDone();
      }
      setTimeout(() => {
        setScrapingProgress((prev) => {
          if (prev.active) {
            return { active: false, section: '', completed: 0, total: PIPELINE_SECTION_TOTAL };
          }
          return prev;
        });
      }, 2000);
    };

    ws.onerror = () => {
      if (pieChartRef.current) {
        pieChartRef.current.setStreamingDone();
      }
    };
  };

  const handleCollegeSelected = (collegeName: string, country?: string, collegeData?: any) => {
    setSelectedUniversity(collegeName);
    if (country) {
      handleCountrySelected(country);
    }
    if (pieChartRef.current) {
      if (collegeData?._streaming && !collegeData?.college_name && !collegeData?.about) {
        pieChartRef.current.updateStreamingStatus('Fetching...', 0, 0, false);
      }
      pieChartRef.current.autoSelectCollege(collegeName, country, collegeData);
    }
  };

  return (
    <>
      <BannerSection onSearchClick={handleSearchModal} />

      {searchModalLoaded && (
        <SearchModal
          showModal={showSearchModal}
          onClose={closeSearchModal}
          onCountrySelected={handleCountrySelected}
          onCollegeSelected={handleCollegeSelected}
          onPipelineStarted={handlePipelineStarted}
          scrapingProgress={scrapingProgress}
        />
      )}

      <PieChartSection
        ref={pieChartRef}
        countries={countries}
        selectedCountry={selectedCountry}
        selectedUniversity={selectedUniversity}
        onCountryChange={setSelectedCountry}
        onUniversityChange={setSelectedUniversity}
      />
    </>
  );
}
