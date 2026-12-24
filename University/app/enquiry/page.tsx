import type { Metadata } from 'next';
import { Suspense } from 'react';
import EnquiryClient from './EnquiryClient';

export const metadata: Metadata = {
    title: 'Enquire Now',
    description: 'Talk to a TRU counsellor about universities, courses, scholarships and applications.',
    alternates: { canonical: '/enquiry' },
};

export default function EnquiryPage() {
    return (
        <main style={{ background: '#f7f4ee', minHeight: '100vh' }}>
            <section style={{ background: 'linear-gradient(135deg,#070642,#3b2b6b)', color: '#fff', padding: '56px 0' }}>
                <div className="container">
                    <h1 style={{ fontSize: 38, fontWeight: 800 }}>Talk to a counsellor</h1>
                    <p style={{ maxWidth: 640, opacity: 0.88, marginTop: 10, lineHeight: 1.7 }}>
                        Tell us what you are planning and we will get back within one working day with a shortlist,
                        fee estimates and next steps.
                    </p>
                </div>
            </section>
            <Suspense fallback={<div className="container py-5 text-muted">Loading…</div>}>
                <EnquiryClient />
            </Suspense>
        </main>
    );
}
