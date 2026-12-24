'use client';

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { API_URL } from '@/lib/config';

interface Option { code: string; text: string; }
interface Question { id: number; options: Option[]; }
interface Category { code: string; definition: string; subcategories?: string[]; }
interface Result { id: string; results: Record<string, number>; top_categories: Category[]; created_at: string; }

const PAGE_SIZE = 10;

export default function CareerSurveyPage() {
    const [questions, setQuestions] = useState<Question[]>([]);
    const [categories, setCategories] = useState<Category[]>([]);
    const [answers, setAnswers] = useState<Record<string, string>>({});
    const [page, setPage] = useState(0);
    const [loading, setLoading] = useState(true);
    const [submitting, setSubmitting] = useState(false);
    const [error, setError] = useState('');
    const [result, setResult] = useState<Result | null>(null);
    const [taking, setTaking] = useState(false);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const [metaRes, latestRes] = await Promise.all([
                fetch(`${API_URL}/api/career-survey/meta`, { credentials: 'include' }),
                fetch(`${API_URL}/api/career-survey/latest`, { credentials: 'include' }),
            ]);
            if (metaRes.ok) {
                const meta = await metaRes.json();
                setQuestions(Array.isArray(meta?.questions) ? meta.questions : []);
                setCategories(Array.isArray(meta?.categories) ? meta.categories : []);
            } else {
                setError('Could not load the career survey.');
            }
            if (latestRes.ok) {
                const data = await latestRes.json();
                if (data?.result) {
                    setResult(data.result);
                    setTaking(false);
                }
            }
        } catch {
            setError('Could not load the career survey.');
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => { void load(); }, [load]);

    const totalPages = Math.max(1, Math.ceil(questions.length / PAGE_SIZE));
    const pageQuestions = useMemo(
        () => questions.slice(page * PAGE_SIZE, page * PAGE_SIZE + PAGE_SIZE),
        [questions, page]
    );
    const answered = Object.keys(answers).length;

    const choose = (qid: number, code: string) => {
        setAnswers((current) => ({ ...current, [`q${qid}`]: code }));
    };

    const submit = async () => {
        if (answered < questions.length) {
            setError(`Please answer all ${questions.length} questions (${answered} done).`);
            return;
        }
        setSubmitting(true);
        setError('');
        try {
            const res = await fetch(`${API_URL}/api/career-survey`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ answers }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                setError(body?.error || 'Could not submit the career survey.');
                return;
            }
            setResult(body.result);
            setTaking(false);
        } catch {
            setError('Could not submit the career survey.');
        } finally {
            setSubmitting(false);
        }
    };

    const start = () => {
        if (questions.length === 0) {
            setError('The survey questions are not loaded yet — please try again in a moment.');
            return;
        }
        setTaking(true);
        setResult(null);
        setAnswers({});
        setPage(0);
        setError('');
    };

    return (
        <div className="analytics-report">
            <div className="d-flex justify-content-between align-items-center mb-3">
                <h3 className="mb-0">Career Interest Survey</h3>
                <Link href="/student" className="btn btn-outline-secondary btn-sm">Dashboard</Link>
            </div>

            {error && <div className="alert alert-warning">{error}</div>}

            {loading ? (
                <div className="text-muted py-5 text-center">Loading…</div>
            ) : taking ? (
                <>
                    <div className="card mb-3" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                        <div className="card-body">
                            <div className="d-flex justify-content-between mb-2" style={{ fontSize: 13 }}>
                                <span>Page {page + 1} of {totalPages}</span>
                                <span>{answered} / {questions.length} answered</span>
                            </div>
                            <div className="progress" style={{ height: 8 }}>
                                <div className="progress-bar" style={{ width: `${questions.length > 0 ? (answered / questions.length) * 100 : 0}%`, backgroundColor: '#9a3197' }} />
                            </div>
                            <p className="text-muted mt-3 mb-0" style={{ fontSize: 13 }}>
                                For each pair, choose the activity you would rather do. There is no right answer.
                            </p>
                        </div>
                    </div>

                    {pageQuestions.map((q) => (
                        <div className="card mb-3" key={q.id} style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                            <div className="card-body">
                                <div className="text-muted mb-2" style={{ fontSize: 12 }}>Question {q.id}</div>
                                <div className="row g-2">
                                    {q.options.map((opt) => {
                                        const active = answers[`q${q.id}`] === opt.code;
                                        return (
                                            <div className="col-md-6" key={opt.code}>
                                                <button
                                                    type="button"
                                                    className={`btn w-100 text-start ${active ? 'btn-primary' : 'btn-outline-secondary'}`}
                                                    style={{ padding: '14px 16px', fontSize: 14 }}
                                                    onClick={() => choose(q.id, opt.code)}
                                                >
                                                    <strong className="me-2">{opt.code}.</strong>{opt.text}
                                                </button>
                                            </div>
                                        );
                                    })}
                                </div>
                            </div>
                        </div>
                    ))}

                    <div className="d-flex justify-content-between">
                        <button type="button" className="btn btn-outline-secondary" onClick={() => setPage((p) => Math.max(0, p - 1))} disabled={page === 0}>
                            ← Previous
                        </button>
                        {page < totalPages - 1 ? (
                            <button type="button" className="btn btn-primary px-4" onClick={() => setPage((p) => Math.min(totalPages - 1, p + 1))}>
                                Next →
                            </button>
                        ) : (
                            <button type="button" className="btn btn-primary px-4" onClick={() => void submit()} disabled={submitting}>
                                {submitting ? (<><span className="spinner-border spinner-border-sm me-2" aria-hidden="true" />Submitting…</>) : 'Submit Survey'}
                            </button>
                        )}
                    </div>
                </>
            ) : result && (result.top_categories || []).length > 0 ? (
                <>
                    <div className="card mb-3" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                        <div className="card-body">
                            <h4 style={{ color: '#070642' }}>Your top career areas</h4>
                            <p className="text-muted" style={{ fontSize: 13 }}>
                                Based on the {Object.values(result.results || {}).reduce((a, b) => a + b, 0)} answers from your survey.
                            </p>
                        </div>
                    </div>

                    <div className="row g-3">
                        {(result.top_categories || []).map((cat, index) => (
                            <div className="col-lg-4" key={cat.code}>
                                <div className="card h-100" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                                    <div className="card-header" style={{ backgroundColor: index === 0 ? '#070642' : '#f9f6f1', color: index === 0 ? '#fff' : '#1f2430' }}>
                                        <strong>#{index + 1} · {cat.code}</strong>
                                    </div>
                                    <div className="card-body">
                                        <p style={{ fontSize: 13 }}>{cat.definition}</p>
                                        {cat.subcategories && cat.subcategories.length > 0 && (
                                            <>
                                                <div className="text-muted mb-1" style={{ fontSize: 12, textTransform: 'uppercase' }}>Example roles</div>
                                                <ul className="mb-0 ps-3" style={{ fontSize: 13 }}>
                                                    {cat.subcategories.slice(0, 8).map((role) => <li key={role}>{role}</li>)}
                                                </ul>
                                            </>
                                        )}
                                    </div>
                                </div>
                            </div>
                        ))}
                    </div>

                    <div className="d-flex gap-2 mt-4">
                        <button type="button" className="btn btn-primary" onClick={start}>Retake Survey</button>
                        <Link href="/student" className="btn btn-outline-secondary">Back to Dashboard</Link>
                    </div>
                </>
            ) : (
                <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                    <div className="card-body">
                        <h4 style={{ color: '#070642' }}>Find the careers that fit your interests</h4>
                        <p style={{ fontSize: 14 }}>
                            This activity helps you match your interests to different types of careers. You will see
                            {' '}{questions.length || 86} pairs of activities and choose the one you would rather do.
                            There are no right or wrong answers.
                        </p>
                        <ul className="text-muted" style={{ fontSize: 13 }}>
                            <li>Takes about 10–15 minutes.</li>
                            <li>Results show your top 3 career areas with example roles.</li>
                            <li>You can retake it any time.</li>
                        </ul>
                        <button type="button" className="btn btn-primary px-4" onClick={start} disabled={questions.length === 0}>
                            Start Survey
                        </button>
                        {questions.length === 0 && !loading && (
                            <div role="alert" className="alert alert-danger mt-3 d-flex align-items-center justify-content-between flex-wrap gap-2">
                                <span>{error || 'The survey questions could not be loaded. Starting now would produce an empty survey.'}</span>
                                <button type="button" className="btn btn-outline-danger btn-sm" onClick={() => void load()}>Try again</button>
                            </div>
                        )}
                    </div>
                </div>
            )}
        </div>
    );
}
