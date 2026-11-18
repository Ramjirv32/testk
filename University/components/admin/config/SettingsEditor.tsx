'use client';

import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import { SCRAPER_API_URL } from '@/lib/config';
import { get, post } from '@/lib/fetch-wrapper';

interface EnvItem {
    key: string;
    value: string;
    category?: string;
}

export default function SettingsEditor() {
    const { token } = useAuth();
    const [envList, setEnvList] = useState<EnvItem[]>([]);
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [searchTerm, setSearchTerm] = useState('');
    const [selectedCategory, setSelectedCategory] = useState<string>('all');
    const [toast, setToast] = useState<{ message: string; isError?: boolean } | null>(null);

    // Modal state for adding variable
    const [showModal, setShowModal] = useState(false);
    const [newKey, setNewKey] = useState('');
    const [newVal, setNewVal] = useState('');

    useEffect(() => {
        const authToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : null);
        if (authToken) fetchEnv(authToken);
    }, [token]);

    const showToast = (message: string, isError = false) => {
        setToast({ message, isError });
        setTimeout(() => setToast(null), 4000);
    };

    const fetchEnv = async (authToken?: string) => {
        const activeToken = authToken || token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
        setLoading(true);
        try {
            const res = await get<EnvItem[]>(`${SCRAPER_API_URL}/api/admin/env`, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                const payload = res.data as { items?: unknown; data?: unknown } | unknown;
                const rawItems = Array.isArray(payload)
                    ? payload
                    : Array.isArray((payload as { items?: unknown })?.items)
                        ? (payload as { items: unknown[] }).items
                        : Array.isArray((payload as { data?: unknown })?.data)
                            ? (payload as { data: unknown[] }).data
                            : [];
                setEnvList(rawItems.map((item) => {
                    const value = item && typeof item === 'object' ? item as Record<string, unknown> : {};
                    return {
                        key: String(value.key ?? ''),
                        value: String(value.value ?? ''),
                        category: String(value.category ?? 'General'),
                    };
                }));
            } else {
                showToast('Failed to load environment settings', true);
            }
        } catch {
            showToast('Connection error loading environment settings', true);
        } finally {
            setLoading(false);
        }
    };

    const handleValueChange = (key: string, newValue: string) => {
        setEnvList(envList.map(item => item.key === key ? { ...item, value: newValue } : item));
    };

    const saveEnv = async () => {
        setSaving(true);
        try {
            const payload: Record<string, string> = {};
            envList.forEach(item => {
                payload[item.key] = item.value;
            });
            const activeToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
            const res = await post(`${SCRAPER_API_URL}/api/admin/env/save`, { items: envList }, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                showToast('Environment & Settings (.env) saved successfully!');
            } else {
                showToast(res.error || 'Failed to save environment settings', true);
            }
        } catch {
            showToast('Error saving environment settings', true);
        } finally {
            setSaving(false);
        }
    };

    const deleteKey = async (key: string) => {
        if (!confirm(`Are you sure you want to delete variable '${key}'?`)) return;
        try {
            const activeToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
            const res = await post(`${SCRAPER_API_URL}/api/admin/env/delete`, { key }, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                setEnvList(envList.filter(item => item.key !== key));
                showToast(`Deleted variable '${key}'`);
            } else {
                showToast(res.error || 'Failed to delete variable', true);
            }
        } catch {
            showToast('Error deleting variable', true);
        }
    };

    const addVariable = () => {
        const k = newKey.trim().toUpperCase();
        if (!k) {
            showToast('Variable key cannot be empty', true);
            return;
        }
        if (envList.some(i => i.key === k)) {
            showToast('Variable key already exists', true);
            return;
        }
        setEnvList([...envList, { key: k, value: newVal, category: 'General' }]);
        setShowModal(false);
        setNewKey('');
        setNewVal('');
        showToast(`Added '${k}'`);
    };

    if (loading) {
        return (
            <div className="p-8 text-center text-slate-500">
                <i className="fas fa-circle-notch fa-spin text-2xl mb-2 text-indigo-600"></i>
                <p>Loading Environment Variables & Settings.py...</p>
            </div>
        );
    }

    const categories = ['all', 'AWS / Bedrock', 'Google AI', 'MinIO Storage', 'Database & Cache', 'RabbitMQ', 'Browser/CDP', 'Server & Network', 'General'];

    const filteredList = (Array.isArray(envList) ? envList : []).filter(item => {
        if (!item || !item.key) return false;
        const k = String(item.key).toLowerCase();
        const v = String(item.value || '').toLowerCase();
        const s = (searchTerm || '').toLowerCase();
        const matchesSearch = k.includes(s) || v.includes(s);
        const matchesCat = selectedCategory === 'all' || (item.category && String(item.category).toLowerCase().includes(selectedCategory.toLowerCase()));
        return matchesSearch && matchesCat;
    });

    return (
        <div className="space-y-6">
            {toast && (
                <div className={`fixed bottom-6 right-6 z-50 px-5 py-3 rounded-xl shadow-2xl text-white font-medium flex items-center gap-3 transition-all ${toast.isError ? 'bg-rose-600' : 'bg-emerald-600'}`}>
                    <i className={`fas ${toast.isError ? 'fa-exclamation-circle' : 'fa-check-circle'}`}></i>
                    <span>{toast.message}</span>
                </div>
            )}

            {/* Header Control Toolbar */}
            <div className="card border-0 shadow-sm bg-white rounded-2xl p-4 border-l-4 border-purple-600">
                <div className="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-3">
                    <div>
                        <h5 className="fw-bold mb-1 d-flex align-items-center gap-2 text-slate-800">
                            <i className="fas fa-sliders-h text-purple-600"></i> Settings.py & Environment Governance (.env)
                        </h5>
                        <p className="text-muted small mb-0">View and edit system credentials, storage settings, database connections, and server configuration.</p>
                    </div>
                    <div className="d-flex align-items-center gap-2">
                        <button
                            onClick={() => setShowModal(true)}
                            className="btn btn-slate text-white bg-slate-800 hover:bg-slate-900 rounded-xl px-3 py-2 text-sm font-semibold d-flex align-items-center gap-2"
                        >
                            <i className="fas fa-plus"></i>
                            <span>Add Variable</span>
                        </button>
                        <button
                            onClick={saveEnv}
                            disabled={saving}
                            className="btn btn-purple text-white bg-purple-600 hover:bg-purple-700 rounded-xl px-4 py-2 text-sm font-semibold shadow-sm d-flex align-items-center gap-2"
                        >
                            <i className={`fas ${saving ? 'fa-spinner fa-spin' : 'fa-floppy-disk'}`}></i>
                            <span>Save .env & Settings</span>
                        </button>
                    </div>
                </div>

                {/* Filter and Search Bar */}
                <div className="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-3 mt-4 pt-3 border-top">
                    <div className="d-flex flex-wrap gap-1.5">
                        {categories.map(cat => (
                            <button
                                key={cat}
                                onClick={() => setSelectedCategory(cat)}
                                className={`btn btn-sm rounded-xl px-3 py-1 text-xs font-semibold ${selectedCategory === cat ? 'btn-purple text-white bg-purple-600 shadow-sm' : 'btn-light text-slate-700'}`}
                            >
                                {cat === 'all' ? 'All Settings' : cat}
                            </button>
                        ))}
                    </div>
                    <div className="w-full md:w-64">
                        <input
                            type="text"
                            placeholder="Filter key or value..."
                            value={searchTerm}
                            onChange={(e) => setSearchTerm(e.target.value)}
                            className="form-control form-control-sm rounded-xl text-xs font-mono text-black"
                        />
                    </div>
                </div>
            </div>

            {/* Table Panel */}
            <div className="card border-0 shadow-sm rounded-2xl bg-white overflow-hidden">
                <div className="table-responsive">
                    <table className="table table-hover align-middle mb-0 text-sm">
                        <thead className="bg-slate-50 border-bottom border-slate-200">
                            <tr>
                                <th className="ps-4 py-3 text-xs fw-bold text-slate-600 text-uppercase tracking-wider">Key</th>
                                <th className="py-3 text-xs fw-bold text-slate-600 text-uppercase tracking-wider">Value</th>
                                <th className="py-3 text-xs fw-bold text-slate-600 text-uppercase tracking-wider text-center" style={{ width: '120px' }}>Category</th>
                                <th className="pe-4 py-3 text-xs fw-bold text-slate-600 text-uppercase tracking-wider text-end" style={{ width: '80px' }}>Actions</th>
                            </tr>
                        </thead>
                        <tbody className="divide-y divide-slate-100">
                            {filteredList.length === 0 ? (
                                <tr>
                                    <td colSpan={4} className="text-center py-8 text-slate-400 italic">
                                        No variables match search criteria.
                                    </td>
                                </tr>
                            ) : (
                                filteredList.map((item) => (
                                    <tr key={item.key} className="hover:bg-slate-50/80 transition-colors">
                                        <td className="ps-4 py-3 fw-bold font-mono text-xs text-slate-800" style={{ maxWidth: '280px' }}>
                                            <div className="truncate" title={item.key}>{item.key}</div>
                                        </td>
                                        <td className="py-2">
                                            <input
                                                type={item.key.includes('KEY') || item.key.includes('SECRET') || item.key.includes('PASSWORD') ? 'password' : 'text'}
                                                value={item.value}
                                                onChange={(e) => handleValueChange(item.key, e.target.value)}
                                                className="form-control form-control-sm rounded-xl font-mono text-xs border-slate-200 text-slate-900 focus:border-purple-500"
                                            />
                                        </td>
                                        <td className="py-3 text-center">
                                            <span className="badge bg-slate-100 text-slate-700 rounded-lg px-2.5 py-1 text-xs font-medium">
                                                {item.category || 'General'}
                                            </span>
                                        </td>
                                        <td className="pe-4 py-3 text-end">
                                            <button
                                                onClick={() => deleteKey(item.key)}
                                                className="btn btn-sm btn-light border-0 text-slate-400 hover:text-rose-600 p-1"
                                                title="Delete Variable"
                                            >
                                                <i className="fas fa-trash-alt text-xs"></i>
                                            </button>
                                        </td>
                                    </tr>
                                ))
                            )}
                        </tbody>
                    </table>
                </div>
            </div>

            {/* Add Variable Modal */}
            {showModal && (
                <div className="fixed inset-0 bg-slate-900/40 backdrop-blur-sm z-50 flex items-center justify-center p-4">
                    <div className="bg-white rounded-2xl shadow-2xl border-0 max-w-md w-full p-6 space-y-4">
                        <div className="d-flex align-items-center justify-content-between border-bottom pb-3">
                            <h6 className="fw-bold text-slate-900 mb-0">Add System Variable</h6>
                            <button onClick={() => setShowModal(false)} className="btn-close"></button>
                        </div>
                        <div className="space-y-3">
                            <div>
                                <label className="form-label text-xs fw-bold text-slate-700">Variable Key</label>
                                <input
                                    type="text"
                                    placeholder="e.g. MINIO_BUCKET"
                                    value={newKey}
                                    onChange={(e) => setNewKey(e.target.value)}
                                    className="form-control form-control-sm rounded-xl font-mono text-black uppercase"
                                />
                            </div>
                            <div>
                                <label className="form-label text-xs fw-bold text-slate-700">Value</label>
                                <input
                                    type="text"
                                    placeholder="e.g. tru-scraper"
                                    value={newVal}
                                    onChange={(e) => setNewVal(e.target.value)}
                                    className="form-control form-control-sm rounded-xl font-mono text-black"
                                />
                            </div>
                        </div>
                        <div className="d-flex justify-content-end gap-2 pt-3 border-top">
                            <button onClick={() => setShowModal(false)} className="btn btn-sm btn-light rounded-xl px-3 font-semibold">
                                Cancel
                            </button>
                            <button onClick={addVariable} className="btn btn-sm btn-purple text-white bg-purple-600 rounded-xl px-4 font-semibold">
                                Add Variable
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
