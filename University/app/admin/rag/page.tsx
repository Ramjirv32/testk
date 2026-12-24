'use client';

import { useCallback, useEffect, useState } from 'react';
import AdminLayout from '@/components/admin/AdminLayout';
import { API_URL } from '@/lib/config';
import { adminFetch } from '@/lib/admin-api';

interface RagState {
    model?: string;
    dim?: number;
    points?: number;
    colleges?: number;
    synced_at?: string;
    last_error?: string;
    last_took_ms?: number;
}

interface Coverage {
    colleges: number;
    untagged: number;
    untagged_names?: string[];
    no_keyword_disciplines?: string[];
}

interface RagStatus {
    coverage?: Coverage | null;
    configured: boolean;
    reachable: boolean;
    collection: string;
    model: string;
    dim: number;
    llm_model: string;
    state: RagState | null;
}

interface Run {
    id: string;
    user_id: string;
    tier: string;
    candidates: number;
    shortlist: number;
    model?: string;
    took_ms: number;
    note?: string;
    created_at: string;
}

function fmt(value?: string) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime())) return value;
    return d.toLocaleString('en-US', {
        day: '2-digit', month: 'short', year: 'numeric',
        hour: 'numeric', minute: '2-digit', hour12: true,
    });
}

export default function AdminRagPage() {
    const [status, setStatus] = useState<RagStatus | null>(null);
    const [runs, setRuns] = useState<Run[]>([]);
    const [loading, setLoading] = useState(true);
    const [reindexing, setReindexing] = useState(false);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const [statusRes, runsRes] = await Promise.all([
                adminFetch(`${API_URL}/api/admin/rag/status`),
                adminFetch(`${API_URL}/api/admin/rag/runs?limit=20`),
            ]);
            setStatus(await statusRes.json());
            const runData = await runsRes.json();
            setRuns(Array.isArray(runData?.runs) ? runData.runs : []);
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Could not load the recommender status.');
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        void load();
    }, [load]);

    const reindex = async () => {
        if (reindexing) return;
        setReindexing(true);
        setError('');
        setNotice('');
        try {
            const res = await adminFetch(`${API_URL}/api/admin/rag/reindex`, { method: 'POST' });
            const data = await res.json();
            const stats = data?.stats;
            if (stats) {
                setNotice(
                    `Index rebuilt: ${stats.colleges} colleges, ${stats.points} points` +
                    `${stats.deleted ? `, ${stats.deleted} removed` : ''} in ${stats.took_ms} ms.`,
                );
            } else {
                setNotice('Index rebuilt.');
            }
            await load();
        } catch (e) {
            setError(e instanceof Error ? e.message : 'Reindex failed.');
        } finally {
            setReindexing(false);
        }
    };

    const healthy = status?.configured && status?.reachable;

    return (
        <AdminLayout>
            <div className="container-fluid py-3">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1">AI Recommender</h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            Semantic college index used by &ldquo;Decide by AI&rdquo; in Find Your Fit.
                        </p>
                    </div>
                    <div className="d-flex gap-2">
                        <button type="button" className="btn btn-outline-secondary btn-sm" onClick={() => void load()} disabled={loading}>
                            {loading ? 'Refreshing…' : 'Refresh'}
                        </button>
                        <button type="button" className="btn btn-primary btn-sm" onClick={() => void reindex()} disabled={reindexing}>
                            {reindexing ? 'Rebuilding…' : 'Reindex now'}
                        </button>
                    </div>
                </div>

                {error && <div className="alert alert-danger">{error}</div>}
                {notice && <div className="alert alert-success">{notice}</div>}
                {status?.state?.last_error && (
                    <div className="alert alert-warning">
                        Last background sync error: {status.state.last_error}
                    </div>
                )}

                <div className="row g-3 mb-3">
                    <div className="col-md-3">
                        <div className="card h-100">
                            <div className="card-body">
                                <div className="text-muted" style={{ fontSize: 12 }}>STATUS</div>
                                <div className="fw-bold">
                                    {healthy ? 'Index reachable' : status?.configured ? 'Qdrant unreachable' : 'Not configured'}
                                </div>
                                <small className="text-muted">{status?.collection || '—'}</small>
                            </div>
                        </div>
                    </div>
                    <div className="col-md-3">
                        <div className="card h-100">
                            <div className="card-body">
                                <div className="text-muted" style={{ fontSize: 12 }}>COLLEGES / POINTS</div>
                                <div className="fw-bold">
                                    {status?.state?.colleges ?? 0} / {status?.state?.points ?? 0}
                                </div>
                                <small className="text-muted">last sync {fmt(status?.state?.synced_at)}</small>
                            </div>
                        </div>
                    </div>
                    <div className="col-md-3">
                        <div className="card h-100">
                            <div className="card-body">
                                <div className="text-muted" style={{ fontSize: 12 }}>EMBEDDINGS</div>
                                <div className="fw-bold" style={{ wordBreak: 'break-all' }}>{status?.model || '—'}</div>
                                <small className="text-muted">{status?.dim ?? 0} dimensions</small>
                            </div>
                        </div>
                    </div>
                    <div className="col-md-3">
                        <div className="card h-100">
                            <div className="card-body">
                                <div className="text-muted" style={{ fontSize: 12 }}>RERANK MODEL</div>
                                <div className="fw-bold" style={{ wordBreak: 'break-all' }}>{status?.llm_model || '—'}</div>
                                <small className="text-muted">orders candidates only</small>
                            </div>
                        </div>
                    </div>
                </div>

                {status?.coverage && (
                    <div className="card mb-3">
                        <div className="card-header">
                            <strong>Index coverage</strong>{' '}
                            <small className="text-muted">
                                colleges the field filter can see — untagged ones are skipped by the semantic prefilter
                            </small>
                        </div>
                        <div className="card-body">
                            <div className="d-flex gap-4 flex-wrap mb-2" style={{ fontSize: 13 }}>
                                <div>
                                    <span className="text-muted">Colleges indexed:</span>{' '}
                                    <strong>{status.coverage.colleges}</strong>
                                </div>
                                <div>
                                    <span className="text-muted">Without a field tag:</span>{' '}
                                    <strong className={status.coverage.untagged > 0 ? 'text-danger' : 'text-success'}>
                                        {status.coverage.untagged}
                                    </strong>
                                </div>
                                <div>
                                    <span className="text-muted">Disciplines without keywords:</span>{' '}
                                    <strong className={(status.coverage.no_keyword_disciplines || []).length > 0 ? 'text-danger' : 'text-success'}>
                                        {(status.coverage.no_keyword_disciplines || []).length}
                                    </strong>
                                </div>
                            </div>

                            {(status.coverage.untagged_names || []).length > 0 && (
                                <div className="alert alert-warning py-2 mb-2" style={{ fontSize: 13 }}>
                                    <strong>Add programme names or keywords for these:</strong>{' '}
                                    {(status.coverage.untagged_names || []).join(', ')}
                                </div>
                            )}
                            {(status.coverage.no_keyword_disciplines || []).length > 0 && (
                                <div className="alert alert-warning py-2 mb-0" style={{ fontSize: 13 }}>
                                    <strong>Disciplines with no keywords:</strong>{' '}
                                    {(status.coverage.no_keyword_disciplines || []).join(', ')}
                                    {' '}— add keywords under Disciplines so new imports are tagged.
                                </div>
                            )}
                        </div>
                    </div>
                )}

                <div className="card">
                    <div className="card-header d-flex justify-content-between align-items-center">
                        <strong>Recent recommendation runs</strong>
                        <small className="text-muted">Audit trail — who asked, which tier answered</small>
                    </div>
                    <div className="table-responsive">
                        <table className="table table-sm table-bordered mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ backgroundColor: '#f8f5ef' }}>
                                <tr>
                                    <th>When</th>
                                    <th>Tier</th>
                                    <th>Candidates</th>
                                    <th>Shortlist</th>
                                    <th>Latency</th>
                                    <th>Note</th>
                                </tr>
                            </thead>
                            <tbody>
                                {loading ? (
                                    <tr><td colSpan={6} className="text-center py-4 text-muted">Loading…</td></tr>
                                ) : runs.length === 0 ? (
                                    <tr><td colSpan={6} className="text-center py-4 text-muted">No recommendations yet.</td></tr>
                                ) : (
                                    runs.map((run) => (
                                        <tr key={run.id}>
                                            <td className="text-nowrap">{fmt(run.created_at)}</td>
                                            <td>
                                                <span className={`badge ${run.tier.startsWith('rag') ? 'bg-primary' : 'bg-secondary'}`}>
                                                    {run.tier}
                                                </span>
                                            </td>
                                            <td>{run.candidates}</td>
                                            <td>{run.shortlist}</td>
                                            <td>{run.took_ms} ms</td>
                                            <td className="text-muted" style={{ maxWidth: 380 }}>{run.note || '—'}</td>
                                        </tr>
                                    ))
                                )}
                            </tbody>
                        </table>
                    </div>
                </div>
            </div>
        </AdminLayout>
    );
}
