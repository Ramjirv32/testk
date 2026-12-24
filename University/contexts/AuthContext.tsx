'use client';

import React, { createContext, useContext, useState, useEffect, useCallback } from 'react';
import { useRouter } from 'next/navigation';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { clearStashedReturnTo, getReturnToFromLocation, readStashedReturnTo } from '@/lib/crossApp';

interface User {
    id: string;
    name: string;
    email: string;
    role: string;
    adminType?: 'super_admin' | 'gre_training_admin' | 'test_training_admin' | string;
    platformAccess?: {
        gre?: boolean;
        testTraining?: boolean;
    };
    permissions?: {
        storageManagement?: boolean;
    };
    isActive?: boolean;
    is_verified?: boolean;
    requirePasswordReset?: boolean;
    created_at?: string;
    age?: number;
    student_type?: string;
}

interface AuthContextType {
    user: User | null;
    token: string | null;
    login: (email: string, password: string) => Promise<void>;
    signup: (name: string, email: string, password: string, dateOfBirth: string, country?: string, phone?: string, greAccess?: boolean, ieltsAccess?: boolean, toeflAccess?: boolean) => Promise<void>;
    logout: () => Promise<void>;
    isAdmin: () => boolean;
    canAccessAdmin: () => boolean;
    isSuperAdmin: () => boolean;
    isTestTrainingAdmin: () => boolean;
    isLoading: boolean;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

// The API session cookie (bos_jwt) belongs to the API domain and is never sent
// to the Next server. The route guard only needs a *presence* marker, so the
// frontend mirrors the login into this non-sensitive, first-party cookie.
const SESSION_MARKER = 'tru_session';

function markerSecureFlag(): string {
    // Secure cookies are required in production (HTTPS) but would be dropped on
    // a plain-HTTP dev origin; localhost is treated as secure by browsers, yet
    // keeping the flag conditional avoids surprises on 127.0.0.1/LAN hosts.
    return typeof window !== 'undefined' && window.location.protocol === 'https:' ? '; Secure' : '';
}

function setSessionMarker() {
    try {
        document.cookie = `${SESSION_MARKER}=1; Path=/; Max-Age=86400; SameSite=Lax${markerSecureFlag()}`;
    } catch {
        /* cookies unavailable */
    }
}

function clearSessionMarker() {
    try {
        document.cookie = `${SESSION_MARKER}=; Path=/; Max-Age=0; SameSite=Lax${markerSecureFlag()}`;
    } catch {
        /* cookies unavailable */
    }
}

export function AuthProvider({ children }: { children: React.ReactNode }) {
    const [user, setUser] = useState<User | null>(null);
    const [token, setToken] = useState<string | null>(null);
    const [isLoading, setIsLoading] = useState(true);
    const router = useRouter();

    useEffect(() => {
        // Restore session from the HttpOnly cookie. The cookie itself is not
        // readable by JavaScript; /me validates it and returns a fresh Bearer
        // token kept only in memory (never persisted to storage).
        let cancelled = false;
        (async () => {
            try {
                const controller = new AbortController();
                const timer = setTimeout(() => controller.abort(), 8000);
                let res: Response;
                try {
                    res = await fetch(`${API_URL}/api/auth/me`, {
                        credentials: 'include',
                        signal: controller.signal,
                    });
                } finally {
                    clearTimeout(timer);
                }
                if (!cancelled && res.ok) {
                    const data = await res.json().catch(() => ({}));
                    const u = data?.user;
                    if (u && typeof u === 'object') {
                        setSessionMarker();
                        setUser(u as User);
                        if (typeof data?.token === 'string' && data.token) {
                            setToken(data.token);
                        }
                        if ((u as User).requirePasswordReset && !window.location.pathname.startsWith('/change-password')) {
                            window.location.assign('/change-password');
                        }
                    }
                }
            } catch {
                // no active session — leave logged out
            } finally {
                if (!cancelled) setIsLoading(false);
            }
        })();
        return () => { cancelled = true; };
    }, []);

    const login = async (email: string, password: string) => {
        let response: Response;
        try {
            const controller = new AbortController();
            const timer = setTimeout(() => controller.abort(), 20000);
            try {
                response = await fetch(`${API_URL}/api/auth/login`, {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    credentials: 'include',
                    signal: controller.signal,
                    body: JSON.stringify({ email, password }),
                });
            } finally {
                clearTimeout(timer);
            }
        } catch {
            throw new Error('Could not reach the service. Please check your connection and try again.');
        }

        const body = await response.json().catch(() => ({}));
        const data = body && typeof body === 'object' ? body as Record<string, unknown> : {};
        if (!response.ok) {
            const serverMessage = typeof data.error === 'string' && data.error.trim() ? data.error : '';
            const err = new Error(serverMessage || (response.status === 401
                ? 'Invalid email or password. Please try again.'
                : safeApiErrorMessage(response.status)));
            // Carry the machine-readable server code so pages can branch on the
            // exact failure instead of guessing from message text.
            (err as Error & { code?: string }).code =
                typeof data.code === 'string' ? data.code : undefined;
            throw err;
        }

        if (typeof data.token !== 'string' || !data.user || typeof data.user !== 'object') {
            throw new Error('Login could not be completed. Please try again.');
        }

        const token = data.token;
        const user = data.user as User;
        if (user.role === 'admin' && user.adminType === 'gre_training_admin') {
            // The server has already issued the session cookie (bos_jwt). Clear it
            // before surfacing the error so the account is truly logged out — otherwise
            // /api/auth/me would silently re-authenticate on the next page load.
            clearSessionMarker();
            try {
                await fetch(`${API_URL}/api/auth/logout`, { method: 'POST', credentials: 'include' });
            } catch {
                // best-effort cookie clear; the error below still prevents in-memory login
            }
            throw new Error('This account uses the GRE Training panel. Please sign in through the GRE Learning Hub.');
        }

        if (user.role === 'admin' && user.isActive === false) {
            try {
                await fetch(`${API_URL}/api/auth/logout`, { method: 'POST', credentials: 'include' });
            } catch {
                // ignore
            }
            throw new Error('This account is inactive. Please contact an administrator.');
        }

        // Token stays in memory only — the HttpOnly cookie maintains the session.
        setSessionMarker();
        setToken(token);
        setUser(user);

        if (user.requirePasswordReset) {
            window.location.assign('/change-password');
            return;
        }

        // Users arriving from TRU Achievable (signup or login with returnTo)
        // are handed straight back to that app once authentication succeeds.
        const returnTo = getReturnToFromLocation() ?? readStashedReturnTo();
        if (returnTo) {
            clearStashedReturnTo();
            window.location.assign(returnTo);
            return;
        }

        // Navigation is left to the login pages: they do a full-page replace on
        // the `user` state. Client-side routing here could hang on chunks from
        // the previous deployment and leave the loader spinning.
    };

    const signup = async (name: string, email: string, password: string, dateOfBirth: string, country?: string, phone?: string, greAccess?: boolean, ieltsAccess?: boolean, toeflAccess?: boolean) => {
        let response: Response;
        try {
            response = await fetch(`${API_URL}/api/auth/signup`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    name,
                    email,
                    password,
                    date_of_birth: dateOfBirth,
                    country: country || '',
                    phone: phone || '',
                    gre_access: greAccess ?? true,
                    ielts_access: ieltsAccess ?? true,
                    toefl_access: toeflAccess ?? false,
                }),
            });
        } catch {
            throw new Error('Could not reach the service. Please check your connection and try again.');
        }

        if (!response.ok) {
            const body = await response.json().catch(() => ({}));
            const serverMessage = body && typeof body === 'object' && typeof (body as Record<string, unknown>).error === 'string'
                ? ((body as Record<string, unknown>).error as string)
                : '';
            throw new Error(serverMessage || safeApiErrorMessage(response.status));
        }
        return response.json().catch(() => ({}));
    };

    const clearClientState = () => {
        // Drop per-user client state so nothing leaks across sessions on a shared browser.
        setToken(null);
        setUser(null);
        if (typeof window !== 'undefined') {
            try {
                window.localStorage.removeItem('selectedFilters');
                window.sessionStorage.removeItem('previousPath');
            } catch {
                // storage may be unavailable (private mode / disabled) — ignore
            }
        }
    };

    const logout = async () => {
        // Clear the first-party marker immediately so the Next route guard does
        // not keep letting protected pages render while the API call finishes.
        clearSessionMarker();
        // Await the server cookie clear so a failed/slow request cannot leave the
        // session alive (which would re-authenticate via /api/auth/me on reload).
        try {
            await fetch(`${API_URL}/api/auth/logout`, { method: 'POST', credentials: 'include' });
        } catch {
            // even if the network call fails, drop local state below
        }
        clearClientState();
        // Hard navigation guarantees all in-memory state and effects are torn down.
        if (typeof window !== 'undefined') {
            window.location.assign('/');
        } else {
            router.push('/');
        }
    };

    // Stable identities: these sit in useEffect dependency arrays across the
    // admin pages, so a new function per render caused refetch storms.
    const isAdmin = useCallback(() => {
        return user?.role === 'admin';
    }, [user]);

    const isSuperAdmin = useCallback(() => {
        return user?.role === 'admin' && user.adminType === 'super_admin';
    }, [user]);

    const isTestTrainingAdmin = useCallback(() => {
        return user?.role === 'admin' &&
            user.adminType === 'test_training_admin' &&
            user.platformAccess?.testTraining === true;
    }, [user]);

    // Mirrors the Go AdminMiddleware isAdminPanelEligible(): role=admin AND active AND
    // (super_admin OR (test_training_admin AND platformAccess.testTraining)).
    const canAccessAdmin = useCallback(() => {
        if (user?.role !== 'admin') return false;
        if (user.isActive === false) return false;
        return isSuperAdmin() || isTestTrainingAdmin();
    }, [user, isSuperAdmin, isTestTrainingAdmin]);

    return (
        <AuthContext.Provider
            value={{
                user,
                token,
                login,
                signup,
                logout,
                isAdmin,
                canAccessAdmin,
                isSuperAdmin,
                isTestTrainingAdmin,
                isLoading,
            }}
        >
            {children}
        </AuthContext.Provider>
    );
}

export function useAuth() {
    const context = useContext(AuthContext);
    if (context === undefined) {
        throw new Error('useAuth must be used within an AuthProvider');
    }
    return context;
}
