'use client';

import { useCallback, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

/**
 * Enquiry admin lists — port of EnquireDetailsController::index and
 * universityEnquireDetails. Same two lists and same delete action as the
 * Blade screens.
 */

interface Enquiry {
    id: string;
    name: string;
    email: string;
    phone_number: string;
    subject?: string;
    message: string;
    enquire_about?: string;
    status: string;
    university_id?: string;
    university_name?: string;
    registered_user?: string;
    created_at: string;
    admin_reply?: string;
    replied_at?: string;
    replied_by?: string;
}

type Kind = 'contact' | 'university';

export default function AdminEnquiriesPage() {
    const { user, token, canAccessAdmin, isLoading: authLoading } = useAuth();
    const router = useRouter();

    const [kind, setKind] = useState<Kind>('contact');
    const [rows, setRows] = useState<Enquiry[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');
    const [search, setSearch] = useState('');
    const [statusFilter, setStatusFilter] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const [view, setView] = useState<Enquiry | null>(null);
    const [reply, setReply] = useState('');
    const [busy, setBusy] = useState(false);
    // Per-row busy flag: deleting or changing the status of one enquiry must
    // not be fired twice, and must not block the other rows.
    const [busyRowId, setBusyRowId] = useState<string | null>(null);
    const pageSize = 20;

    useEffect(() => {
        if (!authLoading && (!user || !canAccessAdmin())) {
            router.push('/login');
        }
    }, [user, authLoading, canAccessAdmin, router]);

    useEffect(() => {
        if (toast) {
            const timer = setTimeout(() => setToast(''), 3000);
            return () => clearTimeout(timer);
        }
    }, [toast]);

    const load = useCallback(async (tab: Kind) => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams({ type: tab });
            if (search.trim()) qs.set('q', search.trim());
            if (statusFilter) qs.set('status', statusFilter);
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/enquiries?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) {
                setError(safeApiErrorMessage(res.status));
                setRows([]);
                return;
            }
            const data = await res.json();
            setRows(Array.isArray(data?.enquiries) ? data.enquiries : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load enquiries. Please check your connection.');
            setRows([]);
        } finally {
            setLoading(false);
        }
    }, [search, page, statusFilter]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(kind), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, kind, load]);

    useEffect(() => {
        setPage(1);
    }, [kind, search, statusFilter]);

    const remove = async (row: Enquiry) => {
        if (busyRowId) return;
        if (!confirm(`Delete the enquiry from ${row.name}?`)) return;
        setBusyRowId(row.id);
        try {
            const res = await fetch(`${API_URL}/api/admin/enquiries/${encodeURIComponent(row.id)}`, {
                method: 'DELETE',
                credentials: 'include',
            });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            setToast('Enquiry deleted.');
            await load(kind);
        } catch {
            setToast('Could not delete the enquiry.');
        } finally {
            setBusyRowId(null);
        }
    };

    const updateStatus = async (row: Enquiry, status: string) => {
        // Terminal states are destructive — a misclick must not permanently
        // close an enquiry with no undo.
        if (status === 'closed' || status === 'resolved') {
            if (!confirm(`Mark this enquiry as ${status}? This hides it from the open list.`)) return;
        }
        if (busyRowId) return;
        setBusyRowId(row.id);
        try {
            const res = await fetch(`${API_URL}/api/admin/enquiries/${encodeURIComponent(row.id)}/status`, {
                method: 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ status }),
            });
            if (!res.ok) {
                const body = await res.json().catch(() => null);
                setToast((body && body.error) || safeApiErrorMessage(res.status));
                return;
            }
            setRows((current) => current.map((r) => (r.id === row.id ? { ...r, status } : r)));
            setToast(`Marked as ${status}.`);
        } catch {
            setToast('Could not update the enquiry status.');
        } finally {
            setBusyRowId(null);
        }
    };

    const openView = (row: Enquiry) => {
        setView(row);
        setReply(row.admin_reply || '');
    };

    const sendReply = async () => {
        if (!view || !reply.trim()) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/enquiries/${encodeURIComponent(view.id)}/reply`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ reply }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                setToast((body && body.error) || safeApiErrorMessage(res.status));
                return;
            }
            setToast('Reply saved.');
            setView(null);
            await load(kind);
        } catch {
            setToast('Could not save the reply.');
        } finally {
            setBusy(false);
        }
    };

    const exportCSV = () => {
        const header = ['Name', 'Email', 'Phone', 'Subject', 'Message', 'Status', 'Created'];
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        const lines = rows.map((r) => [r.name, r.email, r.phone_number, r.subject || r.enquire_about, r.message, r.status, r.created_at].map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `enquiries-${kind}-${new Date().toISOString().slice(0, 10)}.csv`;
        a.click();
        URL.revokeObjectURL(a.href);
    };

    const tabs: { key: Kind; label: string }[] = [        { key: 'contact', label: 'Contact Enquire List' },
        { key: 'university', label: 'University Enquire List' },
    ];

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-envelope-open-text me-2" />
                            Enquire Details
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            Messages submitted from Get In Touch and university enquiry forms
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <input
                            className="form-control form-control-sm"
                            style={{ width: 240 }}
                            placeholder="Search name, email, subject…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                        <select className="form-select form-select-sm" style={{ width: 140 }} value={statusFilter} onChange={(e) => setStatusFilter(e.target.value)}>
                            <option value="">All status</option>
                            <option value="new">New</option>
                            <option value="read">Read</option>
                            <option value="replied">Replied</option>
                            <option value="closed">Closed</option>
                        </select>
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void load(kind)}>
                            <i className="fas fa-sync-alt me-2" /> Refresh
                        </button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={exportCSV} disabled={loading || rows.length === 0}>
                            <i className="fas fa-download me-2" /> Export CSV
                        </button>
                    </div>
                </div>

                <ul className="nav nav-tabs mb-3">
                    {tabs.map((tab) => (
                        <li className="nav-item" key={tab.key}>
                            <button
                                type="button"
                                className={`nav-link${kind === tab.key ? ' active' : ''}`}
                                onClick={() => setKind(tab.key)}
                            >
                                {tab.label}
                            </button>
                        </li>
                    ))}
                </ul>

                {toast && <div className="alert alert-info py-2">{toast}</div>}
                {error && (
                    <div className="alert alert-danger d-flex justify-content-between align-items-center">
                        <span>{error}</span>
                        <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void load(kind)}>Retry</button>
                    </div>
                )}

                <div className="card border-0 shadow-sm">
                    <div className="table-responsive">
                        <table className="table table-striped table-bordered mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ width: 70 }}>S.No</th>
                                    <th>Name</th>
                                    <th>Phone No</th>
                                    <th>Email</th>
                                    {kind === 'university' && <th>University</th>}
                                    <th>Enquired About</th>
                                    {kind === 'university' && <th>User (Registered)</th>}
                                    <th>Message</th>
                                    <th style={{ width: 130 }}>Status</th>
                                    <th style={{ width: 90, textAlign: 'center' }}>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr>
                                        <td colSpan={kind === 'university' ? 10 : 8} className="text-center py-4 text-muted">
                                            Loading enquiries…
                                        </td>
                                    </tr>
                                ) : rows.length === 0 ? (
                                    <tr>
                                        <td colSpan={kind === 'university' ? 10 : 8} className="text-center py-4 text-muted">
                                            No Records Found
                                        </td>
                                    </tr>
                                ) : (
                                    rows.map((row, index) => (
                                        <tr key={row.id}>
                                            <td>{index + 1}</td>
                                            <td>{row.name}</td>
                                            <td>{row.phone_number || '—'}</td>
                                            <td>{row.email}</td>
                                            {kind === 'university' && <td>{row.university_name || 'N/A'}</td>}
                                            <td>{row.enquire_about || row.subject || '—'}</td>
                                            {kind === 'university' && <td>{row.registered_user || 'N/A'}</td>}
                                            <td style={{ maxWidth: 380 }}>{row.message}</td>
                                            <td>
                                                <select className="form-select form-select-sm" value={row.status || 'new'} disabled={busyRowId === row.id} onChange={(e) => void updateStatus(row, e.target.value)}>
                                                    <option value="new">New</option>
                                                    <option value="read">Read</option>
                                                    <option value="replied">Replied</option>
                                                    <option value="closed">Closed</option>
                                                </select>
                                            </td>
                                            <td className="text-center text-nowrap">
                                                <button type="button" className="btn btn-sm btn-link p-1" onClick={() => openView(row)} title="View / reply">
                                                    <i className="fa-solid fa-eye" />
                                                </button>
                                                <button type="button" className="btn btn-sm btn-link p-1" disabled={busyRowId === row.id} onClick={() => void remove(row)} title="Delete">
                                                    <i className="fa-solid fa-trash text-danger" />
                                                </button>
                                            </td>
                                        </tr>
                                    ))
                                )}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="enquiries" />
                </div>
            </div>

            {view && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog modal-lg">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">{view.subject || view.enquire_about || 'Enquiry'}</h5>
                                <button type="button" className="btn-close" onClick={() => setView(null)} />
                            </div>
                            <div className="modal-body">
                                <div className="text-muted mb-2" style={{ fontSize: 12 }}>
                                    {view.name} · {view.email} · {view.phone_number || 'no phone'} · {new Date(view.created_at).toLocaleString()} · status <strong className="text-capitalize">{view.status}</strong>
                                </div>
                                {view.university_name && <div className="mb-2" style={{ fontSize: 13 }}>University: <strong>{view.university_name}</strong></div>}
                                <div className="p-3 rounded mb-3" style={{ background: '#f8fafc', whiteSpace: 'pre-wrap' }}>{view.message}</div>
                                {view.admin_reply && (
                                    <div className="alert alert-info" style={{ fontSize: 13 }}>
                                        <div className="fw-semibold mb-1">Replied by {view.replied_by || 'admin'} · {view.replied_at ? new Date(view.replied_at).toLocaleString() : ''}</div>
                                        <div style={{ whiteSpace: 'pre-wrap' }}>{view.admin_reply}</div>
                                    </div>
                                )}
                                <label className="form-label">Reply</label>
                                <textarea className="form-control" rows={4} value={reply} onChange={(e) => setReply(e.target.value)}
                                    placeholder="Type the reply to save on this enquiry…" />
                                <div className="form-text">Saved on the enquiry and marks it replied. Email delivery requires SMTP to be configured.</div>
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setView(null)}>Close</button>
                                <button type="button" className="btn btn-primary" onClick={() => void sendReply()} disabled={busy || !reply.trim()}>Save reply</button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
