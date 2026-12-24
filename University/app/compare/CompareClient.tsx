'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { API_URL } from '@/lib/config';

interface Row {
    name: string;
    country?: string;
    type?: string;
    established?: string;
    campus?: string;
    website?: string;
    qs?: string;
    the?: string;
    arwu?: string;
    national?: string;
    tuition?: string;
    ug_programs: number;
    pg_programs: number;
}

interface Suggestion { name: string; country?: string; type?: string }

function Picker({ value, onPick }: { value: string; onPick: (name: string) => void }) {
    const [query, setQuery] = useState(value);
    const [items, setItems] = useState<Suggestion[]>([]);
    const [open, setOpen] = useState(false);
    const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

    useEffect(() => { setQuery(value); }, [value]);

    const search = useCallback((q: string) => {
        if (timer.current) clearTimeout(timer.current);
        if (q.trim().length < 2) { setItems([]); return; }
        timer.current = setTimeout(async () => {
            try {
                const res = await fetch(`${API_URL}/api/colleges/search?q=${encodeURIComponent(q.trim())}&limit=8`);
                const body = await res.json().catch(() => null);
                setItems(Array.isArray(body?.colleges) ? body.colleges : []);
                setOpen(true);
            } catch { setItems([]); }
        }, 250);
    }, []);

    return (
        <div style={{ position: 'relative' }}>
            <input
                className="form-control"
                placeholder="Search a university…"
                value={query}
                onChange={(e) => { setQuery(e.target.value); search(e.target.value); }}
                onFocus={() => setOpen(true)}
                onBlur={() => setTimeout(() => setOpen(false), 150)}
            />
            {open && items.length > 0 && (
                <div
                    className="shadow-sm"
                    style={{ position: 'absolute', zIndex: 20, top: '100%', left: 0, right: 0, background: '#fff', border: '1px solid #e5e7eb', borderRadius: 8, maxHeight: 260, overflowY: 'auto' }}
                >
                    {items.map((it) => (
                        <button
                            key={it.name}
                            type="button"
                            className="btn btn-link text-start w-100 text-decoration-none p-2 border-bottom"
                            style={{ fontSize: 13, color: '#111827' }}
                            onMouseDown={(e) => e.preventDefault()}
                            onClick={() => { onPick(it.name); setQuery(it.name); setOpen(false); }}
                        >
                            <div className="fw-semibold">{it.name}</div>
                            <div className="text-muted" style={{ fontSize: 11 }}>{[it.country, it.type].filter(Boolean).join(' · ')}</div>
                        </button>
                    ))}
                </div>
            )}
        </div>
    );
}

const ROWS: Array<{ label: string; key: keyof Row }> = [
    { label: 'Country', key: 'country' },
    { label: 'Type', key: 'type' },
    { label: 'Established', key: 'established' },
    { label: 'Campus', key: 'campus' },
    { label: 'QS World', key: 'qs' },
    { label: 'THE World', key: 'the' },
    { label: 'ARWU', key: 'arwu' },
    { label: 'National rank', key: 'national' },
    { label: 'Tuition (per year)', key: 'tuition' },
];

export default function CompareClient() {
    const [slots, setSlots] = useState<string[]>(['', '', '']);
    const [rows, setRows] = useState<Row[]>([]);
    const [loading, setLoading] = useState(false);
    const [error, setError] = useState('');

    useEffect(() => {
        const names = slots.map((s) => s.trim()).filter(Boolean);
        if (names.length === 0) { setRows([]); return; }
        setLoading(true);
        setError('');
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/compare?names=${encodeURIComponent(names.join(','))}`);
                const body = await res.json().catch(() => null);
                if (!res.ok) { setError(body?.error || 'Could not compare these universities.'); return; }
                setRows(Array.isArray(body?.colleges) ? body.colleges : []);
            } catch { setError('Could not reach the comparison service.'); }
            finally { setLoading(false); }
        })();
    }, [slots]);

    const setSlot = (i: number, name: string) => setSlots((prev) => prev.map((s, j) => (j === i ? name : s)));

    return (
        <section className="container" style={{ padding: '36px 12px 72px' }}>
            <div className="row g-3 mb-4">
                {slots.map((value, i) => (
                    <div className="col-md-4" key={i}>
                        <label className="form-label fw-semibold" style={{ fontSize: 13 }}>University {i + 1}</label>
                        <Picker value={value} onPick={(name) => setSlot(i, name)} />
                    </div>
                ))}
            </div>
            <div className="d-flex gap-2 mb-3">
                <button type="button" className="btn btn-outline-secondary btn-sm" onClick={() => setSlots(['', '', ''])}>Clear</button>
                <span className="text-muted align-self-center" style={{ fontSize: 12 }}>
                    {slots.filter((s) => s.trim()).length}/3 selected
                </span>
            </div>

            {error && <div className="alert alert-danger">{error}</div>}

            {rows.length === 0 ? (
                <div className="card border-0 shadow-sm" style={{ borderRadius: 12 }}>
                    <div className="card-body text-center text-muted py-5">
                        Select universities above to see a side-by-side comparison.
                    </div>
                </div>
            ) : (
                <div className="card border-0 shadow-sm" style={{ borderRadius: 12, overflow: 'hidden' }}>
                    <div className="table-responsive">
                        <table className="table mb-0 align-middle" style={{ fontSize: 13 }}>
                            <thead style={{ background: '#070642', color: '#fff' }}>
                                <tr>
                                    <th style={{ padding: '14px 16px', minWidth: 160 }}>Criteria</th>
                                    {rows.map((r) => (
                                        <th key={r.name} style={{ padding: '14px 16px', minWidth: 180 }}>
                                            <Link href={`/college-details/${encodeURIComponent(r.name)}`} style={{ color: '#fff', textDecoration: 'underline' }}>
                                                {r.name}
                                            </Link>
                                        </th>
                                    ))}
                                </tr>
                            </thead>
                            <tbody>
                                {ROWS.map((row) => (
                                    <tr key={row.key}>
                                        <td className="text-muted" style={{ padding: '10px 16px' }}>{row.label}</td>
                                        {rows.map((r) => (
                                            <td key={r.name} style={{ padding: '10px 16px' }}>{String(r[row.key] ?? '—') || '—'}</td>
                                        ))}
                                    </tr>
                                ))}
                                <tr>
                                    <td className="text-muted" style={{ padding: '10px 16px' }}>UG programmes</td>
                                    {rows.map((r) => <td key={r.name} style={{ padding: '10px 16px' }}>{r.ug_programs || '—'}</td>)}
                                </tr>
                                <tr>
                                    <td className="text-muted" style={{ padding: '10px 16px' }}>PG programmes</td>
                                    {rows.map((r) => <td key={r.name} style={{ padding: '10px 16px' }}>{r.pg_programs || '—'}</td>)}
                                </tr>
                                <tr>
                                    <td className="text-muted" style={{ padding: '10px 16px' }}>Website</td>
                                    {rows.map((r) => (
                                        <td key={r.name} style={{ padding: '10px 16px' }}>
                                            {r.website ? <a href={r.website} target="_blank" rel="noreferrer">Visit</a> : '—'}
                                        </td>
                                    ))}
                                </tr>
                            </tbody>
                        </table>
                    </div>
                </div>
            )}
            <div className="text-muted mt-3" style={{ fontSize: 12 }}>
                {loading ? 'Loading comparison…' : 'Rankings and fees are sourced from the university profile; verify on the official page before applying.'}
            </div>
        </section>
    );
}
