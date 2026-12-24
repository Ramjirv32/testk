import type { Metadata } from 'next';
import Link from 'next/link';

export const metadata: Metadata = {
    title: 'Psychometric Assessments',
    description: 'MBTI, Cognitive, Psychometric, PESCIO and Behavioral assessments with certificates.',
    alternates: { canonical: '/psychometric' },
};

const tests = [
    { name: 'MBTI', body: 'Personality type across four dimensions — helps with course and work-style fit.', color: '#9a3197' },
    { name: 'Cognitive', body: 'Reasoning and problem-solving under time, with a clear score report.', color: '#f59e0b' },
    { name: 'Psychometric', body: 'Aptitude and interest profile that maps to study areas.', color: '#0ea5e9' },
    { name: 'PESCIO', body: 'Career interest inventory across practical, social, creative and analytical themes.', color: '#5e1c5c' },
    { name: 'Behavioral', body: 'How you work in teams, handle pressure and make decisions.', color: '#059669' },
];

export default function PsychometricPage() {
    return (
        <main style={{ background: '#f7f4ee', minHeight: '100vh' }}>
            <section style={{ background: 'linear-gradient(135deg,#9a3197,#5e1c5c)', color: '#fff', padding: '64px 0' }}>
                <div className="container">
                    <h1 style={{ fontSize: 40, fontWeight: 800 }}>Know yourself before you choose</h1>
                    <p style={{ maxWidth: 680, opacity: 0.9, marginTop: 12, lineHeight: 1.7 }}>
                        Five assessments, each with a different lens. Take one to explore, or take all five for a full
                        profile. Completed assessments give you a downloadable certificate with a public verification code.
                    </p>
                    <div className="d-flex gap-2 flex-wrap mt-3">
                        <Link href="/signup" className="btn btn-light fw-semibold">Create a free account</Link>
                        <Link href="/login" className="btn btn-outline-light">Sign in to take a test</Link>
                    </div>
                </div>
            </section>
            <section className="container" style={{ padding: '48px 12px' }}>
                <div className="row g-4">
                    {tests.map((t) => (
                        <div className="col-md-6 col-lg-4" key={t.name}>
                            <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 14, borderTop: `4px solid ${t.color}` }}>
                                <div className="card-body p-4">
                                    <h5 className="fw-bold" style={{ color: t.color }}>{t.name}</h5>
                                    <p className="text-muted mb-0" style={{ fontSize: 13, lineHeight: 1.65 }}>{t.body}</p>
                                </div>
                            </div>
                        </div>
                    ))}
                </div>
                <div className="alert alert-light border mt-4" style={{ borderRadius: 12 }}>
                    <strong>How it works:</strong> sign up → request the assessment → our team approves it → take the test →
                    view your report and download the certificate. Verification is public, so employers can confirm it.
                </div>
            </section>
        </main>
    );
}
