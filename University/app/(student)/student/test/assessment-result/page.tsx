'use client';

import LoadingScreen from '@/components/LoadingScreen';
import { Suspense, useEffect, useMemo, useState } from 'react';
import { useSearchParams, useRouter } from 'next/navigation';
import Link from 'next/link';
import { useAuth } from '@/contexts/AuthContext';
import { API_URL } from '@/lib/config';

const endpoints: Record<string, { slug: string; label: string; color: string }> = {
    mbti: { slug: 'mbti', label: 'MBTI Test', color: '#9a3197' },
    cognitive: { slug: 'cognitive', label: 'Cognitive Test', color: '#f59e0b' },
    psychometric: { slug: 'psychometric', label: 'Psychometric', color: '#9a3197' },
    pescio: { slug: 'pescio', label: 'PESCIO Test', color: '#5e1c5c' },
    behavioral: { slug: 'behavioral', label: 'Behavioral', color: '#059669' },
};

const OPTION_LABELS = ['A', 'B', 'C', 'D', 'E', 'F'];

function AssessmentAttemptResultContent() {
    const params = useSearchParams();
    const router = useRouter();
    const { user, token, isLoading } = useAuth();
    const [result, setResult] = useState<any>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [terminated, setTerminated] = useState(false);
    const type = (params.get('type') || '').toLowerCase();
    const resultId = params.get('id') || '';
    const urlTerminated = params.get('terminated') === '1';
    const meta = endpoints[type];
    const optionBase = (type === 'cognitive' || type === 'pescio') ? 0 : 1;

    useEffect(() => {
        if (!isLoading && !user) { router.push('/login'); return; }
        if (!user || !token) return;
        if (!meta || !resultId) { setError('This result link is invalid.'); setLoading(false); return; }
        fetch(`${API_URL}/api/${meta.slug}/result?id=${encodeURIComponent(resultId)}`, { credentials: 'include' })
            .then(async (res) => {
                // Guard the JSON parse: a network-truncated or HTML error page
                // must surface as a readable message, not "Unexpected end of JSON input".
                const data = await res.json().catch(() => null);
                if (!res.ok) {
                    throw new Error((data && typeof data.error === 'string' && data.error) || 'Could not load this result. Please try again.');
                }
                if (!data || !data.result) {
                    throw new Error('The service returned an invalid response. Please try again.');
                }
                setResult(data.result);
                // Server state is the only trusted source; the ?terminated flag
                // is forgeable and must not drive the malpractice presentation.
                setTerminated(!!data.result?.terminated);
            })
            .catch((e) => {
                const msg = e instanceof TypeError
                    ? 'Could not reach the service. Please check your connection and try again.'
                    : (e.message || 'Could not load this result.');
                setError(msg);
            })
            .finally(() => setLoading(false));
    }, [user, token, isLoading, type, resultId, router, meta]);

    const stats = useMemo(() => {
        if (!result) return null;
        const answers: any[] = result.answers || [];
        const graded = answers.filter((a) => typeof a.correct_option === 'number' && a.correct_option >= 0);
        const correct = graded.filter((a) => a.is_correct).length;
        const maxScore = result.max_score && result.max_score > 0 ? result.max_score : (graded.length || answers.length || result.total_questions || 0);
        // If total_score is already a 0-100 scale (cognitive), percentage == total_score
        const rawPct = result.percentage && result.percentage > 0
            ? result.percentage
            : (maxScore > 0 && result.total_score <= maxScore ? (result.total_score / maxScore) * 100 : result.total_score);
        const pct = Math.min(100, Math.max(0, rawPct || 0)).toFixed(2);
        return { answers, graded, correct, maxScore, pct };
    }, [result]);

    if (loading) {
        return (
            <main style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', background: '#faf4ec' }}>
                <div style={{ color: '#9a3197', fontWeight: 600 }}>Loading report…</div>
            </main>
        );
    }

    const color = '#9a3197'; // single TRU brand color for all test reports

    // Only an objective test gets a per-question verdict column. Cognitive
    // receives right/wrong with the answer key redacted; any result that still
    // carries graded answers renders its own verdicts.
    const showVerdict = type === 'cognitive' || (stats ? stats.graded.length > 0 : false);

    return (
        <main style={{ minHeight: '100vh', padding: '32px 20px', background: '#faf4ec' }}>
            <div style={{ maxWidth: '860px', margin: '0 auto' }}>
                {/* Header */}
                <div style={{
                    background: `linear-gradient(135deg, ${color}, ${color}cc)`,
                    borderRadius: '16px', padding: '28px 32px', color: 'white',
                    boxShadow: '0 4px 16px rgba(0,0,0,0.12)', marginBottom: '20px'
                }}>
                    <div style={{ fontSize: '12px', fontWeight: 700, letterSpacing: '1px', opacity: 0.85, textTransform: 'uppercase' }}>
                        {meta?.label || type} · Attempt Report
                    </div>
                    <h1 style={{ fontSize: '28px', fontWeight: 800, margin: '6px 0 4px' }}>
                        {/* A personality inventory has no score, so the headline is
                            the type itself, never a misleading 0%. The interest
                            inventory headlines its dominant area. */}
                        {type === 'mbti'
                            ? (result?.mbti_type || 'Test Result')
                            : type === 'pescio'
                                ? (result?.top_category || 'Interest Profile')
                                : (stats ? `${stats.pct}%` : 'Test Result')}
                    </h1>
                    <div className="d-flex justify-content-between align-items-end flex-wrap gap-3">
                        <div style={{ fontSize: '14px', opacity: 0.9 }}>
                            Completed {result?.completed_at ? new Date(result.completed_at).toLocaleString('en-US', { dateStyle: 'long', timeStyle: 'short' }) : '—'}
                            {result?.total_time_spent ? ` · Time spent ${Math.round(result.total_time_spent / 60) || 1} min` : ''}
                        </div>
                        {!terminated && result && (
                            <a
                                href={`${API_URL}/api/certificates/${meta?.slug || type}/${encodeURIComponent(resultId)}`}
                                target="_blank"
                                rel="noreferrer"
                                className="btn btn-light btn-sm fw-semibold"
                                style={{ color: '#070642' }}
                            >
                                <i className="fas fa-award me-2" /> Download certificate
                            </a>
                        )}
                    </div>
                </div>

                {terminated && (
                    <div style={{ backgroundColor: '#fef2f2', border: '1px solid #fca5a5', borderRadius: '12px', padding: '16px 20px', marginBottom: '20px', display: 'flex', gap: '12px', alignItems: 'flex-start' }}>
                        <span style={{ fontSize: '20px', lineHeight: 1.2 }}>⚠️</span>
                        <div>
                            <div style={{ fontSize: '14px', fontWeight: 700, color: '#b91c1c', marginBottom: '2px' }}>Test terminated for malpractice</div>
                            <div style={{ fontSize: '13px', color: '#7f1d1d' }}>
                                You reached the maximum number of integrity violations, so the test was submitted automatically. The score below reflects the answers recorded before termination.
                            </div>
                        </div>
                    </div>
                )}

                {error || !result ? (
                    <div style={{ backgroundColor: 'white', borderRadius: '12px', padding: '40px', textAlign: 'center', boxShadow: '0 2px 8px rgba(0,0,0,0.1)' }}>
                        <p style={{ color: '#b91c1c', fontWeight: 600 }}>{error || 'Result not found.'}</p>
                    </div>
                ) : (
                    <>
                        {/* Stat cards — each test category reports what it actually
                            measures. Ability/trait tests show a score; the MBTI
                            personality type and the PESCIO interest inventory do
                            not have a meaningful "score / max" exam mark. */}
                        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(170px, 1fr))', gap: '14px', marginBottom: '20px' }}>
                            {(() => {
                                const cards: { label: string; value: string }[] = [];
                                if (type === 'mbti') {
                                    cards.push({ label: 'Personality Type', value: result.mbti_type || result.mbtiType || '—' });
                                } else if (type === 'pescio') {
                                    cards.push({ label: 'Top Interest', value: result.top_category || '—' });
                                } else {
                                    // Cognitive stores a 0-100 mark; older records may
                                    // still carry max_score 0, so fall back to 100.
                                    const shownMax = result.max_score && result.max_score > 0
                                        ? result.max_score
                                        : (type === 'cognitive' ? 100 : stats!.maxScore);
                                    cards.push({ label: 'Score', value: `${result.total_score ?? '—'} / ${shownMax || '—'}` });
                                    cards.push({ label: 'Percentage', value: `${stats!.pct}%` });
                                }
                                cards.push({ label: 'Questions Answered', value: String(stats!.answers.length) });

                                // Only an objective test has a correct/total count.
                                if (type === 'cognitive' && typeof result.correct_answers === 'number') {
                                    cards.push({
                                        label: 'Correct Answers',
                                        value: `${result.correct_answers} / ${result.total_questions || stats!.answers.length}`,
                                    });
                                } else if (stats!.graded.length > 0) {
                                    cards.push({ label: 'Correct Answers', value: `${stats!.correct} / ${stats!.graded.length}` });
                                }

                                return cards.map((c) => (
                                    <div key={c.label} style={{ backgroundColor: 'white', borderRadius: '12px', padding: '18px', boxShadow: '0 2px 8px rgba(0,0,0,0.08)' }}>
                                        <div style={{ fontSize: '12px', color: '#6b7280', fontWeight: 600 }}>{c.label}</div>
                                        <div style={{ fontSize: '26px', fontWeight: 800, color: '#1f2937', marginTop: '4px' }}>{c.value}</div>
                                    </div>
                                ));
                            })()}
                        </div>

                        {/* Personality / interpretation */}
                        {result.mbti_type && (
                            <div style={{ backgroundColor: 'white', borderRadius: '12px', padding: '22px', boxShadow: '0 2px 8px rgba(0,0,0,0.08)', marginBottom: '20px', textAlign: 'center' }}>
                                <div style={{ fontSize: '13px', color: '#6b7280', fontWeight: 600 }}>Your Personality Type</div>
                                <div style={{ fontSize: '36px', fontWeight: 800, color, marginTop: '4px' }}>{result.mbti_type}</div>
                            </div>
                        )}

                        {/* MBTI preference breakdown — explains how the four-letter
                            type was derived. Each score is a net count: a positive
                            value leans to the first letter, negative to the second. */}
                        {type === 'mbti' && [
                            { first: 'E', second: 'I', name: 'Extraversion vs Introversion', score: Number(result.extroversion_introversion) || 0 },
                            { first: 'S', second: 'N', name: 'Sensing vs Intuition', score: Number(result.sensing_intuition) || 0 },
                            { first: 'T', second: 'F', name: 'Thinking vs Feeling', score: Number(result.thinking_feeling) || 0 },
                            { first: 'J', second: 'P', name: 'Judging vs Perceiving', score: Number(result.judging_perceiving) || 0 },
                        ].some((p) => p.score !== 0) && (
                            <div style={{ backgroundColor: 'white', borderRadius: '12px', padding: '22px', boxShadow: '0 2px 8px rgba(0,0,0,0.08)', marginBottom: '20px' }}>
                                <h2 style={{ fontSize: '16px', fontWeight: 700, color: '#1f2937', margin: '0 0 14px' }}>How your type was derived</h2>
                                {[
                                    { first: 'E', second: 'I', name: 'Extraversion vs Introversion', score: Number(result.extroversion_introversion) || 0 },
                                    { first: 'S', second: 'N', name: 'Sensing vs Intuition', score: Number(result.sensing_intuition) || 0 },
                                    { first: 'T', second: 'F', name: 'Thinking vs Feeling', score: Number(result.thinking_feeling) || 0 },
                                    { first: 'J', second: 'P', name: 'Judging vs Perceiving', score: Number(result.judging_perceiving) || 0 },
                                ].map((p) => {
                                    // Matches the backend: a positive net leans to the
                                    // first letter; zero falls back to the second (I, N,
                                    // F, P), so a 0 never flips the reported type.
                                    const dominant = p.score > 0 ? p.first : p.second;
                                    return (
                                        <div key={p.name} style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10 }}>
                                            <span style={{ flex: '0 0 26px', textAlign: 'center', fontWeight: 800, color: dominant === p.first ? color : '#cbd5e1' }}>{p.first}</span>
                                            <div style={{ flex: 1 }}>
                                                <div style={{ fontSize: 11, color: '#6b7280', fontWeight: 600, marginBottom: 3 }}>{p.name}</div>
                                                <div style={{ height: 6, borderRadius: 3, backgroundColor: '#f3f4f6', overflow: 'hidden' }}>
                                                    <div style={{ height: '100%', width: `${Math.min(100, Math.abs(p.score) * 10 + 50)}%`, backgroundColor: color, borderRadius: 3 }} />
                                                </div>
                                            </div>
                                            <span style={{ flex: '0 0 26px', textAlign: 'center', fontWeight: 800, color: dominant === p.second ? color : '#cbd5e1' }}>{p.second}</span>
                                            <span style={{ flex: '0 0 74px', textAlign: 'right', fontSize: 11, color: '#6b7280' }}>net {p.score > 0 ? '+' : ''}{p.score}</span>
                                        </div>
                                    );
                                })}
                                <p style={{ fontSize: 12, color: '#9ca3af', margin: '6px 0 0' }}>
                                    A personality inventory has no right or wrong answers — each choice only shifts the balance toward one preference.
                                </p>
                            </div>
                        )}

                        {/* PESCIO interest profile — the six category scores are the
                            actual result of this inventory, so rank them by the
                            percentage of each category's maximum (categories hold
                            different numbers of questions). */}
                        {type === 'pescio' && (
                            <div style={{ backgroundColor: 'white', borderRadius: '12px', padding: '22px', boxShadow: '0 2px 8px rgba(0,0,0,0.08)', marginBottom: '20px' }}>
                                <h2 style={{ fontSize: '16px', fontWeight: 700, color: '#1f2937', margin: '0 0 4px' }}>Interest Profile</h2>
                                {result.top_category && (
                                    <p style={{ fontSize: 13, color: '#6b7280', margin: '0 0 14px' }}>
                                        Strongest area: <strong style={{ color }}>{result.top_category}</strong>
                                    </p>
                                )}
                                {[
                                    { key: 'P', name: 'Practical', score: Number(result.practical_score) || 0, max: 30 },
                                    { key: 'E', name: 'Enterprising', score: Number(result.enterprising_score) || 0, max: 30 },
                                    { key: 'S', name: 'Social', score: Number(result.social_score) || 0, max: 35 },
                                    { key: 'C', name: 'Creative', score: Number(result.creative_score) || 0, max: 20 },
                                    { key: 'I', name: 'Investigative', score: Number(result.investigative_score) || 0, max: 35 },
                                    { key: 'O', name: 'Organisational', score: Number(result.organisational_score) || 0, max: 30 },
                                ]
                                    .map((c) => ({ ...c, pct: Math.round((c.score / c.max) * 100) }))
                                    .sort((a, b) => b.pct - a.pct)
                                    .map((c, idx) => (
                                        <div key={c.key} style={{ marginBottom: 12 }}>
                                            <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: 13, marginBottom: 4 }}>
                                                <span style={{ fontWeight: 600, color: '#374151' }}>
                                                    {c.key} · {c.name}{idx === 0 && <span style={{ color, fontWeight: 700 }}> — top interest</span>}
                                                </span>
                                                <span style={{ fontWeight: 700, color }}>{c.pct}%</span>
                                            </div>
                                            <div style={{ height: 8, borderRadius: 4, backgroundColor: '#f3f4f6', overflow: 'hidden' }}>
                                                <div style={{ height: '100%', width: `${Math.min(100, c.pct)}%`, backgroundColor: color, borderRadius: 4 }} />
                                            </div>
                                        </div>
                                    ))}
                                <p style={{ fontSize: 12, color: '#9ca3af', margin: '6px 0 0' }}>
                                    An interest inventory has no pass or fail — each bar shows how strongly you endorsed that area relative to its own maximum.
                                </p>
                            </div>
                        )}

                        {/* Cognitive category breakdown */}
                        {(result.numerical_percentage !== undefined || result.verbal_percentage !== undefined) && (
                            <div style={{ backgroundColor: 'white', borderRadius: '12px', padding: '22px', boxShadow: '0 2px 8px rgba(0,0,0,0.08)', marginBottom: '20px' }}>
                                <h2 style={{ fontSize: '16px', fontWeight: 700, color: '#1f2937', margin: '0 0 14px' }}>Category Breakdown</h2>
                                {[
                                    { label: 'Numerical', pct: result.numerical_percentage },
                                    { label: 'Verbal', pct: result.verbal_percentage },
                                    { label: 'Logical', pct: result.logical_percentage },
                                    { label: 'Abstract', pct: result.abstract_percentage },
                                    { label: 'Spatial', pct: result.spatial_percentage },
                                ].filter((c) => c.pct !== undefined && c.pct !== null).map((c) => (
                                    <div key={c.label} style={{ marginBottom: '12px' }}>
                                        <div style={{ display: 'flex', justifyContent: 'space-between', fontSize: '13px', marginBottom: '4px' }}>
                                            <span style={{ fontWeight: 600, color: '#374151' }}>{c.label}</span>
                                            <span style={{ fontWeight: 700, color }}>{c.pct}%</span>
                                        </div>
                                        <div style={{ height: '8px', borderRadius: '4px', backgroundColor: '#f3f4f6', overflow: 'hidden' }}>
                                            <div style={{ height: '100%', width: `${Math.min(100, c.pct)}%`, backgroundColor: color, borderRadius: '4px' }} />
                                        </div>
                                    </div>
                                ))}
                            </div>
                        )}

                        {(result.interpretation || result.top_category) && (
                            <div style={{ backgroundColor: '#f5f0fb', border: `1px solid ${color}33`, borderRadius: '12px', padding: '22px', marginBottom: '20px' }}>
                                <h2 style={{ fontSize: '16px', fontWeight: 700, color: '#1f2937', margin: '0 0 8px' }}>
                                    Interpretation {result.top_category ? `· ${result.top_category}` : ''}
                                </h2>
                                <p style={{ color: '#4b5563', fontSize: '14px', lineHeight: 1.6, margin: 0 }}>{result.interpretation}</p>
                            </div>
                        )}

                        {/* Answer review / empty-attempt notice */}
                        {stats!.answers.length === 0 && (
                            <div style={{ backgroundColor: '#fff7ed', border: '1px solid #fdba74', borderRadius: '12px', padding: '22px', marginBottom: '24px', textAlign: 'center' }}>
                                <div style={{ fontSize: '15px', fontWeight: 700, color: '#9a3412', marginBottom: '6px' }}>You didn't submit any answers</div>
                                <p style={{ fontSize: '13px', color: '#7c2d12', margin: 0 }}>
                                    You didn't submit answers for this attempt, so there are no responses to review.
                                </p>
                            </div>
                        )}
                        {stats!.answers.length > 0 && (
                            <div style={{ backgroundColor: 'white', borderRadius: '12px', boxShadow: '0 2px 8px rgba(0,0,0,0.08)', overflow: 'hidden', marginBottom: '24px' }}>
                                <div style={{ padding: '14px 18px', borderBottom: '1px solid #f3f4f6' }}>
                                    <h2 style={{ fontSize: '15px', fontWeight: 700, color: '#1f2937', margin: 0 }}>Answer Review</h2>
                                </div>
                                <div style={{ maxHeight: '420px', overflowY: 'auto' }}>
                                    <table style={{ width: '100%', borderCollapse: 'collapse' }}>
                                        <thead style={{ position: 'sticky', top: 0, backgroundColor: 'white' }}>
                                            <tr>
                                                <th style={{ textAlign: 'left', padding: '8px 14px', fontSize: '11px', color: '#6b7280', textTransform: 'uppercase', borderBottom: '2px solid #e5e7eb' }}>#</th>
                                                <th style={{ textAlign: 'left', padding: '8px 14px', fontSize: '11px', color: '#6b7280', textTransform: 'uppercase', borderBottom: '2px solid #e5e7eb' }}>Question</th>
                                                <th style={{ textAlign: 'center', padding: '8px 14px', fontSize: '11px', color: '#6b7280', textTransform: 'uppercase', borderBottom: '2px solid #e5e7eb' }}>Your Answer</th>
                                                {showVerdict && <th style={{ textAlign: 'center', padding: '8px 14px', fontSize: '11px', color: '#6b7280', textTransform: 'uppercase', borderBottom: '2px solid #e5e7eb' }}>Result</th>}
                                            </tr>
                                        </thead>
                                        <tbody>
                                            {stats!.answers.map((a: any, i: number) => (
                                                <tr key={i} style={{ backgroundColor: i % 2 ? '#fafafa' : 'white' }}>
                                                    <td style={{ padding: '8px 14px', fontSize: '12px', color: '#9ca3af' }}>{a.question_id ?? i + 1}</td>
                                                    <td style={{ padding: '8px 14px', fontSize: '13px', color: '#374151', maxWidth: '380px' }}>{a.question || `Question ${a.question_id ?? i + 1}`}</td>
                                                    <td style={{ padding: '8px 14px', fontSize: '13px', textAlign: 'center', fontWeight: 600, color: '#374151' }}>
                                                        {typeof a.selected_option === 'number' ? OPTION_LABELS[a.selected_option - optionBase] || a.selected_option : (a.selected_option ?? '—')}
                                                    </td>
                                                    {showVerdict && (
                                                        <td style={{ padding: '8px 14px', textAlign: 'center' }}>
                                                            {type === 'cognitive' ? (
                                                                // The server hides correct_option but keeps the
                                                                // verdict, so we can say right/wrong without
                                                                // revealing the answer key.
                                                                <span style={{ fontSize: '12px', fontWeight: 700, color: a.is_correct ? '#059669' : '#dc2626' }}>
                                                                    {a.is_correct ? '✓ Correct' : '✗ Wrong'}
                                                                </span>
                                                            ) : (typeof a.correct_option === 'number' && a.correct_option >= 0 ? (
                                                                <span style={{ fontSize: '12px', fontWeight: 700, color: a.is_correct ? '#059669' : '#dc2626' }}>
                                                                    {a.is_correct ? '✓ Correct' : '✗ Wrong'}
                                                                </span>
                                                            ) : <span style={{ color: '#9ca3af' }}>—</span>)}
                                                        </td>
                                                    )}
                                                </tr>
                                            ))}
                                        </tbody>
                                    </table>
                                </div>
                            </div>
                        )}
                    </>
                )}

                <div style={{ display: 'flex', gap: '12px' }}>
                    <Link href={`/student/test?tab=overview&test=${type}&mode=history`} style={{
                        padding: '10px 20px', borderRadius: '8px', backgroundColor: color, color: 'white',
                        fontWeight: 700, fontSize: '13px', textDecoration: 'none'
                    }}>← Back to Test History</Link>
                    <Link href="/student/test" style={{
                        padding: '10px 20px', borderRadius: '8px', border: '1px solid #e5e7eb', color: '#374151',
                        fontWeight: 600, fontSize: '13px', textDecoration: 'none', backgroundColor: 'white'
                    }}>Dashboard</Link>
                </div>
            </div>
        </main>
    );
}

export default function AssessmentAttemptResultPage() {
    return <Suspense fallback={<LoadingScreen />}><AssessmentAttemptResultContent /></Suspense>;
}
