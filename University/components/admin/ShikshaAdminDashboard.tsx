'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import { CalendarClock, Download, ExternalLink, Eye, Loader2, Play, RefreshCw, ScrollText, Square, XCircle } from 'lucide-react';
import { SCRAPER_API_URL } from '@/lib/config';
import { formatAdminDateTime } from '@/lib/admin-time';

const API = `${SCRAPER_API_URL}/api/admin/scrapers/shiksha`;
type Stage = 'full' | 'links' | 'download' | 'extract';
type Tier = 'all' | '1' | '2' | '3';

interface ShikshaRecord {
    id: string;
    college_name: string;
    slug: string;
    year: string;
    overview_url: string;
    status: string;
    links_status: string;
    download_status: string;
    extract_status: string;
    requested_stage?: string;
    requested_tier?: string;
    extraction_tier?: string;
    pages_crawled?: number;
    updated_at?: string;
    last_run_at?: string;
    last_error?: string;
}

interface ListResponse {
    page: number;
    per_page: number;
    total_items: number;
    total_all: number;
    total_pages: number;
    items: ShikshaRecord[];
}

interface FileEntry {
    name: string;
    size_bytes: number;
    modified_at: string;
}

interface ResultFiles {
    record: ShikshaRecord;
    links: { section: string; url: string }[];
    html: FileEntry[];
    txt: FileEntry[];
    data: FileEntry[];
}

interface Schedule {
    enabled: boolean;
    cron: string;
    target: string;
    stage: Stage;
    tier: Tier;
    provider?: string;
    model?: string;
    last_run_at?: string;
    last_status?: string;
    next_run_at?: string;
}

interface JobStatus {
    running: boolean;
    last_status: string;
    last_run_at?: string;
    last_error: string;
    elapsed_seconds: number;
    aborting: boolean;
    stage: string;
    tier: string;
    target: string;
    progress?: { current_target: number; total_targets: number; stage: string };
    schedule?: Schedule;
}

const defaultSchedule: Schedule = { enabled: false, cron: '0 3 * * *', target: 'all_tracked', stage: 'full', tier: 'all' };

async function request<T>(path: string, init?: RequestInit): Promise<T> {
    const response = await fetch(`${API}${path}`, { ...init, headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) } });
    const data = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(data.error || data.message || `Request failed (${response.status})`);
    return data as T;
}

function formatTime(value?: string) {
    return formatAdminDateTime(value);
}

function StageBadge({ label, status }: { label: string; status: string }) {
    const done = status === 'completed';
    return <span className={`rounded-full border px-2 py-1 text-xs font-semibold ${done ? 'border-emerald-200 bg-emerald-50 text-emerald-700' : 'border-slate-200 bg-slate-50 text-slate-500'}`}>{done ? '✓' : '○'} {label}</span>;
}

export default function ShikshaAdminDashboard() {
    const [list, setList] = useState<ListResponse>({ page: 1, per_page: 25, total_items: 0, total_all: 0, total_pages: 1, items: [] });
    const [job, setJob] = useState<JobStatus | null>(null);
    const [schedule, setSchedule] = useState<Schedule>(defaultSchedule);
    const [search, setSearch] = useState('');
    const [statusFilter, setStatusFilter] = useState('');
    const [stageFilter, setStageFilter] = useState('');
    const [page, setPage] = useState(1);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');
    const [logs, setLogs] = useState<string[]>([]);
    const [logsLoading, setLogsLoading] = useState(false);
    const [showRun, setShowRun] = useState(false);
    const [showSchedule, setShowSchedule] = useState(false);
    const [showLogs, setShowLogs] = useState(false);
    const [runStage, setRunStage] = useState<Stage>('full');
    const [runTier, setRunTier] = useState<Tier>('all');
    const [runTarget, setRunTarget] = useState<'all_tracked' | 'selected'>('all_tracked');
    const [selectedCollege, setSelectedCollege] = useState('');
    const [saving, setSaving] = useState(false);
    const [detail, setDetail] = useState<ResultFiles | null>(null);
    const [detailId, setDetailId] = useState('');
    const [viewing, setViewing] = useState<{ group: string; name: string; text: string; loading: boolean; error?: string } | null>(null);

    const loadList = useCallback(async () => {
        setLoading(true);
        try {
            const params = new URLSearchParams({ page: String(page), limit: '25' });
            if (search.trim()) params.set('search', search.trim());
            if (statusFilter) params.set('status', statusFilter);
            if (stageFilter) params.set('stage', stageFilter);
            setList(await request<ListResponse>(`/list?${params.toString()}`));
            setError('');
        } catch (err) {
            setError(err instanceof Error ? err.message : 'Could not load Shiksha results.');
        } finally {
            setLoading(false);
        }
    }, [page, search, statusFilter, stageFilter]);

    const loadStatus = useCallback(async () => {
        try {
            const result = await request<JobStatus>('/status');
            setJob(result);
            if (result.schedule) setSchedule(result.schedule);
            return result;
        } catch (err) {
            setError(err instanceof Error ? err.message : 'Could not load Shiksha status.');
            return null;
        }
    }, []);

    useEffect(() => { void loadList(); }, [loadList]);
    useEffect(() => {
        void loadStatus();
        const timer = window.setInterval(() => { void loadStatus(); }, job?.running ? 5000 : 30000);
        return () => window.clearInterval(timer);
    }, [loadStatus, job?.running]);
    useEffect(() => {
        if (!job || job.running) return;
        if (job.last_status === 'completed') void loadList();
    }, [job, loadList]);

    const counts = useMemo(() => ({
        completed: list.items.filter((item) => item.status === 'completed').length,
        partial: list.items.filter((item) => item.status === 'partial').length,
        failed: list.items.filter((item) => item.status === 'failed').length,
    }), [list.items]);

    async function runScraper(target: 'all_tracked' | 'selected', college?: string) {
        setSaving(true);
        try {
            await request('/rerun', { method: 'POST', body: JSON.stringify({ target, college, stage: runStage, tier: runTier }) });
            setToast('Shiksha scraper started.');
            setShowRun(false);
            await loadStatus();
        } catch (err) { setError(err instanceof Error ? err.message : 'Could not start Shiksha scraper.'); }
        finally { setSaving(false); }
    }

    async function abortScraper() {
        try { await request('/abort', { method: 'POST' }); setToast('Abort signal sent.'); await loadStatus(); }
        catch (err) { setError(err instanceof Error ? err.message : 'Could not abort the scraper.'); }
    }

    async function openLogs() {
        setLogsLoading(true);
        try { const result = await request<{ lines: string[] }>('/logs?lines=300'); setLogs(result.lines || []); setShowLogs(true); }
        catch (err) { setError(err instanceof Error ? err.message : 'Could not load logs.'); }
        finally { setLogsLoading(false); }
    }

    async function openDetail(id: string) {
        setDetailId(id);
        setDetail(null);
        setViewing(null);
        try {
            setDetail(await request<ResultFiles>(`/files/${encodeURIComponent(id)}`));
        } catch (err) {
            setError(err instanceof Error ? err.message : 'Could not load Shiksha result files.');
        }
    }

    async function openFile(group: string, name: string) {
        setViewing({ group, name, text: '', loading: true });
        const params = new URLSearchParams({ group, name });
        try {
            const response = await fetch(`${API}/file/${encodeURIComponent(detailId)}?${params.toString()}`);
            if (!response.ok) throw new Error(`Could not load ${name} (${response.status})`);
            setViewing({ group, name, text: await response.text(), loading: false });
        } catch (err) {
            setViewing({ group, name, text: '', loading: false, error: err instanceof Error ? err.message : 'Could not load file.' });
        }
    }

    async function saveSchedule() {
        setSaving(true);
        try { const result = await request<{ schedule: Schedule }>('/schedule', { method: 'PUT', body: JSON.stringify(schedule) }); setSchedule(result.schedule); setShowSchedule(false); setToast('Shiksha schedule saved.'); }
        catch (err) { setError(err instanceof Error ? err.message : 'Could not save schedule.'); }
        finally { setSaving(false); }
    }

    const running = Boolean(job?.running);
    return (
        <div className="min-h-screen bg-slate-50 px-4 py-6 md:px-8">
            <div className="mx-auto max-w-[1500px] space-y-5">
                <div className="flex flex-wrap items-start justify-between gap-4">
                    <div>
                        <div className="mb-2 inline-flex rounded-full bg-orange-100 px-3 py-1 text-xs font-bold uppercase tracking-wider text-orange-700">Other Portals</div>
                        <h1 className="text-3xl font-bold text-slate-900">Shiksha Scraper</h1>
                        <p className="mt-1 max-w-3xl text-sm text-slate-600">Monitor recent college results and run the staged Shiksha pipeline. Full + cascade is the default.</p>
                    </div>
                    <div className="flex flex-wrap gap-2">
                        <button onClick={() => setShowSchedule(true)} className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold text-slate-700"><CalendarClock size={17} /> Schedule</button>
                        <button onClick={() => void openLogs()} className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-semibold text-slate-700"><ScrollText size={17} /> Logs</button>
                        {running ? <button onClick={() => void abortScraper()} className="inline-flex items-center gap-2 rounded-lg bg-rose-600 px-4 py-2 text-sm font-semibold text-white"><Square size={16} /> Abort</button> : <button onClick={() => setShowRun(true)} className="inline-flex items-center gap-2 rounded-lg bg-orange-600 px-4 py-2 text-sm font-semibold text-white"><Play size={17} /> Rerun Shiksha</button>}
                    </div>
                </div>

                {error && <div className="flex items-center justify-between rounded-lg border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700"><span>{error}</span><button onClick={() => setError('')}><XCircle size={18} /></button></div>}
                {toast && <div className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-700">{toast}</div>}

                <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
                    <StatCard label="Tracked colleges" value={list.total_all} detail="Existing Shiksha result folders" />
                    <StatCard label="Completed on page" value={counts.completed} detail={`${counts.partial} partial · ${counts.failed} failed`} />
                    <StatCard label="Last run" value={job?.last_status || 'Never run'} detail={formatTime(job?.last_run_at)} />
                    <StatCard label="Automatic schedule" value={schedule.enabled ? 'Enabled' : 'Disabled'} detail={schedule.enabled ? `${schedule.stage} · tier ${schedule.tier} · next ${formatTime(schedule.next_run_at)}` : 'Enable from Schedule'} />
                </div>

                {running && <div className="rounded-xl border border-orange-200 bg-orange-50 p-4 text-sm text-orange-900"><div className="flex items-center gap-2 font-semibold"><Loader2 className="animate-spin" size={17} /> Shiksha run in progress · {job?.stage} · tier {job?.tier}</div><div className="mt-2 text-orange-800">{job?.progress?.current_target || 0}/{job?.progress?.total_targets || 0} targets · {job?.progress?.stage || 'Starting...'}</div></div>}

                <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
                    <div className="flex flex-wrap items-center gap-3 border-b border-slate-200 p-4">
                        <input value={search} onChange={(event) => { setPage(1); setSearch(event.target.value); }} placeholder="Search college or slug..." className="min-w-[240px] flex-1 rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-orange-500" />
                        <select value={statusFilter} onChange={(event) => { setPage(1); setStatusFilter(event.target.value); }} className="rounded-lg border border-slate-300 px-3 py-2 text-sm"><option value="">All statuses</option><option value="completed">Completed</option><option value="partial">Partial</option><option value="failed">Failed</option><option value="pending">Pending</option></select>
                        <select value={stageFilter} onChange={(event) => { setPage(1); setStageFilter(event.target.value); }} className="rounded-lg border border-slate-300 px-3 py-2 text-sm"><option value="">Any completed stage</option><option value="links">Links</option><option value="download">Download</option><option value="extract">Extract</option></select>
                        <button onClick={() => void loadList()} className="inline-flex items-center gap-2 rounded-lg border border-slate-300 px-3 py-2 text-sm font-semibold text-slate-700"><RefreshCw size={16} /> Refresh</button>
                    </div>
                    <div className="overflow-x-auto">
                        <table className="min-w-full text-left text-sm"><thead className="bg-slate-50 text-xs uppercase tracking-wide text-slate-500"><tr><th className="px-4 py-3">College</th><th className="px-4 py-3">Stages</th><th className="px-4 py-3">Tier</th><th className="px-4 py-3">Pages</th><th className="px-4 py-3">Updated</th><th className="px-4 py-3">Status</th><th className="px-4 py-3">Action</th></tr></thead><tbody className="divide-y divide-slate-100">{loading ? <tr><td colSpan={7} className="px-4 py-12 text-center text-slate-500"><Loader2 className="mx-auto animate-spin" /></td></tr> : list.items.length === 0 ? <tr><td colSpan={7} className="px-4 py-12 text-center text-slate-500">No tracked Shiksha results yet.</td></tr> : list.items.map((item) => <tr key={item.id} className="hover:bg-orange-50/40"><td className="max-w-[320px] px-4 py-4"><div className="font-semibold text-slate-900">{item.college_name}</div><div className="mt-1 text-xs text-slate-500">{item.slug} · {item.year}</div>{item.overview_url && <a href={item.overview_url} target="_blank" rel="noreferrer" className="mt-1 inline-flex items-center gap-1 text-xs text-orange-700 hover:underline">Shiksha page <ExternalLink size={12} /></a>}</td><td className="px-4 py-4"><div className="flex flex-wrap gap-1"><StageBadge label="Links" status={item.links_status} /><StageBadge label="HTML" status={item.download_status} /><StageBadge label="Data" status={item.extract_status} /></div></td><td className="px-4 py-4 text-xs text-slate-600">{item.extraction_tier || item.requested_tier || '—'}</td><td className="px-4 py-4 text-slate-700">{item.pages_crawled || 0}</td><td className="whitespace-nowrap px-4 py-4 text-xs text-slate-500">{formatTime(item.updated_at)}</td><td className="px-4 py-4"><span className={`rounded-full px-2 py-1 text-xs font-semibold ${item.status === 'completed' ? 'bg-emerald-100 text-emerald-700' : item.status === 'failed' ? 'bg-rose-100 text-rose-700' : 'bg-amber-100 text-amber-700'}`}>{item.status}</span>{item.last_error && <div className="mt-1 max-w-[180px] truncate text-xs text-rose-600" title={item.last_error}>{item.last_error}</div>}</td><td className="px-4 py-4"><div className="flex gap-2"><button onClick={() => void openDetail(item.id)} className="inline-flex items-center gap-1 rounded-lg border border-slate-200 px-3 py-2 text-xs font-semibold text-slate-700 hover:bg-slate-50"><Eye size={14} /> View</button><button onClick={() => { setSelectedCollege(item.college_name); setRunTarget('selected'); setShowRun(true); }} className="inline-flex items-center gap-1 rounded-lg border border-orange-200 px-3 py-2 text-xs font-semibold text-orange-700 hover:bg-orange-50"><Play size={14} /> Rerun</button></div></td></tr>)}</tbody></table>
                    </div>
                    <div className="flex items-center justify-between border-t border-slate-200 px-4 py-3 text-sm text-slate-600"><span>{list.total_all} tracked result(s)</span><div className="flex gap-2"><button disabled={page <= 1} onClick={() => setPage((value) => value - 1)} className="rounded border px-3 py-1 disabled:opacity-40">Previous</button><span className="px-2 py-1">{page}/{Math.max(1, list.total_pages)}</span><button disabled={page >= list.total_pages} onClick={() => setPage((value) => value + 1)} className="rounded border px-3 py-1 disabled:opacity-40">Next</button></div></div>
                </div>
            </div>

            {showRun && <Modal title="Run Shiksha scraper" onClose={() => setShowRun(false)}><div className="space-y-4"><label className="block text-sm font-semibold text-slate-700">Target<select value={runTarget} onChange={(event) => setRunTarget(event.target.value as 'all_tracked' | 'selected')} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-normal"><option value="all_tracked">All tracked colleges</option><option value="selected">Selected college</option></select></label>{runTarget === 'selected' && <label className="block text-sm font-semibold text-slate-700">College name<input value={selectedCollege} onChange={(event) => setSelectedCollege(event.target.value)} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-normal" /></label>}<ConfigFields stage={runStage} tier={runTier} setStage={setRunStage} setTier={setRunTier} /><p className="text-xs text-slate-500">Full uses Tier 1 → Tier 2 → Tier 3 only when needed. Tier 2 and Tier 3 can be run independently.</p><div className="flex justify-end gap-2"><button onClick={() => setShowRun(false)} className="rounded-lg border px-4 py-2 text-sm">Cancel</button><button disabled={saving || (runTarget === 'selected' && !selectedCollege.trim())} onClick={() => void runScraper(runTarget, selectedCollege)} className="rounded-lg bg-orange-600 px-4 py-2 text-sm font-semibold text-white disabled:opacity-50">{saving ? 'Starting...' : 'Start run'}</button></div></div></Modal>}
            {showSchedule && <Modal title="Schedule Shiksha scraper" onClose={() => setShowSchedule(false)}><div className="space-y-4"><label className="flex items-center gap-2 text-sm font-semibold text-slate-700"><input type="checkbox" checked={schedule.enabled} onChange={(event) => setSchedule((value) => ({ ...value, enabled: event.target.checked }))} /> Enable automatic schedule</label><label className="block text-sm font-semibold text-slate-700">Cron expression<input value={schedule.cron} onChange={(event) => setSchedule((value) => ({ ...value, cron: event.target.value }))} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-normal" placeholder="0 3 * * *" /></label><ConfigFields stage={schedule.stage} tier={schedule.tier} setStage={(value) => setSchedule((old) => ({ ...old, stage: value }))} setTier={(value) => setSchedule((old) => ({ ...old, tier: value }))} /><p className="text-xs text-slate-500">Scheduled runs use all tracked colleges and the same validated runner as manual runs.</p><div className="flex justify-end gap-2"><button onClick={() => setShowSchedule(false)} className="rounded-lg border px-4 py-2 text-sm">Cancel</button><button disabled={saving} onClick={() => void saveSchedule()} className="rounded-lg bg-orange-600 px-4 py-2 text-sm font-semibold text-white disabled:opacity-50">{saving ? 'Saving...' : 'Save schedule'}</button></div></div></Modal>}
            {showLogs && <Modal title="Shiksha logs" onClose={() => setShowLogs(false)} wide actions={<button onClick={() => void openLogs()} disabled={logsLoading} className="inline-flex items-center gap-2 rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-semibold text-slate-700 hover:bg-slate-50 disabled:opacity-50">{logsLoading ? <Loader2 size={15} className="animate-spin" /> : <RefreshCw size={15} />} Refresh</button>}><pre className="max-h-[60vh] overflow-auto rounded-lg bg-slate-950 p-4 text-xs leading-5 text-slate-100">{logs.join('\n') || 'No logs yet.'}</pre></Modal>}
            {detailId && (
                <Modal title={detail ? `${detail.record.college_name} · ${detail.record.year}` : 'Shiksha result'} onClose={() => { setDetailId(''); setDetail(null); setViewing(null); }} wide>
                    {!detail ? <div className="flex justify-center py-12"><Loader2 className="animate-spin" size={22} /></div> : (
                        <div className="space-y-4">
                            <div className="flex flex-wrap items-center gap-3 text-xs text-slate-600">
                                <StageBadge label="Links" status={detail.record.links_status} />
                                <StageBadge label="HTML" status={detail.record.download_status} />
                                <StageBadge label="Data" status={detail.record.extract_status} />
                                <span>{detail.record.pages_crawled || 0} pages · updated {formatTime(detail.record.updated_at)}</span>
                                {detail.record.overview_url && <a href={detail.record.overview_url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 font-semibold text-orange-700 hover:underline">Live Shiksha page <ExternalLink size={12} /></a>}
                            </div>
                            <div>
                                <h3 className="text-xs font-bold uppercase tracking-wide text-slate-500">Section links ({detail.links.length})</h3>
                                <div className="mt-2 grid max-h-40 gap-1 overflow-auto rounded-lg border border-slate-200 p-2 sm:grid-cols-2">
                                    {detail.links.length === 0 ? <p className="text-xs text-slate-400">No links discovered yet.</p> : detail.links.map((link) => <a key={link.section} href={link.url} target="_blank" rel="noreferrer" className="flex items-center gap-2 rounded px-2 py-1 text-xs hover:bg-orange-50"><span className="w-28 shrink-0 font-semibold text-slate-700">{link.section}</span><span className="truncate text-slate-500">{link.url}</span></a>)}
                                </div>
                            </div>
                            <div className="grid gap-4 md:grid-cols-3">
                                <FileGroup group="html" title="HTML pages" files={detail.html} active={viewing} onOpen={openFile} />
                                <FileGroup group="txt" title="Extracted text" files={detail.txt} active={viewing} onOpen={openFile} />
                                <FileGroup group="data" title="Data files" files={detail.data} active={viewing} onOpen={openFile} />
                            </div>
                            {viewing && (
                                <div className="rounded-lg border border-slate-200">
                                    <div className="flex items-center justify-between gap-3 border-b border-slate-200 bg-slate-50 px-3 py-2 text-xs font-semibold text-slate-700">
                                        <span className="truncate">{viewing.group}/{viewing.name}</span>
                                        <a className="inline-flex shrink-0 items-center gap-1 text-orange-700" href={`${API}/file/${encodeURIComponent(detailId)}?group=${viewing.group}&name=${encodeURIComponent(viewing.name)}&download=1`}><Download size={13} /> Download</a>
                                    </div>
                                    <pre className="max-h-[45vh] overflow-auto whitespace-pre-wrap break-words p-3 text-[11px] leading-4 text-slate-800">{viewing.loading ? 'Loading…' : viewing.error || (viewing.text.length > 200000 ? `${viewing.text.slice(0, 200000)}\n\n… viewer truncated; download the file for the full content.` : viewing.text)}</pre>
                                </div>
                            )}
                        </div>
                    )}
                </Modal>
            )}
        </div>
    );
}

function formatBytes(value: number) {
    if (!value) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB'];
    const index = Math.min(units.length - 1, Math.floor(Math.log(value) / Math.log(1024)));
    return `${(value / 1024 ** index).toFixed(index === 0 ? 0 : 1)} ${units[index]}`;
}

function FileGroup({ group, title, files, active, onOpen }: { group: string; title: string; files: FileEntry[]; active: { group: string; name: string } | null; onOpen: (group: string, name: string) => void }) {
    return (
        <div>
            <h3 className="text-xs font-bold uppercase tracking-wide text-slate-500">{title} ({files.length})</h3>
            <div className="mt-2 max-h-44 space-y-1 overflow-auto rounded-lg border border-slate-200 p-2">
                {files.length === 0 ? <p className="px-1 py-2 text-xs text-slate-400">Nothing saved yet.</p> : files.map((file) => {
                    const selected = active?.group === group && active.name === file.name;
                    return <button key={file.name} onClick={() => onOpen(group, file.name)} title={file.name} className={`block w-full truncate rounded px-2 py-1 text-left text-xs ${selected ? 'bg-orange-100 font-semibold text-orange-800' : 'text-slate-700 hover:bg-slate-50'}`}>{file.name} <span className="text-slate-400">· {formatBytes(file.size_bytes)}</span></button>;
                })}
            </div>
        </div>
    );
}

function StatCard({ label, value, detail }: { label: string; value: string | number; detail: string }) { return <div className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm"><div className="text-xs font-semibold uppercase tracking-wide text-slate-500">{label}</div><div className="mt-2 text-2xl font-bold text-slate-900">{value}</div><div className="mt-1 text-xs text-slate-500">{detail}</div></div>; }

function ConfigFields({ stage, tier, setStage, setTier }: { stage: Stage; tier: Tier; setStage: (value: Stage) => void; setTier: (value: Tier) => void }) { return <div className="grid gap-3 sm:grid-cols-2"><label className="block text-sm font-semibold text-slate-700">Stage<select value={stage} onChange={(event) => setStage(event.target.value as Stage)} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-normal"><option value="full">Full pipeline</option><option value="links">Links only</option><option value="download">HTML download only</option><option value="extract">Extraction only</option></select></label><label className="block text-sm font-semibold text-slate-700">Extraction tier<select value={tier} onChange={(event) => setTier(event.target.value as Tier)} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 font-normal"><option value="all">Full cascade</option><option value="1">Tier 1 only</option><option value="2">Tier 2 only</option><option value="3">Tier 3 only</option></select></label></div>; }

function Modal({ title, children, onClose, wide = false, actions }: { title: string; children: React.ReactNode; onClose: () => void; wide?: boolean; actions?: React.ReactNode }) { return <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/40 p-4"><div className={`w-full rounded-xl bg-white p-6 shadow-2xl ${wide ? 'max-w-5xl' : 'max-w-xl'}`}><div className="mb-5 flex items-center justify-between gap-3"><h2 className="text-xl font-bold text-slate-900">{title}</h2><div className="flex items-center gap-2">{actions}<button onClick={onClose} className="text-slate-500 hover:text-slate-900">✕</button></div></div>{children}</div></div>; }
