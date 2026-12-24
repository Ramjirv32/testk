'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { useParams, useRouter } from 'next/navigation';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import CountryPhoneInput from '@/components/CountryPhoneInput';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

interface Student {
    id: string;
    name: string;
    email: string;
    phone: string;
    country: string;
    student_type: string;
    age: number;
    verified: boolean;
    disabled: boolean;
    deleted?: boolean;
    deleted_at?: string;
    plan_name?: string;
    plan_end?: string;
    created_at: string;
    last_login?: string;
}

interface Subscription {
    plan_id?: string;
    plan_name?: string;
    plan_amount?: number;
    plan_start_date?: string;
    plan_end_date?: string;
    status?: string;
    payment_method?: string;
    find_your_fit_limit?: number;
    surveys_used?: number;
    pending_plan_name?: string;
    pending_effective_at?: string;
}

interface SurveyRow { id: string; country: string; discipline: string; intake: string; rating?: number; created_at: string; }
interface CareerSurveyRow { id: string; answered: number; top_category: string; created_at: string; }
interface TestRow {
    id: string;
    slug: string;
    label: string;
    status: string;
    created_at: string;
    result_id?: string;
    attempt_id?: string;
    score: number;
    max_score: number;
    percentage: number;
    outcome?: string;
    terminated: boolean;
    termination_reason?: string;
    terminated_at?: string;
    violation_count: number;
    tab_switches: number;
}
interface EnquiryRow {
    id: string; name: string; email: string; subject?: string; message: string;
    status: string; created_at: string; admin_reply?: string; replied_at?: string; replied_by?: string;
}
interface OrderRow {
    id: string; plan_name: string; change_type: string; amount: number; status: string;
    payment_method?: string; created_at: string; paid_at?: string; effective_at: string;
    refunded_at?: string; refund_amount?: number; refund_reason?: string; refunded_by?: string;
}

interface Detail {
    student: Student;
    profile: Record<string, unknown>;
    subscription?: Subscription | null;
    surveys: SurveyRow[];
    career_surveys?: CareerSurveyRow[];
    tests: TestRow[];
    enquiries: EnquiryRow[];
    orders: OrderRow[];
}

interface Plan { id: string; plan_name: string; }

function fmt(value?: string) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime())) return value;
    return d.toLocaleString('en-US', { day: '2-digit', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit', hour12: true });
}

const statusColor = (status: string) => {
    switch ((status || '').toLowerCase()) {
        case 'completed': case 'approved': case 'paid': case 'active': return '#10b981';
        case 'pending': case 'new': case 'partially_refunded': return '#f59e0b';
        case 'terminated': case 'rejected': case 'failed': case 'refunded': return '#ef4444';
        case 'expired': case 'cancelled': case 'closed': return '#6b7280';
        default: return '#3b82f6';
    }
};

// Partial refunds accumulate, so a second refund can only cover what is left.
const refundable = (order: { amount?: number; refund_amount?: number }) =>
    Math.max(0, Number(order.amount || 0) - Number(order.refund_amount || 0));

const Badge = ({ text }: { text: string }) => (
    <span
        className="badge"
        style={{ backgroundColor: `${statusColor(text)}1a`, color: statusColor(text), fontWeight: 600, textTransform: 'capitalize' }}
    >
        {text || '—'}
    </span>
);

export default function AdminStudentDetailPage() {
    const { user, token, canAccessAdmin, isLoading: authLoading } = useAuth();
    const router = useRouter();
    const params = useParams();
    const id = decodeURIComponent(params.id as string);

    const [detail, setDetail] = useState<Detail | null>(null);
    const [plans, setPlans] = useState<Plan[]>([]);
    const [planID, setPlanID] = useState('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [toast, setToast] = useState('');
    const [tempPassword, setTempPassword] = useState('');
    const [busy, setBusy] = useState(false);

    const [editOpen, setEditOpen] = useState(false);
    const [testPage, setTestPage] = useState(1);
    const [viewOrder, setViewOrder] = useState<OrderRow | null>(null);
    const [refundOpen, setRefundOpen] = useState<OrderRow | null>(null);
    const [refundReason, setRefundReason] = useState('');
    const [refundAmount, setRefundAmount] = useState('');
    const [viewEnquiry, setViewEnquiry] = useState<EnquiryRow | null>(null);
    const [replyText, setReplyText] = useState('');
    const [notes, setNotes] = useState<{ id: string; note: string; created_by: string; created_at: string }[]>([]);
    const [noteText, setNoteText] = useState('');
    const [emailOpen, setEmailOpen] = useState(false);
    const [emailSubject, setEmailSubject] = useState('');
    const [emailBody, setEmailBody] = useState('');

    const testsPerPage = 10;

    useEffect(() => {
        if (!authLoading && (!user || !canAccessAdmin())) router.push('/login');
    }, [user, authLoading, canAccessAdmin, router]);

    const loadNotes = useCallback(async () => {
        if (!id) return;
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}/notes`, { credentials: 'include' });
            const body = await res.json().catch(() => null);
            if (res.ok) setNotes(Array.isArray(body?.notes) ? body.notes : []);
        } catch { /* notes are optional */ }
    }, [id]);

    useEffect(() => { void loadNotes(); }, [loadNotes]);

    const addNote = async () => {
        if (!noteText.trim()) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}/notes`, {
                method: 'POST', credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ note: noteText.trim() }),
            });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            setNoteText('');
            await loadNotes();
        } catch { setError('Could not save the note.'); } finally { setBusy(false); }
    };

    const deleteNote = async (noteId: string) => {
        if (!confirm('Delete this internal note?')) return;
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}/notes/${encodeURIComponent(noteId)}`, {
                method: 'DELETE', credentials: 'include',
            });
            if (res.ok) await loadNotes();
        } catch { setError('Could not delete the note.'); }
    };

    const sendEmail = async () => {
        if (!emailSubject.trim() || !emailBody.trim()) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}/email`, {
                method: 'POST', credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ subject: emailSubject.trim(), message: emailBody.trim() }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || safeApiErrorMessage(res.status)); return; }
            setEmailOpen(false);
            setEmailSubject('');
            setEmailBody('');
            setToast(body?.message || 'Email sent.');
        } catch { setError('Could not send the email.'); } finally { setBusy(false); }
    };

    const resendVerification = async () => {
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}/resend-verification`, {
                method: 'POST', credentials: 'include',
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || safeApiErrorMessage(res.status)); return; }
            setToast(body?.message || 'Verification email sent.');
        } catch { setError('Could not send the verification email.'); } finally { setBusy(false); }
    };

    useEffect(() => {
        if (!toast) return;
        const t = setTimeout(() => setToast(''), 4000);
        return () => clearTimeout(t);
    }, [toast]);

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}`, { credentials: 'include' });
            if (!res.ok) {
                setError(safeApiErrorMessage(res.status));
                return;
            }
            const data = await res.json();
            setDetail(data);
            setPlanID(data?.subscription?.plan_id || '');
        } catch {
            setError('Could not load this student.');
        } finally {
            setLoading(false);
        }
    }, [id]);

    useEffect(() => {
        if (token && canAccessAdmin()) void load();
    }, [token, canAccessAdmin, load]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/admin/subscriptions`, { credentials: 'include' });
                if (res.ok) {
                    const data = await res.json();
                    setPlans(Array.isArray(data?.plans) ? data.plans : []);
                }
            } catch { /* ignore */ }
        })();
    }, [token, canAccessAdmin]);

    const pf = (key: string) => {
        const v = detail?.profile?.[key];
        return typeof v === 'string' && v.trim() ? v : '';
    };

    const assignPlan = async () => {
        if (!planID) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}/subscription`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ plan_id: planID, payment_method: 'admin' }),
            });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            setToast('Student plan updated.');
            await load();
        } catch {
            setToast('Could not update the plan.');
        } finally {
            setBusy(false);
        }
    };

    const patch = async (path: string, body: Record<string, unknown>, okMessage: string) => {
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}${path}`, {
                method: path === '/status' || path === '/verify' ? 'PATCH' : 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(body),
            });
            const payload = await res.json().catch(() => null);
            if (!res.ok) {
                setToast(payload?.error || safeApiErrorMessage(res.status));
                return false;
            }
            setToast(okMessage);
            await load();
            return true;
        } catch {
            setToast('Could not update the student.');
            return false;
        } finally {
            setBusy(false);
        }
    };

    const toggleStatus = async () => {
        if (!detail) return;
        const next = !detail.student.disabled;
        if (!confirm(`${next ? 'Disable' : 'Enable'} ${detail.student.name || detail.student.email}?`)) return;
        await patch('/status', { disabled: next }, next ? 'Student disabled.' : 'Student enabled.');
    };

    const toggleVerified = async () => {
        if (!detail) return;
        const next = !detail.student.verified;
        await patch('/verify', { verified: next }, next ? 'Student marked verified.' : 'Verification removed.');
    };

    const archiveStudent = async () => {
        if (!detail) return;
        if (!confirm(`Archive ${detail.student.name || detail.student.email}? They will be hidden from lists and cannot log in, but all records are kept.`)) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}`, {
                method: 'DELETE',
                credentials: 'include',
            });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            router.push('/admin/students');
        } catch {
            setToast('Could not archive the student.');
        } finally {
            setBusy(false);
        }
    };

    const restoreStudent = async () => {
        await patch('/restore', {}, 'Student restored.');
    };

    const resetPassword = async () => {
        if (!confirm('Generate a temporary password for this student?')) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}/reset-password`, {
                method: 'POST',
                credentials: 'include',
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                setToast(body?.error || safeApiErrorMessage(res.status));
                return;
            }
            setTempPassword(body?.temporary_password || '');
            setToast('Temporary password generated.');
        } catch {
            setToast('Could not reset the password.');
        } finally {
            setBusy(false);
        }
    };

    const saveProfile = async (e: React.FormEvent<HTMLFormElement>) => {
        e.preventDefault();
        const fd = new FormData(e.currentTarget);
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/students/${encodeURIComponent(id)}`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    name: String(fd.get('name') || ''),
                    email: String(fd.get('email') || ''),
                    phone: String(fd.get('phone') || ''),
                    country: String(fd.get('country') || ''),
                    student_type: String(fd.get('student_type') || ''),
                    age: Number(fd.get('age') || 0),
                    gender: String(fd.get('gender') || ''),
                    address: String(fd.get('address') || ''),
                    city: String(fd.get('city') || ''),
                    state: String(fd.get('state') || ''),
                    pincode: String(fd.get('pincode') || ''),
                }),
            });
            const payload = await res.json().catch(() => null);
            if (!res.ok) {
                setToast(payload?.error || safeApiErrorMessage(res.status));
                return;
            }
            setEditOpen(false);
            setToast('Student profile updated.');
            await load();
        } catch {
            setToast('Could not update the profile.');
        } finally {
            setBusy(false);
        }
    };

    const approveTest = async (row: TestRow) => {
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/${row.slug}/approve/${encodeURIComponent(row.id)}`, {
                method: 'POST', credentials: 'include',
            });
            if (!res.ok) { setToast(safeApiErrorMessage(res.status)); return; }
            setToast('Test registration approved.');
            await load();
        } finally { setBusy(false); }
    };

    const rejectTest = async (row: TestRow) => {
        const reason = prompt('Reason for rejecting this test request?');
        if (reason === null) return;
        if (!reason.trim()) { setToast('A rejection reason is required.'); return; }
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/${row.slug}/reject/${encodeURIComponent(row.id)}`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ reason: reason.trim() }),
            });
            if (!res.ok) { setToast(safeApiErrorMessage(res.status)); return; }
            setToast('Test registration rejected.');
            await load();
        } finally { setBusy(false); }
    };

    const revokeTest = async (row: TestRow) => {
        if (!confirm('Revoke this approval? The registration goes back to pending.')) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/test-registrations/${row.slug}/${encodeURIComponent(row.id)}/revoke`, {
                method: 'POST', credentials: 'include',
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setToast(body?.error || safeApiErrorMessage(res.status)); return; }
            setToast('Approval revoked.');
            await load();
        } finally { setBusy(false); }
    };

    const extendTest = async (row: TestRow, days = 3) => {
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/test-registrations/${row.slug}/${encodeURIComponent(row.id)}/extend`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ days }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setToast(body?.error || safeApiErrorMessage(res.status)); return; }
            setToast(`Start window extended by ${days} days.`);
            await load();
        } finally { setBusy(false); }
    };

    const refundPayment = async () => {
        if (!refundOpen) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/payments/${encodeURIComponent(refundOpen.id)}/refund`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ amount: Number(refundAmount || 0), reason: refundReason }),
            });
            const payload = await res.json().catch(() => null);
            if (!res.ok) {
                setToast(payload?.error || safeApiErrorMessage(res.status));
                return;
            }
            setRefundOpen(null);
            setRefundReason('');
            setRefundAmount('');
            setToast('Payment marked refunded.');
            await load();
        } catch {
            setToast('Could not refund the payment.');
        } finally {
            setBusy(false);
        }
    };

    const cancelPayment = async (order: OrderRow) => {
        if (!confirm('Cancel this pending payment?')) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/payments/${encodeURIComponent(order.id)}/cancel`, {
                method: 'POST', credentials: 'include',
            });
            if (!res.ok) {
                setToast(safeApiErrorMessage(res.status));
                return;
            }
            setToast('Payment cancelled.');
            await load();
        } finally {
            setBusy(false);
        }
    };

    const replyEnquiry = async () => {
        if (!viewEnquiry || !replyText.trim()) return;
        setBusy(true);
        try {
            const res = await fetch(`${API_URL}/api/admin/enquiries/${encodeURIComponent(viewEnquiry.id)}/reply`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ reply: replyText }),
            });
            const payload = await res.json().catch(() => null);
            if (!res.ok) {
                setToast(payload?.error || safeApiErrorMessage(res.status));
                return;
            }
            setViewEnquiry(null);
            setReplyText('');
            setToast('Reply saved.');
            await load();
        } finally {
            setBusy(false);
        }
    };

    const s = detail?.student;
    const sub = detail?.subscription;

    const tests = detail?.tests ?? [];
    const testTotalPages = Math.max(1, Math.ceil(tests.length / testsPerPage));
    const visibleTests = useMemo(
        () => tests.slice((testPage - 1) * testsPerPage, testPage * testsPerPage),
        [tests, testPage],
    );
    useEffect(() => { setTestPage(1); }, [detail?.student?.id]);

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-start mb-3 flex-wrap gap-2">
                    <div>
                        <Link href="/admin/students" className="text-muted text-decoration-none" style={{ fontSize: 13 }}>
                            <i className="fas fa-arrow-left me-1" /> Students
                        </Link>
                        <h3 className="mb-1 mt-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            {s?.name || s?.email || 'Student'}
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            {s?.email}
                            {s?.deleted && <span className="badge bg-danger ms-2">Archived</span>}
                        </p>
                    </div>
                    <div className="d-flex gap-2 flex-wrap">
                        <button type="button" className="btn btn-sm btn-primary" onClick={() => setEditOpen(true)} disabled={busy}>
                            <i className="fas fa-pen me-1" /> Edit profile
                        </button>
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => setEmailOpen(true)} disabled={busy}>
                            <i className="fas fa-envelope me-1" /> Email student
                        </button>
                        {!s?.verified && (
                            <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void resendVerification()} disabled={busy}>
                                Resend verification
                            </button>
                        )}
                        <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void toggleVerified()} disabled={busy}>
                            {s?.verified ? 'Remove verification' : 'Mark verified'}
                        </button>
                        {!s?.deleted && (
                            <button type="button" className="btn btn-sm btn-outline-secondary" onClick={() => void toggleStatus()} disabled={busy}>
                                {s?.disabled ? 'Enable student' : 'Disable student'}
                            </button>
                        )}
                        {s?.deleted ? (
                            <button type="button" className="btn btn-sm btn-outline-success" onClick={() => void restoreStudent()} disabled={busy}>
                                Restore
                            </button>
                        ) : (
                            <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void archiveStudent()} disabled={busy}>
                                Archive
                            </button>
                        )}
                        <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void resetPassword()} disabled={busy}>
                            Reset password
                        </button>
                    </div>
                </div>

                {toast && <div className="alert alert-info py-2">{toast}</div>}
                {tempPassword && (
                    <div className="alert alert-warning">
                        Temporary password: <code>{tempPassword}</code> — share it with the student; it is shown only once.
                    </div>
                )}
                {error && <div className="alert alert-danger">{error}</div>}
                {loading ? (
                    <div className="text-muted py-5 text-center">Loading student…</div>
                ) : !detail || !s ? null : (
                    <>
                        <div className="row g-3 mb-3">
                            <div className="col-lg-7">
                                <div className="card border-0 shadow-sm h-100">
                                    <div className="card-header bg-white border-bottom py-3 d-flex justify-content-between align-items-center">
                                        <h6 className="mb-0 fw-bold">Profile</h6>
                                        <button type="button" className="btn btn-sm btn-link p-0" onClick={() => setEditOpen(true)}>Edit</button>
                                    </div>
                                    <div className="card-body">
                                        <div className="row g-3">
                                            {[
                                                ['Name', s.name], ['Email', s.email], ['Phone', s.phone],
                                                ['Country', s.country], ['Type', s.student_type], ['Age', s.age ? `${s.age} years` : '—'],
                                                ['Gender', pf('gender')], ['Verified', s.verified ? 'Yes' : 'No'],
                                                ['Address', pf('address')], ['City', pf('city')],
                                                ['State', pf('state')], ['Pincode', pf('postal_code')],
                                                ['Registered', fmt(s.created_at)], ['Last login', fmt(s.last_login)],
                                            ].map(([label, value]) => (
                                                <div className="col-sm-6" key={label as string}>
                                                    <div className="text-muted" style={{ fontSize: 11, textTransform: 'uppercase' }}>{label}</div>
                                                    <div style={{ fontSize: 14, fontWeight: 600, wordBreak: 'break-word' }}>{(value as string) || '—'}</div>
                                                </div>
                                            ))}
                                        </div>
                                    </div>
                                </div>
                            </div>
                            <div className="col-lg-5">
                                <div className="card border-0 shadow-sm h-100">
                                    <div className="card-header bg-white border-bottom py-3 d-flex justify-content-between">
                                        <h6 className="mb-0 fw-bold">Subscription</h6>
                                        <span className={`badge ${s.deleted ? 'bg-danger' : s.disabled ? 'bg-secondary' : 'bg-success'}`}>
                                            {s.deleted ? 'Archived' : s.disabled ? 'Disabled' : 'Active'}
                                        </span>
                                    </div>
                                    <div className="card-body">
                                        <div className="d-flex justify-content-between mb-2"><span className="text-muted">Plan</span><strong>{sub?.plan_name || '—'}</strong></div>
                                        <div className="d-flex justify-content-between mb-2"><span className="text-muted">Amount</span><strong>₹{Number(sub?.plan_amount || 0).toFixed(2)}</strong></div>
                                        <div className="d-flex justify-content-between mb-2"><span className="text-muted">Period</span><span>{fmt(sub?.plan_start_date)} → {fmt(sub?.plan_end_date)}</span></div>
                                        <div className="d-flex justify-content-between mb-2"><span className="text-muted">Usage</span><span>{sub?.surveys_used ?? 0} / {sub?.find_your_fit_limit ?? '—'} surveys</span></div>
                                        {sub?.pending_plan_name && (
                                            <div className="alert alert-warning py-2 mt-2 mb-2" style={{ fontSize: 12 }}>
                                                Downgrade to {sub.pending_plan_name} on {fmt(sub.pending_effective_at)}
                                            </div>
                                        )}
                                        <label className="form-label mt-2">Change plan</label>
                                        <div className="d-flex gap-2">
                                            <select className="form-select" value={planID} onChange={(e) => setPlanID(e.target.value)}>
                                                <option value="">Select plan</option>
                                                {plans.map((p) => <option key={p.id} value={p.id}>{p.plan_name}</option>)}
                                            </select>
                                            <button type="button" className="btn btn-primary" onClick={() => void assignPlan()} disabled={busy || !planID}>
                                                Apply
                                            </button>
                                        </div>
                                        <div className="text-muted mt-2" style={{ fontSize: 11 }}>
                                            Admin changes apply immediately and are recorded as paid by “admin”.
                                        </div>
                                    </div>
                                </div>
                            </div>
                        </div>

                        {/* Career interest surveys */}
                        <div className="card border-0 shadow-sm mb-3">
                            <div className="card-header bg-white border-bottom py-3 d-flex justify-content-between align-items-center">
                                <h6 className="mb-0 fw-bold">Career Interest Surveys</h6>
                                <Link href="/admin/career-surveys" className="btn btn-sm btn-link p-0">View all</Link>
                            </div>
                            <div className="table-responsive">
                                <table className="table mb-0" style={{ fontSize: 13 }}>
                                    <thead><tr><th>Taken</th><th>Answered</th><th>Top category</th><th className="text-end">Actions</th></tr></thead>
                                    <tbody>
                                        {(detail.career_surveys || []).length === 0 ? (
                                            <tr><td colSpan={4} className="text-muted text-center py-3">No career surveys.</td></tr>
                                        ) : (detail.career_surveys || []).map((row) => (
                                            <tr key={row.id}>
                                                <td>{fmt(row.created_at)}</td>
                                                <td>{row.answered}</td>
                                                <td><span className="badge bg-light text-dark">{row.top_category || '—'}</span></td>
                                                <td className="text-end">
                                                    <Link href="/admin/career-surveys" className="btn btn-sm btn-link p-1">View</Link>
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                        </div>

                        {/* Tests */}
                        <div className="card border-0 shadow-sm mb-3">
                            <div className="card-header bg-white border-bottom py-3 d-flex justify-content-between align-items-center">
                                <h6 className="mb-0 fw-bold">Tests</h6>
                                <span className="text-muted" style={{ fontSize: 12 }}>{tests.length} attempt{tests.length === 1 ? '' : 's'}</span>
                            </div>
                            <div className="table-responsive">
                                <table className="table mb-0 align-middle" style={{ fontSize: 13 }}>
                                    <thead>
                                        <tr>
                                            <th>Test</th><th>Status</th><th>Result</th><th>Score</th><th>Date</th><th className="text-end">Actions</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {tests.length === 0 ? (
                                            <tr><td colSpan={6} className="text-muted text-center py-4">No tests attempted yet.</td></tr>
                                        ) : visibleTests.map((row) => (
                                            <tr key={`${row.slug}-${row.id}`}>
                                                <td className="fw-semibold">{row.label}</td>
                                                <td>
                                                    <Badge text={row.status} />
                                                    {row.terminated && (
                                                        <div className="text-danger mt-1" style={{ fontSize: 11 }}>
                                                            <i className="fas fa-triangle-exclamation me-1" />
                                                            {row.termination_reason || 'Terminated'}
                                                            {row.violation_count > 0 ? ` · ${row.violation_count} violation${row.violation_count === 1 ? '' : 's'}` : ''}
                                                            {row.tab_switches > 0 ? ` · ${row.tab_switches} tab switches` : ''}
                                                        </div>
                                                    )}
                                                </td>
                                                <td style={{ minWidth: 110 }}>
                                                    {row.outcome ? <span className="fw-semibold">{row.outcome}</span> : row.percentage ? `${row.percentage.toFixed(0)}%` : '—'}
                                                </td>
                                                <td>
                                                    {row.max_score > 0 ? `${row.score}/${row.max_score}` : '—'}
                                                </td>
                                                <td>{fmt(row.created_at)}</td>
                                                <td className="text-end text-nowrap">
                                                    {row.result_id && (
                                                        <Link
                                                            href={`/admin/${row.slug}/result/${encodeURIComponent(row.result_id)}`}
                                                            className="btn btn-sm btn-outline-primary me-1"
                                                        >
                                                            View result
                                                        </Link>
                                                    )}
                                                    {row.result_id && !row.terminated && (
                                                        <a
                                                            href={`${API_URL}/api/admin/certificates/${row.slug}/${encodeURIComponent(row.result_id)}`}
                                                            target="_blank"
                                                            rel="noreferrer"
                                                            className="btn btn-sm btn-outline-success me-1"
                                                        >
                                                            Certificate
                                                        </a>
                                                    )}
                                                    {row.status === 'pending' && (
                                                        <>
                                                            <button type="button" className="btn btn-sm btn-success me-1" onClick={() => void approveTest(row)} disabled={busy}>Approve</button>
                                                            <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void rejectTest(row)} disabled={busy}>Reject</button>
                                                        </>
                                                    )}
                                                    {row.status === 'approved' && (
                                                        <>
                                                            <button type="button" className="btn btn-sm btn-outline-secondary me-1" onClick={() => void extendTest(row)} disabled={busy}>+3 days</button>
                                                            <button type="button" className="btn btn-sm btn-outline-danger" onClick={() => void revokeTest(row)} disabled={busy}>Revoke</button>
                                                        </>
                                                    )}
                                                    {!row.result_id && row.status !== 'pending' && row.status !== 'approved' && (
                                                        <span className="text-muted" style={{ fontSize: 12 }}>No result</span>
                                                    )}
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                            <AdminPagination
                                page={testPage}
                                totalPages={testTotalPages}
                                total={tests.length}
                                onChange={setTestPage}
                                itemLabel="attempts"
                            />
                        </div>

                        <div className="card border-0 shadow-sm mb-3">
                            <div className="card-header bg-white border-bottom py-3"><h6 className="mb-0 fw-bold">Surveys</h6></div>
                            <div className="table-responsive">
                                <table className="table mb-0" style={{ fontSize: 13 }}>
                                    <thead><tr><th>Taken</th><th>Country</th><th>Discipline</th><th>Intake</th><th>Rating</th><th className="text-end">Actions</th></tr></thead>
                                    <tbody>
                                        {detail.surveys.length === 0 ? <tr><td colSpan={6} className="text-muted text-center py-3">No surveys.</td></tr> : detail.surveys.map((row) => (
                                            <tr key={row.id}>
                                                <td>{fmt(row.created_at)}</td>
                                                <td>{row.country || '—'}</td>
                                                <td>{row.discipline || '—'}</td>
                                                <td>{row.intake || '—'}</td>
                                                <td>{row.rating ? '★'.repeat(row.rating) : '—'}</td>
                                                <td className="text-end">
                                                    <Link href={`/admin/surveys?id=${encodeURIComponent(row.id)}`} className="btn btn-sm btn-link p-1">View</Link>
                                                </td>
                                            </tr>
                                        ))}
                                    </tbody>
                                </table>
                            </div>
                        </div>

                        <div className="row g-3">
                            <div className="col-lg-6">
                                <div className="card border-0 shadow-sm h-100">
                                    <div className="card-header bg-white border-bottom py-3"><h6 className="mb-0 fw-bold">Payments</h6></div>
                                    <div className="table-responsive">
                                        <table className="table mb-0 align-middle" style={{ fontSize: 13 }}>
                                            <thead><tr><th>Plan</th><th>Amount</th><th>Status</th><th className="text-end">Actions</th></tr></thead>
                                            <tbody>
                                                {detail.orders.length === 0 ? <tr><td colSpan={4} className="text-muted text-center py-3">No payments.</td></tr> : detail.orders.map((row) => (
                                                    <tr key={row.id}>
                                                        <td>
                                                            <div className="fw-semibold">{row.plan_name}</div>
                                                            <div className="text-muted" style={{ fontSize: 11 }}>{fmt(row.created_at)}</div>
                                                        </td>
                                                        <td>₹{Number(row.amount).toFixed(2)}</td>
                                                        <td><Badge text={row.status} /></td>
                                                        <td className="text-end text-nowrap">
                                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => setViewOrder(row)}>View</button>
                                                            {row.status === 'pending' && (
                                                                <button type="button" className="btn btn-sm btn-link text-danger p-1" onClick={() => void cancelPayment(row)}>Cancel</button>
                                                            )}
                                                            {(row.status === 'paid' || row.status === 'partially_refunded') && refundable(row) > 0 && (
                                                                <button
                                                                    type="button"
                                                                    className="btn btn-sm btn-link text-danger p-1"
                                                                    onClick={() => { setRefundOpen(row); setRefundAmount(String(refundable(row))); setRefundReason(''); }}
                                                                >
                                                                    Refund
                                                                </button>
                                                            )}
                                                        </td>
                                                    </tr>
                                                ))}
                                            </tbody>
                                        </table>
                                    </div>
                                </div>
                            </div>
                            <div className="col-lg-6">
                                <div className="card border-0 shadow-sm h-100">
                                    <div className="card-header bg-white border-bottom py-3"><h6 className="mb-0 fw-bold">Enquiries</h6></div>
                                    <div className="table-responsive">
                                        <table className="table mb-0 align-middle" style={{ fontSize: 13 }}>
                                            <thead><tr><th>Date</th><th>Subject</th><th>Status</th><th className="text-end">Actions</th></tr></thead>
                                            <tbody>
                                                {detail.enquiries.length === 0 ? <tr><td colSpan={4} className="text-muted text-center py-3">No enquiries.</td></tr> : detail.enquiries.map((row) => (
                                                    <tr key={row.id}>
                                                        <td>{fmt(row.created_at)}</td>
                                                        <td style={{ maxWidth: 200 }} className="text-truncate">{row.subject || row.message}</td>
                                                        <td><Badge text={row.status} /></td>
                                                        <td className="text-end">
                                                            <button
                                                                type="button"
                                                                className="btn btn-sm btn-link p-1"
                                                                onClick={() => { setViewEnquiry(row); setReplyText(row.admin_reply || ''); }}
                                                            >
                                                                {row.admin_reply ? 'View reply' : 'View / reply'}
                                                            </button>
                                                        </td>
                                                    </tr>
                                                ))}
                                            </tbody>
                                        </table>
                                    </div>
                                </div>
                            </div>
                        </div>
                    </>
                )}
            </div>

            {/* Edit profile modal */}
            {editOpen && s && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog modal-lg modal-dialog-scrollable">
                        <form className="modal-content" onSubmit={saveProfile}>
                            <div className="modal-header">
                                <h5 className="modal-title">Edit profile</h5>
                                <button type="button" className="btn-close" onClick={() => setEditOpen(false)} />
                            </div>
                            <div className="modal-body">
                                <div className="row g-3">
                                    <div className="col-md-6">
                                        <label className="form-label">Full name</label>
                                        <input className="form-control" name="name" defaultValue={pf('full_name') || s.name} required />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Email</label>
                                        <input className="form-control" type="email" name="email" defaultValue={pf('email') || s.email} required />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Phone</label>
                                        <CountryPhoneInput
                                            name="phone"
                                            defaultValue={s.phone || pf('phone_number')}
                                            countryName={s.country}
                                        />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Country</label>
                                        <input className="form-control" name="country" defaultValue={s.country || pf('country')} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Student type</label>
                                        <input className="form-control" name="student_type" defaultValue={s.student_type || pf('student_type')} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Age</label>
                                        <input className="form-control" type="number" min={0} max={120} name="age" defaultValue={s.age || ''} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Gender</label>
                                        <select className="form-select" name="gender" defaultValue={pf('gender')}>
                                            <option value="">Select</option>
                                            <option value="Male">Male</option>
                                            <option value="Female">Female</option>
                                            <option value="Other">Other</option>
                                        </select>
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">Pincode</label>
                                        <input className="form-control" name="pincode" defaultValue={pf('postal_code')} />
                                    </div>
                                    <div className="col-12">
                                        <label className="form-label">Address</label>
                                        <input className="form-control" name="address" defaultValue={pf('address')} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">City</label>
                                        <input className="form-control" name="city" defaultValue={pf('city')} />
                                    </div>
                                    <div className="col-md-6">
                                        <label className="form-label">State</label>
                                        <input className="form-control" name="state" defaultValue={pf('state')} />
                                    </div>
                                </div>
                                <div className="text-muted mt-3" style={{ fontSize: 12 }}>
                                    Changing the email also changes the student&apos;s login. The new address must not belong to another account.
                                </div>
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setEditOpen(false)}>Cancel</button>
                                <button type="submit" className="btn btn-primary" disabled={busy}>Save changes</button>
                            </div>
                        </form>
                    </div>
                </div>
            )}

            {/* Payment detail modal */}
            {viewOrder && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">Payment {viewOrder.id}</h5>
                                <button type="button" className="btn-close" onClick={() => setViewOrder(null)} />
                            </div>
                            <div className="modal-body" style={{ fontSize: 14 }}>
                                <div className="d-flex justify-content-between py-1"><span className="text-muted">Plan</span><strong>{viewOrder.plan_name}</strong></div>
                                <div className="d-flex justify-content-between py-1"><span className="text-muted">Amount</span><strong>₹{Number(viewOrder.amount).toFixed(2)}</strong></div>
                                <div className="d-flex justify-content-between py-1"><span className="text-muted">Type</span><span className="text-capitalize">{viewOrder.change_type}</span></div>
                                <div className="d-flex justify-content-between py-1"><span className="text-muted">Status</span><Badge text={viewOrder.status} /></div>
                                <div className="d-flex justify-content-between py-1"><span className="text-muted">Method</span><span>{viewOrder.payment_method || '—'}</span></div>
                                <div className="d-flex justify-content-between py-1"><span className="text-muted">Created</span><span>{fmt(viewOrder.created_at)}</span></div>
                                <div className="d-flex justify-content-between py-1"><span className="text-muted">Paid</span><span>{fmt(viewOrder.paid_at)}</span></div>
                                <div className="d-flex justify-content-between py-1"><span className="text-muted">Effective</span><span>{fmt(viewOrder.effective_at)}</span></div>
                                {viewOrder.refunded_at && (
                                    <>
                                        <hr />
                                        <div className="d-flex justify-content-between py-1"><span className="text-muted">Refunded</span><span>{fmt(viewOrder.refunded_at)}</span></div>
                                        <div className="d-flex justify-content-between py-1"><span className="text-muted">Total refunded</span><strong>₹{Number(viewOrder.refund_amount || 0).toFixed(2)}</strong></div>
                                        <div className="d-flex justify-content-between py-1"><span className="text-muted">Reason</span><span>{viewOrder.refund_reason || '—'}</span></div>
                                        <div className="d-flex justify-content-between py-1"><span className="text-muted">By</span><span>{viewOrder.refunded_by || '—'}</span></div>
                                    </>
                                )}
                            </div>
                            <div className="modal-footer">
                                {(viewOrder.status === 'paid' || viewOrder.status === 'partially_refunded') && refundable(viewOrder) > 0 && (
                                    <button
                                        type="button"
                                        className="btn btn-outline-danger"
                                        onClick={() => { setRefundOpen(viewOrder); setViewOrder(null); setRefundAmount(String(refundable(viewOrder))); setRefundReason(''); }}
                                    >
                                        Refund
                                    </button>
                                )}
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setViewOrder(null)}>Close</button>
                            </div>
                        </div>
                    </div>
                </div>
            )}

            {/* Refund modal */}
            {refundOpen && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">Refund payment</h5>
                                <button type="button" className="btn-close" onClick={() => setRefundOpen(null)} />
                            </div>
                            <div className="modal-body">
                                <p className="text-muted" style={{ fontSize: 13 }}>
                                    Partial refunds are allowed. The plan is revoked only when the order is refunded in full. No payment-gateway call is made.
                                </p>
                                <div className="mb-3">
                                    <label className="form-label">Amount (max ₹{refundable(refundOpen).toFixed(2)})</label>
                                    <input className="form-control" type="number" min={0} step="0.01" max={refundable(refundOpen)}
                                        value={refundAmount} onChange={(e) => setRefundAmount(e.target.value)} />
                                </div>
                                <div>
                                    <label className="form-label">Reason</label>
                                    <textarea className="form-control" rows={3} value={refundReason} onChange={(e) => setRefundReason(e.target.value)} />
                                </div>
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setRefundOpen(null)}>Cancel</button>
                                <button type="button" className="btn btn-danger" onClick={() => void refundPayment()} disabled={busy}>Refund</button>
                            </div>
                        </div>
                    </div>
                </div>
            )}

            <div className="card border-0 shadow-sm mt-3">
                <div className="card-header bg-white border-bottom py-3 d-flex justify-content-between align-items-center">
                    <h6 className="mb-0 fw-bold"><i className="fas fa-note-sticky me-2 text-warning" />Internal notes</h6>
                    <span className="text-muted" style={{ fontSize: 12 }}>Only admins can see these</span>
                </div>
                <div className="card-body">
                    <div className="d-flex gap-2 mb-3">
                        <textarea className="form-control" rows={2} placeholder="Add a note about this student…" value={noteText} onChange={(e) => setNoteText(e.target.value)} />
                        <button type="button" className="btn btn-primary align-self-end" onClick={() => void addNote()} disabled={busy || !noteText.trim()}>Add</button>
                    </div>
                    {notes.length === 0 ? (
                        <div className="text-muted" style={{ fontSize: 13 }}>No notes yet.</div>
                    ) : (
                        <div className="d-grid gap-2">
                            {notes.map((n) => (
                                <div key={n.id} className="p-3 rounded" style={{ background: '#fffbeb', borderLeft: '3px solid #f59e0b' }}>
                                    <div className="d-flex justify-content-between gap-2">
                                        <div style={{ whiteSpace: 'pre-wrap', fontSize: 13 }}>{n.note}</div>
                                        <button type="button" className="btn btn-sm btn-link text-danger p-0" onClick={() => void deleteNote(n.id)}>Delete</button>
                                    </div>
                                    <div className="text-muted mt-1" style={{ fontSize: 11 }}>{n.created_by || 'admin'} · {fmt(n.created_at)}</div>
                                </div>
                            ))}
                        </div>
                    )}
                </div>
            </div>

            {/* Enquiry modal */}
            {viewEnquiry && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog modal-lg">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">{viewEnquiry.subject || 'Enquiry'}</h5>
                                <button type="button" className="btn-close" onClick={() => setViewEnquiry(null)} />
                            </div>
                            <div className="modal-body">
                                <div className="text-muted mb-2" style={{ fontSize: 12 }}>
                                    {viewEnquiry.name} · {viewEnquiry.email} · {fmt(viewEnquiry.created_at)} · <Badge text={viewEnquiry.status} />
                                </div>
                                <div className="p-3 rounded mb-3" style={{ background: '#f8fafc', whiteSpace: 'pre-wrap' }}>
                                    {viewEnquiry.message}
                                </div>
                                {viewEnquiry.admin_reply && (
                                    <div className="alert alert-info" style={{ fontSize: 13 }}>
                                        <div className="fw-semibold mb-1">Replied {fmt(viewEnquiry.replied_at)} by {viewEnquiry.replied_by}</div>
                                        <div style={{ whiteSpace: 'pre-wrap' }}>{viewEnquiry.admin_reply}</div>
                                    </div>
                                )}
                                <label className="form-label">Reply</label>
                                <textarea className="form-control" rows={4} value={replyText} onChange={(e) => setReplyText(e.target.value)}
                                    placeholder="Type the reply to save on this enquiry…" />
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setViewEnquiry(null)}>Close</button>
                                <button type="button" className="btn btn-primary" onClick={() => void replyEnquiry()} disabled={busy || !replyText.trim()}>
                                    Save reply
                                </button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
            {emailOpen && (
                <div className="modal d-block" tabIndex={-1} style={{ backgroundColor: 'rgba(15,23,42,.5)' }}>
                    <div className="modal-dialog modal-lg">
                        <div className="modal-content">
                            <div className="modal-header">
                                <h5 className="modal-title">Email {s?.name || s?.email}</h5>
                                <button type="button" className="btn-close" onClick={() => setEmailOpen(false)} />
                            </div>
                            <div className="modal-body">
                                <div className="mb-3">
                                    <label className="form-label">Subject</label>
                                    <input className="form-control" value={emailSubject} onChange={(e) => setEmailSubject(e.target.value)} placeholder="Your TRU application — next steps" />
                                </div>
                                <div>
                                    <label className="form-label">Message</label>
                                    <textarea className="form-control" rows={7} value={emailBody} onChange={(e) => setEmailBody(e.target.value)} placeholder="Write to the student…" />
                                </div>
                            </div>
                            <div className="modal-footer">
                                <button type="button" className="btn btn-outline-secondary" onClick={() => setEmailOpen(false)}>Cancel</button>
                                <button type="button" className="btn btn-primary" onClick={() => void sendEmail()} disabled={busy || !emailSubject.trim() || !emailBody.trim()}>Send email</button>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </AdminLayout>
    );
}
