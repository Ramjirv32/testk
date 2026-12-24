'use client';

import { useState, type ReactNode } from 'react';

/**
 * Form-style editor for the structured (JSON) sections of a college document.
 *
 * The previous editor printed one full-width input per key, which made the
 * rankings section look like raw JSON. This version keeps the same recursive
 * data contract but presents it as a compact form:
 *   - simple fields sit three per row,
 *   - nested objects and lists open as bordered cards,
 *   - every field has a clear remove action,
 *   - objects and lists can add new fields/entries with the right value type.
 */

type JVal = null | boolean | number | string | JVal[] | { [key: string]: JVal };

interface Props {
    value: JVal | undefined;
    onChange: (next: JVal) => void;
    depth?: number;
}

type FieldType = 'text' | 'number' | 'boolean' | 'list' | 'object';

const ACRONYMS: Record<string, string> = {
    qs: 'QS', the: 'THE', arwu: 'ARWU', us: 'US', nirf: 'NIRF', naac: 'NAAC',
    tef: 'TEF', ug: 'UG', pg: 'PG', phd: 'PhD', mba: 'MBA', ft: 'FT',
    eeca: 'EECA', url: 'URL', id: 'ID', api: 'API', gpa: 'GPA', ielts: 'IELTS',
    toefl: 'TOEFL', gre: 'GRE', gmat: 'GMAT', sat: 'SAT', act: 'ACT', ai: 'AI',
    uk: 'UK', au: 'AU', ca: 'CA', de: 'DE', fr: 'FR', eu: 'EU', in: 'IN',
    aage: 'AAGE', afr: 'AFR', boss: 'BOSS', cricos: 'CRICOS', teqsa: 'TEQSA',
    prme: 'PRME', aacsb: 'AACSB', equis: 'EQUIS', nvao: 'NVAO', amba: 'AMBA',
    urap: 'URAP', gras: 'GRAS', sdg: 'SDG', un: 'UN', who: 'WHO', u21: 'U21',
};

function isObject(v: unknown): v is Record<string, JVal> {
    return !!v && typeof v === 'object' && !Array.isArray(v);
}

function humanizeKey(key: string): string {
    if (!key) return '';
    // Keep country codes such as AU / AT / BD readable instead of "Au".
    if (/^[A-Z0-9]{2,4}$/.test(key)) return key;
    const spaced = key
        .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
        .replace(/[_-]+/g, ' ')
        .trim();
    const words = spaced.split(/\s+/);
    return words.map((word, index) => {
        const lower = word.toLowerCase();
        if (ACRONYMS[lower]) return ACRONYMS[lower];
        if (lower === 'percent') return '(%)';
        if (['and', 'or', 'of', 'for', 'in', 'on', 'to', 'by'].includes(lower) && index > 0) {
            return lower;
        }
        return lower.charAt(0).toUpperCase() + lower.slice(1);
    }).join(' ');
}

function typeBadge(value: JVal | undefined): string {
    if (value === null || value === undefined) return 'empty';
    if (Array.isArray(value)) return `${value.length} ${value.length === 1 ? 'item' : 'items'}`;
    if (isObject(value)) return `${Object.keys(value).length} ${Object.keys(value).length === 1 ? 'field' : 'fields'}`;
    if (typeof value === 'number') return 'number';
    if (typeof value === 'boolean') return 'yes / no';
    return '';
}

function isLongText(value: JVal | undefined): boolean {
    return typeof value === 'string' && (value.length > 90 || value.includes('\n'));
}

function isUrlKey(key?: string): boolean {
    if (!key) return false;
    const lower = key.toLowerCase();
    return lower.includes('url') || lower.endsWith('website') || lower.endsWith('link');
}

function arrayEntryTitle(item: JVal, index: number): string {
    if (isObject(item)) {
        const primary = item.title ?? item.name ?? item.department ?? item.category
            ?? item.ranking_body ?? item.label ?? item.body;
        const year = item.year;
        if (typeof primary === 'string' && primary.trim()) {
            return year !== undefined && year !== null && String(year).trim()
                ? `${primary} · ${year}`
                : primary;
        }
        if (year !== undefined && year !== null && String(year).trim()) {
            return `Entry ${index + 1} · ${year}`;
        }
    }
    return `Entry ${index + 1}`;
}

function blankLike(value: JVal): JVal {
    if (Array.isArray(value)) return [];
    if (isObject(value)) {
        const copy: Record<string, JVal> = {};
        for (const [key, child] of Object.entries(value)) {
            copy[key] = blankLike(child);
        }
        return copy;
    }
    if (typeof value === 'number') return 0;
    if (typeof value === 'boolean') return false;
    return '';
}

function defaultForType(type: FieldType): JVal {
    switch (type) {
        case 'number': return 0;
        case 'boolean': return false;
        case 'list': return [];
        case 'object': return {};
        default: return '';
    }
}

function FieldLabel({
    label,
    badge,
    onRemove,
}: {
    label: string;
    badge?: string;
    onRemove?: () => void;
}) {
    return (
        <div className="d-flex justify-content-between align-items-center gap-2 mb-1">
            <div className="d-flex align-items-center gap-2 min-w-0">
                <span className="form-label mb-0 text-truncate" style={{ fontSize: 12, fontWeight: 600 }}>
                    {label}
                </span>
                {badge && (
                    <span className="badge rounded-pill text-bg-light border fw-normal" style={{ fontSize: 9.5 }}>
                        {badge}
                    </span>
                )}
            </div>
            {onRemove && (
                <button
                    type="button"
                    className="btn btn-sm btn-link text-danger p-0"
                    style={{ fontSize: 15, lineHeight: 1 }}
                    title={`Remove ${label}`}
                    onClick={onRemove}
                >
                    ×
                </button>
            )}
        </div>
    );
}

function PrimitiveInput({
    value,
    fieldKey,
    onChange,
}: {
    value: JVal | undefined;
    fieldKey?: string;
    onChange: (v: JVal) => void;
}) {
    if (typeof value === 'boolean') {
        return (
            <select
                className="form-select form-select-sm"
                value={value ? 'true' : 'false'}
                onChange={(e) => onChange(e.target.value === 'true')}
            >
                <option value="true">Yes</option>
                <option value="false">No</option>
            </select>
        );
    }

    if (typeof value === 'number') {
        return (
            <input
                className="form-control form-control-sm"
                type="number"
                step="any"
                value={Number.isFinite(value) ? value : 0}
                onChange={(e) => onChange(e.target.value === '' ? 0 : Number(e.target.value))}
            />
        );
    }

    const text = value === null || value === undefined ? '' : String(value);
    const lower = (fieldKey || '').toLowerCase();
    const long = isLongText(value);
    const url = isUrlKey(fieldKey);

    if (long && !url) {
        return (
            <textarea
                className="form-control form-control-sm"
                rows={Math.min(6, Math.max(2, Math.ceil(text.length / 90)))}
                value={text}
                onChange={(e) => onChange(e.target.value)}
            />
        );
    }

    const input = (
        <input
            className="form-control form-control-sm"
            type={url ? 'url' : lower.includes('email') ? 'email' : lower.includes('phone') ? 'tel' : 'text'}
            value={text}
            placeholder="—"
            onChange={(e) => onChange(e.target.value)}
        />
    );

    if (!url) return input;
    return (
        <div className="input-group input-group-sm">
            {input}
            {text.trim() && (
                <a
                    className="btn btn-outline-secondary"
                    href={text}
                    target="_blank"
                    rel="noreferrer"
                    title="Open link"
                >
                    <i className="fas fa-external-link-alt" />
                </a>
            )}
        </div>
    );
}

function ArrayEntryCard({
    title,
    defaultOpen,
    onRemove,
    children,
}: {
    title: string;
    defaultOpen: boolean;
    onRemove: () => void;
    children: ReactNode;
}) {
    const [open, setOpen] = useState(defaultOpen);
    return (
        <div className="border rounded-3 overflow-hidden bg-white">
            <div className="d-flex justify-content-between align-items-center gap-2 px-3 py-2 bg-body-tertiary border-bottom">
                <button
                    type="button"
                    className="btn btn-link p-0 text-decoration-none text-start flex-grow-1 min-w-0"
                    onClick={() => setOpen((current) => !current)}
                >
                    <span className="text-truncate d-block" style={{ fontSize: 12.5, fontWeight: 600 }}>
                        {title}
                    </span>
                </button>
                <div className="d-flex align-items-center gap-2 flex-shrink-0">
                    <button
                        type="button"
                        className="btn btn-sm btn-link text-muted p-0"
                        style={{ fontSize: 11 }}
                        onClick={() => setOpen((current) => !current)}
                    >
                        {open ? 'Collapse' : 'Expand'}
                    </button>
                    <button
                        type="button"
                        className="btn btn-sm btn-link text-danger p-0"
                        style={{ fontSize: 12 }}
                        onClick={onRemove}
                    >
                        Remove
                    </button>
                </div>
            </div>
            {open && <div className="p-3">{children}</div>}
        </div>
    );
}

function AddField({
    existingKeys,
    onAdd,
}: {
    existingKeys: string[];
    onAdd: (key: string, value: JVal) => void;
}) {
    const [open, setOpen] = useState(false);
    const [key, setKey] = useState('');
    const [type, setType] = useState<FieldType>('text');
    const duplicate = existingKeys.includes(key.trim());

    if (!open) {
        return (
            <button type="button" className="btn btn-sm btn-outline-primary" onClick={() => setOpen(true)}>
                <i className="fas fa-plus me-1" /> Add field
            </button>
        );
    }

    const close = () => {
        setOpen(false);
        setKey('');
        setType('text');
    };

    return (
        <div className="border rounded-3 p-2 bg-body-tertiary">
            <div className="row g-2 align-items-end">
                <div className="col-lg-5 col-md-6">
                    <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600 }}>Field name</label>
                    <input
                        className="form-control form-control-sm"
                        placeholder="e.g. ranking_summary"
                        value={key}
                        onChange={(e) => setKey(e.target.value)}
                        autoFocus
                    />
                    {duplicate && <div className="text-danger mt-1" style={{ fontSize: 11 }}>This field already exists.</div>}
                </div>
                <div className="col-lg-3 col-md-6">
                    <label className="form-label mb-1" style={{ fontSize: 11, fontWeight: 600 }}>Type</label>
                    <select
                        className="form-select form-select-sm"
                        value={type}
                        onChange={(e) => setType(e.target.value as FieldType)}
                    >
                        <option value="text">Text</option>
                        <option value="number">Number</option>
                        <option value="boolean">Yes / No</option>
                        <option value="list">List</option>
                        <option value="object">Object</option>
                    </select>
                </div>
                <div className="col-lg-4 d-flex gap-2">
                    <button
                        type="button"
                        className="btn btn-sm btn-primary"
                        disabled={!key.trim() || duplicate}
                        onClick={() => {
                            onAdd(key.trim(), defaultForType(type));
                            close();
                        }}
                    >
                        Add
                    </button>
                    <button type="button" className="btn btn-sm btn-outline-secondary" onClick={close}>
                        Cancel
                    </button>
                </div>
            </div>
        </div>
    );
}

export default function JsonFieldEditor({ value, onChange, depth = 0 }: Props) {
    // ---------- array ----------
    if (Array.isArray(value)) {
        const objectItems = value.some((item) => isObject(item) || Array.isArray(item));
        const allPrimitive = value.every((item) => item === null || typeof item !== 'object');
        const addLabel = objectItems ? 'Add entry' : 'Add item';

        if (value.length === 0) {
            return (
                <div>
                    <div className="text-muted mb-2" style={{ fontSize: 12 }}>No entries yet.</div>
                    <div className="d-flex gap-2 flex-wrap">
                        <button
                            type="button"
                            className="btn btn-sm btn-outline-primary"
                            onClick={() => onChange([{}])}
                        >
                            <i className="fas fa-plus me-1" /> Add object entry
                        </button>
                        <button
                            type="button"
                            className="btn btn-sm btn-outline-secondary"
                            onClick={() => onChange([''])}
                        >
                            <i className="fas fa-plus me-1" /> Add text item
                        </button>
                    </div>
                </div>
            );
        }

        if (allPrimitive) {
            return (
                <div>
                    <div className="row g-2">
                        {value.map((item, index) => (
                            <div className="col-lg-4 col-md-6" key={index}>
                                <div className="input-group input-group-sm">
                                    <PrimitiveInput
                                        value={item}
                                        onChange={(next) => {
                                            const copy: JVal[] = value.slice();
                                            copy[index] = next;
                                            onChange(copy);
                                        }}
                                    />
                                    <button
                                        type="button"
                                        className="btn btn-outline-danger"
                                        title="Remove item"
                                        onClick={() => onChange(value.filter((_, i) => i !== index))}
                                    >
                                        ×
                                    </button>
                                </div>
                            </div>
                        ))}
                    </div>
                    <button
                        type="button"
                        className="btn btn-sm btn-outline-primary mt-2"
                        onClick={() => onChange([...value, ''])}
                    >
                        <i className="fas fa-plus me-1" /> {addLabel}
                    </button>
                </div>
            );
        }

        return (
            <div>
                {value.length === 0 && <div className="text-muted mb-2" style={{ fontSize: 12 }}>No entries yet.</div>}
                <div className="vstack gap-2">
                    {value.map((item, index) => (
                        <ArrayEntryCard
                            key={index}
                            title={arrayEntryTitle(item, index)}
                            defaultOpen={index === 0}
                            onRemove={() => onChange(value.filter((_, i) => i !== index))}
                        >
                            <JsonFieldEditor
                                value={item}
                                depth={depth + 1}
                                onChange={(next) => {
                                    const copy = value.slice();
                                    copy[index] = next;
                                    onChange(copy);
                                }}
                            />
                        </ArrayEntryCard>
                    ))}
                </div>
                <button
                    type="button"
                    className="btn btn-sm btn-outline-primary mt-2"
                    onClick={() => {
                        const source = value.find((item) => item !== null && item !== undefined) ?? value[0];
                        const template = source !== undefined ? blankLike(source) : {};
                        onChange([...value, template]);
                    }}
                >
                    <i className="fas fa-plus me-1" /> {addLabel}
                </button>
            </div>
        );
    }

    // ---------- object ----------
    if (isObject(value)) {
        const keys = Object.keys(value);
        return (
            <div className="vstack gap-3">
                <div className="row g-3">
                    {keys.map((key) => {
                        const child = value[key];
                        const nested = Array.isArray(child) || isObject(child);
                        const long = isLongText(child);
                        const url = isUrlKey(key);
                        const span = nested || long ? 'col-12' : 'col-lg-4 col-md-6';

                        if (nested) {
                            return (
                                <div className={span} key={key}>
                                    <div className="border rounded-3 overflow-hidden bg-white">
                                        <div className="d-flex justify-content-between align-items-center gap-2 px-3 py-2 bg-body-tertiary border-bottom">
                                            <div className="d-flex align-items-center gap-2 min-w-0">
                                                <span className="text-truncate" style={{ fontSize: 13, fontWeight: 600 }}>
                                                    {humanizeKey(key)}
                                                </span>
                                                <span className="badge rounded-pill text-bg-light border fw-normal" style={{ fontSize: 9.5 }}>
                                                    {typeBadge(child)}
                                                </span>
                                            </div>
                                            <button
                                                type="button"
                                                className="btn btn-sm btn-link text-danger p-0"
                                                style={{ fontSize: 12 }}
                                                onClick={() => {
                                                    const copy = { ...value };
                                                    delete copy[key];
                                                    onChange(copy);
                                                }}
                                            >
                                                Remove
                                            </button>
                                        </div>
                                        <div className="p-3">
                                            <JsonFieldEditor
                                                value={child}
                                                depth={depth + 1}
                                                onChange={(next) => onChange({ ...value, [key]: next })}
                                            />
                                        </div>
                                    </div>
                                </div>
                            );
                        }

                        return (
                            <div className={span} key={key}>
                                <FieldLabel
                                    label={humanizeKey(key)}
                                    badge={typeBadge(child)}
                                    onRemove={() => {
                                        const copy = { ...value };
                                        delete copy[key];
                                        onChange(copy);
                                    }}
                                />
                                <PrimitiveInput
                                    value={child}
                                    fieldKey={key}
                                    onChange={(next) => onChange({ ...value, [key]: next })}
                                />
                            </div>
                        );
                    })}
                </div>
                <div>
                    <AddField
                        existingKeys={keys}
                        onAdd={(key, child) => onChange({ ...value, [key]: child })}
                    />
                </div>
            </div>
        );
    }

    // ---------- primitive root ----------
    return <PrimitiveInput value={value} onChange={onChange} />;
}
