'use client';

import { useState, useEffect, useCallback } from 'react';
import Link from 'next/link';
import { API_URL } from '@/lib/config';

interface Registration {
    id: string;
    attempt_id?: string;
    status: string;
    reason?: string;
    result_id?: string;
    created_at: string;
    approved_at?: string;
    started_at?: string;
    expires_at?: string;
    updated_at?: string;
}

interface AttemptResult {
    id: string;
    attempt_id?: string;
    total_score?: number;
    max_score?: number;
    percentage?: number;
    completed_at?: string;
    answers?: any[];
    is_completed?: boolean;
    mbti_type?: string;
    top_category?: string;
}

export type PanelMode = 'take' | 'history';

export interface TestDef {
    slug: string;
    label: string;
    questions: number;
    durationMins: number;
    color: string;
    eligible?: boolean;
    sub?: string;
}

const thStyle: React.CSSProperties = {
    textAlign: 'left',
    padding: '8px 10px',
    fontSize: '11px',
    fontWeight: 700,
    color: '#6b7280',
    textTransform: 'uppercase',
    letterSpacing: '0.5px',
    borderBottom: '2px solid #e5e7eb',
    whiteSpace: 'nowrap',
};

const tdStyle: React.CSSProperties = {
    padding: '10px',
    fontSize: '13px',
    color: '#374151',
    borderBottom: '1px solid #f3f4f6',
    verticalAlign: 'top',
};

const fmt = (d?: string) => {
    if (!d || d.startsWith('0001-')) return '—';
    const dt = new Date(d);
    if (isNaN(dt.getTime())) return '—';
    return dt.toLocaleString('en-US', { month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12: true });
};

const badge = (text: string, bg: string, color: string) => (
    <span style={{ padding: '3px 10px', borderRadius: '6px', fontSize: '11px', fontWeight: 700, backgroundColor: bg, color, whiteSpace: 'nowrap' }}>
        {text}
    </span>
);

export default function TestPanel({ test, mode, onRefresh }: { test: TestDef; mode: PanelMode; onRefresh?: () => void }) {
    const [registrations, setRegistrations] = useState<Registration[]>([]);
    const [results, setResults] = useState<AttemptResult[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [filter, setFilter] = useState<'all' | 'pending' | 'approved' | 'completed'>('all');
    const [searchInput, setSearchInput] = useState('');
    const [search, setSearch] = useState('');
    const [requesting, setRequesting] = useState(false);
    const [requestError, setRequestError] = useState('');
    const [confirmRequest, setConfirmRequest] = useState(false);
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [serverTotalPages, setServerTotalPages] = useState(1);
    const pageSize = 10;

    const EXPIRY_HOURS = 72;

    const fetchData = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            if (mode === 'history') {
                const res = await fetch(`${API_URL}/api/${test.slug}/history`, { credentials: 'include' });
                if (!res.ok) throw new Error('history failed');
                const data = await res.json();
                setRegistrations(data.registrations || []);
                setResults(data.results || []);
                return;
            }

            // Take view: status filter, search and paging are resolved in MongoDB
            // so only the current page is transferred, even with thousands of rows.
            const params = new URLSearchParams();
            params.set('page', String(page));
            params.set('limit', String(pageSize));
            if (filter !== 'all') params.set('status', filter);
            if (search.trim()) params.set('q', search.trim());

            const res = await fetch(`${API_URL}/api/${test.slug}/history?${params.toString()}`, { credentials: 'include' });
            if (!res.ok) throw new Error('history failed');
            const data = await res.json();
            setRegistrations(data.registrations || []);
            setResults(data.results || []);
            setTotal(Number(data.total) || 0);
            setServerTotalPages(Math.max(1, Number(data.totalPages) || 1));
        } catch {
            setError('Could not load this test. Please try again.');
        } finally {
            setLoading(false);
        }
    }, [test.slug, mode, page, filter, search]);

    useEffect(() => {
        fetchData();
    }, [fetchData]);

    // Debounce search; changing the search or filter returns to page 1.
    useEffect(() => {
        const t = setTimeout(() => {
            setSearch(searchInput.trim());
            setPage(1);
        }, 350);
        return () => clearTimeout(t);
    }, [searchInput]);

    useEffect(() => {
        setPage(1);
    }, [filter, mode, test.slug]);

    // "Request Test" opens a small confirmation popup first; only "Request Now"
    // actually submits, "Cancel" closes it.
    const beginRequest = () => {
        if (test.eligible === false) {
            setRequestError(`You are not eligible for this test${test.sub ? ` (${test.sub})` : ''}.`);
            return;
        }
        setRequestError('');
        setConfirmRequest(true);
    };

    const requestRegistration = async () => {
        setConfirmRequest(false);
        if (test.eligible === false) {
            setRequestError(`You are not eligible for this test${test.sub ? ` (${test.sub})` : ''}.`);
            return;
        }
        setRequesting(true);
        setRequestError('');
        let ok = true;
        try {
            const res = await fetch(`${API_URL}/api/${test.slug}/register`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({}),
            });
            if (!res.ok) {
                ok = false;
                let msg = `You are not eligible for this test${test.sub ? ` (${test.sub})` : ''}.`;
                try {
                    const d = await res.json();
                    if (d && typeof d.error === 'string' && d.error.trim()) msg = d.error;
                } catch { /* keep default */ }
                setRequestError(msg);
            }
        } catch {
            ok = false;
            setRequestError('Could not submit your request. Please try again.');
        }
        setRequesting(false);
        if (ok) {
            fetchData();
            onRefresh?.();
        }
    };

    const expiryFor = (r: Registration) => {
        const base = r.approved_at || r.created_at;
        if (!base) return null;
        return new Date(base).getTime() + EXPIRY_HOURS * 3600 * 1000;
    };

    const resultFor = (r: Registration) =>
        results.find((x) => x.id === r.result_id || (x.attempt_id && (x.attempt_id === r.attempt_id || x.attempt_id === r.id)));

    const filteredResults = results.filter((r) => filter === 'all' || (filter === 'completed' && r.is_completed));
    const totalItems = mode === 'take' ? total : filteredResults.length;
    const totalPages = mode === 'take' ? serverTotalPages : Math.max(1, Math.ceil(totalItems / pageSize));
    const takePageRows = registrations;
    const historyPageRows = filteredResults.slice((page - 1) * pageSize, page * pageSize);

    /* ---------------- Take Test view: allocated attempts table ---------------- */
    const takeTable = (
        <div style={{ overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse' }}>
                <thead>
                    <tr>
                        <th style={thStyle}>#</th>
                        <th style={thStyle}>Test</th>
                        <th style={thStyle}>Start Window</th>
                        <th style={thStyle}>Status</th>
                        <th style={{ ...thStyle, textAlign: 'right' }}>Action</th>
                    </tr>
                </thead>
                <tbody>
                    {takePageRows.length === 0 && (
                        <tr><td colSpan={5} style={{ ...tdStyle, textAlign: 'center', padding: '40px', color: '#9ca3af' }}>
                            {filter === 'all' && !search
                                ? <>No requests yet. Use <strong>Request Test</strong> to ask for an allocation.</>
                                : 'No tests match this filter.'}
                        </td></tr>
                    )}
                    {takePageRows.map((r, i) => {
                        const rowIndex = (page - 1) * pageSize + i;
                        const attemptId = r.attempt_id || r.id;
                        const expiry = expiryFor(r);
                        const isLive = r.status === 'approved' || r.status === 'in_progress';
                        return (
                            <tr key={r.id || i} style={{ backgroundColor: rowIndex % 2 ? '#fafafa' : 'white' }}>
                                <td style={{ ...tdStyle, color: '#9ca3af' }}>{rowIndex + 1}</td>
                                <td style={tdStyle}>
                                    <div style={{ fontWeight: 600, color: '#1f2937' }}>{test.label}</div>
                                    <div style={{ fontSize: '11px', color: '#9ca3af' }}>{test.questions} questions · {test.durationMins} mins</div>
                                </td>
                                <td style={tdStyle}>
                                    <div><span style={{ color: '#9ca3af' }}>Requested:</span> <strong>{fmt(r.created_at)}</strong></div>
                                    {isLive && r.approved_at && !r.approved_at.startsWith('0001-') && (
                                        <div><span style={{ color: '#9ca3af' }}>Start Window:</span> <strong>{fmt(r.approved_at)}</strong></div>
                                    )}
                                    {r.status === 'approved' && <div><span style={{ color: '#9ca3af' }}>Expires:</span> <strong style={{ color: '#9a3197' }}>{expiry ? fmt(new Date(expiry).toISOString()) : '—'}</strong></div>}
                                    {r.status === 'approved' && <div style={{ fontSize: '11px', color: '#b655b3' }}>{test.durationMins} mins (from actual start)</div>}
                                </td>
                                <td style={tdStyle}>
                                    {r.status === 'approved' && badge('Approved', '#d1fae5', '#065f46')}
                                    {r.status === 'in_progress' && badge('In Progress', '#dbeafe', '#7c2579')}
                                    {r.status === 'pending' && badge('Pending', '#fef3c7', '#92400e')}
                                    {r.status === 'completed' && badge('Completed', '#d1fae5', '#065f46')}
                                    {r.status === 'rejected' && badge('Rejected', '#fee2e2', '#b91c1c')}
                                    {r.status === 'terminated' && badge('Terminated', '#fef2f2', '#b91c1c')}
                                    {!['approved', 'in_progress', 'pending', 'completed', 'rejected', 'terminated'].includes(r.status) && badge(r.status, '#f1f5f9', '#475569')}
                                    {r.status === 'rejected' && r.reason && <div style={{ fontSize: '11px', color: '#ef4444', marginTop: '4px' }}>{r.reason}</div>}
                                </td>
                                <td style={{ ...tdStyle, textAlign: 'right' }}>
                                    {isLive && (
                                        <Link href={`/student/test/${test.slug}-test?attempt_id=${encodeURIComponent(attemptId)}`} style={{
                                            display: 'inline-block', padding: '6px 14px', borderRadius: '6px', fontSize: '11px',
                                            fontWeight: 700, backgroundColor: r.status === 'in_progress' ? '#7c2579' : test.color, color: 'white', textDecoration: 'none', whiteSpace: 'nowrap',
                                        }}>{r.status === 'in_progress' ? 'Resume Test →' : 'Start Test'}</Link>
                                    )}
                                                                        {r.status === 'pending' && <span style={{ fontSize: '12px', color: '#d97706', fontWeight: 600 }}>⏰ Waiting for admin</span>}
                                    {(r.status === 'completed' || r.status === 'terminated') && (() => {
                                        const resultId = r.result_id || resultFor(r)?.id;
                                        return resultId ? (
                                            <Link href={`/student/test/assessment-result?id=${encodeURIComponent(resultId)}&type=${test.slug}`} style={{
                                                display: 'inline-block', padding: '6px 14px', borderRadius: '6px', fontSize: '11px',
                                                fontWeight: 700, backgroundColor: '#059669', color: 'white', textDecoration: 'none', whiteSpace: 'nowrap',
                                            }}>View Report</Link>
                                        ) : <span style={{ fontSize: '12px', color: '#6b7280' }}>Done</span>;
                                    })()}
                                    {r.status === 'rejected' && (
                                        <button onClick={beginRequest} disabled={requesting} style={{
                                            padding: '6px 14px', borderRadius: '6px', fontSize: '11px', fontWeight: 700, border: 'none',
                                            backgroundColor: requesting ? '#d1d5db' : test.color, color: 'white', cursor: requesting ? 'not-allowed' : 'pointer', whiteSpace: 'nowrap',
                                        }}>{requesting ? 'Requesting…' : 'Request Again'}</button>
                                    )}
                                </td>
                            </tr>
                        );
                    })}
                </tbody>
            </table>
        </div>
    );

    /* ---------------- History view: attempt results table ---------------- */
    const historyTable = (
        <div style={{ overflowX: 'auto' }}>
            <table style={{ width: '100%', borderCollapse: 'collapse' }}>
                <thead>
                    <tr>
                        <th style={thStyle}>#</th>
                        <th style={thStyle}>Test Title</th>
                        <th style={thStyle}>Date Completed</th>
                        <th style={thStyle}>{test.slug === 'mbti' || test.slug === 'pescio' ? 'Result' : 'Score'}</th>
                        <th style={thStyle}>Status</th>
                        <th style={{ ...thStyle, textAlign: 'right' }}>Action</th>
                    </tr>
                </thead>
                <tbody>
                    {filteredResults.length === 0 && (
                        <tr><td colSpan={6} style={{ ...tdStyle, textAlign: 'center', padding: '40px', color: '#9ca3af' }}>
                            No completed attempts yet for this test.
                        </td></tr>
                    )}
                    {historyPageRows.map((r, i) => {
                        const rowIndex = (page - 1) * pageSize + i;
                        return <tr key={r.id || i} style={{ backgroundColor: rowIndex % 2 ? '#fafafa' : 'white' }}>
                            <td style={{ ...tdStyle, color: '#9ca3af' }}>{rowIndex + 1}</td>
                            <td style={tdStyle}>
                                <div style={{ fontWeight: 600, color: '#1f2937' }}>{test.label}</div>
                                <div style={{ fontSize: '11px', color: '#9ca3af' }}>Attempt #{filteredResults.length - rowIndex}</div>
                            </td>
                            <td style={tdStyle}><strong>{fmt(r.completed_at)}</strong></td>
                            <td style={tdStyle}>
                                {test.slug === 'mbti' ? (
                                    <>
                                        <div style={{ fontWeight: 700, color: '#9a3197' }}>{r.mbti_type || 'Completed'}</div>
                                        <div style={{ fontSize: '11px', color: '#9ca3af' }}>Personality type</div>
                                    </>
                                ) : test.slug === 'pescio' ? (
                                    <>
                                        <div style={{ fontWeight: 700, color: '#5e1c5c' }}>{r.top_category || 'Completed'}</div>
                                        <div style={{ fontSize: '11px', color: '#9ca3af' }}>Top interest</div>
                                    </>
                                ) : (
                                    <>
                                        <div style={{ fontWeight: 700, color: '#1f2937' }}>{r.total_score ?? '—'} / {r.max_score || test.questions}</div>
                                        <div style={{ fontSize: '11px', color: '#9ca3af' }}>{r.answers?.length ?? test.questions} answered</div>
                                    </>
                                )}
                            </td>
                            <td style={tdStyle}>{badge('Completed', '#d1fae5', '#065f46')}</td>
                            <td style={{ ...tdStyle, textAlign: 'right' }}>
                                <Link href={`/student/test/assessment-result?id=${encodeURIComponent(r.id)}&type=${test.slug}`} style={{
                                    display: 'inline-block', padding: '6px 14px', borderRadius: '6px', fontSize: '11px',
                                    fontWeight: 700, backgroundColor: '#9a3197', color: 'white', textDecoration: 'none', whiteSpace: 'nowrap',
                                }}>View Report</Link>
                            </td>
                        </tr>;
                    })}
                </tbody>
            </table>
        </div>
    );

    return (
        <div style={{ backgroundColor: 'white', borderRadius: '12px', boxShadow: '0 2px 8px rgba(0,0,0,0.1)', marginBottom: '16px', animation: 'fadeIn 0.4s ease-out' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: '12px 16px', borderBottom: '1px solid #f3f4f6' }}>
                <div>
                    <h2 style={{ fontSize: '15px', fontWeight: 700, color: '#1f2937', margin: 0 }}>
                        {test.label} — {mode === 'take' ? 'Take Test' : 'Test History'}
                    </h2>
                    <p style={{ fontSize: '12px', color: '#9ca3af', margin: '4px 0 0' }}>
                        {mode === 'take'
                            ? 'Approved allocations you can start, plus pending requests'
                            : 'Complete record of your attempts and reports'}
                    </p>
                </div>
                <div style={{ display: 'flex', gap: '8px' }}>
                    {mode === 'take' && (
                        <button onClick={beginRequest} disabled={requesting || test.eligible === false} title={test.eligible === false ? `Not eligible${test.sub ? ` (${test.sub})` : ''}` : undefined} style={{
                            padding: '6px 12px', borderRadius: '6px', border: 'none', fontSize: '11px', fontWeight: 700,
                            backgroundColor: (requesting || test.eligible === false) ? '#d1d5db' : test.color, color: 'white', cursor: (requesting || test.eligible === false) ? 'not-allowed' : 'pointer',
                        }}>{requesting ? 'Requesting…' : (test.eligible === false ? 'Not Eligible' : '+ Request Test')}</button>
                    )}
                    <button onClick={fetchData} style={{
                        padding: '6px 12px', borderRadius: '6px', border: '1px solid #e5e7eb', fontSize: '11px',
                        fontWeight: 600, backgroundColor: 'white', color: '#374151', cursor: 'pointer',
                    }}>↻ Refresh</button>
                </div>
            </div>

            {mode === 'take' && (
                <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8, alignItems: 'center', padding: '12px 16px', borderBottom: '1px solid #f3f4f6' }}>
                    {(['all', 'pending', 'approved', 'completed'] as const).map((key) => (
                        <button
                            key={key}
                            type="button"
                            onClick={() => setFilter(key)}
                            style={{
                                padding: '6px 14px', borderRadius: 999, fontSize: 12, fontWeight: 700, cursor: 'pointer',
                                border: filter === key ? '1px solid transparent' : '1px solid #e5e7eb',
                                background: filter === key ? test.color : 'white',
                                color: filter === key ? 'white' : '#374151',
                            }}
                        >
                            {key === 'all' ? 'All' : key.charAt(0).toUpperCase() + key.slice(1)}
                        </button>
                    ))}
                    <input
                        value={searchInput}
                        onChange={(e) => setSearchInput(e.target.value)}
                        placeholder="Search status, reason…"
                        style={{ marginLeft: 'auto', width: 220, maxWidth: '100%', padding: '7px 12px', borderRadius: 8, border: '1px solid #e5e7eb', fontSize: 12, outline: 'none' }}
                    />
                </div>
            )}

            {mode === 'take' && test.eligible === false && (
                <div style={{ margin: '12px 16px 0', padding: '10px 14px', borderRadius: '8px', backgroundColor: '#fef2f2', border: '1px solid #fecaca', color: '#b91c1c', fontSize: '13px', fontWeight: 600 }}>
                    You are not eligible for this test{test.sub ? ` (${test.sub})` : ''}.
                </div>
            )}

            {requestError && (
                <div style={{ margin: '12px 16px 0', padding: '10px 14px', borderRadius: '8px', backgroundColor: '#fef2f2', border: '1px solid #fecaca', color: '#b91c1c', fontSize: '13px', fontWeight: 600 }}>
                    {requestError}
                </div>
            )}

            {mode === 'history' && (
                <div style={{ padding: '8px 16px', borderBottom: '1px solid #f3f4f6', display: 'flex', gap: '12px', alignItems: 'center' }}>
                    <span style={{ fontSize: '12px', color: '#6b7280', fontWeight: 600 }}>Status:</span>
                    <select value={filter} onChange={(e) => setFilter(e.target.value as typeof filter)} style={{
                        border: '1px solid #e5e7eb', borderRadius: '6px', padding: '6px 10px', fontSize: '12px', color: '#374151',
                    }}>
                        <option value="all">All</option>
                        <option value="completed">Completed</option>
                    </select>
                </div>
            )}

            {loading ? (
                <div style={{ padding: '28px', textAlign: 'center', color: '#9ca3af' }}>Loading…</div>
            ) : error ? (
                <div style={{ padding: '24px', textAlign: 'center' }}>
                    <p style={{ color: '#b91c1c', fontSize: '14px' }}>{error}</p>
                    <button onClick={fetchData} style={{ marginTop: '12px', padding: '8px 16px', borderRadius: '8px', border: '1px solid #e5e7eb', background: 'white', cursor: 'pointer' }}>Retry</button>
                </div>
            ) : <>
                {mode === 'take' ? takeTable : historyTable}
                {totalItems > 0 && (
                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8, flexWrap: 'wrap', padding: '10px 16px', borderTop: '1px solid #f3f4f6' }}>
                        <span style={{ fontSize: 12, color: '#6b7280' }}>Page {page} of {totalPages} · {totalItems} items</span>
                        <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                            <button
                                type="button"
                                disabled={page === 1}
                                onClick={() => setPage(Math.max(1, page - 1))}
                                style={{ padding: '5px 10px', borderRadius: 6, border: '1px solid #e5e7eb', background: 'white', color: page === 1 ? '#cbd5e1' : '#374151', fontWeight: 700, fontSize: 12, cursor: page === 1 ? 'not-allowed' : 'pointer' }}
                            >
                                ‹
                            </button>
                            {(() => {
                                const pages: (number | '…')[] = [];
                                if (totalPages <= 7) {
                                    for (let i = 1; i <= totalPages; i++) pages.push(i);
                                } else {
                                    pages.push(1);
                                    if (page > 3) pages.push('…');
                                    for (let i = Math.max(2, page - 1); i <= Math.min(totalPages - 1, page + 1); i++) pages.push(i);
                                    if (page < totalPages - 2) pages.push('…');
                                    pages.push(totalPages);
                                }
                                return pages.map((p, idx) => p === '…'
                                    ? <span key={`ellipsis-${idx}`} style={{ color: '#9ca3af', padding: '0 4px' }}>…</span>
                                    : (
                                        <button
                                            key={p}
                                            type="button"
                                            onClick={() => setPage(p)}
                                            style={{
                                                minWidth: 32, padding: '5px 8px', borderRadius: 6,
                                                border: p === page ? '1px solid transparent' : '1px solid #e5e7eb',
                                                background: p === page ? test.color : 'white',
                                                color: p === page ? 'white' : '#374151',
                                                fontWeight: 700, fontSize: 12, cursor: 'pointer',
                                            }}
                                        >
                                            {p}
                                        </button>
                                    ));
                            })()}
                            <button
                                type="button"
                                disabled={page === totalPages}
                                onClick={() => setPage(Math.min(totalPages, page + 1))}
                                style={{ padding: '5px 10px', borderRadius: 6, border: '1px solid #e5e7eb', background: 'white', color: page === totalPages ? '#cbd5e1' : '#374151', fontWeight: 700, fontSize: 12, cursor: page === totalPages ? 'not-allowed' : 'pointer' }}
                            >
                                ›
                            </button>
                        </div>
                    </div>
                )}
            </>}

            {confirmRequest && (
                <div
                    role="presentation"
                    onClick={() => setConfirmRequest(false)}
                    style={{
                        position: 'fixed', inset: 0, zIndex: 1000,
                        background: 'rgba(15, 23, 42, 0.5)',
                        display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 20,
                    }}
                >
                    <div
                        role="dialog"
                        aria-modal="true"
                        aria-labelledby="request-test-title"
                        onClick={(e) => e.stopPropagation()}
                        style={{
                            width: '100%', maxWidth: 400, background: 'white', borderRadius: 14,
                            padding: '24px 22px', boxShadow: '0 20px 60px rgba(0,0,0,0.25)',
                        }}
                    >
                        <h3 id="request-test-title" style={{ fontSize: 17, fontWeight: 800, color: '#1f2937', margin: '0 0 8px' }}>
                            Request {test.label}?
                        </h3>
                        <p style={{ fontSize: 13.5, color: '#4b5563', lineHeight: 1.6, margin: '0 0 20px' }}>
                            Your request will be approved by the admin. Once approved, you can start the test from here.
                        </p>
                        <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 10 }}>
                            <button
                                type="button"
                                onClick={() => setConfirmRequest(false)}
                                style={{ padding: '9px 18px', borderRadius: 8, border: '1px solid #e5e7eb', background: 'white', color: '#374151', fontWeight: 600, cursor: 'pointer' }}
                            >
                                Cancel
                            </button>
                            <button
                                type="button"
                                onClick={requestRegistration}
                                disabled={requesting}
                                style={{
                                    padding: '9px 18px', borderRadius: 8, border: 'none',
                                    background: test.color, color: 'white', fontWeight: 700,
                                    cursor: requesting ? 'not-allowed' : 'pointer', opacity: requesting ? 0.7 : 1,
                                }}
                            >
                                {requesting ? 'Requesting…' : 'Request Now'}
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
