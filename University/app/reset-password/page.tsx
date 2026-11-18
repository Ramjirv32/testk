'use client';

import Link from 'next/link';
import { FormEvent, useEffect, useState, useSyncExternalStore } from 'react';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

export default function ResetPasswordPage() {
  const token = useSyncExternalStore(
    (onStoreChange) => {
      window.addEventListener('popstate', onStoreChange);
      return () => window.removeEventListener('popstate', onStoreChange);
    },
    () => new URLSearchParams(window.location.search).get('token') || '',
    () => '',
  );
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [complete, setComplete] = useState(false);

  useEffect(() => {
    if (!token) return;
    const params = new URLSearchParams(window.location.search);
    params.delete('token');
    const query = params.toString();
    window.history.replaceState({}, '', `${window.location.pathname}${query ? `?${query}` : ''}`);
  }, [token]);

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setMessage('');
    setError('');
    if (!token) {
      setError('This password link is missing or invalid. Request a new one.');
      return;
    }
    if (password.length < 8) {
      setError('Use a password with at least 8 characters.');
      return;
    }
    if (password !== confirmPassword) {
      setError('The passwords do not match.');
      return;
    }

    setSubmitting(true);
    try {
      const response = await fetch(`${API_URL}/api/auth/reset-password`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token, newPassword: password }),
      });
      if (!response.ok) {
        throw new Error(response.status === 400 || response.status === 401
          ? 'This password link is invalid or expired. Request a new one.'
          : safeApiErrorMessage(response.status));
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

  return (
    <main className="flex min-h-screen items-center justify-center bg-slate-100 px-4 py-12">
      <section className="w-full max-w-md rounded-2xl bg-white p-8 shadow-xl">
        <h1 className="text-2xl font-bold text-slate-900">{token ? 'Set your password' : 'Password link required'}</h1>
        <p className="mt-2 text-sm text-slate-600">{token ? 'Choose a new password to activate or recover your account.' : 'Use the one-time link sent to your email. Links expire and can only be used once.'}</p>
        {token && !complete && (
          <form onSubmit={submit} className="mt-6 space-y-4">
            <label className="block text-sm font-medium text-slate-700">
              New password
              <input className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5" type="password" autoComplete="new-password" minLength={8} required value={password} onChange={(event) => setPassword(event.target.value)} />
            </label>
            <label className="block text-sm font-medium text-slate-700">
              Confirm new password
              <input className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2.5" type="password" autoComplete="new-password" minLength={8} required value={confirmPassword} onChange={(event) => setConfirmPassword(event.target.value)} />
            </label>
            {error && <p role="alert" className="rounded-lg bg-red-50 p-3 text-sm text-red-700">{error}</p>}
            <button className="w-full rounded-lg bg-indigo-900 px-4 py-3 font-semibold text-white disabled:opacity-60" disabled={submitting}>
              {submitting ? 'Saving…' : 'Save password'}
            </button>
          </form>
        )}
        {message && <p role="status" className="mt-5 rounded-lg bg-emerald-50 p-3 text-sm text-emerald-800">{message}</p>}
        {error && (!token || complete) && <p role="alert" className="mt-5 rounded-lg bg-red-50 p-3 text-sm text-red-700">{error}</p>}
        <div className="mt-5 flex gap-4 text-sm font-medium">
          <Link href="/forgot-password" className="text-indigo-800 hover:underline">Request another link</Link>
          <Link href="/login" className="text-indigo-800 hover:underline">Sign in</Link>
        </div>
      </section>
    </main>
  );
}
