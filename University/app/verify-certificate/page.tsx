'use client';

import { Suspense, useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { API_URL } from '@/lib/config';

interface Verified {
    valid: boolean;
    revoked: boolean;
    cert_no: string;
    name: string;
    test: string;
    outcome?: string;
    issued_at: string;
}

function VerifyContent() {
    const params = useSearchParams();
    const [code, setCode] = useState(params.get('no') || '');
    const [state, setState] = useState<'idle' | 'loading' | 'found' | 'missing' | 'error'>('idle');
    const [cert, setCert] = useState<Verified | null>(null);
    const [message, setMessage] = useState('');

    const verify = useCallback(async (value: string) => {
        const trimmed = value.trim();
        if (!trimmed) return;
        setState('loading');
        setCert(null);
        setMessage('');
        try {
            const res = await fetch(`${API_URL}/api/public/certificates/${encodeURIComponent(trimmed)}`);
            const body = await res.json().catch(() => null);
            if (res.status === 404) {
                setState('missing');
                setMessage(body?.error || 'No certificate matches that number.');
                return;
            }
            if (!res.ok || !body) {
                setState('error');
                setMessage(body?.error || 'Could not verify the certificate right now.');
                return;
            }
            setCert(body);
            setState('found');
        } catch {
            setState('error');
            setMessage('Could not reach the verification service.');
        }
    }, []);

    useEffect(() => {
        const no = params.get('no');
        if (no) void verify(no);
    }, [params, verify]);

    return (
        <div style={{ minHeight: '100vh', background: '#f6f7f9', display: 'flex', flexDirection: 'column' }}>
            <header style={{ background: '#070642', color: '#fff', padding: '18px 24px' }}>
                <div style={{ maxWidth: 760, margin: '0 auto', fontWeight: 700, letterSpacing: 0.3 }}>
                    Top Ranking University
                    <span style={{ display: 'block', fontSize: 12, fontWeight: 400, color: '#c7d2fe', marginTop: 2 }}>
                        Certificate verification
                    </span>
                </div>
            </header>

            <main style={{ flex: 1, width: '100%', maxWidth: 760, margin: '0 auto', padding: '32px 18px' }}>
                <h1 style={{ fontSize: 26, fontWeight: 800, color: '#070642', marginBottom: 6 }}>Verify a certificate</h1>
                <p className="text-muted" style={{ fontSize: 14 }}>
                    Enter the certificate number printed at the bottom of a TRU certificate, for example
                    <code className="ms-1">TRU-CERT-2026-27-000001</code>.
                </p>

                <form
                    className="d-flex gap-2 mb-4"
                    onSubmit={(e) => { e.preventDefault(); void verify(code); }}
                >
                    <input
                        className="form-control"
                        placeholder="TRU-CERT-2026-27-000001"
                        value={code}
                        onChange={(e) => setCode(e.target.value)}
                    />
                    <button className="btn btn-primary px-4" type="submit" disabled={state === 'loading'}>
                        {state === 'loading' ? 'Checking…' : 'Verify'}
                    </button>
                </form>

                {state === 'found' && cert && (
                    <div className="card border-0 shadow-sm">
                        <div className="card-body">
                            <div className={`d-flex align-items-center gap-2 mb-3 ${cert.valid ? 'text-success' : 'text-danger'}`}>
                                <i className={`fas ${cert.valid ? 'fa-circle-check' : 'fa-circle-xmark'} fa-lg`} />
                                <strong>{cert.valid ? 'Valid certificate' : 'This certificate has been revoked'}</strong>
                            </div>
                            {[
                                ['Certificate number', cert.cert_no],
                                ['Awarded to', cert.name],
                                ['Assessment', cert.test],
                                ['Result', cert.outcome || 'Completed'],
                                ['Issued on', new Date(cert.issued_at).toLocaleDateString('en-US', { dateStyle: 'long' })],
                            ].map(([k, v]) => (
                                <div key={k} className="d-flex justify-content-between border-bottom py-2" style={{ fontSize: 14 }}>
                                    <span className="text-muted">{k}</span>
                                    <span className="fw-semibold text-end ms-3">{v}</span>
                                </div>
                            ))}
                        </div>
                    </div>
                )}

                {(state === 'missing' || state === 'error') && (
                    <div className={`alert ${state === 'missing' ? 'alert-warning' : 'alert-danger'}`}>{message}</div>
                )}
            </main>

            <footer style={{ borderTop: '1px solid #e5e7eb', background: '#fff', padding: '16px 24px', textAlign: 'center', fontSize: 12, color: '#6b7280' }}>
                Certificates are issued by Top Ranking University. Contact support if a certificate should not be valid.
            </footer>
        </div>
    );
}

export default function VerifyCertificatePage() {
    return (
        <Suspense fallback={<div className="text-center py-5 text-muted">Loading…</div>}>
            <VerifyContent />
        </Suspense>
    );
}
