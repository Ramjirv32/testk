'use client';

import { useCallback, useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface Payment {
    id: string;
    user_id: string;
    user_name?: string;
    user_email?: string;
    plan_name: string;
    change_type: string;
    amount: number;
    currency?: string;
    status: string;
    payment_method: string;
    created_at: string;
    paid_at?: string;
    effective_at: string;
    refunded_at?: string;
    refund_amount?: number;
    refund_reason?: string;
    refunded_by?: string;
}

function fmt(value?: string) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime()) || d.getUTCFullYear() < 2000) return '—';
    return d.toLocaleString('en-US', { day: '2-digit', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12: true });
}

// Partial refunds accumulate; a second refund may only cover what is left.
const refundable = (order: { amount?: number; refund_amount?: number }) =>
    Math.max(0, Number(order.amount || 0) - Number(order.refund_amount || 0));

function methodLabel(value?: string) {
    const v = (value || '').toLowerCase();
    if (v === 'mock' || v === 'manual' || v === 'offline') return 'Manual / Offline';
    if (v === 'upi') return 'UPI';
    if (v === 'card') return 'Card';
    return value || '—';
}

function money(amount: number, currency?: string) {
    try {
        return new Intl.NumberFormat('en-IN', { style: 'currency', currency: currency || 'INR', maximumFractionDigits: 2 }).format(amount || 0);
    } catch {
        return `${currency || 'INR'} ${Number(amount || 0).toFixed(2)}`;
    }
}

export default function AdminPaymentsPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const [rows, setRows] = useState<Payment[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [search, setSearch] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const [paidTotal, setPaidTotal] = useState(0);
    const [statusFilter, setStatusFilter] = useState('');
    const [from, setFrom] = useState('');
    const [to, setTo] = useState('');
    const [view, setView] = useState<Payment | null>(null);
    const [refund, setRefund] = useState<Payment | null>(null);
    const [refundAmount, setRefundAmount] = useState('');
    const [refundReason, setRefundReason] = useState('');
    const [busy, setBusy] = useState(false);
    const pageSize = 20;

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams();
            if (search.trim()) qs.set('q', search.trim());
            if (statusFilter) qs.set('status', statusFilter);
            if (from) qs.set('from', from);
            if (to) qs.set('to', to);
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/payments?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            const data = await res.json();
            setRows(Array.isArray(data?.payments) ? data.payments : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
            setPaidTotal(Number(data?.paid_total) || 0);
        } catch {
            setError('Could not load payments.');
        } finally {
            setLoading(false);
        }
    }, [search, page, statusFilter, from, to]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => {
        setPage(1);
    }, [search, statusFilter, from, to]);

    const cancel = async (row: Payment) => {
        if (!confirm(`Cancel the pending ${row.plan_name} order?`)) return;
        try {
            const res = await fetch(`${API_URL}/api/admin/payments/${encodeURIComponent(row.id)}/cancel`, {
                method: 'POST', credentials: 'include',
            });
            setError(res.ok ? '' : safeApiErrorMessage(res.status));
            if (res.ok) await load();
        } catch { setError('Could not cancel the payment.'); }
    };

    const markFailed = async (row: Payment) => {
        if (!confirm('Mark this pending order as failed? It will not be charged.')) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/payments/${encodeURIComponent(row.id)}/status`, {
                method: 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ status: 'failed' }),
            });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            setError('');
            await load();
        } catch { setError('Could not update the payment.'); } finally { setBusy(false); }
    };

    const markPaid = async (row: Payment) => {
        if (!confirm(`Mark this ${row.plan_name} order as paid (offline settlement)?`)) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/payments/${encodeURIComponent(row.id)}/status`, {
                method: 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ status: 'paid' }),
            });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            setError('');
            await load();
        } catch { setError('Could not update the payment.'); } finally { setBusy(false); }
    };

    const submitRefund = async () => {
        if (!refund) return;
        const amount = Number(refundAmount);
        if (!Number.isFinite(amount) || amount <= 0) {
            setError('Enter a refund amount greater than zero. Blank is not treated as a full refund.');
            return;
        }
        if (amount > refundable(refund)) {
            setError(`The maximum refundable amount is ${money(refundable(refund))}.`);
            return;
        }
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/payments/${encodeURIComponent(refund.id)}/refund`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ amount, reason: refundReason }),
            });
            const payload = await res.json().catch(() => null);
            if (!res.ok) { setError(payload?.error || safeApiErrorMessage(res.status)); return; }
            setRefund(null);
            setRefundReason('');
            setRefundAmount('');
            setError('');
            await load();
        } catch { setError('Could not refund the payment.'); } finally { setBusy(false); }
    };

    const openDocument = async (row: Payment, kind: 'invoice' | 'receipt') => {
        setError('');
        try {
            let res = await fetch(`${API_URL}/api/admin/payments/${encodeURIComponent(row.id)}/invoice`, { credentials: 'include' });
            if (res.status === 404) {
                res = await fetch(`${API_URL}/api/admin/payments/${encodeURIComponent(row.id)}/invoice`, { method: 'POST', credentials: 'include' });
            }
            const body = await res.json().catch(() => null);
            if (!res.ok || !body?.invoice?.id) {
                setError(body?.error || 'No invoice is available for this order yet.');
                return;
            }
            window.open(`${API_URL}/api/admin/invoices/${encodeURIComponent(body.invoice.id)}/download?kind=${kind}`, '_blank');
            await load();
        } catch { setError('Could not open the document.'); }
    };

    const exportCSV = () => {
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        const header = ['Student', 'Email', 'Plan', 'Type', 'Amount', 'Status', 'Method', 'Created', 'Paid', 'Effective'];
        const lines = rows.map((r) => [
            r.user_name, r.user_email, r.plan_name, r.change_type, r.amount, r.status,
            r.payment_method, r.created_at, r.paid_at, r.effective_at,
        ].map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `payments-page-${page}.csv`;
        a.click();
        URL.revokeObjectURL(a.href);
    };

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-receipt me-2" /> Payments
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            {total} orders · ₹{paidTotal.toFixed(2)} confirmed
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <input
                            className="form-control form-control-sm"
                            style={{ width: 240 }}
                            placeholder="Search student, plan, status…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                        <input type="date" className="form-control form-control-sm" style={{ width: 150 }} value={from} onChange={(e) => setFrom(e.target.value)} title="From date" />
                        <input type="date" className="form-control form-control-sm" style={{ width: 150 }} value={to} onChange={(e) => setTo(e.target.value)} title="To date" />
                        <select className="form-select form-select-sm" style={{ width: 140 }} value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
                            <option value="">All status</option>
                            <option value="paid">Paid</option>
                            <option value="pending">Pending</option>
                            <option value="failed">Failed</option>
                            <option value="cancelled">Cancelled</option>
                            <option value="partially_refunded">Partially refunded</option>
                            <option value="refunded">Refunded</option>
                            <option value="expired">Expired</option>
                        </select>
                        <button type="button" className="btn btn-sm btn-outline-secondary" disabled={loading} onClick={() => void load()}>
                            <i className="fas fa-sync-alt me-2" /> Refresh
                        </button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={exportCSV} disabled={loading || rows.length === 0}>
                            <i className="fas fa-download me-2" /> Export
                        </button>
                    </div>
                </div>
                {error && <div className="alert alert-danger">{error}</div>}
                <div className="card border-0 shadow-sm">
                    <div className="table-responsive">
                        <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ padding: '12px 14px' }}>Student</th>
                                    <th style={{ padding: '12px 14px' }}>Plan</th>
                                    <th style={{ padding: '12px 14px' }}>Type</th>
                                    <th style={{ padding: '12px 14px' }}>Amount</th>
                                    <th style={{ padding: '12px 14px' }}>Status</th>
                                    <th style={{ padding: '12px 14px' }}>Method</th>
                                    <th style={{ padding: '12px 14px' }}>Created</th>
                                    <th style={{ padding: '12px 14px' }}>Effective</th>
                                    <th style={{ padding: '12px 14px', textAlign: 'center' }}>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? <tr><td colSpan={9} className="text-center py-4 text-muted">Loading payments…</td></tr>
                                    : rows.length === 0 ? <tr><td colSpan={9} className="text-center py-4 text-muted">No payments yet.</td></tr>
                                    : rows.map((row) => (
                                        <tr key={row.id}>
                                            <td style={{ padding: '10px 14px' }}>
                                                <div style={{ fontWeight: 600 }}>{row.user_name || row.user_email || row.user_id}</div>
                                                <div className="text-muted" style={{ fontSize: 11 }}>{row.user_email}</div>
                                            </td>
                                            <td style={{ padding: '10px 14px' }}>{row.plan_name}</td>
                                            <td style={{ padding: '10px 14px' }} className="text-capitalize">{row.change_type}</td>
                                            <td style={{ padding: '10px 14px' }}>{money(row.amount, row.currency)}</td>
                                            <td style={{ padding: '10px 14px' }}>
                                                <span className={`badge ${row.status === 'paid' ? 'bg-success' : row.status === 'pending' || row.status === 'partially_refunded' ? 'bg-warning text-dark' : row.status === 'refunded' ? 'bg-danger' : 'bg-secondary'}`}>{row.status.replace('_', ' ')}</span>
                                            </td>
                                            <td style={{ padding: '10px 14px' }}>{methodLabel(row.payment_method)}</td>
                                            <td style={{ padding: '10px 14px' }}>{fmt(row.created_at)}</td>
                                            <td style={{ padding: '10px 14px' }}>{row.status === 'paid' ? fmt(row.change_type === 'downgrade' ? row.effective_at : row.paid_at || row.created_at) : '—'}</td>
                                            <td style={{ padding: '10px 14px', textAlign: 'center' }}>
                                                <div className="d-flex gap-1 justify-content-center flex-wrap">
                                                    <button type="button" className="btn btn-sm btn-link p-1" onClick={() => setView(row)}>View</button>
                                                    {row.status === 'pending' && (
                                                        <>
                                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => void markPaid(row)} disabled={busy}>Mark paid</button>
                                                            <button type="button" className="btn btn-sm btn-link p-1 text-secondary" onClick={() => void markFailed(row)} disabled={busy}>Mark failed</button>
                                                            <button type="button" className="btn btn-sm btn-link p-1 text-danger" onClick={() => void cancel(row)}>Cancel</button>
                                                        </>
                                                    )}
                                                    {(row.status === 'paid' || row.status === 'partially_refunded') && refundable(row) > 0 && (
                                                        <button
                                                            type="button"
                                                            className="btn btn-sm btn-link p-1 text-danger"
                                                            onClick={() => { setRefund(row); setRefundAmount(String(refundable(row))); setRefundReason(''); }}
                                                        >
                                                            Refund
                                                        </button>
                                                    )}
                                                    {(row.status === 'paid' || row.status === 'partially_refunded' || row.status === 'refunded') && (
                                                        <>
                                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => void openDocument(row, 'invoice')}>Invoice</button>
                                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => void openDocument(row, 'receipt')}>Receipt</button>
                                                        </>
                                                    )}
                                                </div>
                                            </td>
                                        </tr>
                                    ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="orders" />
                </div>
            </div>

            {view && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">Payment {view.id}</h5>
                                <button type="button" className="btn-close" onClick={() => setView(null)} />
                            </div>
                            <div className="modal-body" style={{ fontSize: 14 }}>
                                {[
                                    ['Student', view.user_name || view.user_email || view.user_id],
                                    ['Email', view.user_email || '—'],
                                    ['Plan', view.plan_name],
                                    ['Type', view.change_type],
                                    ['Amount', `₹${Number(view.amount || 0).toFixed(2)}`],
                                    ['Status', view.status],
                                    ['Method', methodLabel(view.payment_method)],
                                    ['Created', fmt(view.created_at)],
                                    ['Paid', fmt(view.paid_at)],
                                    ['Effective', fmt(view.effective_at)],
                                ].map(([k, v]) => (
                                    <div key={k} className="d-flex justify-content-between py-1">
                                        <span className="text-muted">{k}</span>
                                        <span className={k === 'Type' ? 'text-capitalize' : ''}>{v}</span>
                                    </div>
                                ))}
                                {view.refunded_at && (
                                    <>
                                        <hr />
                                        <div className="d-flex justify-content-between py-1"><span className="text-muted">Refunded</span><span>{fmt(view.refunded_at)}</span></div>
                                        <div className="d-flex justify-content-between py-1"><span className="text-muted">Total refunded</span><span>₹{Number(view.refund_amount || 0).toFixed(2)}</span></div>
                                        <div className="d-flex justify-content-between py-1"><span className="text-muted">Reason</span><span>{view.refund_reason || '—'}</span></div>
                                        <div className="d-flex justify-content-between py-1"><span className="text-muted">By</span><span>{view.refunded_by || '—'}</span></div>
                                    </>
                                )}
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setView(null)}>Close</button>
                            </div>
                        </div>
                    </div>
                </div>
            )}

            {refund && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">Refund payment</h5>
                                <button type="button" className="btn-close" onClick={() => setRefund(null)} />
                            </div>
                            <div className="modal-body">
                                <p className="text-muted" style={{ fontSize: 13 }}>
                                    Partial refunds are allowed. The plan is revoked only when the order is refunded in full. No payment-gateway call is made.
                                </p>
                                <div className="mb-3">
                                    <label className="form-label">Amount (max ₹{refundable(refund).toFixed(2)})</label>
                                    <input className="form-control" type="number" min={0} step="0.01" max={refundable(refund)}
                                        value={refundAmount} onChange={(e) => setRefundAmount(e.target.value)} />
                                </div>
                                <div>
                                    <label className="form-label">Reason</label>
                                    <textarea className="form-control" rows={3} value={refundReason} onChange={(e) => setRefundReason(e.target.value)} />
                                </div>
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setRefund(null)}>Cancel</button>
                                <button type="button" className="btn btn-danger" onClick={() => void submitRefund()} disabled={busy}>Refund</button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
