import type { Metadata } from 'next';
import CareerQuiz from './CareerQuiz';

export const metadata: Metadata = {
    title: 'Free Career Interest Survey',
    description: 'A free 2-minute career interest quiz with instant results and suggested study areas.',
    alternates: { canonical: '/career-interest-survey' },
};

export default function CareerInterestSurveyPage() {
    return (
        <main style={{ background: '#f7f4ee', minHeight: '100vh' }}>
            <section style={{ background: 'linear-gradient(135deg,#0f766e,#070642)', color: '#fff', padding: '56px 0' }}>
                <div className="container">
                    <p style={{ letterSpacing: 2, fontSize: 12, textTransform: 'uppercase', opacity: 0.75 }}>Free · no signup needed</p>
                    <h1 style={{ fontSize: 38, fontWeight: 800 }}>Career interest survey</h1>
                    <p style={{ maxWidth: 640, opacity: 0.88, marginTop: 10, lineHeight: 1.7 }}>
                        Twelve quick statements. At the end you will see your strongest interest themes and the study
                        areas that fit them. The full PESCIO assessment goes deeper.
                    </p>
                </div>
            </section>
            <CareerQuiz />
        </main>
    );
}
