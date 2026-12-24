'use client';

import LoadingScreen from '@/components/LoadingScreen';
import { useState, useEffect, useRef, useCallback } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface Question {
    question_id: number;
    question: string;
    options: string[];
    category?: string;
}

export interface ExamConfig {
    slug: 'mbti' | 'cognitive' | 'psychometric' | 'pescio' | 'behavioral';
    title: string;
    subtitle: string;
    durationMins: number;
    totalQuestions: number;
    color: string;
    optionBase: 0 | 1;
}

// TRU brand palette (matches the site: pearl background + purple accent).
const PEARL = '#faf4ec';
const PURPLE = '#9a3197';
const PURPLE_DARK = '#7c2579';
const PURPLE_LIGHT = '#fef1fb';
const GRADIENT = 'linear-gradient(to right, #9a3197, #E084CD)';
const INK = '#1f2430';
const MUTED = '#6b7280';
const LINE = '#ece3d6';

const MAX_VIOLATIONS = 5;
const GRACE_MS = 12000;

const fmtClock = (sec: number) => {
    const s = Math.max(0, Math.floor(sec));
    const m = Math.floor(s / 60);
    const r = s % 60;
    return `${String(m).padStart(2, '0')}:${String(r).padStart(2, '0')}`;
};

export default function ExamPlayer({ config }: { config: ExamConfig }) {
    const router = useRouter();
    const searchParams = useSearchParams();
    const attemptId = searchParams.get('attempt_id') || '';
    const { user, token, isLoading } = useAuth();

    const [questions, setQuestions] = useState<Question[]>([]);
    const [answers, setAnswers] = useState<Record<number, number>>({});
    const [flagged, setFlaggedRaw] = useState<Record<number, boolean>>({});
    // Flagged marks are not part of scoring, but losing them on reload mid-exam
    // is data loss — persist them per attempt locally.
    const flaggedKey = `tru_flagged_${config.slug}_${attemptId || 'unresolved'}`;
    const setFlagged = useCallback((updater: React.SetStateAction<Record<number, boolean>>) => {
        setFlaggedRaw((prev) => {
            const next = typeof updater === 'function' ? updater(prev) : updater;
            try { localStorage.setItem(flaggedKey, JSON.stringify(next)); } catch { /* noop */ }
            return next;
        });
    }, [flaggedKey]);
    const [currentIdx, setCurrentIdx] = useState(0);
    const [stage, setStage] = useState<'loading' | 'instructions' | 'exam' | 'review' | 'submitting' | 'terminated'>('loading');
    const [secondsLeft, setSecondsLeft] = useState(config.durationMins * 60);
    const [startedAt, setStartedAt] = useState<number>(Date.now());
    const [isFullscreen, setIsFullscreen] = useState(false);
    const [submitting, setSubmitting] = useState(false);
    const [showSubmitConfirm, setShowSubmitConfirm] = useState(false);
    const [showIncomplete, setShowIncomplete] = useState(false);
    const [submitError, setSubmitError] = useState('');
    const [violations, setViolations] = useState(0);
    const [integrityMsg, setIntegrityMsg] = useState('');
    const [navOpen, setNavOpen] = useState(false);
    const [visited, setVisited] = useState<Record<number, boolean>>({});
    const [isDuplicate, setIsDuplicate] = useState(false);
    const [isOffline, setIsOffline] = useState(false);
    const [queuedCount, setQueuedCount] = useState(0);
    const tabIdRef = useRef('');
    const answersRef = useRef<Record<number, number>>({});
    const submittedRef = useRef(false);
    const graceRef = useRef(true);
    const lastViolationRef = useRef(0);
    const terminatedRef = useRef(false);

    /* ------------------------------ data ------------------------------ */

    useEffect(() => { answersRef.current = answers; }, [answers]);

    // When the URL carries no attempt id, resolve the real one from the server
    // response — otherwise every attempt of this slug shares one queue key and
    // abandoned answers flush into a later attempt.
    const [serverAttemptId, setServerAttemptId] = useState('');
    const effAttemptId = attemptId || serverAttemptId;
    const queueKey = `tru_queued_answers_${config.slug}_${effAttemptId || 'unresolved'}`;
    const queueAnswers = useCallback((ans: Record<number, number>) => {
        try { localStorage.setItem(queueKey, JSON.stringify(ans)); setQueuedCount(Object.keys(ans).length); } catch { /* noop */ }
    }, [queueKey]);

    const saveProgress = useCallback(async (nextAnswers?: Record<number, number>) => {
        const payload = nextAnswers ?? answers;
        try {
            const res = await fetch(`${API_URL}/api/${config.slug}/save-progress${effAttemptId ? `?attempt_id=${encodeURIComponent(effAttemptId)}` : ''}`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ attempt_id: effAttemptId, tab_id: tabIdRef.current, answers: payload }),
            });
            if (res.ok) {
                try { localStorage.removeItem(queueKey); } catch { /* noop */ }
                setQueuedCount(0);
                return;
            }
        } catch { /* fall through */ }
        queueAnswers(payload);
    }, [config.slug, effAttemptId, answers, queueKey, queueAnswers]);

    // Every click used to POST the whole answer map unthrottled — out-of-order
    // responses could regress newer answers server-side. Debounce to a trailing
    // write so the server sees the newest state, in order.
    const saveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const pendingSaveRef = useRef<Record<number, number> | null>(null);
    const debouncedSave = useCallback((nextAnswers: Record<number, number>) => {
        pendingSaveRef.current = nextAnswers;
        if (saveTimerRef.current) clearTimeout(saveTimerRef.current);
        saveTimerRef.current = setTimeout(() => {
            const payload = pendingSaveRef.current;
            pendingSaveRef.current = null;
            if (payload) void saveProgress(payload);
        }, 800);
    }, [saveProgress]);

    useEffect(() => {
        if (!isLoading && !user) { router.push('/login'); return; }
        if (!user || !token) return;
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/${config.slug}/questions${attemptId ? `?attempt_id=${encodeURIComponent(attemptId)}` : ''}`, { credentials: 'include' });
                if (!res.ok) {
                    setSubmitError(safeApiErrorMessage(res.status));
                    return;
                }
                const data = await res.json();
                const loadedQuestions: Question[] = data.questions || [];
                // Zero questions is a broken attempt, not a 0% exam — never
                // enter the exam stage or the timer would auto-submit emptiness.
                if (!Array.isArray(loadedQuestions) || loadedQuestions.length === 0) {
                    setSubmitError('This test has no questions available right now. Please try again later or contact support.');
                    return;
                }
                setQuestions(loadedQuestions);
                const att = data.attempt;
                if (!attemptId && att?.id) setServerAttemptId(String(att.id));
                try {
                    const savedFlags = localStorage.getItem(`tru_flagged_${config.slug}_${attemptId || (att?.id ? String(att.id) : 'unresolved')}`);
                    if (savedFlags) setFlaggedRaw(JSON.parse(savedFlags));
                } catch { /* noop */ }
                if (att?.saved_answers) setAnswers(att.saved_answers);
                if (typeof att?.violation_count === 'number') setViolations(att.violation_count);
                if (att?.status === 'in_progress') {
                    setSecondsLeft(typeof att.seconds_left === 'number' ? att.seconds_left : config.durationMins * 60);
                    setStartedAt(att.started_at ? new Date(att.started_at).getTime() : Date.now());
                    setStage('exam');
                } else {
                    setSecondsLeft(config.durationMins * 60);
                    setStage('instructions');
                }
            } catch {
                setSubmitError('Could not load the test questions. Please check your connection and try again.');
            }
        })();
    }, [user, token, isLoading, config.slug, config.durationMins, attemptId, router]);

    // Some environments (embedded browsers, certain Linux compositors) deny or
    // silently drop requestFullscreen. Report honestly and never leave the
    // button feeling dead.
    const [fsError, setFsError] = useState('');
    // Coalesce concurrent requests: browsers reject a second requestFullscreen
    // while one is still in flight, which made clicks appear to do nothing.
    const fsRequestRef = useRef<Promise<boolean> | null>(null);

    const enterFullscreen = useCallback(async (): Promise<boolean> => {
        // Already fullscreen (e.g. entered during "Begin Test"): just sync the
        // UI state so the gate closes instead of returning silently.
        if (document.fullscreenElement) {
            setIsFullscreen(true);
            setFsError('');
            return true;
        }
        if (fsRequestRef.current) return fsRequestRef.current;

        const request = (async () => {
            try {
                const result = document.documentElement.requestFullscreen?.() as Promise<void> | undefined;
                if (result && typeof result.then === 'function') await result;
            } catch { /* handled below */ }

            const ok = !!document.fullscreenElement;
            setIsFullscreen(ok);
            setFsError(ok
                ? ''
                : 'Your browser blocked fullscreen. Click Enter Fullscreen again, or press F11 to enter fullscreen manually.');
            return ok;
        })();

        fsRequestRef.current = request;
        try {
            return await request;
        } finally {
            fsRequestRef.current = null;
        }
    }, []);

    const startExam = async () => {
        // Must be called inside the click handler to keep the user gesture.
        enterFullscreen();
        try {
            const res = await fetch(`${API_URL}/api/${config.slug}/questions?start=1${attemptId ? `&attempt_id=${encodeURIComponent(attemptId)}` : ''}`, { credentials: 'include' });
            if (res.ok) {
                const d = await res.json();
                if (d.attempt?.seconds_left) setSecondsLeft(d.attempt.seconds_left);
                // The server clock is authoritative — client latency/clock skew
                // otherwise inflates or shrinks total_time_spent.
                if (d.attempt?.started_at) setStartedAt(new Date(d.attempt.started_at).getTime());
                else setStartedAt(Date.now());
                if (!attemptId && d.attempt?.id) setServerAttemptId(String(d.attempt.id));
                setStage('exam');
                return;
            }
            const body = await res.json().catch(() => null);
            setSubmitError((body && typeof body.error === 'string' && body.error) || 'The test could not be started. Please try again.');
            return;
        } catch {
            setSubmitError('Could not reach the service. Please check your connection and try again.');
            return;
        }
    };

    /* --------------------------- termination -------------------------- */

    const goToTerminated = useCallback((resultId: string) => {
        if (terminatedRef.current) return;
        terminatedRef.current = true;
        submittedRef.current = true;
        setStage('terminated');
        if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
        setTimeout(() => {
            router.replace(resultId
                ? `/student/test/assessment-result?id=${encodeURIComponent(resultId)}&type=${config.slug}&terminated=1`
                : `/student/test?test=${config.slug}&mode=history`);
        }, 2200);
    }, [config.slug, router]);

    const logViolation = useCallback(async (type: string, details = '') => {
        if (terminatedRef.current || submittedRef.current) return;
        if (graceRef.current) return;
        const now = Date.now();
        // TAB_SWITCH fires immediately; WINDOW_BLUR fires after a 2s delay and
        // FULLSCREEN_EXIT at ~0. One "left the exam" gesture must count once,
        // so the window has to outlast the blur delay.
        if (now - lastViolationRef.current < 3500) return;
        lastViolationRef.current = now;
        try {
            const res = await fetch(`${API_URL}/api/${config.slug}/violation${effAttemptId ? `?attempt_id=${encodeURIComponent(effAttemptId)}` : ''}`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ attempt_id: effAttemptId, violation_type: type, details }),
            });
            if (!res.ok) return;
            const d = await res.json();
            if (typeof d.violation_count === 'number') setViolations(d.violation_count);
            if (d.terminated) {
                goToTerminated(d.result_id || '');
            } else {
                setIntegrityMsg(`Integrity warning ${d.violation_count}/${MAX_VIOLATIONS} — ${labelFor(type)}. Reaching ${MAX_VIOLATIONS} ends the test.`);
            }
        } catch { /* silent */ }
    }, [config.slug, effAttemptId, goToTerminated]);

    /* ----------------------------- submit ----------------------------- */

    const submitExam = useCallback(async (auto = false) => {
        if (submittedRef.current || submitting) return;
        if (questions.length === 0) {
            // A zero-question exam must never produce a permanent 0% result.
            submittedRef.current = false;
            return;
        }
        submittedRef.current = true;
        setSubmitting(true);
        // Move out of the timed exam before exiting fullscreen. Otherwise the
        // fullscreen gate can flash over the submit response while navigation
        // is pending, making it look like the user must re-enter fullscreen.
        setStage('submitting');
        try {
            const totalTimeSpent = Math.max(1, Math.floor((Date.now() - startedAt) / 1000));
            const answersArray = Object.entries(answers).map(([qid, sel]) => ({
                question_id: parseInt(qid, 10),
                selected_option: sel,
            }));
            const res = await fetch(`${API_URL}/api/${config.slug}/submit?attempt_id=${encodeURIComponent(effAttemptId || '')}&tab_id=${encodeURIComponent(tabIdRef.current)}`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                // The server derives the student from the session; a client
                // supplied user_id is ignored anyway and invites forgery.
                body: JSON.stringify({ attempt_id: effAttemptId, total_time_spent: totalTimeSpent, answers: answersArray, auto_submit: auto }),
            });
            if (document.fullscreenElement) await document.exitFullscreen().catch(() => {});
            if (res.ok) {
                const d = await res.json();
                const rid = d.result?.id || '';
                router.replace(rid
                    ? `/student/test/assessment-result?id=${encodeURIComponent(rid)}&type=${config.slug}`
                    : `/student/test?test=${config.slug}&mode=history`);
            } else {
                submittedRef.current = false;
                setStage('exam');
                // The backend explains real states (already submitted, time
                // expired, another tab owns the exam) — show that, not a guess.
                const body = await res.json().catch(() => null);
                setSubmitError((body && typeof body.error === 'string' && body.error) || safeApiErrorMessage(res.status));
            }
        } catch {
            submittedRef.current = false;
            setStage('exam');
            setSubmitError('Network error while submitting. Please click Submit again.');
        } finally {
            setSubmitting(false);
        }
    }, [answers, questions.length, startedAt, config.slug, effAttemptId, router, submitting]);

    // Manual submit entry point — unfinished attempts go through the confirm popup.
    const requestSubmit = useCallback(() => {
        const count = Object.keys(answers).length;
        // Strict tests require every question for a complete report. MBTI is
        // forced-choice; Psychometric/PESCIO/Behavioral profiles are also only
        // valid when the whole instrument is answered. Cognitive is scored, so
        // unanswered is legitimately marked incorrect.
        const requiresAll = ['mbti', 'psychometric', 'pescio', 'behavioral'].includes(config.slug);
        if (requiresAll && count < questions.length) {
            setShowIncomplete(true);
            return;
        }
        if (count < questions.length) {
            setShowSubmitConfirm(true);
        } else {
            submitExam(false);
        }
    }, [answers, questions.length, submitExam, config.slug]);

    /* ------------------- duplicate-tab lease + heartbeat ------------------- */

    const acquire = useCallback(async (force = false) => {
        if (!tabIdRef.current) {
            try {
                const key = `tru_tab_${config.slug}_${effAttemptId}`;
                tabIdRef.current = sessionStorage.getItem(key) || '';
                if (!tabIdRef.current) {
                    tabIdRef.current = (crypto.randomUUID ? crypto.randomUUID() : `tab_${Date.now()}`);
                    sessionStorage.setItem(key, tabIdRef.current);
                }
            } catch { tabIdRef.current = `tab_${Date.now()}`; }
        }
        const res = await fetch(`${API_URL}/api/${config.slug}/tab-acquire${effAttemptId ? `?attempt_id=${encodeURIComponent(effAttemptId)}` : ''}`, {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ attempt_id: effAttemptId, tab_id: tabIdRef.current, force }),
        });
        return res;
    }, [config.slug, effAttemptId]);

    useEffect(() => {
        if (stage !== 'exam' && stage !== 'review') return;
        if (!effAttemptId) return;
        let fails = 0;
        let alive = true;
        const beat = async () => {
            try {
                const res = await acquire();
                if (!alive) return;
                if (res.status === 409) { setIsDuplicate(true); return; }
                if (res.ok) {
                    fails = 0;
                    setIsDuplicate(false);
                    setIsOffline(false);
                    // flush offline queue
                    try {
                        const q = localStorage.getItem(queueKey);
                        if (q) {
                            const ans = JSON.parse(q);
                            if (Object.keys(ans).length) {
                                fetch(`${API_URL}/api/${config.slug}/save-progress${effAttemptId ? `?attempt_id=${encodeURIComponent(effAttemptId)}` : ''}`, {
                                    method: 'POST', credentials: 'include', headers: { 'Content-Type': 'application/json' },
                                    body: JSON.stringify({ attempt_id: effAttemptId, tab_id: tabIdRef.current, answers: ans }),
                                }).then((r) => { if (r.ok) { localStorage.removeItem(queueKey); setQueuedCount(0); } }).catch(() => {});
                            }
                        }
                    } catch { /* noop */ }
                }
            } catch {
                if (!alive) return;
                fails += 1;
                if (fails >= 3) setIsOffline(true);
            }
        };
        beat();
        const iv = setInterval(beat, 10000);

        const release = () => {
            try {
                const blob = new Blob([JSON.stringify({ attempt_id: effAttemptId, tab_id: tabIdRef.current })], { type: 'application/json' });
                navigator.sendBeacon(`${API_URL}/api/${config.slug}/tab-release`, blob);
            } catch { /* noop */ }
        };
        window.addEventListener('pagehide', release);
        window.addEventListener('beforeunload', release);
        return () => {
            alive = false;
            clearInterval(iv);
            window.removeEventListener('pagehide', release);
            window.removeEventListener('beforeunload', release);
        };
    }, [stage, acquire, config.slug, effAttemptId, queueKey]);

    /* ----------------------------- timer ------------------------------ */

    // submitExam changes identity on every answer — depending on it here used
    // to clear and restart the interval on each click, letting the timer drift.
    const submitExamRef = useRef(submitExam);
    useEffect(() => { submitExamRef.current = submitExam; }, [submitExam]);

    useEffect(() => {
        if (stage !== 'exam' && stage !== 'review') return;
        const iv = setInterval(() => {
            setSecondsLeft((prev) => (prev <= 1 ? 0 : prev - 1));
        }, 1000);
        return () => clearInterval(iv);
    }, [stage]);

    // Auto-submit is an effect on reaching zero, never a side effect inside a
    // state updater (StrictMode can double-invoke updaters).
    const autoSubmittedRef = useRef(false);
    useEffect(() => {
        if ((stage === 'exam' || stage === 'review') && secondsLeft === 0 && !autoSubmittedRef.current) {
            autoSubmittedRef.current = true;
            submitExamRef.current(true);
        }
    }, [secondsLeft, stage]);

    /* --------------------------- proctoring --------------------------- */

    useEffect(() => {
        if (stage !== 'exam' && stage !== 'review') return;
        graceRef.current = true;
        const graceTimer = setTimeout(() => { graceRef.current = false; }, GRACE_MS);

        const onFs = () => {
            const inFs = !!document.fullscreenElement;
            setIsFullscreen(inFs);
            if (inFs) {
                setFsError('');
                try { (navigator as any).keyboard?.lock?.(['Escape', 'MetaLeft', 'MetaRight', 'ContextMenu'])?.catch?.(() => {}); } catch { /* noop */ }
            } else {
                try { (navigator as any).keyboard?.unlock?.(); } catch { /* noop */ }
                if (!graceRef.current) logViolation('FULLSCREEN_EXIT', 'Student left fullscreen');
            }
        };
        const onVis = () => { if (document.hidden) logViolation('TAB_SWITCH', 'Tab hidden during exam'); };
        // Blur fires for innocent focus thieves too — OS screenshot dialogs,
        // browser permission prompts, notification clicks. Count it only if
        // the window stays unfocused (the student actually left); a quick
        // refocus cancels the violation.
        let blurTimer: ReturnType<typeof setTimeout> | null = null;
        const onBlur = () => {
            if (blurTimer) clearTimeout(blurTimer);
            blurTimer = setTimeout(() => {
                if (!document.hasFocus()) logViolation('WINDOW_BLUR', 'Window lost focus');
            }, 2000);
        };
        const onFocus = () => { if (blurTimer) { clearTimeout(blurTimer); blurTimer = null; } };
        const onCtx = (e: MouseEvent) => { e.preventDefault(); logViolation('CONTEXT_MENU', 'Right-click blocked'); };
        const onClip = (e: ClipboardEvent) => {
            e.preventDefault();
            logViolation('COPY_PASTE', `${e.type} blocked`);
        };
        const onKey = (e: KeyboardEvent) => {
            if (e.key.startsWith('AudioVolume') || e.key.startsWith('Media')) return;
            const k = e.key.toLowerCase();
            const combo = e.ctrlKey || e.metaKey;
            if (e.key === 'Escape') {
                e.preventDefault();
                if (!document.fullscreenElement) document.documentElement.requestFullscreen?.().catch(() => {});
                return;
            }
            if (['f5', 'f12'].includes(k)) {
                e.preventDefault();
                if (k === 'f12') logViolation('DEV_TOOLS_OPEN', 'F12 blocked');
                return;
            }
            if (combo && ['r', 'w', 't', 'n', 'u', 'p', 's', 'o', 'q'].includes(k)) {
                e.preventDefault();
                logViolation('RESTRICTED_KEY', `Ctrl/Cmd+${k.toUpperCase()} blocked`);
                return;
            }
            if (combo && e.shiftKey && ['i', 'j', 'c'].includes(k)) {
                e.preventDefault();
                logViolation('DEV_TOOLS_OPEN', `Ctrl+Shift+${k.toUpperCase()} blocked`);
                return;
            }
            if (e.key === 'PrintScreen' || (combo && e.shiftKey && k === 's')) {
                e.preventDefault();
                logViolation('SCREENSHOT_ATTEMPT', 'Screenshot blocked');
                return;
            }
            if (combo && ['c', 'v', 'x'].includes(k)) {
                e.preventDefault();
                logViolation('COPY_PASTE', `Ctrl/Cmd+${k.toUpperCase()} blocked`);
            }
        };
        const onBeforeUnload = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = ''; };
        window.history.pushState(null, '', window.location.href);
        const onPopState = () => { window.history.pushState(null, '', window.location.href); };

        document.addEventListener('fullscreenchange', onFs);
        // Sync immediately: fullscreen may already be active from "Begin Test"
        // before this listener existed, in which case no event will fire.
        onFs();
        document.addEventListener('visibilitychange', onVis);
        window.addEventListener('blur', onBlur);
        window.addEventListener('focus', onFocus);
        document.addEventListener('contextmenu', onCtx);
        document.addEventListener('copy', onClip);
        document.addEventListener('paste', onClip);
        document.addEventListener('cut', onClip);
        window.addEventListener('keydown', onKey, true);
        window.addEventListener('beforeunload', onBeforeUnload);
        window.addEventListener('popstate', onPopState);

        return () => {
            clearTimeout(graceTimer);
            document.removeEventListener('fullscreenchange', onFs);
            document.removeEventListener('visibilitychange', onVis);
            window.removeEventListener('blur', onBlur);
            window.removeEventListener('focus', onFocus);
            if (blurTimer) clearTimeout(blurTimer);
            document.removeEventListener('contextmenu', onCtx);
            document.removeEventListener('copy', onClip);
            document.removeEventListener('paste', onClip);
            document.removeEventListener('cut', onClip);
            window.removeEventListener('keydown', onKey, true);
            window.removeEventListener('beforeunload', onBeforeUnload);
            window.removeEventListener('popstate', onPopState);
            try { (navigator as any).keyboard?.unlock?.(); } catch { /* noop */ }
        };
    }, [stage, logViolation]);

    // Mark current question visited for the navigator legend.
    useEffect(() => {
        const q = questions[currentIdx];
        if (q) setVisited((v) => (v[q.question_id] ? v : { ...v, [q.question_id]: true }));
    }, [currentIdx, questions]);

    /* ----------------------------- views ------------------------------ */

    if ((stage === 'loading' || isLoading) && submitError) {
        return (
            <div style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', background: PEARL, padding: 24 }}>
                <div style={{ maxWidth: 520, width: '100%', background: 'white', borderRadius: 16, padding: '36px 32px', textAlign: 'center', boxShadow: '0 10px 40px rgba(154,49,151,0.12)' }}>
                    <div style={{ fontSize: 34, marginBottom: 8 }}>!</div>
                    <h1 style={{ fontSize: 22, fontWeight: 800, color: INK, margin: '0 0 8px' }}>Could not load the test</h1>
                    <p style={{ fontSize: 14, color: MUTED, margin: '0 0 22px' }}>{submitError}</p>
                    <button onClick={() => router.replace(`/student/test?test=${config.slug}&mode=take`)}
                        style={{ padding: '12px 24px', borderRadius: 10, border: 'none', background: GRADIENT, color: 'white', fontWeight: 700, cursor: 'pointer' }}>
                        Back to test list
                    </button>
                </div>
            </div>
        );
    }

    if (stage === 'loading' || stage === 'submitting' || isLoading) {
        const message = stage === 'submitting' ? 'Submitting your answers…' : `Loading ${config.title}…`;
        return <LoadingScreen label={message} />;
    }

    if (stage === 'terminated') {
        return (
            <div style={{ minHeight: '100vh', display: 'flex', alignItems: 'center', justifyContent: 'center', background: PEARL, padding: 24 }}>
                <div style={{ maxWidth: 520, textAlign: 'center', background: 'white', borderRadius: 16, padding: '40px 32px', boxShadow: '0 10px 40px rgba(154,49,151,0.12)' }}>
                    <div style={{ width: 64, height: 64, borderRadius: '50%', background: '#fee2e2', color: '#b91c1c', display: 'flex', alignItems: 'center', justifyContent: 'center', fontSize: 30, margin: '0 auto 16px' }}>!</div>
                    <h1 style={{ fontSize: 22, fontWeight: 800, color: INK, margin: '0 0 8px' }}>Test Terminated</h1>
                    <p style={{ fontSize: 14, color: MUTED, margin: '0 0 6px' }}>
                        You reached the maximum of {MAX_VIOLATIONS} integrity violations. The test has been submitted automatically with the answers recorded so far.
                    </p>
                    <p style={{ fontSize: 12, color: MUTED, margin: 0 }}>Redirecting to your report…</p>
                </div>
            </div>
        );
    }

    if (stage === 'instructions') {
        return (
            <div style={{ minHeight: '100vh', background: PEARL, padding: '40px 16px' }}>
                <div style={{ maxWidth: 780, margin: '0 auto', background: 'white', borderRadius: 18, overflow: 'hidden', boxShadow: '0 10px 40px rgba(154,49,151,0.10)' }}>
                    <div style={{ background: GRADIENT, color: 'white', padding: '26px 32px' }}>
                        <div style={{ fontSize: 11, textTransform: 'uppercase', letterSpacing: 2, opacity: 0.85 }}>TRU Assessment Portal</div>
                        <h1 style={{ fontSize: 26, fontWeight: 800, margin: '6px 0 4px' }}>{config.title}</h1>
                        <p style={{ fontSize: 14, opacity: 0.9, margin: 0 }}>{config.subtitle}</p>
                    </div>
                    <div style={{ padding: '28px 32px' }}>
                        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 12, marginBottom: 24 }}>
                            {[
                                { label: 'Questions', value: String(questions.length || config.totalQuestions) },
                                { label: 'Time Limit', value: `${config.durationMins} mins` },
                                { label: 'Mode', value: 'Timed · Locked' },
                            ].map((m) => (
                                <div key={m.label} style={{ background: PURPLE_LIGHT, border: `1px solid ${LINE}`, padding: 14, borderRadius: 12 }}>
                                    <div style={{ fontSize: 11, color: MUTED, fontWeight: 700, textTransform: 'uppercase' }}>{m.label}</div>
                                    <div style={{ fontSize: 20, fontWeight: 800, color: PURPLE }}>{m.value}</div>
                                </div>
                            ))}
                        </div>
                        <h3 style={{ fontSize: 15, fontWeight: 700, color: INK, marginBottom: 10 }}>Before you begin</h3>
                        <ul style={{ fontSize: 14, color: '#3f4653', lineHeight: 1.9, paddingLeft: 20, marginBottom: 24 }}>
                            <li>The test runs in <strong>fullscreen</strong>. You cannot start or continue without it.</li>
                            <li>The server timer starts immediately and cannot be paused or reset.</li>
                            <li>Leaving fullscreen, switching tabs, copy/paste or right-click each count as a <strong>violation</strong>.</li>
                            <li><strong>{MAX_VIOLATIONS} violations terminate the test</strong> and submit your answers automatically.</li>
                        </ul>
                        {submitError && (
                            <div style={{ marginBottom: 16, background: '#fef3c7', border: '1px solid #f59e0b', color: '#92400e', borderRadius: 10, padding: '11px 14px', fontSize: 13, fontWeight: 600 }}>
                                {submitError}
                            </div>
                        )}
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                            <button onClick={() => { setSubmitError(''); router.replace(`/student/test?test=${config.slug}&mode=take`); }} style={{ padding: '12px 20px', borderRadius: 10, border: `1px solid ${LINE}`, background: 'white', color: '#5b6270', fontWeight: 600, cursor: 'pointer' }}>← Return to Dashboard</button>
                            <button onClick={startExam} style={{ padding: '14px 34px', borderRadius: 10, border: 'none', background: GRADIENT, color: 'white', fontSize: 15, fontWeight: 700, cursor: 'pointer', boxShadow: '0 6px 18px rgba(154,49,151,0.25)' }}>Begin Test →</button>
                        </div>
                    </div>
                </div>
            </div>
        );
    }

    const q = questions[currentIdx];
    const answeredCount = Object.keys(answers).length;
    const isFlagged = q ? !!flagged[q.question_id] : false;
    const selectedVal = q ? answers[q.question_id] : undefined;
    const unseen = questions.filter((item) => !answers[item.question_id] && !visited[item.question_id]).length;

    const selectOption = (optIdx: number) => {
        if (!q) return;
        const val = optIdx + config.optionBase;
        const next = { ...answers, [q.question_id]: val };
        setAnswers(next);
        debouncedSave(next);
    };

    // Explicit testing helper: fill every question with a random valid option.
    // It saves immediately, so a strict 70/70 MBTI attempt can be submitted.
    const randomFill = () => {
        const next: Record<number, number> = {};
        for (const item of questions) {
            next[item.question_id] = Math.floor(Math.random() * item.options.length) + config.optionBase;
        }
        setAnswers(next);
        const visited: Record<number, boolean> = {};
        for (const item of questions) visited[item.question_id] = true;
        setVisited(visited);
        setShowIncomplete(false);
        setIntegrityMsg('Random Fill completed all questions. Review your answers before submitting.');
        void saveProgress(next);
    };

    const navButton = (item: Question, idx: number) => {
        const ans = answers[item.question_id] !== undefined;
        const fl = !!flagged[item.question_id];
        const cur = idx === currentIdx;
        const bg = fl ? '#fef3c7' : ans ? PURPLE : 'white';
        const col = fl ? '#92400e' : ans ? 'white' : INK;
        return (
            <button key={item.question_id} onClick={() => { setCurrentIdx(idx); setStage('exam'); setNavOpen(false); }}
                style={{ height: 38, borderRadius: 8, border: cur ? `2px solid ${PURPLE}` : `1px solid ${LINE}`, background: bg, color: col, fontWeight: 700, fontSize: 12, cursor: 'pointer' }}>
                {idx + 1}
            </button>
        );
    };

    return (
        <div style={{ minHeight: '100vh', background: PEARL, userSelect: 'text', display: 'flex', flexDirection: 'column' }}>
            {/* Fullscreen gate — blocks the whole exam until fullscreen is on */}
            {!isFullscreen && !submitting && (stage === 'exam' || stage === 'review') && (
                <div style={{ position: 'fixed', inset: 0, zIndex: 100, background: '#1a101a', display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 24 }}>
                    <div style={{ maxWidth: 460, width: '100%', background: 'white', borderRadius: 16, padding: '32px 28px', textAlign: 'center', boxShadow: '0 20px 60px rgba(0,0,0,0.3)' }}>
                        <div style={{ fontSize: 34, marginBottom: 8 }}>⛶</div>
                        <h2 style={{ fontSize: 20, fontWeight: 800, color: INK, margin: '0 0 8px' }}>Fullscreen is required</h2>
                        <p style={{ fontSize: 14, color: MUTED, margin: '0 0 20px' }}>
                            This test must run in fullscreen. The timer keeps running while this message is shown.
                        </p>
                        <button onClick={() => { setFsError(''); enterFullscreen(); }}
                            style={{ padding: '13px 30px', borderRadius: 10, border: 'none', background: GRADIENT, color: 'white', fontSize: 15, fontWeight: 700, cursor: 'pointer' }}>
                            Enter Fullscreen
                        </button>
                        {fsError && (
                            <p style={{ fontSize: 13, color: '#b45309', margin: '14px 0 0', background: '#fef3c7', borderRadius: 8, padding: '10px 12px' }}>
                                {fsError}
                            </p>
                        )}
                    </div>
                </div>
            )}

            {/* Incomplete MBTI gate — no native alert, no API call */}
            {showIncomplete && (
                <div style={{ position: 'fixed', inset: 0, zIndex: 125, background: 'rgba(26,16,26,0.55)', display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 24 }}>
                    <div style={{ maxWidth: 460, width: '100%', background: 'white', borderRadius: 16, padding: '30px 28px', textAlign: 'center', boxShadow: '0 20px 60px rgba(0,0,0,0.3)' }}>
                        <div style={{ fontSize: 32, marginBottom: 8 }}>📝</div>
                        <h2 style={{ fontSize: 19, fontWeight: 800, color: INK, margin: '0 0 8px' }}>Incomplete test</h2>
                        <p style={{ fontSize: 14, color: MUTED, margin: '0 0 8px' }}>
                            You answered <strong>{Object.keys(answers).length} of {questions.length}</strong> questions. Answer all {questions.length} questions to get your {config.slug === 'mbti' ? 'personality type' : 'complete report'}.
                        </p>
                        <p style={{ fontSize: 13, color: MUTED, margin: '0 0 22px' }}>Your answers are saved. You can continue the test.</p>
                        <button onClick={() => setShowIncomplete(false)}
                            style={{ padding: '12px 28px', borderRadius: 10, border: 'none', background: GRADIENT, color: 'white', fontSize: 14, fontWeight: 700, cursor: 'pointer' }}>
                            Continue Test
                        </button>
                    </div>
                </div>
            )}

            {/* In-app error dialog — replaces every native alert() */}
            {submitError && (
                <div style={{ position: 'fixed', inset: 0, zIndex: 130, background: 'rgba(26,16,26,0.55)', display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 24 }}>
                    <div style={{ maxWidth: 460, width: '100%', background: 'white', borderRadius: 16, padding: '30px 28px', textAlign: 'center', boxShadow: '0 20px 60px rgba(0,0,0,0.3)' }}>
                        <div style={{ fontSize: 32, marginBottom: 8 }}>!</div>
                        <h2 style={{ fontSize: 19, fontWeight: 800, color: INK, margin: '0 0 8px' }}>Action needed</h2>
                        <p style={{ fontSize: 14, color: MUTED, margin: '0 0 22px' }}>{submitError}</p>
                        <button onClick={() => setSubmitError('')}
                            style={{ padding: '12px 28px', borderRadius: 10, border: 'none', background: GRADIENT, color: 'white', fontSize: 14, fontWeight: 700, cursor: 'pointer' }}>
                            OK
                        </button>
                    </div>
                </div>
            )}

            {/* Duplicate tab gate */}
            {/* Submit confirmation popup */}
            {showSubmitConfirm && (
                <div style={{ position: 'fixed', inset: 0, zIndex: 120, background: 'rgba(26,16,26,0.55)', display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 24 }}>
                    <div style={{ maxWidth: 440, width: '100%', background: 'white', borderRadius: 16, padding: '30px 28px', textAlign: 'center', boxShadow: '0 20px 60px rgba(0,0,0,0.3)' }}>
                        <div style={{ fontSize: 32, marginBottom: 8 }}>📝</div>
                        <h2 style={{ fontSize: 19, fontWeight: 800, color: INK, margin: '0 0 8px' }}>Submit your test?</h2>
                        <p style={{ fontSize: 14, color: MUTED, margin: '0 0 22px' }}>
                            You have answered <strong>{Object.keys(answers).length} of {questions.length}</strong> questions.
                            {config.slug === 'mbti'
                                ? ' Submit your completed personality test? No answers are marked wrong.'
                                : ' Unanswered questions will be scored as wrong.'} This cannot be undone.
                        </p>
                        <div style={{ display: 'flex', gap: 10, justifyContent: 'center' }}>
                            <button onClick={() => setShowSubmitConfirm(false)}
                                style={{ padding: '12px 24px', borderRadius: 10, border: `1px solid ${LINE}`, background: 'white', color: '#5b6270', fontSize: 14, fontWeight: 700, cursor: 'pointer' }}>
                                Continue Test
                            </button>
                            <button onClick={() => { setShowSubmitConfirm(false); submitExam(false); }}
                                style={{ padding: '12px 24px', borderRadius: 10, border: 'none', background: GRADIENT, color: 'white', fontSize: 14, fontWeight: 700, cursor: 'pointer' }}>
                                Submit Anyway
                            </button>
                        </div>
                    </div>
                </div>
            )}

            {isDuplicate && (
                <div style={{ position: 'fixed', inset: 0, zIndex: 110, background: 'rgba(26,16,26,0.72)', display: 'flex', alignItems: 'center', justifyContent: 'center', padding: 24 }}>
                    <div style={{ maxWidth: 460, width: '100%', background: 'white', borderRadius: 16, padding: '32px 28px', textAlign: 'center', boxShadow: '0 20px 60px rgba(0,0,0,0.3)' }}>
                        <div style={{ fontSize: 34, marginBottom: 8 }}>🗔</div>
                        <h2 style={{ fontSize: 20, fontWeight: 800, color: INK, margin: '0 0 8px' }}>Exam open in another tab</h2>
                        <p style={{ fontSize: 14, color: MUTED, margin: '0 0 20px' }}>
                            This test is already active in a different tab or window. The timer keeps running.
                        </p>
                        <button onClick={() => acquire(true).then((r) => { if (r.ok) setIsDuplicate(false); }).catch(() => setSubmitError("Could not reach the service. Please check your connection and try again."))}
                            style={{ padding: '13px 30px', borderRadius: 10, border: 'none', background: GRADIENT, color: 'white', fontSize: 15, fontWeight: 700, cursor: 'pointer' }}>
                            Take over in this tab
                        </button>
                    </div>
                </div>
            )}

            {/* Offline banner */}
            {isOffline && (
                <div style={{ position: 'fixed', top: 0, left: 0, right: 0, zIndex: 105, background: '#7f1d1d', color: 'white', padding: '8px 16px', fontSize: 13, fontWeight: 600, textAlign: 'center' }}>
                    Connection lost — answers are being saved locally{queuedCount ? ` (${queuedCount} queued)` : ''} and will sync when you're back online.
                </div>
            )}

            {/* Header */}
            <header style={{ background: 'white', borderBottom: `1px solid ${LINE}`, padding: '12px 22px', display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 12 }}>
                <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
                    <button onClick={() => setNavOpen((v) => !v)} title="Question navigator"
                        style={{ padding: '8px 12px', borderRadius: 8, border: `1px solid ${LINE}`, background: navOpen ? PURPLE_LIGHT : 'white', color: PURPLE, fontWeight: 700, cursor: 'pointer', fontSize: 13 }}>
                        ☰ Navigator
                    </button>
                    <div>
                        <div style={{ fontSize: 15, fontWeight: 800, color: PURPLE }}>{config.title}</div>
                        <div style={{ fontSize: 12, color: MUTED }}>Question {currentIdx + 1} of {questions.length} · Answered {answeredCount}/{questions.length}</div>
                    </div>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                    <div style={{ border: `1px solid ${secondsLeft < 120 ? '#dc2626' : PURPLE}`, color: secondsLeft < 120 ? '#dc2626' : PURPLE, padding: '6px 14px', borderRadius: 8, fontFamily: 'monospace', fontSize: 16, fontWeight: 800, background: 'white' }}>
                        ⏱ {fmtClock(secondsLeft)}
                    </div>
                    <div style={{ fontSize: 12, fontWeight: 700, color: violations > 0 ? '#b45309' : MUTED, background: violations > 0 ? '#fef3c7' : '#f6f1e9', padding: '6px 12px', borderRadius: 8 }}>
                        Strikes {violations}/{MAX_VIOLATIONS}
                    </div>
                    {q && (
                        <button onClick={() => setFlagged((p) => ({ ...p, [q.question_id]: !p[q.question_id] }))}
                            style={{ padding: '8px 12px', borderRadius: 8, border: `1px solid ${isFlagged ? '#f59e0b' : LINE}`, background: isFlagged ? '#fef3c7' : 'white', color: isFlagged ? '#92400e' : '#5b6270', fontSize: 12, fontWeight: 700, cursor: 'pointer' }}>
                            {isFlagged ? '★ Marked' : '☆ Mark'}
                        </button>
                    )}
                    <button onClick={randomFill} title="Testing helper: fill every question with a random option"
                        style={{ padding: '8px 12px', borderRadius: 8, border: `1px solid ${LINE}`, background: 'white', color: PURPLE, fontSize: 12, fontWeight: 700, cursor: 'pointer' }}>
                        🎲 Random Fill
                    </button>
                    <button onClick={() => setStage(stage === 'review' ? 'exam' : 'review')}
                        style={{ padding: '8px 12px', borderRadius: 8, border: `1px solid ${LINE}`, background: 'white', color: PURPLE, fontSize: 12, fontWeight: 700, cursor: 'pointer' }}>
                        Review ({answeredCount}/{questions.length})
                    </button>
                    <button onClick={requestSubmit} disabled={submitting}
                        style={{ padding: '8px 18px', borderRadius: 8, border: 'none', background: GRADIENT, color: 'white', fontSize: 12, fontWeight: 700, cursor: 'pointer' }}>
                        {submitting ? 'Submitting…' : 'Submit'}
                    </button>
                </div>
            </header>

            {integrityMsg && (
                <div style={{ background: '#fef3c7', borderBottom: '1px solid #f59e0b', padding: '7px 22px', fontSize: 12, color: '#92400e', fontWeight: 600 }}>
                    {integrityMsg}
                </div>
            )}

            <div style={{ flex: 1, display: 'flex', minHeight: 0, pointerEvents: isDuplicate || !isFullscreen ? 'none' : 'auto', opacity: isDuplicate ? 0.4 : 1, visibility: isFullscreen ? 'visible' : 'hidden' }}>
                {/* Left navigator drawer */}
                {navOpen && (
                    <aside style={{ width: 268, background: 'white', borderRight: `1px solid ${LINE}`, padding: 18, overflowY: 'auto' }}>
                        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 12 }}>
                            <div style={{ fontSize: 13, fontWeight: 800, color: INK }}>Question Navigator</div>
                            <button onClick={() => setNavOpen(false)} style={{ border: 'none', background: 'transparent', color: MUTED, fontSize: 18, cursor: 'pointer' }}>×</button>
                        </div>
                        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, 1fr)', gap: 8 }}>
                            {questions.map((item, idx) => navButton(item, idx))}
                        </div>
                        <div style={{ marginTop: 16, fontSize: 11, color: MUTED, display: 'grid', gap: 7 }}>
                            <div><span style={{ display: 'inline-block', width: 10, height: 10, background: PURPLE, borderRadius: 2, marginRight: 6 }} />Answered ({answeredCount})</div>
                            <div><span style={{ display: 'inline-block', width: 10, height: 10, background: '#fef3c7', border: '1px solid #f59e0b', borderRadius: 2, marginRight: 6 }} />Marked ({Object.values(flagged).filter(Boolean).length})</div>
                            <div><span style={{ display: 'inline-block', width: 10, height: 10, background: 'white', border: `1px solid ${LINE}`, borderRadius: 2, marginRight: 6 }} />Unseen ({unseen})</div>
                        </div>
                    </aside>
                )}

                {/* Main */}
                <main style={{ flex: 1, overflowY: 'auto', padding: '32px 40px' }}>
                    {stage === 'review' ? (
                        <div style={{ maxWidth: 860, margin: '0 auto' }}>
                            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 18 }}>
                                <h2 style={{ fontSize: 20, fontWeight: 800, color: INK, margin: 0 }}>Review your answers</h2>
                                <div style={{ display: 'flex', gap: 10 }}>
                                    <button onClick={() => setStage('exam')} style={{ padding: '9px 16px', borderRadius: 8, border: `1px solid ${LINE}`, background: 'white', fontWeight: 600, color: '#5b6270', cursor: 'pointer' }}>Back to Question</button>
                                    <button onClick={requestSubmit} disabled={submitting} style={{ padding: '9px 18px', borderRadius: 8, border: 'none', background: GRADIENT, color: 'white', fontWeight: 700, cursor: 'pointer' }}>{submitting ? 'Submitting…' : 'Submit Test'}</button>
                                </div>
                            </div>
                            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(96px, 1fr))', gap: 10 }}>
                                {questions.map((item, idx) => {
                                    const ans = answers[item.question_id] !== undefined;
                                    const fl = !!flagged[item.question_id];
                                    return (
                                        <button key={item.question_id} onClick={() => { setCurrentIdx(idx); setStage('exam'); }}
                                            style={{ padding: '12px 8px', borderRadius: 10, border: `2px solid ${fl ? '#f59e0b' : ans ? PURPLE : LINE}`, background: 'white', cursor: 'pointer', fontWeight: 700, fontSize: 13, color: INK }}>
                                            <div>Q{idx + 1} {fl ? '★' : ''}</div>
                                            <div style={{ fontSize: 10, fontWeight: 600, color: ans ? PURPLE : '#94a3b8' }}>{ans ? 'Answered' : 'Skipped'}</div>
                                        </button>
                                    );
                                })}
                            </div>
                        </div>
                    ) : (
                        <div style={{ maxWidth: 820 }}>
                            {q && (
                                <>
                                    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 10 }}>
                                        <span style={{ fontSize: 12, fontWeight: 800, color: PURPLE, textTransform: 'uppercase', letterSpacing: 1 }}>
                                            Question {currentIdx + 1} of {questions.length}{q.category ? ` · ${q.category}` : ''}
                                        </span>
                                        {isFlagged && <span style={{ fontSize: 12, fontWeight: 700, color: '#b45309' }}>★ Marked for review</span>}
                                    </div>
                                    <h2 style={{ fontSize: 21, fontWeight: 700, color: INK, lineHeight: 1.5, margin: '0 0 26px' }}>{q.question}</h2>
                                    <div>
                                        {q.options.map((opt, oi) => {
                                            const val = oi + config.optionBase;
                                            const active = selectedVal === val;
                                            return (
                                                <button key={oi} onClick={() => selectOption(oi)}
                                                    style={{ display: 'flex', alignItems: 'center', gap: 14, width: '100%', padding: '14px 16px', marginBottom: 10, border: `1px solid ${active ? PURPLE : LINE}`, borderRadius: 10, background: active ? PURPLE_LIGHT : 'white', boxShadow: '0 1px 3px rgba(26,16,26,0.05)', textAlign: 'left', cursor: 'pointer' }}>
                                                    <span style={{ width: 30, height: 30, borderRadius: '50%', display: 'inline-flex', alignItems: 'center', justifyContent: 'center', fontWeight: 800, fontSize: 13, background: active ? PURPLE : 'white', color: active ? 'white' : '#5b6270', border: active ? 'none' : `1px solid ${LINE}`, flexShrink: 0 }}>
                                                        {String.fromCharCode(65 + oi)}
                                                    </span>
                                                    <span style={{ fontSize: 15, color: INK, fontWeight: active ? 700 : 400 }}>{opt}</span>
                                                </button>
                                            );
                                        })}
                                    </div>
                                </>
                            )}

                            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginTop: 34, paddingTop: 18, borderTop: `1px solid ${LINE}` }}>
                                <button onClick={() => setCurrentIdx((i) => Math.max(0, i - 1))} disabled={currentIdx === 0}
                                    style={{ padding: '10px 20px', borderRadius: 8, border: `1px solid ${LINE}`, background: 'white', color: currentIdx === 0 ? '#b8b8b8' : '#5b6270', fontWeight: 600, cursor: currentIdx === 0 ? 'not-allowed' : 'pointer' }}>
                                    ← Previous
                                </button>
                                <div style={{ display: 'flex', gap: 10 }}>
                                    {currentIdx < questions.length - 1 && (
                                        <button onClick={() => setCurrentIdx((i) => Math.min(questions.length - 1, i + 1))}
                                            style={{ padding: '10px 26px', borderRadius: 8, border: 'none', background: GRADIENT, color: 'white', fontWeight: 700, cursor: 'pointer' }}>
                                            Save & Continue →
                                        </button>
                                    )}

                                </div>
                            </div>
                        </div>
                    )}
                </main>
            </div>
        </div>
    );
}

function labelFor(type: string): string {
    switch (type) {
        case 'FULLSCREEN_EXIT': return 'fullscreen exited';
        case 'TAB_SWITCH': return 'tab switched';
        case 'WINDOW_BLUR': return 'window lost focus';
        case 'COPY_PASTE': return 'copy / paste blocked';
        case 'CONTEXT_MENU': return 'right-click blocked';
        case 'DEV_TOOLS_OPEN': return 'developer tools blocked';
        case 'SCREENSHOT_ATTEMPT': return 'screenshot blocked';
        case 'RESTRICTED_KEY': return 'shortcut blocked';
        default: return 'integrity violation';
    }
}
