'use client';

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import {
    AlertCircle,
    AlertTriangle,
    Building2,
    CalendarClock,
    CheckCircle2,
    ChevronLeft,
    ChevronRight,
    ChevronsLeft,
    ChevronsRight,
    ExternalLink,
    Globe,
    GraduationCap,
    Layers,
    Loader2,
    Play,
    Plus,
    RefreshCw,
    Search,
    Square,
    SquareCheck,
    StopCircle,
    Trash2,
    X,
} from 'lucide-react';
import { useAuth } from '@/contexts/AuthContext';
import { API_URL } from '@/lib/config';

const API = `${API_URL}/api/admin/scrapers/colleges`;
const PAGE_SIZE = 50;

function getErrorMessage(error: unknown, fallback: string): string {
    return error instanceof Error && error.message ? error.message : fallback;
}

interface CollegeRecord {
    id: string;
    college_slug: string;
    name: string;
    country: string;
    sources: string[];
    target_year: number;
    rank?: string;
    is_qs_ranked?: boolean;
    website?: string;
    active_scraping: boolean;
    status: string;
    completed_sections: number;
    total_sections: number;
}

interface ListResponse {
    total: number;
    page: number;
    limit: number;
    total_pages: number;
    target_year: number;
    /** Present only when the API could compute per-source totals; absent means "unknown", never "zero". */
    counts?: {
        all: number;
        qs: number;
        excel: number;
    };
    countries: string[];
    /** False when the API failed to build the country list, so it must not be presented as complete. */
    countries_complete?: boolean;
    /** Human-readable notices about partially-failed API queries (e.g. country list unavailable). */
    warnings?: string[];
    colleges: CollegeRecord[];
}

interface SectionStatus {
    section: string;
    status: string;
    records_count: number;
    completed_at?: string;
    minio_key?: string;
    error?: string;
}

interface StatusDetails {
    canonical_slug: string;
    overall_status: string;
    completed_sections: number;
    total_sections: number;
    sections?: Record<string, SectionStatus>;
}

interface ScheduleItem {
    id: string;
    selected_slugs?: string[];
    selected_countries?: string[];
    scope: string;
    target_year: number;
    start_date: string;
    start_time: string;
    timezone: string;
    status: string;
    processed_count?: number;
    total_count?: number;
    created_at: string;
    created_by?: string;
}

export default function CollegesAdminDashboard() {
    const { token } = useAuth();
    const [page, setPage] = useState(1);
    const [searchInput, setSearchInput] = useState('');
    const [search, setSearch] = useState('');
    const [country, setCountry] = useState('all');
    const [source, setSource] = useState('all');
    const [statusFilter, setStatusFilter] = useState('all');

    const [loading, setLoading] = useState(true);
    // R02: the target academic year is owned by the API. This holds only an EXPLICIT user
    // override; while it is null the request omits target_year and the year the server resolved
    // (echoed as target_year) is adopted instead of a silent client-side hardcode.
    const [targetYearOverride, setTargetYearOverride] = useState<number | null>(null);
    const [data, setData] = useState<ListResponse>({
        total: 0,
        page: 1,
        limit: PAGE_SIZE,
        total_pages: 1,
        target_year: 0,
        countries: [],
        colleges: [],
    });

    // Authoritative target year for display and for scraper actions: the value the API reports.
    const targetYear = data.target_year > 0 ? data.target_year : targetYearOverride;

    const [actionLoading, setActionLoading] = useState<Record<string, boolean>>({});
    const [bulkActionLoading, setBulkActionLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [successMessage, setSuccessMessage] = useState<string | null>(null);

    // Multi-select bulk state
    const [selectedSlugs, setSelectedSlugs] = useState<Set<string>>(new Set());

    // Modal states
    const [isAddModalOpen, setIsAddModalOpen] = useState(false);
    const [newCollegeName, setNewCollegeName] = useState('');
    const [newCollegeCountry, setNewCollegeCountry] = useState('');
    const [newCollegeWebsite, setNewCollegeWebsite] = useState('');
    const [addError, setAddError] = useState<string | null>(null);
    const [adding, setAdding] = useState(false);

    const [deleteTarget, setDeleteTarget] = useState<CollegeRecord | null>(null);
    const [deleting, setDeleting] = useState(false);

    const [viewStatusTarget, setViewStatusTarget] = useState<CollegeRecord | null>(null);
    const [statusDetails, setStatusDetails] = useState<StatusDetails | null>(null);
    const [loadingStatus, setLoadingStatus] = useState(false);

    // Schedule modal states
    const [isScheduleModalOpen, setIsScheduleModalOpen] = useState(false);
    const [scheduleStartDate, setScheduleStartDate] = useState('');
    const [scheduleStartTime, setScheduleStartTime] = useState('02:00');
    const [scheduleTimezone, setScheduleTimezone] = useState('Asia/Kolkata');
    const [scheduling, setScheduling] = useState(false);

    // Active schedules drawer/modal states
    const [isSchedulesDrawerOpen, setIsSchedulesDrawerOpen] = useState(false);
    const [schedulesList, setSchedulesList] = useState<ScheduleItem[]>([]);
    const [loadingSchedules, setLoadingSchedules] = useState(false);

    const pollingRef = useRef<NodeJS.Timeout | null>(null);
    const requestIdRef = useRef<number>(0);
    const abortControllerRef = useRef<AbortController | null>(null);
    const inFlightRef = useRef<boolean>(false);

    // Helper for Auth headers
    const getAuthHeaders = useCallback(() => {
        const activeToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
        const headers: Record<string, string> = {
            'Content-Type': 'application/json',
        };
        if (activeToken) {
            headers['Authorization'] = `Bearer ${activeToken}`;
        }
        return headers;
    }, [token]);

    // Debounce search input
    useEffect(() => {
        const handler = setTimeout(() => {
            setSearch(searchInput.trim());
            setPage(1);
        }, 350);
        return () => clearTimeout(handler);
    }, [searchInput]);

    const fetchColleges = useCallback(async (isBackground = false) => {
        // Prevent overlapping background polls if a fetch is already in flight (R19)
        if (isBackground && inFlightRef.current) {
            return;
        }

        // Abort previous in-flight user-initiated request
        if (!isBackground && abortControllerRef.current) {
            abortControllerRef.current.abort();
        }

        const controller = new AbortController();
        if (!isBackground) {
            abortControllerRef.current = controller;
            setLoading(true);
        }

        const currentRequestId = ++requestIdRef.current;
        inFlightRef.current = true;
        if (!isBackground) setError(null);

        try {
            const params = new URLSearchParams({
                page: String(page),
                limit: String(PAGE_SIZE),
            });
            // Only send an explicit override; otherwise the API resolves and returns the target year.
            if (targetYearOverride !== null) params.set('target_year', String(targetYearOverride));
            if (search.trim()) params.set('search', search.trim());
            if (country !== 'all') params.set('country', country);
            if (source !== 'all') params.set('source', source);

            const res = await fetch(`${API}?${params.toString()}`, {
                headers: getAuthHeaders(),
                signal: controller.signal,
            });
            if (!res.ok) {
                throw new Error(`HTTP ${res.status}: ${res.statusText}`);
            }
            const json: ListResponse = await res.json();
            // Monotonic sequence verification: only update state if this is the newest response (R19)
            if (currentRequestId === requestIdRef.current) {
                // Ensure default fallbacks for status and section numbers (R01)
                if (json.colleges) {
                    json.colleges = json.colleges.map((c) => {
                        const normStatus = (c.status || (c as unknown as { last_scrape_status?: string }).last_scrape_status || 'NOT_STARTED').toUpperCase();
                        return {
                            ...c,
                            status: normStatus,
                            active_scraping: c.active_scraping ?? (normStatus === 'RUNNING' || normStatus === 'IN_PROGRESS'),
                            completed_sections: c.completed_sections ?? (normStatus === 'COMPLETED' ? 17 : 0),
                            total_sections: c.total_sections || 17,
                        };
                    });
                }
                setData(json);
            }
        } catch (err: unknown) {
            if (err instanceof DOMException && err.name === 'AbortError') {
                return; // Discard aborted request
            }
            if (!isBackground && currentRequestId === requestIdRef.current) {
                setError(getErrorMessage(err, 'Failed to fetch colleges'));
            }
        } finally {
            inFlightRef.current = false;
            if (!isBackground && currentRequestId === requestIdRef.current) {
                setLoading(false);
            }
        }
    }, [page, search, country, source, targetYearOverride, getAuthHeaders]);

    useEffect(() => {
        fetchColleges();
        return () => {
            if (abortControllerRef.current) {
                abortControllerRef.current.abort();
            }
        };
    }, [fetchColleges]);

    // Auto-poll when any college on the current page is actively running
    useEffect(() => {
        const hasRunning = data.colleges.some((c) => c.active_scraping || c.status === 'RUNNING');
        if (hasRunning) {
            pollingRef.current = setInterval(() => {
                fetchColleges(true);
            }, 4000);
        } else if (pollingRef.current) {
            clearInterval(pollingRef.current);
            pollingRef.current = null;
        }
        return () => {
            if (pollingRef.current) {
                clearInterval(pollingRef.current);
                pollingRef.current = null;
            }
        };
    }, [data.colleges, fetchColleges]);

    // Single College Scraper Run (forceImmediate = true for Rerun from scratch, false for Resume with cache)
    const handleRunScraper = async (college: CollegeRecord, forceImmediate = true) => {
        const actionKey = forceImmediate ? college.college_slug : `${college.college_slug}_resume`;
        setActionLoading((prev) => ({ ...prev, [actionKey]: true }));
        setSuccessMessage(null);
        setError(null);
        try {
            const res = await fetch(`${API}/run`, {
                method: 'POST',
                headers: getAuthHeaders(),
                body: JSON.stringify({
                    college_name: college.name,
                    country: college.country,
                    college_slug: college.college_slug,
                    target_year: targetYear ?? undefined,
                    immediate: forceImmediate,
                }),
            });
            const result = await res.json();
            if (!res.ok) {
                throw new Error(result.error || 'Failed to start scraping pipeline');
            }
            setSuccessMessage(`${forceImmediate ? 'Rerun from scratch' : 'Resumed scraping with cache'} for ${college.name} (Target Year: ${targetYear ?? 'server default'})`);
            setData((prev) => ({
                ...prev,
                colleges: prev.colleges.map((c) =>
                    c.college_slug === college.college_slug
                        ? { ...c, active_scraping: true, status: 'RUNNING' }
                        : c
                ),
            }));
        } catch (err: unknown) {
            setError(getErrorMessage(err, 'Error triggering scraper'));
        } finally {
            setActionLoading((prev) => ({ ...prev, [actionKey]: false }));
        }
    };

    // Single College Scraper Stop
    const handleStopScraper = async (college: CollegeRecord) => {
        setActionLoading((prev) => ({ ...prev, [college.college_slug]: true }));
        setSuccessMessage(null);
        setError(null);
        try {
            const res = await fetch(`${API}/stop`, {
                method: 'POST',
                headers: getAuthHeaders(),
                body: JSON.stringify({
                    slugs: [college.college_slug],
                }),
            });
            const result = await res.json();
            if (!res.ok) {
                throw new Error(result.error || 'Failed to stop scraper');
            }
            setSuccessMessage(`Stop signal dispatched for ${college.name}`);
            setData((prev) => ({
                ...prev,
                colleges: prev.colleges.map((c) =>
                    c.college_slug === college.college_slug
                        ? { ...c, active_scraping: false, status: 'STOPPED' }
                        : c
                ),
            }));
        } catch (err: unknown) {
            setError(getErrorMessage(err, 'Error stopping scraper'));
        } finally {
            setActionLoading((prev) => ({ ...prev, [college.college_slug]: false }));
        }
    };

    // Bulk Scraper Run (forceImmediate = true for fresh from scratch, false for resume with cache)
    const handleBulkRun = async (onlyUncompleted = false, forceImmediate = true) => {
        if (selectedSlugs.size === 0) return;
        let targetSlugs = Array.from(selectedSlugs);

        if (onlyUncompleted) {
            targetSlugs = data.colleges
                .filter((c) => selectedSlugs.has(c.college_slug) && c.status !== 'COMPLETED' && c.status !== 'SUCCESS')
                .map((c) => c.college_slug);
            if (targetSlugs.length === 0) {
                setSuccessMessage(`All selected colleges are already completed for ${targetYear ?? 'the target year'}!`);
                return;
            }
        }

        setBulkActionLoading(true);
        setSuccessMessage(null);
        setError(null);
        try {
            const res = await fetch(`${API}/bulk-run`, {
                method: 'POST',
                headers: getAuthHeaders(),
                body: JSON.stringify({
                    slugs: targetSlugs,
                    target_year: targetYear ?? undefined,
                    only_not_completed: onlyUncompleted,
                    immediate: forceImmediate,
                }),
            });
            const result = await res.json();
            if (!res.ok) {
                throw new Error(result.error || 'Failed to trigger bulk scraper run');
            }
            setSuccessMessage(`Triggered scraper pipeline for ${targetSlugs.length} institutions (${forceImmediate ? 'Rerun from scratch' : 'Resume with cache'})`);
            setSelectedSlugs(new Set());
            fetchColleges(true);
        } catch (err: unknown) {
            setError(getErrorMessage(err, 'Error in bulk run'));
        } finally {
            setBulkActionLoading(false);
        }
    };

    // Bulk Scraper Stop
    const handleBulkStop = async () => {
        if (selectedSlugs.size === 0) return;
        setBulkActionLoading(true);
        setSuccessMessage(null);
        setError(null);
        try {
            const res = await fetch(`${API}/stop`, {
                method: 'POST',
                headers: getAuthHeaders(),
                body: JSON.stringify({
                    slugs: Array.from(selectedSlugs),
                }),
            });
            const result = await res.json();
            if (!res.ok) {
                throw new Error(result.error || 'Failed to stop selected scrapers');
            }
            setSuccessMessage(`Dispatched stop signal for ${selectedSlugs.size} institutions`);
            setSelectedSlugs(new Set());
            fetchColleges(true);
        } catch (err: unknown) {
            setError(getErrorMessage(err, 'Error stopping scrapers'));
        } finally {
            setBulkActionLoading(false);
        }
    };

    // Emergency Stop All Active Scrapers
    const handleStopAllScrapers = async () => {
        if (!confirm("Are you sure you want to stop ALL active background scrapers?")) return;
        try {
            setLoading(true);
            const res = await fetch(`${API}/stop`, {
                method: 'POST',
                headers: getAuthHeaders(),
                body: JSON.stringify({ stop_all_active: true }),
            });
            const result = await res.json();
            if (!res.ok) {
                throw new Error(result.error || 'Failed to stop scrapers');
            }
            setSuccessMessage(`Emergency stop signal dispatched: ${result.stopped_count || 0} active scraper jobs cancelled.`);
            fetchColleges(true);
            fetchSchedules();
        } catch (err: unknown) {
            setError(getErrorMessage(err, 'Error stopping scrapers'));
        } finally {
            setLoading(false);
        }
    };

    // Create Schedule
    const handleCreateSchedule = async (e: React.FormEvent) => {
        e.preventDefault();
        if (!scheduleStartDate) {
            setError('Please select a valid start date for the schedule.');
            return;
        }
        setScheduling(true);
        setError(null);
        try {
            const res = await fetch(`${API}/schedules`, {
                method: 'POST',
                headers: getAuthHeaders(),
                body: JSON.stringify({
                    scope: selectedSlugs.size > 0 || country !== 'all' ? 'selected' : 'all',
                    selected_slugs: Array.from(selectedSlugs),
                    selected_countries: country !== 'all' ? [country] : [],
                    target_year: targetYear ?? undefined,
                    start_date: scheduleStartDate,
                    start_time: scheduleStartTime,
                    timezone: scheduleTimezone,
                }),
            });
            const result = await res.json();
            if (!res.ok) {
                throw new Error(result.error || 'Failed to schedule scraper run');
            }
            setSuccessMessage(`Successfully scheduled run for ${selectedSlugs.size || 'all'} colleges on ${scheduleStartDate} at ${scheduleStartTime} (${scheduleTimezone})`);
            setIsScheduleModalOpen(false);
            setSelectedSlugs(new Set());
            fetchSchedules();
        } catch (err: unknown) {
            setError(getErrorMessage(err, 'Error creating schedule'));
        } finally {
            setScheduling(false);
        }
    };

    // Fetch Schedules List
    const fetchSchedules = useCallback(async () => {
        setLoadingSchedules(true);
        try {
            const res = await fetch(`${API}/schedules`, {
                headers: getAuthHeaders(),
            });
            if (res.ok) {
                const json = await res.json();
                setSchedulesList(json.schedules || []);
            }
        } catch (err) {
            console.error('Failed to load schedules', err);
        } finally {
            setLoadingSchedules(false);
        }
    }, [getAuthHeaders]);

    useEffect(() => {
        if (!isSchedulesDrawerOpen) return;
        fetchSchedules();
        const interval = setInterval(fetchSchedules, 5000);
        return () => clearInterval(interval);
    }, [isSchedulesDrawerOpen, fetchSchedules]);

    // Delete a scheduled job without interrupting unrelated active runs.
    const handleDeleteSchedule = async (id: string) => {
        try {
            const res = await fetch(`${API}/schedules/${id}`, {
                method: 'DELETE',
                headers: getAuthHeaders(),
            });
            if (res.ok) {
                setSchedulesList((prev) => prev.filter((s) => s.id !== id));
                setSuccessMessage('Scheduled job deleted.');
            }
        } catch (err) {
            console.error('Failed to delete schedule', err);
        }
    };

    // Handle Add College
    const handleAddCollege = async (e: React.FormEvent) => {
        e.preventDefault();
        if (!newCollegeName.trim()) {
            setAddError('College name is required');
            return;
        }
        setAdding(true);
        setAddError(null);
        try {
            const res = await fetch(API, {
                method: 'POST',
                headers: getAuthHeaders(),
                body: JSON.stringify({
                    name: newCollegeName.trim(),
                    country: newCollegeCountry.trim() || 'Global',
                    website: newCollegeWebsite.trim(),
                    target_year: targetYear ?? undefined,
                }),
            });
            const result = await res.json();
            if (!res.ok) {
                throw new Error(result.error || 'Failed to add college');
            }
            setSuccessMessage(`Successfully registered ${newCollegeName.trim()}`);
            setIsAddModalOpen(false);
            setNewCollegeName('');
            setNewCollegeCountry('');
            setNewCollegeWebsite('');
            fetchColleges();
        } catch (err: unknown) {
            setAddError(getErrorMessage(err, 'Error adding college'));
        } finally {
            setAdding(false);
        }
    };

    // Handle Delete College
    const handleDeleteCollege = async () => {
        if (!deleteTarget) return;
        setDeleting(true);
        setError(null);
        try {
            const res = await fetch(`${API}/${deleteTarget.college_slug}`, {
                method: 'DELETE',
                headers: getAuthHeaders(),
            });
            const result = await res.json();
            if (!res.ok) {
                throw new Error(result.error || 'Failed to delete college');
            }
            setSuccessMessage(`Successfully removed ${deleteTarget.name} from registry`);
            setDeleteTarget(null);
            fetchColleges();
        } catch (err: unknown) {
            setError(getErrorMessage(err, 'Error deleting college'));
        } finally {
            setDeleting(false);
        }
    };

    // Handle Inspect Status
    const handleInspectStatus = async (college: CollegeRecord) => {
        setViewStatusTarget(college);
        setLoadingStatus(true);
        setStatusDetails(null);
        try {
            const statusParams = new URLSearchParams({
                slug: college.college_slug,
                name: college.name,
                country: college.country,
            });
            if (targetYear !== null) statusParams.set('target_year', String(targetYear));
            const res = await fetch(`${API}/status?${statusParams.toString()}`, {
                headers: getAuthHeaders(),
            });
            if (res.ok) {
                const json = await res.json();
                if (json.status) {
                    setStatusDetails(json.status);
                }
            }
        } catch (err) {
            console.error('Failed to load status details', err);
        } finally {
            setLoadingStatus(false);
        }
    };

    // Partial-data notices: a failed API query must be surfaced, never rendered as an empty truth (R20).
    const dataNotices = useMemo(() => {
        const notices = [...(data.warnings ?? [])];
        if (data.countries_complete === false && !notices.some((n) => /countr/i.test(n))) {
            notices.push('The country filter list could not be loaded, so it may be incomplete.');
        }
        return notices;
    }, [data.warnings, data.countries_complete]);

    const countryListIncomplete = data.countries_complete === false;

    // Candidate years for the explicit target-year picker (R02).
    const targetYearOptions = useMemo(() => {
        const base = new Date().getFullYear();
        const years = [base, base + 1, base + 2, base + 3];
        if (targetYear && !years.includes(targetYear)) years.push(targetYear);
        return years.sort((a, b) => a - b);
    }, [targetYear]);

    // Filter displayed colleges by status client-side if requested
    const filteredColleges = useMemo(() => {
        if (statusFilter === 'all') return data.colleges;
        if (statusFilter === 'running') {
            return data.colleges.filter((c) => c.active_scraping || c.status === 'RUNNING');
        }
        if (statusFilter === 'completed') {
            return data.colleges.filter((c) => c.status === 'COMPLETED' || c.status === 'SUCCESS');
        }
        if (statusFilter === 'not_started') {
            return data.colleges.filter((c) => c.status === 'NOT_STARTED' && !c.active_scraping);
        }
        if (statusFilter === 'failed') {
            return data.colleges.filter((c) => c.status === 'FAILED');
        }
        if (statusFilter === 'stopped') {
            return data.colleges.filter((c) => c.status === 'STOPPED');
        }
        return data.colleges;
    }, [data.colleges, statusFilter]);

    // Checkbox helper functions
    const isAllPageSelected = useMemo(() => {
        if (filteredColleges.length === 0) return false;
        return filteredColleges.every((c) => selectedSlugs.has(c.college_slug));
    }, [filteredColleges, selectedSlugs]);

    const toggleSelectAllPage = () => {
        const next = new Set(selectedSlugs);
        if (isAllPageSelected) {
            filteredColleges.forEach((c) => next.delete(c.college_slug));
        } else {
            filteredColleges.forEach((c) => next.add(c.college_slug));
        }
        setSelectedSlugs(next);
    };

    const toggleSelectRow = (slug: string) => {
        const next = new Set(selectedSlugs);
        if (next.has(slug)) {
            next.delete(slug);
        } else {
            next.add(slug);
        }
        setSelectedSlugs(next);
    };

    return (
        <div className="min-h-screen bg-slate-50 p-4 sm:p-6 lg:p-8">
            <div className="mx-auto max-w-7xl space-y-6">
                {/* Scrapers Sub-Navigation Tabs */}
                <div className="border-b border-slate-200">
                    <nav className="-mb-px flex space-x-6">
                        <Link
                            href="/admin/scrapers/colleges"
                            className="inline-flex items-center gap-2 border-b-2 border-blue-600 px-1 pb-3 text-sm font-bold text-blue-600"
                        >
                            <GraduationCap className="h-4 w-4" />
                            Colleges Registry
                        </Link>
                        <Link
                            href="/admin/scrapers/qs/ranking"
                            className="inline-flex items-center gap-2 border-b-2 border-transparent px-1 pb-3 text-sm font-medium text-slate-500 hover:border-slate-300 hover:text-slate-700"
                        >
                            <Layers className="h-4 w-4" />
                            QS Ranking
                        </Link>
                        <Link
                            href="/admin/scrapers/qs/directory"
                            className="inline-flex items-center gap-2 border-b-2 border-transparent px-1 pb-3 text-sm font-medium text-slate-500 hover:border-slate-300 hover:text-slate-700"
                        >
                            <Building2 className="h-4 w-4" />
                            QS Directory
                        </Link>
                        <Link
                            href="/admin/scrapers/other-portals/shiksha"
                            className="inline-flex items-center gap-2 border-b-2 border-transparent px-1 pb-3 text-sm font-medium text-slate-500 hover:border-slate-300 hover:text-slate-700"
                        >
                            <Globe className="h-4 w-4" />
                            Shiksha Portal
                        </Link>
                        <button
                            type="button"
                            onClick={() => {
                                setIsSchedulesDrawerOpen(true);
                                fetchSchedules();
                            }}
                            className="inline-flex items-center gap-2 border-b-2 border-transparent px-1 pb-3 text-sm font-medium text-slate-500 hover:border-slate-300 hover:text-slate-700"
                        >
                            <CalendarClock className="h-4 w-4" />
                            Schedules & Jobs
                        </button>
                    </nav>
                </div>

                {/* Page Header */}
                <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
                    <div>
                        <div className="flex items-center gap-3">
                            <div className="rounded-xl bg-blue-600 p-2.5 text-white shadow-sm">
                                <GraduationCap className="h-6 w-6" />
                            </div>
                            <div>
                                <h1 className="text-2xl font-bold tracking-tight text-slate-900">
                                    Colleges Registry & 11-Session Scraper
                                </h1>
                                <p className="text-sm text-slate-500">
                                    Catalog of <strong>{data.total.toLocaleString()}</strong> colleges (QS & Excel). Target Academic Year: <span className="font-semibold text-blue-600">{targetYear ?? '—'}</span>.
                                </p>
                            </div>
                        </div>
                    </div>
                    <div className="flex flex-wrap items-center gap-2.5">
                        <button
                            onClick={handleStopAllScrapers}
                            className="inline-flex items-center gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3.5 py-2 text-sm font-semibold text-rose-700 shadow-sm transition hover:bg-rose-100 hover:text-rose-900 focus:outline-none focus:ring-2 focus:ring-rose-500 focus:ring-offset-2"
                            title="Emergency Stop All Running Scrapers"
                        >
                            <StopCircle className="h-4 w-4 text-rose-600" />
                            Stop All Running
                        </button>
                        <button
                            onClick={() => fetchColleges()}
                            disabled={loading}
                            className="inline-flex items-center gap-2 rounded-lg border border-slate-200 bg-white px-3.5 py-2 text-sm font-medium text-slate-700 shadow-sm transition hover:bg-slate-50 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:ring-offset-2 disabled:opacity-50"
                        >
                            <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
                            Refresh
                        </button>
                        <button
                            onClick={() => setIsAddModalOpen(true)}
                            className="inline-flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white shadow-sm transition hover:bg-blue-700 focus:outline-none focus:ring-2 focus:ring-blue-500 focus:ring-offset-2"
                        >
                            <Plus className="h-4 w-4" />
                            Add College
                        </button>
                    </div>
                </div>

                {/* Alerts */}
                {successMessage && (
                    <div className="flex items-center justify-between rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-emerald-800">
                        <div className="flex items-center gap-2 text-sm font-medium">
                            <CheckCircle2 className="h-5 w-5 text-emerald-600" />
                            {successMessage}
                        </div>
                        <button onClick={() => setSuccessMessage(null)} className="text-emerald-600 hover:text-emerald-900">
                            <X className="h-4 w-4" />
                        </button>
                    </div>
                )}
                {error && (
                    <div className="flex items-center justify-between rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-rose-800">
                        <div className="flex items-center gap-2 text-sm font-medium">
                            <AlertCircle className="h-5 w-5 text-rose-600" />
                            {error}
                        </div>
                        <button onClick={() => setError(null)} className="text-rose-600 hover:text-rose-900">
                            <X className="h-4 w-4" />
                        </button>
                    </div>
                )}

                {/* Partial-data notices (R20): a failed API query is shown, never rendered as an empty truth */}
                {dataNotices.length > 0 && (
                    <div className="flex items-start justify-between gap-3 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-amber-900">
                        <div className="flex items-start gap-2 text-sm font-medium">
                            <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-amber-600" />
                            <div>
                                <p>Some of the data below may be incomplete.</p>
                                <ul className="mt-1 list-disc space-y-0.5 pl-5 text-xs font-normal">
                                    {dataNotices.map((notice) => (
                                        <li key={notice}>{notice}</li>
                                    ))}
                                </ul>
                            </div>
                        </div>
                    </div>
                )}

                {/* Source Selection Segmented Tabs */}
                <div className="flex flex-wrap items-center gap-3">
                    <button
                        type="button"
                        onClick={() => {
                            setSource('all');
                            setPage(1);
                        }}
                        className={`inline-flex items-center gap-2 rounded-xl px-4 py-2.5 text-sm font-semibold transition shadow-sm ${
                            source === 'all'
                                ? 'bg-blue-600 text-white shadow-blue-500/20 ring-2 ring-blue-600 ring-offset-2'
                                : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50'
                        }`}
                    >
                        <Layers className="h-4 w-4" />
                        <span>All Colleges</span>
                        {/* Real API count only; hidden when the API could not compute it (R01/R20) */}
                        {typeof data.counts?.all === 'number' && (
                            <span className={`rounded-full px-2 py-0.5 text-xs font-bold ${
                                source === 'all' ? 'bg-blue-500 text-white' : 'bg-slate-100 text-slate-600'
                            }`}>
                                {data.counts.all.toLocaleString()}
                            </span>
                        )}
                    </button>

                    <button
                        type="button"
                        onClick={() => {
                            setSource('qs');
                            setPage(1);
                        }}
                        className={`inline-flex items-center gap-2 rounded-xl px-4 py-2.5 text-sm font-semibold transition shadow-sm ${
                            source === 'qs'
                                ? 'bg-teal-700 text-white shadow-teal-700/20 ring-2 ring-teal-700 ring-offset-2'
                                : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50'
                        }`}
                    >
                        <GraduationCap className="h-4 w-4" />
                        <span>QS Universities</span>
                        {typeof data.counts?.qs === 'number' && (
                            <span className={`rounded-full px-2 py-0.5 text-xs font-bold ${
                                source === 'qs' ? 'bg-teal-600 text-white' : 'bg-slate-100 text-slate-600'
                            }`}>
                                {data.counts.qs.toLocaleString()}
                            </span>
                        )}
                    </button>

                    <button
                        type="button"
                        onClick={() => {
                            setSource('excel');
                            setPage(1);
                        }}
                        className={`inline-flex items-center gap-2 rounded-xl px-4 py-2.5 text-sm font-semibold transition shadow-sm ${
                            source === 'excel'
                                ? 'bg-emerald-600 text-white shadow-emerald-500/20 ring-2 ring-emerald-600 ring-offset-2'
                                : 'bg-white text-slate-700 border border-slate-200 hover:bg-slate-50'
                        }`}
                    >
                        <Building2 className="h-4 w-4" />
                        <span>Our Colleges (Excel List)</span>
                        {typeof data.counts?.excel === 'number' && (
                            <span className={`rounded-full px-2 py-0.5 text-xs font-bold ${
                                source === 'excel' ? 'bg-emerald-500 text-white' : 'bg-slate-100 text-slate-600'
                            }`}>
                                {data.counts.excel.toLocaleString()}
                            </span>
                        )}
                    </button>
                </div>

                {/* Bulk Action Floating Bar */}
                {selectedSlugs.size > 0 && (
                    <div className="sticky top-4 z-40 flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-blue-200 bg-blue-900/90 p-4 text-white shadow-xl backdrop-blur-md">
                        <div className="flex items-center gap-3">
                            <span className="flex h-8 w-8 items-center justify-center rounded-full bg-blue-500 text-sm font-bold">
                                {selectedSlugs.size}
                            </span>
                            <span className="text-sm font-semibold">Institutions Selected</span>
                        </div>
                        <div className="flex flex-wrap items-center gap-2">
                            <button
                                onClick={() => handleBulkRun(false, true)}
                                disabled={bulkActionLoading}
                                title="Rerun all selected colleges from scratch with fresh extraction"
                                className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-emerald-600 disabled:opacity-50"
                            >
                                {bulkActionLoading ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Play className="h-3.5 w-3.5 fill-current" />}
                                Rerun Selected ({selectedSlugs.size})
                            </button>
                            <button
                                onClick={() => handleBulkRun(false, false)}
                                disabled={bulkActionLoading}
                                title="Run selected colleges with cached links/pages (resuming remaining stages)"
                                className="inline-flex items-center gap-1.5 rounded-lg bg-teal-600 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-teal-700 disabled:opacity-50"
                            >
                                <Play className="h-3.5 w-3.5" />
                                Run (Use Cache)
                            </button>
                            <button
                                onClick={() => handleBulkRun(true, false)}
                                disabled={bulkActionLoading}
                                className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-blue-700 disabled:opacity-50"
                            >
                                <Play className="h-3.5 w-3.5" />
                                Run Uncompleted Only
                            </button>
                            <button
                                onClick={() => {
                                    setScheduleStartDate(new Date(Date.now() + 86400000).toISOString().split('T')[0]);
                                    setIsScheduleModalOpen(true);
                                }}
                                disabled={bulkActionLoading}
                                className="inline-flex items-center gap-1.5 rounded-lg bg-amber-500 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-amber-600 disabled:opacity-50"
                            >
                                <CalendarClock className="h-3.5 w-3.5" />
                                Schedule Selected
                            </button>
                            <button
                                onClick={handleBulkStop}
                                disabled={bulkActionLoading}
                                className="inline-flex items-center gap-1.5 rounded-lg bg-rose-600 px-3.5 py-1.5 text-xs font-bold text-white shadow-sm hover:bg-rose-700 disabled:opacity-50"
                            >
                                <StopCircle className="h-3.5 w-3.5" />
                                Stop Selected
                            </button>
                            <button
                                onClick={() => setSelectedSlugs(new Set())}
                                className="rounded-lg p-1.5 text-blue-200 hover:bg-blue-800 hover:text-white"
                                title="Deselect All"
                            >
                                <X className="h-5 w-5" />
                            </button>
                        </div>
                    </div>
                )}

                {/* Search & Filter Controls */}
                <div className="rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
                    <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
                        {/* Search Input */}
                        <div className="relative">
                            <Search className="absolute left-3 top-2.5 h-4 w-4 text-slate-400" />
                            <input
                                type="text"
                                value={searchInput}
                                onChange={(e) => setSearchInput(e.target.value)}
                                placeholder="Search by college name or slug..."
                                className="w-full rounded-lg border border-slate-200 py-2 pl-9 pr-4 text-sm text-slate-900 placeholder-slate-400 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
                            />
                        </div>

                        {/* Country Filter */}
                        <div>
                            <select
                                value={country}
                                onChange={(e) => {
                                    setCountry(e.target.value);
                                    setPage(1);
                                }}
                                className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-700 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
                            >
                                <option value="all">
                                    All Countries ({data.countries.length}{countryListIncomplete ? '+' : ''})
                                </option>
                                {data.countries.map((c) => (
                                    <option key={c} value={c}>
                                        {c}
                                    </option>
                                ))}
                            </select>
                        </div>

                        {/* Status Filter */}
                        <div>
                            <select
                                value={statusFilter}
                                onChange={(e) => setStatusFilter(e.target.value)}
                                className="w-full rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-700 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
                            >
                                <option value="all">All Scraper Statuses</option>
                                <option value="running">Currently Running</option>
                                <option value="completed">Completed in MinIO</option>
                                <option value="not_started">Not Started</option>
                                <option value="failed">Failed</option>
                                <option value="stopped">Stopped</option>
                            </select>
                        </div>

                        {/* Target Year Selection (R02): the default comes from the API response; choosing a year here is an explicit override */}
                        <div className="flex flex-col justify-center gap-1 rounded-lg bg-slate-50 px-3.5 py-2 text-xs font-medium text-slate-600">
                            <div className="flex items-center justify-between gap-2">
                                <label htmlFor="target-year-select" className="whitespace-nowrap">Target Intake:</label>
                                <select
                                    id="target-year-select"
                                    value={targetYearOverride ?? ''}
                                    onChange={(e) => {
                                        const next = e.target.value;
                                        setTargetYearOverride(next === '' ? null : Number(next));
                                        setPage(1);
                                    }}
                                    title="Academic year used for scraper runs. 'Auto' uses the year resolved by the API."
                                    className="rounded-md border border-slate-200 bg-white px-2 py-1 text-xs font-semibold text-slate-900 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
                                >
                                    <option value="">Auto{targetYear ? ` (${targetYear})` : ''}</option>
                                    {targetYearOptions.map((year) => (
                                        <option key={year} value={year}>
                                            {year}
                                        </option>
                                    ))}
                                </select>
                            </div>
                            <div className="flex items-center justify-between gap-2">
                                <span>Limit:</span>
                                <strong className="text-slate-900">{PAGE_SIZE} / page</strong>
                            </div>
                        </div>
                    </div>
                </div>

                {/* Colleges Table */}
                <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
                    <div className="overflow-x-auto">
                        <table className="w-full text-left text-sm text-slate-600">
                            <thead className="border-b border-slate-200 bg-slate-50/75 text-xs font-semibold uppercase tracking-wider text-slate-500">
                                <tr>
                                    <th className="px-4 py-3.5 w-10 text-center">
                                        <button
                                            type="button"
                                            onClick={toggleSelectAllPage}
                                            className="text-slate-400 hover:text-slate-600"
                                            title="Select all on page"
                                        >
                                            {isAllPageSelected ? (
                                                <SquareCheck className="h-4 w-4 text-blue-600" />
                                            ) : (
                                                <Square className="h-4 w-4" />
                                            )}
                                        </button>
                                    </th>
                                    <th className="px-4 py-3.5 w-12 text-center">#</th>
                                    <th className="px-4 py-3.5">College Name</th>
                                    <th className="px-4 py-3.5">Country</th>
                                    <th className="px-4 py-3.5">Sources</th>
                                    <th className="px-4 py-3.5">Target Year</th>
                                    <th className="px-4 py-3.5">Scraper Status</th>
                                    <th className="px-4 py-3.5 text-right">Actions</th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-slate-100">
                                {loading ? (
                                    <tr>
                                        <td colSpan={8} className="py-16 text-center">
                                            <Loader2 className="mx-auto h-8 w-8 animate-spin text-blue-600" />
                                            <p className="mt-2 text-sm font-medium text-slate-500">Loading institutions...</p>
                                        </td>
                                    </tr>
                                ) : filteredColleges.length === 0 ? (
                                    <tr>
                                        <td colSpan={8} className="py-16 text-center">
                                            <Building2 className="mx-auto h-12 w-12 text-slate-300" />
                                            <h3 className="mt-2 text-sm font-semibold text-slate-800">No institutions found</h3>
                                            <p className="mt-1 text-sm text-slate-500">
                                                Try adjusting your search terms or filters.
                                            </p>
                                        </td>
                                    </tr>
                                ) : (
                                    filteredColleges.map((col, idx) => {
                                        const isRunning = col.active_scraping || col.status === 'RUNNING';
                                        const isCompleted = col.status === 'COMPLETED' || col.status === 'SUCCESS';
                                        const isSelected = selectedSlugs.has(col.college_slug);
                                        const rowIndex = (data.page - 1) * data.limit + idx + 1;

                                        return (
                                            <tr key={col.college_slug} className={`transition hover:bg-slate-50/70 ${isSelected ? 'bg-blue-50/50' : ''}`}>
                                                <td className="px-4 py-3.5 text-center">
                                                    <button
                                                        type="button"
                                                        onClick={() => toggleSelectRow(col.college_slug)}
                                                        className="text-slate-400 hover:text-slate-600"
                                                    >
                                                        {isSelected ? (
                                                            <SquareCheck className="h-4 w-4 text-blue-600" />
                                                        ) : (
                                                            <Square className="h-4 w-4" />
                                                        )}
                                                    </button>
                                                </td>
                                                <td className="px-4 py-3.5 text-center text-xs font-mono text-slate-400">
                                                    {rowIndex}
                                                </td>
                                                <td className="px-4 py-3.5">
                                                    <div className="flex flex-col">
                                                        <div className="flex items-center gap-2">
                                                            <span className="font-semibold text-slate-900">
                                                                {col.name}
                                                            </span>
                                                            {col.rank && (
                                                                <span className="inline-flex items-center rounded-md bg-amber-50 px-1.5 py-0.5 text-xs font-semibold text-amber-700 ring-1 ring-inset ring-amber-600/20">
                                                                    Rank #{col.rank}
                                                                </span>
                                                            )}
                                                            {col.website && (
                                                                <a
                                                                    href={col.website}
                                                                    target="_blank"
                                                                    rel="noreferrer"
                                                                    className="text-slate-400 transition hover:text-blue-600"
                                                                    title="Open Website"
                                                                >
                                                                    <ExternalLink className="h-3.5 w-3.5" />
                                                                </a>
                                                            )}
                                                        </div>
                                                        <span className="text-xs font-mono text-slate-400">
                                                            slug: {col.college_slug}
                                                        </span>
                                                    </div>
                                                </td>
                                                <td className="px-4 py-3.5">
                                                    <span className="inline-flex items-center gap-1.5 rounded-full bg-slate-100 px-2.5 py-1 text-xs font-medium text-slate-700">
                                                        <Globe className="h-3 w-3 text-slate-400" />
                                                        {col.country}
                                                    </span>
                                                </td>
                                                <td className="px-4 py-3.5">
                                                    <div className="flex flex-wrap gap-1">
                                                        {col.sources.map((s) => (
                                                            <span
                                                                key={s}
                                                                className={`inline-flex items-center rounded px-2 py-0.5 text-xs font-medium uppercase tracking-wider ${
                                                                    s === 'qs'
                                                                        ? 'bg-blue-100 text-blue-800'
                                                                        : s === 'excel'
                                                                        ? 'bg-emerald-100 text-emerald-800'
                                                                        : 'bg-purple-100 text-purple-800'
                                                                }`}
                                                            >
                                                                {s}
                                                            </span>
                                                        ))}
                                                    </div>
                                                </td>
                                                <td className="px-4 py-3.5 font-semibold text-slate-700">
                                                    {targetYear ?? '—'}
                                                </td>
                                                <td className="px-4 py-3.5">
                                                    <button
                                                        onClick={() => handleInspectStatus(col)}
                                                        className={`inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold transition hover:opacity-80 ${
                                                            isRunning
                                                                ? 'bg-blue-100 text-blue-800 animate-pulse'
                                                                : isCompleted
                                                                ? 'bg-emerald-100 text-emerald-800'
                                                                : col.status === 'FAILED'
                                                                ? 'bg-rose-100 text-rose-800'
                                                                : col.status === 'STOPPED'
                                                                ? 'bg-amber-100 text-amber-800'
                                                                : 'bg-slate-100 text-slate-600'
                                                        }`}
                                                        title="Click to view live scraper progress"
                                                    >
                                                        {isRunning && <Loader2 className="h-3 w-3 animate-spin" />}
                                                        {isCompleted && <CheckCircle2 className="h-3 w-3" />}
                                                        <span>{col.status}</span>
                                                        {col.completed_sections > 0 && (
                                                            <span className="text-[10px] opacity-75">
                                                                ({col.completed_sections}/{col.total_sections})
                                                            </span>
                                                        )}
                                                    </button>
                                                </td>
                                                <td className="px-4 py-3.5 text-right">
                                                    <div className="flex items-center justify-end gap-2">
                                                        {isRunning ? (
                                                            <button
                                                                onClick={() => handleStopScraper(col)}
                                                                disabled={actionLoading[col.college_slug]}
                                                                className="inline-flex items-center gap-1.5 rounded-lg border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-medium text-rose-700 shadow-sm transition hover:bg-rose-100 focus:outline-none"
                                                            >
                                                                {actionLoading[col.college_slug] ? (
                                                                    <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                                                ) : (
                                                                    <StopCircle className="h-3.5 w-3.5 text-rose-600" />
                                                                )}
                                                                Stop
                                                            </button>
                                                        ) : (
                                                            <>
                                                                <button
                                                                    onClick={() => handleRunScraper(col, true)}
                                                                    disabled={actionLoading[col.college_slug]}
                                                                    title="Rerun from scratch (Immediate mode: fresh discovery and download)"
                                                                    className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-medium text-white shadow-sm transition hover:bg-emerald-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
                                                                >
                                                                    {actionLoading[col.college_slug] ? (
                                                                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                                                    ) : (
                                                                        <Play className="h-3.5 w-3.5 fill-current" />
                                                                    )}
                                                                    Rerun
                                                                </button>
                                                                <button
                                                                    onClick={() => handleRunScraper(col, false)}
                                                                    disabled={actionLoading[`${col.college_slug}_resume`]}
                                                                    title="Run with cache (resumes remaining steps if links/pages already downloaded)"
                                                                    className="inline-flex items-center gap-1.5 rounded-lg border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 shadow-sm transition hover:bg-slate-50 focus:outline-none"
                                                                >
                                                                    {actionLoading[`${col.college_slug}_resume`] ? (
                                                                        <Loader2 className="h-3.5 w-3.5 animate-spin" />
                                                                    ) : (
                                                                        <Layers className="h-3.5 w-3.5 text-slate-500" />
                                                                    )}
                                                                    Run
                                                                </button>
                                                            </>
                                                        )}
                                                        <button
                                                            onClick={() => setDeleteTarget(col)}
                                                            className="rounded-lg p-1.5 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600 focus:outline-none"
                                                            title="Delete College"
                                                        >
                                                            <Trash2 className="h-4 w-4" />
                                                        </button>
                                                    </div>
                                                </td>
                                            </tr>
                                        );
                                    })
                                )}
                            </tbody>
                        </table>
                    </div>

                    {/* Pagination Bar */}
                    <div className="flex flex-col items-center justify-between gap-4 border-t border-slate-200 bg-white px-4 py-3.5 sm:flex-row">
                        <div className="text-xs text-slate-500">
                            Showing <span className="font-semibold text-slate-900">{Math.min((data.page - 1) * data.limit + 1, data.total)}</span> to{' '}
                            <span className="font-semibold text-slate-900">{Math.min(data.page * data.limit, data.total)}</span> of{' '}
                            <span className="font-semibold text-slate-900">{data.total.toLocaleString()}</span> colleges (Page{' '}
                            <span className="font-semibold text-slate-900">{data.page}</span> of{' '}
                            <span className="font-semibold text-slate-900">{data.total_pages}</span>)
                        </div>

                        <div className="flex items-center gap-1">
                            <button
                                onClick={() => setPage(1)}
                                disabled={data.page <= 1}
                                className="rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30 disabled:hover:bg-transparent"
                                title="First Page"
                            >
                                <ChevronsLeft className="h-4 w-4" />
                            </button>
                            <button
                                onClick={() => setPage((p) => Math.max(p - 1, 1))}
                                disabled={data.page <= 1}
                                className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-3 py-1 text-xs font-medium text-slate-700 shadow-sm hover:bg-slate-50 disabled:opacity-40"
                            >
                                <ChevronLeft className="h-3.5 w-3.5" /> Previous
                            </button>
                            <span className="px-2 text-xs font-semibold text-slate-700">
                                {data.page} / {data.total_pages}
                            </span>
                            <button
                                onClick={() => setPage((p) => Math.min(p + 1, data.total_pages))}
                                disabled={data.page >= data.total_pages}
                                className="inline-flex items-center gap-1 rounded-md border border-slate-200 bg-white px-3 py-1 text-xs font-medium text-slate-700 shadow-sm hover:bg-slate-50 disabled:opacity-40"
                            >
                                Next <ChevronRight className="h-3.5 w-3.5" />
                            </button>
                            <button
                                onClick={() => setPage(data.total_pages)}
                                disabled={data.page >= data.total_pages}
                                className="rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700 disabled:opacity-30 disabled:hover:bg-transparent"
                                title="Last Page"
                            >
                                <ChevronsRight className="h-4 w-4" />
                            </button>
                        </div>
                    </div>
                </div>
            </div>

            {/* Schedule Scraper Modal */}
            {isScheduleModalOpen && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm">
                    <div className="w-full max-w-md rounded-2xl bg-white p-6 shadow-2xl">
                        <div className="mb-5 flex items-center justify-between">
                            <div className="flex items-center gap-2">
                                <div className="rounded-lg bg-amber-100 p-2 text-amber-600">
                                    <CalendarClock className="h-5 w-5" />
                                </div>
                                <h3 className="text-lg font-bold text-slate-900">Schedule Scraper Run</h3>
                            </div>
                            <button
                                onClick={() => setIsScheduleModalOpen(false)}
                                className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                            >
                                <X className="h-5 w-5" />
                            </button>
                        </div>

                        <form onSubmit={handleCreateSchedule} className="space-y-4">
                            <div className="rounded-lg bg-slate-50 p-3 text-xs text-slate-600">
                                <p className="font-semibold text-slate-800">Target Scope:</p>
                                <p className="mt-0.5 font-mono">
                                    {selectedSlugs.size > 0
                                        ? `${selectedSlugs.size} Selected Institutions`
                                        : country !== 'all'
                                        ? `All Institutions in ${country}`
                                        : 'Global Registry'}
                                </p>
                                <p className="mt-1">Target Academic Year: <strong className="text-blue-600">{targetYear ?? 'Server default'}</strong></p>
                            </div>

                            <div>
                                <label className="block text-xs font-semibold uppercase tracking-wider text-slate-700">
                                    Start Date *
                                </label>
                                <input
                                    type="date"
                                    required
                                    value={scheduleStartDate}
                                    onChange={(e) => setScheduleStartDate(e.target.value)}
                                    className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-900 focus:border-amber-500 focus:outline-none focus:ring-1 focus:ring-amber-500"
                                />
                            </div>

                            <div className="grid grid-cols-2 gap-3">
                                <div>
                                    <label className="block text-xs font-semibold uppercase tracking-wider text-slate-700">
                                        Start Time *
                                    </label>
                                    <input
                                        type="time"
                                        required
                                        value={scheduleStartTime}
                                        onChange={(e) => setScheduleStartTime(e.target.value)}
                                        className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-900 focus:border-amber-500 focus:outline-none focus:ring-1 focus:ring-amber-500"
                                    />
                                </div>
                                <div>
                                    <label className="block text-xs font-semibold uppercase tracking-wider text-slate-700">
                                        Timezone *
                                    </label>
                                    <select
                                        value={scheduleTimezone}
                                        onChange={(e) => setScheduleTimezone(e.target.value)}
                                        className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-900 focus:border-amber-500 focus:outline-none focus:ring-1 focus:ring-amber-500"
                                    >
                                        <option value="Asia/Kolkata">Asia/Kolkata (IST)</option>
                                        <option value="UTC">UTC</option>
                                        <option value="America/New_York">America/New_York (EST)</option>
                                        <option value="Europe/London">Europe/London (GMT)</option>
                                        <option value="Australia/Sydney">Australia/Sydney (AEST)</option>
                                    </select>
                                </div>
                            </div>

                            <div className="flex justify-end gap-3 pt-2">
                                <button
                                    type="button"
                                    onClick={() => setIsScheduleModalOpen(false)}
                                    className="rounded-lg border border-slate-200 px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
                                >
                                    Cancel
                                </button>
                                <button
                                    type="submit"
                                    disabled={scheduling}
                                    className="inline-flex items-center gap-1.5 rounded-lg bg-amber-600 px-4 py-2 text-xs font-medium text-white hover:bg-amber-700 disabled:opacity-50"
                                >
                                    {scheduling && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                                    Confirm Schedule
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {/* Active Schedules Drawer / Modal */}
            {isSchedulesDrawerOpen && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm">
                    <div className="w-full max-w-2xl rounded-2xl bg-white p-6 shadow-2xl">
                        <div className="mb-4 flex items-center justify-between border-b border-slate-100 pb-4">
                            <div className="flex items-center gap-2">
                                <div className="rounded-lg bg-amber-100 p-2 text-amber-600">
                                    <CalendarClock className="h-5 w-5" />
                                </div>
                                <div>
                                    <h3 className="text-lg font-bold text-slate-900">Active Scheduled Scraper Jobs</h3>
                                    <p className="text-xs text-slate-500">Persistent automated scraper triggers stored in database</p>
                                </div>
                            </div>
                            <div className="flex items-center gap-3">
                                <button
                                    onClick={handleStopAllScrapers}
                                    className="inline-flex items-center gap-1.5 rounded-lg border border-rose-200 bg-rose-50 px-3 py-1.5 text-xs font-semibold text-rose-700 hover:bg-rose-100"
                                    title="Emergency Stop All Running Background Scrapers"
                                >
                                    <StopCircle className="h-3.5 w-3.5 text-rose-600" />
                                    Stop All Active
                                </button>
                                <button
                                    onClick={() => setIsSchedulesDrawerOpen(false)}
                                    className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                                >
                                    <X className="h-5 w-5" />
                                </button>
                            </div>
                        </div>

                        {loadingSchedules ? (
                            <div className="py-12 text-center">
                                <Loader2 className="mx-auto h-8 w-8 animate-spin text-amber-600" />
                                <p className="mt-2 text-sm text-slate-500">Loading scheduled jobs...</p>
                            </div>
                        ) : schedulesList.length === 0 ? (
                            <div className="py-12 text-center">
                                <CalendarClock className="mx-auto h-12 w-12 text-slate-300" />
                                <p className="mt-2 text-sm font-semibold text-slate-700">No active scheduled scraper jobs</p>
                                <p className="mt-1 text-xs text-slate-500">
                                    Use &quot;Schedule Selected&quot; on the dashboard to queue future automated pipeline runs.
                                </p>
                            </div>
                        ) : (
                            <div className="max-h-80 overflow-y-auto rounded-lg border border-slate-200">
                                <table className="w-full text-left text-xs">
                                    <thead className="border-b border-slate-200 bg-slate-50 font-semibold uppercase text-slate-500">
                                        <tr>
                                            <th className="px-3 py-2">ID / Scope</th>
                                            <th className="px-3 py-2">Scheduled Time</th>
                                            <th className="px-3 py-2">Timezone</th>
                                            <th className="px-3 py-2">Status</th>
                                            <th className="px-3 py-2 text-right">Action</th>
                                        </tr>
                                    </thead>
                                    <tbody className="divide-y divide-slate-100">
                                        {schedulesList.map((sched) => (
                                            <tr key={sched.id} className="hover:bg-slate-50">
                                                <td className="px-3 py-2 font-mono text-slate-800">
                                                    <div>{sched.id}</div>
                                                    <div className="text-[10px] text-slate-500">
                                                        {sched.selected_slugs && sched.selected_slugs.length > 0
                                                            ? `${sched.selected_slugs.length} selected colleges`
                                                            : sched.selected_countries && sched.selected_countries.length > 0
                                                            ? `Countries: ${sched.selected_countries.join(', ')}`
                                                            : 'All Institutions'}
                                                    </div>
                                                </td>
                                                <td className="px-3 py-2 font-medium text-slate-700">
                                                    {sched.start_date} {sched.start_time}
                                                </td>
                                                <td className="px-3 py-2 text-slate-500">{sched.timezone}</td>
                                                <td className="px-3 py-2">
                                                    <span className="rounded bg-amber-100 px-1.5 py-0.5 font-semibold text-amber-800">
                                                        {sched.status || 'SCHEDULED'}
                                                    </span>
                                                    {sched.total_count ? (
                                                        <div className="mt-2 w-40">
                                                            <div className="flex justify-between text-[10px] text-slate-500">
                                                                <span>{sched.processed_count || 0} / {sched.total_count}</span>
                                                                <span>{Math.round(((sched.processed_count || 0) / sched.total_count) * 100)}%</span>
                                                            </div>
                                                            <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-slate-200">
                                                                <div className="h-full rounded-full bg-blue-600 transition-all" style={{ width: `${Math.min(100, ((sched.processed_count || 0) / sched.total_count) * 100)}%` }} />
                                                            </div>
                                                        </div>
                                                    ) : null}
                                                </td>
                                                <td className="px-3 py-2 text-right">
                                                    <button
                                                        onClick={() => handleDeleteSchedule(sched.id)}
                                                        disabled={sched.status === 'running'}
                                                        className="rounded p-1 text-slate-400 hover:bg-rose-50 hover:text-rose-600 disabled:cursor-not-allowed disabled:opacity-40"
                                                        title={sched.status === 'running' ? 'Running schedules cannot be deleted' : 'Delete scheduled job'}
                                                    >
                                                        <Trash2 className="h-4 w-4" />
                                                    </button>
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                        )}

                        <div className="mt-6 flex justify-end">
                            <button
                                onClick={() => setIsSchedulesDrawerOpen(false)}
                                className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-medium text-white hover:bg-slate-800"
                            >
                                Close
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {/* Add College Modal */}
            {isAddModalOpen && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm">
                    <div className="w-full max-w-md rounded-2xl bg-white p-6 shadow-2xl">
                        <div className="mb-5 flex items-center justify-between">
                            <div className="flex items-center gap-2">
                                <div className="rounded-lg bg-blue-100 p-2 text-blue-600">
                                    <Building2 className="h-5 w-5" />
                                </div>
                                <h3 className="text-lg font-bold text-slate-900">Add New College</h3>
                            </div>
                            <button
                                onClick={() => setIsAddModalOpen(false)}
                                className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                            >
                                <X className="h-5 w-5" />
                            </button>
                        </div>

                        {addError && (
                            <div className="mb-4 rounded-lg bg-rose-50 p-3 text-xs font-medium text-rose-700">
                                {addError}
                            </div>
                        )}

                        <form onSubmit={handleAddCollege} className="space-y-4">
                            <div>
                                <label className="block text-xs font-semibold uppercase tracking-wider text-slate-700">
                                    College Name *
                                </label>
                                <input
                                    type="text"
                                    required
                                    value={newCollegeName}
                                    onChange={(e) => setNewCollegeName(e.target.value)}
                                    placeholder="e.g. Oxford Institute of Technology"
                                    className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-900 placeholder-slate-400 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
                                />
                            </div>

                            <div>
                                <label className="block text-xs font-semibold uppercase tracking-wider text-slate-700">
                                    Country *
                                </label>
                                <input
                                    type="text"
                                    required
                                    value={newCollegeCountry}
                                    onChange={(e) => setNewCollegeCountry(e.target.value)}
                                    placeholder="e.g. United Kingdom"
                                    list="countries-list"
                                    className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-900 placeholder-slate-400 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
                                />
                                <datalist id="countries-list">
                                    {data.countries.map((c) => (
                                        <option key={c} value={c} />
                                    ))}
                                </datalist>
                            </div>

                            <div>
                                <label className="block text-xs font-semibold uppercase tracking-wider text-slate-700">
                                    Official Website (Optional)
                                </label>
                                <input
                                    type="url"
                                    value={newCollegeWebsite}
                                    onChange={(e) => setNewCollegeWebsite(e.target.value)}
                                    placeholder="https://..."
                                    className="mt-1 w-full rounded-lg border border-slate-200 px-3 py-2 text-sm text-slate-900 placeholder-slate-400 focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500"
                                />
                            </div>

                            <div className="flex justify-end gap-3 pt-2">
                                <button
                                    type="button"
                                    onClick={() => setIsAddModalOpen(false)}
                                    className="rounded-lg border border-slate-200 px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
                                >
                                    Cancel
                                </button>
                                <button
                                    type="submit"
                                    disabled={adding}
                                    className="inline-flex items-center gap-1.5 rounded-lg bg-blue-600 px-4 py-2 text-xs font-medium text-white hover:bg-blue-700 disabled:opacity-50"
                                >
                                    {adding && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                                    Save College
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {/* Delete Confirmation Modal */}
            {deleteTarget && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm">
                    <div className="w-full max-w-sm rounded-2xl bg-white p-6 shadow-2xl">
                        <div className="mb-4 flex items-center gap-3 text-rose-600">
                            <div className="rounded-lg bg-rose-100 p-2">
                                <Trash2 className="h-5 w-5" />
                            </div>
                            <h3 className="text-lg font-bold text-slate-900">Remove Institution?</h3>
                        </div>
                        <p className="text-sm text-slate-600">
                            Are you sure you want to remove <strong className="text-slate-900">{deleteTarget.name}</strong> ({deleteTarget.country}) from the registry?
                        </p>
                        <div className="mt-6 flex justify-end gap-3">
                            <button
                                onClick={() => setDeleteTarget(null)}
                                className="rounded-lg border border-slate-200 px-4 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50"
                            >
                                Cancel
                            </button>
                            <button
                                onClick={handleDeleteCollege}
                                disabled={deleting}
                                className="inline-flex items-center gap-1.5 rounded-lg bg-rose-600 px-4 py-2 text-xs font-medium text-white hover:bg-rose-700 disabled:opacity-50"
                            >
                                {deleting && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                                Confirm Delete
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {/* Inspect Status Modal */}
            {viewStatusTarget && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-sm">
                    <div className="w-full max-w-3xl rounded-2xl bg-white p-6 shadow-2xl">
                        <div className="mb-4 flex items-center justify-between border-b border-slate-100 pb-4">
                            <div>
                                <h3 className="text-lg font-bold text-slate-900">{viewStatusTarget.name}</h3>
                                <p className="text-xs text-slate-500">
                                    Slug: <span className="font-mono">{viewStatusTarget.college_slug}</span> | Country: {viewStatusTarget.country}
                                </p>
                            </div>
                            <button
                                onClick={() => setViewStatusTarget(null)}
                                className="rounded-lg p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                            >
                                <X className="h-5 w-5" />
                            </button>
                        </div>

                        {loadingStatus ? (
                            <div className="py-12 text-center">
                                <Loader2 className="mx-auto h-8 w-8 animate-spin text-blue-600" />
                                <p className="mt-2 text-sm text-slate-500">Querying live section status...</p>
                            </div>
                        ) : statusDetails ? (
                            <div className="space-y-4">
                                <div className="grid grid-cols-3 gap-3 rounded-xl bg-slate-50 p-4 text-center">
                                    <div>
                                        <div className="text-xs uppercase tracking-wider text-slate-400">Overall Status</div>
                                        <div className="mt-1 font-bold text-slate-900">{statusDetails.overall_status}</div>
                                    </div>
                                    <div>
                                        <div className="text-xs uppercase tracking-wider text-slate-400">Completed</div>
                                        <div className="mt-1 font-bold text-emerald-600">{statusDetails.completed_sections} Sections</div>
                                    </div>
                                    <div>
                                        <div className="text-xs uppercase tracking-wider text-slate-400">Total Pillars</div>
                                        <div className="mt-1 font-bold text-slate-700">{statusDetails.total_sections} Sections</div>
                                    </div>
                                </div>

                                {statusDetails.sections && Object.keys(statusDetails.sections).length > 0 && (
                                    <div className="max-h-72 overflow-y-auto rounded-lg border border-slate-200">
                                        <table className="w-full text-left text-xs">
                                            <thead className="border-b border-slate-200 bg-slate-50 font-semibold uppercase text-slate-500">
                                                <tr>
                                                    <th className="px-3 py-2">Pillar / Section</th>
                                                    <th className="px-3 py-2">Status</th>
                                                    <th className="px-3 py-2 text-right">Records</th>
                                                    <th className="px-3 py-2">MinIO Storage / Error</th>
                                                </tr>
                                            </thead>
                                            <tbody className="divide-y divide-slate-100">
                                                {Object.entries(statusDetails.sections).map(([secName, sec]) => (
                                                    <tr key={secName} className="hover:bg-slate-50">
                                                        <td className="px-3 py-2 font-medium text-slate-800 uppercase tracking-wider">{secName}</td>
                                                        <td className="px-3 py-2">
                                                            <span
                                                                className={`rounded px-1.5 py-0.5 font-semibold ${
                                                                    sec.status === 'COMPLETED'
                                                                        ? 'bg-emerald-100 text-emerald-700'
                                                                        : sec.status === 'RUNNING'
                                                                        ? 'bg-blue-100 text-blue-700 animate-pulse'
                                                                        : sec.status === 'STOPPED'
                                                                        ? 'bg-amber-100 text-amber-700'
                                                                        : sec.status === 'FAILED'
                                                                        ? 'bg-rose-100 text-rose-700'
                                                                        : 'bg-slate-100 text-slate-500'
                                                                }`}
                                                            >
                                                                {sec.status}
                                                            </span>
                                                        </td>
                                                        <td className="px-3 py-2 text-right font-mono text-slate-600">
                                                            {sec.records_count}
                                                        </td>
                                                        <td className="px-3 py-2 text-[11px] font-mono text-slate-500 truncate max-w-xs">
                                                            {sec.minio_key ? (
                                                                <span className="text-emerald-700" title={sec.minio_key}>{sec.minio_key}</span>
                                                            ) : sec.error ? (
                                                                <span className="text-rose-600" title={sec.error}>{sec.error}</span>
                                                            ) : (
                                                                '-'
                                                            )}
                                                        </td>
                                                    </tr>
                                                ))}
                                            </tbody>
                                        </table>
                                    </div>
                                )}
                            </div>
                        ) : (
                            <div className="py-8 text-center text-sm text-slate-500">
                                No previous scraping run recorded for this institution. Click <strong>Run Scraper</strong> to start the 11-pillar pipeline.
                            </div>
                        )}

                        <div className="mt-6 flex justify-end">
                            <button
                                onClick={() => setViewStatusTarget(null)}
                                className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-medium text-white hover:bg-slate-800"
                            >
                                Close
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
