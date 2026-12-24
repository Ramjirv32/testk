'use client';

import { useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { API_URL } from '@/lib/config';

export default function EnquiryClient() {
    const params = useSearchParams();
    const university = params.get('university') || '';
    const [form, setForm] = useState({
        name: '',
        email: '',
        phone: '',
        subject: university ? `Enquiry about ${university}` : '',
        message: university ? `I would like to know more about ${university}.` : '',
    });
    const [state, setState] = useState<'idle' | 'sending' | 'sent'>('idle');
    const [error, setError] = useState('');

    const submit = async (e: React.FormEvent) => {
        e.preventDefault();
        setState('sending');
        setError('');
        try {
            const res = await fetch(`${API_URL}/api/public/contact`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    name: form.name,
                    email: form.email,
                    phone_number: form.phone,
                    subject: form.subject || 'Website enquiry',
                    message: form.message,
                    enquire_about: form.subject || 'General enquiry',
                    university_id: university,
                }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || 'Could not send your message.'); setState('idle'); return; }
            setState('sent');
        } catch {
            setError('Could not reach the server. Please check your connection.');
            setState('idle');
        }
    };

    return (
        <section className="container" style={{ padding: '48px 12px 72px' }}>
            <div className="row g-4">
                <div className="col-lg-7">
                    <div className="card border-0 shadow-sm" style={{ borderRadius: 14 }}>
                        <div className="card-body p-4 p-md-5">
                            {state === 'sent' ? (
                                <div className="text-center py-4" role="status" aria-live="polite">
                                    <div style={{ fontSize: 44 }}>✅</div>
                                    <h4 className="fw-bold mt-2">Message sent</h4>
                                    <p className="text-muted">Our team will reply to {form.email} within one working day.</p>
                                </div>
                            ) : (
                                <form onSubmit={submit}>
                                    <h5 className="fw-bold mb-3">Send us a message</h5>
                                    <div className="row g-3">
                                        <div className="col-md-6">
                                            <label className="form-label" htmlFor="enquiry-name">Full name *</label>
                                            <input id="enquiry-name" className="form-control" required value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
                                        </div>
                                        <div className="col-md-6">
                                            <label className="form-label" htmlFor="enquiry-email">Email *</label>
                                            <input id="enquiry-email" type="email" className="form-control" required value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
                                        </div>
                                        <div className="col-md-6">
                                            <label className="form-label" htmlFor="enquiry-phone">Phone</label>
                                            <input id="enquiry-phone" className="form-control" value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} />
                                        </div>
                                        <div className="col-md-6">
                                            <label className="form-label" htmlFor="enquiry-subject">Subject</label>
                                            <input id="enquiry-subject" className="form-control" value={form.subject} onChange={(e) => setForm({ ...form, subject: e.target.value })} />
                                        </div>
                                        <div className="col-12">
                                            <label className="form-label" htmlFor="enquiry-message">How can we help? *</label>
                                            <textarea id="enquiry-message" className="form-control" rows={5} required value={form.message} onChange={(e) => setForm({ ...form, message: e.target.value })} />
                                        </div>
                                    </div>
                                    {error && <div role="alert" aria-live="polite" className="alert alert-danger mt-3 mb-0">{error}</div>}
                                    <button type="submit" className="btn btn-primary mt-4 px-4" disabled={state === 'sending'}>
                                        {state === 'sending' ? 'Sending…' : 'Send enquiry'}
                                    </button>
                                </form>
                            )}
                        </div>
                    </div>
                </div>
                <div className="col-lg-5">
                    <div className="card border-0 shadow-sm mb-3" style={{ borderRadius: 14 }}>
                        <div className="card-body p-4">
                            <h6 className="fw-bold">Reach us directly</h6>
                            <p className="text-muted mb-1" style={{ fontSize: 14 }}>Email: <a href="mailto:info@toprankinguniversity.com">info@toprankinguniversity.com</a></p>
                            <p className="text-muted mb-0" style={{ fontSize: 14 }}>We reply Monday–Saturday, 9:00–18:00 IST.</p>
                        </div>
                    </div>
                    <div className="card border-0 shadow-sm" style={{ borderRadius: 14, background: '#070642', color: '#fff' }}>
                        <div className="card-body p-4">
                            <h6 className="fw-bold">Before you write</h6>
                            <ul style={{ fontSize: 14, lineHeight: 1.8, opacity: 0.9, paddingLeft: 18, margin: 0 }}>
                                <li>Mention the country, course and intake you are targeting.</li>
                                <li>Tell us your budget range so we suggest realistic options.</li>
                                <li>Add your latest qualification and English test score, if any.</li>
                            </ul>
                        </div>
                    </div>
                </div>
            </div>
        </section>
    );
}
