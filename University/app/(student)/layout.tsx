'use client';

import React, { useEffect, useState } from 'react';
import { usePathname } from 'next/navigation';
import Sidebar from '@/components/student/Sidebar';

/**
 * Student area shell — port of resources/views/layouts/app2.blade.php.
 *
 * The Laravel layout is deliberately bare: no top navbar, just the fixed
 * 260px rail (.sidebar-wrapper) and .main-wrapper with margin-left: 260px.
 * Both rules already live in public/css/includes/main.css, which the root
 * layout loads, so nothing here re-implements the visual design.
 *
 * The cream canvas (#f7eedd) came from app.css in Laravel, which the Next
 * root layout does not link — the body class below restores it for this
 * route segment only and is removed again on unmount.
 */
export default function StudentLayout({ children }: { children: React.ReactNode }) {
    const [open, setOpen] = useState(false);
    const pathname = usePathname();
    const isExamRoute = /^\/student\/test\/(mbti|cognitive|psychometric|pescio|behavioral)-test$/.test(pathname || '');

    useEffect(() => {
        document.body.classList.add('tru-student-area');
        return () => document.body.classList.remove('tru-student-area');
    }, []);

    return (
        <>
            <link rel="stylesheet" href="/css/includes/student-dashboard.css" />

            {!isExamRoute && <Sidebar open={open} onClose={() => setOpen(false)} />}

            {!isExamRoute && <button
                type="button"
                className="d-lg-none position-fixed border-0"
                onClick={() => setOpen(true)}
                aria-label="Open menu"
                style={{
                    top: 12,
                    left: 12,
                    zIndex: 1030,
                    width: 42,
                    height: 42,
                    borderRadius: 8,
                    background: '#070642',
                    color: '#fff',
                }}
            >
                <i className="fa-solid fa-bars" />
            </button>}

            <main
                className={`main-wrapper${isExamRoute ? ' tru-exam-mode' : ''}`}
                style={isExamRoute ? { marginLeft: 0, width: '100%', minHeight: '100vh' } : undefined}
            >
                {children}
            </main>
        </>
    );
}
