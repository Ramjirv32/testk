'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import { API_URL } from '@/lib/config';
import AdminPagination from './AdminPagination';

/**
 * QS ranking data table.
 *
 * The public list is a card projection; this table is the source of truth:
 * a year picker (oldest first), 30 rows per page, and a plain form editor so
 * a non-technical admin can correct a row without touching JSON.
 */

interface Row {
    id: string;
    name?: string;
    rank?: string;
    rank_order?: number;
    score?: string;
    score_number?: number;
    country?: string;
    location?: string;
    inner_url?: string;
    key?: string;
    logo_url?: string;
    logo_path?: string;
    is_qs_ranked?: boolean;
    tied?: boolean;
    source?: string;
    raw_text?: string;
    source_pages?: number[];
    ranking_year?: number;
    created_at?: string;
    updated_at?: string;
    [key: string]: unknown;
}

interface FormState {
    name: string;
    ranking_year: string;
    rank: string;
    rank_order: string;
    score: string;
    score_number: string;
    country: string;
    location: string;
    inner_url: string;
    key: string;
    logo_url: string;
    logo_path: string;
    source: string;
    raw_text: string;
    source_pages: string;
    is_qs_ranked: boolean;
    tied: boolean;
}

const PER_PAGE = 30;

const EMPTY_FORM: FormState = {
    name: '', ranking_year: '', rank: '', rank_order: '', score: '', score_number: '',
    country: '', location: '', inner_url: '', key: '', logo_url: '', logo_path: '',
    source: 'QS', raw_text: '', source_pages: '', is_qs_ranked: true, tied: false,
};

/** "1201-1400" -> 1201, "=530" -> 530, "1401+" -> 1401. */
function rankOrderFrom(rank: string): number {
    const m = /(\d+)/.exec(rank || '');
    return m ? Number(m[1]) : 0;
}

function scoreNumberFrom(score: string): number {
    const n = Number(String(score || '').replace(/[^0-9.]/g, ''));
    return Number.isFinite(n) ? n : 0;
}

export default function QSRankingData() {
    const [years, setYears] = useState<{ year: number; count: number }[]>([]);
    const [year, setYear] = useState('');
    const [search, setSearch] = useState('');
    const [rows, setRows] = useState<Row[]>([]);
    const [page, setPage] = useState(1);
    const [pages, setPages] = useState(1);
    const [total, setTotal] = useState(0);
    const [loading, setLoading] = useState(false);
    const [notice, setNotice] = useState('');
    const [error, setError] = useState('');

    // editor
    const [editing, setEditing] = useState<Row | null>(null);
    const [formOpen, setFormOpen] = useState(false);
    const [form, setForm] = useState<FormState>(EMPTY_FORM);
    const [saving, setSaving] = useState(false);
    const [editorError, setEditorError] = useState('');

    // import
    const [importOpen, setImportOpen] = useState(false);
    const [importYear, setImportYear] = useState('');
    const [importJson, setImportJson] = useState('');
    const [importBusy, setImportBusy] = useState(false);
    const [importResult, setImportResult] = useState('');
    const fileRef = useRef<HTMLInputElement | null>(null);

    // schedule
    const [schedule, setSchedule] = useState<{ rescrape_enabled: boolean; rescrape_date: string; source_year: number; target_year: number } | null>(null);
    const [scheduleBusy, setScheduleBusy] = useState(false);
    const [scheduleNotice, setScheduleNotice] = useState('');

    const loadYears = useCallback(async () => {
        try {
            const res = await fetch(`${API_URL}/api/admin/qs-rankings/years`, { credentials: 'include' });
            const data = await res.json().catch(() => null);
            const list = Array.isArray(data?.years) ? data.years : [];
            setYears(list);
            if (!year && list.length > 0) {
                setYear(String(list[list.length - 1].year));
            }
        } catch {
            setError('Could not load the year list.');
        }
    }, [year]);

    const loadRows = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const params = new URLSearchParams({ page: String(page), limit: String(PER_PAGE) });
            if (year) params.set('year', year);
            if (search.trim()) params.set('search', search.trim());
            const res = await fetch(`${API_URL}/api/admin/qs-rankings/data?${params.toString()}`, { credentials: 'include' });
            const data = await res.json().catch(() => null);
            if (!res.ok) {
                setRows([]);
                setError(data?.error || 'Could not load ranking data.');
                return;
            }
            setRows(Array.isArray(data?.rows) ? data.rows : []);
            setTotal(Number(data?.total) || 0);
            setPages(Math.max(1, Number(data?.pages) || 1));
        } catch {
            setError('Could not load ranking data.');
        } finally {
            setLoading(false);
        }
    }, [page, search, year]);

    useEffect(() => {
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/admin/qs-rankings/schedule-settings`, { credentials: 'include' });
                const data = await res.json().catch(() => null);
                if (res.ok && data) {
                    setSchedule({
                        rescrape_enabled: !!data.rescrape_enabled,
                        rescrape_date: String(data.rescrape_date || ''),
                        source_year: Number(data.source_year) || new Date().getFullYear() + 1,
                        target_year: Number(data.target_year) || new Date().getFullYear() + 2,
                    });
                }
            } catch {
                /* the card simply stays hidden */
            }
        })();
    }, []);

    useEffect(() => { void loadYears(); }, [loadYears]);
    useEffect(() => { void loadRows(); }, [loadRows]);

    useEffect(() => {
        const t = setTimeout(() => setPage(1), 350);
        return () => clearTimeout(t);
    }, [search, year]);

    const openEditor = (row: Row | null) => {
        setEditing(row);
        setEditorError('');
        setNotice('');
        if (row) {
            setForm({
                name: String(row.name || ''),
                ranking_year: String(row.ranking_year ?? ''),
                rank: String(row.rank || ''),
                rank_order: String(row.rank_order ?? ''),
                score: String(row.score || ''),
                score_number: String(row.score_number ?? ''),
                country: String(row.country || ''),
                location: String(row.location || ''),
                inner_url: String(row.inner_url || ''),
                key: String(row.key || ''),
                logo_url: String(row.logo_url || ''),
                logo_path: String(row.logo_path || ''),
                source: String(row.source || 'QS'),
                raw_text: String(row.raw_text || ''),
                source_pages: Array.isArray(row.source_pages) ? row.source_pages.join(', ') : '',
                is_qs_ranked: row.is_qs_ranked !== false,
                tied: !!row.tied,
            });
        } else {
            setForm({
                ...EMPTY_FORM,
                ranking_year: year || String(new Date().getFullYear() + 1),
            });
        }
        setFormOpen(true);
    };

    const setField = <K extends keyof FormState>(key: K, value: FormState[K]) => {
        setForm((prev) => {
            const next = { ...prev, [key]: value };
            // Keep the derived columns in sync unless the admin typed them.
            if (key === 'rank' && !prev.rank_order) {
                next.rank_order = String(rankOrderFrom(String(value)));
            }
            if (key === 'score' && !prev.score_number) {
                next.score_number = String(scoreNumberFrom(String(value)));
            }
            return next;
        });
    };

    const saveEditor = async () => {
        setEditorError('');
        const name = form.name.trim();
        const yearValue = Number(form.ranking_year);
        if (!name) {
            setEditorError('University name is required.');
            return;
        }
        if (!Number.isFinite(yearValue) || yearValue < 2000 || yearValue > 2100) {
            setEditorError('Ranking year must be between 2000 and 2100.');
            return;
        }

        const pages = form.source_pages
            .split(',')
            .map((p) => Number(p.trim()))
            .filter((n) => Number.isFinite(n) && n > 0);

        const payload: Record<string, unknown> = {
            name,
            ranking_year: yearValue,
            rank: form.rank.trim(),
            rank_order: Number(form.rank_order) || rankOrderFrom(form.rank),
            score: form.score.trim(),
            score_number: Number(form.score_number) || scoreNumberFrom(form.score),
            country: form.country.trim(),
            location: form.location.trim(),
            inner_url: form.inner_url.trim(),
            key: form.key.trim() || form.inner_url.trim() || name.toLowerCase(),
            logo_url: form.logo_url.trim(),
            logo_path: form.logo_path.trim(),
            source: form.source.trim() || 'QS',
            raw_text: form.raw_text,
            source_pages: pages,
            is_qs_ranked: form.is_qs_ranked,
            tied: form.tied,
        };

        setSaving(true);
        try {
            const url = editing
                ? `${API_URL}/api/admin/qs-rankings/data/${encodeURIComponent(editing.id)}`
                : `${API_URL}/api/admin/qs-rankings/data`;
            const res = await fetch(url, {
                method: editing ? 'PUT' : 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(payload),
            });
            const data = await res.json().catch(() => null);
            if (!res.ok) {
                setEditorError(data?.error || 'Could not save the record.');
                return;
            }
            setFormOpen(false);
            setEditing(null);
            setNotice(editing ? 'Record updated.' : 'Record created.');
            await Promise.all([loadRows(), loadYears()]);
        } catch {
            setEditorError('Could not save the record.');
        } finally {
            setSaving(false);
        }
    };

    const remove = async (row: Row) => {
        if (!confirm(`Delete ${row.name || 'this record'} (${row.ranking_year || ''})?`)) return;
        setNotice('');
        try {
            const res = await fetch(`${API_URL}/api/admin/qs-rankings/data/${encodeURIComponent(row.id)}`, {
                method: 'DELETE',
                credentials: 'include',
            });
            const data = await res.json().catch(() => null);
            if (!res.ok) {
                setError(data?.error || 'Could not delete the record.');
                return;
            }
            setNotice('Record deleted.');
            await Promise.all([loadRows(), loadYears()]);
        } catch {
            setError('Could not delete the record.');
        }
    };

    const runImport = async () => {
        setImportResult('');
        let parsed: unknown;
        try {
            parsed = JSON.parse(importJson);
        } catch {
            setImportResult('The JSON is not valid.');
            return;
        }
        let body: Record<string, unknown>;
        if (Array.isArray(parsed)) {
            body = { year: Number(importYear) || 0, universities: parsed };
        } else if (parsed && typeof parsed === 'object' && Array.isArray((parsed as Record<string, unknown>).universities)) {
            body = { ...(parsed as Record<string, unknown>) };
            if (importYear) body.year = Number(importYear);
        } else {
            setImportResult('Expected the scraper JSON ({"year":…,"universities":[…]}) or an array.');
            return;
        }
        setImportBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/qs-rankings/data/import`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });
            const data = await res.json().catch(() => null);
            if (!res.ok) {
                setImportResult(data?.error || 'Import failed.');
                return;
            }
            setImportResult(`Imported: ${data.inserted} new, ${data.updated} updated, ${data.skipped} skipped (${data.rows} rows).`);
            await Promise.all([loadRows(), loadYears()]);
        } catch {
            setImportResult('Import failed.');
        } finally {
            setImportBusy(false);
        }
    };

    const pickFile = (file: File | null) => {
        if (!file) return;
        const reader = new FileReader();
        reader.onload = () => {
            const text = String(reader.result || '');
            setImportJson(text);
            try {
                const parsed = JSON.parse(text);
                if (parsed && !Array.isArray(parsed) && parsed.year) setImportYear(String(parsed.year));
            } catch {
                /* leave the year selector as-is */
            }
        };
        reader.readAsText(file);
    };

    const input = (
        key: keyof FormState,
        label: string,
        opts: { type?: string; placeholder?: string; span?: number; help?: string; disabled?: boolean } = {},
    ) => (
        <div className={opts.span ? `col-md-${opts.span}` : 'col-md-6'}>
            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>{label}</label>
            <input
                className="form-control form-control-sm"
                type={opts.type || 'text'}
                value={String(form[key] ?? '')}
                placeholder={opts.placeholder}
                disabled={opts.disabled}
                onChange={(e) => setField(key, e.target.value as FormState[typeof key])}
            />
            {opts.help && <div className="form-text" style={{ fontSize: 11 }}>{opts.help}</div>}
        </div>
    );

    return (
        <div className="mt-4">
            <div className="d-flex flex-wrap justify-content-between align-items-center gap-2 mb-3">
                <div>
                    <h3 className="h5 mb-1">QS Ranking data</h3>
                    <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                        Every ranked row, straight from MongoDB. {total.toLocaleString()} records{year ? ` in ${year}` : ''}.
                    </p>
                </div>
                <div className="d-flex flex-wrap gap-2">
                    <button type="button" className="btn btn-outline-secondary btn-sm" onClick={() => openEditor(null)}>
                        Add record
                    </button>
                    <button type="button" className="btn btn-outline-secondary btn-sm" onClick={() => setImportOpen((v) => !v)}>
                        Import JSON
                    </button>
                    <button type="button" className="btn btn-outline-secondary btn-sm" onClick={() => void loadRows()}>
                        Refresh
                    </button>
                </div>
            </div>

            {importOpen && (
                <div className="card mb-3">
                    <div className="card-body">
                        <h6 className="mb-2">Import the scraper JSON</h6>
                        <div className="row g-2 align-items-end">
                            <div className="col-md-3">
                                <label className="form-label" style={{ fontSize: 12 }}>Year</label>
                                <input
                                    className="form-control form-control-sm"
                                    value={importYear}
                                    onChange={(e) => setImportYear(e.target.value.replace(/[^0-9]/g, ''))}
                                    placeholder="2028"
                                />
                            </div>
                            <div className="col-md-5">
                                <label className="form-label" style={{ fontSize: 12 }}>File</label>
                                <input
                                    ref={fileRef}
                                    type="file"
                                    accept="application/json,.json"
                                    className="form-control form-control-sm"
                                    onChange={(e) => pickFile(e.target.files?.[0] || null)}
                                />
                            </div>
                            <div className="col-md-4 d-flex gap-2">
                                <button type="button" className="btn btn-primary btn-sm" disabled={importBusy || !importJson} onClick={() => void runImport()}>
                                    {importBusy ? 'Importing…' : 'Import'}
                                </button>
                                <button
                                    type="button"
                                    className="btn btn-outline-secondary btn-sm"
                                    onClick={() => { setImportJson(''); setImportResult(''); if (fileRef.current) fileRef.current.value = ''; }}
                                >
                                    Clear
                                </button>
                            </div>
                        </div>
                        <textarea
                            className="form-control mt-2"
                            rows={4}
                            style={{ fontFamily: 'monospace', fontSize: 12 }}
                            placeholder='{"year": 2028, "universities": [ … ]} or paste the array'
                            value={importJson}
                            onChange={(e) => setImportJson(e.target.value)}
                        />
                        {importResult && <div className="alert alert-info py-2 mt-2 mb-0" style={{ fontSize: 13 }}>{importResult}</div>}
                    </div>
                </div>
            )}

            {schedule && (
                <div className="card mb-3">
                    <div className="card-body">
                        <div className="d-flex flex-wrap justify-content-between align-items-center gap-2">
                            <div>
                                <h6 className="mb-1">Yearly re-scrape schedule</h6>
                                <p className="text-muted mb-0" style={{ fontSize: 12 }}>
                                    Before the switch date a run writes <strong>{schedule.source_year}</strong>; on/after it writes <strong>{schedule.target_year}</strong>.
                                    Disable to always write {schedule.source_year}.
                                </p>
                            </div>
                            <div className="form-check form-switch">
                                <input
                                    className="form-check-input"
                                    type="checkbox"
                                    id="rescrape-enabled"
                                    checked={schedule.rescrape_enabled}
                                    onChange={(e) => setSchedule({ ...schedule, rescrape_enabled: e.target.checked })}
                                />
                                <label className="form-check-label" htmlFor="rescrape-enabled" style={{ fontSize: 13 }}>
                                    Re-scrape enabled
                                </label>
                            </div>
                        </div>
                        <div className="row g-2 align-items-end mt-2">
                            <div className="col-md-3">
                                <label className="form-label" style={{ fontSize: 12 }}>Switch date</label>
                                <input type="date" className="form-control form-control-sm" value={schedule.rescrape_date}
                                    onChange={(e) => setSchedule({ ...schedule, rescrape_date: e.target.value })} disabled={!schedule.rescrape_enabled} />
                            </div>
                            <div className="col-md-4">
                                <label className="form-label" style={{ fontSize: 12 }}>Editions (auto)</label>
                                <div className="form-control form-control-sm bg-light" style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                                    <strong>{schedule.source_year}</strong>
                                    <span className="text-muted">→ after the switch date →</span>
                                    <strong>{schedule.target_year}</strong>
                                </div>
                                <div className="form-text" style={{ fontSize: 11 }}>
                                    Calculated from today&apos;s year and updated automatically each year.
                                </div>
                            </div>
                            <div className="col-md-2">
                                <button type="button" className="btn btn-primary btn-sm" disabled={scheduleBusy}
                                    onClick={async () => {
                                        setScheduleBusy(true); setScheduleNotice('');
                                        try {
                                            const res = await fetch(`${API_URL}/api/admin/qs-rankings/schedule-settings`, {
                                                method: 'PUT', credentials: 'include',
                                                headers: { 'Content-Type': 'application/json' },
                                                body: JSON.stringify(schedule),
                                            });
                                            const data = await res.json().catch(() => null);
                                            if (!res.ok) { setScheduleNotice(data?.error || 'Could not save the schedule.'); return; }
                                            setSchedule({
                                                rescrape_enabled: !!data.rescrape_enabled,
                                                rescrape_date: String(data.rescrape_date || ''),
                                                source_year: Number(data.source_year),
                                                target_year: Number(data.target_year),
                                            });
                                            setScheduleNotice('Schedule saved. The next scrape uses it.');
                                        } catch { setScheduleNotice('Could not save the schedule.'); }
                                        finally { setScheduleBusy(false); }
                                    }}>
                                    {scheduleBusy ? 'Saving…' : 'Save schedule'}
                                </button>
                            </div>
                        </div>
                        {scheduleNotice && <div className="alert alert-info py-2 mt-2 mb-0" style={{ fontSize: 13 }}>{scheduleNotice}</div>}
                    </div>
                </div>
            )}

            <div className="d-flex flex-wrap gap-2 mb-3">
                <select className="form-select form-select-sm" style={{ maxWidth: 190 }} value={year} onChange={(e) => setYear(e.target.value)} aria-label="Ranking year">
                    <option value="">All years</option>
                    {years.map((y) => (
                        <option key={y.year} value={y.year}>{y.year} ({y.count.toLocaleString()})</option>
                    ))}
                </select>
                <input
                    className="form-control form-control-sm"
                    style={{ maxWidth: 320 }}
                    placeholder="Search university, country, location or rank…"
                    value={search}
                    onChange={(e) => setSearch(e.target.value)}
                />
            </div>

            {notice && <div className="alert alert-success py-2">{notice}</div>}
            {error && <div className="alert alert-danger py-2">{error}</div>}

            <div className="table-responsive" style={{ background: 'white', borderRadius: 10, border: '1px solid #e5e7eb' }}>
                <table className="table table-hover align-middle mb-0" style={{ fontSize: 13 }}>
                    <thead style={{ background: '#f9fafb' }}>
                        <tr>
                            <th style={{ padding: '12px 14px' }}>Rank</th>
                            <th style={{ padding: '12px 14px' }}>University</th>
                            <th style={{ padding: '12px 14px' }}>Country</th>
                            <th style={{ padding: '12px 14px' }}>Score</th>
                            <th style={{ padding: '12px 14px' }}>Year</th>
                            <th style={{ padding: '12px 14px', textAlign: 'right' }}>Actions</th>
                        </tr>
                    </thead>
                    <tbody>
                        {loading ? (
                            <tr><td colSpan={6} className="text-center py-4 text-muted">Loading records…</td></tr>
                        ) : rows.length === 0 ? (
                            <tr><td colSpan={6} className="text-center py-4 text-muted">No records for this selection.</td></tr>
                        ) : rows.map((row) => (
                            <tr key={row.id}>
                                <td style={{ padding: '10px 14px', fontWeight: 600 }}>{row.rank || '—'}</td>
                                <td style={{ padding: '10px 14px' }}>
                                    <div style={{ fontWeight: 600 }}>{row.name || '—'}</div>
                                    <div className="text-muted" style={{ fontSize: 11 }}>{row.location || ''}</div>
                                </td>
                                <td style={{ padding: '10px 14px' }}>{row.country || '—'}</td>
                                <td style={{ padding: '10px 14px' }}>{row.score || '—'}</td>
                                <td style={{ padding: '10px 14px' }}>{row.ranking_year || '—'}</td>
                                <td style={{ padding: '10px 14px', textAlign: 'right', whiteSpace: 'nowrap' }}>
                                    <button type="button" className="btn btn-sm btn-link p-1" onClick={() => openEditor(row)}>Edit</button>
                                    <button type="button" className="btn btn-sm btn-link p-1 text-danger" onClick={() => void remove(row)}>Delete</button>
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                <AdminPagination page={page} totalPages={pages} total={total} onChange={(p) => setPage(p)} itemLabel="rankings" />
            </div>

            {formOpen && (
                <div className="modal d-block" style={{ background: 'rgba(0,0,0,.45)' }} role="dialog" aria-modal="true">
                    <div className="modal-dialog modal-lg modal-dialog-scrollable">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">
                                    {editing ? `Edit: ${editing.name || 'record'} (${editing.ranking_year || ''})` : 'Add ranking record'}
                                </h5>
                                <button type="button" className="btn-close" aria-label="Close" onClick={() => { setFormOpen(false); setEditing(null); }} />
                            </div>
                            <div className="modal-body">
                                <div className="row g-3">
                                    {input('name', 'University name *', { span: 8, placeholder: 'Massachusetts Institute of Technology' })}
                                    {input('ranking_year', 'Ranking year *', { span: 4, type: 'number', placeholder: '2028' })}
                                    {input('rank', 'Rank', { span: 3, placeholder: 'e.g. 33 or 1201-1400' })}
                                    {input('rank_order', 'Rank order (sort)', { span: 3, type: 'number', help: 'Blank = first number in Rank' })}
                                    {input('score', 'Score', { span: 3, placeholder: 'e.g. 98.6 or n/a' })}
                                    {input('score_number', 'Score (number)', { span: 3, type: 'number', help: 'Blank = parsed from Score' })}
                                    {input('country', 'Country', { span: 4, placeholder: 'United States' })}
                                    {input('location', 'Location', { span: 8, placeholder: 'Cambridge, United States' })}
                                    {input('inner_url', 'QS profile URL', { span: 8, placeholder: 'https://www.topuniversities.com/universities/…' })}
                                    {input('key', 'Key (unique)', { span: 4, help: 'Blank = URL or name' })}
                                    {input('logo_url', 'Logo URL', { span: 6 })}
                                    {input('logo_path', 'Logo path', { span: 6 })}
                                    {input('source', 'Source', { span: 3, placeholder: 'QS' })}
                                    {input('source_pages', 'Source pages', { span: 5, placeholder: '1, 2', help: 'Comma separated page numbers' })}
                                    <div className="col-md-2">
                                        <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>Flags</label>
                                        <div className="form-check">
                                            <input className="form-check-input" type="checkbox" id="qs-ranked" checked={form.is_qs_ranked}
                                                onChange={(e) => setField('is_qs_ranked', e.target.checked)} />
                                            <label className="form-check-label" htmlFor="qs-ranked" style={{ fontSize: 12 }}>QS ranked</label>
                                        </div>
                                        <div className="form-check">
                                            <input className="form-check-input" type="checkbox" id="qs-tied" checked={form.tied}
                                                onChange={(e) => setField('tied', e.target.checked)} />
                                            <label className="form-check-label" htmlFor="qs-tied" style={{ fontSize: 12 }}>Tied (=)</label>
                                        </div>
                                    </div>
                                    <div className="col-12">
                                        <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>Raw text (from the QS page)</label>
                                        <textarea className="form-control" rows={3} style={{ fontSize: 12 }} value={form.raw_text}
                                            onChange={(e) => setField('raw_text', e.target.value)} />
                                    </div>
                                </div>
                                {editorError && <div className="alert alert-danger py-2 mt-3 mb-0">{editorError}</div>}
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => { setFormOpen(false); setEditing(null); }}>Cancel</button>
                                <button type="button" className="btn btn-primary" disabled={saving} onClick={() => void saveEditor()}>
                                    {saving ? 'Saving…' : 'Save'}
                                </button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
