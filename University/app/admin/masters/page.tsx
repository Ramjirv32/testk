'use client';

import { useCallback, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

/**
 * Reference-data masters that the Laravel admin managed under "Masters".
 * Currencies/values/ranges have their own page; these are the remaining
 * resources exposed by /api/admin/masters/{resource}.
 */

type ExtraField = { key: string; label: string; type?: 'text' | 'number'; options?: { value: string; label: string }[] };

interface ResourceConfig {
    key: string;
    label: string;
    nameKey: string;
    nameLabel: string;
    extra?: ExtraField[];
    activeField: 'status' | 'is_active';
    hasImport?: boolean;
}

const RESOURCES: ResourceConfig[] = [
    { key: 'formats', label: 'Formats', nameKey: 'name', nameLabel: 'Format', activeField: 'status' },
    { key: 'degree-types', label: 'Degree Types', nameKey: 'name', nameLabel: 'Degree type', activeField: 'status' },
    { key: 'special-programmes', label: 'Special Programmes', nameKey: 'name', nameLabel: 'Programme', activeField: 'status' },
    { key: 'competitive-websites', label: 'Competitive Websites', nameKey: 'name', nameLabel: 'Website', activeField: 'status' },
    { key: 'degrees', label: 'Degrees', nameKey: 'name', nameLabel: 'Degree', activeField: 'status' },
    { key: 'university-names', label: 'University Names', nameKey: 'name', nameLabel: 'University', activeField: 'is_active', hasImport: true },
    { key: 'countries', label: 'Countries', nameKey: 'name', nameLabel: 'Country', activeField: 'is_active' },
    { key: 'plan-feature-limits', label: 'Plan Feature Limits', nameKey: 'feature_name', nameLabel: 'Feature', activeField: 'status',
        extra: [{ key: 'subscription_id', label: 'Plan', type: 'text' }, { key: 'limit', label: 'Limit', type: 'number' }] },
];

type Row = Record<string, unknown> & { id?: string; _id?: string };

export default function AdminMastersPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const router = useRouter();
    const [tab, setTab] = useState<ResourceConfig>(RESOURCES[0]);
    const [rows, setRows] = useState<Row[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');
    const [search, setSearch] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const [modal, setModal] = useState(false);
    const [editing, setEditing] = useState<Row | null>(null);
    const [form, setForm] = useState<Record<string, string>>({});
    const [saving, setSaving] = useState(false);
    const [plans, setPlans] = useState<{ id: string; name: string }[]>([]);
    const pageSize = 20;

    useEffect(() => {
        if (!isLoading && (!user || !canAccessAdmin())) router.push('/login');
    }, [user, isLoading, canAccessAdmin, router]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        (async () => {
            try {
                const r = await fetch(`${API_URL}/api/admin/subscriptions`, { credentials: 'include' });
                const body = await r.json().catch(() => null);
                if (r.ok && Array.isArray(body?.plans)) {
                    setPlans(body.plans.map((pl: { id: string; plan_name: string }) => ({ id: pl.id, name: pl.plan_name })));
                }
            } catch { /* the Plan column falls back to the raw id */ }
        })();
    }, [token, canAccessAdmin]);

    const planName = (id: string) => plans.find((p) => p.id === id)?.name || id || '—';

    useEffect(() => {
        if (!toast) return;
        const t = setTimeout(() => setToast(''), 3000);
        return () => clearTimeout(t);
    }, [toast]);

    const load = useCallback(async (res: ResourceConfig) => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
            if (search.trim()) qs.set('q', search.trim());
            const r = await fetch(`${API_URL}/api/admin/masters/${res.key}?${qs.toString()}`, { credentials: 'include' });
            const body = await r.json().catch(() => null);
            if (!r.ok) { setError(body?.error || safeApiErrorMessage(r.status)); return; }
            setRows(Array.isArray(body?.data) ? body.data : []);
            setTotal(Number(body?.total) || 0);
            setTotalPages(Math.max(1, Number(body?.totalPages) || 1));
        } catch {
            setError('Could not load records.');
        } finally {
            setLoading(false);
        }
    }, [page, search]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(tab), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, tab, load]);

    useEffect(() => { setPage(1); }, [tab, search]);

    const openCreate = () => {
        setEditing(null);
        setForm({});
        setModal(true);
    };

    const openEdit = (row: Row) => {
        setEditing(row);
        const next: Record<string, string> = {};
        for (const f of tab.extra || []) next[f.key] = String(row[f.key] ?? '');
        setForm(next);
        setModal(true);
    };

    const save = async (e: React.FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        const fd = new FormData(e.currentTarget);
        const body: Record<string, unknown> = {
            [tab.nameKey]: String(fd.get('name') || ''),
            description: String(fd.get('description') || ''),
        };
        if (tab.activeField === 'status') body.status = Number(fd.get('status') || 1);
        else body.is_active = fd.get('is_active') === 'on';
        for (const f of tab.extra || []) {
            const v = String(fd.get(f.key) || '');
            if (v !== '') body[f.key] = f.type === 'number' ? Number(v) : v;
        }
        setSaving(true);
        try {
            const url = `${API_URL}/api/admin/masters/${tab.key}${editing ? `/${encodeURIComponent(String(editing.id || editing._id))}` : ''}`;
            const r = await fetch(url, {
                method: editing ? 'PUT' : 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });
            const payload = await r.json().catch(() => null);
            if (!r.ok) { setToast(payload?.error || safeApiErrorMessage(r.status)); return; }
            setModal(false);
            setToast(editing ? 'Record updated.' : 'Record created.');
            await load(tab);
        } catch {
            setToast('Could not save the record.');
        } finally {
            setSaving(false);
        }
    };

    const remove = async (row: Row) => {
        const name = String(row[tab.nameKey] || '');
        if (!confirm(`Delete “${name}”?`)) return;
        try {
            const r = await fetch(`${API_URL}/api/admin/masters/${tab.key}/${encodeURIComponent(String(row.id || row._id))}`, {
                method: 'DELETE', credentials: 'include',
            });
            const body = await r.json().catch(() => null);
            setToast(r.ok ? 'Record deleted.' : (body?.error || safeApiErrorMessage(r.status)));
            if (r.ok) await load(tab);
        } catch {
            setToast('Could not delete the record.');
        }
    };

    const toggleActive = async (row: Row) => {
        const body: Record<string, unknown> = { [tab.nameKey]: String(row[tab.nameKey] || '') };
        if (tab.activeField === 'status') body.status = Number(row.status) === 1 ? 0 : 1;
        else body.is_active = !row.is_active;
        try {
            const r = await fetch(`${API_URL}/api/admin/masters/${tab.key}/${encodeURIComponent(String(row.id || row._id))}`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });
            if (!r.ok) { setToast(safeApiErrorMessage(r.status)); return; }
            setToast('Status updated.');
            await load(tab);
        } catch {
            setToast('Could not update the record.');
        }
    };

    const importFile = async (file: File) => {
        const fd = new FormData();
        fd.append('file', file);
        setSaving(true);
        try {
            const r = await fetch(`${API_URL}/api/admin/masters/university-names/import`, {
                method: 'POST', credentials: 'include', body: fd,
            });
            const body = await r.json().catch(() => null);
            if (!r.ok) { setToast(body?.error || safeApiErrorMessage(r.status)); return; }
            setToast(body?.message || 'Import finished.');
            await load(tab);
        } catch {
            setToast('Could not import the file.');
        } finally {
            setSaving(false);
        }
    };

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    const isActive = (row: Row) => tab.activeField === 'status' ? Number(row.status) !== 0 : row.is_active !== false;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-list-check me-2" /> Masters
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            Reference data used across the college and survey forms
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <input className="form-control form-control-sm" style={{ width: 220 }} placeholder="Search…" value={search} onChange={(e) => setSearch(e.target.value)} />
                        {tab.hasImport && (
                            <label className="btn btn-sm btn-outline-secondary mb-0">
                                <i className="fas fa-upload me-2" /> Import CSV
                                <input
                                    type="file"
                                    accept=".csv,text/csv"
                                    hidden
                                    onChange={(e) => { const f = e.target.files?.[0]; if (f) void importFile(f); e.currentTarget.value = ''; }}
                                />
                            </label>
                        )}
                        <button type="button" className="btn btn-sm btn-outline-secondary" disabled={loading || rows.length === 0} onClick={() => window.open(`${API_URL}/api/admin/masters/${tab.key}/export`, '_blank')}>
                            <i className="fas fa-download me-2" /> Export
                        </button>
                        <button type="button" className="btn btn-sm btn-primary" onClick={openCreate}>
                            <i className="fas fa-plus me-2" /> Add {tab.nameLabel}
                        </button>
                    </div>
                </div>

                <ul className="nav nav-tabs mb-3 flex-wrap">
                    {RESOURCES.map((r) => (
                        <li className="nav-item" key={r.key}>
                            <button type="button" className={`nav-link${tab.key === r.key ? ' active' : ''}`} onClick={() => setTab(r)}>{r.label}</button>
                        </li>
                    ))}
                </ul>

                {toast && <div className="alert alert-info py-2">{toast}</div>}
                {error && <div className="alert alert-danger">{error}</div>}

                <div className="card border-0 shadow-sm">
                    <div className="table-responsive">
                        <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ padding: '12px 14px', width: 70 }}>S.No</th>
                                    <th style={{ padding: '12px 14px' }}>{tab.nameLabel}</th>
                                    <th style={{ padding: '12px 14px' }}>Description</th>
                                    {(tab.extra || []).map((f) => <th key={f.key} style={{ padding: '12px 14px' }}>{f.label}</th>)}
                                    <th style={{ padding: '12px 14px' }}>Status</th>
                                    <th style={{ padding: '12px 14px', textAlign: 'center' }}>Actions</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={6 + (tab.extra?.length || 0)} className="text-center py-4 text-muted">Loading…</td></tr>
                                ) : rows.length === 0 ? (
                                    <tr><td colSpan={6 + (tab.extra?.length || 0)} className="text-center py-4 text-muted">No records yet.</td></tr>
                                ) : rows.map((row, i) => (
                                    <tr key={String(row.id || row._id)}>
                                        <td style={{ padding: '10px 14px' }}>{(page - 1) * pageSize + i + 1}</td>
                                        <td style={{ padding: '10px 14px', fontWeight: 600 }}>{String(row[tab.nameKey] || '—')}</td>
                                        <td style={{ padding: '10px 14px' }} className="text-muted">{String(row.description || '—')}</td>
                                        {(tab.extra || []).map((f) => (
                                            <td key={f.key} style={{ padding: '10px 14px' }}>
                                                {f.key === 'subscription_id' ? planName(String(row[f.key] ?? '')) : String(row[f.key] ?? '—')}
                                            </td>
                                        ))}
                                        <td style={{ padding: '10px 14px' }}>
                                            <span className={`badge ${isActive(row) ? 'bg-success' : 'bg-secondary'}`}>{isActive(row) ? 'Active' : 'Inactive'}</span>
                                        </td>
                                        <td style={{ padding: '10px 14px', textAlign: 'center', whiteSpace: 'nowrap' }}>
                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => openEdit(row)}>Edit</button>
                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => void toggleActive(row)}>{isActive(row) ? 'Deactivate' : 'Activate'}</button>
                                            <button type="button" className="btn btn-sm btn-link text-danger p-1" onClick={() => void remove(row)}>Delete</button>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="records" />
                </div>
            </div>

            {modal && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog">
                        <form className="modal-content" onSubmit={save}>
                            <div className="modal-header">
                                <h5 className="modal-title">{editing ? 'Edit' : 'Add'} {tab.nameLabel}</h5>
                                <button type="button" className="btn-close" onClick={() => setModal(false)} />
                            </div>
                            <div className="modal-body">
                                <div className="mb-3">
                                    <label className="form-label">{tab.nameLabel}</label>
                                    <input className="form-control" name="name" required defaultValue={String(editing?.[tab.nameKey] || '')} />
                                </div>
                                <div className="mb-3">
                                    <label className="form-label">Description</label>
                                    <input className="form-control" name="description" defaultValue={String(editing?.description || '')} />
                                </div>
                                {(tab.extra || []).map((f) => (
                                    <div className="mb-3" key={f.key}>
                                        <label className="form-label">{f.label}</label>
                                        {f.key === 'subscription_id' ? (
                                            <select className="form-select" name={f.key} defaultValue={form[f.key] || ''} required>
                                                <option value="">Select a plan…</option>
                                                {plans.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
                                                {form[f.key] && !plans.some((p) => p.id === form[f.key]) && (
                                                    <option value={form[f.key]}>{form[f.key]} (not found)</option>
                                                )}
                                            </select>
                                        ) : (
                                            <input className="form-control" name={f.key} type={f.type || 'text'} defaultValue={form[f.key] || ''} />
                                        )}
                                    </div>
                                ))}
                                {tab.activeField === 'status' ? (
                                    <div className="mb-2">
                                        <label className="form-label">Status</label>
                                        <select className="form-select" name="status" defaultValue={String(editing?.status ?? 1)}>
                                            <option value="1">Active</option>
                                            <option value="0">Inactive</option>
                                        </select>
                                    </div>
                                ) : (
                                    <div className="form-check">
                                        <input className="form-check-input" type="checkbox" name="is_active" id="master-active" defaultChecked={editing ? editing.is_active !== false : true} />
                                        <label className="form-check-label" htmlFor="master-active">Active</label>
                                    </div>
                                )}
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setModal(false)}>Cancel</button>
                                <button type="submit" className="btn btn-primary" disabled={saving}>{saving ? 'Saving…' : 'Save'}</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
