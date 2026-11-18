'use client';

import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import { SCRAPER_API_URL } from '@/lib/config';
import { get, post } from '@/lib/fetch-wrapper';

type WorkersConfigData = Record<string, Record<string, number>>;

export default function WorkersConfig() {
    const { token } = useAuth();
    const [config, setConfig] = useState<WorkersConfigData>({});
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [activeTab, setActiveTab] = useState<string>('all');
    const [toast, setToast] = useState<{ message: string; isError?: boolean } | null>(null);

    // Modal state for adding param / section
    const [showModal, setShowModal] = useState(false);
    const [modalSection, setModalSection] = useState('');
    const [modalParamKey, setModalParamKey] = useState('');
    const [modalParamVal, setModalParamVal] = useState<number>(1);

    useEffect(() => {
        const authToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : null);
        if (authToken) fetchConfig(authToken);
    }, [token]);

    const showToast = (message: string, isError = false) => {
        setToast({ message, isError });
        setTimeout(() => setToast(null), 4000);
    };

    const fetchConfig = async (authToken?: string) => {
        const activeToken = authToken || token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
        setLoading(true);
        try {
            const res = await get<any>(`${SCRAPER_API_URL}/api/admin/workers`, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                const payload = res.data;
                const workerConfig = (payload as any)?.data ?? (payload as any)?.config ?? payload ?? {};
                const safeWorkerConfig: WorkersConfigData = workerConfig && typeof workerConfig === 'object' ? workerConfig : {};
                setConfig(safeWorkerConfig);
            } else {
                setConfig({});
                showToast(`Error ${res.status || ''}: ${res.error || 'Failed to load workers config'}`, true);
            }
        } catch {
            setConfig({});
            showToast('Connection error loading workers config', true);
        } finally {
            setLoading(false);
        }
    };

    const saveConfig = async () => {
        setSaving(true);
        try {
            const activeToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
            const res = await post(`${SCRAPER_API_URL}/api/admin/workers/save`, config, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                showToast('Worker concurrency governance saved successfully!');
            } else {
                showToast(res.error || 'Failed to save worker configuration', true);
            }
        } catch {
            showToast('Error saving worker configuration', true);
        } finally {
            setSaving(false);
        }
    };

    const deleteSection = async (section: string) => {
        if (!confirm(`Are you sure you want to delete worker section '${section}'?`)) return;
        try {
            const activeToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
            const res = await post(`${SCRAPER_API_URL}/api/admin/workers/delete`, { section }, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                const updated = { ...config };
                delete updated[section];
                setConfig(updated);
                showToast(`Worker section '${section}' deleted.`);
            } else {
                showToast(res.error || 'Failed to delete section', true);
            }
        } catch {
            showToast('Error deleting section', true);
        }
    };

    const handleParamChange = (section: string, key: string, value: number) => {
        setConfig({
            ...config,
            [section]: {
                ...config[section],
                [key]: value
            }
        });
    };

    const handleDeleteParam = (section: string, key: string) => {
        const updatedSection = { ...config[section] };
        delete updatedSection[key];
        setConfig({
            ...config,
            [section]: updatedSection
        });
    };

    const handleAddParam = () => {
        const sec = modalSection.trim().toLowerCase();
        const key = modalParamKey.trim().toLowerCase();
        if (!sec || !key) {
            showToast('Section and parameter name are required', true);
            return;
        }
        setConfig({
            ...config,
            [sec]: {
                ...(config[sec] || {}),
                [key]: Number(modalParamVal)
            }
        });
        setShowModal(false);
        setModalSection('');
        setModalParamKey('');
        setModalParamVal(1);
        showToast(`Added '${key}' to '${sec}'`);
    };

    if (loading) {
        return (
            <div className="p-8 text-center text-slate-500">
                <i className="fas fa-circle-notch fa-spin text-2xl mb-2 text-indigo-600"></i>
                <p>Loading Worker Concurrency Configurations...</p>
            </div>
        );
    }

    const sections = Object.keys(config);
    const filteredSections = activeTab === 'all' ? sections : sections.filter(s => s.toLowerCase().includes(activeTab));

    return (
        <>
            <style>{`
                .worker-number-input {
                    color: #000000 !important;
                    background-color: #ffffff !important;
                }
                .worker-number-input::-webkit-input-placeholder {
                    color: #6b7280 !important;
                }
                .worker-number-input:-webkit-autofill,
                .worker-number-input:-webkit-autofill:hover,
                .worker-number-input:-webkit-autofill:focus {
                    -webkit-text-fill-color: #000000 !important;
                    background-color: #ffffff !important;
                }
            `}</style>
            <div className="space-y-6">
            {toast && (
                <div className={`fixed bottom-6 right-6 z-50 px-5 py-3 rounded-xl shadow-2xl text-white font-medium flex items-center gap-3 transition-all ${toast.isError ? 'bg-rose-600' : 'bg-emerald-600'}`}>
                    <i className={`fas ${toast.isError ? 'fa-exclamation-circle' : 'fa-check-circle'}`}></i>
                    <span>{toast.message}</span>
                </div>
            )}

            {/* Header Toolbar */}
            <div className="card border-0 shadow-sm bg-white rounded-2xl p-4 border-l-4 border-emerald-600">
                <div className="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-3">
                    <div>
                        <h5 className="fw-bold mb-1 d-flex align-items-center gap-2 text-slate-800">
                            <i className="fas fa-microchip text-emerald-600"></i> Worker Concurrency Governance
                        </h5>
                        <p className="text-muted small mb-0">Configure download threads, AI processing workers, and task limits across scraper components.</p>
                    </div>
                    <div className="d-flex align-items-center gap-2">
                        <button
                            onClick={() => setShowModal(true)}
                            className="btn btn-slate text-white bg-slate-800 hover:bg-slate-900 rounded-xl px-3 py-2 text-sm font-semibold d-flex align-items-center gap-2"
                        >
                            <i className="fas fa-plus"></i>
                            <span>Add Parameter</span>
                        </button>
                        <button
                            onClick={saveConfig}
                            disabled={saving}
                            className="btn btn-emerald text-white bg-emerald-600 hover:bg-emerald-700 rounded-xl px-4 py-2 text-sm font-semibold shadow-sm d-flex align-items-center gap-2"
                        >
                            <i className={`fas ${saving ? 'fa-spinner fa-spin' : 'fa-floppy-disk'}`}></i>
                            <span>Save Workers</span>
                        </button>
                    </div>
                </div>

                {/* Filter Pills */}
                <div className="d-flex flex-wrap gap-2 mt-4 pt-3 border-top">
                    {['all', 'official', 'portals', 'auxiliary', 'global'].map((tab) => (
                        <button
                            key={tab}
                            onClick={() => setActiveTab(tab)}
                            className={`btn btn-sm rounded-xl px-3 py-1.5 text-xs font-semibold text-capitalize ${activeTab === tab ? 'btn-emerald text-white bg-emerald-600 shadow-sm' : 'btn-light text-slate-700'}`}
                        >
                            {tab === 'all' ? 'All Sections' : tab}
                        </button>
                    ))}
                </div>
            </div>

            {/* Sections Cards Grid */}
            <div className="row g-4">
                {filteredSections.map((sectionName) => {
                    const sectionParams = config[sectionName] || {};
                    const keys = Object.keys(sectionParams);

                    return (
                        <div key={sectionName} className="col-md-6 col-lg-4">
                            <div className="card border-0 shadow-sm rounded-2xl h-100 bg-white hover:shadow-md transition-all">
                                <div className="card-header bg-slate-50 border-bottom-0 rounded-t-2xl py-3 px-4 d-flex align-items-center justify-content-between">
                                    <div className="d-flex align-items-center gap-2">
                                        <i className="fas fa-cogs text-emerald-600"></i>
                                        <h6 className="fw-bold mb-0 text-slate-800 text-capitalize tracking-wide">{sectionName.replace(/_/g, ' ')}</h6>
                                    </div>
                                    <button
                                        onClick={() => deleteSection(sectionName)}
                                        className="btn btn-sm btn-light border-0 text-rose-500 hover:text-rose-700 p-1"
                                        title="Delete Section"
                                    >
                                        <i className="fas fa-trash-alt text-xs"></i>
                                    </button>
                                </div>

                                <div className="card-body p-4 space-y-3">
                                    {keys.length === 0 ? (
                                        <p className="text-muted text-xs italic mb-0">No parameters defined.</p>
                                    ) : (
                                        keys.map((paramKey) => (
                                            <div key={paramKey} className="d-flex align-items-center justify-content-between gap-2 p-2 bg-slate-50 rounded-xl border border-slate-100">
                                                <span className="text-xs text-slate-700 fw-medium truncate" style={{ maxWidth: '60%' }}>
                                                    {paramKey.replace(/_/g, ' ')}
                                                </span>
                                                <div className="d-flex align-items-center gap-2">
                                                    <input
                                                        type="number"
                                                        min="0"
                                                        value={sectionParams[paramKey]}
                                                        onChange={(e) => handleParamChange(sectionName, paramKey, parseInt(e.target.value) || 0)}
                                                        className="form-control form-control-sm text-center rounded-lg font-mono text-xs border-slate-200 fw-bold worker-number-input"
                                                        style={{ width: '64px' }}
                                                    />
                                                    <button
                                                        onClick={() => handleDeleteParam(sectionName, paramKey)}
                                                        className="text-slate-400 hover:text-rose-600 border-0 bg-transparent text-xs"
                                                    >
                                                        <i className="fas fa-times"></i>
                                                    </button>
                                                </div>
                                            </div>
                                        ))
                                    )}
                                </div>
                            </div>
                        </div>
                    );
                })}
            </div>

            {/* Add Parameter Modal */}
            {showModal && (
                <div className="fixed inset-0 bg-slate-900/40 backdrop-blur-sm z-50 flex items-center justify-center p-4">
                    <div className="bg-white rounded-2xl shadow-2xl border-0 max-w-md w-full p-6 space-y-4">
                        <div className="d-flex align-items-center justify-content-between border-bottom pb-3">
                            <h6 className="fw-bold text-slate-900 mb-0">Add Worker Parameter</h6>
                            <button onClick={() => setShowModal(false)} className="btn-close"></button>
                        </div>
                        <div className="space-y-3">
                            <div>
                                <label className="form-label text-xs fw-bold text-slate-700">Section Name</label>
                                <input
                                    type="text"
                                    placeholder="e.g. Official or Portals"
                                    value={modalSection}
                                    onChange={(e) => setModalSection(e.target.value)}
                                    className="form-control form-control-sm rounded-xl text-black"
                                />
                            </div>
                            <div>
                                <label className="form-label text-xs fw-bold text-slate-700">Parameter Key</label>
                                <input
                                    type="text"
                                    placeholder="e.g. Download Threads"
                                    value={modalParamKey}
                                    onChange={(e) => setModalParamKey(e.target.value)}
                                    className="form-control form-control-sm rounded-xl text-black"
                                />
                            </div>
                            <div>
                                <label className="form-label text-xs fw-bold text-slate-700">Initial Value</label>
                                <input
                                    type="number"
                                    min="0"
                                    value={modalParamVal}
                                    onChange={(e) => setModalParamVal(parseInt(e.target.value) || 0)}
                                    className="form-control form-control-sm rounded-xl font-mono text-black"
                                />
                            </div>
                        </div>
                        <div className="d-flex justify-content-end gap-2 pt-3 border-top">
                            <button onClick={() => setShowModal(false)} className="btn btn-sm btn-light rounded-xl px-3 font-semibold">
                                Cancel
                            </button>
                            <button onClick={handleAddParam} className="btn btn-sm btn-emerald text-white bg-emerald-600 rounded-xl px-4 font-semibold">
                                Add Parameter
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
        </>
    );
}
