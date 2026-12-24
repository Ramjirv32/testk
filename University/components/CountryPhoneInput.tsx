'use client';

import { useEffect, useMemo, useRef, useState } from 'react';
import { COUNTRIES, CountryData } from '@/lib/countries';

/**
 * CountryPhoneInput
 *
 * A phone field whose dial code is picked from a searchable country list with
 * a flag. It renders the combined value into a hidden input under `name`, so
 * existing FormData handlers keep receiving a single string like
 * "+91 6383667872" — the same shape the profile API already stores.
 *
 * Flags load from flagcdn (same external-CDN approach as the rest of the app);
 * if the image cannot load the emoji glyph behind it stays visible.
 */

const dialDigits = (dial: string) => dial.replace(/\D/g, '');

function parseValue(value: string | undefined, countryName?: string) {
    const raw = (value || '').trim();
    const byName = countryName
        ? COUNTRIES.find((c) => c.name.toLowerCase() === countryName.trim().toLowerCase())
        : undefined;
    if (!raw) return { code: byName?.code ?? 'IN', number: '' };

    if (raw.startsWith('+')) {
        const digits = raw.replace(/\D/g, '');
        // Longest dial first so +1-242 (Bahamas) cannot be read as +1 (US).
        const sorted = [...COUNTRIES].sort((a, b) => dialDigits(b.dial).length - dialDigits(a.dial).length);
        for (const c of sorted) {
            const d = dialDigits(c.dial);
            if (d && digits.startsWith(d)) return { code: c.code, number: digits.slice(d.length) };
        }
        return { code: byName?.code ?? 'IN', number: digits };
    }
    return { code: byName?.code ?? 'IN', number: raw };
}

function Flag({ country, size = 20 }: { country: CountryData; size?: number }) {
    return (
        <span
            aria-hidden
            style={{
                position: 'relative', display: 'inline-block', flex: '0 0 auto',
                width: size, height: Math.round(size * 0.75), lineHeight: `${Math.round(size * 0.75)}px`,
                fontSize: Math.round(size * 0.62), textAlign: 'center', verticalAlign: 'middle',
                borderRadius: 2, overflow: 'hidden', backgroundColor: '#f1f5f9',
            }}
        >
            {country.flag}
            <img
                src={`https://flagcdn.com/w40/${country.code.toLowerCase()}.png`}
                alt=""
                loading="lazy"
                style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', objectFit: 'cover' }}
                onError={(e) => { e.currentTarget.style.display = 'none'; }}
            />
        </span>
    );
}

export default function CountryPhoneInput({
    name,
    defaultValue = '',
    countryName,
    disabled = false,
    id,
}: {
    name: string;
    defaultValue?: string;
    countryName?: string;
    disabled?: boolean;
    id?: string;
}) {
    const initial = useMemo(() => parseValue(defaultValue, countryName), [defaultValue, countryName]);
    const [code, setCode] = useState(initial.code);
    const [number, setNumber] = useState(initial.number);
    const [open, setOpen] = useState(false);
    const [search, setSearch] = useState('');
    const [panel, setPanel] = useState<{ left: number; top: number; width: number } | null>(null);
    const wrapRef = useRef<HTMLDivElement>(null);
    const btnRef = useRef<HTMLButtonElement>(null);
    const listRef = useRef<HTMLDivElement>(null);

    const selected = COUNTRIES.find((c) => c.code === code) ?? COUNTRIES[0];
    const value = number.trim() ? `${selected.dial} ${number.trim()}` : '';

    const results = useMemo(() => {
        const q = search.trim().toLowerCase();
        if (!q) return COUNTRIES;
        return COUNTRIES.filter(
            (c) => c.name.toLowerCase().includes(q) || c.code.toLowerCase().includes(q) || c.dial.includes(q),
        );
    }, [search]);

    // Close on outside click, scroll or resize: the panel is fixed-positioned
    // next to the button, so a moving anchor would leave it floating.
    useEffect(() => {
        if (!open) return;
        const onDown = (e: MouseEvent) => {
            if (wrapRef.current && !wrapRef.current.contains(e.target as Node)) setOpen(false);
        };
        const close = () => setOpen(false);
        document.addEventListener('mousedown', onDown);
        window.addEventListener('scroll', close, true);
        window.addEventListener('resize', close);
        return () => {
            document.removeEventListener('mousedown', onDown);
            window.removeEventListener('scroll', close, true);
            window.removeEventListener('resize', close);
        };
    }, [open]);

    useEffect(() => {
        if (!open) return;
        const onKey = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
        document.addEventListener('keydown', onKey);
        return () => document.removeEventListener('keydown', onKey);
    }, [open]);

    useEffect(() => {
        if (open) listRef.current?.focus();
    }, [open]);

    const toggle = () => {
        if (disabled) return;
        if (!open && btnRef.current) {
            const r = btnRef.current.getBoundingClientRect();
            setPanel({ left: r.left, top: r.bottom + 4, width: 288 });
        }
        setSearch('');
        setOpen((v) => !v);
    };

    return (
        <div ref={wrapRef}>
            <div style={{ display: 'flex', gap: 8, alignItems: 'stretch' }}>
                <button
                    ref={btnRef}
                    type="button"
                    id={id ? `${id}-dial` : undefined}
                    onClick={toggle}
                    onKeyDown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); toggle(); } }}
                    disabled={disabled}
                    aria-haspopup="listbox"
                    aria-expanded={open}
                    aria-label={`Country code: ${selected.name} ${selected.dial}`}
                    className="form-control"
                    style={{
                        display: 'flex', alignItems: 'center', gap: 6, width: 132, flex: '0 0 132px',
                        cursor: disabled ? 'not-allowed' : 'pointer', textAlign: 'left',
                    }}
                >
                    <Flag country={selected} />
                    <span style={{ fontWeight: 600, fontSize: 14 }}>{selected.dial}</span>
                    <span style={{ marginLeft: 'auto', fontSize: 10, color: '#6b7280' }}>▾</span>
                </button>
                <input
                    id={id}
                    type="tel"
                    inputMode="numeric"
                    autoComplete="tel-national"
                    className="form-control"
                    placeholder="Phone number"
                    value={number}
                    disabled={disabled}
                    onChange={(e) => setNumber(e.target.value.replace(/[^0-9]/g, '').slice(0, 15))}
                    aria-label="Phone number"
                    style={{ flex: 1, minWidth: 0 }}
                />
            </div>

            {/* The value the form actually submits — unchanged string format. */}
            <input type="hidden" name={name} value={value} />

            {open && panel && (
                <div
                    style={{
                        position: 'fixed', left: panel.left, top: panel.top, width: panel.width,
                        zIndex: 3000, background: 'white', borderRadius: 10,
                        boxShadow: '0 12px 32px rgba(0,0,0,0.22)', border: '1px solid #e5e7eb',
                        overflow: 'hidden',
                    }}
                >
                    <div style={{ padding: 8, borderBottom: '1px solid #f1f5f9' }}>
                        <input
                            autoFocus
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            placeholder="Search country or code…"
                            aria-label="Search country"
                            style={{
                                width: '100%', padding: '7px 10px', borderRadius: 8,
                                border: '1px solid #e5e7eb', fontSize: 13, outline: 'none',
                            }}
                        />
                    </div>
                    <div
                        ref={listRef}
                        role="listbox"
                        tabIndex={-1}
                        aria-label="Select country code"
                        style={{ maxHeight: 280, overflowY: 'auto', outline: 'none' }}
                    >
                        {results.length === 0 && (
                            <div style={{ padding: '14px 12px', fontSize: 13, color: '#9ca3af' }}>No country found.</div>
                        )}
                        {results.map((c) => {
                            const active = c.code === code;
                            return (
                                <button
                                    key={c.code}
                                    type="button"
                                    role="option"
                                    aria-selected={active}
                                    onClick={() => { setCode(c.code); setOpen(false); }}
                                    style={{
                                        display: 'flex', alignItems: 'center', gap: 10, width: '100%',
                                        padding: '8px 12px', border: 0, textAlign: 'left', cursor: 'pointer',
                                        background: active ? '#f5f0fb' : 'white', fontSize: 13, color: '#1f2937',
                                    }}
                                    onMouseEnter={(e) => { if (!active) e.currentTarget.style.backgroundColor = '#f8fafc'; }}
                                    onMouseLeave={(e) => { if (!active) e.currentTarget.style.backgroundColor = 'white'; }}
                                >
                                    <Flag country={c} />
                                    <span style={{ flex: 1, minWidth: 0, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                        {c.name}
                                    </span>
                                    <span style={{ fontWeight: 600, color: '#6b7280', fontSize: 12 }}>{c.dial}</span>
                                </button>
                            );
                        })}
                    </div>
                </div>
            )}
        </div>
    );
}
