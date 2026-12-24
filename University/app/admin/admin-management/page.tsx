'use client';

import { FormEvent, useCallback, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import AdminLayout from '@/components/admin/AdminLayout';
import { useAuth } from '@/contexts/AuthContext';
import { API_URL } from '@/lib/config';
import { Plus, Pencil, Trash2, Mail, X, ShieldCheck, RefreshCw } from 'lucide-react';

type AdminType = 'super_admin' | 'test_training_admin';

type AdminRecord = {
    id: string;
    name: string;
    email: string;
    adminType: AdminType;
    platformAccess?: { testTraining?: boolean };

    isActive?: boolean;
    created_at?: string;
    createdAt?: string;
};

type AdminForm = {
    name: string;
    email: string;
    adminType: AdminType;
    platformAccess: { testTraining: boolean };
};

const ADMINS_ENDPOINT = `${API_URL}/api/admin-management/admins`;
const emptyForm: AdminForm = {
    name: '',
    email: '',
    adminType: 'test_training_admin',
    platformAccess: { testTraining: true },
};

function normalizeAdmin(value: unknown): AdminRecord {
    const admin = value && typeof value === 'object' ? value as Record<string, unknown> : {};
    return {
        id: String(admin.id ?? admin._id ?? ''),
        name: typeof admin.name === 'string' ? admin.name : '',
        email: typeof admin.email === 'string' ? admin.email : '',
        adminType: (admin.adminType as AdminType | undefined) ?? 'test_training_admin',
        platformAccess: admin.platformAccess as AdminRecord['platformAccess'],
        isActive: typeof admin.isActive === 'boolean' ? admin.isActive : true,
        created_at: typeof admin.created_at === 'string' ? admin.created_at : undefined,
        createdAt: typeof admin.createdAt === 'string' ? admin.createdAt : undefined,
    };
}

function formatDate(value?: string) {
    if (!value) return '—';
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? '—' : date.toLocaleDateString();
}

export default function AdminManagementPage() {
    const { user, token, isLoading: authLoading } = useAuth();
    const router = useRouter();
    const isSuperAdmin = user?.role === 'admin' && user.adminType === 'super_admin';
    const [admins, setAdmins] = useState<AdminRecord[]>([]);
    const [search, setSearch] = useState('');
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [busyAdminId, setBusyAdminId] = useState<string | null>(null);
    const [modalOpen, setModalOpen] = useState(false);
    const [editingAdmin, setEditingAdmin] = useState<AdminRecord | null>(null);
    const [form, setForm] = useState<AdminForm>(emptyForm);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');

    const request = useCallback(async (url: string, init: RequestInit = {}) => {
        let response: Response;
        try {
            response = await fetch(url, {
                credentials: 'include',
                ...init,
                headers: {
                    ...(init.body ? { 'Content-Type': 'application/json' } : {}),
                    ...init.headers,
                },
            });
        } catch {
            throw new Error('Could not reach the service. Please check your connection and try again.');
        }
        const body = await response.json().catch(() => ({}));
        if (!response.ok) {
            // The backend explains the real failure (e.g. "registration already
            // approved") — prefer it over the canned status strings.
            const serverMessage = typeof body?.error === 'string' && body.error.trim() ? body.error : '';
            const safeMessage = serverMessage || (response.status === 403
                ? 'You do not have permission to access this page.'
                : response.status === 409
                    ? 'This account conflicts with an existing administrator.'
                    : response.status >= 500
                        ? 'The service is temporarily unavailable. Please try again.'
                        : 'Please review the request and try again.');
            throw new Error(safeMessage);
        }
        return body;
    }, [token]);

    const loadAdmins = useCallback(async () => {
        if (!token || !isSuperAdmin) return;
        setLoading(true);
        setError('');
        try {
            const body = await request(ADMINS_ENDPOINT);
            const rows = body.admins ?? body.data?.admins ?? body.data ?? [];
            setAdmins(Array.isArray(rows) ? rows.map(normalizeAdmin) : []);
        } catch (requestError) {
            const message = requestError instanceof Error ? requestError.message : 'Could not load administrators.';
            setError(message);
        } finally {
            setLoading(false);
        }
    }, [isSuperAdmin, request, token]);

    useEffect(() => {
        if (authLoading) return;
        if (!isSuperAdmin) {
            const destination = !user
                ? '/login'
                : user.adminType === 'test_training_admin'
                    ? '/admin/cognitive?accessDenied=1'
                    : '/admin?accessDenied=1';
            router.replace(destination);
            return;
        }
        void loadAdmins();
    }, [authLoading, isSuperAdmin, loadAdmins, router, user]);

    const openCreate = () => {
        setEditingAdmin(null);
        setForm({ ...emptyForm, platformAccess: { ...emptyForm.platformAccess } });
        setError('');
        setModalOpen(true);
    };

    const openEdit = (admin: AdminRecord) => {
        setEditingAdmin(admin);
        setForm({
            name: admin.name ?? '',
            email: admin.email ?? '',
            adminType: admin.adminType,
            platformAccess: {
                testTraining: Boolean(admin.platformAccess?.testTraining),
            },
        });
        setError('');
        setModalOpen(true);
    };

    const saveAdmin = async (event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        if (!token || !isSuperAdmin) return;
        setSaving(true);
        setError('');
        const payload = {
            name: form.name.trim(),
            email: form.email.trim().toLowerCase(),
            adminType: form.adminType,
            platformAccess: form.platformAccess,
        };
        try {
            const url = editingAdmin ? `${ADMINS_ENDPOINT}/${encodeURIComponent(editingAdmin.id)}` : ADMINS_ENDPOINT;
            await request(url, {
                method: editingAdmin ? 'PUT' : 'POST',
                body: JSON.stringify(payload),
            });
            setModalOpen(false);
            setNotice(editingAdmin ? 'Admin updated.' : 'Admin created. An invitation may have been sent by the server.');
            await loadAdmins();
        } catch (requestError) {
            const message = requestError instanceof Error ? requestError.message : 'Could not save administrator.';
            setError(message);
        } finally {
            setSaving(false);
        }
    };

    const toggleStatus = async (admin: AdminRecord) => {
        if (!token || !isSuperAdmin) return;
        setBusyAdminId(admin.id);
        setNotice('');
        try {
            await request(`${ADMINS_ENDPOINT}/${encodeURIComponent(admin.id)}/status`, {
                method: 'PATCH',
                body: JSON.stringify({ isActive: !admin.isActive }),
            });
            setNotice(`${admin.name || admin.email} ${admin.isActive ? 'deactivated' : 'activated'}.`);
            await loadAdmins();
        } catch (requestError) {
            const message = requestError instanceof Error ? requestError.message : 'Could not update administrator status.';
            setError(message);
        } finally {
            setBusyAdminId(null);
        }
    };

    const deleteAdmin = async (admin: AdminRecord) => {
        if (!token || !isSuperAdmin) return;
        if (admin.id === user?.id || admin.email === user?.email) {
            setError('You cannot delete your own admin account.');
            return;
        }
        if (!window.confirm(`Delete ${admin.name || admin.email}? This cannot be undone.`)) return;
        setBusyAdminId(admin.id);
        setError('');
        setNotice('');
        try {
            await request(`${ADMINS_ENDPOINT}/${encodeURIComponent(admin.id)}`, { method: 'DELETE' });
            setNotice('Admin deleted.');
            await loadAdmins();
        } catch (requestError) {
            const message = requestError instanceof Error ? requestError.message : 'Could not delete administrator.';
            setError(message);
        } finally {
            setBusyAdminId(null);
        }
    };

    const resendInvite = async (admin: AdminRecord) => {
        if (!token || !isSuperAdmin) return;
        setBusyAdminId(admin.id);
        setError('');
        setNotice('');
        try {
            await request(`${ADMINS_ENDPOINT}/${encodeURIComponent(admin.id)}/resend-invite`, { method: 'POST' });
            setNotice(`Invitation resent to ${admin.email}.`);
        } catch (requestError) {
            const message = requestError instanceof Error ? requestError.message : 'Could not resend invitation.';
            setError(message);
        } finally {
            setBusyAdminId(null);
        }
    };

    if (authLoading || !isSuperAdmin) {
        return <div className="min-h-screen flex items-center justify-center text-slate-500">Checking administrator access…</div>;
    }

    const filteredAdmins = admins.filter((a) => {
        const q = search.trim().toLowerCase();
        if (!q) return true;
        return (a.name || '').toLowerCase().includes(q) || (a.email || '').toLowerCase().includes(q);
    });

    return (
        <AdminLayout>
            <section className="space-y-6">
                <header className="flex flex-wrap items-center justify-between gap-4">
                    <div>
                        <div className="flex items-center gap-2 text-violet-700">
                            <ShieldCheck size={20} />
                            <span className="text-sm font-semibold uppercase tracking-wide">Super Admin</span>
                        </div>
                        <h1 className="mt-1 text-2xl font-bold text-slate-900">Admin Management</h1>
                        <p className="mt-1 text-sm text-slate-500">Manage administrator access across University platforms.</p>
                    </div>
                    <div className="flex gap-2">
                        <input
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            placeholder="Search name or email…"
                            className="rounded-lg border border-slate-300 px-3 py-2.5 text-sm"
                        />
                        <button onClick={() => void loadAdmins()} className="inline-flex items-center gap-2 rounded-lg border border-slate-300 bg-white px-4 py-2.5 text-sm font-semibold text-slate-700 hover:bg-slate-50" disabled={loading}>
                            <RefreshCw size={16} className={loading ? 'animate-spin' : ''} /> Refresh
                        </button>
                        <button onClick={openCreate} className="inline-flex items-center gap-2 rounded-lg bg-violet-700 px-4 py-2.5 text-sm font-semibold text-white hover:bg-violet-800">
                            <Plus size={17} /> Add admin
                        </button>
                    </div>
                </header>

                {error && <div role="alert" className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">{error}</div>}
                {notice && <div role="status" className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-800">{notice}</div>}

                <div className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
                    <div className="overflow-x-auto">
                        <table className="min-w-[960px] w-full text-left text-sm">
                            <thead className="bg-slate-50 text-xs uppercase tracking-wide text-slate-500">
                                <tr>
                                    <th className="px-5 py-4">Name</th>
                                    <th className="px-5 py-4">Email</th>
                                    <th className="px-5 py-4">Admin type</th>
                                    <th className="px-5 py-4">Platform</th>

                                    <th className="px-5 py-4">Status</th>
                                    <th className="px-5 py-4">Created date</th>
                                    <th className="px-5 py-4 text-right">Actions</th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-slate-100">
                                {loading ? (
                                    <tr><td colSpan={7} className="px-5 py-12 text-center text-slate-500">Loading administrators…</td></tr>
                                ) : filteredAdmins.length === 0 ? (
                                    <tr><td colSpan={7} className="px-5 py-12 text-center text-slate-500">No administrators found.</td></tr>
                                ) : filteredAdmins.map((admin) => {
                                    const busy = busyAdminId === admin.id;
                                    const isSelf = user?.email?.toLowerCase() === admin.email.toLowerCase();
                                    const protectedSuperAdmin = isSelf;
                                    const platforms = [admin.platformAccess?.testTraining && 'Test Training'].filter(Boolean);
                                    const typeLabel = admin.adminType.replaceAll('_', ' ');
                                    return (
                                        <tr key={admin.id || admin.email} className="text-slate-700 hover:bg-slate-50/70">
                                            <td className="whitespace-nowrap px-5 py-4 font-medium text-slate-900">{admin.name || '—'}</td>
                                            <td className="whitespace-nowrap px-5 py-4">{admin.email}</td>
                                            <td className="whitespace-nowrap px-5 py-4 capitalize">{typeLabel}</td>
                                            <td className="whitespace-nowrap px-5 py-4">{platforms.length ? platforms.join(', ') : '—'}</td>

                                            <td className="whitespace-nowrap px-5 py-4">
                                                <span className={`rounded-full px-2.5 py-1 text-xs font-semibold ${admin.isActive ? 'bg-emerald-100 text-emerald-700' : 'bg-slate-100 text-slate-600'}`}>
                                                    {admin.isActive ? 'Active' : 'Inactive'}
                                                </span>
                                            </td>
                                            <td className="whitespace-nowrap px-5 py-4">{formatDate(admin.createdAt ?? admin.created_at)}</td>
                                            <td className="whitespace-nowrap px-5 py-4">
                                                {protectedSuperAdmin ? (
                                                    <span className="text-xs font-semibold text-slate-400">Protected</span>
                                                ) : (
                                                    <div className="flex justify-end gap-1">
                                                        <button title="Edit admin" aria-label={`Edit ${admin.email}`} onClick={() => openEdit(admin)} className="rounded-md p-2 text-slate-600 hover:bg-violet-50 hover:text-violet-700"><Pencil size={16} /></button>
                                                        <button title="Toggle status" aria-label={`${admin.isActive ? 'Deactivate' : 'Activate'} ${admin.email}`} onClick={() => void toggleStatus(admin)} disabled={busy} className="rounded-md px-2 py-1 text-xs font-semibold text-slate-600 hover:bg-slate-100 disabled:opacity-50">{admin.isActive ? 'Disable' : 'Enable'}</button>
                                                        <button title="Resend invitation" aria-label={`Resend invitation to ${admin.email}`} onClick={() => void resendInvite(admin)} disabled={busy} className="rounded-md p-2 text-slate-600 hover:bg-blue-50 hover:text-blue-700 disabled:opacity-50"><Mail size={16} /></button>
                                                        <button title="Delete admin" aria-label={`Delete ${admin.email}`} onClick={() => void deleteAdmin(admin)} disabled={busy} className="rounded-md p-2 text-slate-600 hover:bg-red-50 hover:text-red-700 disabled:opacity-50"><Trash2 size={16} /></button>
                                                    </div>
                                                )}
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                </div>
            </section>

            {modalOpen && (
                <div className="fixed inset-0 z-[100] flex items-center justify-center overflow-y-auto bg-slate-950/50 p-4" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) setModalOpen(false); }}>
                    <div role="dialog" aria-modal="true" aria-labelledby="admin-form-title" className="my-8 w-full max-w-xl rounded-2xl bg-white shadow-2xl">
                        <div className="flex items-center justify-between border-b border-slate-200 px-6 py-4">
                            <h2 id="admin-form-title" className="text-lg font-bold text-slate-900">{editingAdmin ? 'Edit administrator' : 'Create administrator'}</h2>
                            <button aria-label="Close" onClick={() => setModalOpen(false)} className="rounded-md p-2 text-slate-500 hover:bg-slate-100"><X size={18} /></button>
                        </div>
                        <form onSubmit={saveAdmin} className="space-y-5 p-6">
                            {error && <div role="alert" className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{error}</div>}
                            <div className="grid gap-4 sm:grid-cols-2">
                                <label className="text-sm font-medium text-slate-700">Name
                                    <input required value={form.name} onChange={(event) => setForm({ ...form, name: event.target.value })} className="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2.5 font-normal outline-none focus:border-violet-500 focus:ring-2 focus:ring-violet-100" />
                                </label>
                                <label className="text-sm font-medium text-slate-700">Email
                                    <input required type="email" value={form.email} onChange={(event) => setForm({ ...form, email: event.target.value })} className="mt-1.5 w-full rounded-lg border border-slate-300 px-3 py-2.5 font-normal outline-none focus:border-violet-500 focus:ring-2 focus:ring-violet-100" />
                                </label>
                            </div>
                            <label className="block text-sm font-medium text-slate-700">Admin type
                                <select value={form.adminType} onChange={(event) => setForm({ ...form, adminType: event.target.value as AdminType })} className="mt-1.5 w-full rounded-lg border border-slate-300 bg-white px-3 py-2.5 capitalize outline-none focus:border-violet-500 focus:ring-2 focus:ring-violet-100">
                                    <option value="test_training_admin">Test Training Admin</option>
                                </select>
                            </label>
                            <fieldset>
                                <legend className="mb-2 text-sm font-semibold text-slate-700">Platform access</legend>
                                <div className="flex flex-wrap gap-4">
                                    <label className="flex items-center gap-2 text-sm text-slate-700"><input type="checkbox" checked={form.platformAccess.testTraining} onChange={(event) => setForm({ ...form, platformAccess: { ...form.platformAccess, testTraining: event.target.checked } })} className="accent-violet-700" /> Test Training</label>
                                </div>
                            </fieldset>

                            <div className="flex justify-end gap-3 border-t border-slate-100 pt-4">
                                <button type="button" onClick={() => setModalOpen(false)} className="rounded-lg border border-slate-300 px-4 py-2.5 text-sm font-semibold text-slate-700 hover:bg-slate-50">Cancel</button>
                                <button type="submit" disabled={saving} className="rounded-lg bg-violet-700 px-4 py-2.5 text-sm font-semibold text-white hover:bg-violet-800 disabled:opacity-60">{saving ? 'Saving…' : editingAdmin ? 'Save changes' : 'Create admin'}</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
