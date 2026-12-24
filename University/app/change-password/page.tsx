'use client';

import { useState } from 'react';
import { API_URL } from '@/lib/config';

export default function ChangePasswordPage() {
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (newPassword.length < 8) {
      setError('The new password must be at least 8 characters.');
      return;
    }
    if (newPassword !== confirmPassword) {
      setError('The two new passwords do not match.');
      return;
    }
    setBusy(true);
    try {
      const res = await fetch(`${API_URL}/api/auth/change-password`, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
      });
      const body = await res.json().catch(() => null);
      if (!res.ok) {
        setError(body?.error || 'Could not change your password. Please try again.');
        return;
      }
      window.location.assign('/');
    } catch {
      setError('Could not reach the service. Please check your connection.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <main className="container" style={{ maxWidth: 480, padding: '64px 16px' }}>
      <h1 className="h4 fw-bold mb-1">Change your password</h1>
      <p className="text-muted mb-4">Your administrator issued a temporary password. Set your own to continue.</p>
      <form onSubmit={submit}>
        <div className="mb-3">
          <label className="form-label" htmlFor="current-password">Current password</label>
          <input id="current-password" type="password" className="form-control" required
            value={currentPassword} onChange={(e) => setCurrentPassword(e.target.value)} />
        </div>
        <div className="mb-3">
          <label className="form-label" htmlFor="new-password">New password</label>
          <input id="new-password" type="password" className="form-control" required minLength={8}
            value={newPassword} onChange={(e) => setNewPassword(e.target.value)} />
        </div>
        <div className="mb-3">
          <label className="form-label" htmlFor="confirm-password">Confirm new password</label>
          <input id="confirm-password" type="password" className="form-control" required minLength={8}
            value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)} />
        </div>
        {error && <div role="alert" aria-live="polite" className="alert alert-danger">{error}</div>}
        <button type="submit" className="btn btn-primary w-100" disabled={busy}>
          {busy ? 'Updating…' : 'Update password'}
        </button>
      </form>
    </main>
  );
}
