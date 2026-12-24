"use client";

import { useState, FormEvent } from "react";
import Image from "next/image";
import styles from "./career.module.css";
import { API_URL } from "@/lib/config";

type Outcome = 'idle' | 'sent' | 'error';

export default function CareerClient() {
  const [isSubmitting, setSubmitting] = useState(false);
  const [outcome, setOutcome] = useState<Outcome>('idle');
  const [feedback, setFeedback] = useState('');

  // Real submission to the backend. The resume file is not yet stored by the
  // API, so the applicant is told to also email it — no silent data loss.
  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const form = event.currentTarget;
    setSubmitting(true);
    setOutcome('idle');
    setFeedback('');
    const gender = (form.elements.namedItem('gender') as HTMLSelectElement).value;
    const message = (form.elements.namedItem('message') as HTMLTextAreaElement).value;
    try {
      const response = await fetch(`${API_URL}/api/public/contact`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        signal: AbortSignal.timeout(15000),
        body: JSON.stringify({
          name: (form.elements.namedItem('name') as HTMLInputElement).value,
          phone: (form.elements.namedItem('phone') as HTMLInputElement).value,
          email: (form.elements.namedItem('email') as HTMLInputElement).value,
          message: `Career application (gender: ${gender}). ${message}`,
          subject: 'career',
        }),
      });
      const data = await response.json().catch(() => ({}));
      if (!response.ok) {
        setOutcome('error');
        setFeedback(typeof data?.error === 'string' && data.error
          ? data.error
          : 'We couldn\'t send your application right now. Please email your resume to info@tru.360degweb.com instead.');
        return;
      }
      setOutcome('sent');
      setFeedback('Thank you — your application has been sent. If you attached a resume, please also email it to info@tru.360degweb.com so we receive the file.');
      form.reset();
    } catch {
      setOutcome('error');
      setFeedback('We couldn\'t reach the service. Please check your connection, or email your resume to info@tru.360degweb.com instead.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div>
      <section className="section1">
        <div className="container">
          <div className="row">
            <div className="col-12 subpage_coloum">
              <div className="subpage_heading">
                <h1>CAREER</h1>
              </div>
            </div>
          </div>
        </div>
      </section>

      <section className={styles.careerSection}>
        <div className="container">
          <div className="row g-4 align-items-center">
            <div className="col-lg-5 order-lg-2">
              <div className={styles.illustration}>
                <Image src="/images/career-img.webp" alt="Career" width={520} height={520} />
              </div>
            </div>
            <div className="col-lg-7 order-lg-1">
              <form className={styles.formCard} onSubmit={handleSubmit}>
                <div className={styles.formGrid}>
                  <div className={styles.field}>
                    <label htmlFor="name">Name:</label>
                    <input id="name" name="name" className={styles.input} required />
                  </div>
                  <div className={styles.field}>
                    <label htmlFor="phone">Phone No:</label>
                    <input id="phone" name="phone" className={styles.input} type="tel" required />
                  </div>
                  <div className={styles.field}>
                    <label htmlFor="email">Email address:</label>
                    <input id="email" name="email" className={styles.input} type="email" required />
                  </div>
                  <div className={styles.field}>
                    <label htmlFor="gender">Select Gender:</label>
                    <select id="gender" name="gender" className={styles.select} required>
                      <option value="">Select gender</option>
                      <option value="male">Male</option>
                      <option value="female">Female</option>
                      <option value="other">Other</option>
                    </select>
                  </div>
                  <div className={styles.field}>
                    <label htmlFor="resume">Upload Your Resume:</label>
                    <input id="resume" type="file" className={styles.fileInput} />
                  </div>
                </div>
                <div className={styles.field}>
                  <label htmlFor="message">Messages:</label>
                  <textarea id="message" name="message" rows={3} className={styles.textarea} required />
                </div>
                {outcome === 'sent' && (
                  <p role="status" style={{ background: '#ecfdf5', color: '#065f46', padding: '0.75rem', borderRadius: '0.5rem', fontSize: '0.875rem' }}>{feedback}</p>
                )}
                {outcome === 'error' && (
                  <p role="alert" style={{ background: '#fef2f2', color: '#b91c1c', padding: '0.75rem', borderRadius: '0.5rem', fontSize: '0.875rem' }}>{feedback}</p>
                )}
                <div className={styles.submitWrap}>
                  <button type="submit" className={styles.submitButton} disabled={isSubmitting}>
                    {isSubmitting ? "Submitting..." : "Submit"}
                  </button>
                </div>
              </form>
            </div>
          </div>
        </div>
      </section>
    </div>
  );
}
