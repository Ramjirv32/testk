'use client';

import { useEffect, useState } from 'react';
import Link from 'next/link';

const KEY = 'tru_cookie_consent';

export default function CookieConsent() {
    const [visible, setVisible] = useState(false);

    useEffect(() => {
        try {
            if (!window.localStorage.getItem(KEY)) {
                // Small delay so the banner does not compete with the hero paint.
                const t = setTimeout(() => setVisible(true), 800);
                return () => clearTimeout(t);
            }
        } catch {
            // storage unavailable — do not nag on every navigation
        }
    }, []);

    const choose = (value: 'all' | 'essential') => {
        try {
            window.localStorage.setItem(KEY, JSON.stringify({ value, at: new Date().toISOString() }));
        } catch { /* ignore */ }
        setVisible(false);
    };

    if (!visible) return null;

    return (
        <div
            role="dialog"
            aria-label="Cookie consent"
            style={{
                position: 'fixed', left: 16, right: 16, bottom: 16, zIndex: 3000,
                maxWidth: 720, margin: '0 auto',
                background: '#0f172a', color: '#e2e8f0',
                borderRadius: 14, padding: '18px 20px',
                boxShadow: '0 18px 40px rgba(15,23,42,.35)',
                display: 'flex', gap: 16, alignItems: 'center', flexWrap: 'wrap',
                fontSize: 13, lineHeight: 1.55,
            }}
        >
            <div style={{ flex: '1 1 320px' }}>
                We use essential cookies to keep you signed in, and optional analytics cookies to understand how the site is used.
                Read our{' '}
                <Link href="/privacy_policy" style={{ color: '#93c5fd', textDecoration: 'underline' }}>Privacy Policy</Link>.
            </div>
            <div style={{ display: 'flex', gap: 8 }}>
                <button
                    type="button"
                    onClick={() => choose('essential')}
                    style={{ background: 'transparent', color: '#e2e8f0', border: '1px solid #475569', borderRadius: 999, padding: '8px 16px', fontWeight: 600 }}
                >
                    Essential only
                </button>
                <button
                    type="button"
                    onClick={() => choose('all')}
                    style={{ background: '#fff', color: '#0f172a', border: '1px solid #fff', borderRadius: 999, padding: '8px 18px', fontWeight: 700 }}
                >
                    Accept all
                </button>
            </div>
        </div>
    );
}
