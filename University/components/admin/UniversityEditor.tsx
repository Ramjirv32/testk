'use client';

import { useCallback, useEffect, useState } from 'react';
import { API_URL } from '@/lib/config';
import JsonFieldEditor from './JsonFieldEditor';

/**
 * Inline university editor.
 *
 * Rendered inside the universities table (an expanded row) instead of a modal.
 * Structured sections are edited field by field with JsonFieldEditor and list
 * fields (programmes, departments, affiliations) get one input per item.
 */

type JVal = null | boolean | number | string | JVal[] | { [key: string]: JVal };

interface Form {
    college_name: string;
    short_name: string;
    country: string;
    institution_type: string;
    established: string;
    website: string;
    location: string;
    campus_area: string;
    about: string;
    summary: string;
    recognition: string;
    rankings: JVal;
    fees: JVal;
    placements: JVal;
    admissions: JVal;
    scholarships_detail: JVal;
    accreditations: JVal;
    contact_info: JVal;
    student_statistics: JVal;
    departments: string[];
    ug_programs: string[];
    pg_programs: string[];
    phd_programs: string[];
    affiliations: string[];
}

const EMPTY: Form = {
    college_name: '', short_name: '', country: '', institution_type: '', established: '',
    website: '', location: '', campus_area: '', about: '', summary: '', recognition: '',
    rankings: {}, fees: {}, placements: {}, admissions: {}, scholarships_detail: [],
    accreditations: [], contact_info: {}, student_statistics: {},
    departments: [], ug_programs: [], pg_programs: [], phd_programs: [], affiliations: [],
};

const asList = (v: unknown): string[] =>
    Array.isArray(v) ? v.map((x) => (typeof x === 'string' ? x : JSON.stringify(x))) : [];

const asJSON = (v: unknown, fallback: JVal): JVal => {
    if (v === undefined || v === null) return fallback;
    return v as JVal;
};

function StringListEditor({
    label,
    items,
    onChange,
    placeholder,
}: {
    label: string;
    items: string[];
    onChange: (next: string[]) => void;
    placeholder?: string;
}) {
    return (
        <div className="mb-3">
            <div className="d-flex justify-content-between align-items-center mb-1">
                <label className="form-label mb-0" style={{ fontSize: 12, fontWeight: 600 }}>
                    {label}
                    <span className="badge rounded-pill text-bg-light border fw-normal ms-1" style={{ fontSize: 9.5 }}>
                        {items.length}
                    </span>
                </label>
                <button type="button" className="btn btn-sm btn-outline-primary py-0"
                    onClick={() => onChange([...items, ''])}>
                    <i className="fas fa-plus me-1" /> Add
                </button>
            </div>
            {items.length === 0 && <div className="text-muted" style={{ fontSize: 12 }}>No entries yet.</div>}
            <div className="row g-2">
                {items.map((item, index) => (
                    <div className="col-lg-4 col-md-6" key={index}>
                        <div className="input-group input-group-sm">
                            <input className="form-control" value={item} placeholder={placeholder}
                                onChange={(e) => {
                                    const copy = items.slice();
                                    copy[index] = e.target.value;
                                    onChange(copy);
                                }} />
                            <button type="button" className="btn btn-outline-danger" title="Remove"
                                onClick={() => onChange(items.filter((_, i) => i !== index))}>×</button>
                        </div>
                    </div>
                ))}
            </div>
        </div>
    );
}

export default function UniversityEditor({
    universityId,
    onCancel,
    onSaved,
}: {
    universityId?: string;
    onCancel: () => void;
    onSaved: (message: string) => void;
}) {
    const [form, setForm] = useState<Form>(EMPTY);
    const [loading, setLoading] = useState(!!universityId);
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');
    const [openSection, setOpenSection] = useState<string>('');

    useEffect(() => {
        if (!universityId) {
            setForm(EMPTY);
            setLoading(false);
            return;
        }
        let alive = true;
        (async () => {
            setLoading(true);
            setError('');
            try {
                const res = await fetch(`${API_URL}/api/admin/universities/${encodeURIComponent(universityId)}`, { credentials: 'include' });
                const data = await res.json().catch(() => null);
                if (!res.ok || !data?.university) {
                    setError(data?.error || 'Could not load the university.');
                    return;
                }
                if (!alive) return;
                const u = data.university;
                setForm({
                    college_name: u.college_name || '',
                    short_name: u.short_name || '',
                    country: u.country || '',
                    institution_type: u.institution_type || '',
                    established: u.established ? String(u.established) : '',
                    website: u.website || '',
                    location: u.location || '',
                    campus_area: u.campus_area || '',
                    about: u.about || '',
                    summary: u.summary || '',
                    recognition: u.recognition || '',
                    rankings: asJSON(u.rankings, {}),
                    fees: asJSON(u.fees, {}),
                    placements: asJSON(u.placements, {}),
                    admissions: asJSON(u.admissions, {}),
                    scholarships_detail: asJSON(u.scholarships_detail, []),
                    accreditations: asJSON(u.accreditations, []),
                    contact_info: asJSON(u.contact_info, {}),
                    student_statistics: asJSON(u.student_statistics, {}),
                    departments: asList(u.departments),
                    ug_programs: asList(u.ug_programs),
                    pg_programs: asList(u.pg_programs),
                    phd_programs: asList(u.phd_programs),
                    affiliations: asList(u.affiliations),
                });
            } catch {
                setError('Could not load the university.');
            } finally {
                if (alive) setLoading(false);
            }
        })();
        return () => { alive = false; };
    }, [universityId]);

    const set = <K extends keyof Form>(key: K, value: Form[K]) =>
        setForm((prev) => ({ ...prev, [key]: value }));

    const text = (key: keyof Form, label: string, opts: { type?: string; span?: number; required?: boolean } = {}) => (
        <div className={opts.span ? `col-md-${opts.span}` : 'col-md-4'}>
            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>
                {label}{opts.required ? ' *' : ''}
            </label>
            <input
                className="form-control form-control-sm"
                type={opts.type || 'text'}
                value={String(form[key] ?? '')}
                onChange={(e) => set(key, e.target.value as Form[typeof key])}
            />
        </div>
    );

    const area = (key: keyof Form, label: string, rows = 3) => (
        <div className="col-12">
            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>{label}</label>
            <textarea className="form-control form-control-sm" rows={rows} value={String(form[key] ?? '')}
                onChange={(e) => set(key, e.target.value as Form[typeof key])} />
        </div>
    );

    const save = async () => {
        setError('');
        if (!form.college_name.trim() || !form.country.trim()) {
            setError('Name and country are required.');
            return;
        }
        setSaving(true);
        try {
            const payload = {
                college_name: form.college_name.trim(),
                short_name: form.short_name.trim(),
                country: form.country.trim(),
                institution_type: form.institution_type.trim(),
                established: Number(form.established) || 0,
                website: form.website.trim(),
                location: form.location.trim(),
                campus_area: form.campus_area.trim(),
                about: form.about,
                summary: form.summary,
                recognition: form.recognition,
                rankings: form.rankings,
                fees: form.fees,
                placements: form.placements,
                admissions: form.admissions,
                scholarships_detail: form.scholarships_detail,
                accreditations: form.accreditations,
                contact_info: form.contact_info,
                student_statistics: form.student_statistics,
                departments: form.departments.map((s) => s.trim()).filter(Boolean),
                ug_programs: form.ug_programs.map((s) => s.trim()).filter(Boolean),
                pg_programs: form.pg_programs.map((s) => s.trim()).filter(Boolean),
                phd_programs: form.phd_programs.map((s) => s.trim()).filter(Boolean),
                affiliations: form.affiliations.map((s) => s.trim()).filter(Boolean),
            };
            const res = await fetch(
                universityId
                    ? `${API_URL}/api/admin/universities/${encodeURIComponent(universityId)}`
                    : `${API_URL}/api/admin/universities`,
                {
                    method: universityId ? 'PUT' : 'POST',
                    credentials: 'include',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify(payload),
                },
            );
            const data = await res.json().catch(() => null);
            if (!res.ok) {
                setError(data?.error || 'Could not save the university.');
                return;
            }
            onSaved(universityId ? 'University updated.' : 'University created.');
        } catch {
            setError('Could not save the university.');
        } finally {
            setSaving(false);
        }
    };

    const section = (key: string, title: string, field: keyof Form, icon: string) => {
        const open = openSection === key;
        const value = form[field] as JVal;
        const count = Array.isArray(value)
            ? `${value.length} ${value.length === 1 ? 'item' : 'items'}`
            : value && typeof value === 'object'
                ? `${Object.keys(value).length} ${Object.keys(value).length === 1 ? 'field' : 'fields'}`
                : '';
        return (
            <div className="border rounded-3 mb-2 bg-white shadow-sm overflow-hidden" key={key}>
                <button type="button"
                    className="btn w-100 text-start d-flex justify-content-between align-items-center"
                    style={{ padding: '10px 14px', fontSize: 13, fontWeight: 600 }}
                    onClick={() => setOpenSection(open ? '' : key)}>
                    <span className="d-flex align-items-center gap-2">
                        <i className={`fas ${icon} text-muted`} style={{ width: 16 }} />
                        <span>{title}</span>
                        {count && (
                            <span className="badge rounded-pill text-bg-light border fw-normal" style={{ fontSize: 9.5 }}>
                                {count}
                            </span>
                        )}
                    </span>
                    <span className="text-muted" style={{ fontSize: 11 }}>{open ? 'Collapse ▲' : 'Expand ▼'}</span>
                </button>
                {open && (
                    <div className="p-3 border-top bg-white">
                        <JsonFieldEditor value={value} onChange={(next) => set(field, next as Form[typeof field])} />
                    </div>
                )}
            </div>
        );
    };

    if (loading) {
        return <div className="p-4 text-muted">Loading university…</div>;
    }

    return (
        <div className="p-3" style={{ background: '#f8fafc', borderLeft: '3px solid #9a3197' }}>
            {error && <div className="alert alert-danger py-2">{error}</div>}

            <h6 className="mb-3">{universityId ? 'Edit university' : 'Add university'}</h6>

            <div className="row g-2 mb-2">
                {text('college_name', 'Name', { span: 6, required: true })}
                {text('short_name', 'Short name', { span: 2 })}
                {text('country', 'Country', { span: 4, required: true })}
                {text('institution_type', 'Institution type', { span: 4 })}
                {text('established', 'Established', { span: 2, type: 'number' })}
                {text('website', 'Website', { span: 6 })}
                {text('location', 'Location', { span: 5 })}
                {text('campus_area', 'Campus area', { span: 3 })}
                {area('about', 'About', 4)}
                {area('summary', 'Summary', 3)}
                {area('recognition', 'Recognition', 2)}
            </div>

            <h6 className="mt-3 mb-2">Programmes &amp; departments</h6>
            <div className="row">
                <div className="col-md-6">
                    <StringListEditor label="UG programmes" items={form.ug_programs} placeholder="e.g. BSc Computer Science"
                        onChange={(v) => set('ug_programs', v)} />
                    <StringListEditor label="PG programmes" items={form.pg_programs} placeholder="e.g. Master in Management"
                        onChange={(v) => set('pg_programs', v)} />
                </div>
                <div className="col-md-6">
                    <StringListEditor label="PhD programmes" items={form.phd_programs} placeholder="e.g. PhD in Economics"
                        onChange={(v) => set('phd_programs', v)} />
                    <StringListEditor label="Departments" items={form.departments} placeholder="e.g. Faculty of Business"
                        onChange={(v) => set('departments', v)} />
                    <StringListEditor label="Affiliations" items={form.affiliations} placeholder="e.g. University of Antwerp"
                        onChange={(v) => set('affiliations', v)} />
                </div>
            </div>

            <div className="mt-4 mb-2">
                <h6 className="mb-1">Detailed sections</h6>
                <p className="text-muted mb-0" style={{ fontSize: 12 }}>
                    Open a section to edit it as a form. Simple fields sit three per row; lists and nested
                    data open as cards with their own add and remove actions.
                </p>
            </div>
            {section('rankings', 'Rankings', 'rankings', 'fa-ranking-star')}
            {section('fees', 'Fees', 'fees', 'fa-money-bill-wave')}
            {section('placements', 'Placements', 'placements', 'fa-briefcase')}
            {section('admissions', 'Admissions', 'admissions', 'fa-file-signature')}
            {section('scholarships', 'Scholarships', 'scholarships_detail', 'fa-graduation-cap')}
            {section('accreditations', 'Accreditations', 'accreditations', 'fa-certificate')}
            {section('contact', 'Contact info', 'contact_info', 'fa-address-book')}
            {section('statistics', 'Student statistics', 'student_statistics', 'fa-chart-pie')}

            <div className="d-flex justify-content-end gap-2 mt-3">
                <button type="button" className="btn btn-outline-secondary btn-sm" onClick={onCancel} disabled={saving}>Cancel</button>
                <button type="button" className="btn btn-primary btn-sm" onClick={() => void save()} disabled={saving}>
                    {saving ? 'Saving…' : universityId ? 'Save changes' : 'Create university'}
                </button>
            </div>
        </div>
    );
}
