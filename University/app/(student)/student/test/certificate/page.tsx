'use client';

import { Suspense, useEffect, useState } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import Certificate from '@/components/Certificate';
import Link from 'next/link';
import { useAuth } from '@/contexts/AuthContext';
import { API_URL } from '@/lib/config';

function CertificateContent() {
    const searchParams = useSearchParams();
    const router = useRouter();
    const { user, isLoading: authLoading } = useAuth();
    const id = searchParams.get('id') || '';

    const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');
    const [errorMsg, setErrorMsg] = useState('');
    const [cert, setCert] = useState<{
        testType: 'MVTI' | 'Cognitive' | 'Psychometric';
        userName: string;
        score: number;
        maxScore: number;
        date: string;
        mbtiType?: string;
    } | null>(null);

    useEffect(() => {
        if (authLoading) return;
        if (!user) { router.push('/login'); return; }
        if (!id) {
            setErrorMsg('This certificate link is invalid — no result id was provided.');
            setState('error');
            return;
        }
        // The certificate must be built exclusively from the server-side result.
        // Query-string score/name/type are ignored: they are trivially forgeable.
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/test/user-results`, { credentials: 'include' });
                if (!res.ok) {
                    setErrorMsg('We could not verify this certificate. Please try again.');
                    setState('error');
                    return;
                }
                const data = await res.json().catch(() => null);
                const result = (data?.results || []).find((r: any) => r.id === id);
                if (!result) {
                    setErrorMsg('This certificate could not be verified. It may belong to another account or the result may not exist.');
                    setState('error');
                    return;
                }
                const score = Number(result.total_score) || 0;
                const maxScore = Number(result.max_score) || 0;
                if (maxScore <= 0 || score < 0 || score > maxScore) {
                    setErrorMsg('This result data is invalid and cannot be certified.');
                    setState('error');
                    return;
                }
                setCert({
                    testType: result.test_type === 'mvti' ? 'MVTI' : 'Cognitive',
                    userName: user.name || 'Student',
                    score,
                    maxScore,
                    date: result.completed_at || new Date().toISOString(),
                    mbtiType: result.test_type === 'mvti' ? (result as any).mbti_type : undefined,
                });
                setState('ready');
            } catch {
                setErrorMsg('Could not reach the service. Please check your connection and try again.');
                setState('error');
            }
        })();
        // Depend on the user's id, not the user object: an auth provider that
        // hands back a new object each render would otherwise refetch forever.
    }, [user?.id, authLoading, id, router]);

    if (state === 'loading') {
        return (
            <div className="min-h-screen flex items-center justify-center" style={{ backgroundColor: '#faf4ec' }}>
                <div style={{ color: '#9a3197', fontSize: '18px', fontWeight: '600' }}>Verifying certificate…</div>
            </div>
        );
    }

    if (state === 'error' || !cert) {
        return (
            <div className="min-h-screen flex items-center justify-center" style={{ backgroundColor: '#faf4ec' }}>
                <div className="text-center" style={{ maxWidth: '480px', padding: '0 20px' }}>
                    <p role="alert" style={{ color: '#b91c1c', fontSize: '16px', marginBottom: '20px' }}>
                        {errorMsg}
                    </p>
                    <Link
                        href="/student/test"
                        style={{
                            display: 'inline-block',
                            padding: '12px 32px',
                            backgroundColor: '#9a3197',
                            color: 'white',
                            borderRadius: '8px',
                            textDecoration: 'none',
                            fontWeight: '600'
                        }}
                    >
                        Back to Dashboard
                    </Link>
                </div>
            </div>
        );
    }

    return (
        <div className="min-h-screen" style={{ backgroundColor: '#faf4ec', padding: '40px 20px' }}>
            <div style={{ maxWidth: '1200px', margin: '0 auto' }}>
                <Link
                    href="/student/test"
                    style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: '8px',
                        padding: '10px 20px',
                        backgroundColor: '#9a3197',
                        color: 'white',
                        borderRadius: '8px',
                        textDecoration: 'none',
                        fontWeight: '600',
                        fontSize: '14px',
                        marginBottom: '30px',
                        transition: 'all 0.3s ease'
                    }}
                >
                    <svg style={{ width: '20px', height: '20px' }} fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M10 19l-7-7m0 0l7-7m-7 7h18" />
                    </svg>
                    Back to Dashboard
                </Link>

                <div style={{
                    display: 'flex',
                    justifyContent: 'center',
                    transform: 'scale(0.7)',
                    transformOrigin: 'top center'
                }}>
                    <Certificate
                        userName={cert.userName}
                        testType={cert.testType}
                        score={cert.score}
                        maxScore={cert.maxScore}
                        completedDate={cert.date}
                        certificateId={id}
                        mbtiType={cert.mbtiType}
                    />
                </div>
            </div>
        </div>
    );
}

export default function CertificatePage() {
    return (
        <Suspense fallback={
            <div className="min-h-screen flex items-center justify-center" style={{ backgroundColor: '#faf4ec' }}>
                <div className="text-center">
                    <div style={{
                        width: '60px',
                        height: '60px',
                        border: '4px solid #e5e7eb',
                        borderTop: '4px solid #9a3197',
                        borderRadius: '50%',
                        animation: 'spin 1s linear infinite',
                        margin: '0 auto 16px'
                    }}></div>
                    <div style={{ color: '#9a3197', fontSize: '18px', fontWeight: '600' }}>Loading Certificate...</div>
                </div>
                <style jsx>{`
                    @keyframes spin {
                        0% { transform: rotate(0deg); }
                        100% { transform: rotate(360deg); }
                    }
                `}</style>
            </div>
        }>
            <CertificateContent />
        </Suspense>
    );
}
