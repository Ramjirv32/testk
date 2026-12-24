'use client';

import { useCallback, useEffect, useState } from 'react';
import { useAuth } from '@/contexts/AuthContext';
import AdminLayout from '@/components/admin/AdminLayout';
import AdminPagination from '@/components/admin/AdminPagination';
import { API_URL } from '@/lib/config';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { formatAdminDateTime } from '@/lib/admin-time';

interface Invoice {
    id: string;
    invoice_no: string;
    receipt_no: string;
    order_id: string;
    user_id: string;
    user_name?: string;
    user_email?: string;
    currency: string;
    total: number;
    amount_paid: number;
    gst_percent: number;
    status: string;
    payment_method?: string;
    issued_at: string;
    paid_at: string;
    email_sent_at?: string;
    email_error?: string;
    refunded_amount?: number;
    credit_note_no?: string;
    lines?: { description: string; qty: number; unit_price: number; amount: number }[];
}

interface Settings {
    seller: {
        company_name: string;
        legal_name: string;
        address_line1: string;
        address_line2: string;
        city: string;
        state: string;
        state_code: string;
        pincode: string;
        country: string;
        email: string;
        phone: string;
        website: string;
        gstin: string;
        pan: string;
        cin: string;
        sac: string;
    };
    invoice_prefix: string;
    receipt_prefix: string;
    gst_percent: number;
    prices_include_gst: boolean;
    currency: string;
    terms: string;
    footer_note: string;
    support_email: string;
    send_email_on_paid: boolean;
}

const emptySettings: Settings = {
    seller: {
        company_name: 'Top Ranking University', legal_name: 'Top Ranking University',
        address_line1: '', address_line2: '', city: '', state: '', state_code: '', pincode: '',
        country: 'India', email: '', phone: '', website: '', gstin: '', pan: '', cin: '', sac: '',
    },
    invoice_prefix: 'TRU', receipt_prefix: 'RCPT', gst_percent: 0,
    prices_include_gst: true, currency: 'INR', terms: '', footer_note: '',
    support_email: '', send_email_on_paid: true,
};

const money = (currency: string, amount: number) =>
    `${currency === 'INR' ? '₹' : currency + ' '}${Number(amount || 0).toLocaleString('en-IN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;

export default function AdminInvoicesPage() {
    const { user, token, canAccessAdmin, isLoading } = useAuth();
    const [tab, setTab] = useState<'invoices' | 'settings'>('invoices');
    const [rows, setRows] = useState<Invoice[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [notice, setNotice] = useState('');
    const [search, setSearch] = useState('');
    const [status, setStatus] = useState('');
    const [from, setFrom] = useState('');
    const [to, setTo] = useState('');
    const [page, setPage] = useState(1);
    const [total, setTotal] = useState(0);
    const [totalPages, setTotalPages] = useState(1);

    // Deleting/actioning the last row of the last page can leave a page past
    // the end; step back instead of showing "Page 2 of 1".
    useEffect(() => {
        if (page > totalPages) setPage(totalPages);
    }, [page, totalPages]);
    const [busyId, setBusyId] = useState('');
    const [settings, setSettings] = useState<Settings>(emptySettings);
    const [saving, setSaving] = useState(false);
    const pageSize = 20;

    const load = useCallback(async () => {
        setLoading(true);
        setError('');
        try {
            const qs = new URLSearchParams();
            if (search.trim()) qs.set('q', search.trim());
            if (status) qs.set('status', status);
            if (from) qs.set('from', from);
            if (to) qs.set('to', to);
            qs.set('page', String(page));
            qs.set('limit', String(pageSize));
            const res = await fetch(`${API_URL}/api/admin/invoices?${qs.toString()}`, { credentials: 'include' });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            const data = await res.json();
            setRows(Array.isArray(data?.invoices) ? data.invoices : []);
            setTotal(Number(data?.total) || 0);
            setTotalPages(Math.max(1, Number(data?.totalPages) || 1));
        } catch {
            setError('Could not load invoices.');
        } finally {
            setLoading(false);
        }
    }, [search, status, from, to, page]);

    const loadSettings = useCallback(async () => {
        try {
            const res = await fetch(`${API_URL}/api/admin/billing-settings`, { credentials: 'include' });
            if (!res.ok) return;
            const data = await res.json();
            if (data?.settings) {
                setSettings({
                    ...emptySettings,
                    ...data.settings,
                    seller: { ...emptySettings.seller, ...(data.settings.seller || {}) },
                });
            }
        } catch { /* keep defaults */ }
    }, []);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        void loadSettings();
    }, [token, canAccessAdmin, loadSettings]);

    useEffect(() => {
        if (!token || !canAccessAdmin()) return;
        if (tab === 'invoices') {
            const t = setTimeout(() => void load(), 250);
            return () => clearTimeout(t);
        }
    }, [token, canAccessAdmin, tab, load]);

    useEffect(() => { setPage(1); }, [search, status, from, to]);

    const download = (row: Invoice, kind: 'invoice' | 'receipt') => {
        window.open(`${API_URL}/api/admin/invoices/${encodeURIComponent(row.id)}/download?kind=${kind}`, '_blank');
    };

    const openCreditNote = async (row: Invoice) => {
        setError(''); setNotice('');
        try {
            const res = await fetch(`${API_URL}/api/admin/invoices/${encodeURIComponent(row.id)}`, { credentials: 'include' });
            const body = await res.json().catch(() => null);
            const note = body?.credit_notes?.[0];
            if (!res.ok || !note?.id) { setError('No credit note is recorded for this invoice.'); return; }
            window.open(`${API_URL}/api/admin/credit-notes/${encodeURIComponent(note.id)}/download`, '_blank');
        } catch { setError('Could not open the credit note.'); }
    };

    const resend = async (row: Invoice) => {
        setBusyId(row.id);
        setError(''); setNotice('');
        try {
            const res = await fetch(`${API_URL}/api/admin/invoices/${encodeURIComponent(row.id)}/resend`, {
                method: 'POST', credentials: 'include',
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || safeApiErrorMessage(res.status)); return; }
            setNotice(body?.message || 'Email sent.');
            await load();
        } catch { setError('Could not send the email.'); } finally { setBusyId(''); }
    };

    const regenerate = async (row: Invoice) => {
        setBusyId(row.id);
        setError(''); setNotice('');
        try {
            const res = await fetch(`${API_URL}/api/admin/invoices/${encodeURIComponent(row.id)}/regenerate`, {
                method: 'POST', credentials: 'include',
            });
            if (!res.ok) { setError(safeApiErrorMessage(res.status)); return; }
            setNotice('Documents regenerated with the current template.');
        } catch { setError('Could not regenerate the documents.'); } finally { setBusyId(''); }
    };

    const saveSettings = async () => {
        setSaving(true);
        setError(''); setNotice('');
        try {
            const res = await fetch(`${API_URL}/api/admin/billing-settings`, {
                method: 'PUT',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify(settings),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) { setError(body?.error || safeApiErrorMessage(res.status)); return; }
            setNotice('Billing settings saved.');
            if (body?.settings) setSettings(body.settings);
        } catch { setError('Could not save the settings.'); } finally { setSaving(false); }
    };

    const setSeller = (key: keyof Settings['seller'], value: string) =>
        setSettings((s) => ({ ...s, seller: { ...s.seller, [key]: value } }));

    const exportCSV = () => {
        const esc = (v: unknown) => `"${String(v ?? '').replace(/"/g, '""')}"`;
        const header = ['Invoice', 'Receipt', 'Student', 'Email', 'Description', 'Amount', 'GST %', 'Status', 'Method', 'Paid at', 'Email sent', 'Credit note'];
        const lines = rows.map((r) => [
            r.invoice_no, r.receipt_no, r.user_name, r.user_email,
            r.lines?.[0]?.description, r.amount_paid, r.gst_percent, r.status,
            r.payment_method, r.paid_at, r.email_sent_at, r.credit_note_no,
        ].map(esc).join(','));
        const blob = new Blob([[header.map(esc).join(','), ...lines].join('\n')], { type: 'text/csv;charset=utf-8;' });
        const a = document.createElement('a');
        a.href = URL.createObjectURL(blob);
        a.download = `invoices-page-${page}.csv`;
        a.click();
        URL.revokeObjectURL(a.href);
    };

    if (isLoading) return null;
    if (!user || !canAccessAdmin()) return null;

    return (
        <AdminLayout>
            <div className="mb-4">
                <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                    <div>
                        <h3 className="mb-1" style={{ color: '#070642', fontWeight: 700, fontSize: 24 }}>
                            <i className="fas fa-file-invoice-dollar me-2" /> Invoices &amp; Receipts
                        </h3>
                        <p className="text-muted mb-0" style={{ fontSize: 13 }}>
                            Every paid order gets an invoice + receipt, stored immutably and emailed to the student.
                        </p>
                    </div>
                    <ul className="nav nav-pills gap-2">
                        <li className="nav-item">
                            <button className={`nav-link ${tab === 'invoices' ? 'active' : ''}`} onClick={() => setTab('invoices')} type="button">Documents</button>
                        </li>
                        <li className="nav-item">
                            <button className={`nav-link ${tab === 'settings' ? 'active' : ''}`} onClick={() => setTab('settings')} type="button">Billing settings</button>
                        </li>
                    </ul>
                </div>

                {error && <div className="alert alert-danger">{error}</div>}
                {notice && <div className="alert alert-success">{notice}</div>}

                {tab === 'invoices' ? (
                    <>
                        <div className="d-flex justify-content-between align-items-center mb-3 flex-wrap gap-2">
                            <div className="d-flex gap-2 flex-wrap">
                                <input className="form-control form-control-sm" style={{ width: 250 }} placeholder="Search invoice, receipt, student…" value={search} onChange={(e) => setSearch(e.target.value)} />
                                <input type="date" className="form-control form-control-sm" style={{ width: 150 }} value={from} onChange={(e) => setFrom(e.target.value)} title="From date" />
                                <input type="date" className="form-control form-control-sm" style={{ width: 150 }} value={to} onChange={(e) => setTo(e.target.value)} title="To date" />
                                <select className="form-select form-select-sm" style={{ width: 150 }} value={status} onChange={(e) => setStatus(e.target.value)}>
                                    <option value="">All status</option>
                                    <option value="paid">Paid</option>
                                    <option value="partially_refunded">Partially refunded</option>
                                    <option value="refunded">Refunded</option>
                                </select>
                            </div>
                            <div className="d-flex gap-2">
                                <button type="button" className="btn btn-sm btn-outline-secondary" disabled={loading} onClick={() => void load()}>
                                    <i className="fas fa-sync-alt me-2" /> Refresh
                                </button>
                                <button type="button" className="btn btn-sm btn-outline-secondary" onClick={exportCSV} disabled={loading || rows.length === 0}>
                                    <i className="fas fa-download me-2" /> Export
                                </button>
                            </div>
                        </div>

                        <div className="card border-0 shadow-sm">
                            <div className="table-responsive">
                                <table className="table table-hover mb-0 align-middle" style={{ fontSize: 13 }}>
                                    <thead style={{ backgroundColor: '#f9fafb' }}>
                                        <tr>
                                            <th style={{ padding: '12px 14px' }}>Invoice</th>
                                            <th style={{ padding: '12px 14px' }}>Student</th>
                                            <th style={{ padding: '12px 14px' }}>Description</th>
                                            <th style={{ padding: '12px 14px' }}>Amount</th>
                                            <th style={{ padding: '12px 14px' }}>Status</th>
                                            <th style={{ padding: '12px 14px' }}>Paid at</th>
                                            <th style={{ padding: '12px 14px' }}>Email</th>
                                            <th style={{ padding: '12px 14px', textAlign: 'center' }}>Actions</th>
                                        </tr>
                                    </thead>
                                    <tbody>
                                        {loading ? <tr><td colSpan={8} className="text-center py-4 text-muted">Loading invoices…</td></tr>
                                            : rows.length === 0 ? <tr><td colSpan={8} className="text-center py-4 text-muted">No invoices yet. They are created automatically when a payment is confirmed.</td></tr>
                                            : rows.map((row) => (
                                                <tr key={row.id}>
                                                    <td style={{ padding: '10px 14px' }}>
                                                        <div style={{ fontWeight: 600 }}>{row.invoice_no}</div>
                                                        <div className="text-muted" style={{ fontSize: 11 }}>{row.receipt_no}</div>
                                                    </td>
                                                    <td style={{ padding: '10px 14px' }}>
                                                        <div style={{ fontWeight: 600 }}>{row.user_name || row.user_email}</div>
                                                        <div className="text-muted" style={{ fontSize: 11 }}>{row.user_email}</div>
                                                    </td>
                                                    <td style={{ padding: '10px 14px', maxWidth: 280 }}>{row.lines?.[0]?.description || '—'}</td>
                                                    <td style={{ padding: '10px 14px', whiteSpace: 'nowrap' }}>{money(row.currency, row.amount_paid)}</td>
                                                    <td style={{ padding: '10px 14px' }}>
                                                        <span className={`badge ${row.status === 'paid' ? 'bg-success' : row.status === 'partially_refunded' ? 'bg-warning text-dark' : 'bg-danger'} text-capitalize`}>{row.status.replace('_', ' ')}</span>
                                                        {row.credit_note_no && <div className="text-muted mt-1" style={{ fontSize: 10 }}>{row.credit_note_no}</div>}
                                                    </td>
                                                    <td style={{ padding: '10px 14px', whiteSpace: 'nowrap' }}>{formatAdminDateTime(row.paid_at)}</td>
                                                    <td style={{ padding: '10px 14px' }}>
                                                        {row.email_error ? (
                                                            <span className="text-danger" style={{ fontSize: 11 }} title={row.email_error}>Failed</span>
                                                        ) : row.email_sent_at ? (
                                                            <span className="text-success" style={{ fontSize: 11 }}>Sent</span>
                                                        ) : (
                                                            <span className="text-muted" style={{ fontSize: 11 }}>Not sent</span>
                                                        )}
                                                    </td>
                                                    <td style={{ padding: '10px 14px', textAlign: 'center' }}>
                                                        <div className="d-flex gap-1 justify-content-center flex-wrap">
                                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => download(row, 'invoice')}>Invoice</button>
                                                            <button type="button" className="btn btn-sm btn-link p-1" onClick={() => download(row, 'receipt')}>Receipt</button>
                                                            <button type="button" className="btn btn-sm btn-link p-1" disabled={busyId === row.id} onClick={() => void resend(row)}>Resend</button>
                                                            <button type="button" className="btn btn-sm btn-link p-1 text-secondary" disabled={busyId === row.id} onClick={() => void regenerate(row)}>Rebuild</button>
                                                            {row.credit_note_no && (
                                                                <button type="button" className="btn btn-sm btn-link p-1 text-danger" onClick={() => void openCreditNote(row)}>Credit note</button>
                                                            )}
                                                        </div>
                                                    </td>
                                                </tr>
                                            ))}
                                    </tbody>
                                </table>
                            </div>
                            <AdminPagination page={page} totalPages={totalPages} total={total} onChange={setPage} itemLabel="invoices" />
                        </div>
                    </>
                ) : (
                    <div className="row g-3">
                        <div className="col-lg-8">
                            <div className="card border-0 shadow-sm">
                                <div className="card-body">
                                    <h5 className="mb-3" style={{ fontWeight: 700 }}>Seller details</h5>
                                    <div className="row g-3">
                                        {([
                                            ['company_name', 'Company / brand name'],
                                            ['legal_name', 'Legal entity name'],
                                            ['address_line1', 'Address line 1'],
                                            ['address_line2', 'Address line 2'],
                                            ['city', 'City'],
                                            ['state', 'State'],
                                            ['state_code', 'State code (e.g. 33)'],
                                            ['pincode', 'Pincode'],
                                            ['country', 'Country'],
                                            ['email', 'Billing email'],
                                            ['phone', 'Phone'],
                                            ['website', 'Website'],
                                            ['gstin', 'GSTIN (leave blank if not registered)'],
                                            ['pan', 'PAN'],
                                            ['cin', 'CIN'],
                                            ['sac', 'SAC code'],
                                        ] as [keyof Settings['seller'], string][]).map(([key, label]) => (
                                            <div className="col-md-6" key={key}>
                                                <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>{label}</label>
                                                <input
                                                    className="form-control form-control-sm"
                                                    value={settings.seller[key] || ''}
                                                    onChange={(e) => setSeller(key, e.target.value)}
                                                    placeholder={key === 'gstin' ? '22AAAAA0000A1Z5' : ''}
                                                />
                                            </div>
                                        ))}
                                    </div>

                                    <hr className="my-4" />
                                    <h5 className="mb-3" style={{ fontWeight: 700 }}>Numbering &amp; tax</h5>
                                    <div className="row g-3">
                                        <div className="col-md-4">
                                            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>Invoice prefix</label>
                                            <input className="form-control form-control-sm" value={settings.invoice_prefix} onChange={(e) => setSettings({ ...settings, invoice_prefix: e.target.value })} />
                                        </div>
                                        <div className="col-md-4">
                                            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>Receipt prefix</label>
                                            <input className="form-control form-control-sm" value={settings.receipt_prefix} onChange={(e) => setSettings({ ...settings, receipt_prefix: e.target.value })} />
                                        </div>
                                        <div className="col-md-4">
                                            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>Currency</label>
                                            <select className="form-select form-select-sm" value={settings.currency} onChange={(e) => setSettings({ ...settings, currency: e.target.value })}>
                                                <option value="INR">INR (₹)</option>
                                                <option value="USD">USD ($)</option>
                                            </select>
                                        </div>
                                        <div className="col-md-4">
                                            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>GST %</label>
                                            <input type="number" min={0} max={100} className="form-control form-control-sm" value={settings.gst_percent} onChange={(e) => setSettings({ ...settings, gst_percent: Number(e.target.value) })} />
                                        </div>
                                        <div className="col-md-8 d-flex align-items-end gap-4">
                                            <div className="form-check">
                                                <input className="form-check-input" type="checkbox" id="incl" checked={settings.prices_include_gst} onChange={(e) => setSettings({ ...settings, prices_include_gst: e.target.checked })} />
                                                <label className="form-check-label" htmlFor="incl" style={{ fontSize: 12 }}>Plan prices include GST (recommended)</label>
                                            </div>
                                            <div className="form-check">
                                                <input className="form-check-input" type="checkbox" id="sendmail" checked={settings.send_email_on_paid} onChange={(e) => setSettings({ ...settings, send_email_on_paid: e.target.checked })} />
                                                <label className="form-check-label" htmlFor="sendmail" style={{ fontSize: 12 }}>Email documents on payment</label>
                                            </div>
                                        </div>
                                        <div className="col-md-6">
                                            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>Support email</label>
                                            <input className="form-control form-control-sm" value={settings.support_email} onChange={(e) => setSettings({ ...settings, support_email: e.target.value })} />
                                        </div>
                                        <div className="col-12">
                                            <label className="form-label" style={{ fontSize: 12, fontWeight: 600 }}>Terms / footer note</label>
                                            <textarea className="form-control form-control-sm" rows={2} value={settings.terms} onChange={(e) => setSettings({ ...settings, terms: e.target.value })} />
                                        </div>
                                    </div>

                                    <div className="d-flex gap-2 mt-4">
                                        <button className="btn btn-primary btn-sm" onClick={() => void saveSettings()} disabled={saving}>
                                            {saving ? 'Saving…' : 'Save settings'}
                                        </button>
                                        <button className="btn btn-outline-secondary btn-sm" type="button" onClick={() => window.open(`${API_URL}/api/admin/invoices/preview?kind=invoice`, '_blank')}>
                                            Preview invoice
                                        </button>
                                        <button className="btn btn-outline-secondary btn-sm" type="button" onClick={() => window.open(`${API_URL}/api/admin/invoices/preview?kind=receipt`, '_blank')}>
                                            Preview receipt
                                        </button>
                                    </div>
                                </div>
                            </div>
                        </div>
                        <div className="col-lg-4">
                            <div className="card border-0 shadow-sm">
                                <div className="card-body" style={{ fontSize: 13 }}>
                                    <h6 className="fw-bold mb-2">How numbering works</h6>
                                    <p className="text-muted mb-2">
                                        Numbers look like <code>{settings.invoice_prefix || 'TRU'}/2026-27/000001</code> and reset every financial year (1 April).
                                    </p>
                                    <h6 className="fw-bold mb-2 mt-3">GST</h6>
                                    <p className="text-muted mb-0">
                                        {settings.seller.gstin
                                            ? 'A GSTIN is set, so documents are issued as a Tax Invoice with CGST/SGST or IGST.'
                                            : 'Without a GSTIN the document is a commercial Invoice + Payment Receipt and no tax lines are printed.'}
                                    </p>
                                    <h6 className="fw-bold mb-2 mt-3">Immutability</h6>
                                    <p className="text-muted mb-0">
                                        Each document is stored as a PDF when issued. Changing plans or settings later never alters past invoices.
                                    </p>
                                </div>
                            </div>
                        </div>
                    </div>
                )}
            </div>
        </AdminLayout>
    );
}
