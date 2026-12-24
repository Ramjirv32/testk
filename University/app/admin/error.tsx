'use client';

import { useEffect } from 'react';
import Link from 'next/link';

// Route-level safety net for the admin area. A malformed document should show
// this message instead of unmounting the whole site to a blank page.
export default function AdminError({
    error,
    reset,
}: {
    error: Error & { digest?: string };
    reset: () => void;
}) {
    useEffect(() => {
        console.error('Admin route render error:', error);
    }, [error]);

    return (
        <div
            style={{
                minHeight: '100vh',
                display: 'flex',
                flexDirection: 'column',
                alignItems: 'center',
                justifyContent: 'center',
                padding: '40px 20px',
                textAlign: 'center',
                backgroundColor: '#f8f9fa',
            }}
        >
            <div style={{ fontSize: '48px', marginBottom: '16px' }}>⚠️</div>
            <h1 style={{ fontSize: '24px', fontWeight: 700, color: '#070642', marginBottom: '10px' }}>
                Unable to load this admin page
            </h1>
            <p style={{ color: '#6b7280', maxWidth: '480px', marginBottom: '24px', lineHeight: 1.5 }}>
                The stored record could not be rendered. It may be incomplete or in an unsupported format.
                Nothing was changed.
            </p>
            <div style={{ display: 'flex', gap: '12px', flexWrap: 'wrap', justifyContent: 'center' }}>
                <button
                    onClick={() => reset()}
                    style={{
                        padding: '10px 22px',
                        backgroundColor: '#070642',
                        color: 'white',
                        border: 'none',
                        borderRadius: '8px',
                        fontWeight: 600,
                        cursor: 'pointer',
                    }}
                >
                    Try Again
                </button>
                <Link
                    href="/admin"
                    style={{
                        padding: '10px 22px',
                        backgroundColor: '#ffffff',
                        color: '#070642',
                        border: '1px solid #d1d5db',
                        borderRadius: '8px',
                        fontWeight: 600,
                        textDecoration: 'none',
                    }}
                >
                    Back to Admin
                </Link>
            </div>
        </div>
    );
}
