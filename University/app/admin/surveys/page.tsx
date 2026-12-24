'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface SurveyRow {
    id: string;
    user_id: string;
    student_name: string;
    student_email: string;
    country: string;
    discipline: string;
    intake: string;
    priorities: string[];
    rating?: number;
    rating_comment?: string;
    created_at: string;
}

interface ShortlistRow {
    id: string;
    name: string;
    country_name?: string;
    address?: string;
    ranking?: string;
    url?: string;
}

interface Facets {
    countries: string[];
    disciplines: { id: string; name: string }[];
    intakes: string[];
    years: string[];
}

interface Detail {
    id: string;
    user_id: string;
    student_name: string;
    student_email: string;
    country: string;
    discipline: string;
    intake: string;
    priorities: string[];
    answers: Record<string, Record<string, string>>;
    shortlist: ShortlistRow[];
    rating?: { rating: number; comment?: string; created_at?: string };
    created_at: string;
}

function fmt(value?: string) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime())) return value;
    return d.toLocaleString('en-US', { day: '2-digit', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12: true });
}

const pretty = (s: string) => (s || '').replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());

export default function AdminSurveysPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const router = useRouter();
    const [rows, setRows] = useState<SurveyRow[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [search, setSearch] = useState('');
    const [country, setCountry] = useState('');
    const [discipline, setDiscipline] = useState('');
    const [intake, setIntake] = useState('');
    const [year, setYear] = useState('');
    const [from, setFrom] = useState('');
    const [to, setTo] = useState('');
    const [facets, setFacets] = useState<Facets>({ countries: [], disciplines: [], intakes: [], years: [] });
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);
    const [detail, setDetail] = useState<Detail | null>(null);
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
            if (country) qs.set('country', country);
            if (discipline) qs.set('discipline', discipline);
            if (intake) qs.set('intake', intake);
            if (year) qs.set('year', year);
            if (from) qs.set('from', from);
            if (to) qs.set('to', to);
            const res = await fetch(`${API_URL}/api/admin/surveys?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            const data = await res.json();
            setRows(Array.isArray(data?.surveys) ? data.surveys : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load surveys.');
        } finally {
            setLoading(false);
        }
    }, [page, search, country, discipline, intake, year, from, to]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => { setPage(1); }, [search, country, discipline, intake, year, from, to]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        let alive = true;
        void (async () => {
            try {
                const res = await fetch(`${API_URL}/api/admin/surveys?facets=1&page=1&limit=1`, { credentials: 'include' });
                if (!res.ok) return;
                const data = await res.json();
                if (alive && data?.facets) setFacets(data.facets);
            } catch {
                // Filters still work without facets; the selects just stay empty.
            }
        })();
        return () => { alive = false; };
    }, [token, canAccessAdmin]);

    const clearFilters = () => {
        setSearch(''); setCountry(''); setDiscipline(''); setIntake('');
        setYear(''); setFrom(''); setTo('');
    };

    const open = useCallback(async (id: string) => {
        setDetailLoading(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/surveys/${encodeURIComponent(id)}`, { credentials: 'include' });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || safeApiErrorMessage(res.status)); return; }
            setDetail(body);
        } catch {
            setError('Could not load the survey.');
        } finally {
            setDetailLoading(false);
        }
    }, []);

    useEffect(() => {
        const id = new URLSearchParams(window.location.search).get('id');
        if (id && token && canAccessAdmin()) void open(id);
    }, [token, canAccessAdmin, open]);

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-square-poll-vertical me-2" /> Find Your Fit Surveys
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            {total} submission{total === 1 ? '' : 's'} · answers, shortlist and student ratings
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void load()}>
                            <i className="fas fa-sync-alt me-2" /> Refresh
                        </button>
                    </div>
                </div>

                {error && <div className="alert alert-danger">{error}</div>}

                <div className="card border-0 shadow-sm mb-3">
                    <div className="card-body p-3">
                        <div className="row g-2 align-items-end">
                            <div className="col-12 col-xl-4">
                                <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600, color: '#6b7280' }}>Search</label>
                                <input
                                    className="form-control form-control-sm"
                                    placeholder="Student, email, country, discipline or intake…"
                                    value={search}
                                    onChange={(e) => setSearch(e.target.value)}
                                />
                            </div>
                            <div className="col-6 col-md-3 col-xl-2">
                                <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600, color: '#6b7280' }}>Country</label>
                                <select className="form-select form-select-sm" value={country} onChange={(e) => setCountry(e.target.value)}>
                                    <option value="">Any country</option>
                                    {facets.countries.map((c) => <option key={c} value={c}>{c}</option>)}
                                </select>
                            </div>
                            <div className="col-6 col-md-3 col-xl-2">
                                <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600, color: '#6b7280' }}>Discipline</label>
                                <select className="form-select form-select-sm" value={discipline} onChange={(e) => setDiscipline(e.target.value)}>
                                    <option value="">Any discipline</option>
                                    {facets.disciplines.map((d) => <option key={d.id} value={d.id}>{d.name || d.id}</option>)}
                                </select>
                            </div>
                            <div className="col-6 col-md-3 col-xl-2">
                                <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600, color: '#6b7280' }}>Intake</label>
                                <select className="form-select form-select-sm" value={intake} onChange={(e) => setIntake(e.target.value)}>
                                    <option value="">Any intake</option>
                                    {facets.intakes.map((i) => <option key={i} value={i}>{i}</option>)}
                                </select>
                            </div>
                            <div className="col-6 col-md-3 col-xl-1">
                                <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600, color: '#6b7280' }}>Year</label>
                                <select className="form-select form-select-sm" value={year} onChange={(e) => setYear(e.target.value)}>
                                    <option value="">Any</option>
                                    {facets.years.map((y) => <option key={y} value={y}>{y}</option>)}
                                </select>
                            </div>
                            <div className="col-6 col-md-3 col-xl-1">
                                <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600, color: '#6b7280' }}>From</label>
                                <input type="date" className="form-control form-control-sm" value={from} onChange={(e) => setFrom(e.target.value)} />
                            </div>
                            <div className="col-6 col-md-3 col-xl-1">
                                <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600, color: '#6b7280' }}>To</label>
                                <input type="date" className="form-control form-control-sm" value={to} onChange={(e) => setTo(e.target.value)} />
                            </div>
                            <div className="col-12 col-md-3 col-xl-1">
                                <button type="button" className="btn btn-sm btn-outline-secondary w-100" onClick={clearFilters}>Clear</button>
                            </div>
                        </div>
                    </div>
                </div>

                <div className="card border-0 shadow-sm">
                    <div className="table-responsive">
                        <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ padding: '12px 14px' }}>Student</th>
                                    <th style={{ padding: '12px 14px' }}>Country</th>
                                    <th style={{ padding: '12px 14px' }}>Discipline</th>
                                    <th style={{ padding: '12px 14px' }}>Intake</th>
                                    <th style={{ padding: '12px 14px' }}>Rating</th>
                                    <th style={{ padding: '12px 14px' }}>Taken</th>
                                    <th style={{ padding: '12px 14px', textAlign: 'center' }}>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={7} className="text-center py-4 text-muted">Loading surveys…</td></tr>
                                ) : rows.length === 0 ? (
                                    <tr><td colSpan={7} className="text-center py-4 text-muted">No surveys yet.</td></tr>
                                ) : rows.map((row) => (
                                    <tr key={row.id}>
                                        <td style={{ padding: '10px 14px' }}>
                                            <div style={{ fontWeight: 600 }}>{row.student_name || row.student_email}</div>
                                            <div className="text-muted" style={{ fontSize: 11 }}>{row.student_email}</div>
                                        </td>
                                        <td style={{ padding: '10px 14px' }}>{row.country || '—'}</td>
                                        <td style={{ padding: '10px 14px' }}>{row.discipline || '—'}</td>
                                        <td style={{ padding: '10px 14px' }}>{row.intake || '—'}</td>
                                        <td style={{ padding: '10px 14px' }}>{row.rating ? '★'.repeat(row.rating) : '—'}</td>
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
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="surveys" />
                </div>
            </div>

            {(detail || detailLoading) && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog modal-xl modal-dialog-scrollable">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">Survey details</h5>
                                <button type="button" className="btn-close" onClick={() => setDetail(null)} />
                            </div>
                            <div className="modal-body">
                                {detailLoading || !detail ? (
                                    <div className="text-muted text-center py-4">Loading survey…</div>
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
                                        <div className="row g-2 mb-3" style={{ fontSize: 13 }}>
                                            <div className="col-md-4"><span className="text-muted">Country: </span><strong>{detail.country || '—'}</strong></div>
                                            <div className="col-md-4"><span className="text-muted">Discipline: </span><strong>{detail.discipline || '—'}</strong></div>
                                            <div className="col-md-4"><span className="text-muted">Intake: </span><strong>{detail.intake || '—'}</strong></div>
                                        </div>
                                        {detail.rating && (
                                            <div className="alert alert-info py-2" style={{ fontSize: 13 }}>
                                                <strong>Student rating:</strong> {'★'.repeat(detail.rating.rating)}{'☆'.repeat(Math.max(0, 5 - detail.rating.rating))}
                                                {detail.rating.comment ? <span className="ms-2">“{detail.rating.comment}”</span> : null}
                                            </div>
                                        )}
                                        <h6 className="fw-bold mt-3">Priorities</h6>
                                        <div className="mb-3">{detail.priorities?.length ? detail.priorities.map((p) => (
                                            <span key={p} className="badge bg-light text-dark me-1 mb-1">{pretty(p)}</span>
                                        )) : <span className="text-muted">—</span>}</div>

                                        <h6 className="fw-bold mt-3">Answers</h6>
                                        <div className="table-responsive mb-3">
                                            <table className="table table-sm mb-0" style={{ fontSize: 12 }}>
                                                <thead><tr><th>Priority</th><th>Question</th><th>Answer</th></tr></thead>
                                                <tbody>
                                                    {Object.keys(detail.answers || {}).length === 0 ? (
                                                        <tr><td colSpan={3} className="text-muted text-center py-2">No answers recorded.</td></tr>
                                                    ) : Object.entries(detail.answers).flatMap(([priority, answers]) =>
                                                        Object.entries(answers || {}).map(([q, a]) => (
                                                            <tr key={`${priority}-${q}`}>
                                                                <td className="text-muted">{pretty(priority)}</td>
                                                                <td>{pretty(q)}</td>
                                                                <td>{a || '—'}</td>
                                                            </tr>
                                                        )),
                                                    )}
                                                </tbody>
                                            </table>
                                        </div>

                                        <h6 className="fw-bold mt-3">Shortlisted universities</h6>
                                        <div className="table-responsive">
                                            <table className="table table-sm mb-0" style={{ fontSize: 12 }}>
                                                <thead><tr><th>University</th><th>Location</th><th>Ranking</th><th>Link</th></tr></thead>
                                                <tbody>
                                                    {(detail.shortlist || []).length === 0 ? (
                                                        <tr><td colSpan={4} className="text-muted text-center py-2">No shortlist generated.</td></tr>
                                                    ) : detail.shortlist.map((u) => (
                                                        <tr key={u.id}>
                                                            <td className="fw-semibold">{u.name}</td>
                                                            <td>{u.address || u.country_name || '—'}</td>
                                                            <td>{u.ranking || '—'}</td>
                                                            <td>{u.url ? <a href={u.url} target="_blank" rel="noreferrer">Visit</a> : '—'}</td>
                                                        </tr>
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
