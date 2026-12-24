'use client';

import { useMemo, useState } from 'react';
import Link from 'next/link';

type Cat = 'R' | 'I' | 'A' | 'S' | 'E' | 'C';

const questions: Array<{ text: string; cat: Cat }> = [
    { text: 'I enjoy building or repairing things with my hands.', cat: 'R' },
    { text: 'I like working outdoors or with machines.', cat: 'R' },
    { text: 'I enjoy solving puzzles and figuring out how things work.', cat: 'I' },
    { text: 'I like analysing data and testing ideas.', cat: 'I' },
    { text: 'I enjoy drawing, writing, music or design.', cat: 'A' },
    { text: 'I like coming up with original ideas.', cat: 'A' },
    { text: 'I enjoy helping people with their problems.', cat: 'S' },
    { text: 'I like teaching or explaining things to others.', cat: 'S' },
    { text: 'I enjoy leading a team or pitching an idea.', cat: 'E' },
    { text: 'I like negotiating and convincing people.', cat: 'E' },
    { text: 'I prefer clear rules and organised systems.', cat: 'C' },
    { text: 'I am good at keeping records and details accurate.', cat: 'C' },
];

const meta: Record<Cat, { name: string; desc: string; courses: string[] }> = {
    R: { name: 'Practical / Realistic', desc: 'You like tangible work — building, operating, fixing, working with tools or the outdoors.', courses: ['Engineering', 'Architecture', 'Automotive', 'Agriculture', 'Sports science'] },
    I: { name: 'Investigative / Analytical', desc: 'You enjoy research, evidence and solving complex problems.', courses: ['Computer science', 'Data science', 'Medicine', 'Physics', 'Economics'] },
    A: { name: 'Creative / Artistic', desc: 'You think in ideas, images and expression.', courses: ['Design', 'Fine arts', 'Media & film', 'Architecture', 'Marketing'] },
    S: { name: 'Social / Helping', desc: 'You are energised by people, teaching and support.', courses: ['Psychology', 'Education', 'Nursing', 'Social work', 'Human resources'] },
    E: { name: 'Enterprising / Leading', desc: 'You like influence, business and taking initiative.', courses: ['Business', 'Entrepreneurship', 'Law', 'Sales & marketing', 'Hospitality'] },
    C: { name: 'Conventional / Organised', desc: 'You are precise, structured and good with systems.', courses: ['Accounting', 'Finance', 'Logistics', 'Public administration', 'Actuarial science'] },
};

export default function CareerQuiz() {
    const [answers, setAnswers] = useState<number[]>(Array(questions.length).fill(0));
    const [done, setDone] = useState(false);

    const scores = useMemo(() => {
        const out: Record<Cat, number> = { R: 0, I: 0, A: 0, S: 0, E: 0, C: 0 };
        questions.forEach((q, i) => { out[q.cat] += answers[i]; });
        return out;
    }, [answers]);

    const ranked = useMemo(
        () => (Object.keys(scores) as Cat[]).sort((a, b) => scores[b] - scores[a]),
        [scores]
    );

    const answered = answers.filter((a) => a > 0).length;
    const maxScore = 10; // 2 questions per category × 5

    return (
        <section className="container" style={{ padding: '40px 12px 72px' }}>
            {!done ? (
                <div className="card border-0 shadow-sm" style={{ borderRadius: 14 }}>
                    <div className="card-body p-4 p-md-5">
                        <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                            <h5 className="fw-bold mb-0">How much do you agree?</h5>
                            <span className="text-muted" style={{ fontSize: 13 }}>{answered}/{questions.length} answered</span>
                        </div>
                        <div className="progress mb-4" style={{ height: 6 }}>
                            <div className="progress-bar" style={{ width: `${(answered / questions.length) * 100}%`, background: '#0f766e' }} />
                        </div>
                        <div className="d-grid gap-3">
                            {questions.map((q, i) => (
                                <div key={q.text} className="p-3 rounded" style={{ background: '#f8fafc' }}>
                                    <div className="fw-semibold mb-2" style={{ fontSize: 14 }}>{i + 1}. {q.text}</div>
                                    <div className="d-flex gap-2 flex-wrap">
                                        {[1, 2, 3, 4, 5].map((v) => (
                                            <button
                                                key={v}
                                                type="button"
                                                onClick={() => setAnswers((a) => a.map((x, j) => (j === i ? v : x)))}
                                                className="btn btn-sm"
                                                style={{
                                                    borderRadius: 999,
                                                    minWidth: 44,
                                                    border: answers[i] === v ? '2px solid #0f766e' : '1px solid #cbd5e1',
                                                    background: answers[i] === v ? '#ccfbf1' : '#fff',
                                                    fontWeight: 600,
                                                }}
                                            >
                                                {v}
                                            </button>
                                        ))}
                                        <span className="text-muted align-self-center" style={{ fontSize: 11 }}>
                                            {i === 0 ? '1 = strongly disagree · 5 = strongly agree' : ''}
                                        </span>
                                    </div>
                                </div>
                            ))}
                        </div>
                        <button
                            type="button"
                            className="btn btn-primary mt-4 px-4"
                            disabled={answered < questions.length}
                            onClick={() => setDone(true)}
                        >
                            See my results
                        </button>
                    </div>
                </div>
            ) : (
                <div className="row g-4">
                    <div className="col-lg-7">
                        <div className="card border-0 shadow-sm" style={{ borderRadius: 14 }}>
                            <div className="card-body p-4 p-md-5">
                                <h5 className="fw-bold" style={{ color: '#0f766e' }}>Your strongest themes</h5>
                                {ranked.slice(0, 2).map((cat, idx) => (
                                    <div key={cat} className="mt-3">
                                        <div className="d-flex justify-content-between">
                                            <strong>{idx + 1}. {meta[cat].name}</strong>
                                            <span className="text-muted" style={{ fontSize: 13 }}>{scores[cat]}/{maxScore}</span>
                                        </div>
                                        <div className="progress my-2" style={{ height: 8 }}>
                                            <div className="progress-bar" style={{ width: `${(scores[cat] / maxScore) * 100}%`, background: idx === 0 ? '#0f766e' : '#5eead4' }} />
                                        </div>
                                        <p className="text-muted" style={{ fontSize: 13 }}>{meta[cat].desc}</p>
                                        <div className="d-flex gap-2 flex-wrap">
                                            {meta[cat].courses.map((c) => (
                                                <span key={c} className="badge bg-light text-dark border">{c}</span>
                                            ))}
                                        </div>
                                    </div>
                                ))}
                                <hr className="my-4" />
                                <h6 className="fw-bold">All themes</h6>
                                {ranked.map((cat) => (
                                    <div key={cat} className="d-flex justify-content-between border-bottom py-1" style={{ fontSize: 13 }}>
                                        <span className="text-muted">{meta[cat].name}</span>
                                        <span>{scores[cat]}/{maxScore}</span>
                                    </div>
                                ))}
                            </div>
                        </div>
                    </div>
                    <div className="col-lg-5">
                        <div className="card border-0 shadow-sm mb-3" style={{ borderRadius: 14, background: '#070642', color: '#fff' }}>
                            <div className="card-body p-4">
                                <h6 className="fw-bold">Want the full picture?</h6>
                                <p style={{ fontSize: 14, opacity: 0.88 }}>
                                    The PESCIO assessment has 36 questions and a detailed report. MBTI and the other
                                    assessments add personality and reasoning.
                                </p>
                                <Link href="/signup" className="btn btn-light btn-sm fw-semibold">Create a free account</Link>
                            </div>
                        </div>
                        <button type="button" className="btn btn-outline-secondary w-100" onClick={() => { setDone(false); setAnswers(Array(questions.length).fill(0)); }}>
                            Retake the quiz
                        </button>
                    </div>
                </div>
            )}
        </section>
    );
}
