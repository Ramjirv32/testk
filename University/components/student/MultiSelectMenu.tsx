'use client';

import React, { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type { SelectOption } from './SelectMenu';

interface MultiSelectMenuProps {
    value: string[];
    options: SelectOption[];
    onChange: (value: string[]) => void;
    placeholder?: string;
    disabled?: boolean;
    ariaLabel?: string;
    /** Maximum number of selections; further picks are blocked with a hint. */
    max?: number;
}

/**
 * Multi-select twin of SelectMenu. The menu stays open while options are
 * toggled (students usually pick two or three disciplines in a row) and the
 * trigger shows the chosen labels as chips so the answer is visible without
 * reopening the list.
 */
export default function MultiSelectMenu({
    value,
    options,
    onChange,
    placeholder = 'Select',
    disabled,
    ariaLabel,
    max,
}: MultiSelectMenuProps) {
    const buttonRef = useRef<HTMLButtonElement | null>(null);
    const menuRef = useRef<HTMLDivElement | null>(null);
    const [open, setOpen] = useState(false);
    const [rect, setRect] = useState<{ top: number; left: number; width: number } | null>(null);
    const [query, setQuery] = useState('');
    const [activeIndex, setActiveIndex] = useState(0);

    const selected = useMemo(() => options.filter((o) => value.includes(o.value)), [options, value]);
    const atMax = typeof max === 'number' && value.length >= max;

    const filtered = useMemo(() => {
        const q = query.trim().toLowerCase();
        if (!q) return options;
        return options.filter((o) => o.label.toLowerCase().includes(q));
    }, [options, query]);

    const place = () => {
        const el = buttonRef.current;
        if (!el) return;
        const r = el.getBoundingClientRect();
        // Keep the panel inside the viewport on both axes.
        const width = Math.max(r.width, 260);
        const left = Math.min(r.left, Math.max(8, window.innerWidth - width - 8));
        setRect({ top: r.bottom + 4, left, width });
    };

    const toggle = () => {
        if (disabled) return;
        if (!open) {
            place();
            setQuery('');
            setActiveIndex(0);
        }
        setOpen((v) => !v);
    };

    useEffect(() => {
        if (!open) return;
        const onDoc = (e: MouseEvent) => {
            const target = e.target as Node;
            if (buttonRef.current?.contains(target) || menuRef.current?.contains(target)) return;
            setOpen(false);
        };
        const onKey = (e: KeyboardEvent) => {
            if (e.key === 'Escape') setOpen(false);
        };
        // Selecting an option grows the trigger (chips wrap), which fires a
        // scroll event. Closing on scroll used to shut the menu after the first
        // pick; re-anchor it instead so a multi-select stays open.
        const onReposition = () => place();
        document.addEventListener('mousedown', onDoc);
        document.addEventListener('keydown', onKey);
        window.addEventListener('resize', onReposition);
        window.addEventListener('scroll', onReposition, true);
        return () => {
            document.removeEventListener('mousedown', onDoc);
            document.removeEventListener('keydown', onKey);
            window.removeEventListener('resize', onReposition);
            window.removeEventListener('scroll', onReposition, true);
        };
    }, [open]);

    const pick = (optionValue: string) => {
        if (value.includes(optionValue)) {
            onChange(value.filter((v) => v !== optionValue));
            return;
        }
        if (atMax) return;
        onChange([...value, optionValue]);
    };

    const handleMenuKeyDown = (e: React.KeyboardEvent) => {
        if (e.key === 'Escape') {
            e.preventDefault();
            setOpen(false);
            buttonRef.current?.focus();
            return;
        }
        if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault();
            if (filtered.length > 0) {
                const delta = e.key === 'ArrowDown' ? 1 : -1;
                setActiveIndex((index) => (index + delta + filtered.length) % filtered.length);
            }
            return;
        }
        if (e.key === 'Enter' && filtered[activeIndex]) {
            e.preventDefault();
            pick(filtered[activeIndex].value);
        }
    };

    useEffect(() => {
        setActiveIndex((index) => Math.min(index, Math.max(0, filtered.length - 1)));
    }, [filtered.length]);

    // Keep the panel anchored while the chip row grows/shrinks.
    useEffect(() => {
        if (open) place();
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, [value.length, open]);

    return (
        <>
            <button
                ref={buttonRef}
                type="button"
                className="form-select text-start"
                aria-haspopup="listbox"
                aria-expanded={open}
                aria-label={ariaLabel}
                disabled={disabled}
                onClick={toggle}
                onKeyDown={handleMenuKeyDown}
                style={{
                    display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8,
                    background: '#fff', color: selected.length ? '#1f2430' : '#6b7280',
                    cursor: disabled ? 'not-allowed' : 'pointer',
                    minHeight: 44, height: 'auto', paddingTop: 9, paddingBottom: 9,
                }}
            >
                <span style={{ display: 'flex', flexWrap: 'wrap', gap: 6, overflow: 'hidden' }}>
                    {selected.length === 0 && <span>{placeholder}</span>}
                    {selected.map((option) => (
                        <span
                            key={option.value}
                            style={{
                                display: 'inline-flex', alignItems: 'center', gap: 6,
                                background: '#f3eef9', color: '#5b2a86', borderRadius: 999,
                                padding: '2px 10px', fontSize: 13, maxWidth: '100%',
                            }}
                        >
                            <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                {option.label}
                            </span>
                            <span
                                role="button"
                                tabIndex={-1}
                                aria-label={`Remove ${option.label}`}
                                onClick={(e) => {
                                    e.stopPropagation();
                                    onChange(value.filter((v) => v !== option.value));
                                }}
                                style={{ cursor: 'pointer', fontWeight: 700, lineHeight: 1 }}
                            >
                                ×
                            </span>
                        </span>
                    ))}
                </span>
                <i className="fa-solid fa-chevron-down" style={{ fontSize: 11, opacity: 0.6 }} aria-hidden="true" />
            </button>

            {typeof max === 'number' && value.length > 0 && (
                <small className="text-muted d-block mt-1">
                    {value.length} of {max} selected{atMax ? ' — deselect one to change' : ''}
                </small>
            )}

            {open && rect && typeof document !== 'undefined' && createPortal(
                <div
                    ref={menuRef}
                    role="listbox"
                    aria-multiselectable="true"
                    style={{
                        position: 'fixed',
                        top: rect.top,
                        left: rect.left,
                        width: rect.width,
                        minWidth: 260,
                        maxHeight: 340,
                        overflowY: 'auto',
                        zIndex: 4000,
                        background: '#fff',
                        border: '1px solid #e5e0d5',
                        borderRadius: 10,
                        boxShadow: '0 18px 40px rgba(7,6,66,0.16)',
                        padding: 6,
                    }}
                >
                    {options.length > 8 && (
                        <input
                            autoFocus
                            className="form-control form-control-sm mb-2"
                            placeholder="Search…"
                            value={query}
                            onChange={(e) => setQuery(e.target.value)}
                            onKeyDown={handleMenuKeyDown}
                            style={{ borderRadius: 8 }}
                        />
                    )}
                    {filtered.length === 0 ? (
                        <div className="text-muted px-2 py-3" style={{ fontSize: 13 }}>No matches</div>
                    ) : (
                        filtered.map((option) => {
                            const isOn = value.includes(option.value);
                            const blocked = !isOn && atMax;
                            return (
                                <button
                                    key={option.value}
                                    type="button"
                                    role="option"
                                    aria-selected={isOn}
                                    aria-disabled={blocked}
                                    onMouseEnter={() => setActiveIndex(filtered.findIndex((o) => o.value === option.value))}
                                    onClick={() => pick(option.value)}
                                    onKeyDown={handleMenuKeyDown}
                                    style={{
                                        display: 'flex', alignItems: 'center', gap: 9, width: '100%', textAlign: 'left',
                                        border: 'none', borderRadius: 8,
                                        background: filtered[activeIndex]?.value === option.value ? '#f3eef9' : 'transparent',
                                        color: blocked ? '#9aa0aa' : '#1f2430',
                                        padding: '9px 10px', fontSize: 14,
                                        cursor: blocked ? 'not-allowed' : 'pointer',
                                    }}
                                >
                                    <span
                                        aria-hidden="true"
                                        style={{
                                            width: 16, height: 16, borderRadius: 4, flex: '0 0 auto',
                                            border: isOn ? '1px solid #5b2a86' : '1px solid #c9c2b6',
                                            background: isOn ? '#5b2a86' : '#fff',
                                            display: 'inline-flex', alignItems: 'center', justifyContent: 'center',
                                            color: '#fff', fontSize: 11, lineHeight: 1,
                                        }}
                                    >
                                        {isOn ? '✓' : ''}
                                    </span>
                                    {option.label}
                                </button>
                            );
                        })
                    )}
                    <div className="d-flex justify-content-between align-items-center px-2 pt-2">
                        <small className="text-muted">
                            {typeof max === 'number' ? `${value.length}/${max} selected` : `${value.length} selected`}
                        </small>
                        <button type="button" className="btn btn-sm btn-primary" onClick={() => setOpen(false)}>
                            Done
                        </button>
                    </div>
                </div>,
                document.body
            )}
        </>
    );
}
