'use client';

import { useCallback, useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

/**
 * Currency management — code, symbol and exchange rate used by the fee
 * display and the header currency selector.
 *
 * Rates are stored as "units per 1 USD" and refreshed daily from a public
 * feed unless the row was edited by hand (then it is locked). The old
 * "Values" / "Ranges" tabs were removed: nothing in the site consumed them,
 * they only produced master data nobody read.
 */

interface Currency {
    id: string;
    name: string;
    symbol?: string;
    exchange_rate?: number;
    display?: boolean;
}

export default function AdminCurrenciesPage() {
    const { user, token, canAccessAdmin, isLoading: authLoading } = useAuth();
    const router = useRouter();

    const [currencies, setCurrencies] = useState<Currency[]>([]);
    const [loading, setLoading] = useState(true);
    const [search, setSearch] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const pageSize = 25;
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');

    const [modalOpen, setModalOpen] = useState(false);
    const [editingId, setEditingId] = useState<string | null>(null);
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState('');
    const [form, setForm] = useState({ name: '', symbol: '', exchange_rate: '', display: true });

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
            const qs = new URLSearchParams({ page: String(page), limit: String(pageSize) });
            if (search.trim()) qs.set('q', search.trim());
            const res = await fetch(`${API_URL}/api/admin/masters/currencies?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) {
                setError(safeApiErrorMessage(res.status));
                return;
            }
            const data = await res.json();
            setCurrencies(Array.isArray(data?.data) ? data.data : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load currencies. Please check your connection.');
        } finally {
            setLoading(false);
        }
    }, [page, search]);

    useEffect(() => {
        if (token && canAccessAdmin()) void load();
    }, [token, canAccessAdmin, load]);

    useEffect(() => {
        setPage(1);
    }, [search]);

    const openCreate = () => {
        setEditingId(null);
        setForm({ name: '', symbol: '', exchange_rate: '', display: true });
        setFormError('');
        setModalOpen(true);
    };

    const openEdit = (row: Currency) => {
        setEditingId(row.id);
        setForm({
            name: row.name,
            symbol: row.symbol || '',
            exchange_rate: String(row.exchange_rate ?? ''),
            display: row.display !== false,
        });
        setFormError('');
        setModalOpen(true);
    };

    const endpoint = (id?: string) =>
        `${API_URL}/api/admin/masters/currencies${id ? `/${encodeURIComponent(id)}` : ''}`;

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setSaving(true);
        setFormError('');
        const code = form.name.trim().toUpperCase();
        if (!/^[A-Z]{3}$/.test(code)) {
            setFormError('Currency code must be exactly 3 letters (ISO 4217, e.g. USD).');
            setSaving(false);
            return;
        }
        const rate = parseFloat(form.exchange_rate);
        if (form.exchange_rate !== '' && (isNaN(rate) || rate < 0)) {
            setFormError('Exchange rate must be a positive number.');
            setSaving(false);
            return;
        }
        // Pre-flight duplicate check: the master is paginated, so the loaded
        // page may not contain the code the admin typed. Ask the server.
        if (!editingId) {
            try {
                const dupRes = await fetch(
                    `${API_URL}/api/admin/masters/currencies?q=${encodeURIComponent(code)}&limit=10`,
                    { credentials: 'include' }
                );
                if (dupRes.ok) {
                    const dupBody = await dupRes.json().catch(() => null);
                    const exists = (Array.isArray(dupBody?.data) ? dupBody.data : []).some(
                        (c: { name?: string }) => String(c.name || '').toUpperCase() === code
                    );
                    if (exists) {
                        setFormError(`${code} already exists. Edit that row instead.`);
                        setSaving(false);
                        return;
                    }
                }
            } catch {
                /* the create request still returns 409 on a duplicate */
            }
        }
        try {
            const res = await fetch(endpoint(editingId || undefined), {
                method: editingId ? 'PUT' : 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    name: form.name.trim().toUpperCase(),
                    symbol: form.symbol,
                    exchange_rate: isNaN(rate) ? 0 : rate,
                    display: form.display,
                }),
            });
            if (!res.ok) {
                const body = await res.json().catch(() => null);
                setFormError(body?.error || safeApiErrorMessage(res.status));
                return;
            }
            setModalOpen(false);
            setToast(editingId ? 'Currency updated.' : 'Currency added.');
            await load();
        } catch {
            setFormError('Could not save the currency. Please try again.');
        } finally {
            setSaving(false);
        }
    };

    const remove = async (row: Currency) => {
        if (!confirm(`Delete "${row.name}"? Fees in this currency will no longer be converted.`)) return;
        try {
            const res = await fetch(endpoint(row.id), { method: 'DELETE', credentials: 'include' });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            setToast('Currency deleted.');
            await load();
        } catch {
            setToast('Could not delete the currency.');
        }
    };

    const exportCSV = () => {
        window.open(`${API_URL}/api/admin/masters/currencies/export`, '_blank');
    };

    const inputCls = 'mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5 text-sm focus:border-[#070642] focus:outline-none focus:ring-1 focus:ring-[#070642]';
    const labelCls = 'block text-sm font-semibold text-slate-700';

    return (
        <AdminLayout>
            <div className="space-y-6">
                <div className="bg-gradient-to-r from-[#070642] to-[#1a0f5c] rounded-lg p-6 shadow-lg flex items-center justify-between">
                    <div>
                        <h1 className="text-3xl font-bold mb-1" style={{ color: '#ffffff' }}>Currency Management</h1>
                        <p className="text-sm" style={{ color: '#cbd5e1' }}>
                            Codes and exchange rates used for fee display across the site
                        </p>
                    </div>
                    <div className="flex gap-2">
                        <button type="button" onClick={exportCSV} disabled={loading || total === 0} className="rounded-lg border border-white/40 px-4 py-2 text-sm font-semibold hover:bg-white/10 disabled:opacity-50 disabled:cursor-not-allowed" style={{ color: '#ffffff' }}>
                            Export CSV
                        </button>
                        <button type="button" onClick={openCreate} className="rounded-lg bg-white px-4 py-2 text-sm font-semibold text-[#070642] hover:bg-slate-100">
                            + Add Currency
                        </button>
                    </div>
                </div>

                {toast && (
                    <div role="status" className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-700">{toast}</div>
                )}
                {error && (
                    <div role="alert" className="rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700 flex items-center justify-between gap-3">
                        <span>{error}</span>
                        <button type="button" className="rounded border border-red-300 px-3 py-1 font-semibold" onClick={() => void load()}>Retry</button>
                    </div>
                )}

                <p className="text-xs text-slate-500">
                    Exchange rate = units of this currency per 1 USD. Rates refresh automatically once a day;
                    editing a rate here locks it so the refresh leaves it alone.
                </p>

                <div className="bg-white rounded-xl border border-slate-200 shadow-sm overflow-hidden">
                    <div className="p-3 border-b border-slate-200">
                        <input
                            className="w-full max-w-xs rounded-lg border border-slate-300 px-3 py-2 text-sm focus:border-[#070642] focus:outline-none focus:ring-1 focus:ring-[#070642]"
                            placeholder="Search currency code…"
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                        />
                    </div>
                    <table className="w-full text-sm">
                        <thead className="bg-slate-50 text-slate-600">
                            <tr>
                                <th className="text-left px-4 py-3 font-semibold">Name</th>
                                <th className="text-left px-4 py-3 font-semibold">Symbol</th>
                                <th className="text-left px-4 py-3 font-semibold">Exchange Rate</th>
                                <th className="text-left px-4 py-3 font-semibold">Header Selector</th>
                                <th className="text-right px-4 py-3 font-semibold">Actions</th>
                            </tr>
                        </thead>
                        <tbody className="divide-y divide-slate-100">
                            {loading ? (
                                <tr><td colSpan={5} className="px-4 py-10 text-center text-slate-400">Loading…</td></tr>
                            ) : currencies.length === 0 ? (
                                <tr><td colSpan={5} className="px-4 py-10 text-center text-slate-400">No currencies yet. Add the first one above.</td></tr>
                            ) : (
                                currencies.map((row) => (
                                    <tr key={row.id} className="hover:bg-slate-50">
                                        <td className="px-4 py-3 font-medium text-slate-800">{row.name}</td>
                                        <td className="px-4 py-3 text-slate-600">{row.symbol || '—'}</td>
                                        <td className="px-4 py-3 text-slate-600">
                                            {row.exchange_rate ? row.exchange_rate : <span className="text-amber-600">awaiting refresh</span>}
                                        </td>
                                        <td className="px-4 py-3 text-slate-600">
                                            {row.display === false ? <span className="text-slate-400">hidden</span> : <span className="text-emerald-600 font-semibold">shown</span>}
                                        </td>
                                        <td className="px-4 py-3 text-right">
                                            <div className="inline-flex gap-2">
                                                <button type="button" onClick={() => openEdit(row)} className="rounded border border-slate-300 px-3 py-1 text-xs font-semibold text-slate-700 hover:bg-slate-100">Edit</button>
                                                <button type="button" onClick={() => void remove(row)} className="rounded border border-red-200 px-3 py-1 text-xs font-semibold text-red-600 hover:bg-red-50">Delete</button>
                                            </div>
                                        </td>
                                    </tr>
                                ))
                            )}
                        </tbody>
                    </table>
                    <AdminPagination
                        page={page}
                        totalPages={totalPages}
                        total={total}
                        onChange={setPage}
                        itemLabel="currencies"
                    />
                </div>
            </div>

            {modalOpen && (
                <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4" role="dialog" aria-modal="true">
                    <div className="w-full max-w-md rounded-xl bg-white p-6 shadow-xl">
                        <h2 className="text-lg font-bold text-slate-900 mb-4">
                            {editingId ? 'Edit Currency' : 'Add Currency'}
                        </h2>
                        <form onSubmit={submit} className="space-y-4">
                            <div>
                                <label className={labelCls} htmlFor="currency-name">Code</label>
                                <input
                                    id="currency-name"
                                    className={inputCls}
                                    required
                                    maxLength={3}
                                    placeholder="USD"
                                    value={form.name}
                                    onChange={(e) => setForm((f) => ({ ...f, name: e.target.value.toUpperCase() }))}
                                />
                                <p className="mt-1 text-xs text-slate-500">Three-letter ISO code (USD, EUR, INR…).</p>
                            </div>
                            <div>
                                <label className={labelCls} htmlFor="currency-symbol">Symbol</label>
                                <input
                                    id="currency-symbol"
                                    className={inputCls}
                                    required
                                    maxLength={10}
                                    placeholder="$"
                                    value={form.symbol}
                                    onChange={(e) => setForm((f) => ({ ...f, symbol: e.target.value }))}
                                />
                            </div>
                            <div>
                                <label className={labelCls} htmlFor="currency-rate">Exchange Rate (per 1 USD)</label>
                                <input
                                    id="currency-rate"
                                    className={inputCls}
                                    required
                                    type="number"
                                    step="0.0001"
                                    min="0"
                                    placeholder="1"
                                    value={form.exchange_rate}
                                    onChange={(e) => setForm((f) => ({ ...f, exchange_rate: e.target.value }))}
                                />
                                <p className="mt-1 text-xs text-slate-500">
                                    Enter 0 to let the daily refresh fill it. A saved value locks the rate.
                                </p>
                            </div>
                            <label className="flex items-center gap-2 text-sm font-semibold text-slate-700">
                                <input
                                    type="checkbox"
                                    checked={form.display}
                                    onChange={(e) => setForm((f) => ({ ...f, display: e.target.checked }))}
                                />
                                Show in the header currency selector
                            </label>
                            <p className="-mt-2 text-xs text-slate-500">
                                Unchecked currencies still convert fees, they just do not clutter the public dropdown.
                            </p>
                            {formError && <p role="alert" className="text-sm text-red-600">{formError}</p>}
                            <div className="flex justify-end gap-2 pt-2">
                                <button type="button" onClick={() => setModalOpen(false)} className="rounded-lg border border-slate-300 px-4 py-2 text-sm font-semibold text-slate-700 hover:bg-slate-100">
                                    Cancel
                                </button>
                                <button type="submit" disabled={saving || form.name.trim().length !== 3} className="rounded-lg bg-[#070642] px-4 py-2 text-sm font-semibold text-white hover:bg-[#0d0966] disabled:opacity-50">
                                    {saving ? 'Saving…' : editingId ? 'Save changes' : 'Add currency'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
