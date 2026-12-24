'use client';

import { useCallback, useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { formatAdminDateTime } from '@/lib/admin-time';

interface Subscriber {
    id: string;
    email: string;
    source?: string;
    created_at: string;
}

export default function AdminNewsletterPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const [rows, setRows] = useState<Subscriber[]>([]);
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
    const pageSize = 20;

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
            if (search.trim()) qs.set('q', search.trim());
            const res = await fetch(`${API_URL}/api/admin/newsletter?${qs.toString()}`, { credentials: 'include' });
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
    }, [search, page]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 250);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => { setPage(1); }, [search]);

    const remove = async (row: Subscriber) => {
        if (!confirm(`Remove ${row.email} from the newsletter list?`)) return;
        try {
            const res = await fetch(`${API_URL}/api/admin/newsletter/${encodeURIComponent(row.id)}`, {
                method: 'DELETE', credentials: 'include',
            });
            if (res.ok) await load();
        } catch { setError('Could not remove the subscriber.'); }
    };

    const exportCSV = () => {
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        const header = ['Email', 'Source', 'Subscribed at'];
        const lines = rows.map((r) => [r.email, r.source, r.created_at].map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `newsletter-page-${page}.csv`;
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
                            <i className="fas fa-envelope-open-text me-2" /> Newsletter
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>{total} subscribers from the public site</p>
                    </div>
                    <div className="d-flex gap-2">
                        <input className="form-control form-control-sm" style={{ width: 240 }} placeholder="Search email…" value={search} onChange={(e) => setSearch(e.target.value)} />
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void load()}>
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
                                    <th style={{ padding: '12px 14px' }}>Email</th>
                                    <th style={{ padding: '12px 14px' }}>Source</th>
                                    <th style={{ padding: '12px 14px' }}>Subscribed</th>
                                    <th style={{ padding: '12px 14px', textAlign: 'center' }}>Actions</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={4} className="text-center py-4 text-muted">Loading subscribers…</td></tr>
                                ) : rows.length === 0 ? (
                                    <tr><td colSpan={4} className="text-center py-4 text-muted">No subscribers yet.</td></tr>
                                ) : rows.map((row) => (
                                    <tr key={row.id}>
                                        <td style={{ padding: '10px 14px', fontWeight: 600 }}>{row.email}</td>
                                        <td style={{ padding: '10px 14px' }}>{row.source || '—'}</td>
                                        <td style={{ padding: '10px 14px' }}>{formatAdminDateTime(row.created_at)}</td>
                                        <td style={{ padding: '10px 14px', textAlign: 'center' }}>
                                            <button type="button" className="btn btn-sm btn-link text-danger p-1" onClick={() => void remove(row)}>Remove</button>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="subscribers" />
                </div>
            </div>
        </AdminLayout>
    );
}
