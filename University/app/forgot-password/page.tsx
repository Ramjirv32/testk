'use client';

import Image from 'next/image';
import Link from 'next/link';
import { FormEvent, useState } from 'react';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { formatCooldown, useCooldown } from '@/lib/useCooldown';
import { isValidEmail } from '@/lib/validateEmail';

type Outcome = 'idle' | 'link_sent' | 'no_account' | 'error';

export default function ForgotPasswordPage() {
  const [email, setEmail] = useState('');
  const [message, setMessage] = useState('');
  const [outcome, setOutcome] = useState<Outcome>('idle');
  const [submitting, setSubmitting] = useState(false);
  const linkCooldown = useCooldown('tru:forgot-link-cooldown');

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setMessage('');
    setOutcome('idle');
    // Validate before any request so a malformed address never reaches the
    // API (and never counts toward the rate limit).
    if (!isValidEmail(email)) {
      setOutcome('error');
      setMessage('Please enter a valid email address.');
      return;
    }
    setSubmitting(true);
    try {
      const response = await fetch(`${API_URL}/api/auth/forgot-password`, {
        credentials: 'include',
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email: email.trim() }),
      });
      const data = await response.json().catch(() => ({}));
      const serverMessage = typeof (data as Record<string, unknown>)?.error === 'string'
        ? ((data as Record<string, unknown>).error as string)
        : '';
      const code = typeof (data as Record<string, unknown>)?.code === 'string'
        ? ((data as Record<string, unknown>).code as string)
        : '';

      if (!response.ok) {
        if (code === 'account_not_found' || response.status === 404) {
          setOutcome('no_account');
          setMessage(serverMessage || 'No account exists for this email. Please create an account first.');
        } else {
          setOutcome('error');
          setMessage(serverMessage || safeApiErrorMessage(response.status));
          // A 429 means the mailbox already hit its limit — start the same wait.
          if (response.status === 429) linkCooldown.start(179);
        }
        return;
      }

      // Success here means the backend actually handed the email to the mail
      // server — the link really was sent. Block repeat clicks for ~3 minutes.
      linkCooldown.start(179);
      setOutcome('link_sent');
      setMessage(typeof (data as Record<string, unknown>)?.message === 'string'
        ? ((data as Record<string, unknown>).message as string)
        : 'Password reset instructions have been sent to your email address.');
    } catch (submitError) {
      setOutcome('error');
      setMessage(submitError instanceof Error && submitError.name !== 'TypeError'
        ? submitError.message
        : 'Could not reach the service. Please check your connection and try again.');
    } finally {
      setSubmitting(false);
    }
  };

  // Same full-screen illustration background, colours and controls as the
  // login / signup pages so the whole auth flow looks consistent.
  return (
    <div className="auth-page min-h-screen relative overflow-hidden" style={{ backgroundImage: 'url(/images/login-bg.jpg)', backgroundSize: 'cover', backgroundPosition: 'center', backgroundAttachment: 'fixed' }}>
      <Link href="/" className="absolute top-5 left-5 z-20 border-2 border-white rounded-full p-3 hover:bg-white/10 transition">
        <Image
          src="/images/back-to-home.png"
          alt="Back to Home"
          width={30}
          height={30}
          className="object-contain"
        />
      </Link>

      <Link href="/" className="absolute top-5 right-5 z-20">
        <Image
          src="/images/trulogo-bg-remove.png"
          alt="TRU Logo"
          width={150}
          height={60}
          className="object-contain"
        />
      </Link>

      <div className="container-fluid">
        <div className="row vh-100">
          <div className="col-lg-5 d-flex mx-auto col-sm-12">
            <div className="w-full max-w-md mx-auto d-flex align-items-center justify-content-center" style={{ minHeight: '100vh' }}>
              <div className="w-full px-4">
                <h2 className="text-center text-white mb-3" style={{ fontSize: '2.5rem', fontWeight: 'bold' }}>Forgot password</h2>
                <p className="text-center text-white mb-4" style={{ fontSize: '0.95rem' }}>
                  Enter your account email. If it matches an account, we&rsquo;ll send a one-time reset link.
                </p>

                {outcome === 'link_sent' && (
                  <div className="alert alert-success mb-4" role="status" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                    {message}
                  </div>
                )}
                {outcome === 'no_account' && (
                  <div className="alert alert-danger mb-4" role="alert" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                    {message}
                    <div className="mt-2">
                      <Link href="/signup" className="fw-bold text-decoration-underline">Create an account</Link>
                    </div>
                  </div>
                )}
                {outcome === 'error' && (
                  <div className="alert alert-danger mb-4" role="alert" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                    {message}
                  </div>
                )}

                <form onSubmit={submit} autoComplete="off">
                  <div className="mb-4 position-relative">
                    <input
                      className="form-control rounded-pill px-4 py-3"
                      style={{ backgroundColor: 'rgba(255, 255, 255, 0.9)', border: 'none', fontSize: '1rem' }}
                      type="email"
                      autoComplete="email"
                      placeholder="Your Email"
                      required
                      value={email}
                      onChange={(event) => {
                        setEmail(event.target.value);
                        setOutcome('idle');
                        setMessage('');
                      }}
                      disabled={submitting}
                    />
                    <i className="fa-solid fa-envelope position-absolute" style={{ right: '20px', top: '50%', transform: 'translateY(-50%)', color: '#6c757d' }}></i>
                  </div>

                  <button
                    type="submit"
                    className="btn btn-primary w-100 rounded-pill py-3 mb-4"
                    style={{
                      background: 'linear-gradient(to right, #9a3197, #E084CD)',
                      border: 'none',
                      fontSize: '1.1rem',
                      fontWeight: 'bold',
                      boxShadow: '0 4px 15px rgba(154, 49, 151, 0.35)',
                    }}
                    disabled={submitting || linkCooldown.active}
                  >
                    {submitting
                      ? <span className="btn-spinner" role="status" aria-label="Sending reset link" />
                      : linkCooldown.active
                        ? `RESEND IN ${formatCooldown(linkCooldown.remaining)}`
                        : 'SEND RESET LINK'}
                  </button>

                  <div className="text-center">
                    <p className="text-white mb-2">Remembered your password?</p>
                    <Link href="/login" className="text-decoration-none" style={{ color: '#E084CD', fontWeight: 'bold' }}>
                      Back to login
                    </Link>
                  </div>
                </form>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
