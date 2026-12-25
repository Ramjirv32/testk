'use client';

import Image from 'next/image';
import Link from 'next/link';
import { useEffect, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import { COUNTRIES, CountryData } from '@/lib/countries';
import { getReturnToFromLocation, stashReturnTo } from '@/lib/crossApp';
import { isValidEmail } from '@/lib/validateEmail';
import LoadingScreen from '@/components/LoadingScreen';

export default function SignupPage() {
  const router = useRouter();
  const { signup, user, isLoading: authLoading } = useAuth();

  // TRU Achievable drops users here with ?returnTo=<its signin URL>. Remember
  // it so the account flow can hand the browser back once login completes.
  useEffect(() => {
    const returnTo = getReturnToFromLocation();
    if (returnTo) stashReturnTo(returnTo);
  }, []);

  // Already-authenticated users should not reach the signup form.
  useEffect(() => {
    if (authLoading || !user) return;
    router.replace(user.role === 'admin' ? '/admin' : '/student');
  }, [authLoading, user, router]);
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState('');
  const [accountExists, setAccountExists] = useState(false);
  const [success, setSuccess] = useState('');
  const [agreed, setAgreed] = useState(false);

  const [selectedCountry, setSelectedCountry] = useState<string>('India');
  const [selectedDialCode, setSelectedDialCode] = useState<CountryData>(
    COUNTRIES.find((c) => c.name === 'India') || COUNTRIES[0]
  );
  const [phoneNumber, setPhoneNumber] = useState('');

  const [formData, setFormData] = useState({
    name: '',
    email: '',
    password: '',
    confirmPassword: '',
    dateOfBirth: '',
    ieltsAccess: true,
    greAccess: true,
    toeflAccess: true,
  });

  // Redirect once signup succeeds; cleanup cancels the timer if the user navigates away.
  useEffect(() => {
    if (!success) return;
    const timer = setTimeout(() => {
      const returnTo = getReturnToFromLocation();
      router.replace(returnTo ? `/login?returnTo=${encodeURIComponent(returnTo)}` : '/login');
    }, 4500);
    return () => clearTimeout(timer);
  }, [success, router]);

  const handleChange = (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => {
    const { name, value } = e.target;
    setFormData((prev) => ({
      ...prev,
      [name]: value,
    }));
    setError('');
  };

  const handleCountryChange = (e: React.ChangeEvent<HTMLSelectElement>) => {
    const countryName = e.target.value;
    setSelectedCountry(countryName);
    const found = COUNTRIES.find((c) => c.name === countryName);
    if (found) {
      setSelectedDialCode(found);
    }
    setError('');
  };

  const handleDialChange = (e: React.ChangeEvent<HTMLSelectElement>) => {
    const dialVal = e.target.value;
    const found = COUNTRIES.find((c) => c.dial === dialVal);
    if (found) {
      setSelectedDialCode(found);
    }
    setError('');
  };

  const handleCheckboxChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const { name, checked } = e.target;
    setFormData((prev) => ({
      ...prev,
      [name]: checked,
    }));
    setError('');
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!agreed) {
      setError('Please accept the Terms & Conditions and Privacy Policy to continue.');
      return;
    }
    setIsLoading(true);
    setError('');
    setSuccess('');
    setAccountExists(false);

    // 1. Name validation: 3-100 characters
    const trimmedName = formData.name.trim();
    if (!trimmedName || trimmedName.length < 3) {
      setError('Full Name must be at least 3 characters long');
      setIsLoading(false);
      return;
    }
    if (trimmedName.length > 100) {
      setError('Full Name must be 100 characters or fewer');
      setIsLoading(false);
      return;
    }

    // 2. Email validation
    const trimmedEmail = formData.email.trim();
    if (!isValidEmail(trimmedEmail)) {
      setError('Please enter a valid email address (e.g., student@example.com)');
      setIsLoading(false);
      return;
    }

    // 3. Date of birth
    if (!formData.dateOfBirth) {
      setError('Date of birth is required');
      setIsLoading(false);
      return;
    }
    const dob = new Date(`${formData.dateOfBirth}T00:00:00`);
    const today = new Date();
    today.setHours(0, 0, 0, 0);
    if (Number.isNaN(dob.getTime())) {
      setError('Please enter a valid date of birth');
      setIsLoading(false);
      return;
    }
    if (dob > today) {
      setError('Date of birth cannot be in the future');
      setIsLoading(false);
      return;
    }
    let age = today.getFullYear() - dob.getFullYear();
    if (today.getMonth() < dob.getMonth() || (today.getMonth() === dob.getMonth() && today.getDate() < dob.getDate())) {
      age--;
    }
    if (age < 5) {
      setError('You must be at least 5 years old to create an account');
      setIsLoading(false);
      return;
    }

    // 4. Country
    if (!selectedCountry) {
      setError('Please select your country');
      setIsLoading(false);
      return;
    }

    // 5. Phone validation: numeric digits, 6-15 digits
    const cleanedPhone = phoneNumber.replace(/[\s-]/g, '');
    if (!cleanedPhone || cleanedPhone.length < 6 || cleanedPhone.length > 15 || !/^\d+$/.test(cleanedPhone)) {
      setError('Please enter a valid phone number (6 to 15 digits)');
      setIsLoading(false);
      return;
    }

    const fullPhoneNumber = `${selectedDialCode.dial} ${cleanedPhone}`;

    // 6. Test selection
    if (!formData.ieltsAccess && !formData.greAccess && !formData.toeflAccess) {
      setError('Please select at least one test (IELTS, GRE or TOEFL)');
      setIsLoading(false);
      return;
    }

    // 7. Password validation: uppercase, lowercase, digit, min 8 characters
    if (formData.password.length < 8) {
      setError('Password must be at least 8 characters long');
      setIsLoading(false);
      return;
    }

    if (!/[A-Z]/.test(formData.password)) {
      setError('Password must contain at least one uppercase letter (A-Z)');
      setIsLoading(false);
      return;
    }

    if (!/[a-z]/.test(formData.password)) {
      setError('Password must contain at least one lowercase letter (a-z)');
      setIsLoading(false);
      return;
    }

    if (!/[0-9]/.test(formData.password)) {
      setError('Password must contain at least one number (0-9)');
      setIsLoading(false);
      return;
    }

    // 8. Confirm password match
    if (formData.password !== formData.confirmPassword) {
      setError('Passwords do not match');
      setIsLoading(false);
      return;
    }

    try {
      await signup(
        trimmedName,
        trimmedEmail,
        formData.password,
        formData.dateOfBirth,
        selectedCountry,
        fullPhoneNumber,
        formData.greAccess,
        formData.ieltsAccess,
        formData.toeflAccess
      );
      setIsLoading(false);
      setSuccess('Account created. Please check your email (and spam folder) to verify your address, then log in.');
    } catch (err: any) {
      const message = err.message || 'Signup failed. Please try again.';
      setError(message);
      setAccountExists(/already exists|already registered|log in instead/i.test(message));
      setIsLoading(false);
    }
  };

  return (
    <>
      {isLoading && (
        <div style={{ position: 'fixed', inset: 0, zIndex: 9999, backgroundColor: '#fff' }}>
          <LoadingScreen label="Creating account" />
        </div>
      )}

      <style dangerouslySetInnerHTML={{
        __html: `
        @keyframes spin {
          0% { transform: rotate(0deg); }
          100% { transform: rotate(360deg); }
        }
        .spinner-ring {
          animation: spin 1s linear infinite;
        }
        .custom-select-clean {
          appearance: none;
          -webkit-appearance: none;
          -moz-appearance: none;
          background-color: transparent;
          border: none;
          outline: none;
          cursor: pointer;
          color: #1e293b;
        }
        .custom-select-clean:focus {
          outline: none;
          box-shadow: none;
        }
        .form-control {
          background-image: none !important;
          padding-right: 48px !important;
        }
        .form-control:focus {
          box-shadow: 0 0 0 3px rgba(154, 49, 151, 0.25) !important;
          border-color: #9a3197 !important;
          background-image: none !important;
        }
      `}} />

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
              <div className="w-full max-w-md mx-auto d-flex align-items-center justify-content-center" style={{ minHeight: '100vh', paddingTop: '40px', paddingBottom: '40px' }}>
                <div className="w-full px-4">
                  <h2 className="text-center text-white mb-4" style={{ fontSize: '2.5rem', fontWeight: 'bold' }}>Sign Up</h2>

                  {error && (
                    <div className="alert alert-danger mb-4" role="alert" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                      {error}
                      {accountExists && (
                        <div className="mt-2">
                          <Link href="/login" style={{ fontWeight: 700, textDecoration: 'underline', color: 'inherit' }}>Go to login</Link>
                        </div>
                      )}
                    </div>
                  )}

                  {success && (
                    <div className="alert alert-success mb-4" role="alert" style={{ borderRadius: '12px', fontSize: '0.9rem', fontWeight: 500 }}>
                      {success}
                    </div>
                  )}

                  <form onSubmit={handleSubmit} autoComplete="off">
                    {/* Full Name */}
                    <div className="mb-3 position-relative">
                      <input
                        type="text"
                        name="name"
                        placeholder="Your Full Name (min. 3 characters)"
                        value={formData.name}
                        onChange={handleChange}
                        className="form-control rounded-pill px-4 py-3"
                        style={{
                          backgroundColor: 'rgba(255, 255, 255, 0.95)',
                          border: 'none',
                          fontSize: '0.95rem',
                          color: '#0f172a'
                        }}
                        required
                        disabled={isLoading}
                      />
                      <i className="fa-solid fa-user position-absolute" style={{ right: '20px', top: '50%', transform: 'translateY(-50%)', color: '#6c757d' }}></i>
                    </div>

                    {/* Email */}
                    <div className="mb-3 position-relative">
                      <input
                        type="email"
                        name="email"
                        placeholder="Your Email (e.g. name@example.com)"
                        value={formData.email}
                        onChange={handleChange}
                        className="form-control rounded-pill px-4 py-3"
                        style={{
                          backgroundColor: 'rgba(255, 255, 255, 0.95)',
                          border: 'none',
                          fontSize: '0.95rem',
                          color: '#0f172a'
                        }}
                        required
                        disabled={isLoading}
                      />
                      <i className="fa-solid fa-envelope position-absolute" style={{ right: '20px', top: '50%', transform: 'translateY(-50%)', color: '#6c757d' }}></i>
                    </div>

                    {/* Date of Birth */}
                    <div className="mb-3 position-relative">
                      <input
                        type="date"
                        name="dateOfBirth"
                        placeholder="Date of Birth"
                        value={formData.dateOfBirth}
                        onChange={handleChange}
                        className="form-control rounded-pill px-4 py-3"
                        style={{
                          backgroundColor: 'rgba(255, 255, 255, 0.95)',
                          border: 'none',
                          fontSize: '0.95rem',
                          colorScheme: 'light',
                          color: '#0f172a'
                        }}
                        required
                        disabled={isLoading}
                        max={new Date().toISOString().split('T')[0]}
                      />
                      <i className="fa-solid fa-calendar position-absolute" style={{ right: '20px', top: '50%', transform: 'translateY(-50%)', color: '#6c757d' }}></i>
                    </div>

                    {/* Country Dropdown */}
                    <div className="mb-3 position-relative rounded-pill px-4 py-3" style={{ backgroundColor: 'rgba(255, 255, 255, 0.95)', display: 'flex', alignItems: 'center' }}>
                      <select
                        name="country"
                        value={selectedCountry}
                        onChange={handleCountryChange}
                        className="custom-select-clean w-100"
                        style={{ fontSize: '0.95rem', fontWeight: 500, color: '#0f172a' }}
                        required
                        disabled={isLoading}
                      >
                        <option value="" disabled>Select Country</option>
                        {COUNTRIES.map((c) => (
                          <option key={c.name} value={c.name}>
                            {c.flag} {c.name}
                          </option>
                        ))}
                      </select>
                      <i className="fa-solid fa-chevron-down position-absolute" style={{ right: '20px', top: '50%', transform: 'translateY(-50%)', color: '#6c757d', pointerEvents: 'none' }}></i>
                    </div>

                    {/* Phone Number with Country Code Dropdown */}
                    <div className="mb-3 rounded-pill px-3 py-1" style={{ backgroundColor: 'rgba(255, 255, 255, 0.95)', display: 'flex', alignItems: 'center' }}>
                      {/* Dial code selector with Flag */}
                      <div className="d-flex align-items-center" style={{ minWidth: '95px', borderRight: '1px solid #cbd5e1', paddingRight: '8px', marginRight: '10px' }}>
                        <span style={{ fontSize: '1.1rem', marginRight: '6px' }}>{selectedDialCode.flag}</span>
                        <select
                          value={selectedDialCode.dial}
                          onChange={handleDialChange}
                          className="custom-select-clean"
                          style={{ fontSize: '0.95rem', fontWeight: 600, color: '#0f172a', width: '100%' }}
                          disabled={isLoading}
                        >
                          {COUNTRIES.map((c) => (
                            <option key={`${c.name}-${c.dial}`} value={c.dial}>
                              {c.dial}
                            </option>
                          ))}
                        </select>
                      </div>

                      {/* Phone digits input */}
                      <input
                        type="tel"
                        name="phone"
                        placeholder="Mobile Number"
                        value={phoneNumber}
                        onChange={(e) => {
                          setPhoneNumber(e.target.value.replace(/[^0-9]/g, ''));
                          setError('');
                        }}
                        className="form-control"
                        style={{
                          backgroundColor: 'transparent',
                          border: 'none',
                          fontSize: '0.95rem',
                          padding: '10px 0',
                          outline: 'none',
                          boxShadow: 'none',
                          color: '#0f172a'
                        }}
                        required
                        disabled={isLoading}
                      />
                      <i className="fa-solid fa-phone" style={{ color: '#6c757d', marginRight: '10px' }}></i>
                    </div>

                    {/* Target Test(s) Checkboxes */}
                    <div className="mb-3 px-4 py-3 rounded-pill" style={{ backgroundColor: 'rgba(255, 255, 255, 0.95)', display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                      <span style={{ fontSize: '0.95rem', fontWeight: 600, color: '#334155' }}>Select Tests:</span>
                      <div className="d-flex gap-4 align-items-center">
                        <label className="d-flex align-items-center gap-2 m-0" style={{ cursor: 'pointer', fontSize: '0.95rem', fontWeight: 600, color: '#1e293b' }}>
                          <input
                            type="checkbox"
                            name="ieltsAccess"
                            checked={formData.ieltsAccess}
                            onChange={handleCheckboxChange}
                            style={{ width: '18px', height: '18px', accentColor: '#9a3197', cursor: 'pointer' }}
                          />
                          IELTS
                        </label>
                        <label className="d-flex align-items-center gap-2 m-0" style={{ cursor: 'pointer', fontSize: '0.95rem', fontWeight: 600, color: '#1e293b' }}>
                          <input
                            type="checkbox"
                            name="greAccess"
                            checked={formData.greAccess}
                            onChange={handleCheckboxChange}
                            style={{ width: '18px', height: '18px', accentColor: '#9a3197', cursor: 'pointer' }}
                          />
                          GRE
                        </label>
                        <label className="d-flex align-items-center gap-2 m-0" style={{ cursor: 'pointer', fontSize: '0.95rem', fontWeight: 600, color: '#1e293b' }}>
                          <input
                            type="checkbox"
                            name="toeflAccess"
                            checked={formData.toeflAccess}
                            onChange={handleCheckboxChange}
                            style={{ width: '18px', height: '18px', accentColor: '#0f766e', cursor: 'pointer' }}
                          />
                          TOEFL
                        </label>
                      </div>
                    </div>

                    {/* Password */}
                    <div className="mb-3 position-relative">
                      <input
                        type={showPassword ? 'text' : 'password'}
                        name="password"
                        placeholder="Password (8+ chars, uppercase, lowercase, number)"
                        value={formData.password}
                        onChange={handleChange}
                        className="form-control rounded-pill px-4 py-3"
                        style={{
                          backgroundColor: 'rgba(255, 255, 255, 0.95)',
                          border: 'none',
                          fontSize: '0.95rem',
                          color: '#0f172a'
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

                    {/* Confirm Password */}
                    <div className="mb-4 position-relative">
                      <input
                        type={showConfirmPassword ? 'text' : 'password'}
                        name="confirmPassword"
                        placeholder="Confirm Password"
                        value={formData.confirmPassword}
                        onChange={handleChange}
                        className="form-control rounded-pill px-4 py-3"
                        style={{
                          backgroundColor: 'rgba(255, 255, 255, 0.95)',
                          border: 'none',
                          fontSize: '0.95rem',
                          color: '#0f172a'
                        }}
                        required
                        disabled={isLoading}
                      />
                      <i
                        className={`fa ${showConfirmPassword ? 'fa-eye' : 'fa-eye-slash'} password-toggle position-absolute`}
                        style={{ top: '50%', transform: 'translateY(-50%)', color: '#6c757d', cursor: 'pointer' }}
                        onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                      ></i>
                    </div>

                    {/* Consent */}
                    <div className="form-check mb-3 d-flex align-items-start gap-2">
                      <input
                        className="form-check-input mt-1"
                        type="checkbox"
                        id="consent"
                        checked={agreed}
                        onChange={(e) => setAgreed(e.target.checked)}
                        required
                      />
                      <label className="form-check-label" htmlFor="consent" style={{ fontSize: '0.85rem', color: '#e2e8f0' }}>
                        I agree to the <Link href="/terms_condition" target="_blank" rel="noopener noreferrer" style={{ color: '#fff', textDecoration: 'underline' }}>Terms &amp; Conditions</Link> and{' '}
                        <Link href="/privacy_policy" target="_blank" rel="noopener noreferrer" style={{ color: '#fff', textDecoration: 'underline' }}>Privacy Policy</Link>, and consent to processing my data for university guidance.
                      </label>
                    </div>

                    {/* Submit Button */}
                    <button
                      type="submit"
                      className="btn btn-primary w-100 rounded-pill py-3 mb-4"
                      style={{
                        background: 'linear-gradient(to right, #9a3197, #E084CD)',
                        border: 'none',
                        fontSize: '1.1rem',
                        fontWeight: 'bold',
                        boxShadow: '0 4px 15px rgba(154, 49, 151, 0.35)'
                      }}
                      disabled={isLoading}
                    >
                      {isLoading ? <span className="btn-spinner" role="status" aria-label="Creating account" /> : 'SIGN UP'}
                    </button>

                    <div className="text-center">
                      <p className="text-white mb-2">Already Have an Account?</p>
                      <Link href="/login" className="text-decoration-none" style={{ color: '#E084CD', fontWeight: 'bold' }}>
                        Login Here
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
  );
}
