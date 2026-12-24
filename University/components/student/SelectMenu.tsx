'use client';

import React, { useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

export interface SelectOption {
    value: string;
    label: string;
}

interface SelectMenuProps {
    value: string;
    options: SelectOption[];
    onChange: (value: string) => void;
    placeholder?: string;
    disabled?: boolean;
    ariaLabel?: string;
}

/**
 * Dropdown that always opens below the control. Native <select> popups pick
 * their own direction (the survey Discipline field opened upward), so the
 * survey wizard uses this portal-based menu instead.
 */
export default function SelectMenu({ value, options, onChange, placeholder = 'Select', disabled, ariaLabel }: SelectMenuProps) {
    const buttonRef = useRef<HTMLButtonElement | null>(null);
    const menuRef = useRef<HTMLDivElement | null>(null);
    const [open, setOpen] = useState(false);
    const [rect, setRect] = useState<{ top: number; left: number; width: number } | null>(null);
    const [query, setQuery] = useState('');
    const [activeIndex, setActiveIndex] = useState(0);
    const [openValue, setOpenValue] = useState(value);

    const selected = options.find((o) => o.value === value);

    const filtered = useMemo(() => {
        const q = query.trim().toLowerCase();
        if (!q) return options;
        return options.filter((o) => o.label.toLowerCase().includes(q));
    }, [options, query]);

    const place = () => {
        const el = buttonRef.current;
        if (!el) return;
        const r = el.getBoundingClientRect();
        setRect({ top: r.bottom + 4, left: r.left, width: r.width });
    };

    const toggle = () => {
        if (disabled) return;
        if (!open) {
            place();
            setQuery('');
            setOpenValue(value);
            const selectedIndex = options.findIndex((o) => o.value === value);
            setActiveIndex(Math.max(0, selectedIndex));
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
        const onMove = () => setOpen(false);
        document.addEventListener('mousedown', onDoc);
        document.addEventListener('keydown', onKey);
        window.addEventListener('resize', onMove);
        window.addEventListener('scroll', onMove, true);
        return () => {
            document.removeEventListener('mousedown', onDoc);
            document.removeEventListener('keydown', onKey);
            window.removeEventListener('resize', onMove);
            window.removeEventListener('scroll', onMove, true);
        };
    }, [open]);

    const choose = (next: string) => {
        onChange(next);
        setOpen(false);
    };

    const handleMenuKeyDown = (e: React.KeyboardEvent) => {
        if (e.key === 'Escape') {
            e.preventDefault();
            onChange(openValue);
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
            choose(filtered[activeIndex].value);
        }
    };

    useEffect(() => {
        setActiveIndex((index) => Math.min(index, Math.max(0, filtered.length - 1)));
    }, [filtered.length]);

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
                    background: '#fff', color: selected ? '#1f2430' : '#6b7280',
                    cursor: disabled ? 'not-allowed' : 'pointer',
                }}
            >
                <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                    {selected?.label || placeholder}
                </span>
                <i className="fa-solid fa-chevron-down" style={{ fontSize: 11, opacity: 0.6 }} aria-hidden="true" />
            </button>

            {open && rect && typeof document !== 'undefined' && createPortal(
                <div
                    ref={menuRef}
                    role="listbox"
                    style={{
                        position: 'fixed',
                        top: rect.top,
                        left: rect.left,
                        width: rect.width,
                        minWidth: 220,
                        maxHeight: 300,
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
                        filtered.map((option) => (
                            <button
                                key={option.value}
                                type="button"
                                role="option"
                                aria-selected={option.value === value}
                                onMouseEnter={() => setActiveIndex(filtered.findIndex((o) => o.value === option.value))}
                                onClick={() => choose(option.value)}
                                onKeyDown={handleMenuKeyDown}
                                style={{
                                    display: 'block', width: '100%', textAlign: 'left',
                                    border: 'none', borderRadius: 8,
                                    background: filtered[activeIndex]?.value === option.value ? '#f3eef9' : 'transparent',
                                    color: '#1f2430', padding: '9px 10px', fontSize: 14,
                                    cursor: 'pointer',
                                }}
                            >
                                {option.label}
                            </button>
                        ))
                    )}
                </div>,
                document.body
            )}
        </>
    );
}
