'use client';

import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useParams } from 'next/navigation';
import { API_URL } from '@/lib/config';
import { Chart as ChartJS, ArcElement, Tooltip, Legend } from 'chart.js';
import { Pie } from 'react-chartjs-2';

ChartJS.register(ArcElement, Tooltip, Legend);

const chartColors = ['#4BC0C0', '#9966FF', '#FF9F40', '#FF6384', '#9A3197'];

interface RankFilter {
    mode?: string;
    min?: number;
    max?: number;
}

interface Academic {
    level?: string;
    gpa_score?: number;
    gpa_scale?: number;
    backlogs?: number;
}

interface Survey {
    id: string;
    academic?: Academic | null;
    country_id: string;
    discipline_id: string;
    discipline_ids?: string[];
    rank_filter?: RankFilter | null;
    scores?: TestScores | null;
    scores_error?: string;
    intake_targeting: string;
    priorities: string[];
    answers: Record<string, Record<string, string>>;
    created_at: string;
}

interface GREScore {
    overall: number;
    quant?: number;
    verbal?: number;
    awa?: number;
    taken_at?: string;
}

interface IELTSScore {
    overall: number;
    listening?: number;
    reading?: number;
    writing?: number;
    speaking?: number;
}

interface TOEFLScore {
    overall: number;
    reading?: number;
    listening?: number;
    writing?: number;
    speaking?: number;
    objective?: number;
    complete?: boolean;
    pending?: boolean;
}

interface TestScores {
    gre?: GREScore | null;
    ielts?: IELTSScore | null;
    toefl?: TOEFLScore | null;
}

interface Uni {
    id: string;
    score_fit?: string;
    score_note?: string;
    reason?: string;
    level_note?: string;
    name: string;
    address?: string;
    country_name?: string;
    attendances?: string[];
    global_ranking?: string | number;
    url: string;
}

interface Rating {
    rating: number;
    comment?: string;
}

interface ChartData {
    labels: string[];
    data: number[];
}

interface CollegeGlance {
    college_id: string;
    college_name: string;
    chart: ChartData | null;
    highlights: { label: string; value: string }[];
}

/** Address often already ends with the country ("Baku, Azerbaijan"); never print it twice. */
function locationLine(address?: string, country?: string): string {
    const a = (address || '').trim();
    const c = (country || '').trim();
    if (!a) return c || 'N/A';
    if (!c) return a;
    return a.toLowerCase().includes(c.toLowerCase()) ? a : `${a}, ${c}`;
}

function rankLabel(f?: RankFilter | null): string {
    if (!f) return 'Any ranking';
    if (f.mode === 'top' && f.max) return `Top ${f.max}`;
    if (f.mode === 'range' && f.min && f.max) return `${f.min}–${f.max}`;
    return 'Any ranking';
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

function safeUrl(url?: string): string {
    // Stored links are admin/backend-sourced — never let a javascript: or other
    // scheme execute in the student's browser.
    try {
        const u = new URL(url || '');
        if (u.protocol === 'http:' || u.protocol === 'https:') return u.toString();
    } catch { /* fall through */ }
    return '#';
}

export default function SurveyDetailPage() {
    const params = useParams();
    const id = decodeURIComponent(params.id as string);
    const [survey, setSurvey] = useState<Survey | null>(null);
    const [shortlist, setShortlist] = useState<Uni[]>([]);
    const [rating, setRating] = useState<Rating | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [disciplineNames, setDisciplineNames] = useState<string[]>([]);
    const [rankNote, setRankNote] = useState('');
    const [tier, setTier] = useState('rules');
    const [aiNote, setAiNote] = useState('');
    const [topColleges, setTopColleges] = useState<Uni[]>([]);
    const [chart, setChart] = useState<ChartData | null>(null);
    const [highlights, setHighlights] = useState<{ label: string; value: string }[]>([]);
    const [glances, setGlances] = useState<CollegeGlance[]>([]);
    const [selectedCollegeId, setSelectedCollegeId] = useState('');

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const [res, metaRes] = await Promise.all([
                fetch(`${API_URL}/api/survey/${encodeURIComponent(id)}`, { credentials: 'include' }),
                fetch(`${API_URL}/api/survey/meta`, { credentials: 'include' }),
            ]);
            if (!res.ok) {
                setError('This survey could not be found.');
                return;
            }
            const data = await res.json();
            setSurvey(data?.survey ?? null);
            setRankNote(typeof data?.rank_note === 'string' ? data.rank_note : '');
            const ids: string[] = Array.isArray(data?.survey?.discipline_ids) && data.survey.discipline_ids.length > 0
                ? data.survey.discipline_ids
                : (data?.survey?.discipline_id ? [data.survey.discipline_id] : []);
            if (metaRes.ok && ids.length > 0) {
                const meta = await metaRes.json();
                const lookup = new Map<string, string>(
                    (meta?.disciplines || []).map((d: { id: string; name: string }) => [d.id, d.name]),
                );
                setDisciplineNames(ids.map((id) => lookup.get(id) || id));
            } else {
                setDisciplineNames(ids);
            }
            const list: Uni[] = Array.isArray(data?.shortlist) ? data.shortlist : [];
            setShortlist(list);
            setChart(data?.chart && Array.isArray(data.chart.labels) && Array.isArray(data.chart.data) ? data.chart : null);
            setHighlights(Array.isArray(data?.highlights) ? data.highlights : []);
            const glanceList: CollegeGlance[] = Array.isArray(data?.glances) ? data.glances : [];
            setGlances(glanceList);
            // Point the dropdown at the top shortlisted college, but skip a
            // college with no metrics so the chart is never empty when another
            // shortlisted college has data.
            const firstWithData = glanceList.find(
                (g) => (g.chart?.data?.some((n) => n > 0)) || (g.highlights?.length ?? 0) > 0,
            ) ?? glanceList[0];
            setSelectedCollegeId(firstWithData?.college_id || list[0]?.id || '');
            setTopColleges(Array.isArray(data?.top_colleges) ? data.top_colleges : []);
            setTier(typeof data?.tier === 'string' ? data.tier : 'rules');
            setAiNote(typeof data?.note === 'string' ? data.note : '');
            setRating(data?.rating ?? null);
        } catch {
            setError('Could not load this survey.');
        } finally {
            setLoading(false);
        }
    }, [id]);

    useEffect(() => {
        void load();
    }, [load]);

    const selectedGlance = glances.find((g) => g.college_id === selectedCollegeId) ?? glances[0] ?? null;
    const activeChart = selectedGlance ? selectedGlance.chart : chart;
    const activeHighlights = selectedGlance ? selectedGlance.highlights : highlights;
    const activeCollegeName = selectedGlance?.college_name || '';

    return (
        <div className="analytics-report">
            <div className="d-flex justify-content-between align-items-center mb-3">
                <h3 className="mb-0">Survey Details</h3>
                <div className="d-flex gap-2">
                    <Link href="/student/survey/history" className="btn btn-outline-secondary btn-sm">
                        <i className="fa-solid fa-arrow-left me-2" /> All Surveys
                    </Link>
                    <Link href="/student/survey" className="btn btn-primary btn-sm">Retake Survey</Link>
                </div>
            </div>

            {error && <div className="alert alert-danger">{error}</div>}
            {loading ? (
                <div className="text-muted py-5 text-center">Loading survey…</div>
            ) : survey ? (
                <>
                    <div className="card mb-4" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                        <div className="card-body">
                            <div className="row g-3">
                                <div className="col-md-3"><strong>Country:</strong><div>{survey.country_id || '—'}</div></div>
                                <div className="col-md-3">
                                    <strong>Discipline:</strong>
                                    <div>
                                        {disciplineNames.length > 0
                                            ? disciplineNames.map((name, i) => <span key={`disc-${i}`} className="d-block">{name}</span>)
                                            : (survey.discipline_id || '—')}
                                    </div>
                                </div>
                                <div className="col-md-3">
                                    <strong>Intake:</strong><div>{survey.intake_targeting || '—'}</div>
                                    <small className="text-muted">Ranking: {rankLabel(survey.rank_filter)}</small>
                                </div>
                                {survey.academic && (survey.academic.level || survey.academic.gpa_score) && (
                                    <div className="col-md-3">
                                        <strong>Academic:</strong>
                                        <div>
                                            {survey.academic.level
                                                ? `${survey.academic.level[0].toUpperCase()}${survey.academic.level.slice(1)}'s`
                                                : '—'}
                                        </div>
                                        {survey.academic.gpa_score ? (
                                            <small className="text-muted">
                                                {survey.academic.gpa_score}/{survey.academic.gpa_scale}
                                                {survey.academic.backlogs ? ` · ${survey.academic.backlogs} backlog(s)` : ''}
                                            </small>
                                        ) : null}
                                    </div>
                                )}
                                <div className="col-md-3"><strong>Taken:</strong><div>{fmt(survey.created_at)}</div></div>
                                <div className="col-12">
                                    <strong>Priorities:</strong>{' '}
                                    {(survey.priorities || []).join(', ') || '—'}
                                </div>
                                <div className="col-12">
                                    <strong>Your rating:</strong>{' '}
                                    {rating ? (
                                        <span>
                                            {(() => {
                                                const clamped = Math.max(1, Math.min(5, Number(rating.rating) || 0));
                                                return (
                                                    <>
                                                        <span style={{ color: '#f59e0b' }}>{'★'.repeat(clamped)}</span>
                                                        <span className="text-muted">{'☆'.repeat(5 - clamped)}</span>
                                                    </>
                                                );
                                            })()}
                                            {rating.comment ? <span className="text-muted ms-2">“{rating.comment}”</span> : null}
                                        </span>
                                    ) : (
                                        <span className="text-muted">Not rated yet</span>
                                    )}
                                </div>
                            </div>
                        </div>
                    </div>

                    <div className="row g-3 mb-4">
                        <div className="col-lg-5">
                            <div className="chart-card h-100">
                                <h4 className="survey-title d-flex flex-wrap justify-content-between align-items-center gap-2">
                                    <span><i className="fas fa-chart-pie me-2" />University at a glance</span>
                                </h4>
                                {shortlist.length > 0 && (
                                    <select
                                        className="form-select form-select-sm mb-3"
                                        aria-label="Choose a shortlisted university"
                                        value={selectedCollegeId}
                                        onChange={(e) => setSelectedCollegeId(e.target.value)}
                                    >
                                        {shortlist.map((u) => (
                                            <option key={u.id} value={u.id}>{u.name}</option>
                                        ))}
                                    </select>
                                )}
                                <div className="row align-items-center g-2">
                                    <div className="col-6 col-md-5">
                                        <div style={{ display: 'flex', justifyContent: 'center', alignItems: 'center', maxWidth: 190, margin: '0 auto' }}>
                                            {activeChart && activeChart.data.some((n) => n > 0) ? (
                                                <Pie
                                                    data={{
                                                        // Zero series are dropped: an empty slice reads
                                                        // as "none" when it usually means "not published".
                                                        labels: activeChart.labels.filter((_, i) => (activeChart.data[i] || 0) > 0),
                                                        datasets: [{
                                                            data: activeChart.data.filter((n) => n > 0),
                                                            backgroundColor: chartColors.filter((_, i) => (activeChart.data[i] || 0) > 0),
                                                        }],
                                                    }}
                                                    options={{
                                                        plugins: { legend: { display: false } },
                                                        animation: { duration: 1500, easing: 'easeOutQuart' },
                                                    }}
                                                />
                                            ) : (
                                                <div className="text-muted py-5 text-center">No metrics for this college.</div>
                                            )}
                                        </div>
                                    </div>
                                    {activeHighlights.length > 0 && (
                                        <div className="col-6 col-md-7">
                                            <div className="text-muted mb-2" style={{ fontSize: 12 }}>
                                                {activeCollegeName ? `${activeCollegeName} — at a glance` : 'At a glance'}
                                            </div>
                                            <ul className="list-unstyled mb-0">
                                                {activeHighlights.slice(0, 5).map((h, i) => (
                                                    <li
                                                        key={h.label}
                                                        className="d-flex align-items-center justify-content-between border-bottom py-1"
                                                        style={{ fontSize: 12.5 }}
                                                    >
                                                        <span className="d-flex align-items-center gap-2 text-muted">
                                                            <span
                                                                aria-hidden
                                                                style={{
                                                                    width: 10,
                                                                    height: 10,
                                                                    borderRadius: '50%',
                                                                    flex: '0 0 auto',
                                                                    backgroundColor: chartColors[i % chartColors.length],
                                                                }}
                                                            />
                                                            {h.label}
                                                        </span>
                                                        <strong className="text-end ms-3">{h.value}</strong>
                                                    </li>
                                                ))}
                                            </ul>
                                        </div>
                                    )}
                                </div>
                            </div>
                        </div>

                        <div className="col-lg-7">
                            <div className="last-survey-card h-100">
                                <div className="survey-answers">
                                    <h4 className="text-center fw-bold">Survey Answers</h4>
                                    <ul className="answers-list">
                                        {Object.entries(survey.answers || {}).map(([priority, answers]) => (
                                            <li key={priority}>
                                                <div className="priority-box">
                                                    <strong>
                                                        {priority.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase())}
                                                    </strong>
                                                </div>
                                                <div className="nested-box">
                                                    <ul className="nested-list">
                                                        {Object.entries(answers || {}).map(([q, a]) => (
                                                            <li key={q}>
                                                                <strong>{q}:</strong>{' '}
                                                                {a || 'N/A'}
                                                            </li>
                                                        ))}
                                                    </ul>
                                                </div>
                                            </li>
                                        ))}
                                    </ul>
                                    {Object.keys(survey.answers || {}).length === 0 && (
                                        <div className="text-muted text-center py-4">
                                            No survey answers were recorded for this survey.
                                        </div>
                                    )}
                                </div>
                            </div>
                        </div>
                    </div>

                    <h4 className="mb-2">Shortlisted Universities</h4>
                    {tier === 'rag' && <span className="badge bg-primary mb-2">Ranked by AI</span>}
                    {tier === 'vector' && <span className="badge bg-secondary mb-2">AI semantic match</span>}
                    {aiNote && <div className="alert alert-info py-2" role="status">{aiNote}</div>}
                    {rankNote && (
                        <div className="alert alert-warning py-2" role="status">{rankNote}</div>
                    )}
                    <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                        <div className="table-responsive">
                            <table className="table table-bordered table-striped mb-0 align-middle" style={{ fontSize: 13 }}>
                                <thead style={{ backgroundColor: '#dd6236', color: '#fff' }}>
                                    <tr>
                                        <th>University</th>
                                        <th>Location</th>
                                        <th>Attendance</th>
                                        <th>Global Ranking</th>
                                        <th>Your fit</th>
                                        <th>Why</th>
                                        <th>Action</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {shortlist.length === 0 ? (
                                        <tr><td colSpan={7} className="text-center py-4 text-muted">No shortlist saved for this survey.</td></tr>
                                    ) : (
                                        shortlist.map((u) => (
                                            <tr key={u.id}>
                                                <td>
                                                    <Link href={safeUrl(u.url)}>{u.name}</Link>
                                                    {u.level_note && (
                                                        <div className="small text-muted">{u.level_note}</div>
                                                    )}
                                                </td>
                                                <td>{locationLine(u.address, u.country_name)}</td>
                                                <td>{(u.attendances || []).join(' / ') || 'N/A'}</td>
                                                <td>{u.global_ranking ?? 'N/A'}</td>
                                                <td>
                                                    {u.score_fit === 'meets' && <span className="badge bg-success">Meets</span>}
                                                    {u.score_fit === 'below' && <span className="badge bg-danger">Below</span>}
                                                    {u.score_fit === 'unknown' && <span className="badge bg-secondary">Check</span>}
                                                    {!u.score_fit && <span className="text-muted">—</span>}
                                                    {u.score_note && (
                                                        <div className="small text-muted mt-1" style={{ maxWidth: 220 }}>{u.score_note}</div>
                                                    )}
                                                </td>
                                                <td style={{ maxWidth: 260 }}>{u.reason || '—'}</td>
                                                <td><Link href={safeUrl(u.url)}>Visit Page</Link></td>
                                            </tr>
                                        ))
                                    )}
                                </tbody>
                            </table>
                        </div>
                    </div>

                    {topColleges.length > 0 && (
                        <>
                            <h4 className="mt-4 mb-3">Top colleges for you</h4>
                            <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                                <div className="card-body">
                                    <ol className="mb-0 ps-3" style={{ fontSize: 14 }}>
                                        {topColleges.map((u) => (
                                            <li key={`top-${u.id}`} className="mb-1">
                                                <strong>{u.name}</strong>
                                                {u.country_name ? ` — ${u.country_name}` : ''}
                                                {u.global_ranking ? ` (rank ${u.global_ranking})` : ''}
                                            </li>
                                        ))}
                                    </ol>
                                </div>
                            </div>
                        </>
                    )}
                </>
            ) : null}
        </div>
    );
}
