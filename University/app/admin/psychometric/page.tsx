'use client';

import { useRouter } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { notifyAdminToast } from '@/lib/admin-toast';
import { adminFetch, AdminApiError } from '@/lib/admin-api';
import { useCallback, useEffect, useReducer, useRef, useState } from 'react';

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
    prior_violations?: number;
    prior_terminated?: number;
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
    total_score?: number;
    max_score?: number;
    percentage?: number;
    interpretation?: string;
    completed_at: string;
}

type TabType = 'pending' | 'approved' | 'rejected' | 'results';

interface State {
    registrations: Registration[];
    results: Result[];
    activeTab: TabType;
    loading: boolean;
    stats: {
        pending: number;
        approved: number;
        rejected: number;
        completed: number;
    };
}

type Action =
    | { type: 'SET_TAB'; payload: TabType }
    | { type: 'SET_LOADING'; payload: boolean }
    | { type: 'SET_REGISTRATIONS'; payload: Registration[] }
    | { type: 'SET_RESULTS'; payload: Result[] }
    | { type: 'SET_STATS'; payload: State['stats'] };

function reducer(state: State, action: Action): State {
    switch (action.type) {
        case 'SET_TAB':
            return { ...state, activeTab: action.payload };
        case 'SET_LOADING':
            return { ...state, loading: action.payload };
        case 'SET_REGISTRATIONS':
            return { ...state, registrations: action.payload };
        case 'SET_RESULTS':
            return { ...state, results: action.payload };
        case 'SET_STATS':
            return { ...state, stats: action.payload };
        default:
            return state;
    }
}

export default function PsychometricAdminPage() {
    const router = useRouter();
    const { user, token, isLoading, canAccessAdmin } = useAuth();

    const hasFetchedRef = useRef(false);
    const hasStatsRef = useRef(false);

    const [state, dispatch] = useReducer(reducer, {
        registrations: [],
        results: [],
        activeTab: 'pending',
        loading: true,
        stats: { pending: 0, approved: 0, rejected: 0, completed: 0 }
    });
    const [page, setPage] = useState(1);
    const [search, setSearch] = useState('');
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const [bulkBusy, setBulkBusy] = useState(false);
    const pageSize = 20;

    const bulkAll = async (action: 'approve' | 'reject') => {
        const pendingCount = state.stats.pending;
        const typed = window.prompt(`Type ${pendingCount} to ${action} ALL pending psychometric requests.`);
        if ((typed || '').trim() !== String(pendingCount)) return;
        setBulkBusy(true);
        try {
            const res = await adminFetch(`${API_URL}/api/admin/test-registrations/psychometric/bulk`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ action, reason: action === 'reject' ? 'Bulk decision by admin' : '', confirm_count: Number(typed) }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { notifyAdminToast(body?.error || 'Bulk action failed.'); return; }
            notifyAdminToast(body?.message || 'Done.');
            fetchData(state.activeTab);
        } catch { notifyAdminToast('Bulk action failed. Please try again.'); }
        finally { setBulkBusy(false); }
    };

    const exportCSV = () => {
        const isResults = state.activeTab === 'results';
        const source = (isResults ? state.results : state.registrations) as unknown as Array<Record<string, unknown>>;
        if (source.length === 0) return;
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        const keys = isResults
            ? Array.from(new Set(source.flatMap((r) => Object.keys(r).filter((k) => typeof r[k] !== 'object'))))
            : ['name', 'email', 'age', 'student_type', 'status', 'created_at'];
        const header = keys.map((k) => k.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase()));
        const lines = source.map((r) => keys.map((k) => r[k] ?? '').map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `psychometric-${isResults ? 'results' : 'approvals'}-page-${page}.csv`;
        a.click();
        URL.revokeObjectURL(a.href);
    };

    const fetchStats = useCallback(async () => {
        if (!token) return;

        try {
            const [pendingRes, approvedRes, rejectedRes, resultsRes] = await Promise.all([
                adminFetch(`${API_URL}/api/admin/psychometric/registrations?status=pending&page=1&limit=1`, {
                    headers: {},
                }),
                adminFetch(`${API_URL}/api/admin/psychometric/registrations?status=approved&page=1&limit=1`, {
                    headers: {},
                }),
                adminFetch(`${API_URL}/api/admin/psychometric/registrations?status=rejected&page=1&limit=1`, {
                    headers: {},
                }),
                adminFetch(`${API_URL}/api/admin/psychometric/results?page=1&limit=1`, {
                    headers: {},
                })
            ]);

            const [pending, approved, rejected, completed] = await Promise.all([
                pendingRes.json(),
                approvedRes.json(),
                rejectedRes.json(),
                resultsRes.json()
            ]);

            dispatch({
                type: 'SET_STATS',
                payload: {
                    pending: pending.total ?? pending.count ?? 0,
                    approved: approved.total ?? approved.count ?? 0,
                    rejected: rejected.total ?? rejected.count ?? 0,
                    completed: completed.total ?? completed.count ?? 0
                }
            });
        } catch (error) {
            notifyAdminToast(error instanceof AdminApiError ? error.message : 'Could not load Psychometric statistics. Please try again.');
        }
    }, [token]);

    const fetchData = useCallback(async (tab: TabType) => {
        if (!token) return;

        dispatch({ type: 'SET_LOADING', payload: true });
        try {
            if (tab !== 'results') {
                const qs = new URLSearchParams({ status: tab, page: String(page), limit: String(pageSize) });
                if (search.trim()) qs.set('q', search.trim());
                const response = await adminFetch(`${API_URL}/api/admin/psychometric/registrations?${qs.toString()}`, {
                    headers: {},
                });

                if (response.ok) {
                    const data = await response.json();
                    const rows = data.registrations || [];
                    setTotal(Number(data.total) || 0);
                    setTotalPages(Math.max(1, Number(data.totalPages) || 1));
                    dispatch({ type: 'SET_REGISTRATIONS', payload: rows });
                    if (tab === 'pending') {
                        void (async () => {
                            try {
                                const allRes = await adminFetch(`${API_URL}/api/admin/psychometric/registrations`, { headers: {} });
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
                                dispatch({ type: 'SET_REGISTRATIONS', payload: enrichedRows });
                            } catch { /* integrity history is best-effort */ }
                        })();
                    }
                }
            } else {
                const qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
                if (search.trim()) qs.set('q', search.trim());
                const response = await adminFetch(`${API_URL}/api/admin/psychometric/results?${qs.toString()}`, {
                    headers: {},
                });

                if (response.ok) {
                    const data = await response.json();
                    dispatch({ type: 'SET_RESULTS', payload: data.results || [] });
                    setTotal(Number(data.total) || 0);
                    setTotalPages(Math.max(1, Number(data.totalPages) || 1));
                }
            }
        } catch (error) {
            notifyAdminToast(error instanceof AdminApiError ? error.message : 'Could not load Psychometric registrations. Please try again.');
        } finally {
            dispatch({ type: 'SET_LOADING', payload: false });
        }
    }, [token, page, search]);

    useEffect(() => {
        if (!token || !user) return;
        void fetchData(state.activeTab);
        // Refetch when the search or page changes; tab clicks fetch explicitly.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [page, search]);

    useEffect(() => { setPage(1); }, [state.activeTab, search]);

    useEffect(() => {
        if (hasStatsRef.current) return;

        if (!isLoading && user && token) {
            hasStatsRef.current = true;
            fetchStats();
        }
    }, [user, token, isLoading, fetchStats]);

    useEffect(() => {
        if (hasFetchedRef.current) return;

        if (isLoading) return;

        if (!user) {
            router.push('/login');
            return;
        }

        if (token) {
            hasFetchedRef.current = true;
            fetchData(state.activeTab);
        }
    }, [user, token, isLoading, fetchData, router]);

    const handleTabChange = useCallback((tab: TabType) => {

        if (tab !== 'results') {
            dispatch({ type: 'SET_REGISTRATIONS', payload: [] });
        } else {
            dispatch({ type: 'SET_RESULTS', payload: [] });
        }

        dispatch({ type: 'SET_LOADING', payload: true });

        dispatch({ type: 'SET_TAB', payload: tab });

        setTimeout(() => {
            fetchData(tab);
        }, 0);
    }, [fetchData]);

    const handleApprove = useCallback(async (id: string) => {
        if (!confirm('Are you sure you want to approve this registration?')) {
            return;
        }

        try {
            const response = await adminFetch(`${API_URL}/api/admin/psychometric/approve/${id}`, {
                method: 'POST',
                headers: {},
            });

            if (response.ok) {
                fetchData(state.activeTab);
            } else {
                notifyAdminToast('Could not approve this registration. Please try again.');
            }
        } catch {
            notifyAdminToast('Could not approve this registration. Please check your connection and try again.');
        }
    }, [token, state.activeTab, fetchData]);

    const handleReject = useCallback(async (id: string) => {
        const reason = prompt('Please provide a reason for rejection:');
        if (!reason) {
            return;
        }

        try {
            const response = await adminFetch(`${API_URL}/api/admin/psychometric/reject/${id}`, {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify({ reason }),
            });

            if (response.ok) {
                fetchData(state.activeTab);
            } else {
                notifyAdminToast('Could not reject this registration. Please try again.');
            }
        } catch {
            notifyAdminToast('Could not reject this registration. Please check your connection and try again.');
        }
    }, [token, state.activeTab, fetchData]);

    return (
        <AdminLayout>
            {isLoading ? (
                <div className="text-center py-5">
                    <div className="spinner-border text-primary" role="status">
                        <span className="visually-hidden">Loading...</span>
                    </div>
                </div>
            ) : (
                <>
                    <div className="card border-0 shadow-sm mb-4" style={{
                        background: 'linear-gradient(135deg, #9a3197 0%, #7c2a79 100%)',
                        color: 'white',
                        borderRadius: '8px'
                    }}>
                        <div className="card-body p-3">
                            <div className="d-flex justify-content-between align-items-center">
                                <div>
                                    <h4 className="mb-1" style={{ fontSize: '20px', fontWeight: '600' }}>Psychometric Test Approvals</h4>
                                    <p className="mb-0 opacity-75" style={{ fontSize: '13px' }}>Manage user registrations for psychometric assessments</p>
                                </div>
                                <div style={{ fontSize: '40px', opacity: 0.3 }}>
                                    <i className="fas fa-brain"></i>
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
                                        {state.stats.pending}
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
                                        {state.stats.approved}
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
                                        {state.stats.rejected}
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
                                        {state.stats.completed}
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
                                        className={`nav-link ${state.activeTab === 'pending' ? 'active' : ''}`}
                                        onClick={() => handleTabChange('pending')}
                                        style={{
                                            color: state.activeTab === 'pending' ? '#9a3197' : '#666',
                                            borderBottom: state.activeTab === 'pending' ? '3px solid #9a3197' : 'none',
                                            fontWeight: state.activeTab === 'pending' ? '600' : 'normal'
                                        }}
                                    >
                                        Pending ({state.stats.pending})
                                    </button>
                                </li>
                                <li className="nav-item">
                                    <button
                                        className={`nav-link ${state.activeTab === 'approved' ? 'active' : ''}`}
                                        onClick={() => handleTabChange('approved')}
                                        style={{
                                            color: state.activeTab === 'approved' ? '#10b981' : '#666',
                                            borderBottom: state.activeTab === 'approved' ? '3px solid #10b981' : 'none',
                                            fontWeight: state.activeTab === 'approved' ? '600' : 'normal'
                                        }}
                                    >
                                        Approved ({state.stats.approved})
                                    </button>
                                </li>
                                <li className="nav-item">
                                    <button
                                        className={`nav-link ${state.activeTab === 'rejected' ? 'active' : ''}`}
                                        onClick={() => handleTabChange('rejected')}
                                        style={{
                                            color: state.activeTab === 'rejected' ? '#ef4444' : '#666',
                                            borderBottom: state.activeTab === 'rejected' ? '3px solid #ef4444' : 'none',
                                            fontWeight: state.activeTab === 'rejected' ? '600' : 'normal'
                                        }}
                                    >
                                        Rejected ({state.stats.rejected})
                                    </button>
                                </li>
                                <li className="nav-item">
                                    <button
                                        className={`nav-link ${state.activeTab === 'results' ? 'active' : ''}`}
                                        onClick={() => handleTabChange('results')}
                                        style={{
                                            color: state.activeTab === 'results' ? '#8b5cf6' : '#666',
                                            borderBottom: state.activeTab === 'results' ? '3px solid #8b5cf6' : 'none',
                                            fontWeight: state.activeTab === 'results' ? '600' : 'normal'
                                        }}
                                    >
                                        Results ({state.stats.completed})
                                    </button>
                                </li>
                            </ul>
                        </div>

                        <div className="card-body p-3" key={`tab-content-${state.activeTab}`}>
                            <div className="mb-3 d-flex gap-2 flex-wrap align-items-center">
                                <input
                                    className="form-control form-control-sm"
                                    style={{ maxWidth: 280 }}
                                    placeholder="Search name, email or status…"
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                />
                                {state.activeTab === 'pending' && (
                                    <>
                                        <button type="button" className="btn btn-sm btn-success" disabled={bulkBusy || state.stats.pending === 0} onClick={() => void bulkAll('approve')}>
                                            {bulkBusy ? 'Working…' : 'Approve all pending'}
                                        </button>
                                        <button type="button" className="btn btn-sm btn-outline-danger" disabled={bulkBusy || state.stats.pending === 0} onClick={() => void bulkAll('reject')}>
                                            Reject all pending
                                        </button>
                                    </>
                                )}
                                <button type="button" className="btn btn-sm btn-outline-secondary" disabled={state.activeTab === 'results' ? state.results.length === 0 : state.registrations.length === 0} onClick={exportCSV}>Export CSV</button>
                            </div>
                            {state.loading ? (
                                <div className="text-center py-5" key="loading-spinner">
                                    <div className="spinner-border text-primary" role="status">
                                        <span className="visually-hidden">Loading...</span>
                                    </div>
                                </div>
                            ) : state.activeTab !== 'results' ? (
                                state.registrations.length === 0 ? (
                                    <div className="text-center py-5">
                                        <i className="fas fa-inbox fa-3x text-muted mb-3"></i>
                                        <p className="text-muted">No {state.activeTab} registrations found</p>
                                    </div>
                                ) : (
                                    <div className="table-responsive">
                                        <table className="table table-hover align-middle mb-0">
                                            <thead className="table-light">
                                                <tr style={{ fontSize: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                                                    <th>Name</th>
                                                    <th>Email</th>
                                                    <th>Age</th>
                                                    <th>Type</th>
                                                    <th>Registered</th>
                                                    <th>Status</th>
                                                    {state.activeTab === 'pending' && <th>Actions</th>}
                                                    {state.activeTab === 'rejected' && <th>Reason</th>}
                                                </tr>
                                            </thead>
                                            <tbody>
                                                {state.registrations.map((reg) => (
                                                    <tr key={`${reg.id}-${state.activeTab}`} style={{ fontSize: '13px' }}>
                                                        <td className="fw-semibold">{reg.name}
                                                        {(state.activeTab === 'pending' && ((reg.prior_violations ?? 0) > 0 || (reg.prior_terminated ?? 0) > 0)) && (
                                                            <div style={{ fontSize: '10px', color: '#92400e', fontWeight: 600, marginTop: '2px' }}>
                                                                ⚠ history: {reg.prior_violations ?? 0} prior violation{(reg.prior_violations ?? 0) === 1 ? '' : 's'}
                                                                {(reg.prior_terminated ?? 0) > 0 ? ` · ${reg.prior_terminated} terminated` : ''}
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
                                                        <td className="text-muted"><Link href={`/admin/students/${encodeURIComponent(reg.user_id)}`} className="text-decoration-none">{reg.email}</Link></td>
                                                        <td>{reg.age} years</td>
                                                        <td>
                                                            <span className="badge bg-secondary" style={{ fontSize: '11px' }}>
                                                                {reg.student_type}
                                                            </span>
                                                        </td>
                                                        <td className="text-muted">
                                                            {new Date(reg.created_at).toLocaleDateString()}
                                                        </td>
                                                        <td>
                                                            <span
                                                                className="badge"
                                                                style={{
                                                                    backgroundColor:
                                                                        reg.status === 'pending' ? '#fef3c7' :
                                                                            reg.status === 'approved' ? '#d1fae5' : '#fee2e2',
                                                                    color:
                                                                        reg.status === 'pending' ? '#92400e' :
                                                                            reg.status === 'approved' ? '#065f46' : '#991b1b',
                                                                    fontSize: '11px'
                                                                }}
                                                            >
                                                                {reg.status}
                                                            </span>
                                                        </td>
                                                        {state.activeTab === 'pending' && (
                                                            <td>
                                                                <div className="btn-group btn-group-sm">
                                                                    <button
                                                                        onClick={() => handleApprove(reg.id)}
                                                                        className="btn btn-success"
                                                                        style={{ fontSize: '11px' }}
                                                                    >
                                                                        <i className="fas fa-check me-1"></i>
                                                                        Approve
                                                                    </button>
                                                                    <button
                                                                        onClick={() => handleReject(reg.id)}
                                                                        className="btn btn-danger"
                                                                        style={{ fontSize: '11px' }}
                                                                    >
                                                                        <i className="fas fa-times me-1"></i>
                                                                        Reject
                                                                    </button>
                                                                </div>
                                                            </td>
                                                        )}
                                                        {state.activeTab === 'rejected' && (
                                                            <td className="text-danger" style={{ fontSize: '12px' }}>
                                                                {reg.reason || 'Not specified'}
                                                            </td>
                                                        )}
                                                    </tr>
                                                ))}
                                            </tbody>
                                        </table>
                                    </div>
                                )
                            ) : (
                                state.results.length === 0 ? (
                                    <div className="text-center py-5">
                                        <i className="fas fa-chart-bar fa-3x text-muted mb-3"></i>
                                        <p className="text-muted">No test results found</p>
                                    </div>
                                ) : (
                                    <div className="table-responsive">
                                        <table className="table table-hover align-middle mb-0">
                                            <thead className="table-light">
                                                <tr style={{ fontSize: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>
                                                    <th>Name</th>
                                                    <th>Email</th>
                                                    <th>Age</th>
                                                    <th>Type</th>
                                                    <th>Outcome</th>
                                                    <th>Completed</th>
                                                    <th>Actions</th>
                                                </tr>
                                            </thead>
                                            <tbody>
                                                {state.results.map((result) => {
                                                    return (
                                                        <tr key={`result-${result.id}`} style={{ fontSize: '13px' }}>
                                                            <td className="fw-semibold">{result.name}</td>
                                                            <td className="text-muted">{result.email}</td>
                                                            <td>{result.age} years</td>
                                                            <td>
                                                                <span className="badge bg-secondary" style={{ fontSize: '11px' }}>
                                                                    {result.student_type}
                                                                </span>
                                                            </td>
                                                            <td colSpan={2}>{result.interpretation || 'Completed'}</td>
                                                            <td className="text-muted">
                                                                {new Date(result.completed_at).toLocaleDateString()}
                                                            </td>
                                                            <td>
                                                                <Link
                                                                    href={`/admin/psychometric/result/${result.id}`}
                                                                    className="btn btn-sm"
                                                                    style={{
                                                                        backgroundColor: '#9a3197',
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
                                                    );
                                                })}
                                            </tbody>
                                        </table>
                                    </div>
                                )
                            )}
                            {!state.loading && (
                                <AdminPagination
                                    page={page}
                                    totalPages={totalPages}
                                    total={total}
                                    onChange={setPage}
                                    itemLabel={state.activeTab === 'results' ? 'results' : 'registrations'}
                                />
                            )}
                        </div>
                    </div>
                </>
            )}
        </AdminLayout>
    );
}
