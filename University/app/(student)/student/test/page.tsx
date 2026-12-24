'use client';

import LoadingScreen from '@/components/LoadingScreen';
import { Suspense, useEffect, useState } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import Link from 'next/link';
import { API_URL } from '@/lib/config';
import TestPanel, { TestDef, PanelMode } from '@/components/student/TestPanel';
import ActivityPanel from '@/components/student/ActivityPanel';

interface TestResult {
    id: string;
    test_type: string;
    total_score: number;
    max_score: number;
    percentage: number;
    completed_at: string;
    bookmarked_count: number;
    reviewed_count: number;
    hints_used_count: number;
    is_completed: boolean;
    mbti_type?: string;
    top_category?: string;
    outcome?: string;
}

const AcademicCapIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 14l9-5-9-5-9 5 9 5z" />
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 14l6.16-3.422a12.083 12.083 0 01.665 6.479A11.952 11.952 0 0012 20.055a11.952 11.952 0 00-6.824-2.998 12.078 12.078 0 01.665-6.479L12 14z" />
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 14l9-5-9-5-9 5 9 5zm0 0l6.16-3.422a12.083 12.083 0 01.665 6.479A11.952 11.952 0 0012 20.055a11.952 11.952 0 00-6.824-2.998 12.078 12.078 0 01.665-6.479L12 14zm-4 6v-7.5l4-2.222" />
    </svg>
);

const ChartBarIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 19v-6a2 2 0 00-2-2H5a2 2 0 00-2 2v6a2 2 0 002 2h2a2 2 0 002-2zm0 0V9a2 2 0 012-2h2a2 2 0 012 2v10m-6 0a2 2 0 002 2h2a2 2 0 002-2m0 0V5a2 2 0 012-2h2a2 2 0 012 2v14a2 2 0 01-2 2h-2a2 2 0 01-2-2z" />
    </svg>
);

const StarIcon = ({ filled }: { filled?: boolean }) => (
    <svg className="w-6 h-6" fill={filled ? "currentColor" : "none"} stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M11.049 2.927c.3-.921 1.603-.921 1.902 0l1.519 4.674a1 1 0 00.95.69h4.915c.969 0 1.371 1.24.588 1.81l-3.976 2.888a1 1 0 00-.363 1.118l1.518 4.674c.3.922-.755 1.688-1.538 1.118l-3.976-2.888a1 1 0 00-1.176 0l-3.976 2.888c-.783.57-1.838-.197-1.538-1.118l1.518-4.674a1 1 0 00-.363-1.118l-3.976-2.888c-.784-.57-.38-1.81.588-1.81h4.914a1 1 0 00.951-.69l1.519-4.674z" />
    </svg>
);

const BookOpenIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 6.253v13m0-13C10.832 5.477 9.246 5 7.5 5S4.168 5.477 3 6.253v13C4.168 18.477 5.754 18 7.5 18s3.332.477 4.5 1.253m0-13C13.168 5.477 14.754 5 16.5 5c1.747 0 3.332.477 4.5 1.253v13C19.832 18.477 18.247 18 16.5 18c-1.746 0-3.332.477-4.5 1.253" />
    </svg>
);

const UserIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z" />
    </svg>
);

const CheckCircleIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
    </svg>
);

const DocumentTextIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
    </svg>
);

const BookmarkIcon = ({ filled }: { filled?: boolean }) => (
    <svg className="w-6 h-6" fill={filled ? "currentColor" : "none"} stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M5 5a2 2 0 012-2h10a2 2 0 012 2v16l-7-3.5L5 21V5z" />
    </svg>
);

const LightBulbIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9.663 17h4.673M12 3v1m6.364 1.636l-.707.707M21 12h-1M4 12H3m3.343-5.657l-.707-.707m2.828 9.9a5 5 0 117.072 0l-.548.547A3.374 3.374 0 0014 18.469V19a2 2 0 11-4 0v-.531c0-.895-.356-1.754-.988-2.386l-.548-.547z" />
    </svg>
);

const ClipboardCheckIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-6 9l2 2 4-4" />
    </svg>
);

const CalendarIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M8 7V3m8 4V3m-9 8h10M5 21h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v12a2 2 0 002 2z" />
    </svg>
);

const MailIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M3 8l7.89 5.26a2 2 0 002.22 0L21 8M5 19h14a2 2 0 002-2V7a2 2 0 00-2-2H5a2 2 0 00-2 2v10a2 2 0 002 2z" />
    </svg>
);

const PencilIcon = () => (
    <svg className="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" />
    </svg>
);

const ClipboardListIcon = () => (
    <svg className="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2m-3 7h3m-3 4h3m-6-4h.01M9 16h.01" />
    </svg>
);

function StudentDashboardContent() {
    const router = useRouter();
    const searchParams = useSearchParams();
    const { user, token, isLoading } = useAuth();
    const syncUrl = (test: string | null, mode: string | null, tab: string) => {
        const params = new URLSearchParams();
        params.set('tab', tab);
        if (test) params.set('test', test);
        if (mode) params.set('mode', mode);
        router.replace(`/student/test?${params.toString()}`);
    };
    const [activeTab, setActiveTabState] = useState<'overview' | 'favorites' | 'history' | 'profile'>(() => {
        const t = searchParams.get('tab');
        return t === 'favorites' || t === 'history' || t === 'profile' ? t : 'overview';
    });
    const [testResults, setTestResults] = useState<TestResult[]>([]);
    const [searchQuery, setSearchQuery] = useState('');
    const [loading, setLoading] = useState(true);
    const [loadError, setLoadError] = useState('');
    const [userAge, setUserAge] = useState<number | null>(null);
    const [hasMBTITest, setHasMBTITest] = useState(false);
    const [mbtiTestId, setMbtiTestId] = useState<string | null>(null);
    const [hasCognitiveTest, setHasCognitiveTest] = useState(false);
    const [cognitiveTestId, setCognitiveTestId] = useState<string | null>(null);
    const [hasPsychometricTest, setHasPsychometricTest] = useState(false);
    const [hasPESCIOTest, setHasPESCIOTest] = useState(false);
    const [hasBehavioralTest, setHasBehavioralTest] = useState(false);
    const [openTest, setOpenTestState] = useState<string | null>(() => searchParams.get('test'));
    const [panelMode, setPanelModeState] = useState<PanelMode | null>(() => {
        const m = searchParams.get('mode');
        return m === 'take' || m === 'history' ? m : null;
    });
    type TestConfig = { slug: string; label: string; questions: number; duration_mins: number };
    const [testConfig, setTestConfig] = useState<Record<string, TestConfig>>({});
    useEffect(() => {
        let cancelled = false;
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/tests/config`, { credentials: 'include' });
                if (!res.ok) return;
                const body = await res.json().catch(() => null);
                const list: TestConfig[] = Array.isArray(body?.tests) ? body.tests : [];
                if (cancelled) return;
                const map: Record<string, TestConfig> = {};
                for (const t of list) if (t?.slug) map[t.slug] = t;
                setTestConfig(map);
            } catch { /* fall back to the literals below */ }
        })();
        return () => { cancelled = true; };
    }, []);
    const qCount = (slug: string, fallback: number) => testConfig[slug]?.questions ?? fallback;
    const dMins = (slug: string, fallback: number) => testConfig[slug]?.duration_mins ?? fallback;

    useEffect(() => {
        const test = searchParams.get('test');
        const tab = searchParams.get('tab');
        const mode = searchParams.get('mode');
        setOpenTestState(test);
        setActiveTabState(tab === 'history' || tab === 'favorites' || tab === 'profile' ? tab : 'overview');
        setPanelModeState(mode === 'take' || mode === 'history' ? mode : null);
    }, [searchParams]);

    const setActiveTab = (tab: typeof activeTab) => {
        setActiveTabState(tab);
        syncUrl(openTest, panelMode, tab);
    };
    const setOpenTest = (slug: string | null) => {
        setOpenTestState(slug);
        syncUrl(slug, slug ? panelMode : null, 'overview');
    };
    const setPanelMode = (mode: PanelMode | null) => {
        setPanelModeState(mode);
        syncUrl(openTest, mode, 'overview');
    };

    useEffect(() => {
        if (!isLoading && !user) {
            router.push('/login');
        } else if (user) {

            if (user.age) {
                setUserAge(user.age);
            }
            fetchDashboardData();
        }
    }, [user, token, isLoading]);

    const fetchDashboardData = async () => {
        try {
            // Load the unified feed, supplementary test results and optional
            // age fallback together. Serial requests added several backend
            // round trips to every visit to the Tests sidebar.
            const [response, meRes] = await Promise.all([
                fetch(`${API_URL}/api/test/user-results`, {
                    credentials: 'include',
                    headers: {},
                    signal: AbortSignal.timeout(15000),
                }),
                userAge === null && !user?.age
                    ? fetch(`${API_URL}/api/auth/me`, { credentials: 'include', signal: AbortSignal.timeout(8000) }).catch(() => null)
                    : Promise.resolve(null),
            ]);

            if (meRes?.ok) {
                const me = await meRes.json().catch(() => null);
                const age = me?.user?.age ?? me?.age;
                if (typeof age === 'number') setUserAge(age);
            }

            // An HTTP failure here is not "no tests taken" — say so explicitly.
            if (!response.ok) {
                const body = await response.json().catch(() => null);
                setLoadError((body && typeof body.error === 'string' && body.error)
                    || 'We could not load your test results right now. Please try again.');
            }

            if (response.ok) {
                const data = await response.json();
                const filteredResults: TestResult[] = data.results || data.data || (Array.isArray(data) ? data : []);

                const applyResults = (results: TestResult[]) => {
                    setTestResults(results);
                    const mbtiTest = results.find((r) => r.test_type === 'mvti');
                    setHasMBTITest(!!mbtiTest);
                    if (mbtiTest) setMbtiTestId(mbtiTest.id);
                    const cognitiveTest = results.find((r) => r.test_type === 'cognitive');
                    setHasCognitiveTest(!!cognitiveTest);
                    if (cognitiveTest) setCognitiveTestId(cognitiveTest.id);
                    setHasPsychometricTest(results.some((r) => r.test_type === 'psychometric'));
                    setHasPESCIOTest(results.some((r) => r.test_type === 'pescio'));
                    setHasBehavioralTest(results.some((r) => r.test_type === 'behavioral' && r.is_completed));
                };

                // Render the main result feed first; supplementary collections
                // are best-effort and must not hold the Tests page spinner open.
                applyResults(filteredResults);
                void (async () => {
                    try {
                        const loadExtraResults = async (path: string): Promise<TestResult[]> => {
                            const res = await fetch(`${API_URL}${path}`, {
                                credentials: 'include',
                                signal: AbortSignal.timeout(15000),
                            });
                            if (!res.ok) return [];
                            const payload: unknown = await res.json().catch(() => null);
                            if (!payload || typeof payload !== 'object') return [];
                            const list = (payload as { results?: unknown }).results;
                            return Array.isArray(list) ? list as TestResult[] : [];
                        };
                        const [psyResults, pesResults, behResults] = await Promise.all([
                            loadExtraResults('/api/psychometric/results'),
                            loadExtraResults('/api/pescio/results'),
                            loadExtraResults('/api/behavioral/results'),
                        ]);
                        const extras = [
                            ...psyResults.map((r) => ({ ...r, test_type: 'psychometric' })),
                            ...pesResults.map((r) => ({ ...r, test_type: 'pescio' })),
                            ...behResults.map((r) => ({ ...r, test_type: 'behavioral' })),
                        ];
                        const seen = new Set(filteredResults.map((r) => String(r.id)));
                        const mergedResults = [...filteredResults];
                        for (const extra of extras) {
                            const key = String(extra.id);
                            if (!seen.has(key)) {
                                seen.add(key);
                                mergedResults.push(extra);
                            }
                        }
                        applyResults(mergedResults);
                    } catch {
                        /* Keep the unified result feed visible. */
                    }
                })();
                // Age only gates which tests a student may *start* (testDefs
                // below). It must never hide history they already earned, so
                // filteredResults is intentionally not filtered by age.

                if (data.results && data.results.length > 0 && userAge === null) {
                    setUserAge(data.results[0].age || null);
                }
            }
        } catch (error) {
            console.error('Error fetching dashboard data:', error);
            setLoadError('Could not reach the service. Please check your connection and try again.');
        } finally {
            setLoading(false);
        }
    };

    if (isLoading || loading) {
        return (
            <div className="min-h-screen flex items-center justify-center" style={{ backgroundColor: '#faf4ec' }}>
                <div className="text-center">
                    <div style={{
                        width: '60px',
                        height: '60px',
                        border: '4px solid #e5e7eb',
                        borderTop: '4px solid #9a3197',
                        borderRadius: '50%',
                        animation: 'spin 1s linear infinite',
                        margin: '0 auto 16px'
                    }}></div>
                    <div style={{ color: '#9a3197', fontSize: '18px', fontWeight: '600' }}>Loading Dashboard...</div>
                </div>
                <style jsx>{`
          @keyframes spin {
            0% { transform: rotate(0deg); }
            100% { transform: rotate(360deg); }
          }
        `}</style>
            </div>
        );
    }

    const testDefs: (TestDef & { eligible: boolean; sub: string })[] = [
        { slug: 'mbti', label: 'MBTI Test', questions: qCount('mbti', 70), durationMins: dMins('mbti', 45), color: '#9a3197', eligible: userAge !== null && userAge >= 18, sub: 'Ages 18+' },
        { slug: 'cognitive', label: 'Cognitive Test', questions: qCount('cognitive', 60), durationMins: dMins('cognitive', 40), color: '#7c2579', eligible: userAge !== null && userAge < 18, sub: 'Ages under 18' },
        { slug: 'psychometric', label: 'Psychometric Test', questions: qCount('psychometric', 15), durationMins: dMins('psychometric', 10), color: '#b655b3', eligible: true, sub: 'All ages' },
        { slug: 'pescio', label: 'PESCIO Test', questions: qCount('pescio', 36), durationMins: dMins('pescio', 20), color: '#5e1c5c', eligible: true, sub: 'All ages' },
        { slug: 'behavioral', label: 'Behavioral Test', questions: qCount('behavioral', 15), durationMins: dMins('behavioral', 10), color: '#c57cc2', eligible: userAge !== null && userAge <= 15, sub: 'Ages 15 & below' },
    ];
    const eligibleTests = testDefs.filter((t) => t.eligible);
    const memberSince = user?.created_at ? new Date(user.created_at).toLocaleDateString('en-US', { month: 'long', year: 'numeric' }) : '—';
    // Declared before visibleResults: the filter callback runs synchronously,
    // so a later const declaration would be in the temporal dead zone and
    // throw on the first keystroke in the search box.
    const labelForType = (type: string) => {
        const map: Record<string, string> = { mvti: 'MBTI Test', mbti: 'MBTI Test', cognitive: 'Cognitive Test', psychometric: 'Psychometric', pescio: 'PESCIO Test', behavioral: 'Behavioral' };
        return map[type] || `${type.charAt(0).toUpperCase()}${type.slice(1)} Test`;
    };
    const visibleResults = testResults.filter((r) => {
        if (!searchQuery.trim()) return true;
        const q = searchQuery.trim().toLowerCase();
        return labelForType(r.test_type).toLowerCase().includes(q);
    });

    return (
        <div className="min-h-screen">

            {}
            <div style={{ maxWidth: '1400px', margin: '0 auto', padding: '24px 20px' }}>
                {loadError && (
                    <div role="alert" style={{
                        background: '#fef2f2', border: '1px solid #fecaca', borderRadius: '12px',
                        padding: '14px 18px', marginBottom: '16px', display: 'flex',
                        alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: '10px',
                    }}>
                        <span style={{ color: '#b91c1c', fontSize: '14px' }}>{loadError}</span>
                        <button
                            onClick={() => { setLoadError(''); setLoading(true); fetchDashboardData(); }}
                            style={{ padding: '8px 18px', borderRadius: '8px', border: 'none', background: '#9a3197', color: 'white', fontWeight: 600, cursor: 'pointer', fontSize: '13px' }}
                        >
                            Try again
                        </button>
                    </div>
                )}
                <div className="test-dashboard-content">
                    <div style={{ animation: 'fadeIn 0.6s ease-out' }}>
                        {activeTab === 'overview' && (
                            <div>
                                {}
                                <div style={{
                                    display: panelMode && openTest ? 'none' : 'grid',
                                    gridTemplateColumns: 'repeat(auto-fit, minmax(min(200px, 100%), 1fr))',
                                    gap: '16px',
                                    marginBottom: '24px'
                                }}>
                                    {(() => {
                                        const typeForSlug = (slug: string | null) => slug === 'mbti' ? 'mvti' : slug;
                                        if (openTest) {
                                            const scoped = testResults.filter((r) => r.test_type === typeForSlug(openTest));
                                            const avg = scoped.length > 0 ? (scoped.reduce((sum, r) => sum + (r.percentage || 0), 0) / scoped.length).toFixed(2) : '0.00';
                                            const outcome = openTest === 'mbti'
                                                ? (scoped[0]?.mbti_type || '—')
                                                : openTest === 'pescio'
                                                    ? (scoped[0]?.top_category || '—')
                                                    : `${avg}%`;
                                            return [
                                                { label: 'Tests Completed', value: scoped.length, icon: <ClipboardCheckIcon />, color: '#10b981', bg: '#d1fae5' },
                                                { label: openTest === 'mbti' || openTest === 'pescio' ? 'Outcome' : 'Average Score', value: outcome, icon: <ChartBarIcon />, color: '#9a3197', bg: '#f3e8ff' },
                                                { label: 'Bookmarks', value: scoped.reduce((sum, r) => sum + (r.bookmarked_count || 0), 0), icon: <BookmarkIcon />, color: '#5e1c5c', bg: '#ede4d3' },
                                                { label: 'Hints Used', value: scoped.reduce((sum, r) => sum + (r.hints_used_count || 0), 0), icon: <LightBulbIcon />, color: '#f59e0b', bg: '#fef3c7' }
                                            ];
                                        }
                                        // Scored tests show an average %. Instruments without
                                        // right/wrong answers (MBTI, PESCIO) show their outcome.
                                        const outcomeFor = (slug: string) => {
                                            const rs = testResults.filter((r) => r.test_type === typeForSlug(slug));
                                            if (rs.length === 0) return null;
                                            if (slug === 'mbti') return rs[0].mbti_type || 'Completed';
                                            if (slug === 'pescio') return rs[0].top_category || 'Completed';
                                            const avg = rs.reduce((sum, r) => sum + (r.percentage || 0), 0) / rs.length;
                                            return `${avg.toFixed(2)}%`;
                                        };
                                        return eligibleTests.map((t) => ({
                                            label: t.slug === 'mbti' ? 'MBTI Type' : t.slug === 'pescio' ? 'Top Interest' : `${t.label} Score`,
                                            value: (() => { const v = outcomeFor(t.slug); return v === null ? '—' : v; })(),
                                            icon: <ClipboardCheckIcon />,
                                            color: t.color,
                                            bg: `${t.color}15`,
                                        }));
                                    })().map((stat, index) => (
                                        <div
                                            key={index}
                                            style={{
                                                backgroundColor: stat.bg,
                                                borderRadius: '12px',
                                                padding: '20px',
                                                border: `2px solid ${stat.color}`,
                                                animation: `scaleIn 0.5s ease-out ${index * 0.1}s both`,
                                                transition: 'transform 0.3s ease',
                                                cursor: 'pointer'
                                            }}
                                            onMouseOver={(e) => e.currentTarget.style.transform = 'translateY(-4px)'}
                                            onMouseOut={(e) => e.currentTarget.style.transform = 'translateY(0)'}
                                        >
                                            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start' }}>
                                                <div>
                                                    <div style={{ fontSize: '12px', fontWeight: '600', color: stat.color, marginBottom: '8px' }}>
                                                        {stat.label}
                                                    </div>
                                                    <div style={{ fontSize: '20px', fontWeight: 'bold', color: '#1f2937' }}>
                                                        {stat.value}
                                                    </div>
                                                </div>
                                                <div style={{ width: '32px', height: '32px', color: stat.color }}>{stat.icon}</div>
                                            </div>
                                        </div>
                                    ))}
                                </div>

                                {}
                                {/* Available Tests: the entry point for starting one. The
                                    ActivityPanel copy refers to this section, so it must
                                    exist even when the student has history. */}
                                {!panelMode && !openTest && (
                                    <div style={{ marginBottom: '16px', backgroundColor: 'white', borderRadius: '12px', boxShadow: '0 2px 8px rgba(0,0,0,0.1)', padding: '16px' }}>
                                        <h2 style={{ fontSize: '15px', fontWeight: 700, color: '#1f2937', margin: 0 }}>Available Tests</h2>
                                        <p style={{ fontSize: '12px', color: '#9ca3af', margin: '2px 0 14px' }}>
                                            Pick a test and hit Take Test to send a request to the admin.
                                        </p>
                                        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(220px, 100%), 1fr))', gap: '12px' }}>
                                            {/* Only tests this student may actually take are
                                                listed. Ineligible ones are not shown at all. */}
                                            {testDefs.filter((t) => t.eligible).map((t) => (
                                                <div key={t.slug} style={{
                                                    border: `1px solid ${t.color}55`,
                                                    borderRadius: '10px', padding: '14px',
                                                    display: 'flex', flexDirection: 'column', gap: '6px',
                                                    backgroundColor: 'white',
                                                }}>
                                                    <div style={{ fontSize: '14px', fontWeight: 700, color: t.color }}>{t.label}</div>
                                                    <div style={{ fontSize: '12px', color: '#6b7280' }}>
                                                        {t.questions} questions · {t.durationMins} mins · {t.sub}
                                                    </div>
                                                    <Link href={`/student/test?test=${t.slug}&mode=take`} style={{
                                                        marginTop: '4px', alignSelf: 'flex-start', padding: '6px 14px', borderRadius: '6px',
                                                        fontSize: '11px', fontWeight: 700, backgroundColor: t.color, color: 'white', textDecoration: 'none',
                                                    }}>Take Test →</Link>
                                                </div>
                                            ))}
                                        </div>
                                    </div>
                                )}

                                {!panelMode && !openTest && <ActivityPanel tests={eligibleTests} />}

                                {openTest && panelMode && (
                                    <TestPanel
                                        key={`${openTest}-${panelMode}`}
                                        test={eligibleTests.find((t) => t.slug === openTest) || testDefs.find((t) => t.slug === openTest) || testDefs[0]}
                                        mode={panelMode}
                                        onRefresh={fetchDashboardData}
                                    />
                                )}

                            </div>
                        )}

                        {activeTab === 'history' && (
                            <div style={{
                                backgroundColor: 'white',
                                borderRadius: '12px',
                                padding: '24px',
                                boxShadow: '0 2px 8px rgba(0, 0, 0, 0.1)',
                                animation: 'fadeIn 0.5s ease-out'
                            }}>
                                <div style={{ display: 'flex', alignItems: 'center', gap: '12px', marginBottom: '20px' }}>
                                    <div style={{ color: '#9a3197' }}>
                                        <BookOpenIcon />
                                    </div>
                                    <h2 style={{ fontSize: '16px', fontWeight: 'bold', color: '#1f2937', margin: 0 }}>
                                        Complete Test History
                                    </h2>
                                </div>
                                <div style={{ display: 'flex', flexDirection: 'column', gap: '12px' }}>
                                    {visibleResults.length === 0 && (
                                        <p style={{ color: '#6b7280', fontSize: '14px' }}>No tests match your search.</p>
                                    )}
                                    {visibleResults.map((result) => (
                                        <div
                                            key={result.id}
                                            style={{
                                                padding: '10px 12px',
                                                borderRadius: '8px',
                                                border: '1px solid #e5e7eb',
                                                transition: 'all 0.3s ease',
                                                cursor: 'pointer'
                                            }}
                                            onMouseOver={(e) => {
                                                e.currentTarget.style.borderColor = '#9a3197';
                                                e.currentTarget.style.backgroundColor = '#f9fafb';
                                            }}
                                            onMouseOut={(e) => {
                                                e.currentTarget.style.borderColor = '#e5e7eb';
                                                e.currentTarget.style.backgroundColor = 'white';
                                            }}
                                        >
                                            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                                                <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
                                                    <div style={{ width: '24px', height: '24px', color: '#9a3197' }}>
                                                        {result.test_type === 'mvti' ? <AcademicCapIcon /> : <ChartBarIcon />}
                                                    </div>
                                                    <div>
                                                        <div style={{ fontSize: '13px', fontWeight: '600', color: '#1f2937', marginBottom: '4px' }}>
                                                            {labelForType(result.test_type)}
                                                        </div>
                                                        <div style={{ fontSize: '13px', color: '#6b7280' }}>
                                                            {new Date(result.completed_at).toLocaleString('en-US', {
                                                                year: 'numeric',
                                                                month: 'long',
                                                                day: 'numeric',
                                                                hour: 'numeric',
                                                                minute: '2-digit',
                                                                hour12: true,
                                                            })}
                                                        </div>
                                                    </div>
                                                </div>
                                                <div style={{ textAlign: 'right' }}>
                                                    {result.test_type === 'mvti' ? (
                                                        <>
                                                            <div style={{ fontSize: '16px', fontWeight: 'bold', color: '#9a3197' }}>{result.mbti_type || 'Completed'}</div>
                                                            <div style={{ fontSize: '12px', color: '#6b7280' }}>Personality type</div>
                                                        </>
                                                    ) : result.test_type === 'pescio' ? (
                                                        <>
                                                            <div style={{ fontSize: '16px', fontWeight: 'bold', color: '#5e1c5c' }}>{result.top_category || 'Completed'}</div>
                                                            <div style={{ fontSize: '12px', color: '#6b7280' }}>Top interest</div>
                                                        </>
                                                    ) : (
                                                        <>
                                                            <div style={{
                                                                fontSize: '16px',
                                                                fontWeight: 'bold',
                                                                color: Number(result.percentage ?? 0) >= 50 ? '#10b981' : '#ef4444'
                                                            }}>
                                                                {Number(result.percentage ?? 0).toFixed(2)}%
                                                            </div>
                                                            <div style={{ fontSize: '12px', color: '#6b7280' }}>
                                                                {result.total_score}/{result.max_score} correct
                                                            </div>
                                                        </>
                                                    )}
                                                </div>
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            </div>
                        )}

                        {activeTab === 'profile' && (
                            <div style={{
                                backgroundColor: 'white',
                                borderRadius: '12px',
                                padding: '24px',
                                boxShadow: '0 2px 8px rgba(0, 0, 0, 0.1)',
                                animation: 'fadeIn 0.5s ease-out'
                            }}>
                                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: '24px' }}>
                                    <div style={{ display: 'flex', alignItems: 'center', gap: '12px' }}>
                                        <div style={{ color: '#9a3197' }}>
                                            <UserIcon />
                                        </div>
                                        <h2 style={{ fontSize: '20px', fontWeight: 'bold', color: '#1f2937', margin: 0 }}>
                                            My Profile
                                        </h2>
                                    </div>
                                    
                                </div>

                                <div style={{ textAlign: 'center', padding: '40px 20px' }}>
                                    <div style={{
                                        width: '100px',
                                        height: '100px',
                                        borderRadius: '50%',
                                        backgroundColor: '#9a3197',
                                        display: 'flex',
                                        alignItems: 'center',
                                        justifyContent: 'center',
                                        color: 'white',
                                        margin: '0 auto 20px',
                                        animation: 'pulse 2s ease-in-out infinite'
                                    }}>
                                        <div style={{ width: '48px', height: '48px' }}>
                                            <UserIcon />
                                        </div>
                                    </div>
                                    <h3 style={{ fontSize: '24px', fontWeight: 'bold', color: '#1f2937', marginBottom: '8px', wordBreak: 'break-word', maxWidth: '100%' }}>
                                        {user?.name || (user?.email ? user.email.split('@')[0] : 'Student')}
                                    </h3>
                                    <p style={{ color: '#9ca3af', fontSize: '13px', marginBottom: '4px', wordBreak: 'break-all' }}>
                                        {user?.email}
                                    </p>
                                    <p style={{ color: '#6b7280', fontSize: '14px', marginBottom: '24px' }}>
                                        Student Profile
                                    </p>

                                    <div style={{
                                        display: 'grid',
                                        gridTemplateColumns: 'repeat(auto-fit, minmax(min(200px, 100%), 1fr))',
                                        gap: '16px',
                                        textAlign: 'left',
                                        marginTop: '32px'
                                    }}>
                                        {[
                                            { label: 'Email', value: user?.email, icon: <MailIcon /> },
                                            { label: 'Role', value: 'Student', icon: <AcademicCapIcon /> },
                                            { label: 'Member Since', value: memberSince, icon: <CalendarIcon /> },
                                            { label: 'Tests Completed', value: testResults.filter((r) => r.is_completed).length, icon: <CheckCircleIcon /> }
                                        ].map((item, index) => (
                                            <div
                                                key={index}
                                                style={{
                                                    padding: '16px',
                                                    borderRadius: '8px',
                                                    backgroundColor: '#f9fafb',
                                                    border: '1px solid #e5e7eb',
                                                    animation: `fadeInUp 0.5s ease-out ${index * 0.1}s both`
                                                }}
                                            >
                                                <div style={{ width: '24px', height: '24px', color: '#9a3197', marginBottom: '8px' }}>{item.icon}</div>
                                                <div style={{ fontSize: '12px', color: '#6b7280', marginBottom: '4px' }}>
                                                    {item.label}
                                                </div>
                                                <div style={{ fontSize: '13px', fontWeight: '600', color: '#1f2937', wordBreak: 'break-all', overflowWrap: 'anywhere', minWidth: 0 }}>
                                                    {item.value}
                                                </div>
                                            </div>
                                        ))}
                                    </div>
                                </div>
                            </div>
                        )}
                    </div>
                </div>
            </div>

            <style jsx>{`
        @keyframes slideDown {
          from {
            transform: translateY(-100%);
            opacity: 0;
          }
          to {
            transform: translateY(0);
            opacity: 1;
          }
        }

        @keyframes fadeIn {
          from { opacity: 0; }
          to { opacity: 1; }
        }

        @keyframes slideInLeft {
          from {
            transform: translateX(-50px);
            opacity: 0;
          }
          to {
            transform: translateX(0);
            opacity: 1;
          }
        }

        @keyframes slideInRight {
          from {
            transform: translateX(50px);
            opacity: 0;
          }
          to {
            transform: translateX(0);
            opacity: 1;
          }
        }

        @media (max-width: 860px) {
          .test-dashboard-content {
            width: 100%;
            min-width: 0;
          }
          .dashboard-search-wrap {
            min-width: 0 !important;
            width: 100%;
          }
        }

        @keyframes fadeInUp {
          from {
            transform: translateY(20px);
            opacity: 0;
          }
          to {
            transform: translateY(0);
            opacity: 1;
          }
        }

        @keyframes scaleIn {
          from {
            transform: scale(0.9);
            opacity: 0;
          }
          to {
            transform: scale(1);
            opacity: 1;
          }
        }

        @keyframes bounce {
          0%, 100% {
            transform: translateY(0);
          }
          50% {
            transform: translateY(-10px);
          }
        }

        @keyframes pulse {
          0%, 100% {
            transform: scale(1);
          }
          50% {
            transform: scale(1.05);
          }
        }

        .hide-scrollbar::-webkit-scrollbar {
          display: none; /* Chrome, Safari, Opera */
        }
      `}</style>
        </div>
    );
}


export default function StudentDashboard() {
    return <Suspense fallback={<LoadingScreen />}><StudentDashboardContent /></Suspense>;
}
