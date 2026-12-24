'use client';

import { useState, useEffect, useCallback } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import Link from 'next/link';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { useWebSocket } from '@/hooks/useWebSocket';

const ClockIcon = () => (
    <svg className="w-16 h-16" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 8v4l3 3m6-3a9 9 0 11-18 0 9 9 0 0118 0z" />
    </svg>
);

const CheckCircleIcon = () => (
    <svg className="w-16 h-16" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z" />
    </svg>
);

const XCircleIcon = () => (
    <svg className="w-16 h-16" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M10 14l2-2m0 0l2-2m-2 2l-2-2m2 2l2 2m7-2a9 9 0 11-18 0 9 9 0 0118 0z" />
    </svg>
);

const BrainIcon = () => (
    <svg className="w-12 h-12" fill="none" stroke="currentColor" viewBox="0 0 24 24">
        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9.663 17h4.673M12 3v1m6.364 1.636l-.707.707M21 12h-1M4 12H3m3.343-5.657l-.707-.707m2.828 9.9a5 5 0 117.072 0l-.548.547A3.374 3.374 0 0014 18.469V19a2 2 0 11-4 0v-.531c0-.895-.356-1.754-.988-2.386l-.548-.547z" />
    </svg>
);

export default function PsychometricTestPage() {
    const router = useRouter();
    const { user, token, isLoading } = useAuth();
    const [registration, setRegistration] = useState<any>(null);
    const [registrations, setRegistrations] = useState<any[]>([]);
    const [attemptResults, setAttemptResults] = useState<any[]>([]);
    const [loading, setLoading] = useState(true);
    const [submitting, setSubmitting] = useState(false);
    const [error, setError] = useState('');
    const [readError, setReadError] = useState('');

    const checkRegistrationStatus = useCallback(async () => {
        setReadError('');
        try {

            const response = await fetch(`${API_URL}/api/psychometric/registration`, {
                credentials: 'include',
                headers: {},
            });


            if (response.ok) {
                const data = await response.json();
                setRegistration(data.registration || null);
                setRegistrations(data.registrations || (data.registration ? [data.registration] : []));
                try { const historyRes = await fetch(`${API_URL}/api/psychometric/history`, { credentials: 'include' }); if (historyRes.ok) { const historyData = await historyRes.json(); setAttemptResults(historyData.results || []); } } catch { setAttemptResults([]); }
            } else {
                setReadError(safeApiErrorMessage(response.status));
            }
        } catch {
            setReadError('Could not load your registration. Please check your connection and try again.');
        } finally {
            setLoading(false);
        }
    }, [token]);

    useEffect(() => {

        if (!isLoading && !user) {
            router.push('/login');
            return;
        }

        if (user && token) {

            checkRegistrationStatus();
        } else {

        }
    }, [user, token, isLoading, checkRegistrationStatus]);

    const wsUrl = user?.id ? `${API_URL.replace(/^https?/, 'ws')}/ws/student?user_id=${user.id}` : '';
    const { isConnected } = useWebSocket(wsUrl, {
        onMessage: (data) => {

            if (data.type === 'psychometric_approval' && data.user_id === user?.id) {
                console.log('Psychometric registration approved!');

                checkRegistrationStatus();
            }
        },
        onOpen: () => {
            console.log('WebSocket connected for Psychometric updates');
        },
        onError: (err) => {
            console.error('WebSocket connection error for Psychometric:', err);
        }
    });

    const handleRegister = async () => {
        setError('');
        setSubmitting(true);

        try {
            const response = await fetch(`${API_URL}/api/psychometric/register`, {
                credentials: 'include',
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
            });

            if (response.ok) {
                await checkRegistrationStatus();
            } else {
                setError(safeApiErrorMessage(response.status));
            }
        } catch (error) {
            setError('An error occurred. Please try again.');
        } finally {
            setSubmitting(false);
        }
    };

    if (isLoading || loading) {
        return (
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
                    <div style={{ color: '#9a3197', fontSize: '18px', fontWeight: '600' }}>Loading...</div>
                </div>
                <style jsx>{`
                    @keyframes spin {
                        0% { transform: rotate(0deg); }
                        100% { transform: rotate(360deg); }
                    }
                `}</style>
            </div>
        );
    }

    return (
        <div className="min-h-screen" style={{ backgroundColor: '#faf4ec', padding: '40px 20px' }}>
            <div style={{ maxWidth: '800px', margin: '0 auto' }}>
                {}
                <div style={{ marginBottom: '32px', textAlign: 'center', position: 'relative' }}>
                    <div style={{ position: 'absolute', top: 0, right: 0, display: 'flex', alignItems: 'center' }}>
                        <div style={{
                            width: '8px',
                            height: '8px',
                            borderRadius: '50%',
                            backgroundColor: isConnected ? '#10b981' : '#ef4444',
                            marginRight: '8px'
                        }} />
                        <span style={{ fontSize: '12px', color: '#6b7280' }}>
                            {isConnected ? 'Real-time On' : 'Connecting...'}
                        </span>
                    </div>
                    <div style={{ display: 'flex', justifyContent: 'center', marginBottom: '16px', color: '#9a3197' }}>
                        <BrainIcon />
                    </div>
                    <h1 style={{ fontSize: '36px', fontWeight: 'bold', color: '#9a3197', marginBottom: '12px' }}>
                        Psychometric Test
                    </h1>
                    <p style={{ fontSize: '16px', color: '#6b7280' }}>
                        Assess your emotional and cognitive traits (For students of all ages)
                    </p>
                </div>

                {}
                {registration ? (
                    <div style={{
                        backgroundColor: 'white',
                        borderRadius: '16px',
                        padding: '32px',
                        boxShadow: '0 4px 12px rgba(0, 0, 0, 0.1)'
                    }}>
                        {registration.status === 'pending' && (
                            <div style={{ textAlign: 'center' }}>
                                <div style={{ display: 'flex', justifyContent: 'center', marginBottom: '16px', color: '#f59e0b' }}>
                                    <ClockIcon />
                                </div>
                                <h2 style={{ fontSize: '24px', fontWeight: 'bold', color: '#f59e0b', marginBottom: '12px' }}>
                                    Pending Approval
                                </h2>
                                <p style={{ color: '#6b7280', marginBottom: '24px' }}>
                                    Your registration is awaiting admin approval. You'll be notified once it's approved.
                                </p>
                                <div style={{
                                    backgroundColor: '#fef3c7',
                                    padding: '16px',
                                    borderRadius: '8px',
                                    border: '2px solid #f59e0b'
                                }}>
                                    <p style={{ fontSize: '14px', color: '#92400e' }}>
                                        <strong>Name:</strong> {registration.name}<br />
                                        <strong>Age:</strong> {registration.age}<br />
                                        <strong>Type:</strong> {registration.student_type}
                                    </p>
                                </div>
                            </div>
                        )}

                        {registration.status === 'approved' && (
                            <div style={{ textAlign: 'center' }}>
                                <div style={{ display: 'flex', justifyContent: 'center', marginBottom: '16px', color: '#10b981' }}>
                                    <CheckCircleIcon />
                                </div>

                                <h2 style={{ fontSize: '24px', fontWeight: 'bold', color: '#10b981', marginBottom: '12px' }}>
                                    Test Approved!
                                </h2>
                                <p style={{ color: '#6b7280', marginBottom: '24px' }}>
                                    Your registration has been approved. You can now take the Psychometric test.
                                </p>

                                <Link
                                    href={`/student/test/psychometric-test?attempt_id=${encodeURIComponent(registration.attempt_id || registration.id)}`}
                                    style={{
                                        display: 'inline-block',
                                        backgroundColor: '#9a3197',
                                        color: 'white',
                                        padding: '16px 48px',
                                        borderRadius: '50px',
                                        textDecoration: 'none',
                                        fontSize: '18px',
                                        fontWeight: '600',
                                        boxShadow: '0 4px 12px rgba(154, 49, 151, 0.3)',
                                        transition: 'transform 0.3s ease'
                                    }}
                                    onMouseOver={(e) => e.currentTarget.style.transform = 'scale(1.05)'}
                                    onMouseOut={(e) => e.currentTarget.style.transform = 'scale(1)'}
                                >
                                    Go to Psychometric Test →
                                </Link>
                            </div>
                        )}

                        {registration.status === 'completed' && (
                            <div style={{ textAlign: 'center' }}>
                                <div style={{ display: 'flex', justifyContent: 'center', marginBottom: '16px', color: '#10b981' }}><CheckCircleIcon /></div>
                                <h2 style={{ fontSize: '24px', fontWeight: 'bold', color: '#10b981', marginBottom: '12px' }}>Attempt Completed</h2>
                                <p style={{ color: '#6b7280', marginBottom: '24px' }}>This attempt is complete. You can review your result or request another attempt for admin approval.</p>
                                <Link href={`/student/test/assessment-result?id=${encodeURIComponent(registration.result_id || "")}&type=psychometric`} style={{ display: 'inline-block', margin: '8px', backgroundColor: '#059669', color: 'white', padding: '14px 28px', borderRadius: '999px', textDecoration: 'none', fontWeight: 600 }}>View Result</Link>
                                <button onClick={handleRegister} disabled={submitting} style={{ display: 'inline-block', margin: '8px', backgroundColor: submitting ? '#9ca3af' : '#9a3197', color: 'white', padding: '14px 28px', borderRadius: '999px', border: 0, fontWeight: 600, cursor: submitting ? 'not-allowed' : 'pointer' }}>{submitting ? 'Requesting…' : 'Request Retake'}</button>
                            </div>
                        )}

                        {registration.status === 'expired' && (
                            <div style={{ textAlign: 'center' }}>
                                <div style={{ display: 'flex', justifyContent: 'center', marginBottom: '16px', color: '#f59e0b' }}>
                                    <ClockIcon />
                                </div>
                                <h2 style={{ fontSize: '24px', fontWeight: 'bold', color: '#f59e0b', marginBottom: '12px' }}>Approval Expired</h2>
                                <p style={{ color: '#6b7280', marginBottom: '24px' }}>Your approval window passed before the test was started. You can request a new attempt below.</p>
                                <button onClick={handleRegister} disabled={submitting} style={{ display: 'inline-block', margin: '8px', backgroundColor: submitting ? '#9ca3af' : '#9a3197', color: 'white', padding: '14px 28px', borderRadius: '999px', border: 0, fontWeight: 600, cursor: submitting ? 'not-allowed' : 'pointer' }}>{submitting ? 'Requesting…' : 'Request Retake'}</button>
                            </div>
                        )}

                        {registration.status === 'rejected' && (
                            <div style={{ textAlign: 'center' }}>
                                <div style={{ display: 'flex', justifyContent: 'center', marginBottom: '16px', color: '#ef4444' }}>
                                    <XCircleIcon />
                                </div>
                                <h2 style={{ fontSize: '24px', fontWeight: 'bold', color: '#ef4444', marginBottom: '12px' }}>
                                    Registration Rejected
                                </h2>
                                <p style={{ color: '#6b7280', marginBottom: '16px' }}>
                                    Your registration was not approved.
                                </p>
                                {registration.reason && (
                                    <div style={{
                                        backgroundColor: '#fee2e2',
                                        padding: '16px',
                                        borderRadius: '8px',
                                        border: '2px solid #ef4444',
                                        marginBottom: '24px'
                                    }}>
                                        <p style={{ fontSize: '14px', color: '#991b1b' }}>
                                            <strong>Reason:</strong> {registration.reason}
                                        </p>
                                    </div>
                                )}
                                <button onClick={handleRegister} disabled={submitting} style={{ display: 'inline-block', margin: '8px', backgroundColor: submitting ? '#9ca3af' : '#9a3197', color: 'white', padding: '14px 28px', borderRadius: '999px', border: 0, fontWeight: 600, cursor: submitting ? 'not-allowed' : 'pointer' }}>{submitting ? 'Requesting…' : 'Request Again'}</button>
                            </div>
                        )}
                    </div>
                ) : (
                    <div style={{
                        backgroundColor: 'white',
                        borderRadius: '16px',
                        padding: '32px',
                        boxShadow: '0 4px 12px rgba(0, 0, 0, 0.1)',
                        textAlign: 'center'
                    }}>
                        <h2 style={{ fontSize: '24px', fontWeight: 'bold', color: '#1f2937', marginBottom: '16px' }}>
                            Register for Psychometric Test
                        </h2>
                        <p style={{ fontSize: '16px', color: '#6b7280', marginBottom: '24px' }}>
                            Click the button below to register. Your details will be automatically fetched from your profile.
                        </p>

                        {readError && (
                            <div role="alert" style={{ backgroundColor: '#fee2e2', color: '#991b1b', padding: '12px', borderRadius: '8px', marginBottom: '20px', fontSize: '14px' }}>
                                {readError}
                                <button type="button" onClick={() => { setLoading(true); void checkRegistrationStatus(); }} style={{ display: 'block', margin: '8px auto 0', background: 'transparent', border: 0, color: '#991b1b', textDecoration: 'underline', cursor: 'pointer' }}>Retry loading status</button>
                            </div>
                        )}

                        {error && (
                            <div style={{
                                backgroundColor: '#fee2e2',
                                color: '#991b1b',
                                padding: '12px',
                                borderRadius: '8px',
                                marginBottom: '20px',
                                fontSize: '14px'
                            }}>
                                {error}
                            </div>
                        )}

                        <button
                            onClick={handleRegister}
                            disabled={submitting}
                            style={{
                                backgroundColor: submitting ? '#9ca3af' : '#9a3197',
                                color: 'white',
                                padding: '16px 48px',
                                borderRadius: '50px',
                                border: 'none',
                                fontSize: '18px',
                                fontWeight: '600',
                                cursor: submitting ? 'not-allowed' : 'pointer',
                                transition: 'all 0.3s ease',
                                boxShadow: '0 4px 12px rgba(154, 49, 151, 0.3)'
                            }}
                            onMouseOver={(e) => {
                                if (!submitting) e.currentTarget.style.transform = 'scale(1.05)';
                            }}
                            onMouseOut={(e) => {
                                if (!submitting) e.currentTarget.style.transform = 'scale(1)';
                            }}
                        >
                            {submitting ? 'Submitting...' : 'Submit Registration'}
                        </button>
                    </div>
                )}

                {registrations.length > 0 && (
                    <section style={{ marginTop: '24px', background: 'white', borderRadius: '12px', padding: '20px', boxShadow: '0 2px 8px rgba(0,0,0,.08)' }}>
                        <h2 style={{ fontSize: '18px', fontWeight: 700, color: '#1f2937', marginBottom: '12px' }}>Attempt History</h2>
                        <div style={{ display: 'grid', gap: '8px' }}>
                            {registrations.map((attempt, index) => { const result = attemptResults.find((item) => item.attempt_id === attempt.attempt_id || item.attempt_id === attempt.id); return <div key={attempt.id || index} style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: '12px', padding: '10px 12px', background: '#f9fafb', borderRadius: '8px', fontSize: '14px' }}><span>Attempt {registrations.length - index} · {new Date(attempt.created_at).toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' })}</span><span style={{ display: 'flex', alignItems: 'center', gap: '10px' }}><strong style={{ textTransform: 'capitalize' }}>{attempt.status}</strong>{result && <Link href={'/student/test/assessment-result?id='+encodeURIComponent(result.id)+'&type=psychometric'} style={{ color: '#9a3197', fontWeight: 600 }}>View result</Link>}</span></div>; })}
                        </div>
                    </section>
                )}

                {}
                <div style={{ marginTop: '24px', textAlign: 'center' }}>
                    <Link
                        href="/student/test"
                        style={{
                            color: '#9a3197',
                            textDecoration: 'none',
                            fontSize: '16px',
                            fontWeight: '600'
                        }}
                    >
                        ← Back to Dashboard
                    </Link>
                </div>
            </div>
        </div>
    );
}
