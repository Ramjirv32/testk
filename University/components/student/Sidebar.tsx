'use client';

import React, { useState } from 'react';
import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';

/**
 * Student sidebar — port of resources/views/components/sidebar.blade.php
 * (the "else" / student branch) from the Laravel app.
 *
 * Markup and class names are kept identical to the Blade source
 * (.sidebar-wrapper / .sidebar-nav / .metismenu / .parent-icon / .menu-title)
 * so the rules already shipped in public/css/includes/main.css apply untouched.
 * The Bootstrap `data-bs-toggle="collapse"` menu is re-implemented with React
 * state, which renders the same .mm-collapse markup without jQuery.
 */
export default function Sidebar({ open, onClose }: { open?: boolean; onClose?: () => void }) {
    const { user, logout } = useAuth();
    const pathname = usePathname();
    const router = useRouter();
    const [testsOpen, setTestsOpen] = useState(() => Boolean(pathname?.startsWith('/student/test')));
    const [confirmLogout, setConfirmLogout] = useState(false);

    const isActive = (href: string) => pathname === href;

    const handleLogout = async () => {
        setConfirmLogout(false);
        await logout();
        router.push('/login');
    };

    return (
        <aside className={`sidebar-wrapper${open ? ' sidebar-open' : ''}`}>
            <div className="sidebar-header">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src="/images/trulogo.png" className="logo-img" alt="Top Ranking University" />
                {onClose && (
                    <button
                        type="button"
                        className="btn btn-sm btn-link d-lg-none p-0"
                        onClick={onClose}
                        aria-label="Close menu"
                    >
                        <i className="fa-solid fa-xmark" />
                    </button>
                )}
            </div>
            <hr />

            <div className="sidebar-nav">
                <ul className="metismenu" id="sidenav">
                    <div className="text-center">
                        {/* eslint-disable-next-line @next/next/no-img-element */}
                        <img
                            src="/images/avatar-01.png"
                            className="rounded-circle p-1 border"
                            width={80}
                            height={80}
                            alt=""
                        />
                        <h5 className="user-name mb-0 fw-bold mt-2">
                            {user?.name || 'No Name'}
                        </h5>
                        {user?.email && (
                            <div className="text-muted" style={{ fontSize: 12 }}>
                                {user.email}
                            </div>
                        )}
                    </div>

                    <li className="mt-3">
                <Link prefetch={false} onMouseEnter={() => router.prefetch('/student')} onFocus={() => router.prefetch('/student')} href="/student" className={isActive('/student') ? 'mm-active' : undefined}>
                            <div className="parent-icon">
                                <i className="fa-solid fa-house" />
                            </div>
                            <div className="menu-title">Dashboard</div>
                        </Link>
                    </li>

                    {/* Collapsible group — same pattern as the admin "Masters" menu */}
                    <li>
                        <a
                            className="d-flex justify-content-between"
                            href="#"
                            onClick={(e) => {
                                e.preventDefault();
                                setTestsOpen((v) => !v);
                            }}
                            aria-expanded={testsOpen}
                            aria-controls="tests-menu"
                        >
                            <div className="menu-title ms-1">
                                <i className="fa-solid fa-clipboard-check me-2 fs-5" />
                                <span>Tests</span>
                            </div>
                            <div>
                                <span className={`arrow ps-4${testsOpen ? ' open' : ''}`}>
                                    <i className="fa-solid fa-angle-down" />
                                </span>
                            </div>
                        </a>
                        {testsOpen && (
                            <ul id="tests-menu" className="mm-collapse ps-3">
                                {([
                                    { slug: 'mbti', label: 'MBTI Test', eligible: typeof user?.age === 'number' && user.age >= 18 },
                                    { slug: 'cognitive', label: 'Cognitive Test', eligible: typeof user?.age === 'number' && user.age < 18 },
                                    // These two assessments are all-ages in the legacy TRU flow.
                                    { slug: 'psychometric', label: 'Psychometric Test', eligible: true },
                                    { slug: 'pescio', label: 'PESCIO Test', eligible: true },
                                    { slug: 'behavioral', label: 'Behavioral Test', eligible: typeof user?.age === 'number' && user.age <= 15 },
                                ]).filter((test) => test.eligible).map(({ slug, label }) => (
                                    <li key={slug}>
                                        <Link prefetch={false} onMouseEnter={() => router.prefetch('/student/test')} onFocus={() => router.prefetch('/student/test')} href={`/student/test?test=${slug}&mode=take`}>
                                            <i className="fa-solid fa-pen-to-square me-2 parent-icon" />
                                            {label}
                                        </Link>
                                    </li>
                                ))}
                            </ul>
                        )}
                    </li>

                    <li>
                        <Link prefetch={false} onMouseEnter={() => router.prefetch('/student/survey')} onFocus={() => router.prefetch('/student/survey')} href="/student/survey" className={isActive('/student/survey') ? 'mm-active' : undefined}>
                            <div className="parent-icon">
                                <i className="fa-solid fa-square-poll-vertical" />
                            </div>
                            <div className="menu-title">Find Your Fit</div>
                        </Link>
                    </li>

                    <li>
                        <Link prefetch={false} onMouseEnter={() => router.prefetch('/student/survey/history')} onFocus={() => router.prefetch('/student/survey/history')} href="/student/survey/history" className={isActive('/student/survey/history') ? 'mm-active' : undefined}>
                            <div className="parent-icon">
                                <i className="fa-solid fa-list-check" />
                            </div>
                            <div className="menu-title">My Surveys</div>
                        </Link>
                    </li>

                    <li>
                        <Link prefetch={false} onMouseEnter={() => router.prefetch('/student/career-survey')} onFocus={() => router.prefetch('/student/career-survey')} href="/student/career-survey" className={isActive('/student/career-survey') ? 'mm-active' : undefined}>
                            <div className="parent-icon">
                                <i className="fa-solid fa-compass" />
                            </div>
                            <div className="menu-title">Career Survey</div>
                        </Link>
                    </li>

                    <li>
                        <Link prefetch={false} onMouseEnter={() => router.prefetch('/student/plans')} onFocus={() => router.prefetch('/student/plans')} href="/student/plans" className={isActive('/student/plans') ? 'mm-active' : undefined}>
                            <div className="parent-icon">
                                <i className="fa-solid fa-credit-card" />
                            </div>
                            <div className="menu-title">Plans &amp; Billing</div>
                        </Link>
                    </li>

                    <li>
                        <Link
                            prefetch={false}
                            onMouseEnter={() => router.prefetch('/student/get-in-touch')}
                            onFocus={() => router.prefetch('/student/get-in-touch')}
                            href="/student/get-in-touch"
                            className={isActive('/student/get-in-touch') ? 'mm-active' : undefined}
                        >
                            <div className="parent-icon">
                                <i className="fa-solid fa-address-card" />
                            </div>
                            <div className="menu-title">Get In Touch</div>
                        </Link>
                    </li>

                    <li>
                        <Link
                            prefetch={false}
                            onMouseEnter={() => router.prefetch('/student/enquiries')}
                            onFocus={() => router.prefetch('/student/enquiries')}
                            href="/student/enquiries"
                            className={isActive('/student/enquiries') ? 'mm-active' : undefined}
                        >
                            <div className="parent-icon">
                                <i className="fa-solid fa-envelope-open-text" />
                            </div>
                            <div className="menu-title">My Enquiries</div>
                        </Link>
                    </li>

                    <li>
                        <Link prefetch={false} onMouseEnter={() => router.prefetch('/student/profile')} onFocus={() => router.prefetch('/student/profile')} href="/student/profile" className={isActive('/student/profile') ? 'mm-active' : undefined}>
                            <div className="parent-icon">
                                <i className="fa-solid fa-user-pen" />
                            </div>
                            <div className="menu-title">Profile</div>
                        </Link>
                    </li>

                    <li>
                        <Link prefetch={false} href="/">
                            <div className="parent-icon">
                                <i className="fa-solid fa-globe" />
                            </div>
                            <div className="menu-title">Back to website</div>
                        </Link>
                    </li>

                    <li>
                        <a
                            className="dropdown-item d-flex align-items-center gap-2 py-2"
                            onClick={() => setConfirmLogout(true)}
                            style={{ cursor: 'pointer' }}
                        >
                            <i className="fa-solid fa-right-from-bracket parent-icon" /> Logout
                        </a>
                    </li>
                </ul>
            </div>

            {confirmLogout && (
                <div style={{ position: 'fixed', inset: 0, zIndex: 2000, background: 'rgba(26,16,26,0.55)', display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 24 }}>
                    <div style={{ maxWidth: 380, width: '100%', background: 'white', borderRadius: 16, padding: '28px 26px', textAlign: 'center', boxShadow: '0 20px 60px rgba(0,0,0,0.3)' }}>
                        <div style={{ fontSize: 30, marginBottom: 8 }}>👋</div>
                        <h3 style={{ fontSize: 18, fontWeight: 800, color: '#070642', margin: '0 0 8px' }}>Log out?</h3>
                        <p style={{ fontSize: 14, color: '#655c68', margin: '0 0 22px' }}>You will need to sign in again to continue.</p>
                        <div style={{ display: 'flex', gap: 10, justifyContent: 'center' }}>
                            <button type="button" onClick={() => setConfirmLogout(false)}
                                style={{ padding: '11px 22px', borderRadius: 10, border: '1px solid #e7dfd5', background: 'white', color: '#5b6270', fontSize: 14, fontWeight: 700, cursor: 'pointer' }}>
                                Cancel
                            </button>
                            <button type="button" onClick={handleLogout}
                                style={{ padding: '11px 22px', borderRadius: 10, border: 'none', background: '#070642', color: 'white', fontSize: 14, fontWeight: 700, cursor: 'pointer' }}>
                                Log out
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </aside>
    );
}
