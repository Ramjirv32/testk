'use client';

import { useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import Link from 'next/link';
import { notifyAdminToast } from '@/lib/admin-toast';
import { adminFetch, AdminApiError } from '@/lib/admin-api';

interface Registration {
    id: string;
    user_id: string;
    email: string;
    name: string;
    age: number;
    student_type: string;
    status: string;
    created_at: string;
    reason?: string;
    violation_count?: number;
    integrity_flags?: string[];
    terminated_at?: string;
    termination_reason?: string;
}

interface Result {
    id: string;
    email: string;
    name: string;
    age: number;
    student_type: string;
    practical_score?: number;
    enterprising_score?: number;
    social_score?: number;
    creative_score?: number;
    investigative_score?: number;
    organisational_score?: number;
    top_category?: string;
    completed_at: string;
}

export default function PescioAdminPage() {
    const router = useRouter();
    const { user, token, isLoading, canAccessAdmin } = useAuth();
    const [registrations, setRegistrations] = useState<Registration[]>([]);
    const [results, setResults] = useState<Result[]>([]);
    const [activeTab, setActiveTab] = useState<'pending' | 'approved' | 'rejected' | 'results'>('pending');
    const [loading, setLoading] = useState(true);
    const [stats, setStats] = useState({
        pending: 0,
        approved: 0,
        rejected: 0,
        completed: 0
    });
    const [rejectReason, setRejectReason] = useState('');
    const [bulkBusy, setBulkBusy] = useState(false);
    const [selectedId, setSelectedId] = useState<string | null>(null);
    const [page, setPage] = useState(1);
    const [search, setSearch] = useState('');
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const pageSize = 20;

    useEffect(() => {
        if (!isLoading && (!user || !canAccessAdmin())) {
            router.replace('/login');
            return;
        }

        if (user && token) {
            fetchData();
        }
    }, [user, token, isLoading, canAccessAdmin, activeTab, page, search]);

    useEffect(() => { setPage(1); }, [activeTab, search]);

    const fetchData = async () => {
        setLoading(true);
        try {
            if (activeTab !== 'results') {
                const qs = new URLSearchParams({ status: activeTab, page: String(page), limit: String(pageSize) });
                if (search.trim()) qs.set('q', search.trim());
                const response = await adminFetch(`${API_URL}/api/admin/pescio/registrations?${qs.toString()}`, {
                    headers: {},
                });

                if (response.ok) {
                    const data = await response.json();
                    const rows = data.registrations || [];
                    setTotal(Number(data.total) || 0);
                    setTotalPages(Math.max(1, Number(data.totalPages) || 1));
                    setRegistrations(rows);
                    if (activeTab === 'pending') {
                        void (async () => {
                            try {
                                const allRes = await adminFetch(`${API_URL}/api/admin/pescio/registrations`, { headers: {} });
                                const allData = await allRes.json();
                                const allRows: Array<{ email?: string; violation_count?: number; status?: string }> = allData.registrations || [];
                                const priorStats = new Map<string, { violations: number; terminated: number }>();
                                allRows.forEach((row) => {
                                    if (!row.email) return;
                                    const previous = priorStats.get(row.email) || { violations: 0, terminated: 0 };
                                    previous.violations += row.violation_count || 0;
                                    if (row.status === 'terminated') previous.terminated += 1;
                                    priorStats.set(row.email, previous);
                                });
                                const enrichedRows = rows.map((reg: Registration) => ({
                                    ...reg,
                                    prior_violations: priorStats.get(reg.email)?.violations || 0,
                                    prior_terminated: priorStats.get(reg.email)?.terminated || 0,
                                }));
                                setRegistrations((current) => current.length === rows.length && current.every((reg, i) => reg.id === rows[i]?.id) ? enrichedRows : current);
                            } catch { /* integrity history is best-effort */ }
                        })();
                    }
                }
            } else {
                const qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
                if (search.trim()) qs.set('q', search.trim());
                const response = await adminFetch(`${API_URL}/api/admin/pescio/results?${qs.toString()}`, {
                    headers: {},
                });

                if (response.ok) {
                    const data = await response.json();
                    setResults(data.results || []);
                    setTotal(Number(data.total) || 0);
                    setTotalPages(Math.max(1, Number(data.totalPages) || 1));
                }
            }

            void fetchStats();
        } catch (error) {
            notifyAdminToast(error instanceof AdminApiError ? error.message : 'Could not load PESCIO registrations. Please try again.');
        } finally {
            setLoading(false);
        }
    };

    const fetchStats = async () => {
        try {
            const [pendingRes, approvedRes, rejectedRes, resultsRes] = await Promise.all([
                adminFetch(`${API_URL}/api/admin/pescio/registrations?status=pending&page=1&limit=1`, {
                    headers: {},
                }),
                adminFetch(`${API_URL}/api/admin/pescio/registrations?status=approved&page=1&limit=1`, {
                    headers: {},
                }),
                adminFetch(`${API_URL}/api/admin/pescio/registrations?status=rejected&page=1&limit=1`, {
                    headers: {},
                }),
                adminFetch(`${API_URL}/api/admin/pescio/results?page=1&limit=1`, {
                    headers: {},
                })
            ]);

            const [pending, approved, rejected, completed] = await Promise.all([
                pendingRes.json(),
                approvedRes.json(),
                rejectedRes.json(),
                resultsRes.json()
            ]);

            setStats({
                pending: pending.total ?? pending.count ?? 0,
                approved: approved.total ?? approved.count ?? 0,
                rejected: rejected.total ?? rejected.count ?? 0,
                completed: completed.total ?? completed.count ?? 0
            });
        } catch (error) {
            notifyAdminToast(error instanceof AdminApiError ? error.message : 'Could not load PESCIO statistics. Please try again.');
        }
    };

    const bulkAll = async (action: 'approve' | 'reject') => {
        const verb = action === 'approve' ? 'approve' : 'reject';
        const pendingCount = stats.pending;
        const typed = window.prompt(`Type ${pendingCount} to ${verb} ALL pending requests.`);
        if ((typed || '').trim() !== String(pendingCount)) return;
        setBulkBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/test-registrations/pescio/bulk`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ action, reason: action === 'reject' ? 'Bulk decision by admin' : '', confirm_count: Number(typed) }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { notifyAdminToast(body?.error || 'Bulk action failed.'); return; }
            notifyAdminToast(body?.message || 'Done.');
            await fetchData();
        } catch { notifyAdminToast('Bulk action failed. Please try again.'); }
        finally { setBulkBusy(false); }
    };

    const exportCSV = () => {
        const isResults = activeTab === 'results';
        const source = (isResults ? results : registrations) as unknown as Array<Record<string, unknown>>;
        if (source.length === 0) return;
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        // Results have a different shape per test. Export the current tab's
        // actual rows: registrations before completion, result fields after.
        const keys = isResults
            ? Array.from(new Set(source.flatMap((r) => Object.keys(r).filter((k) => k !== 'answers' && typeof r[k] !== 'object'))))
            : ['name', 'email', 'age', 'student_type', 'status', 'created_at'];
        const header = keys.map((k) => k.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase()));
        const lines = source.map((r) => keys.map((k) => r[k] ?? '').map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `pescio-${isResults ? 'results' : 'approvals'}-page-${page}.csv`;
        a.click();
        URL.revokeObjectURL(a.href);
    };

    const handleApprove = async (id: string) => {
        if (!confirm('Are you sure you want to approve this registration?')) {
            return;
        }

        try {
            const response = await adminFetch(`${API_URL}/api/admin/pescio/approve/${id}`, {
                method: 'POST',
                headers: {},
            });

            if (response.ok) {
                fetchData();
                alert('Registration approved successfully');
            } else {
                notifyAdminToast('Could not approve this registration. Please try again.');
            }
        } catch {
            notifyAdminToast('Could not approve this registration. Please check your connection and try again.');
        }
    };

    const handleReject = async (id: string) => {
        if (!rejectReason.trim()) {
            alert('Please provide a rejection reason');
            return;
        }

        try {
            const response = await adminFetch(`${API_URL}/api/admin/pescio/reject/${id}`, {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify({ reason: rejectReason }),
            });

            if (response.ok) {
                setRejectReason('');
                setSelectedId(null);
                fetchData();
                alert('Registration rejected successfully');
            } else {
                notifyAdminToast('Could not reject this registration. Please try again.');
            }
        } catch {
            notifyAdminToast('Could not reject this registration. Please check your connection and try again.');
        }
    };

    return (
        <AdminLayout>
            <div className="card border-0 shadow-sm mb-4" style={{
                background: 'linear-gradient(135deg, #06b6d4 0%, #0891b2 100%)',
                color: 'white',
                borderRadius: '8px'
            }}>
                <div className="card-body p-3">
                    <div className="d-flex justify-content-between align-items-center">
                        <div>
                            <h4 className="mb-1" style={{ fontSize: '20px', fontWeight: '600' }}>PESCIO Test Approvals</h4>
                            <p className="mb-0 opacity-75" style={{ fontSize: '13px' }}>Manage user registrations for PESCIO career interest test</p>
                        </div>
                        <div style={{ fontSize: '40px', opacity: 0.3 }}>
                            <i className="fas fa-compass"></i>
                        </div>
                    </div>
                </div>
            </div>

            {}
            <div className="row g-3 mb-4">
                <div className="col-md-3">
                    <div className="card border-0 shadow-sm" style={{ borderLeft: '4px solid #f59e0b', borderRadius: '8px' }}>
                        <div className="card-body p-3">
                            <p className="text-muted mb-1 text-uppercase" style={{ fontSize: '11px', fontWeight: '600' }}>
                                Pending
                            </p>
                            <h3 className="mb-0" style={{ color: '#f59e0b', fontSize: '28px' }}>
                                {stats.pending}
                            </h3>
                        </div>
                    </div>
                </div>
                <div className="col-md-3">
                    <div className="card border-0 shadow-sm" style={{ borderLeft: '4px solid #10b981', borderRadius: '8px' }}>
                        <div className="card-body p-3">
                            <p className="text-muted mb-1 text-uppercase" style={{ fontSize: '11px', fontWeight: '600' }}>
                                Approved
                            </p>
                            <h3 className="mb-0" style={{ color: '#10b981', fontSize: '28px' }}>
                                {stats.approved}
                            </h3>
                        </div>
                    </div>
                </div>
                <div className="col-md-3">
                    <div className="card border-0 shadow-sm" style={{ borderLeft: '4px solid #ef4444', borderRadius: '8px' }}>
                        <div className="card-body p-3">
                            <p className="text-muted mb-1 text-uppercase" style={{ fontSize: '11px', fontWeight: '600' }}>
                                Rejected
                            </p>
                            <h3 className="mb-0" style={{ color: '#ef4444', fontSize: '28px' }}>
                                {stats.rejected}
                            </h3>
                        </div>
                    </div>
                </div>
                <div className="col-md-3">
                    <div className="card border-0 shadow-sm" style={{ borderLeft: '4px solid #8b5cf6', borderRadius: '8px' }}>
                        <div className="card-body p-3">
                            <p className="text-muted mb-1 text-uppercase" style={{ fontSize: '11px', fontWeight: '600' }}>
                                Completed
                            </p>
                            <h3 className="mb-0" style={{ color: '#8b5cf6', fontSize: '28px' }}>
                                {stats.completed}
                            </h3>
                        </div>
                    </div>
                </div>
            </div>

            {}
            <div className="card border-0 shadow-sm">
                <div className="card-body p-0">
                    <ul className="nav nav-tabs border-bottom" style={{ padding: '0 20px' }}>
                        <li className="nav-item">
                            <button
                                className={`nav-link ${activeTab === 'pending' ? 'active' : ''}`}
                                onClick={() => setActiveTab('pending')}
                                style={{
                                    color: activeTab === 'pending' ? '#06b6d4' : '#666',
                                    borderBottom: activeTab === 'pending' ? '3px solid #06b6d4' : 'none',
                                    fontWeight: activeTab === 'pending' ? '600' : 'normal'
                                }}
                            >
                                Pending ({stats.pending})
                            </button>
                        </li>
                        <li className="nav-item">
                            <button
                                className={`nav-link ${activeTab === 'approved' ? 'active' : ''}`}
                                onClick={() => setActiveTab('approved')}
                                style={{
                                    color: activeTab === 'approved' ? '#10b981' : '#666',
                                    borderBottom: activeTab === 'approved' ? '3px solid #10b981' : 'none',
                                    fontWeight: activeTab === 'approved' ? '600' : 'normal'
                                }}
                            >
                                Approved ({stats.approved})
                            </button>
                        </li>
                        <li className="nav-item">
                            <button
                                className={`nav-link ${activeTab === 'rejected' ? 'active' : ''}`}
                                onClick={() => setActiveTab('rejected')}
                                style={{
                                    color: activeTab === 'rejected' ? '#ef4444' : '#666',
                                    borderBottom: activeTab === 'rejected' ? '3px solid #ef4444' : 'none',
                                    fontWeight: activeTab === 'rejected' ? '600' : 'normal'
                                }}
                            >
                                Rejected ({stats.rejected})
                            </button>
                        </li>
                        <li className="nav-item">
                            <button
                                className={`nav-link ${activeTab === 'results' ? 'active' : ''}`}
                                onClick={() => setActiveTab('results')}
                                style={{
                                    color: activeTab === 'results' ? '#8b5cf6' : '#666',
                                    borderBottom: activeTab === 'results' ? '3px solid #8b5cf6' : 'none',
                                    fontWeight: activeTab === 'results' ? '600' : 'normal'
                                }}
                            >
                                Results ({stats.completed})
                            </button>
                        </li>
                    </ul>

                    {}
                    <div className="p-4">
                        <div className="mb-3 d-flex gap-2 flex-wrap align-items-center">
                            <input
                                className="form-control form-control-sm"
                                style={{ maxWidth: 280 }}
                                placeholder="Search name, email or status…"
                                value={search}
                                onChange={(e) => setSearch(e.target.value)}
                            />
                            {activeTab === 'pending' && (
                                <>
                                    <button type="button" className="btn btn-sm btn-success" disabled={bulkBusy || stats.pending === 0} onClick={() => void bulkAll('approve')}>
                                        {bulkBusy ? 'Working…' : 'Approve all pending'}
                                    </button>
                                    <button type="button" className="btn btn-sm btn-outline-danger" disabled={bulkBusy || stats.pending === 0} onClick={() => void bulkAll('reject')}>
                                        Reject all pending
                                    </button>
                                </>
                            )}
                            <button type="button" className="btn btn-sm btn-outline-secondary" disabled={activeTab === 'results' ? results.length === 0 : registrations.length === 0} onClick={exportCSV}>
                                Export CSV
                            </button>
                        </div>
                        {loading ? (
                            <div className="text-center py-5">
                                <div className="spinner-border" role="status">
                                    <span className="visually-hidden">Loading...</span>
                                </div>
                            </div>
                        ) : (
                            <>
                                {activeTab !== 'results' ? (
                                    <div className="table-responsive">
                                        <table className="table table-hover">
                                            <thead style={{ backgroundColor: '#f8f9fa' }}>
                                                <tr>
                                                    <th>Name</th>
                                                    <th>Email</th>
                                                    <th>Age</th>
                                                    <th>Student Type</th>
                                                    <th>Registered</th>
                                                    <th>Actions</th>
                                                </tr>
                                            </thead>
                                            <tbody>
                                                {registrations.length === 0 ? (
                                                    <tr>
                                                        <td colSpan={6} className="text-center py-4 text-muted">
                                                            No registrations found
                                                        </td>
                                                    </tr>
                                                ) : (
                                                    registrations.map((reg) => (
                                                        <tr key={reg.id}>
                                                            <td className="fw-500">{reg.name}
                                                            {(activeTab === 'pending' && (((reg as { prior_violations?: number }).prior_violations ?? 0) > 0 || ((reg as { prior_terminated?: number }).prior_terminated ?? 0) > 0)) && (
                                                                <div style={{ fontSize: '10px', color: '#92400e', fontWeight: 600, marginTop: '2px' }}>
                                                                    ⚠ history: {(reg as { prior_violations?: number }).prior_violations ?? 0} prior violation{((reg as { prior_violations?: number }).prior_violations ?? 0) === 1 ? '' : 's'}
                                                                    {((reg as { prior_terminated?: number }).prior_terminated ?? 0) > 0 ? ` · ${(reg as { prior_terminated?: number }).prior_terminated} terminated` : ''}
                                                                </div>
                                                            )}
                                                            {((reg.violation_count ?? 0) > 0 || reg.status === 'terminated') && (
                                                                <details style={{ fontSize: '10px', color: '#b91c1c', fontWeight: 600, marginTop: '2px' }}>
                                                            <summary style={{ cursor: 'pointer', listStyle: 'none' }}>
                                                                🚩 {reg.violation_count ?? 0} violation{(reg.violation_count ?? 0) === 1 ? '' : 's'}
                                                                {reg.status === 'terminated' ? ' · terminated' : ''}
                                                                {(reg.integrity_flags || []).length > 0 ? ' ▸' : ''}
                                                            </summary>
                                                            {(reg.integrity_flags || []).length > 0 && (
                                                                <ul style={{ margin: '4px 0 0', paddingLeft: '14px', fontWeight: 400, color: '#7f1d1d', maxWidth: '240px' }}>
                                                                    {(reg.integrity_flags || []).map((flag, fi) => (
                                                                        <li key={fi} style={{ marginBottom: '2px', whiteSpace: 'normal' }}>{flag}</li>
                                                                    ))}
                                                                </ul>
                                                            )}
                                                        </details>
                                                            )}</td>
                                                            <td><Link href={`/admin/students/${encodeURIComponent(reg.user_id)}`} className="text-decoration-none">{reg.email}</Link></td>
                                                            <td>{reg.age}</td>
                                                            <td>
                                                                <span className="badge" style={{
                                                                    backgroundColor: '#e5e7eb',
                                                                    color: '#374151'
                                                                }}>
                                                                    {reg.student_type}
                                                                </span>
                                                            </td>
                                                            <td>{new Date(reg.created_at).toLocaleDateString()}</td>
                                                            <td>
                                                                {activeTab === 'pending' && (
                                                                    <div className="d-flex gap-2">
                                                                        <button
                                                                            className="btn btn-sm"
                                                                            style={{
                                                                                backgroundColor: '#10b981',
                                                                                color: 'white',
                                                                                border: 'none',
                                                                                padding: '5px 10px',
                                                                                fontSize: '12px'
                                                                            }}
                                                                            onClick={() => handleApprove(reg.id)}
                                                                        >
                                                                            Approve
                                                                        </button>
                                                                        <button
                                                                            className="btn btn-sm"
                                                                            style={{
                                                                                backgroundColor: '#ef4444',
                                                                                color: 'white',
                                                                                border: 'none',
                                                                                padding: '5px 10px',
                                                                                fontSize: '12px'
                                                                            }}
                                                                            onClick={() => {
                                                                                setSelectedId(reg.id);
                                                                                setRejectReason('');
                                                                            }}
                                                                            data-bs-toggle="modal"
                                                                            data-bs-target="#rejectModal"
                                                                        >
                                                                            Reject
                                                                        </button>
                                                                    </div>
                                                                )}
                                                                {activeTab !== 'pending' && (
                                                                    <span className="text-muted small">
                                                                        {reg.status === 'approved' ? ' Approved' : ' Rejected'}
                                                                    </span>
                                                                )}
                                                            </td>
                                                        </tr>
                                                    ))
                                                )}
                                            </tbody>
                                        </table>
                                    </div>
                                ) : (
                                    <div className="table-responsive">
                                        <table className="table table-hover">
                                            <thead style={{ backgroundColor: '#f8f9fa' }}>
                                                <tr>
                                                    <th>Name</th>
                                                    <th>Email</th>
                                                    <th>Age</th>
                                                    <th>Top Category</th>
                                                    <th>P</th>
                                                    <th>E</th>
                                                    <th>S</th>
                                                    <th>C</th>
                                                    <th>I</th>
                                                    <th>O</th>
                                                    <th>Completed</th>
                                                    <th>Actions</th>
                                                </tr>
                                            </thead>
                                            <tbody>
                                                {results.length === 0 ? (
                                                    <tr>
                                                        <td colSpan={12} className="text-center py-4 text-muted">
                                                            No results found
                                                        </td>
                                                    </tr>
                                                ) : (
                                                    results.map((result) => (
                                                        <tr key={result.id}>
                                                            <td className="fw-500">{result.name}</td>
                                                            <td>{result.email}</td>
                                                            <td>{result.age}</td>
                                                            <td>
                                                                <span className="badge" style={{
                                                                    backgroundColor: '#06b6d4',
                                                                    color: 'white'
                                                                }}>
                                                                    {result.top_category || 'N/A'}
                                                                </span>
                                                            </td>
                                                            <td><strong>{result.practical_score || 0}</strong></td>
                                                            <td><strong>{result.enterprising_score || 0}</strong></td>
                                                            <td><strong>{result.social_score || 0}</strong></td>
                                                            <td><strong>{result.creative_score || 0}</strong></td>
                                                            <td><strong>{result.investigative_score || 0}</strong></td>
                                                            <td><strong>{result.organisational_score || 0}</strong></td>
                                                            <td>{new Date(result.completed_at).toLocaleDateString()}</td>
                                                            <td>
                                                                <Link
                                                                    href={`/admin/pescio/result/${result.id}`}
                                                                    className="btn btn-sm"
                                                                    style={{
                                                                        backgroundColor: '#8b5cf6',
                                                                        color: 'white',
                                                                        border: 'none',
                                                                        padding: '5px 15px',
                                                                        fontSize: '12px'
                                                                    }}
                                                                >
                                                                    View
                                                                </Link>
                                                            </td>
                                                        </tr>
                                                    ))
                                                )}
                                            </tbody>
                                        </table>
                                    </div>
                                )}
                            </>
                        )}
                        {!loading && (
                            <AdminPagination
                                page={page}
                                totalPages={totalPages}
                                total={total}
                                onChange={setPage}
                                itemLabel={activeTab === 'results' ? 'results' : 'registrations'}
                            />
                        )}
                    </div>
                </div>
            </div>

            {}
            <div className="modal fade" id="rejectModal" tabIndex={-1}>
                <div className="modal-dialog">
                    <div className="modal-content">
                        <div className="modal-header">
                            <h5 className="modal-title">Reject Registration</h5>
                            <button type="button" className="btn-close" data-bs-dismiss="modal"></button>
                        </div>
                        <div className="modal-body">
                            <label className="form-label">Rejection Reason:</label>
                            <textarea
                                className="form-control"
                                rows={4}
                                value={rejectReason}
                                onChange={(e) => setRejectReason(e.target.value)}
                                placeholder="Enter reason for rejection..."
                            />
                        </div>
                        <div className="modal-footer">
                            <button type="button" className="btn btn-secondary" data-bs-dismiss="modal">Cancel</button>
                            <button
                                type="button"
                                className="btn"
                                style={{ backgroundColor: '#ef4444', color: 'white', border: 'none' }}
                                onClick={() => {
                                    if (selectedId) {
                                        handleReject(selectedId);
                                        const modal = new (window as any).bootstrap.Modal(
                                            document.getElementById('rejectModal')
                                        );
                                        modal.hide();
                                    }
                                }}
                            >
                                Reject
                            </button>
                        </div>
                    </div>
                </div>
            </div>
        </AdminLayout>
    );
}
