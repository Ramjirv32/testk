'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import {
    AlertTriangle,
    CheckCircle2,
    Download,
    Loader2,
    LogIn,
    Play,
    RefreshCw,
    ScrollText,
    Square,
} from 'lucide-react';
import { API_URL } from '@/lib/config';
import { useAuth } from '@/contexts/AuthContext';

const ENGINE_API = `${API_URL}/api/qs-engine`;

type QSTier = 0 | 1 | 2 | 3;
type QSKind = 'ranking' | 'directory';

interface EngineStatus {
    running: boolean;
    kind?: string;
    tier?: number;
    force?: boolean;
    year?: number;
    args?: string[];
    log_path?: string;
    result_path?: string;
    started_at?: string;
    finished_at?: string;
    exit_code?: number;
    last_error?: string;
}

interface ArtifactMeta {
    dataset?: string;
    year?: number;
    total?: number;
    total_scraped?: number;
    pages?: number;
    tiers?: Record<string, number>;
}

export default function QSEnginePanel({ kind = 'ranking' as QSKind }: { kind?: QSKind }) {
    const { token, login } = useAuth();

    // Local admin-login form (in case the admin is not signed in yet).
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [loginBusy, setLoginBusy] = useState(false);
    const [loginError, setLoginError] = useState('');

    // Scrape options
    const [tier, setTier] = useState<QSTier>(0);
    const [force, setForce] = useState(false);

    // Run status
    const [status, setStatus] = useState<EngineStatus | null>(null);
    const [meta, setMeta] = useState<ArtifactMeta | null>(null);
    const [resultYear, setResultYear] = useState<number | null>(null);
    const [error, setError] = useState('');
    const [actionBusy, setActionBusy] = useState(false);
    const [logsOpen, setLogsOpen] = useState(false);
    const [logs, setLogs] = useState<string[]>([]);
    const [logsError, setLogsError] = useState('');
    const [logsBusy, setLogsBusy] = useState(false);
    const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);

    // Session rides on the HttpOnly cookie — no Authorization header needed.
    const authHeaders = useCallback(
        () => ({ 'Content-Type': 'application/json' }),
        [],
    );

    const fetchStatus = useCallback(async () => {
        if (!token) return;
        try {
            const res = await fetch(`${ENGINE_API}/status`, {
                credentials: 'include', headers: authHeaders() });
            if (res.ok) {
                const data = (await res.json()) as EngineStatus;
                setStatus(data);
            }
        } catch {
            /* backend may be down */
        }
    }, [token, authHeaders]);

    const fetchMeta = useCallback(async () => {
        if (!token) return;
        try {
            const res = await fetch(`${ENGINE_API}/result-meta?kind=${kind}`, {
                credentials: 'include', headers: authHeaders() });
            if (res.ok) {
                const data = (await res.json()) as ArtifactMeta & { year?: number };
                setMeta(data);
                if (typeof data.year === 'number') setResultYear(data.year);
            }
        } catch {
            /* ignore */
        }
    }, [token, authHeaders, kind]);

    // Poll status while running (and once on mount).
    useEffect(() => {
        fetchStatus();
        fetchMeta();
    }, [fetchStatus, fetchMeta]);

    useEffect(() => {
        if (pollRef.current) {
            clearInterval(pollRef.current);
            pollRef.current = null;
        }
        if (status?.running) {
            pollRef.current = setInterval(fetchStatus, 3000);
        }
        return () => {
            if (pollRef.current) clearInterval(pollRef.current);
        };
    }, [status?.running, fetchStatus]);

    // Refresh meta when a run finishes.
    useEffect(() => {
        if (status && !status.running && status.finished_at) fetchMeta();
    }, [status, fetchMeta]);

    const handleLogin = async () => {
        setLoginBusy(true);
        setLoginError('');
        try {
            await login(email, password);
        } catch (err) {
            setLoginError(err instanceof Error ? err.message : 'Login failed');
        } finally {
            setLoginBusy(false);
        }
    };

    const startRun = async () => {
        if (!token) return;
        setActionBusy(true);
        setError('');
        try {
            const body: Record<string, unknown> = { kind, tier, force };
            const res = await fetch(`${ENGINE_API}/run`, {
                credentials: 'include',
                method: 'POST',
                headers: authHeaders(),
                body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => ({}));
            if (res.status === 401 || res.status === 403) {
                setError('Admin access required — log in with an admin account first.');
                return;
            }
            if (res.status === 409) {
                setStatus(data as EngineStatus);
                setError('A scrape is already running. Wait for it or abort it first.');
                return;
            }
            if (!res.ok) {
                setError(typeof data?.error === 'string' ? data.error : `Run failed (${res.status})`);
                return;
            }
            setStatus(data as EngineStatus);
        } catch {
            setError('Could not reach the Go engine.');
        } finally {
            setActionBusy(false);
        }
    };

    const abortRun = async () => {
        if (!token) return;
        setActionBusy(true);
        try {
            const res = await fetch(`${ENGINE_API}/abort`, {
                credentials: 'include', method: 'POST', headers: authHeaders() });
            if (res.ok) {
                setStatus((await res.json()) as EngineStatus);
            } else {
                const body = await res.json().catch(() => null);
                setError(body?.error || 'The engine could not abort the run. Please try again.');
            }
        } catch {
            setError('Could not reach the engine. Please check your connection.');
        } finally {
            setActionBusy(false);
        }
    };

    const openLogs = async () => {
        setLogsOpen(true);
        setLogsBusy(true);
        setLogsError('');
        try {
            const res = await fetch(`${ENGINE_API}/logs?lines=200`, { credentials: 'include' });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setLogsError(body?.error || 'Could not load logs.'); return; }
            setLogs(Array.isArray(body?.lines) ? body.lines : []);
        } catch {
            setLogsError('Could not reach the engine service.');
        } finally {
            setLogsBusy(false);
        }
    };

    const downloadResult = async () => {
        if (!token) return;
        let res: Response;
        try {
            res = await fetch(`${ENGINE_API}/result?kind=${kind}`, {
                    credentials: 'include', headers: authHeaders() });
        } catch {
            setError('Could not reach the engine. Please check your connection.');
            return;
        }
        if (!res.ok) {
            setError('No saved artifact to download.');
            return;
        }
        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        const a = document.createElement('a');
        a.href = url;
        a.download = `qs-${kind}.json`;
        a.click();
        URL.revokeObjectURL(url);
    };

    // ── render ──────────────────────────────────────────────────────────
    if (!token) {
        return (
            <div className="rounded-xl border border-slate-200 bg-white p-6 shadow-sm">
                <h2 className="text-lg font-semibold text-slate-900">QS Scraper Engine — Admin Login</h2>
                <p className="mt-1 text-sm text-slate-500">
                    Sign in with the admin account to control the QS scraper through the Go engine.
                </p>
                <div className="mt-4 grid gap-3 sm:max-w-md">
                    <input
                        type="email"
                        value={email}
                        onChange={(e) => setEmail(e.target.value)}
                        placeholder="Admin email"
                        className="w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                    />
                    <input
                        type="password"
                        value={password}
                        onChange={(e) => setPassword(e.target.value)}
                        placeholder="Password"
                        className="w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                    />
                    {loginError && (
                        <div className="flex items-center gap-2 text-sm text-red-600">
                            <AlertTriangle className="h-4 w-4" /> {loginError}
                        </div>
                    )}
                    <button
                        onClick={handleLogin}
                        disabled={loginBusy}
                        className="inline-flex w-fit items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700 disabled:opacity-50"
                    >
                        {loginBusy ? <Loader2 className="h-4 w-4 animate-spin" /> : <LogIn className="h-4 w-4" />}
                        Sign in
                    </button>
                </div>
            </div>
        );
    }

    const running = !!status?.running;

    return (
        <div className="rounded-xl border border-slate-200 bg-white p-6 shadow-sm">
            <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                    <h2 className="text-lg font-semibold text-slate-900">
                        QS Scraper Engine — {kind === 'ranking' ? 'World Rankings' : 'University Directory'}
                    </h2>
                    <p className="mt-1 text-sm text-slate-500">
                        On-demand scrape via the Go engine. Pick a tier, force re-scrape, or reuse the saved yearly JSON.
                    </p>
                </div>
                <button
                    onClick={() => { fetchStatus(); fetchMeta(); }}
                    className="inline-flex items-center gap-1.5 rounded-md border border-slate-300 px-2.5 py-1.5 text-xs text-slate-600 hover:bg-slate-50"
                >
                    <RefreshCw className="h-3.5 w-3.5" /> Refresh
                </button>
            </div>

            {/* Options */}
            <div className="mt-5 grid gap-4 sm:grid-cols-2 lg:grid-cols-5">
                <div>
                    <label className="mb-1 block text-xs font-medium text-slate-600">Extraction tier</label>
                    <select
                        value={tier}
                        onChange={(e) => setTier(Number(e.target.value) as QSTier)}
                        disabled={running}
                        className="w-full rounded-md border border-slate-300 px-3 py-2 text-sm"
                    >
                        <option value={0}>Cascade (1 → 2 → 3)</option>
                        <option value={1}>Tier 1 — JSON-LD</option>
                        <option value={2}>Tier 2 — CSS / DOM</option>
                        <option value={3}>Tier 3 — LLM (OmniRoute)</option>
                    </select>
                </div>
                <div className="flex items-end">
                    <label className="flex items-center gap-2 rounded-md border border-slate-300 px-3 py-2 text-sm">
                        <input
                            type="checkbox"
                            checked={force}
                            onChange={(e) => setForce(e.target.checked)}
                            disabled={running}
                        />
                        Force re-scrape
                    </label>
                </div>
                <div className="flex items-end gap-2">
                    {running ? (
                        <button
                            onClick={abortRun}
                            disabled={actionBusy}
                            className="inline-flex items-center gap-2 rounded-md bg-red-600 px-4 py-2 text-sm font-medium text-white hover:bg-red-700 disabled:opacity-50"
                        >
                            <Square className="h-4 w-4" /> Abort
                        </button>
                    ) : (
                        <button
                            onClick={startRun}
                            disabled={actionBusy}
                            className="inline-flex items-center gap-2 rounded-md bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-700 disabled:opacity-50"
                        >
                            {actionBusy ? <Loader2 className="h-4 w-4 animate-spin" /> : <Play className="h-4 w-4" />}
                            Run scrape
                        </button>
                    )}
                    <button
                        onClick={downloadResult}
                        className="inline-flex items-center gap-2 rounded-md border border-slate-300 px-3 py-2 text-sm text-slate-700 hover:bg-slate-50"
                        title="Download saved JSON"
                    >
                        <Download className="h-4 w-4" />
                    </button>
                    <button
                        onClick={() => void openLogs()}
                        className="inline-flex items-center gap-2 rounded-md border border-slate-300 px-3 py-2 text-sm text-slate-700 hover:bg-slate-50"
                        title="View the last 200 scraper log lines"
                    >
                        <ScrollText className="h-4 w-4" /> Logs
                    </button>
                </div>
            </div>

            {error && (
                <div className="mt-4 flex items-center gap-2 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-800">
                    <AlertTriangle className="h-4 w-4" /> {error}
                </div>
            )}

            {/* Status */}
            {status && (status.kind || status.running) && (
                <div className="mt-4 rounded-lg border border-slate-200 bg-slate-50 p-4">
                    <div className="flex flex-wrap items-center gap-x-5 gap-y-1 text-sm">
                        <span className="inline-flex items-center gap-1.5 font-medium">
                            {running ? (
                                <Loader2 className="h-4 w-4 animate-spin text-indigo-600" />
                            ) : status.exit_code === 0 ? (
                                <CheckCircle2 className="h-4 w-4 text-green-600" />
                            ) : (
                                <AlertTriangle className="h-4 w-4 text-red-500" />
                            )}
                            {running ? 'Running' : status.exit_code === 0 ? 'Completed' : 'Finished'}
                        </span>
                        {status.args && status.args.length > 0 && (
                            <code className="rounded bg-white px-2 py-0.5 text-xs text-slate-600">
                                go run . {status.args.join(' ')}
                            </code>
                        )}
                        {status.started_at && <span className="text-xs text-slate-500">started {new Date(status.started_at).toLocaleString()}</span>}
                        {status.finished_at && <span className="text-xs text-slate-500">finished {new Date(status.finished_at).toLocaleString()}</span>}
                    </div>
                    {status.last_error && <p className="mt-2 text-sm text-red-600">{status.last_error}</p>}
                    {status.result_path && (
                        <p className="mt-2 flex items-center gap-1.5 text-xs text-slate-500">
                            <ScrollText className="h-3.5 w-3.5" /> {status.result_path}
                        </p>
                    )}
                </div>
            )}

            {/* Latest artifact meta */}
            {meta && (
                <div className="mt-4 rounded-lg border border-slate-200 p-4 text-sm">
                    <div className="mb-1 text-xs font-semibold uppercase tracking-wide text-slate-500">
                        Saved artifact{resultYear ? ` — ${resultYear}` : ''}
                    </div>
                    <div className="flex flex-wrap gap-x-6 gap-y-1 text-slate-700">
                        {typeof meta.total_scraped === 'number' && <span>{meta.total_scraped} / {meta.total} entries</span>}
                        {typeof meta.pages === 'number' && <span>{meta.pages} pages</span>}
                        {meta.tiers && (
                            <span className="text-xs text-slate-500">
                                tiers: {Object.entries(meta.tiers).filter(([k]) => k.startsWith('final_')).map(([k, v]) => `${k.replace('final_', '')}:${v}`).join(' ')}
                            </span>
                        )}
                    </div>
                </div>
            )}
            {logsOpen && (
                <div className="fixed inset-0 z-[2000] flex items-start justify-center bg-slate-900/50 p-4" onClick={() => setLogsOpen(false)}>
                    <div className="mt-10 w-full max-w-4xl rounded-lg bg-white shadow-xl" onClick={(e) => e.stopPropagation()}>
                        <div className="flex items-center justify-between border-b px-4 py-3">
                            <h3 className="text-sm font-semibold text-slate-800">Scraper logs</h3>
                            <div className="flex items-center gap-2">
                                <button onClick={() => void openLogs()} className="rounded border border-slate-300 px-2 py-1 text-xs text-slate-700 hover:bg-slate-50" disabled={logsBusy}>
                                    {logsBusy ? 'Loading…' : 'Refresh'}
                                </button>
                                <button onClick={() => setLogsOpen(false)} className="rounded border border-slate-300 px-2 py-1 text-xs text-slate-700 hover:bg-slate-50">Close</button>
                            </div>
                        </div>
                        <div className="max-h-[60vh] overflow-auto bg-slate-950 p-3 text-xs text-slate-100">
                            {logsError ? (
                                <div className="text-amber-300">{logsError}</div>
                            ) : logs.length === 0 ? (
                                <div className="text-slate-400">{logsBusy ? 'Loading logs…' : 'No log lines yet. Run a scrape first.'}</div>
                            ) : (
                                <pre className="whitespace-pre-wrap">{logs.join('\n')}</pre>
                            )}
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
