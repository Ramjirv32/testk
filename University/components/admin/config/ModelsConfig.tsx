'use client';

import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import { SCRAPER_API_URL } from '@/lib/config';
import { get, post } from '@/lib/fetch-wrapper';

interface LLMConfig {
    pipeline: string[];
    bedrock_enabled: boolean;
    google_enabled: boolean;
    bedrock_regions: string[];
    google_regions: string[];
    bedrock_models: Record<string, boolean>;
    google_models: string[];
}

export default function ModelsConfig() {
    const { token } = useAuth();
    const [config, setConfig] = useState<LLMConfig>({
        pipeline: ['bedrock', 'google'],
        bedrock_enabled: true,
        google_enabled: true,
        bedrock_regions: ['ap-south-1', 'us-east-1', 'us-east-2', 'us-west-2'],
        google_regions: ['us-central1', 'asia-south1', 'europe-west1'],
        bedrock_models: {},
        google_models: []
    });
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [toast, setToast] = useState<{ message: string; isError?: boolean } | null>(null);

    // Form inputs
    const [newBedrockRegion, setNewBedrockRegion] = useState('');
    const [newGoogleRegion, setNewGoogleRegion] = useState('');
    const [newBedrockModel, setNewBedrockModel] = useState('');
    const [newGoogleModel, setNewGoogleModel] = useState('');
    const [bedrockSearchFilter, setBedrockSearchFilter] = useState('');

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
            const res = await get<any>(`${SCRAPER_API_URL}/api/admin/models`, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                const payload = res.data;
                const modelConfig = (payload as any)?.data ?? (payload as any)?.config ?? payload ?? {};
                const normalizedConfig: LLMConfig = {
                    pipeline: Array.isArray(modelConfig.pipeline) ? modelConfig.pipeline : ['bedrock', 'google'],
                    bedrock_enabled: Boolean(modelConfig.bedrock_enabled ?? true),
                    google_enabled: Boolean(modelConfig.google_enabled ?? true),
                    bedrock_regions: Array.isArray(modelConfig.bedrock_regions) ? modelConfig.bedrock_regions : [],
                    google_regions: Array.isArray(modelConfig.google_regions) ? modelConfig.google_regions : [],
                    bedrock_models: modelConfig.bedrock_models && typeof modelConfig.bedrock_models === 'object' ? modelConfig.bedrock_models : {},
                    google_models: Array.isArray(modelConfig.google_models) ? modelConfig.google_models : []
                };
                setConfig(normalizedConfig);
            } else {
                showToast(`Error ${res.status || ''}: ${res.error || 'Failed to load LLM configurations'}`, true);
            }
        } catch {
            showToast('Connection error loading LLM config', true);
        } finally {
            setLoading(false);
        }
    };

    const saveConfig = async () => {
        setSaving(true);
        try {
            const activeToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
            const res = await post(`${SCRAPER_API_URL}/api/admin/models/save`, config, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                showToast('AI Models and Pipeline configuration saved successfully!');
            } else {
                showToast(res.error || 'Failed to save configuration', true);
            }
        } catch {
            showToast('Error saving configuration', true);
        } finally {
            setSaving(false);
        }
    };

    const fetchLiveModels = async () => {
        showToast('Fetching live AWS & Google models...');
        try {
            const activeToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
            const res = await get(`${SCRAPER_API_URL}/api/admin/models/fetch-live`, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok && res.data) {
                fetchConfig();
                showToast('Live models refreshed successfully!');
            }
        } catch {
            showToast('Failed to fetch live models', true);
        }
    };

    // Region handlers
    const addBedrockRegion = () => {
        const reg = newBedrockRegion.trim().toLowerCase();
        if (!reg) return;
        if (config.bedrock_regions.includes(reg)) {
            showToast('Region already exists', true);
            return;
        }
        setConfig({ ...config, bedrock_regions: [...config.bedrock_regions, reg] });
        setNewBedrockRegion('');
    };

    const removeBedrockRegion = (reg: string) => {
        setConfig({ ...config, bedrock_regions: config.bedrock_regions.filter(r => r !== reg) });
    };

    const addGoogleRegion = () => {
        const reg = newGoogleRegion.trim().toLowerCase();
        if (!reg) return;
        if (config.google_regions.includes(reg)) {
            showToast('Region already exists', true);
            return;
        }
        setConfig({ ...config, google_regions: [...config.google_regions, reg] });
        setNewGoogleRegion('');
    };

    const removeGoogleRegion = (reg: string) => {
        setConfig({ ...config, google_regions: config.google_regions.filter(r => r !== reg) });
    };

    // Model handlers
    const addBedrockModel = () => {
        const model = newBedrockModel.trim();
        if (!model) return;
        setConfig({
            ...config,
            bedrock_models: { ...config.bedrock_models, [model]: true }
        });
        setNewBedrockModel('');
    };

    const toggleBedrockModel = (model: string) => {
        setConfig({
            ...config,
            bedrock_models: { ...config.bedrock_models, [model]: !config.bedrock_models[model] }
        });
    };

    const deleteBedrockModel = (model: string) => {
        const updated = { ...config.bedrock_models };
        delete updated[model];
        setConfig({ ...config, bedrock_models: updated });
    };

    const addGoogleModel = () => {
        const model = newGoogleModel.trim();
        if (!model) return;
        if (config.google_models.includes(model)) {
            showToast('Model already in precedence list', true);
            return;
        }
        setConfig({ ...config, google_models: [...config.google_models, model] });
        setNewGoogleModel('');
    };

    const moveGoogleModel = (index: number, direction: 'up' | 'down') => {
        const list = [...config.google_models];
        const targetIndex = direction === 'up' ? index - 1 : index + 1;
        if (targetIndex < 0 || targetIndex >= list.length) return;
        const temp = list[index];
        list[index] = list[targetIndex];
        list[targetIndex] = temp;
        setConfig({ ...config, google_models: list });
    };

    const deleteGoogleModel = (model: string) => {
        setConfig({ ...config, google_models: config.google_models.filter(m => m !== model) });
    };

    if (loading) {
        return (
            <div className="p-8 text-center text-slate-500">
                <i className="fas fa-circle-notch fa-spin text-2xl mb-2 text-indigo-600"></i>
                <p>Loading AI Models Governance Configuration...</p>
            </div>
        );
    }

    const filteredBedrockModels = Object.keys(config.bedrock_models).filter(m =>
        m.toLowerCase().includes(bedrockSearchFilter.toLowerCase())
    );

    return (
        <div className="space-y-6">
            {toast && (
                <div className={`fixed bottom-6 right-6 z-50 px-5 py-3 rounded-xl shadow-2xl text-white font-medium flex items-center gap-3 transition-all ${toast.isError ? 'bg-rose-600' : 'bg-emerald-600'}`}>
                    <i className={`fas ${toast.isError ? 'fa-exclamation-circle' : 'fa-check-circle'}`}></i>
                    <span>{toast.message}</span>
                </div>
            )}

            {/* Pipeline Priority Control Banner */}
            <div className="card border-0 shadow-sm bg-white rounded-2xl p-5 border-l-4 border-indigo-600">
                <div className="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-3">
                    <div>
                        <h5 className="fw-bold mb-1 d-flex align-items-center gap-2 text-slate-800">
                            <i className="fas fa-layer-group text-indigo-600"></i> Active LLM Pipeline Precedence
                        </h5>
                        <p className="text-muted small mb-0">Choose which AI provider to use first and set up automatic backup if the primary fails.</p>
                    </div>
                    <div className="d-flex align-items-center gap-3">
                        <span className="text-muted small fw-semibold">Primary Provider:</span>
                        <div className="btn-group p-1 bg-slate-100 rounded-xl">
                            <button
                                onClick={() => setConfig({ ...config, pipeline: ['bedrock', 'google'] })}
                                className={`btn btn-sm rounded-lg font-semibold px-3 ${config.pipeline[0] === 'bedrock' ? 'btn-indigo shadow-sm text-white bg-indigo-600' : 'btn-light text-slate-700'}`}
                            >
                                AWS Bedrock First
                            </button>
                            <button
                                onClick={() => setConfig({ ...config, pipeline: ['google', 'bedrock'] })}
                                className={`btn btn-sm rounded-lg font-semibold px-3 ${config.pipeline[0] === 'google' ? 'btn-sky shadow-sm text-white bg-sky-600' : 'btn-light text-slate-700'}`}
                            >
                                Google Gemini First
                            </button>
                        </div>
                        <button
                            onClick={saveConfig}
                            disabled={saving}
                            className="btn btn-indigo text-white px-4 py-2 rounded-xl fw-semibold shadow-sm d-flex align-items-center gap-2 bg-indigo-600 hover:bg-indigo-700"
                        >
                            <i className={`fas ${saving ? 'fa-spinner fa-spin' : 'fa-floppy-disk'}`}></i>
                            <span>Save Models</span>
                        </button>
                    </div>
                </div>
            </div>

            {/* Grid: Amazon Bedrock & Google Gemini */}
            <div className="row g-4">
                {/* 1. Amazon Bedrock Card */}
                <div className="col-lg-6">
                    <div className="card border-0 shadow-sm rounded-2xl h-100">
                        <div className="card-body p-4">
                            {/* Card Header */}
                            <div className="d-flex align-items-center justify-content-between pb-3 border-bottom">
                                <div className="d-flex align-items-center gap-3">
                                    <div className="w-10 h-10 rounded-xl bg-amber-50 border border-amber-200 d-flex align-items-center justify-content-center text-amber-600">
                                        <i className="fab fa-aws text-xl"></i>
                                    </div>
                                    <div>
                                        <h6 className="fw-bold mb-0 text-slate-900">Amazon Bedrock (Mantle)</h6>
                                        <small className="text-muted">AWS AI Models & Processing Endpoints</small>
                                    </div>
                                </div>
                                <div className="form-check form-switch">
                                    <input
                                        className="form-check-input h-6 w-11 cursor-pointer"
                                        type="checkbox"
                                        checked={config.bedrock_enabled}
                                        onChange={(e) => setConfig({ ...config, bedrock_enabled: e.target.checked })}
                                    />
                                </div>
                            </div>

                            {/* Active AWS Regions */}
                            <div className="mt-4">
                                <div className="d-flex align-items-center justify-content-between mb-2">
                                    <label className="form-label small fw-bold text-slate-700 mb-0 d-flex align-items-center gap-2">
                                        <i className="fas fa-globe text-amber-500"></i> AWS Server Regions
                                    </label>
                                    <div className="d-flex align-items-center gap-2">
                                        <input
                                            type="text"
                                            placeholder="e.g. ap-south-1"
                                            value={newBedrockRegion}
                                            onChange={(e) => setNewBedrockRegion(e.target.value)}
                                            className="form-control form-control-sm rounded-lg border-slate-200 text-xs text-black"
                                            style={{ width: '130px' }}
                                        />
                                        <button onClick={addBedrockRegion} className="btn btn-sm btn-amber text-white bg-amber-600 rounded-lg text-xs font-semibold px-2 py-1">
                                            + Add
                                        </button>
                                    </div>
                                </div>
                                <div className="d-flex flex-wrap gap-2 py-1">
                                    {config.bedrock_regions.map((reg) => (
                                        <span key={reg} className="badge bg-amber-50 text-amber-800 border border-amber-200 rounded-lg px-2.5 py-1 text-xs d-inline-flex align-items-center gap-1.5 font-mono">
                                            {reg}
                                            <button onClick={() => removeBedrockRegion(reg)} className="btn-close btn-close-white ms-1" style={{ fontSize: '8px' }}></button>
                                        </span>
                                    ))}
                                </div>
                            </div>

                            {/* Search & Actions */}
                            <div className="mt-4 p-3 bg-slate-50 rounded-xl border border-slate-200">
                                <div className="d-flex align-items-center justify-content-between gap-2 mb-2">
                                    <button onClick={fetchLiveModels} className="btn btn-sm btn-outline-amber text-amber-700 border-amber-300 rounded-lg text-xs font-semibold">
                                        <i className="fas fa-sync-alt me-1"></i> Fetch Live Models
                                    </button>
                                    <input
                                        type="text"
                                        placeholder="Search model ID..."
                                        value={bedrockSearchFilter}
                                        onChange={(e) => setBedrockSearchFilter(e.target.value)}
                                        className="form-control form-control-sm rounded-lg text-xs w-48 text-black"
                                    />
                                </div>
                                <div className="d-flex align-items-center gap-2">
                                    <input
                                        type="text"
                                        placeholder="Add custom model ID..."
                                        value={newBedrockModel}
                                        onChange={(e) => setNewBedrockModel(e.target.value)}
                                        className="form-control form-control-sm rounded-lg text-xs font-mono text-black"
                                    />
                                    <button onClick={addBedrockModel} className="btn btn-sm btn-slate text-white bg-slate-800 rounded-lg text-xs font-semibold px-3">
                                        Add
                                    </button>
                                </div>
                            </div>

                            {/* Models Container */}
                            <div className="mt-4">
                                <div className="d-flex align-items-center justify-content-between small text-muted mb-2 font-semibold">
                                    <span>Model ID ({filteredBedrockModels.length} models)</span>
                                    <span>Enabled</span>
                                </div>
                                <div className="space-y-2">
                                    {filteredBedrockModels.map((model) => (
                                        <div key={model} className="d-flex align-items-center justify-content-between p-2.5 rounded-xl border border-slate-100 bg-white hover:bg-slate-50">
                                            <span className="text-xs font-mono text-slate-800 truncate" style={{ maxWidth: '75%' }}>{model}</span>
                                            <div className="d-flex align-items-center gap-2">
                                                <input
                                                    type="checkbox"
                                                    checked={config.bedrock_models[model]}
                                                    onChange={() => toggleBedrockModel(model)}
                                                    className="form-check-input cursor-pointer"
                                                />
                                                <button onClick={() => deleteBedrockModel(model)} className="text-rose-500 hover:text-rose-700 text-xs px-1 border-0 bg-transparent">
                                                    <i className="fas fa-trash-alt"></i>
                                                </button>
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            </div>
                        </div>
                    </div>
                </div>

                {/* 2. Google Gemini & Vertex AI Card */}
                <div className="col-lg-6">
                    <div className="card border-0 shadow-sm rounded-2xl h-100">
                        <div className="card-body p-4">
                            {/* Card Header */}
                            <div className="d-flex align-items-center justify-content-between pb-3 border-bottom">
                                <div className="d-flex align-items-center gap-3">
                                    <div className="w-10 h-10 rounded-xl bg-sky-50 border border-sky-200 d-flex align-items-center justify-content-center text-sky-600">
                                        <i className="fab fa-google text-xl"></i>
                                    </div>
                                    <div>
                                        <h6 className="fw-bold mb-0 text-slate-900">Google Gemini & Vertex AI</h6>
                                        <small className="text-muted">Google AI Models & Fast Processing Pool</small>
                                    </div>
                                </div>
                                <div className="form-check form-switch">
                                    <input
                                        className="form-check-input h-6 w-11 cursor-pointer"
                                        type="checkbox"
                                        checked={config.google_enabled}
                                        onChange={(e) => setConfig({ ...config, google_enabled: e.target.checked })}
                                    />
                                </div>
                            </div>

                            {/* Active Vertex Regions */}
                            <div className="mt-4">
                                <div className="d-flex align-items-center justify-content-between mb-2">
                                    <label className="form-label small fw-bold text-slate-700 mb-0 d-flex align-items-center gap-2">
                                        <i className="fas fa-server text-sky-500"></i> Google Server Regions
                                    </label>
                                    <div className="d-flex align-items-center gap-2">
                                        <input
                                            type="text"
                                            placeholder="e.g. us-central1"
                                            value={newGoogleRegion}
                                            onChange={(e) => setNewGoogleRegion(e.target.value)}
                                            className="form-control form-control-sm rounded-lg border-slate-200 text-xs text-black"
                                            style={{ width: '130px' }}
                                        />
                                        <button onClick={addGoogleRegion} className="btn btn-sm btn-sky text-white bg-sky-600 rounded-lg text-xs font-semibold px-2 py-1">
                                            + Add
                                        </button>
                                    </div>
                                </div>
                                <div className="d-flex flex-wrap gap-2 py-1">
                                    {config.google_regions.map((reg) => (
                                        <span key={reg} className="badge bg-sky-50 text-sky-800 border border-sky-200 rounded-lg px-2.5 py-1 text-xs d-inline-flex align-items-center gap-1.5 font-mono">
                                            {reg}
                                            <button onClick={() => removeGoogleRegion(reg)} className="btn-close btn-close-white ms-1" style={{ fontSize: '8px' }}></button>
                                        </span>
                                    ))}
                                </div>
                            </div>

                            {/* Add Model Control */}
                            <div className="mt-4 p-3 bg-slate-50 rounded-xl border border-slate-200">
                                <small className="text-muted font-semibold d-block mb-2">Model Priority List (Top = First Choice)</small>
                                <div className="d-flex align-items-center gap-2">
                                    <input
                                        type="text"
                                        placeholder="e.g. gemini-2.5-flash"
                                        value={newGoogleModel}
                                        onChange={(e) => setNewGoogleModel(e.target.value)}
                                        className="form-control form-control-sm rounded-lg text-xs font-mono text-black"
                                    />
                                    <button onClick={addGoogleModel} className="btn btn-sm btn-sky text-white bg-sky-600 rounded-lg text-xs font-semibold px-3">
                                        Add
                                    </button>
                                </div>
                            </div>

                            {/* Prioritized Models List */}
                            <div className="mt-4">
                                <div className="d-flex align-items-center justify-content-between small text-muted mb-2 font-semibold">
                                    <span>Precedence Rank</span>
                                    <span>Actions</span>
                                </div>
                                <div className="space-y-2">
                                    {config.google_models.map((model, idx) => (
                                        <div key={model} className="d-flex align-items-center justify-content-between p-2.5 rounded-xl border border-slate-100 bg-white hover:bg-slate-50">
                                            <div className="d-flex align-items-center gap-2">
                                                <span className="badge bg-slate-100 text-slate-700 rounded-circle text-xs" style={{ width: '22px', height: '22px', display: 'inline-flex', alignItems: 'center', justifyContent: 'center' }}>
                                                    {idx + 1}
                                                </span>
                                                <span className="text-xs font-mono text-slate-800 fw-semibold">{model}</span>
                                            </div>
                                            <div className="d-flex align-items-center gap-1">
                                                <button
                                                    disabled={idx === 0}
                                                    onClick={() => moveGoogleModel(idx, 'up')}
                                                    className="btn btn-sm btn-light border-0 p-1 text-slate-500 hover:text-slate-900 disabled:opacity-30"
                                                >
                                                    <i className="fas fa-chevron-up text-xs"></i>
                                                </button>
                                                <button
                                                    disabled={idx === config.google_models.length - 1}
                                                    onClick={() => moveGoogleModel(idx, 'down')}
                                                    className="btn btn-sm btn-light border-0 p-1 text-slate-500 hover:text-slate-900 disabled:opacity-30"
                                                >
                                                    <i className="fas fa-chevron-down text-xs"></i>
                                                </button>
                                                <button onClick={() => deleteGoogleModel(model)} className="text-rose-500 hover:text-rose-700 text-xs px-1.5 border-0 bg-transparent ms-1">
                                                    <i className="fas fa-trash-alt"></i>
                                                </button>
                                            </div>
                                        </div>
                                    ))}
                                </div>
                            </div>
                        </div>
                    </div>
                </div>
            </div>
        </div>
    );
}
