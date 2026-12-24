'use client';

import { useState } from 'react';
import { API_URL } from '@/lib/config';

export default function NewsletterForm() {
    const [email, setEmail] = useState('');
    const [state, setState] = useState<'idle' | 'sending' | 'done'>('idle');
    const [error, setError] = useState('');

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setState('sending');
        setError('');
        try {
            const res = await fetch(`${API_URL}/api/public/newsletter`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ email, source: 'footer' }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || 'Could not subscribe.'); setState('idle'); return; }
            setState('done');
            setEmail('');
        } catch {
            setError('Could not reach the server.');
            setState('idle');
        }
    };

    return (
        <div style={{ borderBottom: '1px solid rgba(255,255,255,.12)', paddingBottom: 22, marginBottom: 26 }}>
            <div className="row align-items-center g-3">
                <div className="col-lg-5">
                    <h5 style={{ margin: 0, color: '#fff' }}>Get university insights by email</h5>
                    <p style={{ margin: '4px 0 0', fontSize: 13, color: 'rgba(255,255,255,.65)' }}>
                        Rankings, scholarships and deadlines. No spam, unsubscribe anytime.
                    </p>
                </div>
                <div className="col-lg-7">
                    {state === 'done' ? (
                        <div style={{ color: '#000', fontWeight: 600, fontSize: 14 }}>
                            ✓ You&apos;re subscribed. Look out for our next email.
                        </div>
                    ) : (
                        <form onSubmit={submit} className="d-flex gap-2 flex-wrap">
                            <input
                                type="email"
                                required
                                value={email}
                                onChange={(e) => setEmail(e.target.value)}
                                placeholder="you@example.com"
                                className="form-control"
                                style={{ maxWidth: 320, background: 'rgba(255,255,255,.1)', border: '1px solid rgba(255,255,255,.25)', color: '#fff' }}
                            />
                            <button type="submit" className="btn btn-light px-4" disabled={state === 'sending'}>
                                {state === 'sending' ? 'Subscribing…' : 'Subscribe'}
                            </button>
                            {error && <div style={{ color: '#fca5a5', fontSize: 12, width: '100%' }}>{error}</div>}
                        </form>
                    )}
                </div>
            </div>
        </div>
    );
}
