'use client';

import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import { SCRAPER_API_URL } from '@/lib/config';
import { get, post } from '@/lib/fetch-wrapper';

interface CrawlerModeConfig {
    max_depth: number;
    max_subportals: number;
    search_suffix: string;
    filter_keywords: string[];
    include_directives: string[];
    exclude_directives: string[];
}

type CrawlerConfigMap = Record<string, CrawlerModeConfig>;

const defaultCrawlerConfig = (): CrawlerModeConfig => ({
    max_depth: 3,
    max_subportals: 10,
    search_suffix: '',
    filter_keywords: [],
    include_directives: [],
    exclude_directives: [],
});

const normalizeCrawlerConfig = (value: unknown): CrawlerModeConfig => {
    const config = value && typeof value === 'object' ? value as Record<string, unknown> : {};
    const strings = (candidate: unknown) => Array.isArray(candidate)
        ? candidate.filter((item): item is string => typeof item === 'string')
        : [];
    return {
        max_depth: typeof config.max_depth === 'number' ? config.max_depth : 3,
        max_subportals: typeof config.max_subportals === 'number' ? config.max_subportals : 10,
        search_suffix: typeof config.search_suffix === 'string' ? config.search_suffix : '',
        filter_keywords: strings(config.filter_keywords),
        include_directives: strings(config.include_directives),
        exclude_directives: strings(config.exclude_directives),
    };
};

const normalizeCrawlerConfigs = (value: unknown): CrawlerConfigMap => {
    const payload = value && typeof value === 'object' ? value as Record<string, unknown> : {};
    const rawConfigs = payload.configs ?? payload.data ?? payload;
    if (!rawConfigs || typeof rawConfigs !== 'object' || Array.isArray(rawConfigs)) return {};
    return Object.fromEntries(
        Object.entries(rawConfigs).map(([mode, config]) => [mode, normalizeCrawlerConfig(config)])
    );
};

export default function CrawlerConfig() {
    const { token } = useAuth();
    const [configs, setConfigs] = useState<CrawlerConfigMap>({
        ug: { max_depth: 3, max_subportals: 15, search_suffix: 'undergraduate courses', filter_keywords: ['undergraduate', 'bachelor', 'bsc'], include_directives: ['program', 'degree'], exclude_directives: ['pdf', 'login'] },
        pg: { max_depth: 3, max_subportals: 15, search_suffix: 'postgraduate courses', filter_keywords: ['postgraduate', 'master', 'msc'], include_directives: ['program', 'master'], exclude_directives: ['pdf'] },
        phd: { max_depth: 3, max_subportals: 10, search_suffix: 'doctoral phd programs', filter_keywords: ['phd', 'doctoral', 'doctorate'], include_directives: ['research', 'phd'], exclude_directives: ['login'] },
    });
    const [loading, setLoading] = useState(true);
    const [saving, setSaving] = useState(false);
    const [selectedMode, setSelectedMode] = useState<string>('ug');
    const [toast, setToast] = useState<{ message: string; isError?: boolean } | null>(null);

    // Form inputs for keywords / directives
    const [newKeyword, setNewKeyword] = useState('');
    const [newInclude, setNewInclude] = useState('');
    const [newExclude, setNewExclude] = useState('');
    const [newModeName, setNewModeName] = useState('');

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
            const res = await get<CrawlerConfigMap>(`${SCRAPER_API_URL}/api/crawler-configs`, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                const normalized = normalizeCrawlerConfigs(res.data);
                setConfigs(normalized);
                const keys = Object.keys(normalized);
                if (keys.length > 0 && !keys.includes(selectedMode)) {
                    setSelectedMode(keys[0]);
                }
            } else {
                showToast(res.error || 'Failed to load crawler configurations', true);
            }
        } catch {
            showToast('Loaded default local crawler configurations');
        } finally {
            setLoading(false);
        }
    };

    const saveConfig = async () => {
        setSaving(true);
        try {
            const activeToken = token || (typeof window !== 'undefined' ? localStorage.getItem('token') : '');
            const res = await post(`${SCRAPER_API_URL}/api/crawler-configs/save`, configs, {
                headers: { 'Authorization': `Bearer ${activeToken}` }
            });
            if (res.ok) {
                showToast('Crawler configurations saved successfully!');
            } else {
                showToast(res.error || 'Failed to save crawler settings', true);
            }
        } catch {
            showToast('Error saving crawler configurations', true);
        } finally {
            setSaving(false);
        }
    };

    const handleModeChange = (field: keyof CrawlerModeConfig, val: any) => {
        const current = normalizeCrawlerConfig(configs[selectedMode]);
        setConfigs({
            ...configs,
            [selectedMode]: {
                ...current,
                [field]: val
            }
        });
    };

    const addKeyword = () => {
        const kw = newKeyword.trim().toLowerCase();
        if (!kw) return;
        const current = Array.isArray(currentModeConfig.filter_keywords) ? currentModeConfig.filter_keywords : [];
        if (!current.includes(kw)) {
            handleModeChange('filter_keywords', [...current, kw]);
        }
        setNewKeyword('');
    };

    const removeKeyword = (kw: string) => {
        const current = Array.isArray(currentModeConfig.filter_keywords) ? currentModeConfig.filter_keywords : [];
        handleModeChange('filter_keywords', current.filter(k => k !== kw));
    };

    const addInclude = () => {
        const inc = newInclude.trim().toLowerCase();
        if (!inc) return;
        const current = Array.isArray(currentModeConfig.include_directives) ? currentModeConfig.include_directives : [];
        if (!current.includes(inc)) {
            handleModeChange('include_directives', [...current, inc]);
        }
        setNewInclude('');
    };

    const removeInclude = (inc: string) => {
        const current = Array.isArray(currentModeConfig.include_directives) ? currentModeConfig.include_directives : [];
        handleModeChange('include_directives', current.filter(i => i !== inc));
    };

    const addExclude = () => {
        const exc = newExclude.trim().toLowerCase();
        if (!exc) return;
        const current = Array.isArray(currentModeConfig.exclude_directives) ? currentModeConfig.exclude_directives : [];
        if (!current.includes(exc)) {
            handleModeChange('exclude_directives', [...current, exc]);
        }
        setNewExclude('');
    };

    const removeExclude = (exc: string) => {
        const current = Array.isArray(currentModeConfig.exclude_directives) ? currentModeConfig.exclude_directives : [];
        handleModeChange('exclude_directives', current.filter(e => e !== exc));
    };

    const addNewMode = () => {
        const mode = newModeName.trim().toLowerCase();
        if (!mode) return;
        if (configs[mode]) {
            showToast('Crawler mode already exists', true);
            return;
        }
        setConfigs({
            ...configs,
            [mode]: {
                max_depth: 3,
                max_subportals: 10,
                search_suffix: `${mode} university pages`,
                filter_keywords: [mode],
                include_directives: [],
                exclude_directives: ['pdf', 'login']
            }
        });
        setSelectedMode(mode);
        setNewModeName('');
        showToast(`Added new crawler mode '${mode}'`);
    };

    const deleteMode = (mode: string) => {
        if (!confirm(`Are you sure you want to delete crawler mode '${mode}'?`)) return;
        const updated = { ...configs };
        delete updated[mode];
        setConfigs(updated);
        const keys = Object.keys(updated);
        if (keys.length > 0) setSelectedMode(keys[0]);
        showToast(`Deleted crawler mode '${mode}'`);
    };

    if (loading) {
        return (
            <div className="p-8 text-center text-slate-500">
                <i className="fas fa-circle-notch fa-spin text-2xl mb-2 text-indigo-600"></i>
                <p>Loading Official Crawler Governance Configurations...</p>
            </div>
        );
    }

    const currentModeConfig = normalizeCrawlerConfig(configs[selectedMode] ?? defaultCrawlerConfig());
    const filterKeywords = currentModeConfig.filter_keywords;
    const includeDirectives = currentModeConfig.include_directives;
    const excludeDirectives = currentModeConfig.exclude_directives;

    return (
        <div className="space-y-6">
            {toast && (
                <div className={`fixed bottom-6 right-6 z-50 px-5 py-3 rounded-xl shadow-2xl text-white font-medium flex items-center gap-3 transition-all ${toast.isError ? 'bg-rose-600' : 'bg-emerald-600'}`}>
                    <i className={`fas ${toast.isError ? 'fa-exclamation-circle' : 'fa-check-circle'}`}></i>
                    <span>{toast.message}</span>
                </div>
            )}

            {/* Top Bar */}
            <div className="card border-0 shadow-sm bg-white rounded-2xl p-4 border-l-4 border-sky-600">
                <div className="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-3">
                    <div>
                        <h5 className="fw-bold mb-1 d-flex align-items-center gap-2 text-slate-800">
                            <i className="fas fa-spider text-sky-600"></i> Official Crawler Directives Governance
                        </h5>
                        <p className="text-muted small mb-0">Manage crawl depth limits, page link limits, and keyword filtering rules per scraper mode.</p>
                    </div>
                    <div className="d-flex align-items-center gap-2">
                        <button
                            onClick={saveConfig}
                            disabled={saving}
                            className="btn btn-sky text-white bg-sky-600 hover:bg-sky-700 rounded-xl px-4 py-2 text-sm font-semibold shadow-sm d-flex align-items-center gap-2"
                        >
                            <i className={`fas ${saving ? 'fa-spinner fa-spin' : 'fa-floppy-disk'}`}></i>
                            <span>Save Crawler Config</span>
                        </button>
                    </div>
                </div>

                {/* Mode Selector Tabs */}
                <div className="d-flex flex-wrap align-items-center justify-content-between gap-2 mt-4 pt-3 border-top">
                    <div className="d-flex flex-wrap gap-2">
                        {Object.keys(configs).map((mode) => (
                            <button
                                key={mode}
                                onClick={() => setSelectedMode(mode)}
                                className={`btn btn-sm rounded-xl px-3 py-1.5 text-xs font-semibold text-uppercase font-mono ${selectedMode === mode ? 'btn-sky text-white bg-sky-600 shadow-sm' : 'btn-light text-slate-700'}`}
                            >
                                {mode}
                            </button>
                        ))}
                    </div>
                    <div className="d-flex align-items-center gap-2">
                        <input
                            type="text"
                            placeholder="New mode name (e.g. alumni)..."
                            value={newModeName}
                            onChange={(e) => setNewModeName(e.target.value)}
                            className="form-control form-control-sm rounded-xl text-xs text-black"
                            style={{ width: '180px' }}
                        />
                        <button onClick={addNewMode} className="btn btn-sm btn-slate text-white bg-slate-800 rounded-xl text-xs font-semibold px-3 py-1.5">
                            + Add Mode
                        </button>
                    </div>
                </div>
            </div>

            {/* Active Mode Form Panel */}
            <div className="card border-0 shadow-sm rounded-2xl bg-white p-5">
                <div className="d-flex align-items-center justify-content-between pb-4 border-bottom mb-4">
                    <div className="d-flex align-items-center gap-3">
                        <span className="badge bg-sky-100 text-sky-800 rounded-xl px-3 py-2 font-mono text-sm fw-bold text-uppercase">
                            {selectedMode} Mode
                        </span>
                        <span className="text-muted text-sm">Editing rules and link discovery directives for <strong className="text-slate-800">{selectedMode}</strong> mode.</span>
                    </div>
                    {Object.keys(configs).length > 1 && (
                        <button onClick={() => deleteMode(selectedMode)} className="btn btn-sm btn-outline-danger rounded-xl text-xs px-3">
                            <i className="fas fa-trash-alt me-1"></i> Delete Mode
                        </button>
                    )}
                </div>

                <div className="row g-4">
                    {/* Basic Parameters */}
                    <div className="col-md-6">
                        <label className="form-label text-xs fw-bold text-slate-700">Maximum Page Depth</label>
                        <input
                            type="number"
                            min="1"
                            max="10"
                            value={currentModeConfig.max_depth}
                            onChange={(e) => handleModeChange('max_depth', parseInt(e.target.value) || 1)}
                            className="form-control form-control-sm rounded-xl font-mono text-black"
                        />
                    </div>
                    <div className="col-md-6">
                        <label className="form-label text-xs fw-bold text-slate-700">Maximum Links to Follow</label>
                        <input
                            type="number"
                            min="1"
                            max="100"
                            value={currentModeConfig.max_subportals}
                            onChange={(e) => handleModeChange('max_subportals', parseInt(e.target.value) || 1)}
                            className="form-control form-control-sm rounded-xl font-mono text-black"
                        />
                    </div>
                    <div className="col-12">
                        <label className="form-label text-xs fw-bold text-slate-700">Search Keywords</label>
                        <input
                            type="text"
                            value={currentModeConfig.search_suffix}
                            onChange={(e) => handleModeChange('search_suffix', e.target.value)}
                            className="form-control form-control-sm rounded-xl font-mono text-black"
                            placeholder="e.g. undergraduate degree programs"
                        />
                    </div>

                    {/* Filter Keywords */}
                    <div className="col-12">
                        <label className="form-label text-xs fw-bold text-slate-700">Required Keywords (Must Match)</label>
                        <div className="d-flex align-items-center gap-2 mb-2">
                            <input
                                type="text"
                                placeholder="Add filter keyword..."
                                value={newKeyword}
                                onChange={(e) => setNewKeyword(e.target.value)}
                                className="form-control form-control-sm rounded-xl text-xs text-black"
                            />
                            <button onClick={addKeyword} className="btn btn-sm btn-sky text-white bg-sky-600 rounded-xl px-3 text-xs font-semibold">
                                Add
                            </button>
                        </div>
                        <div className="d-flex flex-wrap gap-2 p-2 bg-slate-50 rounded-xl border border-slate-100 min-h-12">
                            {filterKeywords.map((kw) => (
                                <span key={kw} className="badge bg-white text-slate-800 border border-slate-200 rounded-lg px-2.5 py-1 text-xs d-inline-flex align-items-center gap-1.5 font-mono">
                                    {kw}
                                    <button onClick={() => removeKeyword(kw)} className="text-slate-400 hover:text-rose-600 border-0 bg-transparent ms-1" style={{ fontSize: '10px' }}>
                                        <i className="fas fa-times"></i>
                                    </button>
                                </span>
                            ))}
                        </div>
                    </div>

                    {/* Include Directives */}
                    <div className="col-md-6">
                        <label className="form-label text-xs fw-bold text-emerald-700">Include Patterns (URL Must Contain)</label>
                        <div className="d-flex align-items-center gap-2 mb-2">
                            <input
                                type="text"
                                placeholder="Add include rule..."
                                value={newInclude}
                                onChange={(e) => setNewInclude(e.target.value)}
                                className="form-control form-control-sm rounded-xl text-xs text-black"
                            />
                            <button onClick={addInclude} className="btn btn-sm btn-emerald text-white bg-emerald-600 rounded-xl px-3 text-xs font-semibold">
                                Add
                            </button>
                        </div>
                        <div className="d-flex flex-wrap gap-2 p-2 bg-emerald-50/50 rounded-xl border border-emerald-100 min-h-12">
                            {includeDirectives.map((inc) => (
                                <span key={inc} className="badge bg-white text-emerald-800 border border-emerald-200 rounded-lg px-2.5 py-1 text-xs d-inline-flex align-items-center gap-1.5 font-mono">
                                    {inc}
                                    <button onClick={() => removeInclude(inc)} className="text-emerald-400 hover:text-rose-600 border-0 bg-transparent ms-1" style={{ fontSize: '10px' }}>
                                        <i className="fas fa-times"></i>
                                    </button>
                                </span>
                            ))}
                        </div>
                    </div>

                    {/* Exclude Directives */}
                    <div className="col-md-6">
                        <label className="form-label text-xs fw-bold text-rose-700">Exclude Patterns (Skip URLs)</label>
                        <div className="d-flex align-items-center gap-2 mb-2">
                            <input
                                type="text"
                                placeholder="Add exclude rule..."
                                value={newExclude}
                                onChange={(e) => setNewExclude(e.target.value)}
                                className="form-control form-control-sm rounded-xl text-xs text-black"
                            />
                            <button onClick={addExclude} className="btn btn-sm btn-rose text-white bg-rose-600 rounded-xl px-3 text-xs font-semibold">
                                Add
                            </button>
                        </div>
                        <div className="d-flex flex-wrap gap-2 p-2 bg-rose-50/50 rounded-xl border border-rose-100 min-h-12">
                            {excludeDirectives.map((exc) => (
                                <span key={exc} className="badge bg-white text-rose-800 border border-rose-200 rounded-lg px-2.5 py-1 text-xs d-inline-flex align-items-center gap-1.5 font-mono">
                                    {exc}
                                    <button onClick={() => removeExclude(exc)} className="text-rose-400 hover:text-rose-600 border-0 bg-transparent ms-1" style={{ fontSize: '10px' }}>
                                        <i className="fas fa-times"></i>
                                    </button>
                                </span>
                            ))}
                        </div>
                    </div>
                </div>
            </div>
        </div>
    );
}
