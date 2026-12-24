'use client';

import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { API_URL } from '@/lib/config';
import CountryPhoneInput from '@/components/CountryPhoneInput';

interface Profile {
    name?: string;
    email?: string;
    phone_no?: string;
    gender?: string;
    address?: string;
    city?: string;
    state?: string;
    pincode?: string;
    country?: { name?: string } | null;
    created_at?: string;
}

function fmt(value?: string) {
    if (!value) return 'N/A';
    const d = new Date(value);
    if (isNaN(d.getTime())) return value;
    return d.toLocaleString('en-US', {
        day: '2-digit', month: 'short', year: 'numeric',
        hour: 'numeric', minute: '2-digit', hour12: true,
    });
}

function keepCurrent(list: string[], current: string): string[] {
    if (!current || list.some((v) => v.toLowerCase() === current.toLowerCase())) return list;
    return [current, ...list];
}

export default function ProfilePage() {
    const [profile, setProfile] = useState<Profile | null>(null);
    const [loading, setLoading] = useState(true);
    const [editing, setEditing] = useState(false);
    const [saving, setSaving] = useState(false);
    const [deletePassword, setDeletePassword] = useState('');
    const [deleteConfirm, setDeleteConfirm] = useState('');
    const [notice, setNotice] = useState<string | null>(null);
    const [loadError, setLoadError] = useState<string | null>(null);
    const [countries, setCountries] = useState<string[]>([]);
    const [states, setStates] = useState<string[]>([]);
    const [cities, setCities] = useState<string[]>([]);
    const [geoCountry, setGeoCountry] = useState('');
    const [geoState, setGeoState] = useState('');
    const [geoCity, setGeoCity] = useState('');
    const [geoLoading, setGeoLoading] = useState(false);

    const load = useCallback(async () => {
        setLoading(true);
        setLoadError(null);
        try {
            const res = await fetch(`${API_URL}/api/profile`, { credentials: 'include' });
            if (res.ok) {
                const data = await res.json();
                setProfile(data?.profile ?? null);
            } else {
                const body = await res.json().catch(() => null);
                setLoadError(body?.error || 'We could not load your profile. Please try again.');
            }
        } catch {
            // Network failure must not silently render an empty all-N/A profile.
            setLoadError('Could not reach the service. Please check your connection and try again.');
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        void load();
    }, [load]);

    const fetchGeo = async (path: string, key: string): Promise<string[]> => {
        try {
            const res = await fetch(`${API_URL}${path}`, { credentials: 'include' });
            if (!res.ok) return [];
            const data = await res.json();
            return Array.isArray(data?.[key]) ? data[key] : [];
        } catch {
            return [];
        }
    };

    const openEditor = async () => {
        const country = profile?.country?.name || '';
        const state = profile?.state || '';
        const city = profile?.city || '';
        setGeoCountry(country);
        setGeoState(state);
        setGeoCity(city);
        setEditing(true);
        setNotice(null);
        setGeoLoading(true);
        try {
            if (countries.length === 0) {
                setCountries(await fetchGeo('/api/geo/countries', 'countries'));
            }
            if (country) {
                setStates(keepCurrent(await fetchGeo(`/api/geo/states?country=${encodeURIComponent(country)}`, 'states'), state));
            }
            if (country && state) {
                setCities(keepCurrent(await fetchGeo(
                    `/api/geo/cities?country=${encodeURIComponent(country)}&state=${encodeURIComponent(state)}`,
                    'cities'
                ), city));
            }
        } finally {
            setGeoLoading(false);
        }
    };

    const changeCountry = async (value: string) => {
        setGeoCountry(value);
        setGeoState('');
        setGeoCity('');
        setStates([]);
        setCities([]);
        if (!value) return;
        setGeoLoading(true);
        try {
            setStates(await fetchGeo(`/api/geo/states?country=${encodeURIComponent(value)}`, 'states'));
        } finally {
            setGeoLoading(false);
        }
    };

    const changeState = async (value: string) => {
        setGeoState(value);
        setGeoCity('');
        setCities([]);
        if (!value || !geoCountry) return;
        setGeoLoading(true);
        try {
            setCities(await fetchGeo(
                `/api/geo/cities?country=${encodeURIComponent(geoCountry)}&state=${encodeURIComponent(value)}`,
                'cities'
            ));
        } finally {
            setGeoLoading(false);
        }
    };

    const save = async (e: React.FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        const form = new FormData(e.currentTarget);
        setSaving(true);
        setNotice(null);
        try {
            const res = await fetch(`${API_URL}/api/profile`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(Object.fromEntries(form.entries())),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                setNotice(body?.error || 'Could not save your profile. Please try again.');
                return;
            }
            setNotice('Profile updated.');
            setEditing(false);
            await load();
        } catch {
            setNotice('Could not save your profile. Please try again.');
        } finally {
            setSaving(false);
        }
    };

    return (
        <div className="analytics-report">
            <div className="d-flex justify-content-between align-items-center mb-3">
                <h3 className="mb-0">User Profile</h3>
                <div className="d-flex gap-2">
                    <button type="button" className="btn btn-primary btn-sm" onClick={() => void openEditor()}>
                        Edit Profile
                    </button>
                    <Link href="/student" className="btn btn-outline-secondary btn-sm">Dashboard</Link>
                </div>
            </div>

            {notice && <div className="alert alert-info">{notice}</div>}

            <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                <div className="card-body">
                    {loading ? (
                        <div className="text-muted py-4 text-center">Loading profile…</div>
                    ) : loadError ? (
                        <div role="alert" className="alert alert-danger d-flex align-items-center justify-content-between flex-wrap gap-2">
                            <span>{loadError}</span>
                            <button className="btn btn-outline-danger btn-sm" onClick={() => void load()}>Try again</button>
                        </div>
                    ) : (
                        <div className="row g-3">
                            {[
                                ['Name', profile?.name],
                                ['Email', profile?.email],
                                ['Phone', profile?.phone_no],
                                ['Gender', profile?.gender],
                                ['Address', profile?.address],
                                ['City', profile?.city],
                                ['State', profile?.state],
                                ['Country', profile?.country?.name],
                                ['Pincode', profile?.pincode],
                                ['Created At', fmt(profile?.created_at)],
                            ].map(([label, value]) => (
                                <div className="col-md-6" key={label as string}>
                                    <div className="text-muted" style={{ fontSize: 12, textTransform: 'uppercase', letterSpacing: 0.4 }}>
                                        {label}
                                    </div>
                                    <div className="fw-semibold">{(value as string) || 'N/A'}</div>
                                </div>
                            ))}
                        </div>
                    )}
                </div>
            </div>


            {editing && (
                <div
                    style={{
                        position: 'fixed', inset: 0, zIndex: 1080,
                        backgroundColor: 'rgba(7,6,66,0.45)',
                        display: 'flex', alignItems: 'center', justifyContent: 'center',
                        padding: '16px', overflowY: 'auto',
                    }}
                    onClick={() => (saving ? null : setEditing(false))}
                >
                    <div
                        className="card border-0 shadow-lg profile-editor-card"
                        style={{ width: '100%', maxWidth: 960, height: 'min(88vh, 780px)', borderRadius: 10, overflow: 'hidden', display: 'flex', flexDirection: 'column' }}
                        onClick={(e) => e.stopPropagation()}
                    >
                        <div className="card-header d-flex justify-content-between align-items-center flex-shrink-0" style={{ backgroundColor: '#070642', color: '#fff', padding: '14px 22px' }}>
                            <h5 className="mb-0" style={{ fontSize: 16 }}>Edit Profile</h5>
                            <button type="button" className="btn-close btn-close-white" onClick={() => setEditing(false)} aria-label="Close" />
                        </div>
                        <form onSubmit={save} className="d-flex flex-column flex-grow-1" style={{ minHeight: 0 }}>
                            <div className="card-body flex-grow-1" style={{ overflowY: 'auto', padding: '22px' }}>
                                <div className="row g-3">
                                    <div className="col-md-6">
                                        <label className="form-label">Name</label>
                                        <input className="form-control" name="name" defaultValue={profile?.name || ''} required />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Email</label>
                                        {/* Self-service email changes are not verified yet, so the
                                            account address stays authoritative here (same rule as
                                            the dashboard editor). */}
                                        <input
                                            className="form-control"
                                            type="email"
                                            name="email"
                                            defaultValue={profile?.email || ''}
                                            readOnly
                                            aria-readonly="true"
                                            style={{ backgroundColor: '#f3f4f6', cursor: 'not-allowed' }}
                                        />
                                        <small className="text-muted">Contact support to change your login email.</small>
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Phone</label>
                                        <CountryPhoneInput name="phone_no" defaultValue={profile?.phone_no || ''} countryName={profile?.country?.name} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Gender</label>
                                        <select className="form-select" name="gender" defaultValue={profile?.gender || ''}>
                                            <option value="">Select</option>
                                            <option value="Male">Male</option>
                                            <option value="Female">Female</option>
                                            <option value="Other">Other</option>
                                        </select>
                                    </div>
                                    <div className="col-md-4">
                                        <label className="form-label">Country</label>
                                        <select className="form-select" name="country" value={geoCountry} onChange={(e) => void changeCountry(e.target.value)}>
                                            <option value="">Select Country</option>
                                            {countries.map((c) => <option key={c} value={c}>{c}</option>)}
                                        </select>
                                    </div>
                                    <div className="col-md-4">
                                        <label className="form-label">State</label>
                                        <select className="form-select" name="state" value={geoState} onChange={(e) => void changeState(e.target.value)} disabled={!geoCountry || geoLoading}>
                                            <option value="">Select State</option>
                                            {states.map((s) => <option key={s} value={s}>{s}</option>)}
                                        </select>
                                    </div>
                                    <div className="col-md-4">
                                        <label className="form-label">City</label>
                                        <select className="form-select" name="city" value={geoCity} onChange={(e) => setGeoCity(e.target.value)} disabled={!geoState || geoLoading}>
                                            <option value="">Select City</option>
                                            {cities.map((c) => <option key={c} value={c}>{c}</option>)}
                                        </select>
                                    </div>
                                    <div className="col-md-8">
                                        <label className="form-label">Address</label>
                                        <input className="form-control" name="address" defaultValue={profile?.address || ''} />
                                    </div>
                                    <div className="col-md-4">
                                        <label className="form-label">Pincode</label>
                                        <input className="form-control" name="pincode" defaultValue={profile?.pincode || ''} />
                                    </div>
                                </div>
                            </div>
                            <div className="card-body border-top d-flex justify-content-end align-items-center gap-2 py-3 px-4 flex-shrink-0 profile-editor-actions">
                                <button type="button" className="btn btn-outline-secondary profile-editor-action" onClick={() => setEditing(false)} disabled={saving}>
                                    Cancel
                                </button>
                                <button type="submit" className="btn btn-primary px-4 profile-editor-action" disabled={saving}>
                                    {saving ? 'Saving…' : 'Save Changes'}
                                </button>
                            </div>
                        </form>
                    </div>
                </div>
            )}
        </div>
    );
}
