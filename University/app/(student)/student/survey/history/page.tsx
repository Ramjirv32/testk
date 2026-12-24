'use client';

import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { API_URL } from '@/lib/config';
import Pagination from '@/components/admin/AdminPagination';

interface SurveyRow {
    id: string;
    country_name: string;
    discipline: string;
    disciplines?: string[];
    rank_target?: string;
    intake_targeting: string;
    priorities: string[];
    shortlist_count: number;
    rating?: number;
    rating_comment?: string;
    created_at: string;
}

interface Option {
    id: string;
    name: string;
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

const RANKING_OPTIONS = [
    { value: '', label: 'Any ranking' },
    { value: 'any', label: 'No preference' },
    { value: 'top 50', label: 'Top 50' },
    { value: 'top 100', label: 'Top 100' },
    { value: 'top 200', label: 'Top 200' },
    { value: 'top 500', label: 'Top 500' },
    { value: 'top 1000', label: 'Top 1000' },
    { value: 'range', label: 'Custom range' },
    { value: 'ai', label: 'Decide by AI' },
];

const PAGE_SIZE = 20;

export default function SurveyHistoryPage() {
    const [rows, setRows] = useState<SurveyRow[]>([]);
    const [total, setTotal] = useState(0);
    const [pages, setPages] = useState(1);
    const [page, setPage] = useState(1);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');

    const [countries, setCountries] = useState<Option[]>([]);
    const [disciplines, setDisciplines] = useState<Option[]>([]);

    const [filters, setFilters] = useState({
        q: '',
        country: '',
        discipline: '',
        ranking: '',
        intake: '',
        from: '',
        to: '',
    });
    const [query, setQuery] = useState('');

    const [ratingFor, setRatingFor] = useState<SurveyRow | null>(null);
    const [rating, setRating] = useState(5);
    const [comment, setComment] = useState('');
    const [saving, setSaving] = useState(false);

    // Debounce the keyword box so typing does not fire a request per keystroke.
    useEffect(() => {
        const t = setTimeout(() => setQuery(filters.q.trim()), 300);
        return () => clearTimeout(t);
    }, [filters.q]);

    useEffect(() => {
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/survey/meta`, { credentials: 'include' });
                if (!res.ok) return;
                const meta = await res.json();
                setCountries(Array.isArray(meta?.countries) ? meta.countries : []);
                setDisciplines(Array.isArray(meta?.disciplines) ? meta.disciplines : []);
            } catch {
                /* filters simply stay text-only */
            }
        })();
    }, []);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        const params = new URLSearchParams({ page: String(page), page_size: String(PAGE_SIZE) });
        if (query) params.set('q', query);
        if (filters.country) params.set('country', filters.country);
        if (filters.discipline) params.set('discipline', filters.discipline);
        if (filters.ranking) params.set('ranking', filters.ranking);
        if (filters.intake.trim()) params.set('intake', filters.intake.trim());
        if (filters.from) params.set('from', filters.from);
        if (filters.to) params.set('to', filters.to);

        try {
            const res = await fetch(`${API_URL}/api/survey/history?${params.toString()}`, { credentials: 'include' });
            if (!res.ok) {
                setError('Could not load your survey history.');
                return;
            }
            const data = await res.json();
            setRows(Array.isArray(data?.surveys) ? data.surveys : []);
            setTotal(Number(data?.total) || 0);
            setPages(Math.max(1, Number(data?.pages) || 1));
            if (data?.filters) {
                // History-specific: includes countries/fields no longer in the
                // catalogue but present in this student's older surveys.
                setCountries((data.filters.countries || []).map((name: string) => ({ id: name, name })));
                setDisciplines(Array.isArray(data.filters.disciplines) ? data.filters.disciplines : []);
            }
        } catch {
            setError('Could not load your survey history.');
        } finally {
            setLoading(false);
        }
    }, [page, query, filters.country, filters.discipline, filters.ranking, filters.intake, filters.from, filters.to]);

    useEffect(() => {
        void load();
    }, [load]);

    // Any filter change starts from the first page.
    const setFilter = (key: keyof typeof filters, value: string) => {
        setFilters((prev) => ({ ...prev, [key]: value }));
        setPage(1);
    };

    const resetFilters = () => {
        setFilters({ q: '', country: '', discipline: '', ranking: '', intake: '', from: '', to: '' });
        setQuery('');
        setPage(1);
    };

    const filtersActive =
        Boolean(filters.q || filters.country || filters.discipline || filters.ranking || filters.intake || filters.from || filters.to);

    const openRating = (row: SurveyRow) => {
        setRatingFor(row);
        setRating(row.rating || 5);
        setComment(row.rating_comment || '');
        setNotice('');
    };

    const saveRating = async () => {
        if (!ratingFor) return;
        setSaving(true);
        try {
            const res = await fetch(`${API_URL}/api/survey/${encodeURIComponent(ratingFor.id)}/rating`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ rating, comment }),
            });
            if (!res.ok) {
                setNotice('Could not save your rating. Please try again.');
                return;
            }
            setRatingFor(null);
            setNotice('Thanks for rating this survey.');
            await load();
        } catch {
            setNotice('Could not save your rating. Please try again.');
        } finally {
            setSaving(false);
        }
    };

    return (
        <div className="analytics-report">
            <div className="d-flex justify-content-between align-items-center mb-3">
                <h3 className="mb-0">My Surveys</h3>
                <div className="d-flex gap-2">
                    <Link href="/student/survey" className="btn btn-primary btn-sm">
                        <i className="fa-solid fa-plus me-2" /> New Survey
                    </Link>
                    <Link href="/student" className="btn btn-outline-secondary btn-sm">
                        Dashboard
                    </Link>
                </div>
            </div>

            <div className="card mb-3" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                <div className="card-body p-3">
                    <div className="row g-2 align-items-end">
                        <div className="col-12 col-lg-4">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>Search</label>
                            <input
                                type="search"
                                className="form-control form-control-sm"
                                placeholder="Country, field, intake…"
                                value={filters.q}
                                onChange={(e) => setFilter('q', e.target.value)}
                            />
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>Country</label>
                            <select
                                className="form-select form-select-sm"
                                value={filters.country}
                                onChange={(e) => setFilter('country', e.target.value)}
                            >
                                <option value="">All countries</option>
                                {countries.map((c) => (
                                    <option key={c.id} value={c.name}>{c.name}</option>
                                ))}
                            </select>
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>Discipline</label>
                            <select
                                className="form-select form-select-sm"
                                value={filters.discipline}
                                onChange={(e) => setFilter('discipline', e.target.value)}
                            >
                                <option value="">All disciplines</option>
                                {disciplines.map((d) => (
                                    <option key={d.id} value={d.id}>{d.name}</option>
                                ))}
                            </select>
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>Ranking</label>
                            <select
                                className="form-select form-select-sm"
                                value={filters.ranking}
                                onChange={(e) => setFilter('ranking', e.target.value)}
                            >
                                {RANKING_OPTIONS.map((o) => (
                                    <option key={o.value} value={o.value}>{o.label}</option>
                                ))}
                            </select>
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>Intake</label>
                            <input
                                type="text"
                                className="form-control form-control-sm"
                                placeholder="e.g. 2027"
                                value={filters.intake}
                                onChange={(e) => setFilter('intake', e.target.value)}
                            />
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>From</label>
                            <input
                                type="date"
                                className="form-control form-control-sm"
                                value={filters.from}
                                onChange={(e) => setFilter('from', e.target.value)}
                            />
                        </div>
                        <div className="col-6 col-lg-2">
                            <label className="form-label mb-1" style={{ fontSize: 12 }}>To</label>
                            <input
                                type="date"
                                className="form-control form-control-sm"
                                value={filters.to}
                                onChange={(e) => setFilter('to', e.target.value)}
                            />
                        </div>
                    </div>
                    {filtersActive && (
                        <div className="d-flex justify-content-between align-items-center mt-2">
                            <small className="text-muted">{total} matching survey{total === 1 ? '' : 's'}</small>
                            <button type="button" className="btn btn-link btn-sm p-0" onClick={resetFilters}>
                                Clear filters
                            </button>
                        </div>
                    )}
                </div>
            </div>

            {notice && <div className="alert alert-info">{notice}</div>}
            {error && <div className="alert alert-danger">{error}</div>}

            <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                <div className="table-responsive">
                    <table className="table table-bordered table-striped mb-0 align-middle" style={{ fontSize: 13 }}>
                        <thead style={{ backgroundColor: '#dd6236', color: '#fff' }}>
                            <tr>
                                <th>S.No</th>
                                <th>Taken</th>
                                <th>Country</th>
                                <th>Discipline</th>
                                <th>Ranking</th>
                                <th>Intake</th>
                                <th>Shortlist</th>
                                <th>Rating</th>
                                <th>Actions</th>
                            </tr>
                        </thead>
                        <tbody>
                            {loading ? (
                                <tr><td colSpan={9} className="text-center py-4 text-muted">Loading…</td></tr>
                            ) : rows.length === 0 ? (
                                <tr>
                                    <td colSpan={9} className="text-center py-4 text-muted">
                                        {filtersActive ? 'No surveys match these filters.' : 'No surveys yet. Start with Find Your Fit.'}
                                    </td>
                                </tr>
                            ) : (
                                rows.map((row, index) => (
                                    <tr key={row.id}>
                                        <td>{(page - 1) * PAGE_SIZE + index + 1}</td>
                                        <td>{fmt(row.created_at)}</td>
                                        <td>{row.country_name || '—'}</td>
                                        <td>
                                            {row.disciplines && row.disciplines.length > 0
                                                ? row.disciplines.map((d, i) => (
                                                    <span key={`${row.id}-d-${i}`} className="d-block">{d}</span>
                                                ))
                                                : (row.discipline || '—')}
                                        </td>
                                        <td>{row.rank_target || 'Any'}</td>
                                        <td>{row.intake_targeting || '—'}</td>
                                        <td>{row.shortlist_count || 0} universities</td>
                                        <td>
                                            {'★'.repeat(row.rating || 0)}
                                            <span className="text-muted">{'☆'.repeat(5 - (row.rating || 0))}</span>
                                        </td>
                                        <td className="text-nowrap">
                                            <Link href={`/student/survey/${encodeURIComponent(row.id)}`} className="btn btn-sm btn-link p-1">
                                                View
                                            </Link>
                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => openRating(row)}>
                                                {row.rating ? 'Edit rating' : 'Rate'}
                                            </button>
                                            <Link href="/student/survey" className="btn btn-sm btn-link p-1">
                                                Retake
                                            </Link>
                                        </td>
                                    </tr>
                                ))
                            )}
                        </tbody>
                    </table>
                </div>
            </div>

            <Pagination page={page} totalPages={pages} total={total} onChange={setPage} itemLabel="surveys" />

            {ratingFor && (
                <div
                    style={{
                        position: 'fixed', inset: 0, zIndex: 1080,
                        backgroundColor: 'rgba(7,6,66,0.45)',
                        display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 16,
                    }}
                    onClick={() => (saving ? null : setRatingFor(null))}
                >
                    <div
                        className="card border-0 shadow-lg"
                        style={{ width: '100%', maxWidth: 440, borderRadius: 10 }}
                        onClick={(e) => e.stopPropagation()}
                    >
                        <div className="card-header" style={{ backgroundColor: '#070642', color: '#fff' }}>
                            <h5 className="mb-0" style={{ fontSize: 16 }}>Rate this survey</h5>
                        </div>
                        <div className="card-body">
                            <p className="text-muted" style={{ fontSize: 13 }}>
                                How useful were the shortlist and answers from this survey?
                            </p>
                            <div className="d-flex gap-2 mb-3">
                                {[1, 2, 3, 4, 5].map((n) => (
                                    <button
                                        key={n}
                                        type="button"
                                        className="btn btn-link p-0"
                                        style={{ fontSize: 28, color: n <= rating ? '#f59e0b' : '#d1d5db', textDecoration: 'none' }}
                                        onClick={() => setRating(n)}
                                        aria-label={`${n} star${n > 1 ? 's' : ''}`}
                                    >
                                        ★
                                    </button>
                                ))}
                            </div>
                            <label className="form-label">Comment (optional)</label>
                            <textarea
                                className="form-control"
                                rows={3}
                                maxLength={500}
                                value={comment}
                                onChange={(e) => setComment(e.target.value)}
                                placeholder="What worked or what could be better?"
                            />
                        </div>
                        <div className="card-body border-top d-flex justify-content-end gap-2 pt-3">
                            <button type="button" className="btn btn-outline-secondary" onClick={() => setRatingFor(null)} disabled={saving}>
                                Cancel
                            </button>
                            <button type="button" className="btn btn-primary px-4" onClick={() => void saveRating()} disabled={saving}>
                                {saving ? 'Saving…' : 'Save rating'}
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
