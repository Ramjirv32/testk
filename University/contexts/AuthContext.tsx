'use client';

import React, { createContext, useContext, useState, useEffect } from 'react';
import { useRouter } from 'next/navigation';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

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
    is_verified: boolean;
    age?: number;
    student_type?: string;
}

interface AuthContextType {
    user: User | null;
    token: string | null;
    login: (email: string, password: string) => Promise<void>;
    signup: (name: string, email: string, password: string, dateOfBirth: string, country?: string, phone?: string, greAccess?: boolean, ieltsAccess?: boolean) => Promise<void>;
    logout: () => void;
    isAdmin: () => boolean;
    isLoading: boolean;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

export function AuthProvider({ children }: { children: React.ReactNode }) {
    const [user, setUser] = useState<User | null>(null);
    const [token, setToken] = useState<string | null>(null);
    const [isLoading, setIsLoading] = useState(true);
    const router = useRouter();

    useEffect(() => {
        const storedToken = localStorage.getItem('token');
        const storedUser = localStorage.getItem('user');

        if (storedToken && storedUser && storedUser !== 'undefined') {
            try {
                setToken(storedToken);
                setUser(JSON.parse(storedUser));
            } catch (error) {
                console.error('Error parsing stored user:', error);
                localStorage.removeItem('token');
                localStorage.removeItem('user');
            }
        }
        setIsLoading(false);
    }, []);

    const login = async (email: string, password: string) => {
        let response: Response;
        try {
            response = await fetch(`${API_URL}/api/auth/login`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ email, password }),
            });
        } catch {
            throw new Error('Could not reach the service. Please check your connection and try again.');
        }

        const body = await response.json().catch(() => ({}));
        const data = body && typeof body === 'object' ? body as Record<string, unknown> : {};
        if (!response.ok) {
            throw new Error(response.status === 401
                ? 'Invalid email or password. Please try again.'
                : safeApiErrorMessage(response.status));
        }

        if (typeof data.token !== 'string' || !data.user || typeof data.user !== 'object') {
            throw new Error('Login could not be completed. Please try again.');
        }

        const token = data.token;
        const user = data.user as User;
        if (user.role === 'admin' && user.adminType === 'gre_training_admin') {
            throw new Error('This account uses the GRE Training panel. Please sign in through the GRE Learning Hub.');
        }

        localStorage.setItem('token', token);
        localStorage.setItem('user', JSON.stringify(user));
        document.cookie = `bos_jwt=${token}; path=/; max-age=86400; SameSite=Lax`;
        setToken(token);
        setUser(user);

        if (user.role === 'admin') {
            router.push('/admin');
        } else {
            router.push('/user-dashboard');
        }
    };

    const signup = async (name: string, email: string, password: string, dateOfBirth: string, country?: string, phone?: string, greAccess?: boolean, ieltsAccess?: boolean) => {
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
                }),
            });
        } catch {
            throw new Error('Could not reach the service. Please check your connection and try again.');
        }

        if (!response.ok) throw new Error(safeApiErrorMessage(response.status));
        return response.json().catch(() => ({}));
    };

    const logout = () => {
        localStorage.removeItem('token');
        localStorage.removeItem('user');
        setToken(null);
        setUser(null);
        router.push('/');
    };

    const isAdmin = () => {
        return user?.role === 'admin';
    };

    return (
        <AuthContext.Provider
            value={{
                user,
                token,
                login,
                signup,
                logout,
                isAdmin,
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
