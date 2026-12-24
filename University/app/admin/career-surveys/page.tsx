'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface CareerRow {
    id: string;
    user_id: string;
    student_name: string;
    student_email: string;
    answered: number;
    top_category: string;
    created_at: string;
    viewed_at?: string;
    viewed_by?: string;
}

interface CareerDetail {
    id: string;
    user_id: string;
    student_name: string;
    student_email: string;
    answers: Record<string, string>;
    results: Record<string, number>;
    top_categories: { code: string; definition: string; subcategories?: string[] }[];
    created_at: string;
}

function fmt(value?: string) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime())) return value;
    return d.toLocaleString('en-US', { day: '2-digit', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12: true });
}

export default function AdminCareerSurveysPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const router = useRouter();
    const [rows, setRows] = useState<CareerRow[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [search, setSearch] = useState('');
    const [status, setStatus] = useState('all');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);
    const [detail, setDetail] = useState<CareerDetail | null>(null);
    const [detailLoading, setDetailLoading] = useState(false);
    const pageSize = 20;

    useEffect(() => {
        if (!isLoading && (!user || !canAccessAdmin())) router.push('/login');
    }, [user, isLoading, canAccessAdmin, router]);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
            if (search.trim()) qs.set('q', search.trim());
            if (status !== 'all') qs.set('status', status);
            const res = await fetch(`${API_URL}/api/admin/career-surveys?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            const data = await res.json();
            setRows(Array.isArray(data?.career_surveys) ? data.career_surveys : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load career surveys.');
        } finally {
            setLoading(false);
        }
    }, [page, search, status]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => { setPage(1); }, [search, status]);

    const open = async (id: string) => {
        setDetailLoading(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/career-surveys/${encodeURIComponent(id)}`, { credentials: 'include' });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || safeApiErrorMessage(res.status)); return; }
            setDetail(body);
            setRows((prev) => prev.map((r) => r.id === id ? { ...r, viewed_at: new Date().toISOString() } : r));
            if (status === 'unread') void load();
        } catch {
            setError('Could not load the career survey.');
        } finally {
            setDetailLoading(false);
        }
    };

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    const ranked = detail ? Object.entries(detail.results || {}).sort((a, b) => b[1] - a[1]) : [];

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-briefcase me-2" /> Career Interest Surveys
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            {total} submission{total === 1 ? '' : 's'} · RIASEC category results
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <select
                            className="form-select form-select-sm"
                            style={{ width: 150 }}
                            value={status}
                            onChange={(e) => setStatus(e.target.value)}
                            aria-label="Filter by read status"
                        >
                            <option value="all">All responses</option>
                            <option value="unread">Unread only</option>
                            <option value="read">Read only</option>
                        </select>
                        <input
                            className="form-control form-control-sm"
                            style={{ width: 240 }}
                            placeholder="Search student…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void load()}>
                            <i className="fas fa-sync-alt me-2" /> Refresh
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
                                    <th style={{ padding: '12px 14px' }}>Answered</th>
                                    <th style={{ padding: '12px 14px' }}>Top category</th>
                                    <th style={{ padding: '12px 14px' }}>Taken</th>
                                    <th style={{ padding: '12px 14px', textAlign: 'center' }}>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={5} className="text-center py-4 text-muted">Loading career surveys…</td></tr>
                                ) : rows.length === 0 ? (
                                    <tr><td colSpan={5} className="text-center py-4 text-muted">No career surveys yet.</td></tr>
                                ) : rows.map((row) => (
                                    <tr key={row.id}>
                                        <td style={{ padding: '10px 14px' }}>
                                            <div style={{ fontWeight: 600 }}>
                                                {row.student_name || row.student_email}
                                                {!row.viewed_at && <span className="badge bg-danger ms-2" style={{ fontSize: 10 }}>New</span>}
                                            </div>
                                            <div className="text-muted" style={{ fontSize: 11 }}>{row.student_email}</div>
                                        </td>
                                        <td style={{ padding: '10px 14px' }}>{row.answered}</td>
                                        <td style={{ padding: '10px 14px' }}><span className="badge bg-light text-dark">{row.top_category || '—'}</span></td>
                                        <td style={{ padding: '10px 14px' }}>{fmt(row.created_at)}</td>
                                        <td style={{ padding: '10px 14px', textAlign: 'center', whiteSpace: 'nowrap' }}>
                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => void open(row.id)}>View</button>
                                            <Link href={`/admin/students/${encodeURIComponent(row.user_id)}`} className="btn btn-sm btn-link p-1">Student</Link>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="responses" />
                </div>
            </div>

            {(detail || detailLoading) && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog modal-lg modal-dialog-scrollable">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">Career survey result</h5>
                                <button type="button" className="btn-close" onClick={() => setDetail(null)} />
                            </div>
                            <div className="modal-body">
                                {detailLoading || !detail ? (
                                    <div className="text-muted text-center py-4">Loading result…</div>
                                ) : (
                                    <>
                                        <div className="d-flex justify-content-between flex-wrap gap-2 mb-3">
                                            <div>
                                                <div className="fw-bold">{detail.student_name || detail.student_email}</div>
                                                <div className="text-muted" style={{ fontSize: 12 }}>{detail.student_email} · {fmt(detail.created_at)}</div>
                                            </div>
                                            <Link href={`/admin/students/${encodeURIComponent(detail.user_id)}`} className="btn btn-sm btn-outline-primary">
                                                Open student
                                            </Link>
                                        </div>

                                        <h6 className="fw-bold">Top categories</h6>
                                        <div className="mb-3">
                                            {(detail.top_categories || []).length === 0 ? <span className="text-muted">—</span> : detail.top_categories.map((c, i) => (
                                                <div key={`${c.code}-${i}`} className="mb-2 p-2 rounded" style={{ background: '#f8fafc' }}>
                                                    <div className="fw-semibold">{i + 1}. {c.code}</div>
                                                    <div className="text-muted" style={{ fontSize: 12 }}>{c.definition}</div>
                                                    {c.subcategories?.length ? (
                                                        <div className="mt-1">{c.subcategories.map((s) => <span key={s} className="badge bg-light text-dark me-1">{s}</span>)}</div>
                                                    ) : null}
                                                </div>
                                            ))}
                                        </div>

                                        <h6 className="fw-bold">Category scores</h6>
                                        <div className="table-responsive mb-3">
                                            <table className="table table-sm mb-0" style={{ fontSize: 12 }}>
                                                <thead><tr><th>Category</th><th>Score</th></tr></thead>
                                                <tbody>
                                                    {ranked.length === 0 ? (
                                                        <tr><td colSpan={2} className="text-muted text-center py-2">No scores.</td></tr>
                                                    ) : ranked.map(([k, v]) => <tr key={k}><td>{k}</td><td>{v}</td></tr>)}
                                                </tbody>
                                            </table>
                                        </div>

                                        <h6 className="fw-bold">Answers ({Object.keys(detail.answers || {}).length})</h6>
                                        <div className="table-responsive">
                                            <table className="table table-sm mb-0" style={{ fontSize: 12 }}>
                                                <thead><tr><th>Question</th><th>Answer</th></tr></thead>
                                                <tbody>
                                                    {Object.entries(detail.answers || {}).map(([q, a]) => (
                                                        <tr key={q}><td>{q}</td><td>{a || '—'}</td></tr>
                                                    ))}
                                                </tbody>
                                            </table>
                                        </div>
                                    </>
                                )}
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setDetail(null)}>Close</button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
