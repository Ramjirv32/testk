'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface Series {
    labels: string[];
    students: number[];
    surveys: number[];
    payments: number[];
}

interface RecentStudent {
    id: string;
    name: string;
    email: string;
    plan_name?: string;
    created_at: string;
}

interface RecentSurvey {
    id: string;
    user_id: string;
    country: string;
    discipline: string;
    created_at: string;
}

interface TrendingCollege {
    college_name: string;
    country?: string;
    search_count: number;
    last_searched?: string;
}

interface RecentEnquiry {
    id: string;
    name: string;
    email: string;
    subject?: string;
    status: string;
    created_at: string;
}

interface DashboardStats {
    data_incomplete?: boolean;
    total_students: number;
    students_this_month: number;
    students_last_month: number;
    total_surveys: number;
    surveys_this_month: number;
    total_enquiries: number;
    new_enquiries: number;
    active_subscriptions: number;
    total_plans: number;
    revenue_total: number;
    pending_count: number;
    approved_count: number;
    series?: Series;
    recent_students?: RecentStudent[];
    recent_surveys?: RecentSurvey[];
    recent_enquiries?: RecentEnquiry[];
    redis_stats?: { total_colleges: number; cache_ttl: string };
}

function fmt(value?: string) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime())) return '—';
    return d.toLocaleDateString('en-GB', { day: '2-digit', month: 'short', year: 'numeric' });
}

function money(value?: number) {
    return `₹${Number(value || 0).toFixed(2)}`;
}

const KPI = ({ label, value, sub, color, icon }: { label: string; value: string | number; sub?: string; color: string; icon: string }) => (
    <div className="col-sm-6 col-xl-3">
        <div className="card border-0 shadow-sm h-100" style={{ borderLeft: `4px solid ${color}`, borderRadius: 8 }}>
            <div className="card-body p-3">
                <div className="d-flex justify-content-between align-items-start">
                    <div>
                        <p className="text-muted mb-1 text-uppercase" style={{ fontSize: 11, fontWeight: 600, letterSpacing: 0.5 }}>{label}</p>
                        <h3 className="mb-0" style={{ color, fontSize: 26, fontWeight: 700 }}>{value}</h3>
                        {sub && <small className="text-muted" style={{ fontSize: 12 }}>{sub}</small>}
                    </div>
                    <div className="p-2 rounded-circle" style={{ backgroundColor: `${color}1a` }}>
                        <i className={icon} style={{ color, fontSize: 18 }} />
                    </div>
                </div>
            </div>
        </div>
    </div>
);

export default function AdminDashboard() {
    const { user, canAccessAdmin } = useAuth();
    const [stats, setStats] = useState<DashboardStats | null>(null);
    const [trending, setTrending] = useState<TrendingCollege[]>([]);
    const [loading, setLoading] = useState(true);
    const [loadError, setLoadError] = useState('');

    const fetchStats = useCallback(async () => {
        setLoading(true);
        setLoadError('');
        try {
            const res = await fetch(`${API_URL}/api/admin/dashboard-stats`, { credentials: 'include' });
            if (!res.ok) {
                setLoadError(safeApiErrorMessage(res.status));
                return;
            }
            setStats(await res.json());
        } catch {
            setLoadError('Could not load dashboard statistics. Please check your connection and try again.');
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        if (user && canAccessAdmin()) void fetchStats();
    }, [user, canAccessAdmin, fetchStats]);

    useEffect(() => {
        if (!user || !canAccessAdmin()) return;
        let alive = true;
        void (async () => {
            try {
                const res = await fetch(`${API_URL}/api/most-searched?limit=6`, { credentials: 'include' });
                if (!res.ok) return;
                const data = await res.json();
                if (alive && Array.isArray(data)) setTrending(data);
            } catch {
                // The dashboard still renders if trending data is unavailable.
            }
        })();
        return () => { alive = false; };
    }, [user, canAccessAdmin]);

    const series = stats?.series;
    const maxSeries = series
        ? Math.max(1, ...series.students, ...series.surveys, ...series.payments)
        : 1;

    return (
        <AdminLayout>
            {loadError && (
                <div role="alert" className="alert alert-danger d-flex align-items-center justify-content-between">
                    <span>{loadError}</span>
                    <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void fetchStats()}>Retry</button>
                </div>
            )}
            {!loadError && stats?.data_incomplete && (
                <div role="status" className="alert alert-warning d-flex align-items-center gap-2">
                    <i className="fas fa-triangle-exclamation" />
                    <span>Some numbers could not be loaded right now. Treat the affected zeros as unknown, not as real zeros.</span>
                </div>
            )}

            <div className="card border-0 shadow-sm mb-4" style={{ background: 'linear-gradient(135deg, #070642 0%, #1a0f5c 100%)', color: 'white', borderRadius: 8 }}>
                <div className="card-body p-3">
                    <div className="d-flex justify-content-between align-items-center">
                        <div>
                            <h4 className="mb-1" style={{ fontSize: 20, fontWeight: 600 }}>Welcome to Admin Dashboard</h4>
                            <p className="mb-0 opacity-75" style={{ fontSize: 13 }}>Students, subscriptions and university data at a glance</p>
                        </div>
                        <button className="btn btn-light btn-sm" onClick={() => void fetchStats()} disabled={loading} style={{ fontSize: 13, padding: '6px 16px' }}>
                            <i className="fas fa-sync-alt me-1" /> Refresh
                        </button>
                    </div>
                </div>
            </div>

            <div className="row g-3 mb-4">
                <KPI label="Total Students" value={loading ? '…' : stats?.total_students ?? 0} sub={`${stats?.students_this_month ?? 0} this month · ${(stats?.students_this_month ?? 0) - (stats?.students_last_month ?? 0) >= 0 ? '+' : ''}${(stats?.students_this_month ?? 0) - (stats?.students_last_month ?? 0)} vs last month`} color="#070642" icon="fas fa-user-graduate" />
                <KPI label="Surveys" value={loading ? '…' : stats?.total_surveys ?? 0} sub={`${stats?.surveys_this_month ?? 0} this month`} color="#9a3197" icon="fas fa-square-poll-vertical" />
                <KPI label="Enquiries" value={loading ? '…' : stats?.total_enquiries ?? 0} sub={`${stats?.new_enquiries ?? 0} new`} color="#f97316" icon="fas fa-envelope-open-text" />
                <KPI label="Active Subscriptions" value={loading ? '…' : stats?.active_subscriptions ?? 0} sub={`${stats?.total_plans ?? 0} plans`} color="#10b981" icon="fas fa-id-card" />
            </div>

            <div className="row g-3 mb-4">
                <KPI label="Revenue" value={loading ? '…' : money(stats?.revenue_total)} sub="Confirmed payments (net of refunds)" color="#0ea5e9" icon="fas fa-indian-rupee-sign" />
                <KPI label="Pending Colleges" value={loading ? '…' : stats?.pending_count ?? 0} sub="Awaiting approval" color="#f59e0b" icon="fas fa-clock" />
                <KPI label="Approved Colleges" value={loading ? '…' : stats?.approved_count ?? 0} sub="Live on the platform" color="#22c55e" icon="fas fa-check-circle" />
                <KPI label="Redis Entries" value={loading ? '…' : stats?.redis_stats?.total_colleges ?? 0} sub={`TTL ${stats?.redis_stats?.cache_ttl || 'N/A'}`} color="#3b82f6" icon="fas fa-database" />
            </div>

            <div className="row g-3 mb-4">
                <div className="col-lg-8">
                    <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 8 }}>
                        <div className="card-header bg-white border-bottom py-3">
                            <h6 className="mb-0 fw-bold" style={{ fontSize: 15 }}>
                                <i className="fas fa-chart-column me-2" style={{ color: '#070642' }} /> Last 6 months
                            </h6>
                        </div>
                        <div className="card-body">
                            {!series ? (
                                <div className="text-muted text-center py-5">{loading ? 'Loading…' : 'No activity yet.'}</div>
                            ) : (
                                <>
                                    <div className="d-flex align-items-end gap-3" style={{ height: 220 }}>
                                        {series.labels.map((label, i) => (
                                            <div key={label + i} className="flex-fill d-flex flex-column align-items-center justify-content-end gap-1" style={{ height: '100%' }}>
                                                <div className="d-flex align-items-end gap-1" style={{ height: '100%' }}>
                                                    {[
                                                        { key: 'students', color: '#070642', title: 'Students' },
                                                        { key: 'surveys', color: '#9a3197', title: 'Surveys' },
                                                        { key: 'payments', color: '#10b981', title: 'Payments' },
                                                    ].map((bar) => {
                                                        const raw = series[bar.key as keyof Series] as number[] | undefined;
                                                        const v = Number(raw?.[i] ?? 0);
                                                        return (
                                                            <div
                                                                key={bar.key}
                                                                title={`${bar.title}: ${v}`}
                                                                style={{
                                                                    width: 10,
                                                                    height: `${Math.max(4, (v / maxSeries) * 190)}px`,
                                                                    background: bar.color,
                                                                    borderRadius: '4px 4px 0 0',
                                                                }}
                                                            />
                                                        );
                                                    })}
                                                </div>
                                                <small className="text-muted" style={{ fontSize: 11 }}>{label}</small>
                                            </div>
                                        ))}
                                    </div>
                                    <div className="d-flex gap-3 mt-3" style={{ fontSize: 12 }}>
                                        <span><span style={{ display: 'inline-block', width: 10, height: 10, background: '#070642', borderRadius: 2, marginRight: 6 }} />Students</span>
                                        <span><span style={{ display: 'inline-block', width: 10, height: 10, background: '#9a3197', borderRadius: 2, marginRight: 6 }} />Surveys</span>
                                        <span><span style={{ display: 'inline-block', width: 10, height: 10, background: '#10b981', borderRadius: 2, marginRight: 6 }} />Payments</span>
                                    </div>
                                </>
                            )}
                        </div>
                    </div>
                </div>

                <div className="col-lg-4">
                    <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 8 }}>
                        <div className="card-header bg-white border-bottom py-3">
                            <h6 className="mb-0 fw-bold" style={{ fontSize: 15 }}>
                                <i className="fas fa-bolt me-2" style={{ color: '#070642' }} /> Quick actions
                            </h6>
                        </div>
                        <div className="card-body p-3">
                            <div className="d-grid gap-2">
                                <Link href="/admin/students" className="btn text-start" style={{ backgroundColor: '#eef2ff', color: '#070642' }}>
                                    <i className="fas fa-user-graduate me-2" /> Students
                                </Link>
                                <Link href="/admin/mbti" className="btn text-start" style={{ backgroundColor: '#fdf2f8', color: '#9d174d' }}>
                                    <i className="fas fa-clipboard-list me-2" /> Test Approvals
                                </Link>
                                <Link href="/admin/surveys" className="btn text-start" style={{ backgroundColor: '#f5f3ff', color: '#5b21b6' }}>
                                    <i className="fas fa-square-poll-vertical me-2" /> Find Your Fit Surveys
                                </Link>
                                <Link href="/admin/career-surveys" className="btn text-start" style={{ backgroundColor: '#ecfeff', color: '#155e75' }}>
                                    <i className="fas fa-briefcase me-2" /> Career Surveys
                                </Link>
                                <Link href="/admin/subscribers" className="btn text-start" style={{ backgroundColor: '#ecfdf5', color: '#047857' }}>
                                    <i className="fas fa-id-card me-2" /> Subscribers
                                </Link>
                                <Link href="/admin/payments" className="btn text-start" style={{ backgroundColor: '#eff6ff', color: '#1d4ed8' }}>
                                    <i className="fas fa-receipt me-2" /> Payments
                                </Link>
                                <Link href="/admin/enquiries" className="btn text-start" style={{ backgroundColor: '#fff7ed', color: '#c2410c' }}>
                                    <i className="fas fa-envelope-open-text me-2" /> Enquiries
                                </Link>
                                <Link href="/admin/pending" className="btn text-start" style={{ backgroundColor: '#fffbeb', color: '#b45309' }}>
                                    <i className="fas fa-clock me-2" /> Pending Colleges
                                </Link>
                                <Link href="/admin/test-results" className="btn text-start" style={{ backgroundColor: '#f5f3ff', color: '#6d28d9' }}>
                                    <i className="fas fa-clipboard-check me-2" /> Test Results
                                </Link>
                            </div>
                        </div>
                    </div>
                </div>
            </div>

            <div className="row g-3">
                <div className="col-lg-4">
                    <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 8 }}>
                        <div className="card-header bg-white border-bottom py-3 d-flex justify-content-between align-items-center">
                            <h6 className="mb-0 fw-bold" style={{ fontSize: 15 }}>Latest students</h6>
                            <Link href="/admin/students" className="btn btn-sm btn-link">View all</Link>
                        </div>
                        <div className="card-body p-0">
                            {loading ? (
                                <div className="text-muted p-3" style={{ fontSize: 13 }}>Loading…</div>
                            ) : (stats?.recent_students || []).length === 0 ? (
                                <div className="text-muted p-3" style={{ fontSize: 13 }}>No students yet.</div>
                            ) : (
                                (stats?.recent_students || []).map((s) => (
                                    <Link key={s.id} href={`/admin/students/${encodeURIComponent(s.id)}`} className="d-flex justify-content-between align-items-center px-3 py-2 text-decoration-none" style={{ borderBottom: '1px solid #f1f5f9', color: 'inherit' }}>
                                        <div>
                                            <div style={{ fontSize: 13, fontWeight: 600 }}>{s.name || s.email}</div>
                                            <div className="text-muted" style={{ fontSize: 11 }}>{s.email}</div>
                                        </div>
                                        <small className="text-muted">{fmt(s.created_at)}</small>
                                    </Link>
                                ))
                            )}
                        </div>
                    </div>
                </div>

                <div className="col-lg-4">
                    <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 8 }}>
                        <div className="card-header bg-white border-bottom py-3">
                            <h6 className="mb-0 fw-bold" style={{ fontSize: 15 }}>Latest surveys</h6>
                        </div>
                        <div className="card-body p-0">
                            {loading ? (
                                <div className="text-muted p-3" style={{ fontSize: 13 }}>Loading…</div>
                            ) : (stats?.recent_surveys || []).length === 0 ? (
                                <div className="text-muted p-3" style={{ fontSize: 13 }}>No surveys yet.</div>
                            ) : (
                                (stats?.recent_surveys || []).map((s) => (
                                    <Link key={s.id} href={`/admin/surveys?id=${encodeURIComponent(s.id)}`} className="d-block px-3 py-2 text-decoration-none" style={{ borderBottom: '1px solid #f1f5f9', color: 'inherit' }}>
                                        <div style={{ fontSize: 13, fontWeight: 600 }}>{s.country || 'Survey'} · {s.discipline || '—'}</div>
                                        <div className="text-muted" style={{ fontSize: 11 }}>{fmt(s.created_at)}</div>
                                    </Link>
                                ))
                            )}
                        </div>
                    </div>
                </div>

                <div className="col-lg-4">
                    <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 8 }}>
                        <div className="card-header bg-white border-bottom py-3 d-flex justify-content-between align-items-center">
                            <h6 className="mb-0 fw-bold" style={{ fontSize: 15 }}>Latest enquiries</h6>
                            <Link href="/admin/enquiries" className="btn btn-sm btn-link">View all</Link>
                        </div>
                        <div className="card-body p-0">
                            {loading ? (
                                <div className="text-muted p-3" style={{ fontSize: 13 }}>Loading…</div>
                            ) : (stats?.recent_enquiries || []).length === 0 ? (
                                <div className="text-muted p-3" style={{ fontSize: 13 }}>No enquiries yet.</div>
                            ) : (
                                (stats?.recent_enquiries || []).map((e) => (
                                    <div key={e.id} className="px-3 py-2" style={{ borderBottom: '1px solid #f1f5f9' }}>
                                        <div className="d-flex justify-content-between">
                                            <span style={{ fontSize: 13, fontWeight: 600 }}>{e.name || e.email}</span>
                                            <span className={`badge ${e.status === 'new' ? 'bg-warning text-dark' : 'bg-secondary'}`}>{e.status}</span>
                                        </div>
                                        <div className="text-muted" style={{ fontSize: 11 }}>{e.subject || e.email} · {fmt(e.created_at)}</div>
                                    </div>
                                ))
                            )}
                        </div>
                    </div>
                </div>
            </div>

            <div className="row g-3 mt-1">
                <div className="col-12">
                    <div className="card border-0 shadow-sm" style={{ borderRadius: 8 }}>
                        <div className="card-header bg-white border-bottom py-3 d-flex justify-content-between align-items-center">
                            <h6 className="mb-0 fw-bold" style={{ fontSize: 15 }}>
                                <i className="fas fa-fire me-2" style={{ color: '#f97316' }} /> Trending colleges
                            </h6>
                            <Link href="/admin/my-colleges" className="btn btn-sm btn-link">View catalogue</Link>
                        </div>
                        <div className="card-body p-0">
                            {trending.length === 0 ? (
                                <div className="text-muted p-3" style={{ fontSize: 13 }}>No search activity yet.</div>
                            ) : (
                                <div className="table-responsive">
                                    <table className="table table-hover mb-0" style={{ fontSize: 13 }}>
                                        <thead style={{ backgroundColor: '#f9fafb' }}>
                                            <tr>
                                                <th style={{ padding: '10px 16px', width: 50 }}>#</th>
                                                <th style={{ padding: '10px 16px' }}>College</th>
                                                <th style={{ padding: '10px 16px' }}>Country</th>
                                                <th style={{ padding: '10px 16px', textAlign: 'right' }}>Searches</th>
                                                <th style={{ padding: '10px 16px' }}>Last search</th>
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {trending.map((c, i) => (
                                                <tr key={`${c.college_name}-${i}`}>
                                                    <td style={{ padding: '10px 16px', color: '#9ca3af', fontWeight: 700 }}>{i + 1}</td>
                                                    <td style={{ padding: '10px 16px' }}>
                                                        <Link href={`/admin/college/${encodeURIComponent(c.college_name)}`} style={{ fontWeight: 600, color: '#070642' }}>
                                                            {c.college_name}
                                                        </Link>
                                                    </td>
                                                    <td style={{ padding: '10px 16px' }}>{c.country || '—'}</td>
                                                    <td style={{ padding: '10px 16px', textAlign: 'right', fontWeight: 700, color: '#f97316' }}>{c.search_count}</td>
                                                    <td style={{ padding: '10px 16px', color: '#6b7280' }}>{fmt(c.last_searched)}</td>
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                            )}
                        </div>
                    </div>
                </div>
            </div>
        </AdminLayout>
    );
}
