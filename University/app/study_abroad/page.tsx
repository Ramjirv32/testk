import type { Metadata } from 'next';
import Link from 'next/link';

export const metadata: Metadata = {
    title: 'Study Abroad Guide',
    description: 'Country guides, costs, visas, intakes and scholarships for studying abroad.',
    alternates: { canonical: '/study_abroad' },
};

const countries = [
    { name: 'United States', flag: '🇺🇸', note: 'Fall & Spring intakes · OPT after graduation', slug: 'United States' },
    { name: 'United Kingdom', flag: '🇬🇧', note: 'September & January intakes · 2-year post-study visa', slug: 'United Kingdom' },
    { name: 'Canada', flag: '🇨🇦', note: 'Fall, Winter & Summer · PGWP', slug: 'Canada' },
    { name: 'Australia', flag: '🇦🇺', note: 'February & July · work while you study', slug: 'Australia' },
    { name: 'Germany', flag: '🇩🇪', note: 'Low/no tuition public universities', slug: 'Germany' },
    { name: 'Ireland', flag: '🇮🇪', note: '2-year stay-back for masters', slug: 'Ireland' },
    { name: 'New Zealand', flag: '🇳🇿', note: 'Post-study work visa options', slug: 'New Zealand' },
    { name: 'Singapore', flag: '🇸🇬', note: 'Asia hub · strong employability', slug: 'Singapore' },
];

const steps = [
    ['1. Clarify the goal', 'Course, country and budget first — not the other way around.'],
    ['2. Shortlist universities', 'Use rankings plus fees, placements and entry requirements.'],
    ['3. Prepare documents', 'Transcripts, English test, SOP, LORs and passport.'],
    ['4. Apply and track', 'Deadlines differ by intake; apply 8–12 months ahead.'],
    ['5. Funding', 'Scholarships, assistantships and education loans.'],
    ['6. Visa and arrive', 'Financial proof, accommodation and pre-departure checklist.'],
];

export default function StudyAbroadPage() {
    return (
        <main style={{ background: '#f7f4ee', minHeight: '100vh' }}>
            <section style={{ background: 'linear-gradient(135deg,#070642,#3b2b6b)', color: '#fff', padding: '64px 0' }}>
                <div className="container">
                    <h1 style={{ fontSize: 40, fontWeight: 800 }}>Study abroad, step by step</h1>
                    <p style={{ maxWidth: 700, opacity: 0.88, marginTop: 12, lineHeight: 1.7 }}>
                        Choosing a country is the first decision — the course, cost and visa rules follow. Start with a
                        destination guide, then compare universities with real data.
                    </p>
                    <div className="d-flex gap-2 flex-wrap mt-3">
                        <Link href="/all-university" className="btn btn-light fw-semibold">Browse universities</Link>
                        <Link href="/enquiry" className="btn btn-outline-light">Talk to a counsellor</Link>
                    </div>
                </div>
            </section>

            <section className="container" style={{ padding: '48px 12px' }}>
                <h2 className="fw-bold mb-4" style={{ color: '#070642' }}>Popular destinations</h2>
                <div className="row g-3">
                    {countries.map((c) => (
                        <div className="col-md-6 col-lg-3" key={c.name}>
                            <Link
                                href={`/filter_university?country=${encodeURIComponent(c.slug)}`}
                                className="text-decoration-none"
                            >
                                <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 14 }}>
                                    <div className="card-body p-4">
                                        <div style={{ fontSize: 28 }}>{c.flag}</div>
                                        <h6 className="fw-bold mt-2 mb-1" style={{ color: '#070642' }}>{c.name}</h6>
                                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>{c.note}</p>
                                    </div>
                                </div>
                            </Link>
                        </div>
                    ))}
                </div>

                <h2 className="fw-bold mt-5 mb-4" style={{ color: '#070642' }}>The six-step plan</h2>
                <div className="row g-3">
                    {steps.map(([title, body]) => (
                        <div className="col-md-6 col-lg-4" key={title}>
                            <div className="p-4 h-100 rounded" style={{ background: '#fff', boxShadow: '0 4px 14px rgba(15,23,42,.06)' }}>
                                <div className="fw-bold mb-1">{title}</div>
                                <div className="text-muted" style={{ fontSize: 13, lineHeight: 1.6 }}>{body}</div>
                            </div>
                        </div>
                    ))}
                </div>
            </section>
        </main>
    );
}
