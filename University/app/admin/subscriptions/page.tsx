'use client';

import { useCallback, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

/**
 * Subscription plans — port of the Laravel admin screen
 * (resources/views/admin/subscription_details/*). Same columns: S.No, Name,
 * Amount, Status toggle, Action.
 */

interface Plan {
    id: string;
    plan_name: string;
    plan_amount: number;
    plan_details: string;
    features?: string[];
    plan_status: string;
    plan_duration: number;
    duration_type: string;
    discount_percent: number;
    find_your_fit_limit: number;
    search_university_limit: number;
    subscriber_count?: number;
}

interface PlanForm {
    plan_name: string;
    plan_amount: string;
    plan_details: string;
    features: string;
    plan_duration: string;
    duration_type: string;
    discount_percent: string;
    find_your_fit_limit: string;
    search_university_limit: string;
    plan_status: string;
}

const emptyForm: PlanForm = {
    plan_name: '',
    plan_amount: '',
    plan_details: '',
    features: '',
    plan_duration: '12',
    duration_type: 'months',
    discount_percent: '0',
    find_your_fit_limit: '3',
    search_university_limit: '10',
    plan_status: 'active',
};

export default function AdminSubscriptionsPage() {
    const { user, token, canAccessAdmin, isLoading: authLoading } = useAuth();
    const router = useRouter();

    const [plans, setPlans] = useState<Plan[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');
    const [modalOpen, setModalOpen] = useState(false);
    const [editingId, setEditingId] = useState<string | null>(null);
    const [form, setForm] = useState<PlanForm>(emptyForm);
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState('');
    const [search, setSearch] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting the last plan of the last page must not leave "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const pageSize = 20;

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
            if (search.trim()) qs.set('q', search.trim());
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/subscriptions?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) {
                setError(safeApiErrorMessage(res.status));
                return;
            }
            const data = await res.json();
            setPlans(Array.isArray(data?.plans) ? data.plans : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load subscription plans. Please check your connection.');
        } finally {
            setLoading(false);
        }
    }, [search, page]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        const t = setTimeout(() => void load(), 300);
        return () => clearTimeout(t);
    }, [token, canAccessAdmin, load]);
    useEffect(() => { setPage(1); }, [search]);

    const openCreate = () => {
        setEditingId(null);
        setForm(emptyForm);
        setFormError('');
        setModalOpen(true);
    };

    const openEdit = (plan: Plan) => {
        setEditingId(plan.id);
        setForm({
            plan_name: plan.plan_name || '',
            plan_amount: String(plan.plan_amount ?? ''),
            plan_details: plan.plan_details || '',
            features: (plan.features || []).join('\n'),
            plan_duration: String(plan.plan_duration ?? ''),
            duration_type: plan.duration_type || 'months',
            discount_percent: String(plan.discount_percent ?? 0),
            find_your_fit_limit: String(plan.find_your_fit_limit ?? ''),
            search_university_limit: String(plan.search_university_limit ?? ''),
            plan_status: plan.plan_status || 'active',
        });
        setFormError('');
        setModalOpen(true);
    };

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setSaving(true);
        setFormError('');
        const plan_amount = Number(form.plan_amount || 0);
        const plan_duration = Number(form.plan_duration || 0);
        const discount_percent = Number(form.discount_percent || 0);
        const find_your_fit_limit = Number(form.find_your_fit_limit || 0);
        const search_university_limit = Number(form.search_university_limit || 0);
        // HTML required can't validate numeric ranges — reject nonsense before
        // it reaches the backend instead of storing a broken plan.
        if (!Number.isFinite(plan_amount) || plan_amount < 0) {
            setFormError('Plan amount must be zero or more.');
            setSaving(false);
            return;
        }
        if (!Number.isFinite(plan_duration) || plan_duration <= 0) {
            setFormError('Plan duration must be greater than zero.');
            setSaving(false);
            return;
        }
        if (!Number.isFinite(discount_percent) || discount_percent < 0 || discount_percent > 100) {
            setFormError('Discount must be between 0 and 100.');
            setSaving(false);
            return;
        }
        const payload = {
            plan_name: form.plan_name,
            plan_amount,
            plan_details: form.plan_details,
            features: form.features.split('\n').map((f) => f.trim()).filter(Boolean),
            plan_duration,
            duration_type: form.duration_type,
            discount_percent,
            find_your_fit_limit,
            search_university_limit,
            plan_status: form.plan_status,
        };
        try {
            const res = await fetch(
                editingId
                    ? `${API_URL}/api/admin/subscriptions/${encodeURIComponent(editingId)}`
                    : `${API_URL}/api/admin/subscriptions`,
                {
                    method: editingId ? 'PUT' : 'POST',
                    credentials: 'include',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(payload),
                }
            );
            if (!res.ok) {
                const body = await res.json().catch(() => null);
                setFormError(body?.error || safeApiErrorMessage(res.status));
                return;
            }
            setModalOpen(false);
            setToast(editingId ? 'Plan updated.' : 'Plan created.');
            await load();
        } catch {
            setFormError('Could not save the plan. Please try again.');
        } finally {
            setSaving(false);
        }
    };

    const toggleStatus = async (plan: Plan) => {
        const next = plan.plan_status === 'inactive' ? 'active' : 'inactive';
        try {
            const res = await fetch(`${API_URL}/api/admin/subscriptions/${encodeURIComponent(plan.id)}/status`, {
                method: 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ status: next }),
            });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            setPlans((rows) => rows.map((r) => (r.id === plan.id ? { ...r, plan_status: next } : r)));
        } catch {
            setToast('Could not update the plan status.');
        }
    };

    const remove = async (plan: Plan) => {
        if (!confirm(`Delete the "${plan.plan_name}" plan? Plans with active subscribers cannot be deleted — deactivate the plan instead.`)) return;
        try {
            const res = await fetch(`${API_URL}/api/admin/subscriptions/${encodeURIComponent(plan.id)}`, {
                method: 'DELETE',
                credentials: 'include',
            });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            setToast('Plan deleted.');
            await load();
        } catch {
            setToast('Could not delete the plan.');
        }
    };

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-file-invoice-dollar me-2" />
                            Subscription Details
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            Plans shown to students in Plans &amp; Billing
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <input
                            className="form-control"
                            style={{ width: 220 }}
                            placeholder="Search plan…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                        <button type="button" className="btn btn-primary px-4" onClick={openCreate}>
                            <i className="fas fa-plus me-2" /> Add Subscription Details
                        </button>
                    </div>
                </div>

                {toast && <div className="alert alert-info py-2">{toast}</div>}
                {error && (
                    <div className="alert alert-danger d-flex justify-content-between align-items-center">
                        <span>{error}</span>
                        <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void load()}>Retry</button>
                    </div>
                )}

                <div className="card border-0 shadow-sm">
                    <div className="table-responsive">
                        <table className="table table-striped table-bordered mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f9fafb' }}>
                                <tr>
                                    <th style={{ width: 70 }}>S.No</th>
                                    <th>Name</th>
                                    <th style={{ width: 140 }}>Amount</th>
                                    <th style={{ width: 140 }}>Discount</th>
                                    <th style={{ width: 160 }}>Duration</th>
                                    <th style={{ width: 110 }}>Subscribers</th>
                                    <th style={{ width: 120 }}>Status</th>
                                    <th style={{ width: 130, textAlign: 'center' }}>Action</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={8} className="text-center py-4 text-muted">Loading plans…</td></tr>
                                ) : plans.length === 0 ? (
                                    <tr><td colSpan={8} className="text-center py-4 text-muted">No Records Found</td></tr>
                                ) : (
                                    plans.map((plan, index) => (
                                        <tr key={plan.id}>
                                            <td>{(page - 1) * pageSize + index + 1}</td>
                                            <td>
                                                <strong>{plan.plan_name}</strong>
                                                {plan.find_your_fit_limit > 0 && (
                                                    <div className="text-muted" style={{ fontSize: 12 }}>
                                                        {plan.find_your_fit_limit} Find Your Fit surveys
                                                    </div>
                                                )}
                                            </td>
                                            <td>₹{Number(plan.plan_amount || 0).toFixed(2)}</td>
                                            <td>{Number(plan.discount_percent || 0)}%</td>
                                            <td>{plan.plan_duration} {plan.duration_type}</td>
                                            <td><span className="badge bg-light text-dark">{plan.subscriber_count ?? 0}</span></td>
                                            <td>
                                                <div className="form-check form-switch">
                                                    <input
                                                        className="form-check-input"
                                                        type="checkbox"
                                                        role="switch"
                                                        checked={plan.plan_status !== 'inactive'}
                                                        onChange={() => void toggleStatus(plan)}
                                                        aria-label={`Toggle ${plan.plan_name}`}
                                                    />
                                                    <span className="ms-2" style={{ fontSize: 12 }}>
                                                        {plan.plan_status === 'inactive' ? 'Inactive' : 'Active'}
                                                    </span>
                                                </div>
                                            </td>
                                            <td className="text-center">
                                                <button type="button" className="btn btn-sm btn-link p-1" onClick={() => openEdit(plan)} title="Edit">
                                                    <i className="fa-solid fa-pen-to-square text-warning" />
                                                </button>
                                                <button type="button" className="btn btn-sm btn-link p-1" onClick={() => void remove(plan)} title="Delete">
                                                    <i className="fa-solid fa-trash text-danger" />
                                                </button>
                                            </td>
                                        </tr>
                                    ))
                                )}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="plans" />
                </div>
            </div>

            {modalOpen && (
                <div
                    style={{
                        position: 'fixed', inset: 0, zIndex: 2000,
                        backgroundColor: 'rgba(7,6,66,0.45)',
                        display: 'flex', alignItems: 'flex-start', justifyContent: 'center',
                        padding: '40px 16px', overflowY: 'auto',
                    }}
                    onClick={() => setModalOpen(false)}
                >
                    <div
                        className="card border-0 shadow-lg"
                        style={{ width: '100%', maxWidth: 760, borderRadius: 10 }}
                        onClick={(e) => e.stopPropagation()}
                    >
                        <div className="card-header d-flex justify-content-between align-items-center" style={{ backgroundColor: '#070642', color: '#fff' }}>
                            <h5 className="mb-0" style={{ fontSize: 16 }}>
                                {editingId ? 'Edit Subscription Details' : 'Add Subscription Details'}
                            </h5>
                            <button type="button" className="btn-close btn-close-white" onClick={() => setModalOpen(false)} aria-label="Close" />
                        </div>
                        <form onSubmit={submit}>
                            <div className="card-body" style={{ height: 'auto', overflow: 'visible' }}>
                                {formError && <div className="alert alert-danger py-2">{formError}</div>}
                                <div className="row g-3">
                                    <div className="col-md-6">
                                        <label className="form-label">Plan Name <span className="text-danger">*</span></label>
                                        <input className="form-control" required value={form.plan_name}
                                            onChange={(e) => setForm({ ...form, plan_name: e.target.value })} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Plan Amount (₹) <span className="text-danger">*</span></label>
                                        <input className="form-control" type="number" min="0" step="0.01" required value={form.plan_amount}
                                            onChange={(e) => setForm({ ...form, plan_amount: e.target.value })} />
                                    </div>
                                    <div className="col-md-4">
                                        <label className="form-label">Plan Duration <span className="text-danger">*</span></label>
                                        <input className="form-control" type="number" min="1" required value={form.plan_duration}
                                            onChange={(e) => setForm({ ...form, plan_duration: e.target.value })} />
                                    </div>
                                    <div className="col-md-4">
                                        <label className="form-label">Duration Type <span className="text-danger">*</span></label>
                                        <select className="form-select" value={form.duration_type}
                                            onChange={(e) => setForm({ ...form, duration_type: e.target.value })}>
                                            <option value="months">Months</option>
                                            <option value="days">Days</option>
                                            <option value="years">Years</option>
                                        </select>
                                    </div>
                                    <div className="col-md-4">
                                        <label className="form-label">Discount Percent <span className="text-danger">*</span></label>
                                        <input className="form-control" type="number" min="0" max="100" step="0.01" required value={form.discount_percent}
                                            onChange={(e) => setForm({ ...form, discount_percent: e.target.value })} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Find Your Fit Limit <span className="text-danger">*</span></label>
                                        <input className="form-control" type="number" min="0" required value={form.find_your_fit_limit}
                                            onChange={(e) => setForm({ ...form, find_your_fit_limit: e.target.value })} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Search University Limit</label>
                                        <input className="form-control" type="number" min="0" value={form.search_university_limit}
                                            onChange={(e) => setForm({ ...form, search_university_limit: e.target.value })} />
                                    </div>
                                    <div className="col-12">
                                        <label className="form-label">Plan Details</label>
                                        <textarea className="form-control" rows={3} value={form.plan_details}
                                            placeholder="Shown on the plan card (plain text or simple HTML)"
                                            onChange={(e) => setForm({ ...form, plan_details: e.target.value })} />
                                    </div>
                                    <div className="col-12">
                                        <label className="form-label">Features (one per line)</label>
                                        <textarea className="form-control" rows={4} value={form.features}
                                            placeholder={'10 Find Your Fit surveys\nPriority counsellor support'}
                                            onChange={(e) => setForm({ ...form, features: e.target.value })} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Status</label>
                                        <select className="form-select" value={form.plan_status}
                                            onChange={(e) => setForm({ ...form, plan_status: e.target.value })}>
                                            <option value="active">Active</option>
                                            <option value="inactive">Inactive</option>
                                        </select>
                                    </div>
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
