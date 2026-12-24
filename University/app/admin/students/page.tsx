'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface Student {
    id: string;
    name: string;
    email: string;
    phone: string;
    country: string;
    student_type: string;
    age: number;
    verified: boolean;
    disabled: boolean;
    deleted?: boolean;
    plan_id?: string;
    plan_name?: string;
    plan_end?: string;
    created_at: string;
    last_login?: string;
}

interface Plan {
    id: string;
    plan_name: string;
}

function fmt(value?: string) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime())) return value;
    return d.toLocaleDateString('en-GB', { day: '2-digit', month: 'short', year: 'numeric' });
}

export default function AdminStudentsPage() {
    const { user, token, canAccessAdmin, isLoading: authLoading } = useAuth();
    const router = useRouter();
    const [rows, setRows] = useState<Student[]>([]);
    const [plans, setPlans] = useState<Plan[]>([]);
    const [search, setSearch] = useState('');
    const [status, setStatus] = useState('');
    const [verified, setVerified] = useState('');
    const [plan, setPlan] = useState('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const pageSize = 20;
    const [selected, setSelected] = useState<string[]>([]);
    const [busy, setBusy] = useState(false);

    useEffect(() => {
        if (!authLoading && (!user || !canAccessAdmin())) router.push('/login');
    }, [user, authLoading, canAccessAdmin, router]);

    useEffect(() => {
        if (!toast) return;
        const t = setTimeout(() => setToast(''), 3000);
        return () => clearTimeout(t);
    }, [toast]);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams();
            if (search.trim()) qs.set('search', search.trim());
            if (status) qs.set('status', status);
            if (verified) qs.set('verified', verified);
            if (plan) qs.set('plan', plan);
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/students?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) {
                setError(safeApiErrorMessage(res.status));
                return;
            }
            const data = await res.json();
            setRows(Array.isArray(data?.students) ? data.students : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load students. Please check your connection.');
        } finally {
            setLoading(false);
        }
    }, [search, status, plan, verified, page]);

    useEffect(() => {
        setPage(1);
    }, [search, status, plan, verified]);

    useEffect(() => {
        setSelected([]);
    }, [page, search, status, plan, verified]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 250);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/admin/subscriptions`, { credentials: 'include' });
                if (res.ok) {
                    const data = await res.json();
                    setPlans(Array.isArray(data?.plans) ? data.plans : []);
                }
            } catch { /* filters still work */ }
        })();
    }, [token, canAccessAdmin]);

    const toggleStatus = async (row: Student) => {
        const next = !row.disabled;
        if (!confirm(`${next ? 'Disable' : 'Enable'} ${row.name || row.email}?`)) return;
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(row.id)}/status`, {
                method: 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ disabled: next }),
            });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            setToast(next ? 'Student disabled.' : 'Student enabled.');
            await load();
        } catch {
            setToast('Could not update the student.');
        }
    };

    const toggleSelected = (id: string) =>
        setSelected((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));

    const allSelected = rows.length > 0 && rows.every((r) => selected.includes(r.id));

    const bulkAction = async (action: 'verify' | 'unverify' | 'archive' | 'restore' | 'disable' | 'enable') => {
        if (selected.length === 0) return;
        if (action === 'archive' && !confirm(`Archive ${selected.length} student(s)? Records are kept and can be restored.`)) return;
        setBusy(true);
        setError('');
        try {
            const failed: string[] = [];
            await Promise.all(selected.map(async (sid) => {
                const base = `${API_URL}/api/admin/students/${encodeURIComponent(sid)}`;
                let res: Response;
                if (action === 'archive') {
                    res = await fetch(base, { method: 'DELETE', credentials: 'include' });
                } else if (action === 'restore') {
                    res = await fetch(`${base}/restore`, { method: 'POST', credentials: 'include' });
                } else if (action === 'verify' || action === 'unverify') {
                    res = await fetch(`${base}/verify`, {
                        method: 'PATCH', credentials: 'include',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ verified: action === 'verify' }),
                    });
                } else {
                    res = await fetch(`${base}/status`, {
                        method: 'PATCH', credentials: 'include',
                        headers: { 'Content-Type': 'application/json' },
                        body: JSON.stringify({ disabled: action === 'disable' }),
                    });
                }
                if (!res.ok) failed.push(sid);
            }));
            if (failed.length > 0) {
                // Keep the failed rows selected so the admin can retry them.
                setError(`${failed.length} of ${selected.length} action(s) failed. The failed rows are still selected.`);
                setSelected(failed);
            } else {
                setSelected([]);
            }
            await load();
        } catch {
            setError('Some bulk actions could not be completed.');
        } finally { setBusy(false); }
    };

    const exportCSV = () => {
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        const header = ['Name', 'Email', 'Phone', 'Country', 'Type', 'Age', 'Plan', 'Plan end', 'Status', 'Registered'];
        const lines = rows.map((r) => [
            r.name, r.email, r.phone, r.country, r.student_type, r.age,
            r.plan_name, r.plan_end, r.disabled ? 'Disabled' : 'Active', r.created_at,
        ].map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `students-page-${page}.csv`;
        a.click();
        URL.revokeObjectURL(a.href);
    };

    return (
        <AdminLayout>            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-user-graduate me-2" /> Students
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            {total} registered student{total === 1 ? '' : 's'}
                        </p>
                    </div>
                    <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void load()}>
                        <i className="fas fa-sync-alt me-2" /> Refresh
                    </button>
                    <button type="button" className="btn btn-sm btn-outline-secondary" disabled={loading || rows.length === 0} onClick={exportCSV}>
                        <i className="fas fa-download me-2" /> Export page
                    </button>
                </div>

                {toast && <div className="alert alert-info py-2">{toast}</div>}
                {error && <div className="alert alert-danger">{error}</div>}

                <div className="card border-0 shadow-sm mb-3">
                    <div className="card-body p-3">
                        <div className="row g-2">
                            <div className="col-md-4">
                                <input className="form-control" placeholder="Search name, email, phone or country…" value={search} onChange={(e) => setSearch(e.target.value)} />
                            </div>
                            <div className="col-md-2">
                                <select className="form-select" value={verified} onChange={(e) => setVerified(e.target.value)}>
                                    <option value="">All verification</option>
                                    <option value="true">Verified</option>
                                    <option value="false">Unverified</option>
                                </select>
                            </div>
                            <div className="col-md-3">
                                <select className="form-select" value={status} onChange={(e) => setStatus(e.target.value)}>
                                    <option value="">All statuses</option>
                                    <option value="active">Active</option>
                                    <option value="disabled">Disabled</option>
                                    <option value="deleted">Archived</option>
                                </select>
                            </div>
                            <div className="col-md-4">
                                <select className="form-select" value={plan} onChange={(e) => setPlan(e.target.value)}>
                                    <option value="">All plans</option>
                                    {plans.map((p) => <option key={p.id} value={p.id}>{p.plan_name}</option>)}
                                </select>
                            </div>
                        </div>
                    </div>
                </div>

                {selected.length > 0 && (
                    <div className="d-flex align-items-center gap-2 flex-wrap mb-2 p-2 rounded" style={{ background: '#eef2ff' }}>
                        <span className="fw-semibold" style={{ fontSize: 13 }}>{selected.length} selected</span>
                        <button type="button" className="btn btn-sm btn-outline-success" disabled={busy} onClick={() => void bulkAction('verify')}>Mark verified</button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" disabled={busy} onClick={() => void bulkAction('unverify')}>Remove verification</button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" disabled={busy} onClick={() => void bulkAction('disable')}>Disable</button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" disabled={busy} onClick={() => void bulkAction('enable')}>Enable</button>
                        <button type="button" className="btn btn-sm btn-outline-danger" disabled={busy} onClick={() => void bulkAction('archive')}>Archive</button>
                        <button type="button" className="btn btn-sm btn-outline-success" disabled={busy} onClick={() => void bulkAction('restore')}>Restore</button>
                        <button type="button" className="btn btn-sm btn-link ms-auto" onClick={() => setSelected([])}>Clear</button>
                    </div>
                )}
                <div className="card border-0 shadow-sm">
                    <div className="table-responsive">
                        <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ padding: '12px 14px', width: 38 }}>
                                        <input
                                            type="checkbox"
                                            className="form-check-input"
                                            checked={allSelected}
                                            disabled={loading || rows.length === 0}
                                            onChange={() => setSelected(allSelected ? [] : rows.map((r) => r.id))}
                                            aria-label="Select all"
                                        />
                                    </th>
                                    <th style={{ padding: '12px 14px' }}>Name</th>
                                    <th style={{ padding: '12px 14px' }}>Email</th>
                                    <th style={{ padding: '12px 14px' }}>Phone</th>
                                    <th style={{ padding: '12px 14px' }}>Country</th>
                                    <th style={{ padding: '12px 14px' }}>Plan</th>
                                    <th style={{ padding: '12px 14px' }}>Status</th>
                                    <th style={{ padding: '12px 14px' }}>Registered</th>
                                    <th style={{ padding: '12px 14px' }}>Last login</th>
                                    <th style={{ padding: '12px 14px', textAlign: 'center' }}>Actions</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={10} className="text-center py-4 text-muted">Loading students…</td></tr>
                                ) : rows.length === 0 ? (
                                    <tr><td colSpan={10} className="text-center py-4 text-muted">No students match these filters.</td></tr>
                                ) : (
                                    rows.map((row) => (
                                        <tr key={row.id}>
                                            <td style={{ padding: '10px 14px' }}>
                                                <input
                                                    type="checkbox"
                                                    className="form-check-input"
                                                    checked={selected.includes(row.id)}
                                                    onChange={() => toggleSelected(row.id)}
                                                    aria-label={`Select ${row.email}`}
                                                />
                                            </td>
                                            <td style={{ padding: '10px 14px' }}>
                                                <div style={{ fontWeight: 600 }}>{row.name || '—'}</div>
                                                <div className="text-muted" style={{ fontSize: 11 }}>
                                                    {row.student_type || '—'}{row.age ? ` · ${row.age} yrs` : ''}
                                                </div>
                                            </td>
                                            <td style={{ padding: '10px 14px' }}>{row.email}</td>
                                            <td style={{ padding: '10px 14px' }}>{row.phone || '—'}</td>
                                            <td style={{ padding: '10px 14px' }}>{row.country || '—'}</td>
                                            <td style={{ padding: '10px 14px' }}>
                                                {row.plan_name || '—'}
                                                {row.plan_end && <div className="text-muted" style={{ fontSize: 11 }}>ends {fmt(row.plan_end)}</div>}
                                            </td>
                                            <td style={{ padding: '10px 14px' }}>
                                                <span className={`badge ${row.deleted ? 'bg-danger' : row.disabled ? 'bg-secondary' : 'bg-success'}`}>
                                                    {row.deleted ? 'Archived' : row.disabled ? 'Disabled' : 'Active'}
                                                </span>
                                            </td>
                                            <td style={{ padding: '10px 14px' }}>{fmt(row.created_at)}</td>
                                            <td style={{ padding: '10px 14px' }}>{fmt(row.last_login)}</td>
                                            <td style={{ padding: '10px 14px', textAlign: 'center', whiteSpace: 'nowrap' }}>
                                                <Link href={`/admin/students/${encodeURIComponent(row.id)}`} className="btn btn-sm btn-link p-1">
                                                    View
                                                </Link>
                                                <button type="button" className="btn btn-sm btn-link p-1" onClick={() => void toggleStatus(row)}>
                                                    {row.disabled ? 'Enable' : 'Disable'}
                                                </button>
                                            </td>
                                        </tr>
                                    ))
                                )}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="students" />
                </div>
            </div>
        </AdminLayout>
    );
}
