import type { Metadata } from 'next';
import Link from 'next/link';

export const metadata: Metadata = {
    title: 'About TRU',
    description:
        'Top Ranking University (TRU) turns global ranking data into clear guidance for students, parents and institutions.',
    alternates: { canonical: '/about' },
};

const pillars = [
    { icon: '📊', title: 'Data with context', body: 'QS, THE and NIRF rankings combined with fees, placements, campus life and student reviews — not a single number in isolation.' },
    { icon: '🎯', title: 'Guidance, not guesswork', body: 'Psychometric assessments and a Find Your Fit survey turn a shortlist into a plan that fits your budget, goals and personality.' },
    { icon: '🔍', title: 'Transparent sources', body: 'Every ranking and statistic links back to its source so you can verify what you read before you decide.' },
];

export default function AboutPage() {
    return (
        <main style={{ background: '#f7f4ee', minHeight: '100vh' }}>
            <section style={{ background: 'linear-gradient(135deg,#070642,#3b2b6b)', color: '#fff', padding: '72px 0' }}>
                <div className="container">
                    <p style={{ letterSpacing: 2, fontSize: 12, textTransform: 'uppercase', opacity: 0.75 }}>About us</p>
                    <h1 style={{ fontSize: 42, fontWeight: 800, maxWidth: 760 }}>Clarity for one of life&apos;s biggest decisions</h1>
                    <p style={{ fontSize: 17, maxWidth: 720, opacity: 0.9, lineHeight: 1.7, marginTop: 14 }}>
                        Top Ranking University (TRU) was built to make global university data usable. We bring rankings,
                        courses, fees, scholarships and admissions into one place — and pair them with assessments that
                        help students understand themselves before they choose.
                    </p>
                </div>
            </section>

            <section className="container" style={{ padding: '56px 12px' }}>
                <div className="row g-4">
                    {pillars.map((p) => (
                        <div className="col-md-4" key={p.title}>
                            <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 14 }}>
                                <div className="card-body p-4">
                                    <div style={{ fontSize: 30 }}>{p.icon}</div>
                                    <h5 className="fw-bold mt-3">{p.title}</h5>
                                    <p className="text-muted mb-0" style={{ fontSize: 14, lineHeight: 1.65 }}>{p.body}</p>
                                </div>
                            </div>
                        </div>
                    ))}
                </div>

                <div className="row g-4 mt-2 align-items-center">
                    <div className="col-lg-7">
                        <h2 className="fw-bold mb-3" style={{ color: '#070642' }}>What you can do here</h2>
                        <ul className="text-muted" style={{ lineHeight: 1.9, fontSize: 15 }}>
                            <li>Compare universities across countries, disciplines, formats and tuition ranges.</li>
                            <li>Read detailed profiles: rankings history, programmes, admissions, placements, fees, scholarships, campus and reviews.</li>
                            <li>Take the Find Your Fit survey to get a personalised shortlist.</li>
                            <li>Take MBTI, Cognitive, Psychometric, PESCIO and Behavioral assessments, then download a verifiable certificate.</li>
                            <li>Talk to our counsellors through the enquiry desk.</li>
                        </ul>
                        <div className="d-flex gap-2 flex-wrap">
                            <Link href="/all-university" className="btn btn-primary">Explore universities</Link>
                            <Link href="/find_your_fit" className="btn btn-outline-secondary">Find your fit</Link>
                        </div>
                    </div>
                    <div className="col-lg-5">
                        <div className="card border-0 shadow-sm" style={{ borderRadius: 14 }}>
                            <div className="card-body p-4">
                                <h6 className="fw-bold">TRU in numbers</h6>
                                {[
                                    ['Universities profiled', '1,500+'],
                                    ['Countries covered', '36+'],
                                    ['Ranking sources', 'QS · THE · NIRF'],
                                    ['Assessments', '5 + GRE'],
                                ].map(([k, v]) => (
                                    <div key={k} className="d-flex justify-content-between border-bottom py-2" style={{ fontSize: 14 }}>
                                        <span className="text-muted">{k}</span><strong>{v}</strong>
                                    </div>
                                ))}
                            </div>
                        </div>
                    </div>
                </div>
            </section>
        </main>
    );
}
