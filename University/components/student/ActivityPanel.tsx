'use client';

import { useState, useEffect, useCallback } from 'react';
import Link from 'next/link';
import { API_URL } from '@/lib/config';
import { TestDef } from './TestPanel';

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
    is_completed?: boolean;
}

const EXPIRY_HOURS = 72;

const thStyle: React.CSSProperties = {
    textAlign: 'left', padding: '8px 10px', fontSize: '11px', fontWeight: 700,
    color: '#6b7280', textTransform: 'uppercase', letterSpacing: '0.5px',
    borderBottom: '2px solid #e5e7eb', whiteSpace: 'nowrap',
};
const tdStyle: React.CSSProperties = {
    padding: '10px', fontSize: '13px', color: '#374151',
    borderBottom: '1px solid #f3f4f6', verticalAlign: 'top',
};
const fmt = (d?: string) => {
    if (!d || d.startsWith('0001-')) return '—';
    const dt = new Date(d);
    if (isNaN(dt.getTime())) return '—';
    return dt.toLocaleString('en-US', { month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12: true });
};
const badge = (text: string, bg: string, color: string) => (
    <span style={{ padding: '3px 10px', borderRadius: '6px', fontSize: '11px', fontWeight: 700, backgroundColor: bg, color, whiteSpace: 'nowrap' }}>{text}</span>
);

interface Row {
    test: TestDef;
    reg: Registration;
    result?: AttemptResult;
}

export default function ActivityPanel({ tests }: { tests: TestDef[] }) {
    const [rows, setRows] = useState<Row[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [now] = useState(Date.now());

    const fetchAll = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const all: Row[] = [];
            await Promise.all(tests.map(async (t) => {
                try {
                    const res = await fetch(`${API_URL}/api/${t.slug}/history`, { credentials: 'include' });
                    let regs: Registration[] = [];
                    let results: AttemptResult[] = [];
                    if (res.ok) {
                        const d = await res.json();
                        regs = d.registrations || [];
                        results = d.results || [];
                    } else {
                        const r2 = await fetch(`${API_URL}/api/${t.slug}/registration`, { credentials: 'include' });
                        if (r2.ok) {
                            const d2 = await r2.json();
                            regs = d2.registrations || (d2.registration ? [d2.registration] : []);
                        }
                    }
                    regs.forEach((r) => {
                        const result = results.find((x) => x.id === r.result_id || (x.attempt_id && (x.attempt_id === r.attempt_id || x.attempt_id === r.id)));
                        all.push({ test: t, reg: r, result });
                    });
                } catch { /* single test failure shouldn't kill the table */ }
            }));
            const order = (r: Row) => r.reg.status === 'in_progress' ? 0 : r.reg.status === 'approved' ? 1 : r.reg.status === 'pending' ? 2 : r.reg.status === 'completed' ? 3 : 4;
            all.sort((a, b) => order(a) - order(b) || new Date(b.reg.created_at).getTime() - new Date(a.reg.created_at).getTime());
            setRows(all);
        } catch {
            setError('Could not load your tests. Please try again.');
        } finally {
            setLoading(false);
        }
    }, [tests]);

    useEffect(() => { fetchAll(); }, [fetchAll]);

    const expiryFor = (r: Registration) => {
        const base = r.approved_at || r.created_at;
        if (!base) return null;
        return new Date(base).getTime() + EXPIRY_HOURS * 3600 * 1000;
    };

    // Hide expired attempts entirely (they auto-finalize server-side) and show
    // at most the 5 most relevant rows — active first, then recent completed.
    const isExpiredRow = (row: Row) => {
        const { reg } = row;
        const isLive = reg.status === 'approved' || reg.status === 'in_progress';
        if (!isLive) return false;
        const expiry = expiryFor(reg);
        const rawExp = reg.expires_at && !reg.expires_at.startsWith('0001-') ? new Date(reg.expires_at).getTime() : NaN;
        const runExp = isNaN(rawExp) ? expiry : rawExp;
        return runExp !== null && now > runExp;
    };
    const visibleRows = rows.filter((r) => !isExpiredRow(r)).slice(0, 5);

    const actionBtn = (href: string, label: string, color: string) => (
        <Link href={href} style={{
            display: 'inline-block', padding: '6px 14px', borderRadius: '6px', fontSize: '11px',
            fontWeight: 700, backgroundColor: color, color: 'white', textDecoration: 'none', whiteSpace: 'nowrap',
        }}>{label}</Link>
    );

    return (
        <div style={{ backgroundColor: 'white', borderRadius: '12px', boxShadow: '0 2px 8px rgba(0,0,0,0.1)', marginBottom: '16px', animation: 'fadeIn 0.4s ease-out' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: '12px 16px', borderBottom: '1px solid #f3f4f6' }}>
                <div>
                    <h2 style={{ fontSize: '15px', fontWeight: 700, color: '#1f2937', margin: 0 }}>My Tests</h2>
                    <p style={{ fontSize: '12px', color: '#9ca3af', margin: '2px 0 0' }}>
                        Live tests you can take, pending requests, and recent results
                    </p>
                </div>
                <button onClick={fetchAll} style={{
                    padding: '6px 12px', borderRadius: '6px', border: '1px solid #e5e7eb', fontSize: '11px',
                    fontWeight: 600, backgroundColor: 'white', color: '#374151', cursor: 'pointer',
                }}>↻ Refresh</button>
            </div>

            {loading ? (
                <div style={{ padding: '28px', textAlign: 'center', color: '#9ca3af' }}>Loading…</div>
            ) : error ? (
                <div style={{ padding: '24px', textAlign: 'center' }}>
                    <p style={{ color: '#b91c1c', fontSize: '13px' }}>{error}</p>
                    <button onClick={fetchAll} style={{ marginTop: '10px', padding: '6px 14px', borderRadius: '6px', border: '1px solid #e5e7eb', background: 'white', cursor: 'pointer' }}>Retry</button>
                </div>
            ) : (
                <div style={{ overflowX: 'auto' }}>
                    <table style={{ width: '100%', borderCollapse: 'collapse' }}>
                        <thead>
                            <tr>
                                <th style={thStyle}>#</th>
                                <th style={thStyle}>Test</th>
                                <th style={thStyle}>Date</th>
                                <th style={thStyle}>Score</th>
                                <th style={thStyle}>Status</th>
                                <th style={{ ...thStyle, textAlign: 'right' }}>Action</th>
                            </tr>
                        </thead>
                        <tbody>
                            {visibleRows.length === 0 && (
                                <tr><td colSpan={6} style={{ ...tdStyle, textAlign: 'center', padding: '36px', color: '#9ca3af' }}>
                                    No test requests yet — pick a test from <strong>Available Tests</strong> and hit <strong>Take Test</strong> to request one.
                                </td></tr>
                            )}
                            {visibleRows.map((row, i) => {
                                const { test, reg, result } = row;
                                const attemptId = reg.attempt_id || reg.id;
                                const expiry = expiryFor(reg);
                                const isLive = reg.status === 'approved' || reg.status === 'in_progress';
                                const runExp = (reg.expires_at && !reg.expires_at.startsWith('0001-')) ? new Date(reg.expires_at).getTime() : expiry;
                                const expired = isLive && runExp !== null && now > runExp;
                                return (
                                    <tr key={`${test.slug}-${reg.id || i}`} style={{ backgroundColor: i % 2 ? '#fafafa' : 'white' }}>
                                        <td style={{ ...tdStyle, color: '#9ca3af' }}>{i + 1}</td>
                                        <td style={tdStyle}>
                                            <div style={{ fontWeight: 600, color: '#1f2937' }}>{test.label}</div>
                                            <div style={{ fontSize: '11px', color: '#9ca3af' }}>{test.questions} questions · {test.durationMins} mins</div>
                                        </td>
                                        <td style={tdStyle}>
                                            {(reg.status === 'completed' || reg.status === 'terminated') ? (
                                                <div><span style={{ color: '#9ca3af' }}>Completed:</span> <strong>{fmt(result?.completed_at || reg.updated_at || reg.created_at)}</strong></div>
                                            ) : (
                                                <>
                                                    <div><span style={{ color: '#9ca3af' }}>Requested:</span> <strong>{fmt(reg.created_at)}</strong></div>
                                                    {(reg.status === 'approved' || reg.status === 'in_progress') && reg.approved_at && !reg.approved_at.startsWith('0001-') && (
                                                        <div><span style={{ color: '#9ca3af' }}>Start Window:</span> <strong>{fmt(reg.approved_at)}</strong></div>
                                                    )}
                                                    {reg.status === 'approved' && <div><span style={{ color: '#9ca3af' }}>Expires:</span> <strong style={{ color: expired ? '#ef4444' : '#9a3197' }}>{expiry ? fmt(new Date(expiry).toISOString()) : '—'}</strong></div>}
                                                </>
                                            )}
                                        </td>
                                        <td style={tdStyle}>
                                            {result ? (
                                                <>
                                                    <div style={{ fontWeight: 700 }}>{result.total_score ?? '—'} / {result.max_score || test.questions}</div>
                                                    <div style={{ fontSize: '11px', color: '#9ca3af' }}>{typeof result.percentage === 'number' ? result.percentage.toFixed(2) : '—'}%</div>
                                                </>
                                            ) : <span style={{ color: '#9ca3af' }}>—</span>}
                                        </td>
                                        <td style={tdStyle}>
                                            {reg.status === 'approved' && (expired ? badge('Expired', '#fee2e2', '#b91c1c') : badge('Approved', '#d1fae5', '#065f46'))}
                                            {reg.status === 'in_progress' && (expired ? badge('Time Up', '#fee2e2', '#b91c1c') : badge('In Progress', '#dbeafe', '#7c2579'))}
                                            {reg.status === 'pending' && badge('Pending', '#fef3c7', '#92400e')}
                                            {reg.status === 'completed' && badge('Completed', '#d1fae5', '#065f46')}
                                            {reg.status === 'terminated' && badge('Terminated', '#fef2f2', '#b91c1c')}
                                            {reg.status === 'rejected' && badge('Rejected', '#fee2e2', '#b91c1c')}
                                        </td>
                                        <td style={{ ...tdStyle, textAlign: 'right' }}>
                                            {isLive && !expired && actionBtn(`/student/test/${test.slug}-test?attempt_id=${encodeURIComponent(attemptId)}`, reg.status === 'in_progress' ? 'Resume Test →' : 'Take Test →', reg.status === 'in_progress' ? '#7c2579' : test.color)}
                                            {reg.status === 'approved' && expired && badge('Expired', '#f1f5f9', '#94a3b8')}
                                            {reg.status === 'pending' && <span style={{ fontSize: '11px', color: '#d97706', fontWeight: 600 }}>⏰ Waiting for admin</span>}
                                            {(reg.status === 'completed' || reg.status === 'terminated') && result && actionBtn(`/student/test/assessment-result?id=${encodeURIComponent(result.id)}&type=${test.slug}`, 'View Report', '#9a3197')}
                                            {(reg.status === 'completed' || reg.status === 'terminated') && !result && <span style={{ fontSize: '11px', color: '#6b7280' }}>Done</span>}
                                            {reg.status === 'rejected' && (
                                                <Link href={`/student/test?test=${test.slug}&mode=take`} style={{ fontSize: '11px', color: '#9a3197', fontWeight: 600 }}>Request again →</Link>
                                            )}
                                        </td>
                                    </tr>
                                );
                            })}
                        </tbody>
                    </table>
                </div>
            )}
        </div>
    );
}
