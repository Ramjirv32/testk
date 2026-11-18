'use client';

import { useState } from 'react';
import ModelsConfig from './ModelsConfig';
import WorkersConfig from './WorkersConfig';
import CrawlerConfig from './CrawlerConfig';
import SettingsEditor from './SettingsEditor';

interface ConfigDashboardProps {
    initialTab?: 'llm' | 'workers' | 'crawler' | 'settings';
}

export default function ConfigManagementDashboard({ initialTab = 'llm' }: ConfigDashboardProps) {
    const [activeTab, setActiveTab] = useState<'llm' | 'workers' | 'crawler' | 'settings'>(initialTab);

    return (
        <div className="space-y-6">
            {/* Top Navigation Bar */}
            <div className="card border-0 shadow-sm bg-white rounded-2xl p-4">
                <div className="d-flex flex-column flex-md-row align-items-md-center justify-content-between gap-3">
                    <div>
                        <h4 className="fw-bold text-slate-900 mb-1 d-flex align-items-center gap-2">
                            <i className="fas fa-sliders-h text-indigo-600"></i> Configuration & System Governance
                        </h4>
                        <p className="text-muted small mb-0">Manage AI model pools, worker concurrency, crawler directives, and environment settings across all scrapers.</p>
                    </div>

                    {/* Navigation Tabs */}
                    <div className="d-flex flex-wrap gap-2 p-1.5 bg-slate-100 rounded-xl">
                        <button
                            onClick={() => setActiveTab('llm')}
                            className={`btn btn-sm rounded-lg font-semibold px-3 py-2 d-flex align-items-center gap-2 ${activeTab === 'llm' ? 'btn-indigo text-white bg-indigo-600 shadow-sm' : 'btn-light text-slate-700'}`}
                        >
                            <i className="fas fa-brain"></i>
                            <span>AI Models (LLM)</span>
                        </button>
                        <button
                            onClick={() => setActiveTab('workers')}
                            className={`btn btn-sm rounded-lg font-semibold px-3 py-2 d-flex align-items-center gap-2 ${activeTab === 'workers' ? 'btn-emerald text-white bg-emerald-600 shadow-sm' : 'btn-light text-slate-700'}`}
                        >
                            <i className="fas fa-microchip"></i>
                            <span>Workers & Concurrency</span>
                        </button>
                        <button
                            onClick={() => setActiveTab('crawler')}
                            className={`btn btn-sm rounded-lg font-semibold px-3 py-2 d-flex align-items-center gap-2 ${activeTab === 'crawler' ? 'btn-sky text-white bg-sky-600 shadow-sm' : 'btn-light text-slate-700'}`}
                        >
                            <i className="fas fa-spider"></i>
                            <span>Crawler Directives</span>
                        </button>
                        <button
                            onClick={() => setActiveTab('settings')}
                            className={`btn btn-sm rounded-lg font-semibold px-3 py-2 d-flex align-items-center gap-2 ${activeTab === 'settings' ? 'btn-purple text-white bg-purple-600 shadow-sm' : 'btn-light text-slate-700'}`}
                        >
                            <i className="fas fa-cogs"></i>
                            <span>Settings.py & .env</span>
                        </button>
                    </div>
                </div>
            </div>

            {/* Active Tab View */}
            <div>
                {activeTab === 'llm' && <ModelsConfig />}
                {activeTab === 'workers' && <WorkersConfig />}
                {activeTab === 'crawler' && <CrawlerConfig />}
                {activeTab === 'settings' && <SettingsEditor />}
            </div>
        </div>
    );
}
