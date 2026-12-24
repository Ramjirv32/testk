import type { Metadata } from 'next';
import Link from 'next/link';

export const metadata: Metadata = {
    title: 'Scholarships & Funding',
    description: 'Find scholarships, assistantships and funding options for international study.',
    alternates: { canonical: '/scholarships' },
};

const types = [
    { title: 'Merit scholarships', body: 'Awarded on academic results, test scores or portfolio. Usually 10–50% of tuition.', icon: '🏅' },
    { title: 'Need-based aid', body: 'Based on family income and assets. Requires financial documents and sometimes an essay.', icon: '🤝' },
    { title: 'Country scholarships', body: 'Government schemes such as Chevening, Commonwealth, DAAD and Fulbright.', icon: '🌍' },
    { title: 'Assistantships', body: 'Graduate teaching or research roles that cover tuition and pay a stipend.', icon: '🔬' },
    { title: 'Employer sponsorship', body: 'Some employers fund part-time or executive study tied to a work commitment.', icon: '💼' },
    { title: 'Education loans', body: 'Bank and NBFC loans, often with moratorium until after graduation.', icon: '🏦' },
];

export default function ScholarshipsPage() {
    return (
        <main style={{ background: '#f7f4ee', minHeight: '100vh' }}>
            <section style={{ background: '#070642', color: '#fff', padding: '60px 0' }}>
                <div className="container">
                    <h1 style={{ fontSize: 38, fontWeight: 800 }}>Scholarships &amp; funding</h1>
                    <p style={{ maxWidth: 680, opacity: 0.86, marginTop: 10, lineHeight: 1.7 }}>
                        Most students do not pay the sticker price. Funding comes from universities, governments,
                        employers and lenders — usually in combination.
                    </p>
                </div>
            </section>
            <section className="container" style={{ padding: '48px 12px' }}>
                <div className="row g-4">
                    {types.map((t) => (
                        <div className="col-md-6 col-lg-4" key={t.title}>
                            <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 14 }}>
                                <div className="card-body p-4">
                                    <div style={{ fontSize: 26 }}>{t.icon}</div>
                                    <h6 className="fw-bold mt-2">{t.title}</h6>
                                    <p className="text-muted mb-0" style={{ fontSize: 13, lineHeight: 1.65 }}>{t.body}</p>
                                </div>
                            </div>
                        </div>
                    ))}
                </div>

                <div className="card border-0 shadow-sm mt-4" style={{ borderRadius: 14 }}>
                    <div className="card-body p-4 p-md-5">
                        <h4 className="fw-bold" style={{ color: '#070642' }}>Where to find them</h4>
                        <p className="text-muted" style={{ fontSize: 14 }}>
                            Every university profile lists the scholarships it offers under the Scholarships tab. Open a
                            university, check the funding section, then confirm eligibility and deadlines on the official page.
                        </p>
                        <div className="d-flex gap-2 flex-wrap">
                            <Link href="/all-university" className="btn btn-primary">Find a university</Link>
                            <Link href="/enquiry" className="btn btn-outline-secondary">Ask about funding</Link>
                        </div>
                    </div>
                </div>
            </section>
        </main>
    );
}
