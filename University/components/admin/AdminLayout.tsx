'use client';

import { useCallback, useEffect, useState } from 'react';
import { useRouter, usePathname } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import { API_URL } from '@/lib/config';
import { get } from '@/lib/fetch-wrapper';
import Link from 'next/link';
import Image from 'next/image';

interface AdminLayoutProps {
    children: React.ReactNode;
}

interface PendingCounts {
    mbti: number;
    cognitive: number;
    psychometric: number;
    pescio: number;
    behavioral: number;
}

interface AdminMenuItem {
    name: string;
    icon: string;
    path: string;
    color: string;
    badgeType?: keyof PendingCounts;
    isDropdown?: boolean;
    submenu?: AdminMenuItem[];
    badge?: number;
    group?: string;
}

const PENDING_COUNTS_CACHE_MS = 30_000;
let pendingCountsCache: PendingCounts | null = null;
let pendingCountsCacheAt = 0;
let pendingCountsRequest: Promise<{ counts: Partial<PendingCounts>; failed: boolean }> | null = null;

export default function AdminLayout({ children }: AdminLayoutProps) {
    const { user, canAccessAdmin, isSuperAdmin: isSuperAdminFn, isTestTrainingAdmin: isTestTrainingAdminFn, logout, isLoading, token } = useAuth();
    const router = useRouter();
    const pathname = usePathname();
    const superAdmin = isSuperAdminFn();
    const testTrainingAdmin = isTestTrainingAdminFn();
    const testTrainingPaths = ['/admin/cognitive', '/admin/mbti', '/admin/psychometric', '/admin/pescio', '/admin/behavioral'];
    const canAccessTestTrainingPath = testTrainingPaths.some((path) => pathname === path || pathname.startsWith(`${path}/`));
    const [adminToast, setAdminToast] = useState('');
    const [sidebarOpen, setSidebarOpen] = useState(true);
    const [isDesktop, setIsDesktop] = useState(true);
    const [openDropdowns, setOpenDropdowns] = useState<Record<string, boolean>>({});
    useEffect(() => {
        // On phones/tablets the sidebar is an overlay: start closed so it does
        // not push the main content off-screen. Desktop keeps it open.
        const mq = window.matchMedia('(min-width: 992px)');
        const apply = () => {
            setIsDesktop(mq.matches);
            setSidebarOpen(mq.matches);
        };
        apply();
        mq.addEventListener('change', apply);
        return () => mq.removeEventListener('change', apply);
    }, []);
    const [pendingCounts, setPendingCounts] = useState<PendingCounts>({
        mbti: 0,
        cognitive: 0,
        psychometric: 0,
        pescio: 0,
        behavioral: 0
    });
    const [pendingCountsLoadError, setPendingCountsLoadError] = useState('');


    useEffect(() => {
        if (isLoading) return;
        // Single source of truth: mirrors the Go AdminMiddleware eligibility rule.
        if (!user || !canAccessAdmin()) {
            router.replace('/login');
            return;
        }
        if (testTrainingAdmin && !superAdmin && !canAccessTestTrainingPath) {
            router.replace('/admin/cognitive?accessDenied=1');
        }
    }, [user, isLoading, canAccessAdmin, testTrainingAdmin, superAdmin, canAccessTestTrainingPath, router]);

    useEffect(() => {
        const onAdminToast = (event: Event) => {
            const message = (event as CustomEvent<{ message?: string }>).detail?.message;
            if (message) setAdminToast(message);
        };
        window.addEventListener('tru-admin-toast', onAdminToast);
        return () => window.removeEventListener('tru-admin-toast', onAdminToast);
    }, []);

    useEffect(() => {
        if (!adminToast) return;
        const timeout = window.setTimeout(() => setAdminToast(''), 4500);
        return () => window.clearTimeout(timeout);
    }, [adminToast]);

    useEffect(() => {
        const params = new URLSearchParams(window.location.search);
        if (params.get('accessDenied') !== '1') return;
        window.setTimeout(() => window.dispatchEvent(new CustomEvent('tru-admin-toast', {
            detail: { message: 'You do not have permission to access this page.' },
        })), 0);
        params.delete('accessDenied');
        const query = params.toString();
        window.history.replaceState(window.history.state, '', `${pathname}${query ? `?${query}` : ''}`);
    }, [pathname]);

    const fetchPendingCounts = useCallback(async (force = false) => {
        setPendingCountsLoadError('');
        try {
            if (pendingCountsCache && Date.now() - pendingCountsCacheAt < PENDING_COUNTS_CACHE_MS) {
                setPendingCounts(pendingCountsCache);
                if (!force) return;
            }

            const testTypes = ['mbti', 'cognitive', 'psychometric', 'pescio', 'behavioral'];
            // The sidebar needs counts, not entire registration lists. Share
            // this request and cache it briefly across admin page mounts.
            if (!pendingCountsRequest) {
                pendingCountsRequest = (async () => {
                    const counts: Partial<PendingCounts> = {};
                    let failed = false;
                    await Promise.all(testTypes.map(async (testType) => {
                        const result = await get<{ registrations?: Array<{ status?: string }>; total?: number }>(
                            `${API_URL}/api/admin/${testType}/registrations?status=pending&page=1&limit=1`,
                            { headers: token ? { Authorization: `Bearer ${token}` } : {}, timeout: 8000 },
                        );
                        if (result.ok && result.data) {
                            counts[testType as keyof PendingCounts] = Number.isFinite(Number(result.data.total))
                                ? Number(result.data.total)
                                : (result.data.registrations?.filter((reg) => reg.status === 'pending').length || 0);
                        } else {
                            failed = true;
                        }
                    }));
                    return { counts, failed };
                })();
            }

            const { counts, failed } = await pendingCountsRequest;
            pendingCountsRequest = null;
            setPendingCounts((previous) => ({ ...previous, ...counts }));
            if (failed) {
                setPendingCountsLoadError('Some pending approval counts could not be loaded. Retry to refresh them.');
            } else {
                const nextCounts: PendingCounts = {
                    ...(pendingCountsCache ?? { mbti: 0, cognitive: 0, psychometric: 0, pescio: 0, behavioral: 0 }),
                    ...counts,
                };
                pendingCountsCache = nextCounts;
                setPendingCounts(nextCounts);
                pendingCountsCacheAt = Date.now();
            }
        } catch {
            pendingCountsRequest = null;
            setPendingCountsLoadError('Pending approval counts could not be loaded. Please retry.');
        }
    }, [token]);

    useEffect(() => {
        if (!token || !user || !canAccessAdmin()) return;

        const timer = window.setTimeout(() => {
            void fetchPendingCounts();
        }, 0);
        return () => window.clearTimeout(timer);
    }, [token, user, canAccessAdmin, fetchPendingCounts]);

    if (isLoading || !user || !canAccessAdmin() || (testTrainingAdmin && !superAdmin && !canAccessTestTrainingPath)) {
        return (
            <div className="min-h-screen flex items-center justify-center bg-gray-50">
                <div className="text-center">
                    <div className="spinner-border text-primary" role="status">
                        <span className="visually-hidden">Loading...</span>
                    </div>
                    <p className="mt-3">Loading...</p>
                </div>
            </div>
        );
    }

    const allMenuItems: AdminMenuItem[] = [
        {
            name: 'Dashboard',
            icon: 'fas fa-home',
            path: '/admin',
            color: '#070642'
        },

        {
            name: 'Pending Colleges',
            icon: 'fas fa-clock',
            path: '/admin/pending',
            color: '#f59e0b'
        },

        {
            name: 'Universities',
            icon: 'fas fa-building-columns',
            path: '/admin/universities',
            color: '#4f46e5'
        },

        {
            name: 'AI Recommender',
            icon: 'fas fa-wand-magic-sparkles',
            path: '/admin/rag',
            color: '#7c3aed'
        },

        {
            name: 'MBTI Test Approvals',
            icon: 'fas fa-person-circle',
            path: '/admin/mbti',
            color: '#dc2626',
            badgeType: 'mbti'
        },

        {
            name: 'Cognitive Test Approvals',
            icon: 'fas fa-brain',
            path: '/admin/cognitive',
            color: '#2563eb',
            badgeType: 'cognitive'
        },

        {
            name: 'Psychometric Test Approvals',
            icon: 'fas fa-chart-pie',
            path: '/admin/psychometric',
            color: '#9a3197',
            badgeType: 'psychometric'
        },

        {
            name: 'PESCIO Test Approvals',
            icon: 'fas fa-compass',
            path: '/admin/pescio',
            color: '#06b6d4',
            badgeType: 'pescio'
        },
        {
            name: 'Behavioral Test Approvals',
            icon: 'fas fa-people-arrows',
            path: '/admin/behavioral',
            color: '#7c3aed',
            badgeType: 'behavioral'
        },
        {
            name: 'Scrapers',
            icon: 'fas fa-robot',
            path: '/admin/scrapers',
            color: '#0ea5e9',
            isDropdown: true,
            submenu: [
                {
                    name: 'QS Ranking',
                    icon: 'fas fa-ranking-star',
                    path: '/admin/scrapers/qs/ranking',
                    color: '#0f766e',
                    group: 'QS'
                },
                {
                    name: 'My Colleges',
                    icon: 'fas fa-university',
                    path: '/admin/my-colleges',
                    color: '#0f766e',
                    group: 'Colleges'
                },
            ]
        },
        {
            name: 'Redis Management',
            icon: 'fas fa-database',
            path: '/admin/redis',
            color: '#3b82f6'
        },

        {
            name: 'Users',
            icon: 'fas fa-users',
            path: '/admin/users',
            color: '#ef4444'
        },

        {
            name: 'Surveys',
            icon: 'fas fa-square-poll-vertical',
            path: '/admin/surveys',
            color: '#9a3197'
        },

        {
            name: 'Career Surveys',
            icon: 'fas fa-briefcase',
            path: '/admin/career-surveys',
            color: '#0f766e'
        },

        {
            name: 'Students',
            icon: 'fas fa-user-graduate',
            path: '/admin/students',
            color: '#070642'
        },

        {
            name: 'Subscriptions',
            icon: 'fas fa-file-invoice-dollar',
            path: '/admin/subscriptions',
            color: '#0ea5e9'
        },

        {
            name: 'Subscribers',
            icon: 'fas fa-id-card',
            path: '/admin/subscribers',
            color: '#10b981'
        },

        {
            name: 'Payments',
            icon: 'fas fa-receipt',
            path: '/admin/payments',
            color: '#2563eb'
        },

        {
            name: 'Invoices',
            icon: 'fas fa-file-invoice-dollar',
            path: '/admin/invoices',
            color: '#059669'
        },

        {
            name: 'Enquiries',
            icon: 'fas fa-envelope-open-text',
            path: '/admin/enquiries',
            color: '#f97316'
        },

        {
            name: 'Newsletter',
            icon: 'fas fa-mail-bulk',
            path: '/admin/newsletter',
            color: '#7c3aed'
        },

        {
            name: 'Attendance',
            icon: 'fas fa-user-clock',
            path: '/admin/attendance',
            color: '#14b8a6'
        },

        {
            name: 'Disciplines',
            icon: 'fas fa-graduation-cap',
            path: '/admin/disciplines',
            color: '#0891b2'
        },

        {
            name: 'Currencies',
            icon: 'fas fa-coins',
            path: '/admin/currencies',
            color: '#ca8a04'
        },

        {
            name: 'Masters',
            icon: 'fas fa-list-check',
            path: '/admin/masters',
            color: '#0ea5e9'
        },

        {
            name: 'Blog',
            icon: 'fas fa-blog',
            path: '/admin/blogs',
            color: '#8b5cf6'
        },
        {
            name: 'Audit Log',
            icon: 'fas fa-clipboard-list',
            path: '/admin/audit-log',
            color: '#475569'
        },

        ...(user?.adminType === 'super_admin' ? [{
            name: 'Admin Management',
            icon: 'fas fa-user-shield',
            path: '/admin/admin-management',
            color: '#7c3aed'
        }] : [])
    ];
    const menuItems = superAdmin
        ? allMenuItems
        : allMenuItems.filter((item) => testTrainingPaths.includes(item.path));

    return (
        <div className="min-h-screen tru-admin-area" style={{ backgroundColor: '#f8f9fa' }}>
            <style>{`
                /* Theme CSS paints a select caret onto every .form-control;
                   scope a clean text field back for admin forms. */
                .tru-admin-area .form-control,
                .tru-admin-area textarea.form-control {
                    background-image: none !important;
                }
                .tru-admin-area .card-body {
                    height: auto;
                    overflow: visible;
                }
                .tru-admin-area .card-header h5 {
                    color: inherit;
                }
            `}</style>
            {adminToast && (
                <div role="alert" className="fixed right-4 top-4 z-[200] rounded-lg bg-slate-900 px-5 py-3 text-sm font-medium text-white shadow-xl">
                    {adminToast}
                </div>
            )}
            {}
            <nav className="fixed top-0 left-0 right-0 z-50" style={{
                backgroundColor: '#070642',
                height: '70px',
                boxShadow: '0 2px 10px rgba(0,0,0,0.1)'
            }}>
                <div className="h-full px-4 d-flex align-items-center justify-content-between">
                    {}
                    <div className="d-flex align-items-center gap-3">
                        <button
                            onClick={() => setSidebarOpen(!sidebarOpen)}
                            className="btn btn-link text-white p-0"
                            style={{ fontSize: '24px' }}
                        >
                            <i className="fas fa-bars"></i>
                        </button>
                        <Link href="/" className="d-flex align-items-center gap-2 text-decoration-none">
                            <Image
                                src="/images/tru-icon.png"
                                alt="TRU"
                                width={40}
                                height={40}
                            />
                            <span className="text-white font-weight-bold" style={{ fontSize: '20px' }}>
                                TRU Admin
                            </span>
                        </Link>
                    </div>

                    {}
                    <div className="d-flex align-items-center gap-3">
                        <div className="text-white d-none d-md-block">
                            <small className="d-block opacity-75">Welcome,</small>
                            <strong>{user.email}</strong>
                        </div>
                        <div className="d-flex align-items-center gap-2">
                            <Link href="/" className="btn btn-outline-light btn-sm">
                                <i className="fas fa-home me-1"></i>
                                Home
                            </Link>
                            <button
                                onClick={() => void logout()}
                                className="btn btn-danger btn-sm"
                            >
                                <i className="fas fa-sign-out-alt me-1"></i>
                                Logout
                            </button>
                        </div>
                    </div>
                </div>
            </nav>

            {}
            <aside
                className="fixed top-0 left-0 h-full transition-all duration-300 z-40"
                style={{
                    width: sidebarOpen ? '240px' : '0',
                    backgroundColor: '#ffffff',
                    marginTop: '70px',
                    boxShadow: '2px 0 10px rgba(0,0,0,0.05)',
                    overflowY: 'auto',
                    overflowX: 'hidden'
                }}
            >
                <div className="p-3">
                    <h6 className="text-muted text-uppercase mb-3" style={{ fontSize: '11px', letterSpacing: '0.8px', fontWeight: '600' }}>
                        Admin Panel
                    </h6>
                    <nav>
                        {menuItems.map((item) => {
                            const isActive = pathname === item.path;
                            const isDropdownActive = Boolean(item.isDropdown && item.submenu?.some((subitem) =>
                                pathname === subitem.path || pathname.startsWith(`${subitem.path}/`)
                            ));
                            const dropdownOpen = openDropdowns[item.path] ?? isDropdownActive;

                            return (
                                <div key={item.path}>
                                    {item.isDropdown ? (
                                        <>
                                            <button
                                                onClick={() => setOpenDropdowns((previous) => ({ ...previous, [item.path]: !dropdownOpen }))}
                                                className="d-flex align-items-center gap-2 text-decoration-none w-100 p-2 rounded transition-all border-0"
                                                style={{
                                                    backgroundColor: dropdownOpen || isDropdownActive ? `${item.color}15` : 'transparent',
                                                    color: dropdownOpen || isDropdownActive ? item.color : '#6c757d',
                                                    borderLeft: dropdownOpen || isDropdownActive ? `3px solid ${item.color}` : '3px solid transparent',
                                                    fontWeight: dropdownOpen || isDropdownActive ? '600' : '400',
                                                    fontSize: '13px',
                                                    cursor: 'pointer'
                                                }}
                                            >
                                                <i className={item.icon} style={{ width: '16px', color: item.color, fontSize: '13px' }}></i>
                                                <span className="flex-grow-1" style={{ textAlign: 'left' }}>{item.name}</span>
                                                <i 
                                                    className="fas fa-chevron-down" 
                                                    style={{ 
                                                        fontSize: '11px', 
                                                        transform: dropdownOpen ? 'rotate(180deg)' : 'rotate(0deg)',
                                                        transition: 'transform 0.2s'
                                                    }}
                                                ></i>
                                            </button>
                                            {(dropdownOpen || isDropdownActive) && item.submenu && (
                                                <div style={{ paddingLeft: '12px', marginTop: '4px' }}>
                                                    {item.submenu?.map((subitem, submenuIndex) => {
                                                        const isSubActive = pathname === subitem.path;
                                                        const previousGroup = submenuIndex > 0 ? item.submenu?.[submenuIndex - 1]?.group : undefined;
                                                        const showGroupLabel = Boolean(subitem.group && subitem.group !== previousGroup);
                                                        return (
                                                            <div key={subitem.path}>
                                                                {showGroupLabel && (
                                                                    <div className="d-flex align-items-center gap-2" style={{ margin: '8px 0 4px', paddingLeft: '8px' }}>
                                                                        <span style={{ fontSize: '10px', letterSpacing: '0.9px', fontWeight: 700, color: '#94a3b8' }}>{subitem.group}</span>
                                                                        <span style={{ flex: 1, height: '1px', backgroundColor: '#e5e7eb' }}></span>
                                                                    </div>
                                                                )}
                                                                <Link
                                                                    prefetch={false}
                                                                    onMouseEnter={() => router.prefetch(subitem.path)}
                                                                    onFocus={() => router.prefetch(subitem.path)}
                                                                    href={subitem.path}
                                                                    className="d-flex align-items-center gap-2 text-decoration-none mb-1 p-2 rounded transition-all"
                                                                    style={{
                                                                        backgroundColor: isSubActive ? `${subitem.color}15` : 'transparent',
                                                                        color: isSubActive ? subitem.color : '#6c757d',
                                                                        borderLeft: isSubActive ? `3px solid ${subitem.color}` : '3px solid transparent',
                                                                        fontWeight: isSubActive ? '600' : '400',
                                                                        fontSize: '12px'
                                                                    }}
                                                                >
                                                                    <i className={subitem.icon} style={{ width: '14px', color: subitem.color, fontSize: '12px' }}></i>
                                                                    <span className="flex-grow-1">{subitem.name}</span>
                                                                    {subitem.badge !== undefined && subitem.badge > 0 && (
                                                                        <span 
                                                                            className="badge text-white" 
                                                                            style={{ 
                                                                                fontSize: '9px', 
                                                                                padding: '2px 4px',
                                                                                backgroundColor: '#f59e0b'
                                                                            }}
                                                                        >
                                                                            {subitem.badge}
                                                                        </span>
                                                                    )}
                                                                </Link>
                                                            </div>
                                                        );
                                                    })}
                                                </div>
                                            )}
                                        </>
                                    ) : (
                                        <Link
                                            prefetch={false}
                                            onMouseEnter={() => router.prefetch(item.path)}
                                            onFocus={() => router.prefetch(item.path)}
                                            href={item.path}
                                            className="d-flex align-items-center gap-2 text-decoration-none mb-1 p-2 rounded transition-all"
                                            style={{
                                                backgroundColor: isActive ? `${item.color}15` : 'transparent',
                                                color: isActive ? item.color : '#6c757d',
                                                borderLeft: isActive ? `3px solid ${item.color}` : '3px solid transparent',
                                                fontWeight: isActive ? '600' : '400',
                                                fontSize: '13px'
                                            }}
                                        >
                                            <i className={item.icon} style={{ width: '16px', color: item.color, fontSize: '13px' }}></i>
                                            <span className="flex-grow-1">{item.name}</span>
                                            {item.badgeType && (
                                                <span 
                                                    className="badge text-white" 
                                                    style={{ 
                                                        fontSize: '10px', 
                                                        padding: '2px 6px',
                                                        backgroundColor: pendingCounts[item.badgeType as keyof PendingCounts] > 0 ? '#f59e0b' : '#d1d5db'
                                                    }}
                                                >
                                                    P-{pendingCounts[item.badgeType as keyof PendingCounts]}
                                                </span>
                                            )}
                                        </Link>
                                    )}
                                </div>
                            );
                        })}
                    </nav>
                </div>
            </aside>

            {}
            <main
                className="transition-all duration-300"
                style={{
                    marginLeft: isDesktop && sidebarOpen ? '240px' : '0',
                    marginTop: '70px',
                    minHeight: 'calc(100vh - 70px)',
                    padding: '24px'
                }}
            >
                {pendingCountsLoadError && <div role="alert" className="mb-3 flex items-center justify-between gap-3 rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900"><span>{pendingCountsLoadError}</span><button type="button" className="rounded border border-amber-400 px-3 py-1 font-semibold" onClick={() => void fetchPendingCounts(true)}>Retry</button></div>}
                {children}
            </main>

            {}
            {sidebarOpen && (
                <div
                    className="fixed inset-0 bg-black bg-opacity-50 z-30 d-lg-none"
                    style={{ marginTop: '70px' }}
                    onClick={() => setSidebarOpen(false)}
                ></div>
            )}

            <style jsx>{`
        .transition-all {
          transition: all 0.3s ease;
        }
        aside::-webkit-scrollbar {
          width: 6px;
        }
        aside::-webkit-scrollbar-track {
          background: #f1f1f1;
        }
        aside::-webkit-scrollbar-thumb {
          background: #888;
          border-radius: 3px;
        }
        aside::-webkit-scrollbar-thumb:hover {
          background: #555;
        }
      `}</style>
        </div>
    );
}
