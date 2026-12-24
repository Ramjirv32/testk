import type { Metadata } from 'next';
import CompareClient from './CompareClient';

export const metadata: Metadata = {
    title: 'Compare Universities',
    description: 'Compare up to four universities side by side: rankings, tuition, type and programmes.',
    alternates: { canonical: '/compare' },
};

export default function ComparePage() {
    return (
        <main style={{ background: '#f7f4ee', minHeight: '100vh' }}>
            <section style={{ background: 'linear-gradient(135deg,#070642,#3b2b6b)', color: '#fff', padding: '48px 0' }}>
                <div className="container">
                    <h1 style={{ fontSize: 36, fontWeight: 800 }}>Compare universities</h1>
                    <p style={{ maxWidth: 640, opacity: 0.88, marginTop: 8 }}>
                        Pick up to four universities and compare rankings, tuition and programme breadth side by side.
                    </p>
                </div>
            </section>
            <CompareClient />
        </main>
    );
}
