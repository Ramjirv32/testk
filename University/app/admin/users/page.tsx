'use client';

import { useEffect, useRef, useState } from 'react';
import { useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { useAdminWebSocket } from '@/hooks/useAdminWebSocket';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface User {
    _id: string;
    name?: string;
    email: string;
    role: string;
    adminType?: string;
    phone?: string;
    is_verified: boolean;
    disabled?: boolean;
    isActive?: boolean;
    created_at: string;
    last_login?: string;
}

interface Toast {
    message: string;
    type: 'success' | 'error' | 'info';
}

export default function UsersPage() {
    const { user, token, canAccessAdmin, isLoading: authLoading } = useAuth();
    const router = useRouter();
    const [users, setUsers] = useState<User[]>([]);
    const [filteredUsers, setFilteredUsers] = useState<User[]>([]);
    const [loading, setLoading] = useState(true);
    const [loadError, setLoadError] = useState('');
    const [deleteLoading, setDeleteLoading] = useState<string | null>(null);
    const [searchQuery, setSearchQuery] = useState('');
    const [filterRole, setFilterRole] = useState('All');
    const [filterVerified, setFilterVerified] = useState('All');
    const [toast, setToast] = useState<Toast | null>(null);
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const pageSize = 20;

    const [editUser, setEditUser] = useState<User | null>(null);
    const [busy, setBusy] = useState(false);
    const [tempPassword, setTempPassword] = useState<{ email: string; password: string; emailSent: boolean } | null>(null);

    // WS events are debounced: a registration burst used to trigger one full
    // list refetch per event. The ref holds the latest fetchUsers.
    const fetchUsersRef = useRef<() => void>(() => {});
    const wsReloadTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
    const scheduleReload = () => {
        if (wsReloadTimer.current) clearTimeout(wsReloadTimer.current);
        wsReloadTimer.current = setTimeout(() => void fetchUsersRef.current(), 1500);
    };

    useAdminWebSocket({
        token,
        onUserCreated: (data) => {
            showToast(`New user registered: ${data.email}`, 'info');
            scheduleReload();
        },
        onUserDeleted: (data) => {
            showToast(`User ${data.email} was deleted`, 'info');
            scheduleReload();
        },
    });

    useEffect(() => {
        if (!authLoading && (!user || !canAccessAdmin())) {
            router.push('/login');
        }
    }, [user, authLoading, canAccessAdmin, router]);

    useEffect(() => {
        if (token && canAccessAdmin()) {
            fetchUsers();
        }
    }, [token]);

    useEffect(() => {
        if (toast) {
            const timer = setTimeout(() => setToast(null), 3000);
            return () => clearTimeout(timer);
        }
    }, [toast]);

    useEffect(() => {
        // The server already applies search/role/verified + paging, so the
        // visible rows are exactly what came back for this page.
        setFilteredUsers(users);
    }, [users]);

    useEffect(() => {
        setPage(1);
    }, [searchQuery, filterRole, filterVerified]);

    const showToast = (message: string, type: 'success' | 'error' | 'info') => {
        setToast({ message, type });
    };

    const fetchUsers = async () => {
        setLoading(true);
        setLoadError('');
        try {
            const qs = new URLSearchParams();
            if (searchQuery.trim()) qs.set('q', searchQuery.trim());
            if (filterRole !== 'All') qs.set('role', filterRole);
            if (filterVerified !== 'All') qs.set('verified', filterVerified === 'Verified' ? 'true' : 'false');
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));

            const response = await fetch(`${API_URL}/api/admin/users?${qs.toString()}`, {
                credentials: 'include',
                headers: {},
            });

            if (!response.ok) {
                setLoadError(safeApiErrorMessage(response.status));
            } else {
                const data = await response.json();
                setUsers(data.users || []);
                setFilteredUsers(data.users || []);
                setTotal(Number(data.total) || 0);
                setTotalPages(Math.max(1, Number(data.totalPages) || 1));
            }
        } catch {
            setLoadError('Could not load users. Please check your connection and try again.');
        } finally {
            setLoading(false);
        }
    }
    fetchUsersRef.current = fetchUsers;

    useEffect(() => {
        const t = setTimeout(() => void fetchUsersRef.current(), 300);
        return () => clearTimeout(t);
    }, [searchQuery, filterRole, filterVerified, page]);

    const saveUser = async (e: React.FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        if (!editUser) return;
        const fd = new FormData(e.currentTarget);
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/users/${encodeURIComponent(editUser.email)}`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    name: String(fd.get('name') || ''),
                    email: String(fd.get('email') || ''),
                    role: String(fd.get('role') || ''),
                    verified: fd.get('verified') === 'on',
                    is_active: fd.get('is_active') === 'on',
                }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                showToast(body?.error || safeApiErrorMessage(res.status), 'error');
                return;
            }
            showToast('User updated.', 'success');
            setEditUser(null);
            fetchUsers();
        } catch {
            showToast('Could not update the user.', 'error');
        } finally {
            setBusy(false);
        }
    };

    const patchUser = async (email: string, path: string, body: Record<string, unknown>, message: string) => {
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/users/${encodeURIComponent(email)}${path}`, {
                method: 'PATCH',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });
            const payload = await res.json().catch(() => null);
            if (!res.ok) {
                showToast(payload?.error || safeApiErrorMessage(res.status), 'error');
                return;
            }
            showToast(message, 'success');
            fetchUsers();
        } catch {
            showToast('Could not update the user.', 'error');
        } finally {
            setBusy(false);
        }
    };

    const resetUserPassword = async (email: string) => {
        if (!confirm(`Generate a temporary password for ${email}?`)) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/users/${encodeURIComponent(email)}/reset-password`, {
                method: 'POST',
                credentials: 'include',
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                showToast(body?.error || safeApiErrorMessage(res.status), 'error');
                return;
            }
            setTempPassword({ email, password: body?.temporary_password || '', emailSent: Boolean(body?.email_sent) });
            showToast(body?.message || 'Temporary password generated.', body?.email_sent ? 'success' : 'info');
        } catch {
            showToast('Could not reset the password.', 'error');
        } finally {
            setBusy(false);
        }
    };

    const handleDeleteUser = async (email: string) => {        if (email === user?.email) {
            showToast('Cannot delete your own account!', 'error');
            return;
        }

        if (!confirm(`Delete user "${email}"? Students are archived (records kept); admin accounts are permanently deleted.`)) {
            return;
        }

        setDeleteLoading(email);
        try {
            const response = await fetch(`${API_URL}/api/admin/users/${encodeURIComponent(email)}`, {
                credentials: 'include',
                method: 'DELETE',
                headers: {},
            });

            if (response.ok) {
                showToast(`User ${email} deleted successfully!`, 'success');
                fetchUsers();
            } else {
                showToast(safeApiErrorMessage(response.status), 'error');
            }
        } catch (error) {
            showToast('Failed to delete user', 'error');
        } finally {
            setDeleteLoading(null);
        }
    };

    if (authLoading || (loading && users.length === 0)) {
        return (
            <AdminLayout>
                <div className="text-center py-5">
                    <div className="spinner-border" style={{ color: '#070642' }} role="status">
                        <span className="visually-hidden">Loading...</span>
                    </div>
                    <p className="mt-3 text-muted" style={{ fontSize: '13px' }}>Loading users...</p>
                </div>
            </AdminLayout>
        );
    }

    if (!user || !canAccessAdmin()) {
        return null;
    }

    const uniqueRoles = ['All', 'user', 'admin'];

    const exportCSV = () => {
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        const header = ['Name', 'Email', 'Role', 'Verified', 'Disabled', 'Registered', 'Last login'];
        const lines = users.map((u) => [
            u.name, u.email, u.role, u.is_verified ? 'Yes' : 'No', u.disabled ? 'Yes' : 'No', u.created_at, u.last_login,
        ].map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `users-page-${page}.csv`;
        a.click();
        URL.revokeObjectURL(a.href);
    };

    return (
        <AdminLayout>
            {}
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: '700', fontSize: '24px' }}>
                            <i className="fas fa-users me-2"></i>
                            User Management
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: '13px' }}>
                            Manage all registered users
                        </p>
                    </div>
                    <button
                        onClick={fetchUsers}
                        className="btn btn-sm"
                        disabled={loading}
                        style={{
                            backgroundColor: '#10b981',
                            color: 'white',
                            border: 'none',
                            padding: '8px 20px',
                            borderRadius: '6px',
                            fontSize: '13px',
                            fontWeight: '500'
                        }}
                    >
                        <i className="fas fa-sync-alt me-2"></i>
                        Refresh
                    </button>
                    <button
                        onClick={exportCSV}
                        disabled={loading || users.length === 0}
                        className="btn btn-sm btn-outline-secondary ms-2"
                        style={{ padding: '8px 16px', borderRadius: '6px', fontSize: '13px' }}
                    >
                        <i className="fas fa-download me-2"></i>
                        Export page
                    </button>
                </div>

                {loadError && <div role="alert" className="alert alert-danger d-flex align-items-center justify-content-between"><span>{loadError}</span><button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void fetchUsers()}>Retry</button></div>}

                {}
                <div className="card border-0 shadow-sm" style={{ backgroundColor: '#ffffff', borderRadius: '8px' }}>
                    <div className="card-body p-3">
                        <div className="row g-3 align-items-center">
                            <div className="col-md-5">
                                <div className="position-relative">
                                    <i className="fas fa-search position-absolute" style={{
                                        left: '12px',
                                        top: '50%',
                                        transform: 'translateY(-50%)',
                                        color: '#9ca3af',
                                        fontSize: '14px'
                                    }}></i>
                                    <input
                                        type="text"
                                        className="form-control"
                                        placeholder="Search by email..."
                                        value={searchQuery}
                                        onChange={(e) => setSearchQuery(e.target.value)}
                                        style={{
                                            paddingLeft: '38px',
                                            border: '1px solid #e5e7eb',
                                            borderRadius: '6px',
                                            fontSize: '13px',
                                            height: '38px'
                                        }}
                                    />
                                </div>
                            </div>
                            <div className="col-md-2">
                                <select
                                    className="form-select"
                                    value={filterRole}
                                    onChange={(e) => setFilterRole(e.target.value)}
                                    style={{
                                        border: '1px solid #e5e7eb',
                                        borderRadius: '6px',
                                        fontSize: '13px',
                                        height: '38px'
                                    }}
                                >
                                    {uniqueRoles.map(role => (
                                        <option key={role} value={role}>{role}</option>
                                    ))}
                                </select>
                            </div>
                            <div className="col-md-2">
                                <select
                                    className="form-select"
                                    value={filterVerified}
                                    onChange={(e) => setFilterVerified(e.target.value)}
                                    style={{
                                        border: '1px solid #e5e7eb',
                                        borderRadius: '6px',
                                        fontSize: '13px',
                                        height: '38px'
                                    }}
                                >
                                    <option value="All">All Status</option>
                                    <option value="Verified">Verified</option>
                                    <option value="Unverified">Unverified</option>
                                </select>
                            </div>
                            <div className="col-md-3 text-end">
                                <span className="text-muted" style={{ fontSize: '13px' }}>
                                    {total} user{total === 1 ? '' : 's'}
                                </span>
                            </div>
                        </div>
                    </div>
                </div>
            </div>

            {}
            {filteredUsers.length === 0 ? (
                <div className="card border-0 shadow-sm">
                    <div className="card-body text-center py-5">
                        <i className="fas fa-inbox fa-3x mb-3" style={{ color: '#d1d5db' }}></i>
                        <h5 style={{ color: '#6b7280' }}>No Users Found</h5>
                        <p className="text-muted mb-0" style={{ fontSize: '13px' }}>
                            {searchQuery || filterRole !== 'All' || filterVerified !== 'All' ? 'Try adjusting your filters' : 'No users registered yet'}
                        </p>
                    </div>
                </div>
            ) : (
                <div className="card border-0 shadow-sm" style={{ borderRadius: '8px', overflow: 'hidden' }}>
                    <div className="table-responsive">
                        <table className="table table-hover mb-0" style={{ fontSize: '13px' }}>
                            <thead style={{ backgroundColor: '#f9fafb', borderBottom: '2px solid #e5e7eb' }}>
                                <tr>
                                    <th style={{ padding: '12px 16px', fontWeight: '600', color: '#374151', fontSize: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>Email</th>
                                    <th style={{ padding: '12px 16px', fontWeight: '600', color: '#374151', fontSize: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>Role</th>
                                    <th style={{ padding: '12px 16px', fontWeight: '600', color: '#374151', fontSize: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>Status</th>
                                    <th style={{ padding: '12px 16px', fontWeight: '600', color: '#374151', fontSize: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>Registered</th>
                                    <th style={{ padding: '12px 16px', fontWeight: '600', color: '#374151', fontSize: '12px', textTransform: 'uppercase', letterSpacing: '0.5px' }}>Last Login</th>
                                    <th style={{ padding: '12px 16px', fontWeight: '600', color: '#374151', fontSize: '12px', textTransform: 'uppercase', letterSpacing: '0.5px', textAlign: 'center' }}>Actions</th>
                                </tr>
                            </thead>
                            <tbody>
                                {filteredUsers.map((u) => (
                                    <tr key={u.email} style={{ borderBottom: '1px solid #f3f4f6' }}>
                                        <td style={{ padding: '14px 16px', verticalAlign: 'middle' }}>
                                            <div style={{ fontWeight: '500', color: '#111827' }}>
                                                {u.email}
                                                {u.email === user?.email && (
                                                    <span className="badge ms-2" style={{
                                                        backgroundColor: '#dbeafe',
                                                        color: '#3b82f6',
                                                        fontSize: '10px',
                                                        padding: '2px 6px'
                                                    }}>You</span>
                                                )}
                                            </div>
                                            {u.name && <div className="text-muted" style={{ fontSize: 11 }}>{u.name}</div>}
                                        </td>
                                        <td style={{ padding: '14px 16px', verticalAlign: 'middle' }}>
                                            <span className="badge" style={{
                                                backgroundColor: u.role === 'admin' ? '#fef3c7' : '#e0e7ff',
                                                color: u.role === 'admin' ? '#f59e0b' : '#6366f1',
                                                padding: '4px 10px',
                                                borderRadius: '12px',
                                                fontSize: '11px',
                                                fontWeight: '600',
                                                textTransform: 'uppercase'
                                            }}>
                                                {u.role}
                                            </span>
                                        </td>
                                        <td style={{ padding: '14px 16px', verticalAlign: 'middle' }}>
                                            {u.disabled && (
                                                <span className="badge me-1" style={{ backgroundColor: '#f3f4f6', color: '#6b7280', fontSize: 10, textTransform: 'uppercase' }}>
                                                    Disabled
                                                </span>
                                            )}
                                            <span style={{
                                                backgroundColor: u.is_verified ? '#d1fae5' : '#fee2e2',
                                                color: u.is_verified ? '#10b981' : '#ef4444',
                                                padding: '4px 12px',
                                                borderRadius: '12px',
                                                fontSize: '11px',
                                                fontWeight: '600',
                                                textTransform: 'uppercase',
                                                letterSpacing: '0.3px'
                                            }}>
                                                <i className={`fas fa-${u.is_verified ? 'check-circle' : 'times-circle'} me-1`} style={{ fontSize: '10px' }}></i>
                                                {u.is_verified ? 'Verified' : 'Unverified'}
                                            </span>
                                        </td>
                                        <td style={{ padding: '14px 16px', color: '#6b7280', verticalAlign: 'middle' }}>
                                            {new Date(u.created_at).toLocaleDateString('en-US', {
                                                month: 'short',
                                                day: 'numeric',
                                                year: 'numeric'
                                            })}
                                        </td>
                                        <td style={{ padding: '14px 16px', color: '#6b7280', verticalAlign: 'middle' }}>
                                            {u.last_login ? new Date(u.last_login).toLocaleDateString('en-US', {
                                                month: 'short',
                                                day: 'numeric',
                                                year: 'numeric'
                                            }) : 'Never'}
                                        </td>
                                        <td style={{ padding: '14px 16px', verticalAlign: 'middle', textAlign: 'center' }}>
                                            <div className="d-flex gap-1 justify-content-center flex-wrap">
                                                <button
                                                    onClick={() => setEditUser(u)}
                                                    className="btn btn-sm btn-outline-primary"
                                                    style={{ fontSize: 12, padding: '4px 10px' }}
                                                >
                                                    <i className="fas fa-pen me-1" />Edit
                                                </button>
                                                <button
                                                    onClick={() => void patchUser(u.email, '/verify', { verified: !u.is_verified }, u.is_verified ? 'Verification removed.' : 'User verified.')}
                                                    disabled={busy}
                                                    className="btn btn-sm btn-outline-secondary"
                                                    style={{ fontSize: 12, padding: '4px 10px' }}
                                                >
                                                    {u.is_verified ? 'Unverify' : 'Verify'}
                                                </button>
                                                <button
                                                    onClick={() => void patchUser(u.email, '/status', { disabled: !u.disabled }, u.disabled ? 'User enabled.' : 'User disabled.')}
                                                    disabled={busy || u.email === user?.email}
                                                    className="btn btn-sm btn-outline-warning"
                                                    style={{ fontSize: 12, padding: '4px 10px' }}
                                                    title={u.email === user?.email ? 'Cannot disable yourself' : undefined}
                                                >
                                                    {u.disabled ? 'Enable' : 'Disable'}
                                                </button>
                                                <button
                                                    onClick={() => void resetUserPassword(u.email)}
                                                    disabled={busy}
                                                    className="btn btn-sm btn-outline-secondary"
                                                    style={{ fontSize: 12, padding: '4px 10px' }}
                                                >
                                                    Reset password
                                                </button>
                                                <button
                                                    onClick={() => handleDeleteUser(u.email)}
                                                    disabled={deleteLoading === u.email || u.email === user?.email}
                                                    className="btn btn-sm"
                                                    style={{
                                                        backgroundColor: u.email === user?.email ? '#e5e7eb' : '#ef4444',
                                                        color: u.email === user?.email ? '#9ca3af' : 'white',
                                                        border: 'none',
                                                        padding: '5px 14px',
                                                        borderRadius: '5px',
                                                        fontSize: '12px',
                                                        fontWeight: '500',
                                                        cursor: u.email === user?.email ? 'not-allowed' : 'pointer'
                                                    }}
                                                    title={u.email === user?.email ? 'Cannot delete yourself' : 'Delete user'}
                                                >
                                                    {deleteLoading === u.email ? (
                                                        <span className="spinner-border spinner-border-sm"></span>
                                                    ) : (
                                                        <>
                                                            <i className="fas fa-trash me-1"></i>
                                                            Delete
                                                        </>
                                                    )}
                                                </button>
                                            </div>
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </div>
                    <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="users" />
                </div>
            )}

            {tempPassword && (
                <div className="alert alert-warning d-flex justify-content-between align-items-start">
                    <span>
                        Temporary password for <strong>{tempPassword.email}</strong>: <code>{tempPassword.password}</code>
                        {' — '}
                        {tempPassword.emailSent
                            ? 'emailed to the user. It is not shown again.'
                            : 'the email could not be sent, so share this manually. It is not shown again.'}
                    </span>
                    <button type="button" className="btn-close" onClick={() => setTempPassword(null)} />
                </div>
            )}

            {editUser && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog">
                        <form className="modal-content" onSubmit={saveUser}>
                            <div className="modal-header">
                                <h5 className="modal-title">Edit user</h5>
                                <button type="button" className="btn-close" onClick={() => setEditUser(null)} />
                            </div>
                            <div className="modal-body">
                                <div className="mb-3">
                                    <label className="form-label">Name</label>
                                    <input className="form-control" name="name" defaultValue={editUser.name || ''} />
                                </div>
                                <div className="mb-3">
                                    <label className="form-label">Email</label>
                                    <input className="form-control" type="email" name="email" defaultValue={editUser.email} required />
                                    <div className="form-text">Changing the email also changes how this user signs in.</div>
                                </div>
                                <div className="mb-3">
                                    <label className="form-label">Role</label>
                                    <select className="form-select" name="role" defaultValue={editUser.role}>
                                        <option value="user">user</option>
                                        <option value="admin">admin</option>
                                    </select>
                                </div>
                                <div className="form-check mb-2">
                                    <input className="form-check-input" type="checkbox" name="verified" id="user-verified" defaultChecked={editUser.is_verified} />
                                    <label className="form-check-label" htmlFor="user-verified">Email verified</label>
                                </div>
                                <div className="form-check">
                                    <input className="form-check-input" type="checkbox" name="is_active" id="user-active" defaultChecked={editUser.disabled ? false : (editUser.isActive ?? true)} />
                                    <label className="form-check-label" htmlFor="user-active">Account active</label>
                                </div>
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setEditUser(null)}>Cancel</button>
                                <button type="submit" className="btn btn-primary" disabled={busy}>Save changes</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {}
            {toast && (
                <div
                    style={{
                        position: 'fixed',
                        top: '90px',
                        right: '20px',
                        zIndex: 9999,
                        minWidth: '320px',
                        animation: 'slideInRight 0.3s ease-out'
                    }}
                >
                    <div
                        className="alert shadow-lg mb-0"
                        style={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: '12px',
                            padding: '14px 18px',
                            borderRadius: '8px',
                            border: 'none',
                            backgroundColor: toast.type === 'success' ? '#d1fae5' : toast.type === 'error' ? '#fee2e2' : '#dbeafe',
                            color: toast.type === 'success' ? '#065f46' : toast.type === 'error' ? '#991b1b' : '#1e40af'
                        }}
                    >
                        <i className={`fas fa-${toast.type === 'success' ? 'check-circle' : toast.type === 'error' ? 'exclamation-circle' : 'info-circle'}`} style={{ fontSize: '18px' }}></i>
                        <span style={{ flex: 1, fontSize: '13px', fontWeight: '500' }}>{toast.message}</span>
                        <button
                            onClick={() => setToast(null)}
                            className="btn-close btn-close-sm"
                            aria-label="Close"
                            style={{ fontSize: '10px' }}
                        ></button>
                    </div>
                </div>
            )}

            <style jsx>{`
                @keyframes slideInRight {
                    from {
                        transform: translateX(100%);
                        opacity: 0;
                    }
                    to {
                        transform: translateX(0);
                        opacity: 1;
                    }
                }
                .table-hover tbody tr:hover {
                    background-color: #f9fafb;
                }
            `}</style>
        </AdminLayout>
    );
}
