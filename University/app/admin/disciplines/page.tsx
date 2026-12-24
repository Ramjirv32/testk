'use client';

import { useCallback, useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface Discipline { id: string; name: string; keywords?: string[]; status: number; }

export default function AdminDisciplinesPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const [rows, setRows] = useState<Discipline[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');
    const [modal, setModal] = useState(false);
    const [editing, setEditing] = useState<string | null>(null);
    const [form, setForm] = useState({ name: '', keywords: '', status: 1 });
    const [saving, setSaving] = useState(false);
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
            const qs = new URLSearchParams();
            if (search.trim()) qs.set('q', search.trim());
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/disciplines?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            const data = await res.json();
            setRows(Array.isArray(data?.disciplines) ? data.disciplines : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch { setError('Could not load disciplines.'); }
        finally { setLoading(false); }
    }, [search, page]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);
    useEffect(() => { setPage(1); }, [search]);
    useEffect(() => { if (!toast) return; const t = setTimeout(() => setToast(''), 3000); return () => clearTimeout(t); }, [toast]);

    const open = (row?: Discipline) => {
        setEditing(row?.id || null);
        setForm({ name: row?.name || '', keywords: (row?.keywords || []).join(', '), status: row?.status ?? 1 });
        setModal(true);
    };

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setSaving(true);
        try {
            const payload = {
                name: form.name,
                keywords: form.keywords.split(',').map((k) => k.trim()).filter(Boolean),
                status: Number(form.status),
            };
            const res = await fetch(editing ? `${API_URL}/api/admin/disciplines/${editing}` : `${API_URL}/api/admin/disciplines`, {
                method: editing ? 'PUT' : 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(payload),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setToast(body?.error || safeApiErrorMessage(res.status)); return; }
            setModal(false);
            setToast(editing ? 'Discipline updated.' : 'Discipline created.');
            await load();
        } catch { setToast('Could not save the discipline.'); }
        finally { setSaving(false); }
    };

    const remove = async (row: Discipline) => {
        if (!confirm(`Delete “${row.name}”? Surveys will no longer offer it.`)) return;
        try {
            const res = await fetch(`${API_URL}/api/admin/disciplines/${row.id}`, { method: 'DELETE', credentials: 'include' });
            const body = await res.json().catch(() => null);
            setToast(res.ok ? 'Discipline deleted.' : (body?.error || safeApiErrorMessage(res.status)));
            if (res.ok) await load();
        } catch {
            setToast('Could not reach the service. Please check your connection and try again.');
        }
    };

    const toggleStatus = async (row: Discipline) => {
        try {
            const res = await fetch(`${API_URL}/api/admin/disciplines/${row.id}`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ name: row.name, keywords: row.keywords || [], status: row.status === 0 ? 1 : 0 }),
            });
            const body = await res.json().catch(() => null);
            setToast(res.ok ? 'Status updated.' : (body?.error || safeApiErrorMessage(res.status)));
            if (res.ok) await load();
        } catch {
            setToast('Could not update the discipline.');
        }
    };

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-graduation-cap me-2" /> Disciplines
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            Course options used by Find Your Fit and the shortlist matcher
                        </p>
                    </div>
                    <button className="btn btn-primary px-4" onClick={() => open()}><i className="fas fa-plus me-2" /> Add Discipline</button>
                </div>

                {toast && <div className="alert alert-info py-2">{toast}</div>}
                {error && <div className="alert alert-danger">{error}</div>}

                <div className="card border-0 shadow-sm">
                    <div className="p-2 border-bottom">
                        <input
                            className="form-control form-control-sm"
                            style={{ maxWidth: 260 }}
                            placeholder="Search discipline…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                    </div>
                    <div className="table-responsive">
                        <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ padding: '12px 14px', width: 60 }}>S.No</th>
                                    <th style={{ padding: '12px 14px' }}>Name</th>
                                    <th style={{ padding: '12px 14px' }}>Keywords</th>
                                    <th style={{ padding: '12px 14px', width: 100 }}>Status</th>
                                    <th style={{ padding: '12px 14px', width: 110, textAlign: 'center' }}>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? <tr><td colSpan={5} className="text-center py-4 text-muted">Loading…</td></tr>
                                    : rows.length === 0 ? <tr><td colSpan={5} className="text-center py-4 text-muted">No disciplines.</td></tr>
                                    : rows.map((row, index) => (
                                        <tr key={row.id}>
                                            <td style={{ padding: '10px 14px' }}>{(page - 1) * pageSize + index + 1}</td>
                                            <td style={{ padding: '10px 14px', fontWeight: 600 }}>{row.name}</td>
                                            <td style={{ padding: '10px 14px' }} className="text-muted">{(row.keywords || []).join(', ') || '—'}</td>
                                            <td style={{ padding: '10px 14px' }}><span className={`badge ${row.status === 0 ? 'bg-secondary' : 'bg-success'}`}>{row.status === 0 ? 'Inactive' : 'Active'}</span></td>
                                            <td style={{ padding: '10px 14px', textAlign: 'center', whiteSpace: 'nowrap' }}>
                                                <button className="btn btn-sm btn-link p-1" onClick={() => open(row)}>Edit</button>
                                                <button className="btn btn-sm btn-link p-1" onClick={() => void toggleStatus(row)}>
                                                    {row.status === 0 ? 'Activate' : 'Deactivate'}
                                                </button>
                                                <button className="btn btn-sm btn-link p-1 text-danger" onClick={() => void remove(row)}>Delete</button>
                                            </td>
                                        </tr>
                                    ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="disciplines" />
                </div>
            </div>

            {modal && (
                <div style={{ position: 'fixed', inset: 0, zIndex: 2000, backgroundColor: 'rgba(7,6,66,0.45)', display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16 }} onClick={() => (saving ? null : setModal(false))}>
                    <div className="card border-0 shadow-lg" style={{ width: '100%', maxWidth: 520, borderRadius: 10 }} onClick={(e) => e.stopPropagation()}>
                        <div className="card-header d-flex justify-content-between align-items-center" style={{ backgroundColor: '#070642', color: '#fff' }}>
                            <h5 className="mb-0" style={{ fontSize: 16 }}>{editing ? 'Edit Discipline' : 'Add Discipline'}</h5>
                            <button className="btn-close btn-close-white" onClick={() => setModal(false)} />
                        </div>
                        <form onSubmit={submit}>
                            <div className="card-body" style={{ height: 'auto', overflow: 'visible' }}>
                                <div className="mb-3"><label className="form-label">Name</label><input className="form-control" required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></div>
                                <div className="mb-3"><label className="form-label">Keywords (comma separated)</label><input className="form-control" value={form.keywords} onChange={(e) => setForm({ ...form, keywords: e.target.value })} placeholder="mba, business, management" /></div>
                                <div><label className="form-label">Status</label><select className="form-select" value={form.status} onChange={(e) => setForm({ ...form, status: Number(e.target.value) })}><option value={1}>Active</option><option value={0}>Inactive</option></select></div>
                            </div>
                            <div className="card-body border-top d-flex justify-content-end gap-2 pt-3">
                                <button type="button" className="btn btn-danger px-4" onClick={() => setModal(false)}>Cancel</button>
                                <button type="submit" className="btn btn-primary px-4" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
