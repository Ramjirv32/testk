'use client'

import Image from 'next/image'
import Link from 'next/link'
import { useEffect, useState } from 'react'
import { useAuth } from '@/contexts/AuthContext'
import LoadingScreen from '@/components/LoadingScreen'

export default function AdminLoginPage() {
  const { login, user, canAccessAdmin, isLoading: authLoading } = useAuth()

  // Panel-eligible admins skip the login form; other roles stay put.
  useEffect(() => {
    if (authLoading || !user) return
    // Full navigation so a stale build can never leave the loader spinning.
    if (canAccessAdmin()) window.location.replace('/admin')
    else if (user.role !== 'admin') window.location.replace('/student')
  }, [authLoading, user, canAccessAdmin])
  const [showPassword, setShowPassword] = useState(false)
  const [isLoading, setIsLoading] = useState(false)
  const [error, setError] = useState('')
  const [formData, setFormData] = useState({
    email: '',
    password: '',
  })

  const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const { name, value } = e.target
    setFormData((prev) => ({
      ...prev,
      [name]: value,
    }))
    setError('') 
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setIsLoading(true)
    setError('')

    try {
      await login(formData.email, formData.password)

    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Login failed. Please try again.')
      setIsLoading(false)
    }
  }

  if (authLoading || (user && canAccessAdmin())) {
    return <LoadingScreen />;
  }

  return (
    <>
      {isLoading && (
        <div style={{ position: 'fixed', inset: 0, zIndex: 9999, backgroundColor: '#fff' }}>
          <LoadingScreen label="Logging in" />
        </div>
      )}

      <div
        className="min-h-screen relative overflow-hidden"
        style={{
          backgroundImage: 'url(/images/login-bg.jpg)',
          backgroundSize: 'cover',
          backgroundPosition: 'center',
          backgroundAttachment: 'fixed',
        }}
      >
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
                  <h2 className="text-center text-white mb-2" style={{ fontSize: '2.5rem', fontWeight: 'bold' }}>
                    Admin Login
                  </h2>
                  <p className="text-center text-white mb-5" style={{ fontSize: '0.9rem', opacity: 0.8 }}>
                    Access your admin dashboard
                  </p>

                  {error && (
                    <div className="alert alert-danger mb-4" role="alert">
                      {error}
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
                          fontSize: '1rem',
                        }}
                        required
                        disabled={isLoading}
                      />
                      <i
                        className="fa fa-envelope position-absolute"
                        style={{
                          right: '20px',
                          top: '50%',
                          transform: 'translateY(-50%)',
                          color: '#6c757d',
                        }}
                      ></i>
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
                          fontSize: '1rem',
                        }}
                        required
                        disabled={isLoading}
                      />
                      <i
                        className={`fa ${showPassword ? 'fa-eye-slash' : 'fa-lock'} position-absolute`}
                        style={{
                          right: '20px',
                          top: '50%',
                          transform: 'translateY(-50%)',
                          color: '#6c757d',
                          cursor: 'pointer',
                        }}
                        onClick={() => setShowPassword(!showPassword)}
                      ></i>
                    </div>

                    <div className="mb-4 text-center">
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
                        fontWeight: 'bold',
                      }}
                      disabled={isLoading}
                    >
                      {isLoading ? 'LOGGING IN...' : 'LOGIN TO ADMIN'}
                    </button>

                    {}
                    <div className="text-center">
                      <p className="text-white mb-2">Not an admin?</p>
                      <Link href="/" className="text-decoration-none" style={{ color: '#E084CD', fontWeight: 'bold' }}>
                        Back to Home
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
