'use client';

import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { useTestRegistrationWebSocket } from '@/hooks/useTestRegistrationWebSocket';

interface RegistrationStatus {
    status: 'pending' | 'approved' | 'rejected' | 'in_progress' | 'completed' | 'expired' | 'void';
    reason?: string;
    created_at?: string;
}

export default function PescioRegisterPage() {
    const router = useRouter();
    const { user, token, isLoading } = useAuth();
    const [registrationStatus, setRegistrationStatus] = useState<RegistrationStatus | null>(null);
    const [loading, setLoading] = useState(true);
    const [statusError, setStatusError] = useState('');
    const [submitting, setSubmitting] = useState(false);

    useTestRegistrationWebSocket({
        userId: user?.id,
        testType: 'pescio',
        onRegistrationApproved: (data) => {
            console.log(' PESCIO Registration approved:', data);
            setRegistrationStatus({
                status: 'approved',
                created_at: registrationStatus?.created_at || new Date().toISOString(),
            });

            alert(' Your PESCIO test registration has been approved! You can now take the test.');
        },
        onRegistrationRejected: (data) => {
            console.log(' PESCIO Registration rejected:', data);
            setRegistrationStatus({
                status: 'rejected',
                reason: data.reason,
                created_at: registrationStatus?.created_at || new Date().toISOString(),
            });

            alert(` Your PESCIO test registration has been rejected. Reason: ${data.reason}`);
        },
    });

    useEffect(() => {
        if (!isLoading && !user) {
            router.push('/login');
            return;
        }

        if (user && token) {
            checkRegistrationStatus();
        }
    }, [user, token, isLoading]);

    const checkRegistrationStatus = async () => {
        try {
            const response = await fetch(`${API_URL}/api/pescio/registration`, {
                credentials: 'include',
                headers: {},
            });

            if (response.ok) {
                const data = await response.json();
                if (data.registration) {
                    setRegistrationStatus({
                        status: data.registration.status,
                        reason: data.registration.reason,
                        created_at: data.registration.created_at,
                    });
                }
            }
        } catch (error) {
            console.error('Error checking registration status:', error);
            setStatusError('We could not check your registration status. If you already registered, registering again is harmless — the server will tell you.');
        } finally {
            setLoading(false);
        }
    };

    const handleRegister = async () => {
        setSubmitting(true);
        try {
            const response = await fetch(`${API_URL}/api/pescio/register`, {
                credentials: 'include',
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify({
                    user_id: user?.id,
                    email: user?.email,
                    name: user?.name,
                    age: user?.age,
                }),
            });

            if (response.ok) {
                setRegistrationStatus({
                    status: 'pending',
                    created_at: new Date().toISOString(),
                });
                alert('Registration submitted! Waiting for admin approval...');
            } else {
                alert((await response.json().catch(() => null))?.error || safeApiErrorMessage(response.status));
            }
        } catch {
            alert('Could not submit your registration. Please check your connection and try again.');
        } finally {
            setSubmitting(false);
        }
    };

    if (isLoading || loading) {
        return (
            <div className="min-h-screen flex items-center justify-center" style={{ backgroundColor: '#faf4ec' }}>
                <div className="spinner-border text-primary" role="status">
                    <span className="visually-hidden">Loading...</span>
                </div>
            </div>
        );
    }

    return (
        <div style={{ minHeight: '100vh', backgroundColor: '#faf4ec', padding: '40px 20px' }}>
            <div style={{ maxWidth: '600px', margin: '0 auto' }}>
                <div
                    style={{
                        backgroundColor: 'white',
                        borderRadius: '16px',
                        padding: '40px',
                        boxShadow: '0 10px 40px rgba(0, 0, 0, 0.1)',
                    }}
                >
                    {}
                    <div style={{ textAlign: 'center', marginBottom: '24px' }}>
                        <div
                            style={{
                                width: '80px',
                                height: '80px',
                                borderRadius: '50%',
                                backgroundColor: '#cffafe',
                                margin: '0 auto 16px',
                                display: 'flex',
                                alignItems: 'center',
                                justifyContent: 'center',
                            }}
                        >
                            <svg style={{ width: '48px', height: '48px', color: '#06b6d4' }} fill="none" stroke="currentColor" viewBox="0 0 24 24">
                                <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M9 12l2 2 4-4M7.835 4.697a3.42 3.42 0 001.946-.806 3.42 3.42 0 014.438 0 3.42 3.42 0 001.946.806 3.42 3.42 0 013.138 3.138 3.42 3.42 0 00.806 1.946 3.42 3.42 0 010 4.438 3.42 3.42 0 00-.806 1.946 3.42 3.42 0 01-3.138 3.138 3.42 3.42 0 00-1.946.806 3.42 3.42 0 01-4.438 0 3.42 3.42 0 00-1.946-.806 3.42 3.42 0 01-3.138-3.138 3.42 3.42 0 00-.806-1.946 3.42 3.42 0 010-4.438 3.42 3.42 0 00.806-1.946 3.42 3.42 0 013.138-3.138z" />
                            </svg>
                        </div>
                    </div>

                    {}
                    <h1 style={{ fontSize: '28px', fontWeight: 'bold', color: '#1f2937', marginBottom: '12px', textAlign: 'center' }}>
                        PESCIO Test Registration
                    </h1>

                    <p style={{ fontSize: '16px', color: '#6b7280', marginBottom: '32px', textAlign: 'center' }}>
                        Register for the PESCIO career interest test. Your registration will be reviewed by an admin before you can proceed.
                    </p>

                    {}
                    {registrationStatus ? (
                        <div
                            style={{
                                backgroundColor: registrationStatus.status === 'pending' || registrationStatus.status === 'in_progress' ? '#fef3c7' :
                                    registrationStatus.status === 'approved' || registrationStatus.status === 'completed' ? '#d1fae5' : '#fee2e2',
                                border: `2px solid ${registrationStatus.status === 'pending' || registrationStatus.status === 'in_progress' ? '#f59e0b' :
                                    registrationStatus.status === 'approved' || registrationStatus.status === 'completed' ? '#10b981' : '#ef4444'}`,
                                borderRadius: '12px',
                                padding: '20px',
                                marginBottom: '24px',
                                textAlign: 'center',
                            }}
                        >
                            <div style={{
                                fontSize: '14px',
                                fontWeight: '600',
                                color: registrationStatus.status === 'pending' || registrationStatus.status === 'in_progress' ? '#92400e' :
                                    registrationStatus.status === 'approved' || registrationStatus.status === 'completed' ? '#065f46' : '#7f1d1d',
                                marginBottom: '8px',
                                textTransform: 'uppercase',
                            }}>
                                Registration Status
                            </div>

                            <div style={{
                                fontSize: '20px',
                                fontWeight: 'bold',
                                color: registrationStatus.status === 'pending' || registrationStatus.status === 'in_progress' ? '#d97706' :
                                    registrationStatus.status === 'approved' || registrationStatus.status === 'completed' ? '#059669' : '#dc2626',
                                marginBottom: '12px',
                                textTransform: 'capitalize',
                            }}>
                                {registrationStatus.status.replace('_', ' ')}
                            </div>

                            {(registrationStatus.status === 'approved' || registrationStatus.status === 'in_progress') && (
                                <button
                                    onClick={() => router.push('/student/test/pescio-test' + (registrationStatus.status === 'in_progress' ? '?mode=resume' : ''))}
                                    style={{
                                        backgroundColor: '#059669',
                                        color: 'white',
                                        border: 'none',
                                        padding: '10px 24px',
                                        borderRadius: '8px',
                                        fontSize: '14px',
                                        fontWeight: '600',
                                        cursor: 'pointer',
                                        marginTop: '12px',
                                    }}
                                >
                                    {registrationStatus.status === 'in_progress' ? 'Resume Test →' : 'Take Test Now →'}
                                </button>
                            )}

                            {registrationStatus.status === 'completed' && (
                                <p style={{ fontSize: '13px', color: '#065f46', marginTop: '8px' }}>
                                    You have already completed this test.
                                </p>
                            )}

                            {registrationStatus.status === 'pending' && (
                                <p style={{ fontSize: '13px', color: '#92400e', marginTop: '8px' }}>
                                    Please wait for admin approval. You can check back later.
                                </p>
                            )}

                            {(registrationStatus.status === 'expired' || registrationStatus.status === 'void') && (
                                <p style={{ fontSize: '13px', color: '#7f1d1d', marginTop: '8px' }}>
                                    {registrationStatus.status === 'expired'
                                        ? 'This registration expired before you started the test. You can register again.'
                                        : 'This attempt was voided. You can register again.'}
                                </p>
                            )}

                            {registrationStatus.status === 'rejected' && (
                                <div style={{ marginTop: '12px' }}>
                                    <p style={{ fontSize: '13px', color: '#7f1d1d', marginBottom: '8px' }}>
                                        Reason: {registrationStatus.reason || 'Not specified'}
                                    </p>
                                    {statusError && (
                                        <div role="alert" style={{ background: '#fef2f2', border: '1px solid #fecaca', borderRadius: '10px', padding: '12px 14px', color: '#b91c1c', fontSize: '13px', marginBottom: '14px' }}>
                                            {statusError}
                                        </div>
                                    )}
                                    <button
                                        onClick={handleRegister}
                                        style={{
                                            backgroundColor: '#dc2626',
                                            color: 'white',
                                            border: 'none',
                                            padding: '10px 24px',
                                            borderRadius: '8px',
                                            fontSize: '14px',
                                            fontWeight: '600',
                                            cursor: 'pointer',
                                            marginTop: '8px',
                                        }}
                                    >
                                        Try Again
                                    </button>
                                </div>
                            )}
                        </div>
                                        ) : (
                        <>
                            <div style={{
                                backgroundColor: '#f0f9ff',
                                border: '2px solid #0284c7',
                                borderRadius: '12px',
                                padding: '20px',
                                marginBottom: '24px',
                            }}>
                                <div style={{ fontSize: '14px', color: '#1e40af', marginBottom: '8px', fontWeight: '600' }}>
                                    ℹ️ About this test
                                </div>
                                <ul style={{ fontSize: '13px', color: '#1e40af', margin: '0', paddingLeft: '20px' }}>
                                    <li>36 multiple-choice questions</li>
                                    <li>Career interest assessment (P-E-S-C-I-O)</li>
                                    <li>Takes approximately 15-20 minutes</li>
                                    <li>Available for all students</li>
                                </ul>
                            </div>

                            <button
                                onClick={handleRegister}
                                disabled={submitting}
                                style={{
                                    width: '100%',
                                    backgroundColor: '#06b6d4',
                                    color: 'white',
                                    border: 'none',
                                    padding: '14px',
                                    borderRadius: '8px',
                                    fontSize: '16px',
                                    fontWeight: '600',
                                    cursor: submitting ? 'not-allowed' : 'pointer',
                                    opacity: submitting ? 0.7 : 1,
                                    transition: 'all 0.3s ease',
                                }}
                                onMouseOver={(e) => {
                                    if (!submitting) e.currentTarget.style.backgroundColor = '#0891b2';
                                }}
                                onMouseOut={(e) => {
                                    if (!submitting) e.currentTarget.style.backgroundColor = '#06b6d4';
                                }}
                            >
                                {submitting ? 'Registering...' : 'Register for Test'}
                            </button>

                            <p style={{ fontSize: '12px', color: '#9ca3af', marginTop: '16px', textAlign: 'center' }}>
                                Your registration will be reviewed within 24 hours
                            </p>
                        </>
                    )}

                    {}
                    <button
                        onClick={() => router.back()}
                        style={{
                            width: '100%',
                            backgroundColor: 'transparent',
                            color: '#6b7280',
                            border: '2px solid #e5e7eb',
                            padding: '12px',
                            borderRadius: '8px',
                            fontSize: '14px',
                            fontWeight: '600',
                            cursor: 'pointer',
                            marginTop: '16px',
                            transition: 'all 0.3s ease',
                        }}
                        onMouseOver={(e) => {
                            e.currentTarget.style.backgroundColor = '#f3f4f6';
                        }}
                        onMouseOut={(e) => {
                            e.currentTarget.style.backgroundColor = 'transparent';
                        }}
                    >
                        ← Go Back
                    </button>
                </div>
            </div>
        </div>
    );
}
