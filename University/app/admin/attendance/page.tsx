'use client';

import { useCallback, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

/**
 * Attendance master — the study-mode list (Full Time / Part Time / Online /
 * Hybrid) used by the survey and the student shortlist.
 *
 * The old per-college mapping tabs were removed: mapping thousands of
 * colleges by hand is not maintainable and was empty for every college. The
 * shortlist now derives the mode from the college's own student statistics
 * (full_time_students / part_time_students), so only the master list is
 * edited here.
 */

interface Attendance {
    id: string;
    name: string;
    description?: string;
    status: string;
}

export default function AdminAttendancePage() {
    const { user, token, canAccessAdmin, isLoading: authLoading } = useAuth();
    const router = useRouter();

    const [rows, setRows] = useState<Attendance[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');
    const [typeSearch, setTypeSearch] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const pageSize = 20;

    // Attendance type modal
    const [modalOpen, setModalOpen] = useState(false);
    const [editingId, setEditingId] = useState<string | null>(null);
    const [form, setForm] = useState({ name: '', description: '', status: 'active' });
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState('');

    useEffect(() => {
        if (!authLoading && (!user || !canAccessAdmin())) {
            router.push('/login');
        }
    }, [user, authLoading, canAccessAdmin, router]);

    useEffect(() => {
        if (toast) {
            const timer = setTimeout(() => setToast(''), 3000);
            return () => clearTimeout(timer);
        }
    }, [toast]);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams();
            if (typeSearch.trim()) qs.set('q', typeSearch.trim());
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/attendances?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) {
                setError(safeApiErrorMessage(res.status));
                return;
            }
            const data = await res.json();
            setRows(Array.isArray(data?.attendances) ? data.attendances : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load attendance options. Please check your connection.');
        } finally {
            setLoading(false);
        }
    }, [typeSearch, page]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);

    useEffect(() => {
        setPage(1);
    }, [typeSearch]);

    const openCreate = () => {
        setEditingId(null);
        setForm({ name: '', description: '', status: 'active' });
        setFormError('');
        setModalOpen(true);
    };

    const openEdit = (row: Attendance) => {
        setEditingId(row.id);
        setForm({ name: row.name, description: row.description || '', status: row.status || 'active' });
        setFormError('');
        setModalOpen(true);
    };

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setSaving(true);
        setFormError('');
        try {
            const res = await fetch(
                editingId
                    ? `${API_URL}/api/admin/attendances/${encodeURIComponent(editingId)}`
                    : `${API_URL}/api/admin/attendances`,
                {
                    method: editingId ? 'PUT' : 'POST',
                    credentials: 'include',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(form),
                }
            );
            if (!res.ok) {
                const body = await res.json().catch(() => null);
                setFormError(body?.error || safeApiErrorMessage(res.status));
                return;
            }
            setModalOpen(false);
            setToast(editingId ? 'Attendance option updated.' : 'Attendance option added.');
            await load();
        } catch {
            setFormError('Could not save the attendance option. Please try again.');
        } finally {
            setSaving(false);
        }
    };

    const remove = async (row: Attendance) => {
        if (!confirm(`Delete "${row.name}"?`)) return;
        try {
            const res = await fetch(`${API_URL}/api/admin/attendances/${encodeURIComponent(row.id)}`, {
                method: 'DELETE',
                credentials: 'include',
            });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            setToast('Attendance option deleted.');
            await load();
        } catch {
            setToast('Could not delete the attendance option.');
        }
    };

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-user-clock me-2" />
                            Attendance
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            Study modes offered in the survey and the student shortlist
                        </p>
                    </div>
                    <button type="button" className="btn btn-primary px-4" onClick={openCreate}>
                        <i className="fas fa-plus me-2" /> Add Attendance
                    </button>
                </div>

                {toast && <div className="alert alert-info py-2">{toast}</div>}
                {error && (
                    <div className="alert alert-danger d-flex justify-content-between align-items-center">
                        <span>{error}</span>
                        <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void load()}>Retry</button>
                    </div>
                )}

                <div className="card border-0 shadow-sm">
                    <div className="p-2 border-bottom">
                        <input
                            className="form-control form-control-sm"
                            style={{ maxWidth: 260 }}
                            placeholder="Search attendance type…"
                            value={typeSearch}
                            onChange={(e) => setTypeSearch(e.target.value)}
                        />
                    </div>
                    <div className="table-responsive">
                        <table className="table table-striped table-bordered mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ width: 70 }}>S.No</th>
                                    <th style={{ width: 220 }}>Name</th>
                                    <th>Description</th>
                                    <th style={{ width: 110 }}>Status</th>
                                    <th style={{ width: 110, textAlign: 'center' }}>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={5} className="text-center py-4 text-muted">Loading attendance options…</td></tr>
                                ) : rows.length === 0 ? (
                                    <tr><td colSpan={5} className="text-center py-4 text-muted">No Records Found</td></tr>
                                ) : (
                                    rows.map((row, index) => (
                                        <tr key={row.id}>
                                            <td>{(page - 1) * pageSize + index + 1}</td>
                                            <td>{row.name}</td>
                                            <td className="text-muted">{row.description || '—'}</td>
                                            <td>
                                                <span className={`badge ${row.status === 'inactive' ? 'bg-secondary' : 'bg-success'}`}>
                                                    {row.status === 'inactive' ? 'Inactive' : 'Active'}
                                                </span>
                                            </td>
                                            <td className="text-center">
                                                <button type="button" className="btn btn-sm btn-link p-1" onClick={() => openEdit(row)} title="Edit">
                                                    <i className="fa-solid fa-pen-to-square text-warning" />
                                                </button>
                                                <button type="button" className="btn btn-sm btn-link p-1" onClick={() => void remove(row)} title="Delete">
                                                    <i className="fa-solid fa-trash text-danger" />
                                                </button>
                                            </td>
                                        </tr>
                                    ))
                                )}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="attendance types" />
                </div>
            </div>

            {modalOpen && (
                <div
                    style={{
                        position: 'fixed', inset: 0, zIndex: 2000,
                        backgroundColor: 'rgba(7,6,66,0.45)',
                        display: 'flex', alignItems: 'flex-start', justifyContent: 'center',
                        padding: '60px 16px', overflowY: 'auto',
                    }}
                    onClick={() => setModalOpen(false)}
                >
                    <div
                        className="card border-0 shadow-lg"
                        style={{ width: '100%', maxWidth: 520, borderRadius: 10 }}
                        onClick={(e) => e.stopPropagation()}
                    >
                        <div className="card-header d-flex justify-content-between align-items-center" style={{ backgroundColor: '#070642', color: '#fff' }}>
                            <h5 className="mb-0" style={{ fontSize: 16 }}>
                                {editingId ? 'Edit Attendance' : 'Add Attendance'}
                            </h5>
                            <button type="button" className="btn-close btn-close-white" onClick={() => setModalOpen(false)} aria-label="Close" />
                        </div>
                        <form onSubmit={submit}>
                            <div className="card-body" style={{ height: 'auto', overflow: 'visible' }}>
                                {formError && <div className="alert alert-danger py-2">{formError}</div>}
                                <div className="mb-3">
                                    <label className="form-label">Name <span className="text-danger">*</span></label>
                                    <input className="form-control" required value={form.name}
                                        onChange={(e) => setForm({ ...form, name: e.target.value })} />
                                </div>
                                <div className="mb-3">
                                    <label className="form-label">Description</label>
                                    <textarea className="form-control" rows={3} value={form.description}
                                        onChange={(e) => setForm({ ...form, description: e.target.value })} />
                                </div>
                                <div>
                                    <label className="form-label">Status</label>
                                    <select className="form-select" value={form.status}
                                        onChange={(e) => setForm({ ...form, status: e.target.value })}>
                                        <option value="active">Active</option>
                                        <option value="inactive">Inactive</option>
                                    </select>
                                </div>
                            </div>
                            <div className="card-body border-top d-flex justify-content-end gap-2 pt-3" style={{ height: 'auto', overflow: 'visible' }}>
                                <button type="button" className="btn btn-danger px-4" onClick={() => setModalOpen(false)}>Cancel</button>
                                <button type="submit" className="btn btn-primary px-4" disabled={saving}>
                                    {saving ? 'Saving…' : editingId ? 'Update' : 'Submit'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
