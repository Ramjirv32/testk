'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { API_URL } from '@/lib/config';
import { formatAdminDateTime } from '@/lib/admin-time';
import Pagination from '@/components/admin/AdminPagination';

interface Enquiry {
    id: string;
    name?: string;
    email?: string;
    phone_number?: string;
    subject?: string;
    message: string;
    enquire_about?: string;
    status: string;
    admin_reply?: string;
    replied_at?: string;
    replied_by?: string;
    created_at: string;
}

const PAGE_SIZE = 20;

const STATUS_OPTIONS = [
    { value: '', label: 'All statuses' },
    { value: 'new', label: 'New' },
    { value: 'read', label: 'Read' },
    { value: 'replied', label: 'Replied' },
    { value: 'closed', label: 'Closed' },
];

export default function StudentEnquiriesPage() {
    const [rows, setRows] = useState<Enquiry[]>([]);
    const [total, setTotal] = useState(0);
    const [pages, setPages] = useState(1);
    const [page, setPage] = useState(1);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [viewing, setViewing] = useState<Enquiry | null>(null);

    const [filters, setFilters] = useState({ q: '', status: '', from: '', to: '' });
    const [query, setQuery] = useState('');

    useEffect(() => {
        const t = setTimeout(() => setQuery(filters.q.trim()), 300);
        return () => clearTimeout(t);
    }, [filters.q]);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        const params = new URLSearchParams({ page: String(page), page_size: String(PAGE_SIZE) });
        if (query) params.set('q', query);
        if (filters.status) params.set('status', filters.status);
        if (filters.from) params.set('from', filters.from);
        if (filters.to) params.set('to', filters.to);

        try {
            const res = await fetch(`${API_URL}/api/enquiries?${params.toString()}`, { credentials: 'include' });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                setError(body?.error || 'Could not load your enquiries.');
                return;
            }
            setRows(Array.isArray(body?.enquiries) ? body.enquiries : []);
            setTotal(Number(body?.total) || 0);
            setPages(Math.max(1, Number(body?.pages) || 1));
        } catch {
            setError('Could not load your enquiries.');
        } finally {
            setLoading(false);
        }
    }, [page, query, filters.status, filters.from, filters.to]);

    useEffect(() => {
        void load();
    }, [load]);

    const setFilter = (key: keyof typeof filters, value: string) => {
        setFilters((prev) => ({ ...prev, [key]: value }));
        setPage(1);
    };

    const resetFilters = () => {
        setFilters({ q: '', status: '', from: '', to: '' });
        setQuery('');
        setPage(1);
    };

    const filtersActive = Boolean(filters.q || filters.status || filters.from || filters.to);

    const badge = (status: string) => {
        const s = (status || 'new').toLowerCase();
        const map: Record<string, string> = { new: 'info', read: 'secondary', replied: 'success', closed: 'dark' };
        return <span className={`badge bg-${map[s] || 'info'} text-capitalize`}>{s}</span>;
    };

    return (
        <div className="container-fluid py-4">
            <div className="d-flex justify-content-between align-items-center mb-4 flex-wrap gap-2">
                <div>
                    <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700 }}>My Enquiries</h3>
                    <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                        Messages you sent us and the team&apos;s replies
                    </p>
                </div>
                <Link href="/student/get-in-touch" className="btn btn-primary btn-sm">
                    <i className="fas fa-plus me-2" /> New enquiry
                </Link>
            </div>

            <div className="card mb-3" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                <div className="card-body p-3">
                    <div className="row g-2 align-items-end">
                        <div className="col-12 col-lg-5">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>Search</label>
                            <input
                                type="search"
                                className="form-control form-control-sm"
                                placeholder="Subject, message, university…"
                                value={filters.q}
                                onChange={(e) => setFilter('q', e.target.value)}
                            />
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>Status</label>
                            <select
                                className="form-select form-select-sm"
                                value={filters.status}
                                onChange={(e) => setFilter('status', e.target.value)}
                            >
                                {STATUS_OPTIONS.map((o) => (
                                    <option key={o.value} value={o.value}>{o.label}</option>
                                ))}
                            </select>
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>From</label>
                            <input
                                type="date"
                                className="form-control form-control-sm"
                                value={filters.from}
                                onChange={(e) => setFilter('from', e.target.value)}
                            />
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>To</label>
                            <input
                                type="date"
                                className="form-control form-control-sm"
                                value={filters.to}
                                onChange={(e) => setFilter('to', e.target.value)}
                            />
                        </div>
                        <div className="col-6 col-lg-1 d-flex justify-content-end">
                            <button
                                type="button"
                                className="btn btn-outline-secondary btn-sm"
                                onClick={resetFilters}
                                disabled={!filtersActive}
                            >
                                Clear
                            </button>
                        </div>
                    </div>
                    {filtersActive && (
                        <small className="text-muted d-block mt-2">
                            {total} matching enquir{total === 1 ? 'y' : 'ies'}
                        </small>
                    )}
                </div>
            </div>

            {error && <div className="alert alert-danger">{error}</div>}

            <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                <div className="table-responsive">
                    <table className="table table-bordered table-striped mb-0 align-middle" style={{ fontSize: 13 }}>
                        <thead style={{ backgroundColor: '#dd6236', color: '#fff' }}>
                            <tr>
                                <th style={{ width: 70 }}>S.No</th>
                                <th>Subject</th>
                                <th>Name</th>
                                <th>Email</th>
                                <th>Phone</th>
                                <th style={{ whiteSpace: 'nowrap' }}>Sent on</th>
                                <th>Status</th>
                                <th style={{ width: 80 }}>Message</th>
                            </tr>
                        </thead>
                        <tbody>
                            {loading ? (
                                <tr><td colSpan={8} className="text-center py-4 text-muted">Loading…</td></tr>
                            ) : rows.length === 0 ? (
                                <tr>
                                    <td colSpan={8} className="text-center py-4 text-muted">
                                        {filtersActive ? 'No enquiries match these filters.' : 'You have not sent any enquiries yet.'}
                                    </td>
                                </tr>
                            ) : (
                                rows.map((row, index) => (
                                    <tr key={row.id}>
                                        <td>{(page - 1) * PAGE_SIZE + index + 1}</td>
                                        <td>{row.subject || row.enquire_about || 'Enquiry'}</td>
                                        <td>{row.name || '—'}</td>
                                        <td>{row.email || '—'}</td>
                                        <td>{row.phone_number || '—'}</td>
                                        <td className="text-nowrap">{formatAdminDateTime(row.created_at)}</td>
                                        <td>{badge(row.status)}</td>
                                        <td className="text-center">
                                            <button
                                                type="button"
                                                className="btn btn-sm btn-link p-1"
                                                aria-label="Show message"
                                                title="Show message"
                                                onClick={() => setViewing(row)}
                                            >
                                                <i className="fa-solid fa-eye" />
                                            </button>
                                        </td>
                                    </tr>
                                ))
                            )}
                        </tbody>
                    </table>
                </div>
            </div>

            <Pagination page={page} totalPages={pages} total={total} onChange={setPage} itemLabel="enquiries" />

            {viewing && (
                <div
                    style={{
                        position: 'fixed', inset: 0, zIndex: 1080,
                        backgroundColor: 'rgba(7,6,66,0.45)',
                        display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16,
                    }}
                    onClick={() => setViewing(null)}
                >
                    <div
                        className="card border-0 shadow-lg"
                        style={{ width: '100%', maxWidth: 640, borderRadius: 10, maxHeight: '85vh', display: 'flex', flexDirection: 'column' }}
                        onClick={(e) => e.stopPropagation()}
                    >
                        <div className="card-header d-flex justify-content-between align-items-center" style={{ backgroundColor: '#070642', color: '#fff' }}>
                            <div>
                                <div style={{ fontSize: 15, fontWeight: 600 }}>
                                    {viewing.subject || viewing.enquire_about || 'Enquiry'}
                                </div>
                                <div style={{ fontSize: 12, opacity: 0.85 }}>
                                    {viewing.name ? `${viewing.name} · ` : ''}
                                    {formatAdminDateTime(viewing.created_at)}
                                </div>
                            </div>
                            <button type="button" className="btn-close btn-close-white" aria-label="Close" onClick={() => setViewing(null)} />
                        </div>
                        <div className="card-body" style={{ overflowY: 'auto' }}>
                            <div className="p-3 rounded" style={{ background: '#f8fafc', whiteSpace: 'pre-wrap' }}>
                                {viewing.message}
                            </div>
                            {viewing.admin_reply && (
                                <div className="mt-3 p-3 rounded" style={{ background: '#ecfdf5', borderLeft: '4px solid #10b981' }}>
                                    <div className="fw-semibold mb-1" style={{ fontSize: 13 }}>
                                        Reply from TRU {viewing.replied_at ? `· ${formatAdminDateTime(viewing.replied_at)}` : ''}
                                    </div>
                                    <div style={{ whiteSpace: 'pre-wrap' }}>{viewing.admin_reply}</div>
                                </div>
                            )}
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
