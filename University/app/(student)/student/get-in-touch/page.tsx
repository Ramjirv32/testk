'use client';

import React, { useEffect, useState } from 'react';
import { API_URL } from '@/lib/config';

/**
 * Get In Touch — the old Blade page was a bare 4-field form. This keeps the
 * same fields and endpoint, but adds the contact details shown elsewhere on
 * the site plus a short FAQ so the page does not look like a dummy.
 */

const CONTACT_CARDS = [
    { icon: 'fa-solid fa-location-dot', title: 'Visit us', value: 'No.12, 1st Floor, Chennai, Tamil Nadu.' },
    { icon: 'fa-solid fa-envelope', title: 'Email', value: 'info@tru.360degweb.com' },
    { icon: 'fa-solid fa-phone', title: 'Call us', value: '+91 1234567890' },
    { icon: 'fa-solid fa-clock', title: 'Office hours', value: 'Monday–Friday, 9:00 AM – 6:00 PM' },
];

const FAQS = [
    {
        q: 'How soon will I get a reply?',
        a: 'Our counselling team replies within one working day. Urgent admission deadlines are prioritised.',
    },
    {
        q: 'Can I ask about a specific university?',
        a: 'Yes. Mention the university, course and intake in your message and we will send the fee, entry requirements and deadlines.',
    },
    {
        q: 'Do I need to pay to talk to a counsellor?',
        a: 'No. The first counselling conversation and university shortlist guidance are free.',
    },
];

export default function GetInTouchPage() {
    const [status, setStatus] = useState<'idle' | 'sending' | 'sent' | 'error'>('idle');
    const [name, setName] = useState('');
    const [email, setEmail] = useState('');
    const [openFaq, setOpenFaq] = useState<number | null>(0);

    useEffect(() => {
        let cancelled = false;
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/profile`, { credentials: 'include' });
                if (!res.ok) return;
                const data = await res.json();
                const profile = data?.profile;
                if (!cancelled && profile) {
                    setName((current) => current || profile.name || '');
                    setEmail((current) => current || profile.email || '');
                }
            } catch {
                /* fields stay editable */
            }
        })();
        return () => { cancelled = true; };
    }, []);

    const handleSubmit = async (e: React.FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        const form = new FormData(e.currentTarget);
        setStatus('sending');
        try {
            const res = await fetch(`${API_URL}/api/enquiry`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(Object.fromEntries(form.entries())),
            });
            setStatus(res.ok ? 'sent' : 'error');
            if (res.ok) (e.target as HTMLFormElement).reset();
        } catch {
            setStatus('error');
        }
    };

    return (
        <div className="analytics-report">
            <div className="rounded-4 p-4 p-md-5 mb-4" style={{ background: '#fff', color: '#070642', border: '1px solid #e5e0d5', borderLeft: '6px solid #9a3197', boxShadow: '0 4px 12px rgba(7,6,66,0.08)' }}>
                <h2 className="mb-2" style={{ fontWeight: 700, color: '#070642' }}>Get in Touch</h2>
                <p className="mb-0" style={{ maxWidth: 680, color: '#5f6470' }}>
                    Questions about universities, courses, fees or your shortlist? Send us a message and a TRU
                    counsellor will get back to you.
                </p>
            </div>

            <div className="row g-3 mb-4">
                {CONTACT_CARDS.map((card) => (
                    <div className="col-sm-6 col-xl-3" key={card.title}>
                        <div className="card h-100" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                            <div className="card-body d-flex gap-3 align-items-start">
                                <div className="rounded-circle d-flex align-items-center justify-content-center" style={{ width: 44, height: 44, backgroundColor: '#f3eef9', color: '#9a3197', flexShrink: 0 }}>
                                    <i className={card.icon} />
                                </div>
                                <div>
                                    <div className="text-muted" style={{ fontSize: 12, textTransform: 'uppercase', letterSpacing: 0.4 }}>{card.title}</div>
                                    <div style={{ fontSize: 14, fontWeight: 600 }}>{card.value}</div>
                                </div>
                            </div>
                        </div>
                    </div>
                ))}
            </div>

            <div className="row g-4">
                <div className="col-lg-7">
                    <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                        <div className="card-header" style={{ backgroundColor: '#f9f6f1' }}>
                            <h5 className="mb-0" style={{ color: '#070642' }}>Send a message</h5>
                        </div>
                        <div className="card-body">
                            <form onSubmit={handleSubmit}>
                                <div className="row g-3">
                                    <div className="col-md-6">
                                        <label htmlFor="name" className="form-label">Full Name</label>
                                        <input type="text" className="form-control" id="name" name="name" value={name}
                                            onChange={(e) => setName(e.target.value)} required />
                                    </div>
                                    <div className="col-md-6">
                                        <label htmlFor="email" className="form-label">Email Address</label>
                                        <input type="email" className="form-control" id="email" name="email" value={email}
                                            onChange={(e) => setEmail(e.target.value)} required />
                                    </div>
                                    <div className="col-md-6">
                                        <label htmlFor="phone_number" className="form-label">Phone (optional)</label>
                                        <input type="tel" className="form-control" id="phone_number" name="phone_number" placeholder="10-digit number" />
                                    </div>
                                    <div className="col-md-6">
                                        <label htmlFor="subject" className="form-label">Subject</label>
                                        <input type="text" className="form-control" id="subject" name="subject" placeholder="e.g. MBA in Australia" required />
                                    </div>
                                    <div className="col-12">
                                        <label htmlFor="message" className="form-label">Message</label>
                                        <textarea className="form-control" id="message" name="message" rows={5}
                                            placeholder="Tell us the course, country or intake you are interested in…" required />
                                    </div>
                                </div>
                                <div className="mt-4">
                                    <button type="submit" className="btn btn-primary btn-lg px-4" disabled={status === 'sending'}>
                                        {status === 'sending' ? (<><span className="spinner-border spinner-border-sm me-2" aria-hidden="true" />Sending…</>) : 'Send Message'}
                                    </button>
                                </div>
                                {status === 'sent' && (
                                    <div className="alert alert-success mt-3 mb-0">Thanks — your message has been sent.</div>
                                )}
                                {status === 'error' && (
                                    <div className="alert alert-warning mt-3 mb-0">Could not send your message. Please try again.</div>
                                )}
                            </form>
                        </div>
                    </div>
                </div>

                <div className="col-lg-5">
                    <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                        <div className="card-header" style={{ backgroundColor: '#f9f6f1' }}>
                            <h5 className="mb-0" style={{ color: '#070642' }}>Frequently asked</h5>
                        </div>
                        <div className="card-body p-0">
                            {FAQS.map((faq, index) => (
                                <div key={faq.q} style={{ borderBottom: index === FAQS.length - 1 ? 'none' : '1px solid #eee6da' }}>
                                    <button
                                        type="button"
                                        className="btn w-100 text-start d-flex justify-content-between align-items-center"
                                        style={{ padding: '14px 16px', fontWeight: 600, color: '#1f2430' }}
                                        onClick={() => setOpenFaq(openFaq === index ? null : index)}
                                        aria-expanded={openFaq === index}
                                    >
                                        <span>{faq.q}</span>
                                        <i className={`fa-solid fa-chevron-${openFaq === index ? 'up' : 'down'}`} style={{ fontSize: 11 }} />
                                    </button>
                                    {openFaq === index && (
                                        <div className="text-muted" style={{ padding: '0 16px 14px', fontSize: 14 }}>{faq.a}</div>
                                    )}
                                </div>
                            ))}
                        </div>
                    </div>
                </div>
            </div>
        </div>
    );
}
