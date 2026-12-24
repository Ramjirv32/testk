'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface Subscriber {
    id: string;
    user_id: string;
    name: string;
    email: string;
    plan_id: string;
    plan_name: string;
    amount: number;
    start_date: string;
    end_date: string;
    status: string;
    payment_method: string;
}

interface Plan { id: string; plan_name: string; }

export default function AdminSubscribersPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const [rows, setRows] = useState<Subscriber[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [filter, setFilter] = useState('active');
    const [search, setSearch] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const pageSize = 20;

    const [plans, setPlans] = useState<Plan[]>([]);
    const [manage, setManage] = useState<Subscriber | null>(null);
    const [extendDays, setExtendDays] = useState(30);
    const [newPlanID, setNewPlanID] = useState('');
    const [busy, setBusy] = useState(false);
    const [notice, setNotice] = useState('');

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams();
            if (filter) qs.set('status', filter);
            if (search.trim()) qs.set('q', search.trim());
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/subscribers?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            const data = await res.json();
            setRows(Array.isArray(data?.subscribers) ? data.subscribers : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load subscribers.');
        } finally {
            setLoading(false);
        }
    }, [filter, search, page]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => {
        setPage(1);
    }, [filter, search]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/admin/subscriptions`, { credentials: 'include' });
                if (res.ok) {
                    const data = await res.json();
                    setPlans(Array.isArray(data?.plans) ? data.plans : []);
                }
            } catch { /* ignore */ }
        })();
    }, [token, canAccessAdmin]);

    const action = async (row: Subscriber, path: string, body: Record<string, unknown>, message: string) => {
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/subscribers/${encodeURIComponent(row.id)}${path}`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });
            const payload = await res.json().catch(() => null);
            if (!res.ok) {
                setNotice(payload?.error || safeApiErrorMessage(res.status));
                return;
            }
            setNotice(message);
            await load();
        } catch {
            setNotice('Could not update the subscription.');
        } finally {
            setBusy(false);
        }
    };

    const cancelSubscription = async (row: Subscriber) => {
        if (!confirm(`Cancel ${row.name || row.email}'s ${row.plan_name} subscription?`)) return;
        await action(row, '/cancel', {}, 'Subscription cancelled.');
    };

    const extendSubscription = async (row: Subscriber) => {
        await action(row, '/extend', { days: extendDays }, `Extended by ${extendDays} days.`);
    };

    const changePlan = async (row: Subscriber) => {
        if (!newPlanID) return;
        await action(row, '/plan', { plan_id: newPlanID, payment_method: 'admin' }, 'Plan changed.');
        setNewPlanID('');
    };

    const exportCSV = () => {
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        const header = ['Name', 'Email', 'Plan', 'Amount', 'Start', 'End', 'Status', 'Method'];
        const lines = rows.map((r) => [r.name, r.email, r.plan_name, r.amount, r.start_date, r.end_date, r.status, r.payment_method].map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `subscribers-page-${page}.csv`;
        a.click();
        URL.revokeObjectURL(a.href);
    };

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    const visible = rows;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-id-card me-2" /> Subscribers
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            {total} record{total === 1 ? '' : 's'}
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <input
                            className="form-control form-control-sm"
                            style={{ width: 220 }}
                            placeholder="Search name or email…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                        <select className="form-select form-select-sm" value={filter} onChange={(e) => setFilter(e.target.value)}>
                            <option value="">All</option>
                            <option value="active">Active</option>
                            <option value="expired">Expired</option>
                            <option value="cancelled">Cancelled</option>
                        </select>
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void load()}>
                            <i className="fas fa-sync-alt me-2" /> Refresh
                        </button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={exportCSV} disabled={loading || rows.length === 0}>
                            <i className="fas fa-download me-2" /> Export
                        </button>
                    </div>
                </div>
                {error && <div className="alert alert-danger">{error}</div>}
                {notice && <div className="alert alert-info py-2 d-flex justify-content-between"><span>{notice}</span><button type="button" className="btn-close" onClick={() => setNotice('')} /></div>}
                <div className="card border-0 shadow-sm">
                    <div className="table-responsive">
                        <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ padding: '12px 14px' }}>Student</th>
                                    <th style={{ padding: '12px 14px' }}>Plan</th>
                                    <th style={{ padding: '12px 14px' }}>Amount</th>
                                    <th style={{ padding: '12px 14px' }}>Period</th>
                                    <th style={{ padding: '12px 14px' }}>Status</th>
                                    <th style={{ padding: '12px 14px' }}>Method</th>
                                    <th style={{ padding: '12px 14px', textAlign: 'center' }}>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? <tr><td colSpan={7} className="text-center py-4 text-muted">Loading subscribers…</td></tr>
                                    : visible.length === 0 ? <tr><td colSpan={7} className="text-center py-4 text-muted">No subscribers in this view.</td></tr>
                                    : visible.map((row) => (
                                        <tr key={`${row.user_id}-${row.start_date}-${row.plan_id}-${row.payment_method}-${row.amount}`}>
                                            <td style={{ padding: '10px 14px' }}>
                                                <div style={{ fontWeight: 600 }}>{row.name || row.email}</div>
                                                <div className="text-muted" style={{ fontSize: 11 }}>{row.email}</div>
                                            </td>
                                            <td style={{ padding: '10px 14px' }}>{row.plan_name || '—'}</td>
                                            <td style={{ padding: '10px 14px' }}>₹{Number(row.amount || 0).toFixed(2)}</td>
                                            <td style={{ padding: '10px 14px' }}>{row.start_date || '—'} → {row.end_date || 'Lifetime'}</td>
                                            <td style={{ padding: '10px 14px' }}>
                                                <span className={`badge ${row.status === 'active' ? 'bg-success' : 'bg-secondary'}`}>{row.status}</span>
                                            </td>
                                            <td style={{ padding: '10px 14px' }}>{row.payment_method || '—'}</td>
                                            <td style={{ padding: '10px 14px', textAlign: 'center' }}>
                                                <div className="d-flex gap-1 justify-content-center flex-wrap">
                                                    <Link href={`/admin/students/${encodeURIComponent(row.user_id)}`} className="btn btn-sm btn-link p-1">View student</Link>
                                                    <button type="button" className="btn btn-sm btn-link p-1" onClick={() => { setManage(row); setExtendDays(30); setNewPlanID(''); }}>
                                                        Manage
                                                    </button>
                                                    {row.status === 'active' && (
                                                        <button type="button" className="btn btn-sm btn-link text-danger p-1" onClick={() => void cancelSubscription(row)} disabled={busy}>
                                                            Cancel
                                                        </button>
                                                    )}
                                                </div>
                                            </td>
                                        </tr>
                                    ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="subscribers" />
                </div>
            </div>

            {manage && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">Manage subscription</h5>
                                <button type="button" className="btn-close" onClick={() => setManage(null)} />
                            </div>
                            <div className="modal-body" style={{ fontSize: 14 }}>
                                <div className="mb-3">
                                    <div className="fw-semibold">{manage.name || manage.email}</div>
                                    <div className="text-muted" style={{ fontSize: 12 }}>
                                        {manage.plan_name} · {manage.start_date || '—'} → {manage.end_date || 'Lifetime'} · <span className="text-capitalize">{manage.status}</span>
                                    </div>
                                </div>
                                <hr />
                                <label className="form-label">Extend</label>
                                <div className="d-flex gap-2 mb-3">
                                    <select className="form-select" value={extendDays} onChange={(e) => setExtendDays(Number(e.target.value))}>
                                        <option value={7}>7 days</option>
                                        <option value={15}>15 days</option>
                                        <option value={30}>30 days</option>
                                        <option value={90}>90 days</option>
                                        <option value={365}>365 days</option>
                                    </select>
                                    <button type="button" className="btn btn-outline-primary text-nowrap" onClick={() => void extendSubscription(manage)} disabled={busy}>
                                        Extend
                                    </button>
                                </div>
                                <label className="form-label">Change plan</label>
                                <div className="d-flex gap-2 mb-3">
                                    <select className="form-select" value={newPlanID} onChange={(e) => setNewPlanID(e.target.value)}>
                                        <option value="">Select plan</option>
                                        {plans.map((p) => <option key={p.id} value={p.id}>{p.plan_name}</option>)}
                                    </select>
                                    <button type="button" className="btn btn-outline-primary text-nowrap" onClick={() => void changePlan(manage)} disabled={busy || !newPlanID}>
                                        Apply
                                    </button>
                                </div>
                                <div className="text-muted" style={{ fontSize: 12 }}>
                                    Plan changes are recorded as paid by “admin”. Extending re-activates a lapsed subscription.
                                </div>
                            </div>
                            <div className="modal-footer">
                                {manage.status === 'active' && (
                                    <button type="button" className="btn btn-outline-danger me-auto" onClick={() => void cancelSubscription(manage)} disabled={busy}>
                                        Cancel subscription
                                    </button>
                                )}
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setManage(null)}>Close</button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
