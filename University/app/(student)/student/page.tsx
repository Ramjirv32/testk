'use client';

import React, { useCallback, useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { Chart as ChartJS, ArcElement, Tooltip, Legend } from 'chart.js';
import { Pie } from 'react-chartjs-2';
import { API_URL } from '@/lib/config';
import CountryPhoneInput from '@/components/CountryPhoneInput';

ChartJS.register(ArcElement, Tooltip, Legend);

/**
 * Student dashboard — port of resources/views/student/dashboard.blade.php.
 *
 * Layout, class names and copy follow the Blade template. Data comes from
 * GET /api/dashboard/summary, falling back to /api/auth/me when that call
 * fails. Missing widgets degrade exactly like the Blade @else branches ("No
 * survey data available", "No surveys available at the moment").
 */

interface Profile {
    name?: string;
    email?: string;
    phone_no?: string;
    gender?: string;
    address?: string;
    city?: string;
    state?: string;
    pincode?: string;
    country?: { name?: string } | null;
    academic?: { level?: string; gpa_score?: number; gpa_scale?: number; backlogs?: number } | null;
    created_at?: string;
}

interface SurveySummary {
    id: string;
    intake_targeting?: string;
    priorities?: string[];
    answers?: Record<string, Record<string, string | null>>;
    created_at?: string;
    country?: { name?: string } | null;
    academic?: { level?: string } | null;
}

interface ShortlistRow {
    id: string;
    name: string;
    logo?: string | null;
    address?: string;
    country_name?: string;
    attendances?: string[];
    global_ranking?: string | number;
    url: string;
}

interface DashboardSummary {
    profile?: Profile | null;
    surveys_taken?: number;
    subscription?: { plan_name?: string; plan_start_date?: string; plan_end_date?: string | null; find_your_fit_limit?: number; pending_plan_name?: string; pending_effective_at?: string; active_until?: string; discontinued?: boolean } | null;
    last_survey?: SurveySummary | null;
    shortlist?: ShortlistRow[];
    chart?: { labels: string[]; data: number[] } | null;
    highlights?: { label: string; value: string }[] | null;
    highlights_for?: string;
    tier?: string;
    note?: string;
    career_survey?: { id: string; has_results: boolean } | null;
}

const chartColors = ['#4BC0C0', '#9966FF', '#FF9F40', '#FF6384', '#9A3197'];

/** 12-hour clock with AM/PM — the student portal is 12-hour everywhere. */
/** Address often already ends with the country ("Baku, Azerbaijan"); never print it twice. */
function locationLine(address?: string, country?: string): string {
    const a = (address || '').trim();
    const c = (country || '').trim();
    if (!a) return c || 'N/A';
    if (!c) return a;
    return a.toLowerCase().includes(c.toLowerCase()) ? a : `${a}, ${c}`;
}

function formatDateTime(value?: string | null) {
    if (!value) return 'N/A';
    const date = new Date(value);
    if (isNaN(date.getTime())) return 'N/A';
    return date.toLocaleString('en-US', {
        day: '2-digit', month: 'short', year: 'numeric',
        hour: 'numeric', minute: '2-digit', hour12: true,
    });
}

async function fetchGeoList(path: string, key: string, signal?: AbortSignal): Promise<string[]> {
    try {
        const res = await fetch(`${API_URL}${path}`, { credentials: 'include', signal });
        if (!res.ok) return [];
        const data = await res.json();
        return Array.isArray(data?.[key]) ? data[key] : [];
    } catch {
        return [];
    }
}

/** Keep an already-saved value selectable even if the dataset spells it differently. */
function keepCurrent(list: string[], current: string): string[] {
    if (!current || list.some((v) => v.toLowerCase() === current.toLowerCase())) return list;
    return [current, ...list];
}

export default function StudentDashboardPage() {
    const [data, setData] = useState<DashboardSummary | null>(null);
    const [surveyList, setSurveyList] = useState<{ id: string; created_at: string; country_name?: string }[]>([]);
    const [selectedSurveyId, setSelectedSurveyId] = useState('');
    const [selectedView, setSelectedView] = useState<{
        survey: SurveySummary | null;
        shortlist: ShortlistRow[];
        chart: DashboardSummary['chart'];
        highlights: { label: string; value: string }[];
        highlightsFor: string;
        tier: string;
        note: string;
    } | null>(null);
    const [loading, setLoading] = useState(true);
    const [editOpen, setEditOpen] = useState(false);
    const [saving, setSaving] = useState(false);
    const [notice, setNotice] = useState<string | null>(null);
    const [noticeType, setNoticeType] = useState<'success' | 'error'>('success');
    const [countries, setCountries] = useState<string[]>([]);
    const [states, setStates] = useState<string[]>([]);
    const [cities, setCities] = useState<string[]>([]);
    const [geoCountry, setGeoCountry] = useState('');
    const [geoState, setGeoState] = useState('');
    const [geoCity, setGeoCity] = useState('');
    const [geoLoading, setGeoLoading] = useState(false);
    const [geoError, setGeoError] = useState<string | null>(null);
    // Fast country/state switching used to let an older response overwrite a
    // newer one. Each geo load aborts the previous request.
    const geoAbortRef = useRef<AbortController | null>(null);
    const beginGeoRequest = () => {
        geoAbortRef.current?.abort();
        const controller = new AbortController();
        geoAbortRef.current = controller;
        return controller.signal;
    };

    const [loadError, setLoadError] = useState<string | null>(null);

    const load = useCallback(async () => {
        setLoadError(null);
        setLoading(true);
        let loaded = false;
        let summaryUnavailable = false;
        // Kept isolated so a failed summary request can never skip the
        // /api/auth/me fallback below.
        try {
            const res = await fetch(`${API_URL}/api/dashboard/summary`, { credentials: 'include' });
            if (res.ok) {
                setData((await res.json()) as DashboardSummary);
                loaded = true;
            } else if (res.status === 401) {
                // Only an unauthenticated session may fall back to /me.
            } else {
                // 5xx / 403: the summary data is unavailable. Falling back to
                // /me would synthesise "0 surveys, no plan" and tell a paying
                // student their history disappeared.
                summaryUnavailable = true;
            }
        } catch {
            summaryUnavailable = true;
        }

        if (!loaded && !summaryUnavailable) {
            try {
                const me = await fetch(`${API_URL}/api/auth/me`, { credentials: 'include' });
                if (me.ok) {
                    const payload = await me.json();
                    const user = payload?.user ?? payload;
                    if (user?.name) {
                        setData({
                            profile: {
                                name: user?.name,
                                email: user?.email,
                                phone_no: user?.phone_no ?? user?.phone,
                                gender: user?.gender,
                                address: user?.address,
                                city: user?.city,
                                state: user?.state,
                                pincode: user?.pincode,
                                country: user?.country,
                                created_at: user?.created_at,
                            },
                            surveys_taken: 0,
                            subscription: null,
                            last_survey: null,
                            shortlist: [],
                            chart: null,
                            career_survey: null,
                        });
                        loaded = true;
                    }
                }
            } catch {
                /* both sources failed */
            }
        }

        if (!loaded) {
            // Both sources failed — the dashboard would otherwise render as a
            // believable all-N/A empty state. Say what actually happened.
            setData(null);
            setLoadError('We could not load your dashboard right now. Please check your connection and try again.');
        }
        setLoading(false);
    }, []);

    useEffect(() => {
        void load();
    }, [load]);

    // The switcher needs every survey, not just the latest.
    useEffect(() => {
        let cancelled = false;
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/survey/history?page_size=50`, {
                    credentials: 'include',
                    signal: AbortSignal.timeout(8000),
                });
                if (!res.ok) return;
                const body = await res.json();
                const list = Array.isArray(body?.surveys) ? body.surveys : [];
                if (cancelled) return;
                setSurveyList(list);
                if (list.length > 0) setSelectedSurveyId((prev) => prev || list[0].id);
            } catch {
                /* the dashboard still works with the latest survey only */
            }
        })();
        return () => { cancelled = true; };
    }, []);

    const pickSurvey = async (id: string) => {
        setSelectedSurveyId(id);
        if (!id) return;
        try {
            const res = await fetch(`${API_URL}/api/survey/${encodeURIComponent(id)}`, { credentials: 'include' });
            if (!res.ok) return;
            const body = await res.json();
            setSelectedView({
                survey: body?.survey ?? null,
                shortlist: Array.isArray(body?.shortlist) ? body.shortlist : [],
                chart: body?.chart ?? null,
                highlights: Array.isArray(body?.highlights) ? body.highlights : [],
                highlightsFor: typeof body?.highlights_for === 'string' ? body.highlights_for : '',
                tier: typeof body?.tier === 'string' ? body.tier : 'rules',
                note: [body?.rank_note, body?.note].filter(Boolean).join(' '),
            });
        } catch {
            /* keep whatever is on screen */
        }
    };

    const profile = data?.profile;
    const lastSurvey = selectedView ? selectedView.survey : (data?.last_survey ?? null);
    const shortlist = selectedView ? selectedView.shortlist : (data?.shortlist ?? []);
    const chart = selectedView ? selectedView.chart : (data?.chart ?? null);
    const highlights = selectedView ? selectedView.highlights : (data?.highlights ?? []);
    const highlightsFor = selectedView ? selectedView.highlightsFor : (data?.highlights_for ?? '');
    const tier = selectedView ? selectedView.tier : (data?.tier ?? 'rules');
    const shortlistNote = selectedView ? selectedView.note : (data?.note ?? '');
    const selectedSurveyLabel = (() => {
        const index = surveyList.findIndex((s) => s.id === selectedSurveyId);
        if (index < 0) return '';
        return `Survey ${surveyList.length - index}`;
    })();
    const plan = data?.subscription;

    const openEditor = async () => {
        const country = profile?.country?.name || '';
        const state = profile?.state || '';
        const city = profile?.city || '';
        setGeoCountry(country);
        setGeoState(state);
        setGeoCity(city);
        setGeoError(null);
        setEditOpen(true);
        setGeoLoading(true);
        const signal = beginGeoRequest();
        try {
            if (countries.length === 0) {
                const list = await fetchGeoList('/api/geo/countries', 'countries', signal);
                if (!signal.aborted) setCountries(list);
            }
            if (country) {
                const list = await fetchGeoList(`/api/geo/states?country=${encodeURIComponent(country)}`, 'states', signal);
                if (!signal.aborted) setStates(keepCurrent(list, state));
            }
            if (country && state) {
                const list = await fetchGeoList(
                    `/api/geo/cities?country=${encodeURIComponent(country)}&state=${encodeURIComponent(state)}`,
                    'cities',
                    signal
                );
                if (!signal.aborted) setCities(keepCurrent(list, city));
            }
        } finally {
            if (!signal.aborted) setGeoLoading(false);
        }
    };

    const changeCountry = async (value: string) => {
        setGeoCountry(value);
        setGeoState('');
        setGeoCity('');
        setStates([]);
        setCities([]);
        setGeoError(null);
        if (!value) return;
        setGeoLoading(true);
        const signal = beginGeoRequest();
        try {
            const list = await fetchGeoList(`/api/geo/states?country=${encodeURIComponent(value)}`, 'states', signal);
            if (signal.aborted) return;
            setStates(list);
            // An empty list is a valid answer (some countries have no states);
            // it is not an error.
        } finally {
            if (!signal.aborted) setGeoLoading(false);
        }
    };

    const changeState = async (value: string) => {
        setGeoState(value);
        setGeoCity('');
        setCities([]);
        setGeoError(null);
        if (!value || !geoCountry) return;
        setGeoLoading(true);
        const signal = beginGeoRequest();
        try {
            const list = await fetchGeoList(
                `/api/geo/cities?country=${encodeURIComponent(geoCountry)}&state=${encodeURIComponent(value)}`,
                'cities',
                signal
            );
            if (signal.aborted) return;
            setCities(list);
        } finally {
            if (!signal.aborted) setGeoLoading(false);
        }
    };

    const handleSaveProfile = async (e: React.FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        const form = new FormData(e.currentTarget);
        setSaving(true);
        setNotice(null);
        try {
            const res = await fetch(`${API_URL}/api/profile`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(Object.fromEntries(form.entries())),
            });
            if (res.ok) {
                setNoticeType('success');
                setNotice('Profile updated.');
                setEditOpen(false);
                await load();
            } else {
                setNoticeType('error');
                setNotice('Could not save your profile. Please try again.');
            }
        } catch {
            setNoticeType('error');
                setNotice('Could not save your profile. Please try again.');
        } finally {
            setSaving(false);
        }
    };

    if (loadError && !data) {
        return (
            <div className="analytics-report" style={{ padding: '40px 20px' }}>
                <div role="alert" className="alert alert-danger d-flex align-items-center justify-content-between flex-wrap gap-2" style={{ maxWidth: '720px', margin: '40px auto' }}>
                    <span>{loadError}</span>
                    <button className="btn btn-outline-danger btn-sm" onClick={() => void load()}>Try again</button>
                </div>
            </div>
        );
    }

    return (
        <div className="analytics-report">
            <h3 className="mb-3">Dashboard</h3>

            <div className="d-flex w-100 flex-column">
                <div id="profile" className="d-flex justify-content-between align-items-center mb-4">
                    <h3>User Profile</h3>
                    <button className="btn btn-primary" onClick={openEditor}>
                        Edit Profile
                    </button>
                </div>

                <div className="d-flex w-100">
                    <div className="d-flex flex-column w-100">
                        <div className="row">
                            <div className="col-md-6 d-flex flex-column gap-3">
                                <p><strong>Name:</strong> {profile?.name || 'N/A'}</p>
                                <p><strong>Email:</strong> {profile?.email || 'N/A'}</p>
                                <p><strong>Phone:</strong> {profile?.phone_no || 'N/A'}</p>
                                <p><strong>State:</strong> {profile?.state || 'N/A'}</p>
                                <p><strong>Country:</strong> {profile?.country?.name || 'N/A'}</p>
                            </div>
                            <div className="col-md-6 d-flex flex-column gap-3">
                                <p><strong>Gender:</strong> {profile?.gender || 'N/A'}</p>
                                <p><strong>Address:</strong> {profile?.address || 'N/A'}</p>
                                <p><strong>City:</strong> {profile?.city || 'N/A'}</p>
                                <p><strong>Pincode:</strong> {profile?.pincode || 'N/A'}</p>
                                <p>
                                    <strong>Study level:</strong>{' '}
                                    {profile?.academic?.level
                                        ? `${profile.academic.level[0].toUpperCase()}${profile.academic.level.slice(1)}'s`
                                        : 'N/A'}
                                </p>
                                <p>
                                    <strong>Academic score:</strong>{' '}
                                    {profile?.academic?.gpa_score
                                        ? `${profile.academic.gpa_score}/${profile.academic.gpa_scale ?? '—'}`
                                        : 'N/A'}
                                </p>
                                <p>
                                    <strong>Created At:</strong>{' '}
                                    {profile?.created_at
                                        ? formatDateTime(profile.created_at)
                                        : 'N/A'}
                                </p>
                            </div>
                        </div>
                    </div>
                </div>
            </div>

            {notice && <div className={`alert mt-4 mb-0 ${noticeType === 'error' ? 'alert-danger' : 'alert-success'}`} role={noticeType === 'error' ? 'alert' : 'status'}>{notice}</div>}

            <div className="dashboard-overview mt-4">
                <div className="stat-card">
                    <i className="icon fas fa-user-circle" />
                    <div>
                        <h3>Name: {profile?.name || 'N/A'}</h3>
                        <p>{profile?.email || 'N/A'}</p>
                    </div>
                </div>
                <div className="stat-card">
                    <i className="icon fas fa-chart-bar" />
                    <div className="w-100">
                        <h3>Number of Surveys Taken</h3>
                        <p className="progress-bar-label">{data?.surveys_taken ?? 0}</p>
                    </div>
                </div>
                <div className="stat-card">
                    <i className="icon fas fa-id-card" />
                    <div>
                        <h3>Subscription</h3>
                        <p>{plan?.plan_name || (loading ? '…' : 'N/A')}</p>
                        {plan?.discontinued && (
                            <p style={{ fontSize: '12px', color: '#b45309', margin: '4px 0 0' }}>
                                Discontinued — access until {plan.plan_end_date || 'the paid end date'}
                            </p>
                        )}
                        {plan?.pending_plan_name && (
                            <div className="text-muted" style={{ fontSize: 12 }}>
                                Downgrade to {plan.pending_plan_name} on {plan.pending_effective_at}
                            </div>
                        )}
                        <Link href="/student/plans" className="btn btn-sm btn-outline-primary mt-1">
                            Manage Plan
                        </Link>
                    </div>
                </div>
                <div className="stat-card">
                    <i className="icon fas fa-calendar-alt" />
                    <div className="w-100">
                        <h3>Plan Duration</h3>
                        <p>
                            {plan
                                ? `${plan.plan_start_date || '—'} → ${plan.plan_end_date || 'Lifetime'}`
                                : loading ? '…' : 'N/A'}
                        </p>
                    </div>
                </div>
            </div>

            <div className="card mb-4" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                <div className="card-body d-flex flex-wrap justify-content-between align-items-center gap-3">
                    <div>
                        <h4 className="mb-1" style={{ color: '#070642', fontSize: 18 }}>Career Interest Survey</h4>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            Match your interests to career areas and see example roles.
                        </p>
                    </div>
                    <Link href="/student/career-survey" className="btn btn-primary">
                        Take / View Results
                    </Link>
                </div>
            </div>

            <div className="row">
                <div className="col-lg-12">
                    <div className="chart-card">
                        <h4 className="survey-title d-flex flex-wrap justify-content-between align-items-center gap-2">
                            <span>
                                <i className="fas fa-file-alt" /> {surveyList.length > 1 ? 'Your Surveys' : 'Last Survey'}
                            </span>
                            {surveyList.length > 1 && (
                                <select
                                    className="form-select form-select-sm"
                                    style={{ maxWidth: 320 }}
                                    aria-label="Choose a survey"
                                    value={selectedSurveyId}
                                    onChange={(e) => void pickSurvey(e.target.value)}
                                >
                                    {surveyList.map((s, index) => (
                                        <option key={s.id} value={s.id}>
                                            {`Survey ${surveyList.length - index} · ${new Date(s.created_at).toLocaleDateString('en-GB', { day: '2-digit', month: 'short', year: 'numeric' })}${s.country_name ? ` · ${s.country_name}` : ''}`}
                                        </option>
                                    ))}
                                </select>
                            )}
                        </h4>

                        {lastSurvey ? (
                            <div className="row">
                                <div className="col-lg-5">
                                    <div className="row align-items-center g-2">
                                        <div className="col-6 col-md-5">
                                            <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', maxWidth: 190, margin: '0 auto' }}>
                                                {chart && chart.data.some((n) => n > 0) ? (
                                                    <Pie
                                                        data={{
                                                            // Zero series are dropped: an empty "Int'l Students"
                                                            // slice reads as "none" when it usually means "not published".
                                                            labels: chart.labels.filter((_, i) => (chart.data[i] || 0) > 0),
                                                            datasets: [{
                                                                data: chart.data.filter((n) => n > 0),
                                                                backgroundColor: chartColors.filter((_, i) => (chart.data[i] || 0) > 0),
                                                            }],
                                                        }}
                                                        options={{
                                                            plugins: {
                                                                title: { display: false },
                                                                // The custom legend beside the chart carries all five
                                                                // at-a-glance values; the default one only knew the slices.
                                                                legend: { display: false },
                                                            },
                                                            animation: {
                                                                duration: 1500,
                                                                easing: 'easeOutQuart',
                                                            },
                                                        }}
                                                    />
                                                ) : (
                                                    <div className="text-muted py-5 text-center">No metrics for this survey.</div>
                                                )}
                                            </div>
                                        </div>
                                        {highlights.length > 0 && (
                                            <div className="col-6 col-md-7">
                                                <div className="text-muted mb-2" style={{ fontSize: 12 }}>
                                                    {highlightsFor ? `${highlightsFor} — at a glance` : 'At a glance'}
                                                </div>
                                                <ul className="list-unstyled mb-0">
                                                    {highlights.slice(0, 5).map((h, i) => (
                                                        <li
                                                            key={h.label}
                                                            className="d-flex align-items-center justify-content-between border-bottom py-1"
                                                            style={{ fontSize: 12.5 }}
                                                        >
                                                            <span className="d-flex align-items-center gap-2 text-muted">
                                                                <span
                                                                    aria-hidden
                                                                    style={{
                                                                        width: 10,
                                                                        height: 10,
                                                                        borderRadius: '50%',
                                                                        flex: '0 0 auto',
                                                                        backgroundColor: chartColors[i % chartColors.length],
                                                                    }}
                                                                />
                                                                {h.label}
                                                            </span>
                                                            <strong className="text-end ms-3">{h.value}</strong>
                                                        </li>
                                                    ))}
                                                </ul>
                                            </div>
                                        )}
                                    </div>
                                    <table className="table table-bordered" style={{ width: '100%' }}>
                                        <tbody>
                                            <tr>
                                                <td><strong>University Name:</strong></td>
                                                <td>
                                                    {shortlist.length ? (
                                                        <ul style={{ margin: 0, paddingLeft: 18 }}>
                                                            {shortlist.map((u) => <li key={u.id}>{u.name}</li>)}
                                                        </ul>
                                                    ) : 'N/A'}
                                                </td>
                                            </tr>
                                            <tr>
                                                <td><strong>Intake Targeting:</strong></td>
                                                <td>
                                                    {(() => {
                                                        // Intake is stored either as a date or as text
                                                        // ("September 2027"); never print "Invalid Date".
                                                        if (!lastSurvey.intake_targeting) return 'N/A';
                                                        const d = new Date(lastSurvey.intake_targeting);
                                                        return isNaN(d.getTime())
                                                            ? lastSurvey.intake_targeting
                                                            : d.toLocaleDateString('en-GB', {
                                                                  day: '2-digit', month: 'short', year: 'numeric',
                                                              });
                                                    })()}
                                                </td>
                                            </tr>
                                            <tr>
                                                <td><strong>Country:</strong></td>
                                                <td>{lastSurvey.country?.name || 'N/A'}</td>
                                            </tr>
                                            <tr>
                                                <td><strong>Study level:</strong></td>
                                                <td>
                                                    {lastSurvey.academic?.level
                                                        ? `${lastSurvey.academic.level[0].toUpperCase()}${lastSurvey.academic.level.slice(1)}'s`
                                                        : 'N/A'}
                                                </td>
                                            </tr>
                                            <tr>
                                                <td><strong>Survey Taken on:</strong></td>
                                                <td>
                                                    {lastSurvey.created_at
                                                        ? new Date(lastSurvey.created_at).toLocaleDateString('en-GB', {
                                                              day: '2-digit', month: 'short', year: 'numeric',
                                                          })
                                                        : 'N/A'}
                                                </td>
                                            </tr>
                                            <tr>
                                                <td><strong>Priorities:</strong></td>
                                                <td>{(lastSurvey.priorities || []).join(', ') || 'N/A'}</td>
                                            </tr>
                                        </tbody>
                                    </table>
                                </div>

                                <div className="col-lg-7">
                                    <div className="last-survey-card">
                                        <div className="survey-answers">
                                            <h4 className="text-center fw-bold">Survey Answers</h4>
                                            <ul className="answers-list">
                                                {Object.entries(lastSurvey.answers || {}).map(([priority, details]) => (
                                                    <li key={priority}>
                                                        <div className="priority-box">
                                                            <strong>
                                                                {priority.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase())}
                                                            </strong>
                                                        </div>
                                                        <div className="nested-box">
                                                            <ul className="nested-list">
                                                                {Object.entries(details || {}).map(([k, v]) => (
                                                                    <li key={k}>
                                                                        <strong>
                                                                            {k.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase())}:
                                                                        </strong>{' '}
                                                                        {v || 'N/A'}
                                                                    </li>
                                                                ))}
                                                            </ul>
                                                        </div>
                                                    </li>
                                                ))}

                                                <li>
                                                    <div className="priority-box">
                                                        <strong>PESCIO Career Assessment Result</strong>
                                                    </div>
                                                    <div className="nested-box">
                                                        <ul className="nested-list">
                                                            <li>
                                                                <strong>
                                                                    {data?.career_survey?.has_results ? (
                                                                        <a href={`${API_URL}/api/career-survey/${data.career_survey.id}/pdf`}>
                                                                            Click Here To Download
                                                                        </a>
                                                                    ) : (
                                                                        <span className="text-muted">No results available</span>
                                                                    )}
                                                                </strong>
                                                            </li>
                                                        </ul>
                                                    </div>
                                                </li>
                                            </ul>
                                        </div>
                                    </div>
                                </div>
                            </div>
                        ) : (
                            <div className="alert alert-info">
                                {loading ? 'Loading…' : 'No survey data available.'}
                            </div>
                        )}
                    </div>

                    <div>
                        <div className="d-flex justify-content-between align-items-center mt-3">
                            <h3 className="text-secondary mb-0">Short listed University</h3>
                            <div className="d-flex gap-2">
                                <Link href="/student/survey/history" className="btn btn-outline-secondary">
                                    My Surveys
                                </Link>
                                <Link href="/student/survey" className="btn btn-primary">
                                    Retake Survey
                                </Link>
                            </div>
                        </div>

                        {shortlist.length > 0 ? (
                            <div className="card-body">
                                <div className="d-flex flex-wrap align-items-center gap-2 mb-2">
                                    {tier === 'rag' && <span className="badge bg-primary">Ranked by AI</span>}
                                    {tier === 'vector' && <span className="badge bg-secondary">AI semantic match</span>}
                                    {tier === 'rules' && <span className="badge bg-secondary">Ranked by rules</span>}
                                    <span className="text-muted" style={{ fontSize: 12 }}>
                                        Shortlist for {selectedSurveyLabel || 'this survey'}
                                    </span>
                                </div>
                                {shortlistNote && (
                                    <div className="alert alert-info py-2" role="status">
                                        {shortlistNote}
                                    </div>
                                )}
                                <div className="mb-4">
                                    <div className="table-responsive">
                                        <table className="table table-bordered table-striped text-center align-middle">
                                            <thead style={{ backgroundColor: '#dd6236', color: 'white' }}>
                                                <tr>
                                                    <th style={{ whiteSpace: 'nowrap' }}>Survey</th>
                                                    <th style={{ whiteSpace: 'nowrap' }}>Survey date</th>
                                                    <th style={{ width: '32%', whiteSpace: 'nowrap' }}>University</th>
                                                    <th style={{ width: '24%', whiteSpace: 'nowrap' }}>Location</th>
                                                    <th style={{ width: '14%', whiteSpace: 'nowrap' }}>Attendance</th>
                                                    <th style={{ width: '10%', whiteSpace: 'nowrap' }}>Global Ranking</th>
                                                    <th style={{ width: '10%', whiteSpace: 'nowrap' }}>Action</th>
                                                </tr>
                                            </thead>
                                            <tbody>
                                                {shortlist.map((u) => (
                                                    <tr key={u.id}>
                                                        <td style={{ whiteSpace: 'nowrap' }}>
                                                            {selectedSurveyLabel || `Survey ${surveyList.length || 1}`}
                                                        </td>
                                                        <td style={{ whiteSpace: 'nowrap' }}>
                                                            {lastSurvey?.created_at
                                                                ? new Date(lastSurvey.created_at).toLocaleDateString('en-GB', {
                                                                      day: '2-digit', month: 'short', year: 'numeric',
                                                                  })
                                                                : 'N/A'}
                                                        </td>
                                                        <td>
                                                            <div style={{ display: 'flex', justifyContent: 'flex-start', alignItems: 'center' }}>
                                                                {u.logo && (
                                                                    /* eslint-disable-next-line @next/next/no-img-element */
                                                                    <img
                                                                        src={u.logo}
                                                                        alt="University Logo"
                                                                        onError={(e) => { (e.currentTarget as HTMLImageElement).style.display = 'none'; }}
                                                                        style={{ width: 60, height: 60, marginRight: 20, objectFit: 'contain' }}
                                                                    />
                                                                )}
                                                                <Link href={u.url}>{u.name}</Link>
                                                            </div>
                                                        </td>
                                                        <td>
                                                            <i className="fa-solid fa-location-dot" style={{ marginRight: 5 }} />
                                                            {locationLine(u.address, u.country_name)}
                                                        </td>
                                                        <td>{(u.attendances || []).join(' / ') || 'N/A'}</td>
                                                        <td>{u.global_ranking ?? 'N/A'}</td>
                                                        <td>
                                                            <Link href={u.url} style={{ display: 'block', width: 160 }}>
                                                                Visit Page
                                                            </Link>
                                                        </td>
                                                    </tr>
                                                ))}
                                            </tbody>
                                        </table>
                                    </div>
                                </div>
                            </div>
                        ) : (
                            <div className="alert alert-info mt-4" role="alert">
                                No surveys available at the moment. Please check back later.
                            </div>
                        )}
                    </div>
                </div>
            </div>

            {/* Edit Profile offcanvas — same fields as the Blade form */}
            {editOpen && (
                <>
                    <div
                        className="offcanvas-backdrop fade show"
                        onClick={() => setEditOpen(false)}
                    />
                    <div
                        className="offcanvas offcanvas-end show"
                        tabIndex={-1}
                        style={{ visibility: 'visible' }}
                        aria-labelledby="offcanvasRightLabel"
                    >
                        <div className="offcanvas-header">
                            <h5 className="offcanvas-title text-white" id="offcanvasRightLabel">
                                Edit Profile
                            </h5>
                            <button type="button" className="btn-close" onClick={() => setEditOpen(false)} aria-label="Close" />
                        </div>
                                            <div className="offcanvas-body">
                            <form onSubmit={handleSaveProfile}>
                                <div className="mb-3">
                                    <label htmlFor="phone_no" className="form-label"><strong>Phone:</strong></label>
                                    <CountryPhoneInput id="phone_no" name="phone_no" defaultValue={profile?.phone_no || ''} countryName={profile?.country?.name} />
                                </div>
                                <div className="row">
                                    <div className="col-md-6">
                                        <div className="mb-3">
                                            <label htmlFor="name" className="form-label"><strong>Name:</strong></label>
                                            <input type="text" className="form-control" id="name" name="name" defaultValue={profile?.name || ''} required />
                                        </div>
                                        <div className="mb-3">
                                            <label htmlFor="email" className="form-label"><strong>Email:</strong></label>
                                            <input type="email" className="form-control" id="email" name="email" defaultValue={profile?.email || ''} readOnly />
                                            <div className="form-text">Email changes need verification. Contact support to update the address you sign in with.</div>
                                        </div>
                                        <div className="mb-3">
                                            <label htmlFor="gender" className="form-label"><strong>Gender:</strong></label>
                                            <select className="form-select" id="gender" name="gender" defaultValue={profile?.gender || 'Male'}>
                                                <option value="Male">Male</option>
                                                <option value="Female">Female</option>
                                                <option value="Other">Other</option>
                                            </select>
                                        </div>
                                    </div>
                                    <div className="col-md-6">
                                        <div className="mb-3">
                                            <label htmlFor="country" className="form-label"><strong>Country:</strong></label>
                                            <select
                                                className="form-select"
                                                id="country"
                                                name="country"
                                                value={geoCountry}
                                                onChange={(e) => void changeCountry(e.target.value)}
                                            >
                                                <option value="">{geoLoading && countries.length === 0 ? 'Loading countries…' : 'Select Country'}</option>
                                                {keepCurrent(countries, geoCountry).map((c) => (
                                                    <option key={c} value={c}>{c}</option>
                                                ))}
                                            </select>
                                        </div>
                                        <div className="mb-3">
                                            <label htmlFor="state" className="form-label"><strong>State:</strong></label>
                                            <select
                                                className="form-select"
                                                id="state"
                                                name="state"
                                                value={geoState}
                                                onChange={(e) => void changeState(e.target.value)}
                                                disabled={!geoCountry || geoLoading}
                                            >
                                                <option value="">{geoLoading ? 'Loading…' : 'Select State'}</option>
                                                {keepCurrent(states, geoState).map((v) => (
                                                    <option key={v} value={v}>{v}</option>
                                                ))}
                                            </select>
                                        </div>
                                        <div className="mb-3">
                                            <label htmlFor="city" className="form-label"><strong>City:</strong></label>
                                            <select
                                                className="form-select"
                                                id="city"
                                                name="city"
                                                value={geoCity}
                                                onChange={(e) => setGeoCity(e.target.value)}
                                                disabled={!geoState || geoLoading}
                                            >
                                                <option value="">{geoLoading ? 'Loading…' : 'Select City'}</option>
                                                {keepCurrent(cities, geoCity).map((v) => (
                                                    <option key={v} value={v}>{v}</option>
                                                ))}
                                            </select>
                                        </div>
                                        {geoError && <p className="text-danger mb-2" style={{ fontSize: 12 }}>{geoError}</p>}
                                    </div>
                                </div>
                                <div className="row">
                                    <div className="col-md-6">
                                        <div className="mb-3">
                                            <label htmlFor="address" className="form-label"><strong>Address:</strong></label>
                                            <input type="text" className="form-control" id="address" name="address" defaultValue={profile?.address || ''} />
                                        </div>
                                        <div className="mb-3">
                                            <label htmlFor="pincode" className="form-label"><strong>Pincode:</strong></label>
                                            <input type="text" className="form-control" id="pincode" name="pincode" defaultValue={profile?.pincode || ''} />
                                        </div>
                                    </div>
                                    <div className="col-md-6">
                                        <div className="mb-3">
                                            <label htmlFor="created_at" className="form-label"><strong>Created At:</strong></label>
                                            <input
                                                type="text"
                                                className="form-control"
                                                id="created_at"
                                                disabled
                                                value={formatDateTime(profile?.created_at)}
                                            />
                                        </div>
                                    </div>
                                </div>
                                <div className="text-center mt-3">
                                    <button type="submit" className="btn btn-primary" disabled={saving}>
                                        {saving ? 'Saving…' : 'Save Changes'}
                                    </button>
                                </div>
                            </form>
                        </div>
                    </div>
                </>
            )}
        </div>
    );
}
