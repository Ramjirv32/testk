'use client';

import { useCallback, useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { formatAdminDateTime } from '@/lib/admin-time';

interface Entry {
    id: string;
    actor_email: string;
    actor_id?: string;
    action: string;
    entity: string;
    entity_id?: string;
    ip?: string;
    meta?: Record<string, unknown>;
    created_at: string;
}

const ACTION_TONE = (action: string) => {
    if (/refund|revoke|delete|cancel|archive/.test(action)) return 'bg-danger';
    if (/create|approve|paid|restore|verify/.test(action)) return 'bg-success';
    if (/update|extend|resend|regenerate/.test(action)) return 'bg-primary';
    return 'bg-secondary';
};

export default function AdminAuditLogPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const [rows, setRows] = useState<Entry[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [search, setSearch] = useState('');
    const [action, setAction] = useState('');
    const [from, setFrom] = useState('');
    const [to, setTo] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);
    const pageSize = 20;

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams();
            if (search.trim()) qs.set('q', search.trim());
            if (action.trim()) qs.set('action', action.trim());
            if (from) qs.set('from', from);
            if (to) qs.set('to', to);
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/audit-logs?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            const data = await res.json();
            setRows(Array.isArray(data?.entries) ? data.entries : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load the audit log.');
        } finally {
            setLoading(false);
        }
    }, [search, action, from, to, page]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 250);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => { setPage(1); }, [search, action, from, to]);

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-clipboard-list me-2" /> Audit log
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            {total} recorded admin actions · who changed what, when and from where
                        </p>
                    </div>
                    <div className="d-flex gap-2 flex-wrap">
                        <input className="form-control form-control-sm" style={{ width: 230 }} placeholder="Search actor, action, id…" value={search} onChange={(e) => setSearch(e.target.value)} />
                        <input className="form-control form-control-sm" style={{ width: 190 }} placeholder="Action (e.g. payments.refund)" value={action} onChange={(e) => setAction(e.target.value)} />
                        <input type="date" className="form-control form-control-sm" style={{ width: 150 }} value={from} onChange={(e) => setFrom(e.target.value)} />
                        <input type="date" className="form-control form-control-sm" style={{ width: 150 }} value={to} onChange={(e) => setTo(e.target.value)} />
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
                                    <th style={{ padding: '12px 14px' }}>When</th>
                                    <th style={{ padding: '12px 14px' }}>Admin</th>
                                    <th style={{ padding: '12px 14px' }}>Action</th>
                                    <th style={{ padding: '12px 14px' }}>Record</th>
                                    <th style={{ padding: '12px 14px' }}>IP</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={5} className="text-center py-4 text-muted">Loading audit entries…</td></tr>
                                ) : rows.length === 0 ? (
                                    <tr><td colSpan={5} className="text-center py-4 text-muted">No admin actions recorded yet.</td></tr>
                                ) : rows.map((row) => (
                                    <tr key={row.id}>
                                        <td style={{ padding: '10px 14px', whiteSpace: 'nowrap' }}>{formatAdminDateTime(row.created_at)}</td>
                                        <td style={{ padding: '10px 14px' }}>
                                            <div style={{ fontWeight: 600 }}>{row.actor_email || '—'}</div>
                                            {row.actor_id && <div className="text-muted" style={{ fontSize: 11 }}>{row.actor_id}</div>}
                                        </td>
                                        <td style={{ padding: '10px 14px' }}>
                                            <span className={`badge ${ACTION_TONE(row.action)}`}>{row.action}</span>
                                        </td>
                                        <td style={{ padding: '10px 14px' }}>
                                            <span className="text-capitalize">{row.entity}</span>
                                            {row.entity_id && <div className="text-muted" style={{ fontSize: 11, wordBreak: 'break-all' }}>{row.entity_id}</div>}
                                        </td>
                                        <td style={{ padding: '10px 14px' }} className="text-muted">{row.ip || '—'}</td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="actions" />
                </div>
            </div>
        </AdminLayout>
    );
}
