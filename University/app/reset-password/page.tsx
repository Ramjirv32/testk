'use client';

import Image from 'next/image';
import Link from 'next/link';
import { FormEvent, useEffect, useState } from 'react';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { formatCooldown, useCooldown } from '@/lib/useCooldown';
import { isValidEmail } from '@/lib/validateEmail';

export default function ResetPasswordPage() {
  // Capture the token once on mount. It must not be re-read from the URL on
  // later renders: we strip it from the address bar for safety, and a live
  // URL snapshot would then turn it into '' as soon as the user types.
  const [token, setToken] = useState('');
  const [linkChecked, setLinkChecked] = useState(false);
  const [linkInvalid, setLinkInvalid] = useState(false);
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [complete, setComplete] = useState(false);

  // Request-a-new-link form (shown when the token is missing, expired or used).
  const [requestEmail, setRequestEmail] = useState('');
  const [requestMessage, setRequestMessage] = useState('');
  const [requestError, setRequestError] = useState('');
  const [requesting, setRequesting] = useState(false);
  const linkCooldown = useCooldown('tru:new-reset-link-cooldown');

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const value = params.get('token') || '';
    setToken(value);
    setLinkChecked(true);
    if (value) {
      params.delete('token');
      const query = params.toString();
      window.history.replaceState({}, '', `${window.location.pathname}${query ? `?${query}` : ''}`);
    }
  }, []);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setMessage('');
    setError('');
    if (!token) {
      setError('This password link is missing or invalid. Request a new one.');
      setLinkInvalid(true);
      return;
    }
    if (password.length < 8) {
      setError('Use a password with at least 8 characters.');
      return;
    }
    if (!/[A-Z]/.test(password) || !/[a-z]/.test(password) || !/[0-9]/.test(password)) {
      setError('Password must include an uppercase letter, a lowercase letter, and a number.');
      return;
    }
    if (password !== confirmPassword) {
      setError('The passwords do not match.');
      return;
    }

    setSubmitting(true);
    try {
      const response = await fetch(`${API_URL}/api/auth/reset-password`, {
        credentials: 'include',
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token, newPassword: password }),
      });
      if (!response.ok) {
        const data = await response.json().catch(() => ({}));
        const serverMessage = typeof (data as Record<string, unknown>)?.error === 'string'
          ? ((data as Record<string, unknown>).error as string)
          : '';
        const code = typeof (data as Record<string, unknown>)?.code === 'string'
          ? ((data as Record<string, unknown>).code as string)
          : '';
        // A weak password is a form problem, not a link problem — surface the
        // real rule instead of blaming the token.
        if (code !== 'weak_password' && (response.status === 400 || response.status === 401)) {
          setLinkInvalid(true);
        }
        throw new Error(serverMessage || (code === '' && (response.status === 400 || response.status === 401)
          ? 'This password link is invalid or expired. Request a new one.'
          : safeApiErrorMessage(response.status)));
      }
      setMessage('Password updated. You can now sign in.');
      setComplete(true);
      setPassword('');
      setConfirmPassword('');
    } catch (submitError) {
      setError(submitError instanceof Error && submitError.name !== 'TypeError'
        ? submitError.message
        : 'Could not reach the service. Please check your connection and try again.');
    } finally {
      setSubmitting(false);
    }
  };

  const requestNewLink = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    // Only one notice at a time: clear the previous link error and any old result.
    setError('');
    setMessage('');
    setRequestMessage('');
    setRequestError('');
    const email = requestEmail.trim();
    if (!isValidEmail(email)) {
      setRequestError('Please enter a valid email address.');
      return;
    }
    setRequesting(true);
    try {
      const response = await fetch(`${API_URL}/api/auth/forgot-password`, {
        credentials: 'include',
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email }),
      });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) {
        const serverMessage = typeof (data as Record<string, unknown>)?.error === 'string'
          ? ((data as Record<string, unknown>).error as string)
          : '';
        setRequestError(serverMessage || safeApiErrorMessage(response.status));
        if (response.status === 429) linkCooldown.start(179);
        return;
      }
      // One link per ~3 minutes from this page as well.
      linkCooldown.start(179);
      setRequestMessage(typeof (data as Record<string, unknown>)?.message === 'string'
        ? ((data as Record<string, unknown>).message as string)
        : 'Password reset instructions have been sent to your email address.');
    } catch {
      setRequestError('Could not reach the service. Please check your connection and try again.');
    } finally {
      setRequesting(false);
    }
  };

  const buttonStyle = {
    background: 'linear-gradient(to right, #9a3197, #E084CD)',
    border: 'none',
    fontSize: '1.1rem',
    fontWeight: 'bold' as const,
    boxShadow: '0 4px 15px rgba(154, 49, 151, 0.35)',
  };

  const showPasswordForm = linkChecked && !!token && !linkInvalid && !complete;
  const showRequestForm = linkChecked && (linkInvalid || !token) && !complete;

  // Same full-screen illustration background and styling as login / signup /
  // forgot-password so the whole auth flow looks consistent.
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
                <h2 className="text-center text-white mb-3" style={{ fontSize: '2.5rem', fontWeight: 'bold' }}>
                  {!linkChecked ? 'Checking your link…' : linkInvalid ? 'Link expired' : token ? 'Set your password' : 'Password link required'}
                </h2>
                <p className="text-center text-white mb-4" style={{ fontSize: '0.95rem' }}>
                  {!linkChecked
                    ? 'Please wait while we check your reset link.'
                    : linkInvalid
                      ? 'This link has expired or was already used. Enter your email to get a new one.'
                      : token
                        ? 'Choose a new password to activate or recover your account.'
                        : 'Use the one-time link sent to your email. Links expire and can only be used once.'}
                </p>

                {showPasswordForm && (
                  <form onSubmit={submit} autoComplete="off">
                    <div className="mb-4 position-relative">
                      <input
                        className="form-control rounded-pill px-4 py-3"
                        style={{ backgroundColor: 'rgba(255, 255, 255, 0.95)', border: 'none', fontSize: '1rem', color: '#0f172a', paddingRight: '48px' }}
                        type={showPassword ? 'text' : 'password'}
                        autoComplete="new-password"
                        minLength={8}
                        required
                        placeholder="New password"
                        value={password}
                        onChange={(event) => { setPassword(event.target.value); setError(''); }}
                        disabled={submitting}
                      />
                      <i
                        className={`fa ${showPassword ? 'fa-eye' : 'fa-eye-slash'} password-toggle position-absolute`}
                        style={{ top: '50%', transform: 'translateY(-50%)', color: '#6c757d', cursor: 'pointer' }}
                        onClick={() => setShowPassword(!showPassword)}
                      ></i>
                    </div>

                    <div className="mb-4 position-relative">
                      <input
                        className="form-control rounded-pill px-4 py-3"
                        style={{ backgroundColor: 'rgba(255, 255, 255, 0.95)', border: 'none', fontSize: '1rem', color: '#0f172a', paddingRight: '48px' }}
                        type={showConfirmPassword ? 'text' : 'password'}
                        autoComplete="new-password"
                        minLength={8}
                        required
                        placeholder="Confirm new password"
                        value={confirmPassword}
                        onChange={(event) => { setConfirmPassword(event.target.value); setError(''); }}
                        disabled={submitting}
                      />
                      <i
                        className={`fa ${showConfirmPassword ? 'fa-eye' : 'fa-eye-slash'} password-toggle position-absolute`}
                        style={{ top: '50%', transform: 'translateY(-50%)', color: '#6c757d', cursor: 'pointer' }}
                        onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                      ></i>
                    </div>

                    {error && (
                      <div className="alert alert-danger mb-4" role="alert" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                        {error}
                      </div>
                    )}

                    <button
                      type="submit"
                      className="btn btn-primary w-100 rounded-pill py-3 mb-4"
                      style={buttonStyle}
                      disabled={submitting}
                    >
                      {submitting ? <span className="btn-spinner" role="status" aria-label="Saving password" /> : 'SAVE PASSWORD'}
                    </button>
                  </form>
                )}

                {showRequestForm && (
                  <form onSubmit={requestNewLink} autoComplete="off">
                    {error && (
                      <div className="alert alert-danger mb-4" role="alert" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                        {error}
                      </div>
                    )}
                    <div className="mb-4 position-relative">
                      <input
                        className="form-control rounded-pill px-4 py-3"
                        style={{ backgroundColor: 'rgba(255, 255, 255, 0.95)', border: 'none', fontSize: '1rem', color: '#0f172a', paddingRight: '48px' }}
                        type="email"
                        autoComplete="email"
                        required
                        placeholder="Your Email"
                        value={requestEmail}
                        onChange={(event) => { setRequestEmail(event.target.value); setRequestError(''); setRequestMessage(''); }}
                        disabled={requesting}
                      />
                      <i className="fa-solid fa-envelope position-absolute" style={{ right: '20px', top: '50%', transform: 'translateY(-50%)', color: '#6c757d' }}></i>
                    </div>
                    {requestError && (
                      <div className="alert alert-danger mb-4" role="alert" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                        {requestError}
                      </div>
                    )}
                    {requestMessage && (
                      <div role="status" className="alert alert-success mb-4" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                        {requestMessage}
                      </div>
                    )}
                    <button
                      type="submit"
                      className="btn btn-primary w-100 rounded-pill py-3 mb-4"
                      style={buttonStyle}
                      disabled={requesting || linkCooldown.active}
                    >
                      {requesting
                        ? <span className="btn-spinner" role="status" aria-label="Sending new link" />
                        : linkCooldown.active
                          ? `REQUEST AGAIN IN ${formatCooldown(linkCooldown.remaining)}`
                          : 'SEND NEW LINK'}
                    </button>
                  </form>
                )}

                {message && (
                  <div role="status" className="alert alert-success mb-4" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                    {message}
                  </div>
                )}
                {linkChecked && error && !token && !linkInvalid && (
                  <div role="alert" className="alert alert-danger mb-4" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                    {error}
                  </div>
                )}

                <div className="text-center mt-4">
                  <Link href="/forgot-password" className="text-decoration-none" style={{ color: '#E084CD', fontWeight: 'bold' }}>
                    Request another link
                  </Link>
                  <span className="text-white mx-2">|</span>
                  <Link href="/login" className="text-decoration-none" style={{ color: '#E084CD', fontWeight: 'bold' }}>
                    Sign in
                  </Link>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
