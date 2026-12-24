'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

const SECTIONS = [
  'overview', 'admissions', 'campus', 'fees', 'placements', 'rankings', 'student_statistics',
  'ug', 'pg', 'phd', 'scholarships', 'departments',
];

interface MyCollege {
  _id: string;
  college_name: string;
  college_slug: string;
  country: string;
  latest_completed_year?: number;
  available_years?: number[];
  target_year?: number;
  target_status?: string;
  sections_done?: number;
  sections?: Record<string, string>;
  last_run_at?: string;
  schedule_enabled?: boolean;
  scheduled_for?: string;
  schedule_force?: boolean;
  sources?: string[];
  qs_year?: number;
  qs_rank?: string;
  qs_score?: string;
  published_status?: string;
}

interface RunState { slugs: string[]; force: boolean; sections: string[]; year?: number; }

interface BulkRun {
  bulk_id: string;
  status: string;
  force: boolean;
  year: number;
  cursor: number;
  total: number;
  submitted: number;
  skipped: number;
  failed: number;
  last_error?: string;
}

const MONTH_NAMES = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/** Day / month / year selects. Year options are limited to the current and
 *  next year (plus the saved value if it falls outside). Time is fixed 02:00. */
function DateSelects({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const d = new Date(value);
  const valid = !Number.isNaN(d.getTime());
  const currentYear = new Date().getFullYear();
  const year = valid ? d.getFullYear() : currentYear;
  const month = valid ? d.getMonth() + 1 : 7;
  const day = valid ? d.getDate() : 1;
  const years = Array.from(new Set([currentYear, currentYear + 1, year])).sort((a, b) => a - b);
  const daysInMonth = new Date(year, month, 0).getDate();
  const days = Array.from({ length: daysInMonth }, (_, i) => i + 1);
  const emit = (y: number, m: number, dd: number) => {
    const max = new Date(y, m, 0).getDate();
    const safe = Math.min(dd, max);
    onChange(`${y}-${String(m).padStart(2, '0')}-${String(safe).padStart(2, '0')}T02:00`);
  };
  return (
    <div className="d-flex gap-2 align-items-center mb-1">
      <select className="form-select form-select-sm" style={{ maxWidth: 84 }} value={day} onChange={(e) => emit(year, month, Number(e.target.value))}>
        {days.map((x) => <option key={x} value={x}>{x}</option>)}
      </select>
      <select className="form-select form-select-sm" style={{ maxWidth: 120 }} value={month} onChange={(e) => emit(year, Number(e.target.value), day)}>
        {MONTH_NAMES.map((name, i) => <option key={name} value={i + 1}>{name}</option>)}
      </select>
      <select className="form-select form-select-sm" style={{ maxWidth: 100 }} value={year} onChange={(e) => emit(Number(e.target.value), month, day)}>
        {years.map((x) => <option key={x} value={x}>{x}</option>)}
      </select>
      <span className="text-muted" style={{ fontSize: 11 }}>02:00</span>
    </div>
  );
}

export default function MyCollegesPage() {
  const { user, token, canAccessAdmin, isLoading } = useAuth();
  const [rows, setRows] = useState<MyCollege[]>([]);
  const [countries, setCountries] = useState<string[]>([]);
  const [search, setSearch] = useState('');
  const [country, setCountry] = useState('');
  const [status, setStatus] = useState('');
  const [source, setSource] = useState('');
  const [qsYear, setQsYear] = useState<number | null>(null);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(1);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [selected, setSelected] = useState<string[]>([]);
  const [hoverSlug, setHoverSlug] = useState('');
  const [mergePreview, setMergePreview] = useState<any>(null);
  const [run, setRun] = useState<RunState | null>(null);
  const [schedule, setSchedule] = useState<{ slug: string; next: string; force: boolean; enabled: boolean; existing: boolean } | null>(null);
  const [bulkRuns, setBulkRuns] = useState<BulkRun[]>([]);
  const [bulkSchedule, setBulkSchedule] = useState<{ slugs: string[]; next: string; force: boolean; enabled: boolean } | null>(null);
  const [selectAllMatching, setSelectAllMatching] = useState(false);
  const [targetYear, setTargetYear] = useState(2027);
  const [settings, setSettings] = useState<{ cutoff: string; target_year: number; rule: string } | null>(null);
  const [cutoffDraft, setCutoffDraft] = useState('07-07');
  const [years, setYears] = useState<{ slug: string; name: string; rows: any[] } | null>(null);
  const [importOpen, setImportOpen] = useState(false);
  const [importFile, setImportFile] = useState<File | null>(null);
  const [importResult, setImportResult] = useState<any>(null);
  const [jobsOpen, setJobsOpen] = useState(false);
  const [jobs, setJobs] = useState<any[]>([]);
  const [jobsLoading, setJobsLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true); setError('');
    try {
      const qs = new URLSearchParams({ page: String(page), limit: '25' });
      if (search.trim()) qs.set('q', search.trim());
      if (country) qs.set('country', country);
      if (status) qs.set('status', status);
      if (source) qs.set('source', source);
      const res = await fetch(`${API_URL}/api/admin/my-colleges?${qs.toString()}`, { credentials: 'include' });
      if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
      const data = await res.json();
      setRows(Array.isArray(data?.colleges) ? data.colleges : []);
      setTotal(Number(data?.total) || 0);
      if (Number(data?.target_year) > 0) setTargetYear(Number(data.target_year));
      if (Number(data?.qs_year) > 0) setQsYear(Number(data.qs_year));
      setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
    } catch { setError('Could not load My Colleges.'); } finally { setLoading(false); }
  }, [page, search, country, status, source]);

  const loadSettings = useCallback(async () => {
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/settings`, { credentials: 'include' });
      if (!res.ok) return;
      const body = await res.json();
      setSettings(body);
      if (body?.cutoff) setCutoffDraft(body.cutoff);
      if (Number(body?.target_year) > 0) setTargetYear(Number(body.target_year));
    } catch {}
  }, []);

  const saveCutoff = async () => {
    setBusy('settings'); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/settings`, {
        method: 'PUT', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ cutoff: cutoffDraft }),
      });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setSettings(data);
      setNotice(`Edition switch date saved. Target year is now ${data?.target_year}.`);
      await load();
    } catch { setError('Could not save the switch date.'); } finally { setBusy(''); }
  };

  const loadCountries = useCallback(async () => {
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/countries`, { credentials: 'include' });
      if (!res.ok) return;
      const body = await res.json();
      setCountries(Array.isArray(body?.countries) ? body.countries : []);
    } catch {}
  }, []);

  const loadBulkRuns = useCallback(async () => {
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/bulk-runs?limit=5`, { credentials: 'include' });
      if (!res.ok) return;
      const body = await res.json();
      setBulkRuns(Array.isArray(body?.runs) ? body.runs : []);
    } catch {}
  }, []);

  useEffect(() => {
    if (!token || !canAccessAdmin()) return;
    const t = setTimeout(() => void load(), 250);
    return () => clearTimeout(t);
  }, [token, canAccessAdmin, load]);
  useEffect(() => {
    if (!token || !canAccessAdmin()) return;
    // The table is the primary content; load settings and filter metadata in
    // the background so they don't hold first paint behind extra API calls.
    void Promise.all([loadCountries(), loadSettings(), loadBulkRuns()]);
    const t = setInterval(() => void loadBulkRuns(), 15000);
    return () => clearInterval(t);
  }, [token, canAccessAdmin, loadCountries, loadSettings, loadBulkRuns]);
  useEffect(() => { setPage(1); setSelectAllMatching(false); }, [search, country, status, source]);
  useEffect(() => { if (page > totalPages) setPage(totalPages); }, [page, totalPages]);

  const allSelected = rows.length > 0 && rows.every((r) => selected.includes(r.college_slug));
  const toggleAll = () => {
    if (selectAllMatching) { setSelectAllMatching(false); setSelected([]); return; }
    setSelected(allSelected ? [] : rows.map((r) => r.college_slug));
  };
  const toggle = (slug: string) => setSelected((prev) => prev.includes(slug) ? prev.filter((s) => s !== slug) : [...prev, slug]);
  const anySelected = selectAllMatching || selected.length > 0;
  const editionYearFor = (localDateTime: string) => {
    const d = new Date(localDateTime);
    if (Number.isNaN(d.getTime())) return targetYear;
    const mmdd = `${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    return mmdd >= '07-07' ? d.getFullYear() + 1 : d.getFullYear();
  };
  const openRun = (slugs: string[], force = false, preset?: string[]) =>
    setRun({ slugs, force, sections: preset ? [...preset] : [...SECTIONS] });

  /** Sections not yet done for a row (all 12 when no year state is known). */
  const missingSections = (row: MyCollege) =>
    SECTIONS.filter((sec) => row.sections?.[sec] !== 'done' && row.sections?.[sec] !== 'no_changes');
  const doneSections = (row: MyCollege) =>
    SECTIONS.filter((sec) => row.sections?.[sec] === 'done' || row.sections?.[sec] === 'no_changes');

  /** Run one college's given sections immediately (hover popover buttons). */
  const runSingle = async (slug: string, sections: string[]) => {
    if (sections.length === 0) return;
    setBusy(`direct-${slug}`); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/${encodeURIComponent(slug)}/run`, {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ force: false, sections }),
      });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      const job = data?.job;
      if (job?.skipped) setNotice(`Already done for ${job.year} — skipped. Use Force to re-run.`);
      else if (job?.deduplicated) setNotice('A run for this college/year is already in progress.');
      else setNotice(`Queued ${sections.length} section(s) for scraping.`);
      await load();
    } catch { setError('Could not start scraper.'); } finally { setBusy(''); }
  };

  const submitRun = async () => {
    if (!run) return;
    setBusy('run'); setError(''); setNotice('');
    try {
      const useBulk = selectAllMatching || run.slugs.length !== 1;
      const endpoint = useBulk
        ? `${API_URL}/api/admin/my-colleges/bulk-run`
        : `${API_URL}/api/admin/my-colleges/${encodeURIComponent(run.slugs[0])}/run`;
      const body = useBulk
        ? { slugs: run.slugs, all: selectAllMatching, q: search.trim(), country, status, source, force: run.force, sections: run.sections, year: run.year }
        : { force: run.force, sections: run.sections, year: run.year };
      const res = await fetch(endpoint, { method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      const job = data?.job;
      if (job?.skipped) {
        setNotice(`Already done for ${job.year} — skipped. Use Force to re-run.`);
      } else if (job?.deduplicated) {
        setNotice('A run for this college/year is already in progress.');
      } else if (data?.bulk_run) {
        setNotice(`Started a background run for ${data.bulk_run.total} college(s).`);
      } else {
        setNotice(selectAllMatching ? `Queued all ${total} matching college(s).` : `Queued ${run.slugs.length} college(s) for scraping.`);
      }
      setRun(null); await load();
    } catch { setError('Could not start scraper.'); } finally { setBusy(''); }
  };

  const sync = async () => {
    setBusy('sync');
    try {
      await fetch(`${API_URL}/api/admin/my-colleges/sync`, { method: 'POST', credentials: 'include' });
      await load(); setNotice('Status synced.');
    } finally { setBusy(''); }
  };

  const publishCompleted = async () => {
    setBusy('publish'); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/backfill-details`, { method: 'POST', credentials: 'include' });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setNotice(data?.message || 'Publish complete.');
      await load();
    } catch { setError('Could not publish completed scrapes.'); } finally { setBusy(''); }
  };

  const syncQS = async () => {
    setBusy('qs'); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/sync-qs`, { method: 'POST', credentials: 'include' });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setNotice(data?.message || 'QS synced.');
      await load(); await loadCountries();
    } catch { setError('Could not sync QS.'); } finally { setBusy(''); }
  };

  const openJobs = async () => {
    setJobsOpen(true); setJobsLoading(true);
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/jobs?limit=50`, { credentials: 'include' });
      const data = await res.json().catch(() => null);
      setJobs(Array.isArray(data?.jobs) ? data.jobs : []);
    } catch { setJobs([]); } finally { setJobsLoading(false); }
  };

  const retrySection = async (slug: string, year: number, section: string) => {
    setBusy(`retry-${section}`); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/${encodeURIComponent(slug)}/run`, {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ force: true, year, sections: [section] }),
      });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setNotice(`Re-queued '${section}' for ${year}.`);
    } catch { setError('Could not re-run the section.'); } finally { setBusy(''); }
  };

  const mergeDuplicates = async () => {
    setBusy('merge'); setError(''); setNotice('');
    try {
      const dryRes = await fetch(`${API_URL}/api/admin/my-colleges/merge-duplicates?dry_run=true`, { method: 'POST', credentials: 'include' });
      const dry = await dryRes.json().catch(() => null);
      if (!dryRes.ok) { setError(dry?.error || safeApiErrorMessage(dryRes.status)); return; }
      if (!dry.groups) { setNotice('No duplicate colleges found.'); return; }
      setMergePreview(dry);
    } catch { setError('Could not check for duplicates.'); } finally { setBusy(''); }
  };

  const confirmMergeDuplicates = async () => {
    setBusy('merge-confirm'); setError('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/merge-duplicates?dry_run=false`, { method: 'POST', credentials: 'include' });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setNotice(`Merged ${data.deleted} duplicate rows into ${data.groups} colleges.`);
      setMergePreview(null);
      await load(); await loadCountries();
    } catch { setError('Could not merge duplicates.'); } finally { setBusy(''); }
  };

  const downloadTemplate = async () => {
    setError('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/import-template`, { credentials: 'include' });
      if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = 'my-colleges-template.xlsx';
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
    } catch { setError('Could not download the template.'); }
  };

  const uploadExcel = async () => {
    if (!importFile) return;
    setBusy('import'); setError(''); setImportResult(null); setNotice('');
    try {
      const fd = new FormData();
      fd.append('file', importFile);
      const res = await fetch(`${API_URL}/api/admin/my-colleges/import-upload`, {
        method: 'POST', credentials: 'include', body: fd,
      });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setImportResult(data?.result || null);
      setNotice(data?.message || 'Import complete.');
      await load();
      await loadCountries();
    } catch { setError('Could not upload the file.'); } finally { setBusy(''); }
  };

  const importColleges = async () => {
    setBusy('import'); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/import`, { method: 'POST', credentials: 'include' });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setNotice(`Imported ${data?.count ?? 0} My Colleges.`); await load();
    } catch { setError('Could not import My Colleges.'); } finally { setBusy(''); }
  };

  const runAll = async (force: boolean) => {
    setBusy('all'); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/run-all`, {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ force, sections: SECTIONS }),
      });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setNotice(force ? 'Force run-all started in the background.' : 'Run-all started in the background.');
      await loadBulkRuns();
    } catch { setError('Could not start run-all.'); } finally { setBusy(''); }
  };

  const cancelBulk = async (id: string) => {
    await fetch(`${API_URL}/api/admin/my-colleges/bulk-runs/${encodeURIComponent(id)}/cancel`, { method: 'POST', credentials: 'include' });
    await loadBulkRuns();
  };

  const toLocalInput = (iso: string) => {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  };

  const openYears = async (slug: string, name: string) => {
    setBusy('years'); setError('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/${encodeURIComponent(slug)}/years`, { credentials: 'include' });
      const data = await res.json().catch(() => null);
      setYears({ slug, name, rows: Array.isArray(data?.years) ? data.years : [] });
    } catch { setError('Could not load year history.'); } finally { setBusy(''); }
  };

  const openSchedule = async (slug: string) => {
    setBusy('schedule-open'); setError('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/${encodeURIComponent(slug)}/schedule`, { credentials: 'include' });
      const body = await res.json().catch(() => null);
      const existing = body?.schedule;
      if (existing) {
        setSchedule({
          slug,
          next: toLocalInput(existing.next_run_at) || nextEditionDate(),
          force: Boolean(existing.force),
          enabled: existing.enabled !== false,
          existing: true,
        });
      } else {
        setSchedule({ slug, next: nextEditionDate(), force: false, enabled: true, existing: false });
      }
    } catch {
      setSchedule({ slug, next: nextEditionDate(), force: false, enabled: true, existing: false });
    } finally { setBusy(''); }
  };

  const openBulkSchedule = () => {
    if (!anySelected) return;
    setBulkSchedule({ slugs: [...selected], next: nextEditionDate(), force: false, enabled: true });
  };

  const submitBulkSchedule = async () => {
    if (!bulkSchedule) return;
    setBusy('bulk-schedule'); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/bulk-schedule`, {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          slugs: bulkSchedule.slugs,
          all: selectAllMatching,
          q: search.trim(), country, status, source,
          enabled: bulkSchedule.enabled,
          force: bulkSchedule.force,
          next_run_at: new Date(bulkSchedule.next).toISOString(),
          sections: SECTIONS,
        }),
      });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setNotice(`Scheduled ${data?.scheduled ?? 0} college(s).${Array.isArray(data?.errors) && data.errors.length ? ' ' + data.errors.length + ' failed.' : ''}`);
      setSelectAllMatching(false);
      setBulkSchedule(null);
      await load();
    } catch { setError('Could not save bulk schedule.'); } finally { setBusy(''); }
  };

  const saveSchedule = async () => {
    if (!schedule) return;
    setBusy('schedule'); setError(''); setNotice('');
    try {
      const res = await fetch(`${API_URL}/api/admin/my-colleges/${encodeURIComponent(schedule.slug)}/schedule`, {
        method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled: schedule.enabled, force: schedule.force, next_run_at: new Date(schedule.next).toISOString(), sections: SECTIONS }),
      });
      const data = await res.json().catch(() => null);
      if (!res.ok) { setError(data?.error || safeApiErrorMessage(res.status)); return; }
      setNotice('Schedule saved.'); setSchedule(null); await load();
    } catch { setError('Could not save schedule.'); } finally { setBusy(''); }
  };

  const statusBadge = (row: MyCollege) => {
    const s = row.target_status || 'missing';
    const cls = s === 'done' ? 'bg-success' : s === 'running' ? 'bg-info text-dark' : s === 'failed' ? 'bg-danger' : 'bg-secondary';
    return <span className={`badge ${cls}`}>{s}</span>;
  };

  // Default to the next edition switch date (e.g. 07-07) so a new schedule
  // targets the next edition rather than tomorrow.
  const nextEditionDate = () => {
    const now = new Date();
    const cutoff = settings?.cutoff || '07-07';
    const parts = cutoff.split('-').map(Number);
    const cm = parts[0] || 7;
    const cd = parts[1] || 7;
    let d = new Date(now.getFullYear(), cm - 1, cd, 2, 0, 0, 0);
    if (d.getTime() <= now.getTime()) d = new Date(now.getFullYear() + 1, cm - 1, cd, 2, 0, 0, 0);
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T02:00`;
  };

  if (isLoading) return null;
  if (!user || !canAccessAdmin()) return null;

  return (
    <AdminLayout>
      <div className="mb-4">
        <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
          <div>
            <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
              <i className="fas fa-university me-2" /> My Colleges
            </h3>
            <p className="text-muted mb-0" style={{ fontSize: 13 }}>{total} colleges · 12-section scraper control{qsYear ? ` · QS ${qsYear}` : ''}</p>
          </div>
          <div className="d-flex gap-2 flex-wrap">
            <button className="btn btn-sm btn-outline-secondary" onClick={() => void sync()} disabled={busy !== ''}>
              <i className="fas fa-rotate me-1" /> Sync status
            </button>
            <button className="btn btn-sm btn-outline-secondary" onClick={() => { setImportOpen(true); setImportResult(null); setImportFile(null); }} disabled={busy !== ''}>
              <i className="fas fa-file-excel me-1" /> Import from Excel
            </button>
            <button className="btn btn-sm btn-outline-secondary" onClick={() => void syncQS()} disabled={busy !== ''}>
              <i className="fas fa-cloud-arrow-down me-1" /> Sync QS
            </button>
            <button className="btn btn-sm btn-outline-secondary" title="Send completed 12/12 scrapes to Pending review" onClick={() => void publishCompleted()} disabled={busy !== ''}>
              <i className="fas fa-cloud-upload-alt me-1" /> Publish
            </button>
            <button className="btn btn-sm btn-outline-secondary" onClick={() => void openJobs()} disabled={busy !== ''}>
              <i className="fas fa-list-check me-1" /> Jobs
            </button>
            <button className="btn btn-sm btn-primary" disabled={!anySelected} onClick={() => openRun(selected, false)}>
              <i className="fas fa-play me-1" /> Run selected
            </button>
            <button className="btn btn-sm btn-outline-danger" disabled={!anySelected} onClick={() => openRun(selected, true)}>Force selected</button>
            <button className="btn btn-sm btn-outline-secondary" disabled={!anySelected} onClick={openBulkSchedule}>
              <i className="fas fa-calendar-plus me-1" /> Schedule selected
            </button>
            <button className="btn btn-sm btn-outline-secondary" onClick={() => void runAll(false)} disabled={busy !== ''}>Run all</button>
            <button className="btn btn-sm btn-outline-danger" onClick={() => void runAll(true)} disabled={busy !== ''}>Force all</button>
          </div>
        </div>

        {settings && (
          <div className="card border-0 shadow-sm mb-3">
            <div className="card-body py-2 d-flex align-items-center gap-3 flex-wrap" style={{ fontSize: 12 }}>
              <span className="fw-semibold">Edition rule</span>
              <span className="text-muted">before</span>
              {(() => {
                const cm = Number(cutoffDraft.split('-')[0] || 7);
                const cd = Number(cutoffDraft.split('-')[1] || 7);
                // Leap-safe month length (2024 is a leap year for Feb).
                const maxDay = new Date(2024, cm, 0).getDate();
                const day = Math.min(cd, maxDay);
                return (
                  <>
                    <select className="form-select form-select-sm" style={{ width: 70 }} value={day}
                      onChange={(e) => setCutoffDraft(`${String(cm).padStart(2, '0')}-${String(Number(e.target.value)).padStart(2, '0')}`)}>
                      {Array.from({ length: maxDay }, (_, i) => i + 1).map((d) => <option key={d} value={d}>{d}</option>)}
                    </select>
                    <select className="form-select form-select-sm" style={{ width: 100 }} value={cm}
                      onChange={(e) => {
                        const nm = Number(e.target.value);
                        const newMax = new Date(2024, nm, 0).getDate();
                        setCutoffDraft(`${String(nm).padStart(2, '0')}-${String(Math.min(cd, newMax)).padStart(2, '0')}`);
                      }}>
                      {MONTH_NAMES.map((n, i) => <option key={n} value={i + 1}>{n}</option>)}
                    </select>
                  </>
                );
              })()}
              <span className="text-muted">&rarr;</span>
              <span className="badge bg-secondary">{targetYear - 1}</span>
              <span className="text-muted">on/after &rarr;</span>
              <span className="badge bg-primary">{targetYear}</span>
              <span className="ms-2">Target now: <strong>{settings.target_year}</strong></span>
              <button className="btn btn-sm btn-outline-primary ms-auto" disabled={busy === 'settings'} onClick={() => void saveCutoff()}>Save switch date</button>
            </div>
          </div>
        )}

        {error && <div className="alert alert-danger py-2">{error}</div>}
        {notice && <div className="alert alert-success py-2">{notice}</div>}

        <div className="d-flex gap-2 flex-wrap mb-3">
          <input className="form-control form-control-sm" style={{ maxWidth: 320 }} placeholder="Search college, country, slug…" value={search} onChange={(e) => setSearch(e.target.value)} />
          <select className="form-select form-select-sm" style={{ maxWidth: 240 }} value={country} onChange={(e) => setCountry(e.target.value)}>
            <option value="">All countries</option>
            {countries.map((c) => <option key={c} value={c}>{c}</option>)}
          </select>
          <select className="form-select form-select-sm" style={{ maxWidth: 190 }} value={source} onChange={(e) => setSource(e.target.value)}>
            <option value="">All (QS + My College)</option>
            <option value="qs">QS only (latest)</option>
            <option value="mine">My Colleges only</option>
          </select>
          <select className="form-select form-select-sm" style={{ maxWidth: 190 }} value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="">All statuses</option>
            <option value="missing">Missing</option>
            <option value="done">Done</option>
            <option value="running">Running</option>
            <option value="partial">Partial</option>
            <option value="failed">Failed</option>
            <option value="not_done">Not done (any)</option>
            <option value="scheduled">Scheduled</option>
          </select>
          <button className="btn btn-sm btn-outline-secondary" onClick={() => void load()}>Refresh</button>
        </div>

        {(selectAllMatching || selected.length > 0) && (
          <div className="d-flex align-items-center gap-2 mb-2" style={{ fontSize: 12 }}>
            {selectAllMatching ? (
              <>
                <span className="badge bg-primary">{total}</span>
                <span>all matching colleges selected (across every page)</span>
                <button className="btn btn-sm btn-link p-0" onClick={() => { setSelectAllMatching(false); setSelected([]); }}>Clear selection</button>
              </>
            ) : (
              <>
                <span className="badge bg-secondary">{selected.length}</span>
                <span>selected on this page</span>
                {total > rows.length && (
                  <button className="btn btn-sm btn-link p-0" onClick={() => { setSelectAllMatching(true); setSelected([]); }}>
                    Select all {total} matching
                  </button>
                )}
                <button className="btn btn-sm btn-link p-0 text-muted" onClick={() => setSelected([])}>Clear</button>
              </>
            )}
          </div>
        )}

        {bulkRuns.some((b) => b.status === 'running') && (
          <div className="card border-0 shadow-sm mb-3">
            <div className="card-body py-3">
              {bulkRuns.filter((b) => b.status === 'running').map((b) => {
                const pct = b.total > 0 ? Math.min(100, Math.round((b.cursor / b.total) * 100)) : 0;
                return (
                  <div key={b.bulk_id} className="mb-2">
                    <div className="d-flex justify-content-between align-items-center mb-1" style={{ fontSize: 12 }}>
                      <span>
                        <strong>{b.force ? 'Force run-all' : 'Run-all'}</strong> · year {b.year} · {b.cursor}/{b.total} scanned · {b.submitted} queued · {b.skipped} skipped · {b.failed} failed
                      </span>
                      <button className="btn btn-sm btn-outline-danger py-0 px-2" onClick={() => void cancelBulk(b.bulk_id)}>Cancel</button>
                    </div>
                    <div className="progress" style={{ height: 6 }}>
                      <div className="progress-bar" style={{ width: `${pct}%` }} />
                    </div>
                    {b.last_error && <div className="text-danger mt-1" style={{ fontSize: 11 }}>{b.last_error}</div>}
                  </div>
                );
              })}
            </div>
          </div>
        )}

        <div className="card border-0 shadow-sm">
          <div className="table-responsive">
            <table className="table table-hover align-middle mb-0" style={{ fontSize: 13 }}>
              <thead style={{ backgroundColor: '#f9fafb' }}>
                <tr>
                  <th style={{ padding: '10px 12px', width: 36 }}><input type="checkbox" checked={allSelected} onChange={toggleAll} /></th>
                  <th style={{ padding: '10px 12px' }}>College</th>
                  <th style={{ padding: '10px 12px' }}>Country</th>
                  <th style={{ padding: '10px 12px' }}>Latest year</th>
                  <th style={{ padding: '10px 12px' }}>Target {targetYear}</th>
                  <th style={{ padding: '10px 12px' }}>Sections</th>
                  <th style={{ padding: '10px 12px' }}>QS</th>
                  <th style={{ padding: '10px 12px' }}>Scheduled</th>
                  <th style={{ padding: '10px 12px' }}>Actions</th>
                </tr>
              </thead>
              <tbody>
                {loading ? <tr><td colSpan={9} className="text-center py-4 text-muted">Loading My Colleges…</td></tr>
                  : rows.length === 0 ? <tr><td colSpan={9} className="text-center py-4 text-muted">No colleges found.</td></tr>
                  : rows.map((row) => (
                    <tr key={row._id}>
                      <td style={{ padding: '8px 12px' }}><input type="checkbox" checked={selected.includes(row.college_slug)} onChange={() => toggle(row.college_slug)} /></td>
                      <td style={{ padding: '8px 12px' }}><div style={{ fontWeight: 600 }}>{row.college_name}</div><div className="text-muted" style={{ fontSize: 11 }}>{row.college_slug}</div></td>
                      <td style={{ padding: '8px 12px' }}>{row.country}</td>
                      <td style={{ padding: '8px 12px' }}>{row.latest_completed_year ?? '—'}</td>
                      <td style={{ padding: '8px 12px' }}>
                        {statusBadge(row)}
                        <div className="mt-1" style={{ fontSize: 9, whiteSpace: 'nowrap' }}>
                          {row.published_status === 'approved' ? (
                            <span className="text-success">● published</span>
                          ) : row.published_status === 'pending' ? (
                            <span className="text-warning">● pending review</span>
                          ) : row.published_status === 'rejected' ? (
                            <span className="text-danger">● rejected</span>
                          ) : (
                            <span className="text-muted">○ not published</span>
                          )}
                        </div>
                      </td>
                      <td
                        style={{ padding: '8px 12px', position: 'relative' }}
                        onMouseEnter={() => setHoverSlug(row.college_slug)}
                        onMouseLeave={() => setHoverSlug('')}
                      >
                        <span style={{ cursor: 'default' }}>{row.sections_done ?? 0}/12</span>
                        {hoverSlug === row.college_slug && (row.sections_done ?? 0) < 12 && (
                          <div style={{ position: 'absolute', top: '100%', left: 0, zIndex: 60, width: 240, backgroundColor: '#fff', border: '1px solid #ddd', borderRadius: 8, boxShadow: '0 8px 24px rgba(0,0,0,.18)', padding: 10 }}>
                            <div className="d-flex justify-content-between align-items-start gap-2 mb-2">
                              <strong style={{ fontSize: 12 }}>{row.college_name}</strong>
                              <button
                                className="btn btn-primary py-0 px-2"
                                style={{ fontSize: 11, whiteSpace: 'nowrap' }}
                                disabled={busy !== ''}
                                onClick={() => void runSingle(row.college_slug, missingSections(row))}
                                title="Start only the missing sections"
                              >
                                Start All Remaining ({missingSections(row).length})
                              </button>
                            </div>
                            {doneSections(row).length > 0 && (
                              <div className="mb-2" style={{ fontSize: 11 }}>
                                <span className="text-success fw-semibold">Done:</span>{' '}
                                <span className="text-muted">{doneSections(row).map((sec) => sec.replace(/_/g, ' ')).join(', ')}</span>
                              </div>
                            )}
                            <div style={{ fontSize: 11 }}>
                              <span className="text-warning fw-semibold">Remaining:</span>
                              {missingSections(row).map((sec) => (
                                <div key={sec} className="d-flex justify-content-between align-items-center py-1 border-bottom">
                                  <span>{sec.replace(/_/g, ' ')}</span>
                                  <button
                                    className="btn btn-outline-primary py-0 px-2"
                                    style={{ fontSize: 11 }}
                                    disabled={busy !== ''}
                                    onClick={() => void runSingle(row.college_slug, [sec])}
                                    title={`Start ${sec.replace(/_/g, ' ')} only`}
                                  >
                                    Start
                                  </button>
                                </div>
                              ))}
                            </div>
                          </div>
                        )}
                      </td>
                      <td style={{ padding: '8px 12px', whiteSpace: 'nowrap' }}>
                        {row.qs_rank ? (
                          <span className="badge bg-light text-dark border" title={row.qs_score ? `Score ${row.qs_score}` : ''}>
                            QS {row.qs_year} · #{row.qs_rank}
                          </span>
                        ) : <span className="text-muted">—</span>}
                      </td>
                      <td style={{ padding: '8px 12px', whiteSpace: 'nowrap' }}>
                        {row.scheduled_for ? (
                          <span className={`badge ${row.schedule_enabled === false ? 'bg-secondary' : 'bg-info text-dark'}`} title={row.schedule_force ? 'force on scheduled run' : ''}>
                            {new Date(row.scheduled_for).toLocaleDateString()}
                          </span>
                        ) : <span className="text-muted">—</span>}
                      </td>
                      <td style={{ padding: '8px 12px', whiteSpace: 'nowrap' }}>
                        <div className="d-flex gap-1">
                          {row.target_status === 'done' && (
                            <a className="btn btn-sm btn-outline-success py-0 px-2" href={`/college-details/${encodeURIComponent(row.college_name)}`} target="_blank" rel="noreferrer">View</a>
                          )}
                          <button
                            className="btn btn-sm btn-primary py-0 px-2"
                            disabled={row.target_status === 'done'}
                            title={row.target_status === 'done' ? 'Already done — use Force to re-run' : 'Run only the missing sections'}
                            onClick={() => openRun([row.college_slug], false, missingSections(row))}
                          >
                            Start
                          </button>
                          {(row.sections_done ?? 0) > 0 && (row.sections_done ?? 0) < 12 && (
                            <button
                              className="btn btn-sm btn-outline-primary py-0 px-2"
                              title="Run only the missing sections"
                              onClick={() => openRun([row.college_slug], false, missingSections(row))}
                            >
                              Start Remaining
                            </button>
                          )}
                          <button className="btn btn-sm btn-outline-danger py-0 px-2" onClick={() => openRun([row.college_slug], true)}>Force</button>
                          <button className="btn btn-sm btn-outline-secondary py-0 px-2" onClick={() => void openYears(row.college_slug, row.college_name)} title="Year history">Years</button>
                          <button className="btn btn-sm btn-outline-secondary py-0 px-2" onClick={() => void openSchedule(row.college_slug)}>Schedule</button>
                        </div>
                      </td>
                    </tr>
                  ))}
              </tbody>
            </table>
          </div>
        </div>
        <div className="d-flex justify-content-between align-items-center mt-3" style={{ fontSize: 13 }}>
          <span className="text-muted">Page {page} of {totalPages} · {total} colleges</span>
          <div className="d-flex gap-2">
            <button className="btn btn-sm btn-outline-secondary" disabled={page <= 1} onClick={() => setPage((p) => Math.max(1, p - 1))}>Previous</button>
            <button className="btn btn-sm btn-outline-secondary" disabled={page >= totalPages} onClick={() => setPage((p) => Math.min(totalPages, p + 1))}>Next</button>
          </div>
        </div>
      </div>

      {run && (
        <div style={{ position: 'fixed', inset: 0, background: 'rgba(7,6,66,.45)', zIndex: 2000, display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16 }}>
          <div className="card border-0 shadow-lg" style={{ width: 520, maxWidth: '100%' }}>
            <div className="card-body">
              <h5 className="mb-2">Run scraper</h5>
              <p className="text-muted mb-3" style={{ fontSize: 13 }}>{run.slugs.length} college(s) · choose the 12 sections</p>
              <div className="d-flex flex-wrap gap-2 mb-3">
                {SECTIONS.map((s) => (
                  <label key={s} className="form-check form-check-inline" style={{ fontSize: 12 }}>
                    <input className="form-check-input" type="checkbox" checked={run.sections.includes(s)} onChange={() => setRun({ ...run, sections: run.sections.includes(s) ? run.sections.filter((x) => x !== s) : [...run.sections, s] })} />
                    {s.replace(/_/g, ' ')}
                  </label>
                ))}
              </div>
              <label className="form-check mb-3" style={{ fontSize: 13 }}>
                <input className="form-check-input" type="checkbox" checked={run.force} onChange={(e) => setRun({ ...run, force: e.target.checked })} />
                Force re-scrape (ignore done/cache, compare + merge)
              </label>
              <div className="d-flex justify-content-end gap-2">
                <button className="btn btn-sm btn-outline-secondary" onClick={() => setRun(null)}>Cancel</button>
                <button className="btn btn-sm btn-primary" disabled={busy === 'run' || run.sections.length === 0} onClick={() => void submitRun()}>{busy === 'run' ? 'Starting…' : 'Run'}</button>
              </div>
            </div>
          </div>
        </div>
      )}

      {mergePreview && (
        <div style={{ position: 'fixed', inset: 0, background: 'rgba(7,6,66,.45)', zIndex: 2000, display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16 }}>
          <div className="card border-0 shadow-lg" style={{ width: 620, maxWidth: '100%', maxHeight: '85vh', overflowY: 'auto' }}>
            <div className="card-body">
              <div className="d-flex justify-content-between align-items-start mb-2">
                <h5 className="mb-0">Merge duplicate colleges</h5>
                <button className="btn btn-sm btn-link p-0" disabled={busy === 'merge-confirm'} onClick={() => setMergePreview(null)}>✕</button>
              </div>
              <p className="text-muted mb-2" style={{ fontSize: 13 }}>
                Found <strong>{mergePreview.groups}</strong> duplicate group(s) ({mergePreview.merged} rows).
                Year data, jobs and schedules are moved to the kept college.
              </p>
              <ul className="mb-3 ps-3" style={{ fontSize: 13 }}>
                {(mergePreview.details || []).slice(0, 12).map((g: any, i: number) => (
                  <li key={`merge-${i}`} className="mb-1">
                    <strong>{g.keep}</strong> ← {g.remove.join(', ')}
                  </li>
                ))}
                {mergePreview.groups > 12 && <li className="text-muted">…and {mergePreview.groups - 12} more group(s)</li>}
              </ul>
              <div className="d-flex justify-content-end gap-2">
                <button className="btn btn-sm btn-outline-secondary" disabled={busy === 'merge-confirm'} onClick={() => setMergePreview(null)}>Cancel</button>
                <button className="btn btn-sm btn-danger" disabled={busy === 'merge-confirm'} onClick={() => void confirmMergeDuplicates()}>
                  {busy === 'merge-confirm' ? 'Merging…' : 'Merge duplicates'}
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {jobsOpen && (
        <div style={{ position: 'fixed', inset: 0, background: 'rgba(7,6,66,.45)', zIndex: 2000, display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16 }}>
          <div className="card border-0 shadow-lg" style={{ width: 900, maxWidth: '100%' }}>
            <div className="card-body">
              <div className="d-flex justify-content-between align-items-start mb-2">
                <div>
                  <h5 className="mb-0">Scrape jobs</h5>
                  <p className="text-muted mb-0" style={{ fontSize: 12 }}>Last 50 runs through the control plane</p>
                </div>
                <div className="d-flex gap-2">
                  <button className="btn btn-sm btn-outline-secondary" onClick={() => void openJobs()}>Refresh</button>
                  <button className="btn btn-sm btn-outline-secondary" onClick={() => setJobsOpen(false)}>Close</button>
                </div>
              </div>
              <div className="table-responsive" style={{ maxHeight: 460, overflowY: 'auto' }}>
                <table className="table table-sm align-middle mb-0" style={{ fontSize: 12 }}>
                  <thead><tr><th>Created</th><th>College</th><th>Year</th><th>Mode</th><th>Status</th><th>Sections</th><th>Error</th></tr></thead>
                  <tbody>
                    {jobsLoading ? <tr><td colSpan={7} className="text-center py-3 text-muted">Loading…</td></tr>
                    : jobs.length === 0 ? <tr><td colSpan={7} className="text-center py-3 text-muted">No jobs yet.</td></tr>
                    : jobs.map((j) => (
                      <tr key={j.job_id}>
                        <td className="text-muted">{j.created_at ? new Date(j.created_at).toLocaleString() : '—'}</td>
                        <td>
                          <div style={{ fontWeight: 600 }}>{j.college_name}</div>
                          <div className="text-muted" style={{ fontSize: 10 }}>{j.country}</div>
                        </td>
                        <td>{j.year}</td>
                        <td><span className={`badge ${j.force ? 'bg-warning text-dark' : 'bg-secondary'}`}>{j.force ? 'force' : 'normal'}</span></td>
                        <td><span className={`badge ${j.status === 'done' ? 'bg-success' : j.status === 'running' ? 'bg-info text-dark' : j.status === 'partial' ? 'bg-warning text-dark' : j.status === 'failed' ? 'bg-danger' : 'bg-secondary'}`}>{j.status}</span></td>
                        <td>{j.sections_done}/{j.sections_requested || 12}</td>
                        <td className="text-danger" style={{ maxWidth: 180, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }} title={j.error || ''}>{j.error || ''}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </div>
      )}

      {importOpen && (
        <div style={{ position: 'fixed', inset: 0, background: 'rgba(7,6,66,.45)', zIndex: 2000, display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16 }}>
          <div className="card border-0 shadow-lg" style={{ width: 560, maxWidth: '100%' }}>
            <div className="card-body">
              <div className="d-flex justify-content-between align-items-start mb-2">
                <div>
                  <h5 className="mb-0">Import from Excel</h5>
                  <p className="text-muted mb-0" style={{ fontSize: 12 }}>Download the template, fill it, then upload.</p>
                </div>
                <button className="btn btn-sm btn-outline-secondary" onClick={() => setImportOpen(false)}>Close</button>
              </div>

              <div className="border rounded p-2 mb-3" style={{ fontSize: 13 }}>
                <div className="fw-semibold mb-1">1. Template</div>
                <div className="text-muted mb-2" style={{ fontSize: 12 }}>
                  Columns: <code>college_name, country, website, city, state, notes</code> — only the first two are required.
                </div>
                <button className="btn btn-sm btn-outline-primary" onClick={() => void downloadTemplate()}>
                  <i className="fas fa-download me-1" /> Download template (.xlsx)
                </button>
              </div>

              <div className="border rounded p-2 mb-3" style={{ fontSize: 13 }}>
                <div className="fw-semibold mb-1">2. Upload your file</div>
                <input className="form-control form-control-sm mb-2" type="file" accept=".xlsx,.csv" style={{ display: 'block' }}
                  onChange={(e) => setImportFile(e.target.files?.[0] || null)} />
                <button className="btn btn-sm btn-primary" disabled={!importFile || busy === 'import'} onClick={() => void uploadExcel()}>
                  {busy === 'import' ? 'Importing…' : 'Upload & import'}
                </button>
              </div>

              {importResult && (
                <div className="alert alert-info py-2 mb-2" style={{ fontSize: 12 }}>
                  <strong>{importResult.rows}</strong> rows read · <strong>{importResult.inserted}</strong> added ·{' '}
                  <strong>{importResult.updated}</strong> updated · <strong>{importResult.skipped}</strong> skipped
                  {Array.isArray(importResult.errors) && importResult.errors.length > 0 && (
                    <ul className="mb-0 mt-1" style={{ maxHeight: 110, overflowY: 'auto' }}>
                      {importResult.errors.slice(0, 20).map((e: string, i: number) => <li key={i}>{e}</li>)}
                    </ul>
                  )}
                </div>
              )}

              <div className="d-flex justify-content-between align-items-center">
                <div className="d-flex gap-3">
                  <button className="btn btn-sm btn-link p-0" onClick={() => void importColleges()} disabled={busy !== ''}>
                    Reload built-in list
                  </button>
                  <button className="btn btn-sm btn-link p-0 text-danger" onClick={() => void mergeDuplicates()} disabled={busy !== ''}>
                    Merge duplicate colleges
                  </button>
                </div>
                <button className="btn btn-sm btn-outline-secondary" onClick={() => setImportOpen(false)}>Done</button>
              </div>
            </div>
          </div>
        </div>
      )}

      {years && (
        <div style={{ position: 'fixed', inset: 0, background: 'rgba(7,6,66,.45)', zIndex: 2000, display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16 }}>
          <div className="card border-0 shadow-lg" style={{ width: 620, maxWidth: '100%' }}>
            <div className="card-body">
              <div className="d-flex justify-content-between align-items-start mb-2">
                <div>
                  <h5 className="mb-0">{years.name}</h5>
                  <p className="text-muted mb-0" style={{ fontSize: 12 }}>Stored edition years</p>
                </div>
                <button className="btn btn-sm btn-outline-secondary" onClick={() => setYears(null)}>Close</button>
              </div>
              {years.rows.length === 0 ? (
                <p className="text-muted mb-0" style={{ fontSize: 13 }}>No years scraped yet.</p>
              ) : (
                <div className="table-responsive">
                  <table className="table table-sm align-middle mb-2" style={{ fontSize: 12 }}>
                    <thead><tr><th>Year</th><th>Status</th><th>Sections</th><th>Completed</th></tr></thead>
                    <tbody>
                      {years.rows.map((y) => (
                        <tr key={y.year}>
                          <td><strong>{y.year}</strong></td>
                          <td>
                            <span className={`badge ${y.status === 'done' ? 'bg-success' : y.status === 'running' ? 'bg-info text-dark' : y.status === 'partial' ? 'bg-warning text-dark' : 'bg-secondary'}`}>{y.status}</span>
                          </td>
                          <td>{y.sections_done ?? 0}/{y.sections_requested ?? 12}</td>
                          <td className="text-muted">{y.completed_at ? new Date(y.completed_at).toLocaleString() : '—'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              {years.rows[0]?.sections && (
                <div className="mt-3">
                  <div className="text-muted mb-1" style={{ fontSize: 11 }}>
                    Sections · {years.rows[0].year} · click a section that is not done to re-run only that section
                  </div>
                  <div className="d-flex flex-wrap gap-1">
                    {SECTIONS.map((sec) => {
                      const st = String(years.rows[0].sections?.[sec] || 'unknown');
                      const isDone = st === 'done' || st === 'no_changes';
                      return (
                        <button
                          key={sec}
                          disabled={isDone || busy === `retry-${sec}`}
                          className={`btn btn-sm py-0 px-2 ${isDone ? 'btn-outline-success' : 'btn-outline-warning'}`}
                          title={isDone ? st : 'Click to re-run this section only'}
                          onClick={() => void retrySection(years.slug, years.rows[0].year, sec)}
                          style={{ fontSize: 11 }}
                        >
                          {sec.replace(/_/g, ' ')} · {st}
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}
              <a className="btn btn-sm btn-outline-success mt-3 d-inline-block" href={`/college-details/${encodeURIComponent(years.name)}`} target="_blank" rel="noreferrer">
                Open college page
              </a>
            </div>
          </div>
        </div>
      )}

      {bulkSchedule && (
        <div style={{ position: 'fixed', inset: 0, background: 'rgba(7,6,66,.45)', zIndex: 2000, display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16 }}>
          <div className="card border-0 shadow-lg" style={{ width: 480, maxWidth: '100%' }}>
            <div className="card-body">
              <h5 className="mb-2">Schedule selected colleges</h5>
              <p className="text-muted mb-3" style={{ fontSize: 13 }}>{selectAllMatching ? `all ${total} matching college(s)` : `${bulkSchedule.slugs.length} college(s)`} · all 12 sections</p>
              <label className="form-label" style={{ fontSize: 12 }}>Next run</label>
              <DateSelects value={bulkSchedule.next} onChange={(v) => setBulkSchedule({ ...bulkSchedule, next: v })} />
              <div className="form-text mb-2" style={{ fontSize: 11 }}>
                Will write edition year <strong>{editionYearFor(bulkSchedule.next)}</strong> for every selected college (cutoff 07-07).
              </div>
              <label className="form-check mb-2" style={{ fontSize: 13 }}>
                <input className="form-check-input" type="checkbox" checked={bulkSchedule.enabled} onChange={(e) => setBulkSchedule({ ...bulkSchedule, enabled: e.target.checked })} />
                Schedule enabled
              </label>
              <label className="form-check mb-3" style={{ fontSize: 13 }}>
                <input className="form-check-input" type="checkbox" checked={bulkSchedule.force} onChange={(e) => setBulkSchedule({ ...bulkSchedule, force: e.target.checked })} />
                Force on scheduled run
              </label>
              <div className="d-flex justify-content-end gap-2">
                <button className="btn btn-sm btn-outline-secondary" onClick={() => setBulkSchedule(null)}>Cancel</button>
                <button className="btn btn-sm btn-primary" disabled={busy === 'bulk-schedule'} onClick={() => void submitBulkSchedule()}>Save</button>
              </div>
            </div>
          </div>
        </div>
      )}

      {schedule && (
        <div style={{ position: 'fixed', inset: 0, background: 'rgba(7,6,66,.45)', zIndex: 2000, display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16 }}>
          <div className="card border-0 shadow-lg" style={{ width: 440, maxWidth: '100%' }}>
            <div className="card-body">
              <h5 className="mb-3">Schedule college</h5>
              <p className="text-muted mb-3" style={{ fontSize: 12 }}>
                {schedule.existing ? 'Editing the saved schedule.' : 'No schedule yet.'}
              </p>
              <label className="form-label" style={{ fontSize: 12 }}>Next run</label>
              <DateSelects value={schedule.next} onChange={(v) => setSchedule({ ...schedule, next: v })} />
              <div className="form-text mb-2" style={{ fontSize: 11 }}>
                Will write edition year <strong>{editionYearFor(schedule.next)}</strong> (cutoff 07-07).
              </div>
              <label className="form-check mb-2" style={{ fontSize: 13 }}>
                <input className="form-check-input" type="checkbox" checked={schedule.enabled} onChange={(e) => setSchedule({ ...schedule, enabled: e.target.checked })} />
                Schedule enabled
              </label>
              <label className="form-check mb-3" style={{ fontSize: 13 }}>
                <input className="form-check-input" type="checkbox" checked={schedule.force} onChange={(e) => setSchedule({ ...schedule, force: e.target.checked })} />
                Force on scheduled run
              </label>
              <div className="d-flex justify-content-end gap-2">
                <button className="btn btn-sm btn-outline-secondary" onClick={() => setSchedule(null)}>Cancel</button>
                {schedule.existing && schedule.enabled && (
                  <button className="btn btn-sm btn-outline-danger" onClick={() => setSchedule({ ...schedule, enabled: false })}>Pause</button>
                )}
                <button className="btn btn-sm btn-primary" disabled={busy === 'schedule'} onClick={() => void saveSchedule()}>Save</button>
              </div>
            </div>
          </div>
        </div>
      )}
    </AdminLayout>
  );
}
