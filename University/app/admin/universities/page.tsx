'use client';

import { Fragment, useCallback, useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import UniversityEditor from '@/components/admin/UniversityEditor';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { formatAdminDateTime } from '@/lib/admin-time';

interface University {
    _id: string;
    college_name: string;
    country: string;
    institution_type?: string;
    established?: number;
    approval_status?: string;
    approved_at?: string;
    approved_by?: string;
    updated_at?: string;
    website?: string;
    about?: string;
    summary?: string;
    location?: string;
    campus_area?: string;
    short_name?: string;
    recognition?: string;
    rankings?: unknown;
    fees?: unknown;
    placements?: unknown;
    admissions?: unknown;
    scholarships_detail?: unknown;
    departments?: unknown;
    ug_programs?: unknown;
    pg_programs?: unknown;
    phd_programs?: unknown;
    contact_info?: unknown;
    accreditations?: unknown;
    affiliations?: unknown;
}

type Tab = 'all' | 'approved' | 'pending' | 'rejected';

export default function AdminUniversitiesPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const [tab, setTab] = useState<Tab>('all');
    const [rows, setRows] = useState<University[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const [search, setSearch] = useState('');
    const [country, setCountry] = useState('All');
    const [countries, setCountries] = useState<string[]>([]);
    const [exporting, setExporting] = useState(false);
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    // Inline editing: the form expands inside the table, no modal.
    const [editingId, setEditingId] = useState<string>('');
    const [creating, setCreating] = useState(false);
    const [busyId, setBusyId] = useState('');
    const pageSize = 20;

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
            if (search.trim()) qs.set('q', search.trim());
            if (country !== 'All') qs.set('country', country);
            if (tab !== 'all') qs.set('status', tab);
            const res = await fetch(`${API_URL}/api/admin/universities?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            const data = await res.json();
            setRows(Array.isArray(data?.universities) ? data.universities : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load universities.');
        } finally {
            setLoading(false);
        }
    }, [page, search, tab, country]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 250);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => { setPage(1); }, [search, tab, country]);

    // /admin/approved redirects here with ?status=approved, and deep links may
    // set any tab.
    useEffect(() => {
        const requested = new URLSearchParams(window.location.search).get('status');
        if (requested === 'all' || requested === 'approved' || requested === 'pending' || requested === 'rejected') {
            setTab(requested);
        }
    }, []);

    // Distinct countries for the filter dropdown; fetched once per mount.
    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        let alive = true;
        void (async () => {
            try {
                const res = await fetch(`${API_URL}/api/admin/universities?page=1&limit=1&with_countries=1`, { credentials: 'include' });
                if (!res.ok) return;
                const data = await res.json();
                if (alive && Array.isArray(data?.countries)) setCountries(data.countries);
            } catch {
                // Non-fatal: the dropdown simply stays at "All countries".
            }
        })();
        return () => { alive = false; };
    }, [token, canAccessAdmin]);

    const act = async (row: University, action: 'approve' | 'reject' | 'pending' | 'delete') => {
        if (action === 'delete' && !confirm(`Delete ${row.college_name}? This cannot be undone.`)) return;
        if (action === 'reject' && !confirm(`Mark ${row.college_name} as rejected?`)) return;
        setBusyId(row._id);
        setError(''); setNotice('');
        try {
            const url = action === 'delete'
                ? `${API_URL}/api/admin/universities/${encodeURIComponent(row._id)}`
                : `${API_URL}/api/admin/universities/${encodeURIComponent(row._id)}/status`;
            const res = await fetch(url, {
                method: action === 'delete' ? 'DELETE' : 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: action === 'delete' ? undefined : JSON.stringify({ status: action === 'approve' ? 'approved' : action === 'pending' ? 'pending' : 'rejected', reason: action === 'reject' ? 'Rejected by admin' : '' }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || safeApiErrorMessage(res.status)); return; }
            setNotice(body?.message || 'Done.');
            await load();
        } catch {
            setError('Could not update the university.');
        } finally {
            setBusyId('');
        }
    };

    // Export every row that matches the current tab/search/country filters, not
    // just the page on screen. The list endpoint caps limit at 100, so page
    // through it until totalPages is consumed.
    const exportCSV = async () => {
        setExporting(true);
        setError('');
        setNotice('');
        try {
            const all: University[] = [];
            let p = 1;
            let pages = 1;
            do {
                const qs = new URLSearchParams({ page: String(p), limit: '100' });
                if (search.trim()) qs.set('q', search.trim());
                if (country !== 'All') qs.set('country', country);
                if (tab !== 'all') qs.set('status', tab);
                const res = await fetch(`${API_URL}/api/admin/universities?${qs.toString()}`, { credentials: 'include' });
                if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
                const data = await res.json();
                all.push(...(Array.isArray(data?.universities) ? data.universities : []));
                pages = Math.max(1, Number(data?.totalPages) || 1);
                p += 1;
            } while (p <= pages);

            const esc = (v: unknown) => {
                let s = String(v ?? '');
                if (/^[=+\-@\t]/.test(s)) s = "'" + s;
                return '"' + s.replace(/"/g, '""') + '"';
            };
            const header = ['Name', 'Country', 'Location', 'Type', 'Established', 'Status', 'Approved By', 'Approved At', 'Website', 'Updated'];
            const lines = all.map((r) => [
                r.college_name, r.country, r.location, r.institution_type, r.established,
                r.approval_status, r.approved_by,
                r.approved_at && new Date(r.approved_at).getFullYear() > 2000 ? new Date(r.approved_at).toLocaleDateString() : '',
                r.website, r.updated_at,
            ].map(esc).join(','));
            const blob = new Blob(['\ufeff' + [header.map(esc).join(','), ...lines].join('\r\n')], { type: 'text/csv;charset=utf-8;' });
            const a = document.createElement('a');
            a.href = URL.createObjectURL(blob);
            a.download = `universities-${tab}-${new Date().toISOString().split('T')[0]}.csv`;
            a.click();
            URL.revokeObjectURL(a.href);
            setNotice(`Exported ${all.length} universities.`);
        } catch {
            setError('Could not export universities.');
        } finally {
            setExporting(false);
        }
    };

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-building-columns me-2" /> Universities
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            {total} records · full CRUD over the 2027 section data
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <button type="button" className="btn btn-sm btn-primary" onClick={() => { setEditingId(''); setCreating(true); }}>
                            <i className="fas fa-plus me-2" /> Add university
                        </button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void load()}>
                            <i className="fas fa-sync-alt me-2" /> Refresh
                        </button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void exportCSV()} disabled={loading || exporting || total === 0}>
                            <i className="fas fa-download me-2" /> {exporting ? 'Exporting…' : 'Export'}
                        </button>
                    </div>
                </div>

                {error && <div className="alert alert-danger">{error}</div>}
                {notice && <div className="alert alert-success py-2">{notice}</div>}

                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <ul className="nav nav-pills gap-2">
                        {(['all', 'approved', 'pending', 'rejected'] as Tab[]).map((t) => (
                            <li className="nav-item" key={t}>
                                <button type="button" className={`nav-link text-capitalize ${tab === t ? 'active' : ''}`} onClick={() => setTab(t)}>{t}</button>
                            </li>
                        ))}
                    </ul>
                    <div className="d-flex gap-2 flex-wrap">
                        <select
                            className="form-select form-select-sm"
                            style={{ width: 200 }}
                            value={country}
                            onChange={(e) => setCountry(e.target.value)}
                            aria-label="Filter by country"
                        >
                            <option value="All">All countries</option>
                            {countries.map((c) => <option key={c} value={c}>{c}</option>)}
                        </select>
                        <input
                            className="form-control form-control-sm"
                            style={{ width: 280 }}
                            placeholder="Search name, country, location or approver…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                    </div>
                </div>

                <div className="card border-0 shadow-sm">
                    <div className="table-responsive">
                        <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ padding: '12px 14px' }}>University</th>
                                    <th style={{ padding: '12px 14px' }}>Country</th>
                                    <th style={{ padding: '12px 14px' }}>Type</th>
                                    <th style={{ padding: '12px 14px' }}>Est.</th>
                                    <th style={{ padding: '12px 14px' }}>Status</th>
                                    <th style={{ padding: '12px 14px' }}>Approved</th>
                                    <th style={{ padding: '12px 14px' }}>Updated</th>
                                    <th style={{ padding: '12px 14px', textAlign: 'center' }}>Actions</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={8} className="text-center py-4 text-muted">Loading universities…</td></tr>
                                ) : rows.length === 0 ? (
                                    <tr><td colSpan={8} className="text-center py-4 text-muted">No universities match this view.</td></tr>
                                ) : rows.map((row) => (
                                    <Fragment key={row._id}>
                                    <tr>
                                        <td style={{ padding: '10px 14px' }}>
                                            <div style={{ fontWeight: 600 }}>{row.college_name}</div>
                                            {row.website && <div className="text-muted" style={{ fontSize: 11 }}>{row.website}</div>}
                                        </td>
                                        <td style={{ padding: '10px 14px' }}>{row.country}</td>
                                        <td style={{ padding: '10px 14px' }}>{row.institution_type || '—'}</td>
                                        <td style={{ padding: '10px 14px' }}>{row.established || '—'}</td>
                                        <td style={{ padding: '10px 14px' }}>
                                            <span className={`badge text-capitalize ${row.approval_status === 'approved' ? 'bg-success' : row.approval_status === 'pending' ? 'bg-warning text-dark' : 'bg-danger'}`}>
                                                {row.approval_status || 'unknown'}
                                            </span>
                                        </td>
                                        <td style={{ padding: '10px 14px', whiteSpace: 'nowrap' }}>
                                            {row.approved_at && new Date(row.approved_at).getFullYear() > 2000
                                                ? <div>{formatAdminDateTime(row.approved_at)}</div>
                                                : <span className="text-muted">—</span>}
                                            {row.approved_by && (
                                                <div className="text-muted" style={{ fontSize: 11 }}>
                                                    <i className="fas fa-user me-1" />{row.approved_by}
                                                </div>
                                            )}
                                        </td>
                                        <td style={{ padding: '10px 14px', whiteSpace: 'nowrap' }}>{formatAdminDateTime(row.updated_at)}</td>
                                        <td style={{ padding: '10px 14px', textAlign: 'center', whiteSpace: 'nowrap' }}>
                                            <div className="d-flex gap-1 justify-content-center flex-wrap">
                                                <button type="button" className="btn btn-sm btn-link p-1" disabled={busyId === row._id} onClick={() => { setCreating(false); setEditingId(editingId === row._id ? '' : row._id); }}>Edit</button>
                                                <a className="btn btn-sm btn-link p-1" href={`/college-details/${encodeURIComponent(row.college_name)}`} target="_blank" rel="noreferrer">View</a>
                                                {row.approval_status !== 'approved' && (
                                                    <button type="button" className="btn btn-sm btn-link p-1 text-success" disabled={busyId === row._id} onClick={() => void act(row, 'approve')}>Approve</button>
                                                )}
                                                {row.approval_status !== 'rejected' && (
                                                    <button type="button" className="btn btn-sm btn-link p-1 text-warning" disabled={busyId === row._id} onClick={() => void act(row, 'reject')}>Reject</button>
                                                )}
                                                {row.approval_status === 'approved' && (
                                                    <button type="button" className="btn btn-sm btn-link p-1 text-secondary" disabled={busyId === row._id} onClick={() => void act(row, 'pending')}>Set Pending</button>
                                                )}
                                                <button type="button" className="btn btn-sm btn-link p-1 text-danger" disabled={busyId === row._id} onClick={() => void act(row, 'delete')}>Delete</button>
                                            </div>
                                        </td>
                                    </tr>
                                    {editingId === row._id && (
                                        <tr>
                                            <td colSpan={8} style={{ padding: 0 }}>
                                                <UniversityEditor
                                                    universityId={row._id}
                                                    onCancel={() => setEditingId('')}
                                                    onSaved={(msg) => { setEditingId(''); setNotice(msg); void load(); }}
                                                />
                                            </td>
                                        </tr>
                                    )}
                                    </Fragment>
                                ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="universities" />
                </div>
            </div>

            {creating && (
                <div className="card border-0 shadow-sm mb-3">
                    <UniversityEditor
                        onCancel={() => setCreating(false)}
                        onSaved={(msg) => { setCreating(false); setNotice(msg); void load(); }}
                    />
                </div>
            )}
        </AdminLayout>
    );
}
