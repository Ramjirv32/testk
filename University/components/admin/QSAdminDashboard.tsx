'use client';

/* eslint-disable @next/next/no-img-element */

import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
    AlertTriangle,
    CalendarClock,
    CheckCircle2,
    ChevronLeft,
    ChevronRight,
    ChevronsLeft,
    ChevronsRight,
    ExternalLink,
    ImageOff,
    Loader2,
    Pencil,
    Play,
    RefreshCw,
    ScrollText,
    Search,
    Square,
    Trash2,
    Upload,
    X,
} from 'lucide-react';
import { SCRAPER_API_URL } from '@/lib/config';
import { formatAdminDateTime } from '@/lib/admin-time';

const QS_API = `${SCRAPER_API_URL}/api/admin/scrapers/qs`;
const PAGE_SIZE = 50;
const MAX_LOGO_BYTES = 5 * 1024 * 1024;

type QSKind = 'ranking' | 'directory';
type SortField = 'rank' | 'name' | 'score' | 'country';
type SortOrder = 'asc' | 'desc';

interface QSAdminRecord {
    id: string;
    name: string;
    rank: string;
    score: string;
    country: string;
    location: string;
    inner_url: string;
    logo_url: string;
    logo_path: string;
    edited?: boolean;
    updated_at?: string;
}

interface QSListResponse {
    kind: QSKind;
    page: number;
    per_page: number;
    total_items: number;
    total_pages: number;
    total_all: number;
    countries: string[];
    updated_at: string;
    items: QSAdminRecord[];
}

interface QSJobStatus {
    kind: QSKind;
    state: 'running' | 'idle';
    running: boolean;
    pid: number;
    started_at: string;
    finished_at: string;
    last_run_at: string;
    last_status: string;
    last_error: string;
    elapsed_seconds: number;
    aborting: boolean;
    progress: {
        current_page: number;
        total_pages: number;
        stage: string;
    };
    timeout_minutes: number;
    log_file: string;
}

interface QSSchedule {
    enabled: boolean;
    cron: string;
    last_run_at?: string;
    last_status?: string;
    next_run_at?: string;
}

interface QSStatusResponse {
    server_time: string;
    running_any: boolean;
    ranking: QSJobStatus;
    directory: QSJobStatus;
    schedules: Record<QSKind, QSSchedule>;
}

interface EditForm {
    name: string;
    rank: string;
    score: string;
    country: string;
    location: string;
    inner_url: string;
    logo_path: string;
    logo_url: string;
}

type ToastKind = 'success' | 'error' | 'info';

interface ToastState {
    message: string;
    kind: ToastKind;
}

class QSRequestError extends Error {
    status: number;
    payload: unknown;

    constructor(message: string, status: number, payload: unknown) {
        super(message);
        this.name = 'QSRequestError';
        this.status = status;
        this.payload = payload;
    }
}

async function qsRequest<T>(path: string, init?: RequestInit): Promise<T> {
    const response = await fetch(`${QS_API}${path}`, init);
    const raw = await response.text();
    let payload: unknown = null;
    if (raw) {
        try {
            payload = JSON.parse(raw);
        } catch {
            payload = null;
        }
    }
    if (!response.ok) {
        let message = `Request failed with status ${response.status}`;
        if (payload && typeof payload === 'object' && 'error' in payload) {
            const errorValue = (payload as { error?: unknown }).error;
            if (typeof errorValue === 'string' && errorValue.trim()) {
                message = errorValue;
            }
        }
        throw new QSRequestError(message, response.status, payload);
    }
    return payload as T;
}

function errorMessage(error: unknown): string {
    if (error instanceof QSRequestError) return error.message;
    if (error instanceof Error && error.message) return error.message;
    return 'Something went wrong. Please try again.';
}

function formatDateTime(value?: string | number | Date | null): string {
    return formatAdminDateTime(value);
}

function formatDuration(seconds?: number): string {
    const total = Math.max(0, Math.floor(seconds ?? 0));
    const hours = Math.floor(total / 3600);
    const minutes = Math.floor((total % 3600) / 60);
    const remaining = total % 60;
    if (hours > 0) return `${hours}h ${minutes}m`;
    if (minutes > 0) return `${minutes}m ${remaining}s`;
    return `${remaining}s`;
}

function validateEditForm(form: EditForm): string | null {
    const name = form.name.trim();
    if (!name) return 'University name is required.';
    if (name.length > 300) return 'University name must be 300 characters or fewer.';

    const rank = form.rank.trim().replace(/[=#]/g, '');
    if (rank && !/^\d{1,4}(\s*-\s*\d{1,4})?$/.test(rank)) {
        return 'Rank must be a number (45) or a range (1201-1400).';
    }

    const score = form.score.trim();
    if (score && score.toLowerCase() !== 'n/a') {
        const value = Number(score);
        if (!Number.isFinite(value) || value < 0 || value > 100) {
            return 'Overall score must be a number between 0 and 100, or n/a.';
        }
    }

    const website = form.inner_url.trim();
    if (website) {
        try {
            const parsed = new URL(website);
            if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
                return 'Website must be a valid http(s) URL.';
            }
        } catch {
            return 'Website must be a valid http(s) URL.';
        }
    }

    return null;
}

function pageNumbers(current: number, total: number): number[] {
    if (total <= 0) return [];
    const pages = new Set<number>([1, total]);
    const start = Math.max(1, current - 2);
    const end = Math.min(total, current + 2);
    for (let page = start; page <= end; page += 1) pages.add(page);
    const sorted = Array.from(pages).sort((left, right) => left - right);
    const result: number[] = [];
    sorted.forEach((page, index) => {
        if (index > 0 && page - sorted[index - 1] > 1) result.push(-1);
        result.push(page);
    });
    return result;
}

const KIND_META: Record<QSKind, { title: string; noun: string; description: string; accent: string; accentSoft: string }> = {
    ranking: {
        title: 'QS Ranking',
        noun: 'QS Ranking',
        description: 'Browse and maintain every QS ranked university. Manual edits and deletions are preserved across scraper reruns.',
        accent: '#0f766e',
        accentSoft: '#ccfbf1',
    },
    directory: {
        title: 'QS Directory',
        noun: 'QS Directory',
        description: 'Browse and maintain the full QS university directory. Manual edits and deletions are preserved across scraper reruns.',
        accent: '#7c3aed',
        accentSoft: '#ede9fe',
    },
};

const STATUS_LABELS: Record<string, string> = {
    running: 'Running',
    completed: 'Completed',
    failed: 'Failed',
    aborted: 'Aborted',
    stale: 'Stale lock cleared',
    idle: 'Idle',
};

const STATUS_CLASSES: Record<string, string> = {
    running: 'border-blue-200 bg-blue-50 text-blue-700',
    completed: 'border-emerald-200 bg-emerald-50 text-emerald-700',
    failed: 'border-rose-200 bg-rose-50 text-rose-700',
    aborted: 'border-amber-200 bg-amber-50 text-amber-800',
    stale: 'border-amber-200 bg-amber-50 text-amber-800',
    idle: 'border-slate-200 bg-slate-50 text-slate-600',
};

function LogoAvatar({ src, name, size = 42 }: { src?: string | null; name: string; size?: number }) {
    const [failed, setFailed] = useState(false);

    useEffect(() => {
        setFailed(false);
    }, [src]);

    if (src && !failed) {
        return (
            <img
                src={src}
                alt={`${name} logo`}
                width={size}
                height={size}
                loading="lazy"
                referrerPolicy="no-referrer"
                onError={() => setFailed(true)}
                className="rounded-lg border border-slate-200 bg-white object-contain p-1"
                style={{ width: size, height: size }}
            />
        );
    }
    return (
        <div
            className="flex items-center justify-center rounded-lg border border-slate-200 bg-slate-100 text-slate-400"
            style={{ width: size, height: size }}
            title="No logo available"
        >
            <ImageOff size={Math.max(16, Math.round(size / 2.6))} />
        </div>
    );
}

const buttonBase =
    'inline-flex items-center justify-center gap-1.5 rounded-lg border px-3 py-2 text-sm font-semibold transition disabled:cursor-not-allowed disabled:opacity-60';
const inputBase =
    'w-full rounded-lg border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900 outline-none transition focus:border-slate-500 focus:ring-2 focus:ring-slate-200 disabled:bg-slate-100';

export default function QSAdminDashboard({ kind }: { kind: QSKind }) {
    const meta = KIND_META[kind];
    const [items, setItems] = useState<QSAdminRecord[]>([]);
    const [countries, setCountries] = useState<string[]>([]);
    const [totalItems, setTotalItems] = useState(0);
    const [totalAll, setTotalAll] = useState(0);
    const [totalPages, setTotalPages] = useState(0);
    const [page, setPage] = useState(1);
    const [listUpdatedAt, setListUpdatedAt] = useState('');
    const [loading, setLoading] = useState(true);
    const [listError, setListError] = useState('');
    const [reloadToken, setReloadToken] = useState(0);

    const [searchInput, setSearchInput] = useState('');
    const [search, setSearch] = useState('');
    const [countryFilter, setCountryFilter] = useState('');
    const [sortField, setSortField] = useState<SortField>(kind === 'ranking' ? 'rank' : 'name');
    const [sortOrder, setSortOrder] = useState<SortOrder>('asc');

    const [status, setStatus] = useState<QSJobStatus | null>(null);
    const [scheduleSummary, setScheduleSummary] = useState<QSSchedule | null>(null);
    const [statusError, setStatusError] = useState('');
    const [triggering, setTriggering] = useState(false);

    const [toast, setToast] = useState<ToastState | null>(null);

    const [editItem, setEditItem] = useState<QSAdminRecord | null>(null);
    const [editForm, setEditForm] = useState<EditForm>({
        name: '', rank: '', score: '', country: '', location: '', inner_url: '', logo_path: '', logo_url: '',
    });
    const [logoFile, setLogoFile] = useState<File | null>(null);
    const [logoPreview, setLogoPreview] = useState<string | null>(null);
    const [removeLogo, setRemoveLogo] = useState(false);
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState('');

    const [deleteItem, setDeleteItem] = useState<QSAdminRecord | null>(null);
    const [deleting, setDeleting] = useState(false);
    const [deleteError, setDeleteError] = useState('');

    const [scheduleOpen, setScheduleOpen] = useState(false);
    const [scheduleLoading, setScheduleLoading] = useState(false);
    const [scheduleSaving, setScheduleSaving] = useState(false);
    const [scheduleError, setScheduleError] = useState('');
    const [scheduleEnabled, setScheduleEnabled] = useState(false);
    const [scheduleCron, setScheduleCron] = useState('0 2 * * *');
    const [scheduleTimezone, setScheduleTimezone] = useState('');
    const [scheduleDetails, setScheduleDetails] = useState<QSSchedule | null>(null);

    const [logsOpen, setLogsOpen] = useState(false);
    const [logsLoading, setLogsLoading] = useState(false);
    const [logsError, setLogsError] = useState('');
    const [logLines, setLogLines] = useState<string[]>([]);
    const [logFile, setLogFile] = useState('');

    const listRequestRef = useRef(0);
    const wasRunningRef = useRef(false);
    const logsEndRef = useRef<HTMLPreElement | null>(null);

    const showToast = useCallback((message: string, toastKind: ToastKind = 'info') => {
        setToast({ message, kind: toastKind });
    }, []);

    useEffect(() => {
        if (!toast) return;
        const timer = window.setTimeout(() => setToast(null), 4500);
        return () => window.clearTimeout(timer);
    }, [toast]);

    useEffect(() => {
        const timer = window.setTimeout(() => setSearch(searchInput.trim()), 300);
        return () => window.clearTimeout(timer);
    }, [searchInput]);

    useEffect(() => {
        setPage(1);
    }, [search, countryFilter, sortField, sortOrder]);

    useEffect(() => {
        const controller = new AbortController();
        const requestId = listRequestRef.current + 1;
        listRequestRef.current = requestId;
        setLoading(true);
        setListError('');

        const params = new URLSearchParams({
            page: String(page),
            limit: String(PAGE_SIZE),
            sort: sortField,
            order: sortOrder,
        });
        if (search) params.set('search', search);
        if (countryFilter) params.set('country', countryFilter);

        qsRequest<QSListResponse>(`/${kind}?${params.toString()}`, { signal: controller.signal })
            .then((data) => {
                if (requestId !== listRequestRef.current) return;
                setItems(data.items ?? []);
                setCountries(data.countries ?? []);
                setTotalItems(data.total_items ?? 0);
                setTotalAll(data.total_all ?? 0);
                setTotalPages(data.total_pages ?? 0);
                setListUpdatedAt(data.updated_at ?? '');
                if (typeof data.page === 'number' && data.page !== page) {
                    setPage(data.page);
                }
            })
            .catch((error: unknown) => {
                if (controller.signal.aborted) return;
                if (requestId !== listRequestRef.current) return;
                setListError(errorMessage(error));
                setItems([]);
                setTotalItems(0);
                setTotalPages(0);
            })
            .finally(() => {
                if (requestId === listRequestRef.current) setLoading(false);
            });

        return () => controller.abort();
    }, [kind, page, search, countryFilter, sortField, sortOrder, reloadToken]);

    const refreshStatus = useCallback(async () => {
        try {
            const response = await qsRequest<QSStatusResponse>('/status');
            setStatus(response[kind]);
            setScheduleSummary(response.schedules?.[kind] ?? null);
            setStatusError('');
            return response[kind];
        } catch (error) {
            setStatusError(errorMessage(error));
            return null;
        }
    }, [kind]);

    useEffect(() => {
        let cancelled = false;
        let timer: number | undefined;
        wasRunningRef.current = false;

        const poll = async () => {
            try {
                const response = await qsRequest<QSStatusResponse>('/status');
                if (cancelled) return;
                const job = response[kind];
                setStatus(job);
                setScheduleSummary(response.schedules?.[kind] ?? null);
                setStatusError('');
                if (wasRunningRef.current && !job.running) {
                    setReloadToken((value) => value + 1);
                    if (job.last_status === 'completed') {
                        showToast(`${meta.title} scraper finished. Data refreshed.`, 'success');
                    } else if (job.last_status === 'aborted') {
                        showToast(`${meta.title} scraper was aborted.`, 'info');
                    } else if (job.last_status === 'failed') {
                        showToast(`${meta.title} scraper failed. Check the logs for details.`, 'error');
                    }
                }
                wasRunningRef.current = job.running;
            } catch (error) {
                if (!cancelled) setStatusError(errorMessage(error));
            } finally {
                if (!cancelled) timer = window.setTimeout(poll, 5000);
            }
        };

        void poll();
        return () => {
            cancelled = true;
            if (timer) window.clearTimeout(timer);
        };
    }, [kind, meta.title, showToast]);

    useEffect(() => {
        if (!logoFile) {
            setLogoPreview(null);
            return;
        }
        const url = URL.createObjectURL(logoFile);
        setLogoPreview(url);
        return () => URL.revokeObjectURL(url);
    }, [logoFile]);

    useEffect(() => {
        if (!logsOpen || !status?.running) return;
        const timer = window.setInterval(() => {
            void fetchLogs(false);
        }, 5000);
        return () => window.clearInterval(timer);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [logsOpen, status?.running]);

    useEffect(() => {
        if (!logsOpen || !logsEndRef.current) return;
        logsEndRef.current.scrollTop = logsEndRef.current.scrollHeight;
    }, [logsOpen, logLines]);

    const running = status?.running ?? false;
    const lastStatus = status?.last_status || scheduleSummary?.last_status || '';
    const progressPercent = useMemo(() => {
        const current = status?.progress?.current_page ?? 0;
        const total = status?.progress?.total_pages ?? 0;
        if (!current || !total) return null;
        return Math.min(100, Math.max(0, Math.round((current / total) * 100)));
    }, [status]);

    const openEdit = (item: QSAdminRecord) => {
        setEditItem(item);
        setEditForm({
            name: item.name ?? '',
            rank: item.rank ?? '',
            score: item.score ?? '',
            country: item.country ?? '',
            location: item.location ?? '',
            inner_url: item.inner_url ?? '',
            logo_path: item.logo_path ?? '',
            logo_url: item.logo_url ?? '',
        });
        setLogoFile(null);
        setRemoveLogo(false);
        setFormError('');
    };

    const closeEdit = () => {
        if (saving) return;
        setEditItem(null);
        setLogoFile(null);
        setRemoveLogo(false);
        setFormError('');
    };

    const handleLogoChange = (event: React.ChangeEvent<HTMLInputElement>) => {
        const file = event.target.files?.[0];
        event.target.value = '';
        if (!file) return;
        const allowed = ['image/jpeg', 'image/png', 'image/webp', 'image/gif'];
        if (!allowed.includes(file.type)) {
            setFormError('Logo must be a JPG, PNG, WebP, or GIF image.');
            return;
        }
        if (file.size > MAX_LOGO_BYTES) {
            setFormError('Logo must be 5 MB or smaller.');
            return;
        }
        setFormError('');
        setRemoveLogo(false);
        setLogoFile(file);
    };

    const saveEdit = async () => {
        if (!editItem || saving) return;
        const validationError = validateEditForm(editForm);
        if (validationError) {
            setFormError(validationError);
            return;
        }

        setSaving(true);
        setFormError('');
        try {
            let logoPath = editForm.logo_path;
            let logoUrl = editForm.logo_url;

            if (logoFile) {
                const body = new FormData();
                body.append('file', logoFile);
                body.append('kind', kind);
                body.append('id', editItem.id);
                const upload = await qsRequest<{ logo_path: string }>('/logo', { method: 'POST', body });
                logoPath = upload.logo_path;
                logoUrl = '';
            } else if (removeLogo) {
                logoPath = '';
                logoUrl = '';
            }

            await qsRequest(`/${kind}/${encodeURIComponent(editItem.id)}`, {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    name: editForm.name.trim(),
                    rank: editForm.rank.trim(),
                    score: editForm.score.trim(),
                    country: editForm.country.trim(),
                    location: editForm.location.trim(),
                    inner_url: editForm.inner_url.trim(),
                    logo_path: logoPath,
                    logo_url: logoUrl,
                }),
            });

            showToast('University updated.', 'success');
            setEditItem(null);
            setLogoFile(null);
            setRemoveLogo(false);
            setReloadToken((value) => value + 1);
        } catch (error) {
            setFormError(errorMessage(error));
        } finally {
            setSaving(false);
        }
    };

    const confirmDelete = async () => {
        if (!deleteItem || deleting) return;
        setDeleting(true);
        setDeleteError('');
        try {
            await qsRequest(`/${kind}/${encodeURIComponent(deleteItem.id)}`, { method: 'DELETE' });
            showToast(`"${deleteItem.name}" deleted.`, 'success');
            setDeleteItem(null);
            if (items.length === 1 && page > 1) {
                setPage((value) => Math.max(1, value - 1));
            } else {
                setReloadToken((value) => value + 1);
            }
        } catch (error) {
            setDeleteError(errorMessage(error));
        } finally {
            setDeleting(false);
        }
    };

    const triggerRerun = async () => {
        if (running || triggering) return;
        setTriggering(true);
        try {
            await qsRequest(`/${kind}/rerun`, { method: 'POST' });
            showToast(`${meta.title} scraper started.`, 'success');
            await refreshStatus();
        } catch (error) {
            if (error instanceof QSRequestError && error.status === 409) {
                showToast('Scraper is currently running. Wait for it to finish before starting another run.', 'info');
                await refreshStatus();
            } else {
                showToast(errorMessage(error), 'error');
            }
        } finally {
            setTriggering(false);
        }
    };

    const abortRun = async () => {
        if (!running) return;
        if (!window.confirm('Abort the running scraper? Checkpoints already written will be kept.')) return;
        try {
            await qsRequest(`/${kind}/abort`, { method: 'POST' });
            showToast('Abort signal sent. The run will stop shortly.', 'info');
            await refreshStatus();
        } catch (error) {
            showToast(errorMessage(error), 'error');
        }
    };

    const openSchedule = async () => {
        setScheduleOpen(true);
        setScheduleLoading(true);
        setScheduleError('');
        try {
            const response = await qsRequest<{ schedule: QSSchedule; timezone: string }>(`/${kind}/schedule`);
            setScheduleDetails(response.schedule);
            setScheduleSummary(response.schedule);
            setScheduleEnabled(response.schedule.enabled);
            setScheduleCron(response.schedule.cron || '0 2 * * *');
            setScheduleTimezone(response.timezone || '');
        } catch (error) {
            setScheduleError(errorMessage(error));
        } finally {
            setScheduleLoading(false);
        }
    };

    const saveSchedule = async () => {
        if (scheduleSaving) return;
        const cron = scheduleCron.trim();
        if (!cron) {
            setScheduleError('Enter a cron expression.');
            return;
        }
        setScheduleSaving(true);
        setScheduleError('');
        try {
            const response = await qsRequest<{ schedule: QSSchedule; timezone: string }>(`/${kind}/schedule`, {
                method: 'PUT',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ enabled: scheduleEnabled, cron }),
            });
            setScheduleDetails(response.schedule);
            setScheduleSummary(response.schedule);
            setScheduleTimezone(response.timezone || scheduleTimezone);
            showToast(scheduleEnabled ? 'Automatic runs enabled.' : 'Automatic runs disabled.', 'success');
        } catch (error) {
            setScheduleError(errorMessage(error));
        } finally {
            setScheduleSaving(false);
        }
    };

    const fetchLogs = async (showSpinner = true) => {
        if (showSpinner) setLogsLoading(true);
        setLogsError('');
        try {
            const response = await qsRequest<{ lines: string[]; log_file: string }>(`/${kind}/logs?lines=300`);
            setLogLines(response.lines ?? []);
            setLogFile(response.log_file ?? '');
        } catch (error) {
            setLogsError(errorMessage(error));
        } finally {
            if (showSpinner) setLogsLoading(false);
        }
    };

    const openLogs = () => {
        setLogsOpen(true);
        setLogLines([]);
        setLogFile('');
        void fetchLogs();
    };

    const toggleSort = (field: SortField) => {
        if (sortField === field) {
            setSortOrder((value) => (value === 'asc' ? 'desc' : 'asc'));
        } else {
            setSortField(field);
            setSortOrder('asc');
        }
    };

    const sortIndicator = (field: SortField) => {
        if (sortField !== field) return '↕';
        return sortOrder === 'asc' ? '↑' : '↓';
    };

    const currentLogo = logoFile
        ? logoPreview
        : removeLogo
            ? null
            : editForm.logo_path || editForm.logo_url || null;

    const clearFilters = () => {
        setSearchInput('');
        setSearch('');
        setCountryFilter('');
    };

    const startRecord = totalItems === 0 ? 0 : (page - 1) * PAGE_SIZE + 1;
    const endRecord = Math.min(page * PAGE_SIZE, totalItems);
    const pages = pageNumbers(page, totalPages);

    return (
        <div className="space-y-4">
            {toast && (
                <div
                    role="status"
                    className={`fixed right-4 top-4 z-[200] flex max-w-md items-start gap-2 rounded-xl border px-4 py-3 text-sm font-medium shadow-xl ${
                        toast.kind === 'success'
                            ? 'border-emerald-200 bg-emerald-50 text-emerald-800'
                            : toast.kind === 'error'
                                ? 'border-rose-200 bg-rose-50 text-rose-800'
                                : 'border-blue-200 bg-blue-50 text-blue-800'
                    }`}
                >
                    {toast.kind === 'success' ? <CheckCircle2 size={18} className="mt-0.5 shrink-0" /> : toast.kind === 'error' ? <AlertTriangle size={18} className="mt-0.5 shrink-0" /> : <RefreshCw size={18} className="mt-0.5 shrink-0" />}
                    <span>{toast.message}</span>
                    <button type="button" onClick={() => setToast(null)} className="ml-2 text-current opacity-60 hover:opacity-100" aria-label="Dismiss notification">
                        <X size={16} />
                    </button>
                </div>
            )}

            <div className="flex flex-col gap-3 xl:flex-row xl:items-start xl:justify-between">
                <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                        <span
                            className="inline-flex items-center rounded-md px-2 py-1 text-xs font-bold uppercase tracking-wide"
                            style={{ backgroundColor: meta.accentSoft, color: meta.accent }}
                        >
                            QS
                        </span>
                        <h1 className="text-2xl font-bold text-slate-900">{meta.title}</h1>
                        {running && (
                            <span className="inline-flex items-center gap-1.5 rounded-full border border-blue-200 bg-blue-50 px-3 py-1 text-xs font-semibold text-blue-700">
                                <Loader2 size={13} className="animate-spin" />
                                Scraper is currently running
                            </span>
                        )}
                        {!running && lastStatus && (
                            <span className={`inline-flex items-center rounded-full border px-3 py-1 text-xs font-semibold ${STATUS_CLASSES[lastStatus] ?? STATUS_CLASSES.idle}`}>
                                Last run: {STATUS_LABELS[lastStatus] ?? lastStatus}
                            </span>
                        )}
                    </div>
                    <p className="mt-1 max-w-3xl text-sm text-slate-600">{meta.description}</p>
                </div>

                <div className="flex flex-wrap items-center gap-2">
                    <button type="button" onClick={() => void openSchedule()} className={`${buttonBase} border-slate-300 bg-white text-slate-700 hover:bg-slate-50`}>
                        <CalendarClock size={16} />
                        Schedule
                    </button>
                    <button type="button" onClick={openLogs} className={`${buttonBase} border-slate-300 bg-white text-slate-700 hover:bg-slate-50`}>
                        <ScrollText size={16} />
                        Logs
                    </button>
                    {running ? (
                        <button type="button" onClick={() => void abortRun()} className={`${buttonBase} border-rose-300 bg-rose-50 text-rose-700 hover:bg-rose-100`}>
                            <Square size={15} />
                            Abort run
                        </button>
                    ) : (
                        <button
                            type="button"
                            onClick={() => void triggerRerun()}
                            disabled={triggering || loading}
                            className={`${buttonBase} border-transparent text-white shadow-sm`}
                            style={{ backgroundColor: meta.accent }}
                        >
                            {triggering ? <Loader2 size={16} className="animate-spin" /> : <Play size={16} />}
                            {triggering ? 'Starting…' : `Rerun ${meta.noun} Scraper`}
                        </button>
                    )}
                </div>
            </div>

            {statusError && (
                <div role="alert" className="flex items-center gap-2 rounded-lg border border-amber-200 bg-amber-50 px-4 py-2 text-sm text-amber-900">
                    <AlertTriangle size={16} />
                    <span>Scraper status unavailable: {statusError}</span>
                    <button type="button" onClick={() => void refreshStatus()} className="ml-auto inline-flex items-center gap-1 font-semibold underline">
                        <RefreshCw size={13} /> Retry
                    </button>
                </div>
            )}

            {running && (
                <div className="rounded-xl border border-blue-200 bg-blue-50 p-4">
                    <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                        <div className="flex items-start gap-3">
                            <Loader2 size={20} className="mt-0.5 shrink-0 animate-spin text-blue-600" />
                            <div>
                                <p className="font-semibold text-blue-900">Scraper is currently running</p>
                                <p className="mt-0.5 text-sm text-blue-800">
                                    Started {formatDateTime(status?.started_at)} · Elapsed {formatDuration(status?.elapsed_seconds)}
                                    {status?.progress?.current_page
                                        ? ` · Page ${status.progress.current_page}${status.progress.total_pages ? ` of ${status.progress.total_pages}` : ''}`
                                        : ''}
                                </p>
                                {status?.progress?.stage && (
                                    <p className="mt-1 line-clamp-1 font-mono text-xs text-blue-700">{status.progress.stage}</p>
                                )}
                                {progressPercent !== null && (
                                    <div className="mt-2 h-1.5 w-full max-w-md overflow-hidden rounded-full bg-blue-200">
                                        <div className="h-full rounded-full bg-blue-600 transition-all" style={{ width: `${progressPercent}%` }} />
                                    </div>
                                )}
                                <p className="mt-1 text-xs text-blue-700">Duplicate runs are blocked until this run finishes or is aborted.</p>
                            </div>
                        </div>
                        <button type="button" onClick={() => void abortRun()} className={`${buttonBase} shrink-0 border-rose-300 bg-white text-rose-700 hover:bg-rose-50`}>
                            <Square size={14} />
                            Abort
                        </button>
                    </div>
                </div>
            )}

            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
                <div className="rounded-xl border border-slate-200 bg-white p-4">
                    <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Total universities</p>
                    <p className="mt-1 text-2xl font-bold text-slate-900">{totalAll.toLocaleString()}</p>
                    <p className="mt-0.5 text-xs text-slate-500">Last data sync {formatDateTime(listUpdatedAt)}</p>
                </div>
                <div className="rounded-xl border border-slate-200 bg-white p-4">
                    <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Matching current filters</p>
                    <p className="mt-1 text-2xl font-bold text-slate-900">{totalItems.toLocaleString()}</p>
                    <p className="mt-0.5 text-xs text-slate-500">{search || countryFilter ? 'Search / country filter active' : 'No filters applied'}</p>
                </div>
                <div className="rounded-xl border border-slate-200 bg-white p-4">
                    <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Last scraper run</p>
                    <p className="mt-1 text-sm font-bold text-slate-900">
                        {status?.last_run_at ? formatDateTime(status.last_run_at) : scheduleSummary?.last_run_at ? formatDateTime(scheduleSummary.last_run_at) : 'Never run from this panel'}
                    </p>
                    <p className="mt-1 text-xs text-slate-500">
                        {lastStatus ? (
                            <span className={`inline-flex rounded-full border px-2 py-0.5 font-semibold ${STATUS_CLASSES[lastStatus] ?? STATUS_CLASSES.idle}`}>
                                {STATUS_LABELS[lastStatus] ?? lastStatus}
                            </span>
                        ) : 'No run recorded'}
                    </p>
                </div>
                <div className="rounded-xl border border-slate-200 bg-white p-4">
                    <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Automatic schedule</p>
                    <p className="mt-1 text-sm font-bold text-slate-900">
                        {scheduleSummary?.enabled ? scheduleSummary.cron : 'Disabled'}
                    </p>
                    <p className="mt-1 text-xs text-slate-500">
                        {scheduleSummary?.enabled ? `Next run ${formatDateTime(scheduleSummary.next_run_at)}` : 'Enable a cron schedule from the Schedule button'}
                    </p>
                </div>
            </div>

            <div className="rounded-xl border border-slate-200 bg-white">
                <div className="flex flex-col gap-2 border-b border-slate-200 p-3 lg:flex-row lg:items-center">
                    <div className="relative min-w-0 flex-1">
                        <Search size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400" />
                        <input
                            type="search"
                            value={searchInput}
                            onChange={(event) => setSearchInput(event.target.value)}
                            placeholder={kind === 'ranking' ? 'Search by university, country, rank, or website…' : 'Search by university name, country, or website…'}
                            className={`${inputBase} pl-9 pr-9`}
                            aria-label="Search universities"
                        />
                        {searchInput && (
                            <button
                                type="button"
                                onClick={() => setSearchInput('')}
                                className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-1 text-slate-400 hover:bg-slate-100 hover:text-slate-600"
                                aria-label="Clear search"
                            >
                                <X size={14} />
                            </button>
                        )}
                    </div>
                    <select
                        value={countryFilter}
                        onChange={(event) => setCountryFilter(event.target.value)}
                        className={`${inputBase} lg:max-w-[220px]`}
                        aria-label="Filter by country"
                    >
                        <option value="">All countries</option>
                        {countries.map((country) => (
                            <option key={country} value={country}>{country}</option>
                        ))}
                    </select>
                    {(searchInput || countryFilter) && (
                        <button type="button" onClick={clearFilters} className={`${buttonBase} border-slate-300 bg-white text-slate-600 hover:bg-slate-50`}>
                            <X size={14} />
                            Clear
                        </button>
                    )}
                    <button
                        type="button"
                        onClick={() => setReloadToken((value) => value + 1)}
                        className={`${buttonBase} border-slate-300 bg-white text-slate-700 hover:bg-slate-50`}
                        title="Reload the table"
                    >
                        <RefreshCw size={15} className={loading ? 'animate-spin' : ''} />
                        Refresh
                    </button>
                </div>

                {listError ? (
                    <div className="flex flex-col items-center justify-center gap-3 px-6 py-16 text-center">
                        <AlertTriangle size={32} className="text-amber-500" />
                        <div>
                            <p className="font-semibold text-slate-900">Could not load the QS {kind}</p>
                            <p className="mt-1 text-sm text-slate-600">{listError}</p>
                        </div>
                        <button type="button" onClick={() => setReloadToken((value) => value + 1)} className={`${buttonBase} border-slate-300 bg-white text-slate-700 hover:bg-slate-50`}>
                            <RefreshCw size={15} /> Retry
                        </button>
                    </div>
                ) : (
                    <div className="overflow-x-auto">
                        <table className="min-w-full divide-y divide-slate-200 text-sm">
                            <thead className="bg-slate-50">
                                <tr className="text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                                    <th className="w-16 px-4 py-3">Logo</th>
                                    <th className="px-3 py-3">
                                        <button type="button" onClick={() => toggleSort('name')} className="inline-flex items-center gap-1 hover:text-slate-800">
                                            University <span className="text-[10px]">{sortIndicator('name')}</span>
                                        </button>
                                    </th>
                                    <th className="px-3 py-3">
                                        <button type="button" onClick={() => toggleSort('rank')} className="inline-flex items-center gap-1 hover:text-slate-800">
                                            Rank <span className="text-[10px]">{sortIndicator('rank')}</span>
                                        </button>
                                    </th>
                                    <th className="px-3 py-3">
                                        <button type="button" onClick={() => toggleSort('score')} className="inline-flex items-center gap-1 hover:text-slate-800">
                                            Score <span className="text-[10px]">{sortIndicator('score')}</span>
                                        </button>
                                    </th>
                                    <th className="px-3 py-3">
                                        <button type="button" onClick={() => toggleSort('country')} className="inline-flex items-center gap-1 hover:text-slate-800">
                                            Country <span className="text-[10px]">{sortIndicator('country')}</span>
                                        </button>
                                    </th>
                                    <th className="px-3 py-3">Location</th>
                                    <th className="px-3 py-3">Website</th>
                                    <th className="w-24 px-3 py-3 text-right">Actions</th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-slate-100 bg-white">
                                {loading && items.length === 0 ? (
                                    Array.from({ length: 8 }).map((_, index) => (
                                        <tr key={`skeleton-${index}`} className="animate-pulse">
                                            <td className="px-4 py-3"><div className="h-10 w-10 rounded-lg bg-slate-200" /></td>
                                            <td className="px-3 py-3"><div className="h-4 w-48 rounded bg-slate-200" /></td>
                                            <td className="px-3 py-3"><div className="h-4 w-14 rounded bg-slate-200" /></td>
                                            <td className="px-3 py-3"><div className="h-4 w-10 rounded bg-slate-200" /></td>
                                            <td className="px-3 py-3"><div className="h-4 w-20 rounded bg-slate-200" /></td>
                                            <td className="px-3 py-3"><div className="h-4 w-32 rounded bg-slate-200" /></td>
                                            <td className="px-3 py-3"><div className="h-4 w-20 rounded bg-slate-200" /></td>
                                            <td className="px-3 py-3"><div className="ml-auto h-8 w-16 rounded bg-slate-200" /></td>
                                        </tr>
                                    ))
                                ) : items.length === 0 ? (
                                    <tr>
                                        <td colSpan={8}>
                                            <div className="flex flex-col items-center justify-center gap-2 px-6 py-16 text-center">
                                                <Search size={30} className="text-slate-300" />
                                                <p className="font-semibold text-slate-800">No universities found</p>
                                                <p className="text-sm text-slate-500">
                                                    {search || countryFilter ? 'Try a different search or clear the filters.' : 'Run the scraper to populate this table.'}
                                                </p>
                                                {(search || countryFilter) && (
                                                    <button type="button" onClick={clearFilters} className={`${buttonBase} mt-1 border-slate-300 bg-white text-slate-700 hover:bg-slate-50`}>
                                                        Clear filters
                                                    </button>
                                                )}
                                            </div>
                                        </td>
                                    </tr>
                                ) : (
                                    items.map((item) => (
                                        <tr key={item.id} className="hover:bg-slate-50">
                                            <td className="px-4 py-3">
                                                <LogoAvatar src={item.logo_path || item.logo_url} name={item.name} />
                                            </td>
                                            <td className="max-w-[300px] px-3 py-3">
                                                <div className="flex items-center gap-2">
                                                    <span className="truncate font-medium text-slate-900" title={item.name}>{item.name}</span>
                                                    {item.edited && (
                                                        <span className="shrink-0 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold uppercase text-amber-700" title={`Manually edited ${formatDateTime(item.updated_at)}`}>
                                                            Edited
                                                        </span>
                                                    )}
                                                </div>
                                                <p className="truncate text-xs text-slate-400" title={item.id}>{item.id}</p>
                                            </td>
                                            <td className="whitespace-nowrap px-3 py-3 font-semibold text-slate-800">{item.rank || '—'}</td>
                                            <td className="whitespace-nowrap px-3 py-3 text-slate-700">{item.score || '—'}</td>
                                            <td className="whitespace-nowrap px-3 py-3 text-slate-700">{item.country || '—'}</td>
                                            <td className="max-w-[220px] px-3 py-3">
                                                <span className="block truncate text-slate-600" title={item.location}>{item.location || '—'}</span>
                                            </td>
                                            <td className="px-3 py-3">
                                                {item.inner_url ? (
                                                    <a
                                                        href={item.inner_url}
                                                        target="_blank"
                                                        rel="noopener noreferrer"
                                                        className="inline-flex items-center gap-1 font-medium text-blue-600 hover:text-blue-800 hover:underline"
                                                    >
                                                        QS page <ExternalLink size={12} />
                                                    </a>
                                                ) : (
                                                    <span className="text-slate-400">—</span>
                                                )}
                                            </td>
                                            <td className="px-3 py-3">
                                                <div className="flex items-center justify-end gap-1">
                                                    <button
                                                        type="button"
                                                        onClick={() => openEdit(item)}
                                                        className="rounded-lg border border-slate-200 bg-white p-2 text-slate-600 transition hover:border-slate-300 hover:bg-slate-100 hover:text-slate-900"
                                                        title={`Edit ${item.name}`}
                                                        aria-label={`Edit ${item.name}`}
                                                    >
                                                        <Pencil size={14} />
                                                    </button>
                                                    <button
                                                        type="button"
                                                        onClick={() => {
                                                            setDeleteItem(item);
                                                            setDeleteError('');
                                                        }}
                                                        className="rounded-lg border border-rose-200 bg-white p-2 text-rose-600 transition hover:border-rose-300 hover:bg-rose-50"
                                                        title={`Delete ${item.name}`}
                                                        aria-label={`Delete ${item.name}`}
                                                    >
                                                        <Trash2 size={14} />
                                                    </button>
                                                </div>
                                            </td>
                                        </tr>
                                    ))
                                )}
                            </tbody>
                        </table>
                    </div>
                )}

                <div className="flex flex-col gap-2 border-t border-slate-200 px-4 py-3 text-sm text-slate-600 sm:flex-row sm:items-center sm:justify-between">
                    <span>
                        {totalItems === 0 ? 'No records' : `Showing ${startRecord.toLocaleString()}–${endRecord.toLocaleString()} of ${totalItems.toLocaleString()}`}
                        {loading && items.length > 0 ? ' · Updating…' : ''}
                    </span>
                    <div className="flex items-center gap-1">
                        <button
                            type="button"
                            onClick={() => setPage(1)}
                            disabled={page <= 1 || loading}
                            className="rounded border border-slate-200 bg-white p-1.5 text-slate-500 disabled:opacity-40"
                            aria-label="First page"
                        >
                            <ChevronsLeft size={15} />
                        </button>
                        <button
                            type="button"
                            onClick={() => setPage((value) => Math.max(1, value - 1))}
                            disabled={page <= 1 || loading}
                            className="rounded border border-slate-200 bg-white p-1.5 text-slate-500 disabled:opacity-40"
                            aria-label="Previous page"
                        >
                            <ChevronLeft size={15} />
                        </button>
                        {pages.map((pageNumber, index) =>
                            pageNumber === -1 ? (
                                <span key={`ellipsis-${index}`} className="px-1 text-slate-400">…</span>
                            ) : (
                                <button
                                    key={pageNumber}
                                    type="button"
                                    onClick={() => setPage(pageNumber)}
                                    disabled={loading}
                                    className={`min-w-[32px] rounded border px-2 py-1 text-xs font-semibold ${
                                        pageNumber === page
                                            ? 'border-transparent text-white'
                                            : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
                                    }`}
                                    style={pageNumber === page ? { backgroundColor: meta.accent } : undefined}
                                    aria-current={pageNumber === page ? 'page' : undefined}
                                >
                                    {pageNumber}
                                </button>
                            )
                        )}
                        <button
                            type="button"
                            onClick={() => setPage((value) => Math.min(totalPages || 1, value + 1))}
                            disabled={page >= totalPages || loading}
                            className="rounded border border-slate-200 bg-white p-1.5 text-slate-500 disabled:opacity-40"
                            aria-label="Next page"
                        >
                            <ChevronRight size={15} />
                        </button>
                        <button
                            type="button"
                            onClick={() => setPage(totalPages || 1)}
                            disabled={page >= totalPages || loading}
                            className="rounded border border-slate-200 bg-white p-1.5 text-slate-500 disabled:opacity-40"
                            aria-label="Last page"
                        >
                            <ChevronsRight size={15} />
                        </button>
                    </div>
                </div>
            </div>

            {editItem && (
                <div className="fixed inset-0 z-[150] flex items-center justify-center bg-slate-900/50 p-4" role="dialog" aria-modal="true" aria-labelledby="qs-edit-title" onMouseDown={(event) => { if (event.target === event.currentTarget) closeEdit(); }}>
                    <div className="max-h-[92vh] w-full max-w-3xl overflow-y-auto rounded-2xl bg-white shadow-2xl">
                        <div className="sticky top-0 z-10 flex items-start justify-between gap-3 border-b border-slate-200 bg-white px-5 py-4">
                            <div>
                                <h2 id="qs-edit-title" className="text-lg font-bold text-slate-900">Edit university</h2>
                                <p className="mt-0.5 text-xs text-slate-500">ID: <span className="font-mono">{editItem.id}</span> · Manual edits are preserved when the scraper reruns.</p>
                            </div>
                            <button type="button" onClick={closeEdit} disabled={saving} className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700" aria-label="Close edit dialog">
                                <X size={18} />
                            </button>
                        </div>

                        <div className="space-y-4 px-5 py-4">
                            <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
                                <div className="flex items-center gap-3">
                                    {currentLogo ? (
                                        <img
                                            src={currentLogo}
                                            alt="Selected logo preview"
                                            width={72}
                                            height={72}
                                            className="rounded-xl border border-slate-200 bg-white object-contain p-1"
                                            style={{ width: 72, height: 72 }}
                                            onError={(event) => { event.currentTarget.style.display = 'none'; }}
                                        />
                                    ) : (
                                        <div className="flex h-[72px] w-[72px] items-center justify-center rounded-xl border border-dashed border-slate-300 bg-slate-50 text-slate-400">
                                            <ImageOff size={26} />
                                        </div>
                                    )}
                                    <div>
                                        <p className="text-sm font-semibold text-slate-800">University logo</p>
                                        <p className="text-xs text-slate-500">JPG, PNG, WebP, or GIF. Max 5 MB.</p>
                                        <div className="mt-2 flex flex-wrap items-center gap-2">
                                            <label className={`${buttonBase} cursor-pointer border-slate-300 bg-white text-slate-700 hover:bg-slate-50`}>
                                                <Upload size={14} />
                                                {currentLogo ? 'Replace image' : 'Upload image'}
                                                <input
                                                    type="file"
                                                    accept="image/png,image/jpeg,image/webp,image/gif"
                                                    className="hidden"
                                                    onChange={handleLogoChange}
                                                    disabled={saving}
                                                />
                                            </label>
                                            {(editForm.logo_path || editForm.logo_url || logoFile) && !removeLogo && (
                                                <button
                                                    type="button"
                                                    onClick={() => {
                                                        setLogoFile(null);
                                                        setRemoveLogo(true);
                                                    }}
                                                    disabled={saving}
                                                    className="text-xs font-semibold text-rose-600 hover:text-rose-800"
                                                >
                                                    Remove logo
                                                </button>
                                            )}
                                            {removeLogo && (
                                                <button
                                                    type="button"
                                                    onClick={() => setRemoveLogo(false)}
                                                    disabled={saving}
                                                    className="text-xs font-semibold text-slate-500 hover:text-slate-800"
                                                >
                                                    Undo remove
                                                </button>
                                            )}
                                        </div>
                                    </div>
                                </div>
                                {logoFile && (
                                    <p className="rounded-lg bg-slate-50 px-3 py-2 text-xs text-slate-500 sm:ml-auto">
                                        New image selected: <span className="font-medium text-slate-700">{logoFile.name}</span>
                                    </p>
                                )}
                            </div>

                            <div className="grid gap-3 sm:grid-cols-2">
                                <label className="sm:col-span-2">
                                    <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">University name *</span>
                                    <input
                                        className={inputBase}
                                        value={editForm.name}
                                        onChange={(event) => setEditForm((form) => ({ ...form, name: event.target.value }))}
                                        disabled={saving}
                                        maxLength={300}
                                        required
                                    />
                                </label>
                                <label>
                                    <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">Rank</span>
                                    <input
                                        className={inputBase}
                                        value={editForm.rank}
                                        onChange={(event) => setEditForm((form) => ({ ...form, rank: event.target.value }))}
                                        placeholder="45 or 1201-1400"
                                        disabled={saving}
                                    />
                                </label>
                                <label>
                                    <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">Overall score</span>
                                    <input
                                        className={inputBase}
                                        value={editForm.score}
                                        onChange={(event) => setEditForm((form) => ({ ...form, score: event.target.value }))}
                                        placeholder="0–100 or n/a"
                                        disabled={saving}
                                    />
                                </label>
                                <label>
                                    <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">Country</span>
                                    <input
                                        className={inputBase}
                                        value={editForm.country}
                                        onChange={(event) => setEditForm((form) => ({ ...form, country: event.target.value }))}
                                        placeholder="Derived from location if left empty"
                                        disabled={saving}
                                        maxLength={120}
                                    />
                                </label>
                                <label>
                                    <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">Location</span>
                                    <input
                                        className={inputBase}
                                        value={editForm.location}
                                        onChange={(event) => setEditForm((form) => ({ ...form, location: event.target.value }))}
                                        placeholder="City, Country"
                                        disabled={saving}
                                        maxLength={300}
                                    />
                                </label>
                                <label className="sm:col-span-2">
                                    <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">Website / QS inner URL</span>
                                    <input
                                        className={inputBase}
                                        value={editForm.inner_url}
                                        onChange={(event) => setEditForm((form) => ({ ...form, inner_url: event.target.value }))}
                                        placeholder="https://www.topuniversities.com/universities/…"
                                        disabled={saving}
                                        type="url"
                                    />
                                </label>
                                <label className="sm:col-span-2">
                                    <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">Logo path (site-relative)</span>
                                    <input
                                        className={inputBase}
                                        value={editForm.logo_path}
                                        onChange={(event) => setEditForm((form) => ({ ...form, logo_path: event.target.value, logo_url: '' }))}
                                        placeholder="/images/qs-universities/example.jpg"
                                        disabled={saving || removeLogo}
                                    />
                                    <span className="mt-1 block text-xs text-slate-400">Uploading an image fills this automatically. You can also point to a file already in the public folder.</span>
                                </label>
                            </div>

                            {formError && (
                                <div role="alert" className="flex items-start gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">
                                    <AlertTriangle size={16} className="mt-0.5 shrink-0" />
                                    <span>{formError}</span>
                                </div>
                            )}
                        </div>

                        <div className="sticky bottom-0 flex items-center justify-end gap-2 border-t border-slate-200 bg-slate-50 px-5 py-3">
                            <button type="button" onClick={closeEdit} disabled={saving} className={`${buttonBase} border-slate-300 bg-white text-slate-700 hover:bg-slate-100`}>
                                Cancel
                            </button>
                            <button
                                type="button"
                                onClick={() => void saveEdit()}
                                disabled={saving}
                                className={`${buttonBase} border-transparent text-white`}
                                style={{ backgroundColor: meta.accent }}
                            >
                                {saving ? <Loader2 size={15} className="animate-spin" /> : <CheckCircle2 size={15} />}
                                {saving ? 'Saving…' : 'Save changes'}
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {deleteItem && (
                <div className="fixed inset-0 z-[150] flex items-center justify-center bg-slate-900/50 p-4" role="dialog" aria-modal="true" aria-labelledby="qs-delete-title">
                    <div className="w-full max-w-md rounded-2xl bg-white p-5 shadow-2xl">
                        <div className="flex items-start gap-3">
                            <div className="rounded-full bg-rose-100 p-2 text-rose-600">
                                <Trash2 size={20} />
                            </div>
                            <div className="min-w-0">
                                <h2 id="qs-delete-title" className="text-lg font-bold text-slate-900">Delete university?</h2>
                                <p className="mt-1 break-words text-sm text-slate-600">
                                    <span className="font-semibold text-slate-900">{deleteItem.name}</span> will be removed from the admin {kind}. The scraper will not re-add it on the next run.
                                </p>
                            </div>
                        </div>
                        {deleteError && (
                            <p role="alert" className="mt-3 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">{deleteError}</p>
                        )}
                        <div className="mt-5 flex items-center justify-end gap-2">
                            <button type="button" onClick={() => setDeleteItem(null)} disabled={deleting} className={`${buttonBase} border-slate-300 bg-white text-slate-700 hover:bg-slate-100`}>
                                Cancel
                            </button>
                            <button type="button" onClick={() => void confirmDelete()} disabled={deleting} className={`${buttonBase} border-transparent bg-rose-600 text-white hover:bg-rose-700`}>
                                {deleting ? <Loader2 size={15} className="animate-spin" /> : <Trash2 size={15} />}
                                {deleting ? 'Deleting…' : 'Delete'}
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {scheduleOpen && (
                <div className="fixed inset-0 z-[150] flex items-center justify-center bg-slate-900/50 p-4" role="dialog" aria-modal="true" aria-labelledby="qs-schedule-title">
                    <div className="w-full max-w-xl rounded-2xl bg-white shadow-2xl">
                        <div className="flex items-start justify-between gap-3 border-b border-slate-200 px-5 py-4">
                            <div>
                                <h2 id="qs-schedule-title" className="text-lg font-bold text-slate-900">Scraper schedule</h2>
                                <p className="mt-0.5 text-xs text-slate-500">Automatically rerun the {meta.noun} scraper on a cron schedule.</p>
                            </div>
                            <button type="button" onClick={() => setScheduleOpen(false)} className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700" aria-label="Close schedule dialog">
                                <X size={18} />
                            </button>
                        </div>

                        <div className="space-y-4 px-5 py-4">
                            {scheduleLoading ? (
                                <div className="flex items-center justify-center py-10 text-slate-500">
                                    <Loader2 size={22} className="animate-spin" />
                                </div>
                            ) : (
                                <>
                                    <label className="flex items-center justify-between gap-4 rounded-xl border border-slate-200 p-3">
                                        <span>
                                            <span className="block text-sm font-semibold text-slate-800">Enable automatic runs</span>
                                            <span className="mt-0.5 block text-xs text-slate-500">The scheduler checks every 30 seconds and skips duplicate runs.</span>
                                        </span>
                                        <input
                                            type="checkbox"
                                            className="h-5 w-5 accent-current"
                                            style={{ accentColor: meta.accent }}
                                            checked={scheduleEnabled}
                                            onChange={(event) => setScheduleEnabled(event.target.checked)}
                                        />
                                    </label>

                                    <label className="block">
                                        <span className="mb-1 block text-xs font-semibold uppercase tracking-wide text-slate-500">Cron expression</span>
                                        <input
                                            className={`${inputBase} font-mono`}
                                            value={scheduleCron}
                                            onChange={(event) => setScheduleCron(event.target.value)}
                                            placeholder="0 2 * * *"
                                            disabled={!scheduleEnabled}
                                        />
                                        <span className="mt-1 block text-xs text-slate-400">Five fields: minute hour day-of-month month day-of-week. Timezone: {scheduleTimezone || 'server local time'}.</span>
                                    </label>

                                    <div className="flex flex-wrap gap-1.5">
                                        {[
                                            { label: 'Daily 02:00', value: '0 2 * * *' },
                                            { label: 'Every 6 hours', value: '0 */6 * * *' },
                                            { label: 'Weekly Sun 03:00', value: '0 3 * * 0' },
                                            { label: 'Every 30 minutes', value: '*/30 * * * *' },
                                        ].map((preset) => (
                                            <button
                                                key={preset.value}
                                                type="button"
                                                onClick={() => {
                                                    setScheduleCron(preset.value);
                                                    setScheduleEnabled(true);
                                                }}
                                                className="rounded-full border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs font-medium text-slate-600 hover:bg-slate-100"
                                            >
                                                {preset.label}
                                            </button>
                                        ))}
                                    </div>

                                    <dl className="grid gap-2 rounded-xl bg-slate-50 p-3 text-sm sm:grid-cols-2">
                                        <div>
                                            <dt className="text-xs font-semibold uppercase tracking-wide text-slate-500">Last run</dt>
                                            <dd className="mt-0.5 text-slate-800">{formatDateTime(scheduleDetails?.last_run_at || scheduleSummary?.last_run_at)}</dd>
                                        </div>
                                        <div>
                                            <dt className="text-xs font-semibold uppercase tracking-wide text-slate-500">Next run</dt>
                                            <dd className="mt-0.5 text-slate-800">{scheduleEnabled ? formatDateTime(scheduleDetails?.next_run_at || scheduleSummary?.next_run_at) : 'Disabled'}</dd>
                                        </div>
                                        <div>
                                            <dt className="text-xs font-semibold uppercase tracking-wide text-slate-500">Last status</dt>
                                            <dd className="mt-0.5">
                                                {scheduleDetails?.last_status ? (
                                                    <span className={`inline-flex rounded-full border px-2 py-0.5 text-xs font-semibold ${STATUS_CLASSES[scheduleDetails.last_status] ?? STATUS_CLASSES.idle}`}>
                                                        {STATUS_LABELS[scheduleDetails.last_status] ?? scheduleDetails.last_status}
                                                    </span>
                                                ) : '—'}
                                            </dd>
                                        </div>
                                        <div>
                                            <dt className="text-xs font-semibold uppercase tracking-wide text-slate-500">Run timeout</dt>
                                            <dd className="mt-0.5 text-slate-800">{status?.timeout_minutes ?? '—'} minutes</dd>
                                        </div>
                                    </dl>

                                    {scheduleError && (
                                        <div role="alert" className="flex items-start gap-2 rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">
                                            <AlertTriangle size={16} className="mt-0.5 shrink-0" />
                                            <span>{scheduleError}</span>
                                        </div>
                                    )}
                                </>
                            )}
                        </div>

                        <div className="flex items-center justify-end gap-2 border-t border-slate-200 bg-slate-50 px-5 py-3">
                            <button type="button" onClick={() => setScheduleOpen(false)} disabled={scheduleSaving} className={`${buttonBase} border-slate-300 bg-white text-slate-700 hover:bg-slate-100`}>
                                Close
                            </button>
                            <button
                                type="button"
                                onClick={() => void saveSchedule()}
                                disabled={scheduleSaving || scheduleLoading}
                                className={`${buttonBase} border-transparent text-white`}
                                style={{ backgroundColor: meta.accent }}
                            >
                                {scheduleSaving ? <Loader2 size={15} className="animate-spin" /> : <CalendarClock size={15} />}
                                {scheduleSaving ? 'Saving…' : 'Save schedule'}
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {logsOpen && (
                <div className="fixed inset-0 z-[150] flex items-center justify-center bg-slate-900/50 p-4" role="dialog" aria-modal="true" aria-labelledby="qs-logs-title">
                    <div className="flex max-h-[88vh] w-full max-w-4xl flex-col rounded-2xl bg-white shadow-2xl">
                        <div className="flex items-start justify-between gap-3 border-b border-slate-200 px-5 py-4">
                            <div className="min-w-0">
                                <h2 id="qs-logs-title" className="text-lg font-bold text-slate-900">Scraper logs</h2>
                                <p className="mt-0.5 truncate font-mono text-xs text-slate-500">{logFile || 'Waiting for the first run…'}</p>
                            </div>
                            <div className="flex items-center gap-2">
                                <button type="button" onClick={() => void fetchLogs()} disabled={logsLoading} className={`${buttonBase} border-slate-300 bg-white text-slate-700 hover:bg-slate-50`}>
                                    <RefreshCw size={14} className={logsLoading ? 'animate-spin' : ''} />
                                    Refresh
                                </button>
                                <button type="button" onClick={() => setLogsOpen(false)} className="rounded-lg p-1.5 text-slate-400 hover:bg-slate-100 hover:text-slate-700" aria-label="Close logs dialog">
                                    <X size={18} />
                                </button>
                            </div>
                        </div>
                        <div className="min-h-[320px] flex-1 overflow-hidden p-4">
                            {logsError ? (
                                <div role="alert" className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-sm text-rose-700">{logsError}</div>
                            ) : (
                                <pre ref={logsEndRef} className="h-[55vh] overflow-auto rounded-xl bg-slate-950 p-4 font-mono text-xs leading-5 text-slate-200">
                                    {logLines.length > 0 ? logLines.join('\n') : 'No logs yet. Start a run to see output here.'}
                                </pre>
                            )}
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
