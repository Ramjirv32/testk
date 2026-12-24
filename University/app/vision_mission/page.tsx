import type { Metadata } from 'next';

export const metadata: Metadata = {
    title: 'Vision & Mission',
    description: 'The vision, mission and values behind Top Ranking University.',
    alternates: { canonical: '/vision_mission' },
};

export default function VisionMissionPage() {
    return (
        <main style={{ background: '#f7f4ee', minHeight: '100vh' }}>
            <section style={{ background: '#070642', color: '#fff', padding: '64px 0' }}>
                <div className="container">
                    <h1 style={{ fontSize: 40, fontWeight: 800 }}>Vision &amp; Mission</h1>
                    <p style={{ maxWidth: 680, opacity: 0.85, marginTop: 12, lineHeight: 1.7 }}>
                        We believe rankings should be a roadmap, not a leaderboard. Our work is guided by three commitments:
                        transparency, reliability and uniqueness.
                    </p>
                </div>
            </section>
            <section className="container" style={{ padding: '56px 12px' }}>
                <div className="row g-4">
                    {[
                        { title: 'Vision', body: 'A world where every student can see clearly through the noise of rankings, marketing and hearsay — and choose a path that genuinely fits.', color: '#9a3197' },
                        { title: 'Mission', body: 'Turn complex institutional data into trustworthy, comparable insight, and pair it with assessments and counselling that put the student first.', color: '#0f766e' },
                        { title: 'Values', body: 'Transparency in sources. Reliability in method. Uniqueness in how we measure what matters — outcomes, contribution and student experience.', color: '#b45309' },
                    ].map((c) => (
                        <div className="col-md-4" key={c.title}>
                            <div className="card border-0 shadow-sm h-100" style={{ borderRadius: 14, borderTop: `4px solid ${c.color}` }}>
                                <div className="card-body p-4">
                                    <h4 className="fw-bold" style={{ color: c.color }}>{c.title}</h4>
                                    <p className="text-muted mb-0" style={{ fontSize: 14, lineHeight: 1.7 }}>{c.body}</p>
                                </div>
                            </div>
                        </div>
                    ))}
                </div>

                <div className="card border-0 shadow-sm mt-4" style={{ borderRadius: 14 }}>
                    <div className="card-body p-4">
                        <h5 className="fw-bold mb-3">How we measure a university</h5>
                        <div className="row g-3">
                            {[
                                ['Academic reputation', 'Peer review and employer perception from global ranking bodies.'],
                                ['Student outcomes', 'Graduate employability, salary bands and placement support.'],
                                ['Access & scholarships', 'Tuition, funding available and affordability for international students.'],
                                ['Experience', 'Campus, diversity, support services and verified student reviews.'],
                            ].map(([k, v]) => (
                                <div className="col-md-6" key={k}>
                                    <div className="p-3 rounded h-100" style={{ background: '#f8fafc' }}>
                                        <div className="fw-semibold">{k}</div>
                                        <div className="text-muted" style={{ fontSize: 13 }}>{v}</div>
                                    </div>
                                </div>
                            ))}
                        </div>
                    </div>
                </div>
            </section>
        </main>
    );
}
