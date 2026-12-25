'use client';

import Image from 'next/image'
import Link from 'next/link'
import { useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import { isValidEmail } from '@/lib/validateEmail';
import LoadingScreen from '@/components/LoadingScreen';
import { API_URL } from '@/lib/config';

export default function LoginPage() {
  const { login, user, isLoading: authLoading } = useAuth();

  // Already-authenticated users must not see the login form (avoids identity switch via re-login).
  useEffect(() => {
    if (authLoading || !user) return;
    // Full navigation: client-side routing after a deploy can hang on chunks
    // from the previous build, leaving the full-page loader on screen.
    window.location.replace(user.role === 'admin' ? '/admin' : '/student');
  }, [authLoading, user]);
  const [showPassword, setShowPassword] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState('');
  const [errorKind, setErrorKind] = useState<'none' | 'no_account' | 'wrong_password' | 'unverified'>('none');
  const [resendState, setResendState] = useState<'' | 'sending' | 'sent'>('');
  const [formData, setFormData] = useState({
    email: '',
    password: '',
  });

  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const { name, value } = e.target;
    setFormData((prev) => ({
      ...prev,
      [name]: value,
    }));
    setError('');
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setErrorKind('none');

    const email = formData.email.trim();
    if (!isValidEmail(email)) {
      setError('Please enter a valid email address.');
      return;
    }
    if (!formData.password) {
      setError('Please enter your password.');
      return;
    }

    setIsLoading(true);
    try {
      await login(email, formData.password);

      setIsLoading(false);
    } catch (err: any) {
      const message = err.message || 'Login failed. Please try again.';
      setError(message);
      // Prefer the machine-readable server code; fall back to message text for
      // legacy responses that do not carry one.
      const code: string = err?.code || '';
      if (code === 'account_not_found' || /no account|create an account/i.test(message)) {
        setErrorKind('no_account');
      } else if (code === 'incorrect_password' || /incorrect password|invalid email or password/i.test(message)) {
        setErrorKind('wrong_password');
      } else if (code === 'email_not_verified' || /verify your email/i.test(message)) {
        setErrorKind('unverified');
      }
      setIsLoading(false);
    }
  };

  // While the session cookie is being validated, or once we know the user is
  // already signed in, render a blocking loader instead of the form so a
  // logged-in user never sees the login screen.
  if (authLoading || user) {
    return <LoadingScreen />;
  }

  return (
    <>
      {isLoading && (
        <div style={{ position: 'fixed', inset: 0, zIndex: 9999, backgroundColor: '#fff' }}>
          <LoadingScreen label="Logging in" />
        </div>
      )}

      <div className="auth-page min-h-screen relative overflow-hidden" style={{ backgroundImage: 'url(/images/login-bg.jpg)', backgroundSize: 'cover', backgroundPosition: 'center', backgroundAttachment: 'fixed' }}>
        {}
        <Link href="/" className="absolute top-5 left-5 z-20 border-2 border-white rounded-full p-3 hover:bg-white/10 transition">
          <Image
            src="/images/back-to-home.png"
            alt="Back to Home"
            width={30}
            height={30}
            className="object-contain"
          />
        </Link>

        {}
        <Link href="/" className="absolute top-5 right-5 z-20">
          <Image
            src="/images/trulogo-bg-remove.png"
            alt="TRU Logo"
            width={150}
            height={60}
            className="object-contain"
          />
        </Link>

        {}
        <div className="container-fluid">
          <div className="row vh-100">
            <div className="col-lg-5 d-flex mx-auto col-sm-12">
              <div className="w-full max-w-md mx-auto d-flex align-items-center justify-content-center" style={{ minHeight: '100vh' }}>
                <div className="w-full px-4">
                  <h2 className="text-center text-white mb-5" style={{ fontSize: '2.5rem', fontWeight: 'bold' }}>Login</h2>

                  {error && (
                    <div className="alert alert-danger mb-4" role="alert">
                      {error}
                      {errorKind === 'no_account' && (
                        <div className="mt-2">
                          <Link href="/signup" className="fw-bold text-decoration-underline">Create an account</Link>
                        </div>
                      )}
                      {errorKind === 'wrong_password' && (
                        <div className="mt-2">
                          <Link href="/forgot-password" className="fw-bold text-decoration-underline">Forgot your password?</Link>
                        </div>
                      )}
                      {errorKind === 'unverified' && (
                        <div className="mt-2">
                          {resendState === 'sent' ? (
                            <span className="fw-semibold">Verification email sent — check your inbox.</span>
                          ) : (
                            <button
                              type="button"
                              className="btn btn-sm btn-light fw-bold"
                              disabled={resendState === 'sending'}
                              onClick={async () => {
                                setResendState('sending');
                                try {
                                  await fetch(`${API_URL}/api/auth/resend-verification`, {
                                    method: 'POST',
                                    headers: { 'Content-Type': 'application/json' },
                                    body: JSON.stringify({ email: formData.email }),
                                  });
                                } catch { /* the message below is deliberately neutral */ }
                                setResendState('sent');
                              }}
                            >
                              {resendState === 'sending' ? 'Sending…' : 'Resend verification link'}
                            </button>
                          )}
                        </div>
                      )}
                    </div>
                  )}

                  <form onSubmit={handleSubmit}>
                    {}
                    <div className="mb-4 position-relative">
                      <input
                        type="email"
                        name="email"
                        placeholder="Your Email"
                        value={formData.email}
                        onChange={handleChange}
                        className="form-control rounded-pill px-4 py-3"
                        style={{
                          backgroundColor: 'rgba(255, 255, 255, 0.9)',
                          border: 'none',
                          fontSize: '1rem'
                        }}
                        required
                        disabled={isLoading}
                      />
                      <i className="fa-solid fa-envelope position-absolute" style={{ right: '20px', top: '50%', transform: 'translateY(-50%)', color: '#6c757d' }}></i>
                    </div>

                    {}
                    <div className="mb-4 position-relative">
                      <input
                        type={showPassword ? 'text' : 'password'}
                        name="password"
                        placeholder="Your password"
                        value={formData.password}
                        onChange={handleChange}
                        className="form-control rounded-pill px-4 py-3"
                        style={{
                          backgroundColor: 'rgba(255, 255, 255, 0.9)',
                          border: 'none',
                          fontSize: '1rem'
                        }}
                        required
                        disabled={isLoading}
                      />
                      <i
                        className={`fa ${showPassword ? 'fa-eye' : 'fa-eye-slash'} password-toggle position-absolute`}
                        style={{ top: '50%', transform: 'translateY(-50%)', color: '#6c757d', cursor: 'pointer' }}
                        onClick={() => setShowPassword(!showPassword)}
                      ></i>
                    </div>

                    {}
                    <div className="text-center mb-4">
                      <Link href="/forgot-password" className="text-white text-decoration-none" style={{ fontSize: '0.9rem' }}>
                        Forgot password?
                      </Link>
                    </div>

                    {}
                    <button
                      type="submit"
                      className="btn btn-primary w-100 rounded-pill py-3 mb-4"
                      style={{
                        background: 'linear-gradient(to right, #9a3197, #E084CD)',
                        border: 'none',
                        fontSize: '1.1rem',
                        fontWeight: 'bold'
                      }}
                      disabled={isLoading}
                    >
                      {isLoading ? <span className="btn-spinner" role="status" aria-label="Logging in" /> : 'LOGIN'}
                    </button>

                    {}
                    <div className="text-center">
                      <p className="text-white mb-2">Don't Have an Account Yet?</p>
                      <Link href="/signup" className="text-decoration-none" style={{ color: '#E084CD', fontWeight: 'bold' }}>
                        Create an Account
                      </Link>
                    </div>
                  </form>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </>
  )
}
