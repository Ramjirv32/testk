'use client';

import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { API_URL } from '@/lib/config';

/**
 * Plans & Billing. The old Laravel app only rendered inert plan cards; this
 * page adds an explicit checkout → confirm step. Payment is collected offline
 * now (no gateway), upgrades apply immediately and downgrades are scheduled
 * for the end of the current cycle.
 */

interface Plan {
    id: string;
    plan_name: string;
    plan_amount: number;
    final_amount: number;
    plan_details: string;
    plan_status: string;
    plan_duration: number;
    duration_type: string;
    discount_percent: number;
    find_your_fit_limit: number;
    search_university_limit: number;
    features?: string[];
    is_current: boolean;
}

interface CurrentPlan {
    plan_id?: string;
    plan_name?: string;
    plan_amount?: number;
    plan_start_date?: string;
    plan_end_date?: string;
    plan_duration?: number;
    duration_type?: string;
    status?: string;
    payment_method?: string;
    find_your_fit_limit?: number;
    surveys_used?: number;
    percent_used?: number;
    pending_plan_id?: string;
    pending_plan_name?: string;
    pending_effective_at?: string;
    active_until?: string;
    discontinued?: boolean;
}

interface Order {
    id: string;
    plan_id: string;
    plan_name: string;
    from_plan_name?: string;
    change_type: string;
    amount: number;
    currency: string;
    status: string;
    payment_method: string;
    created_at: string;
    paid_at?: string;
    effective_at: string;
}

interface InvoiceRow {
    id: string;
    invoice_no: string;
    receipt_no: string;
    currency: string;
    amount_paid: number;
    status: string;
    paid_at: string;
    issued_at: string;
    credit_note_no?: string;
    refunded_amount?: number;
    lines?: { description: string }[];
}

interface Checkout {
    order: Order;
    current_plan?: CurrentPlan | null;
    plan: Plan;
}

// Orders carry their own currency — hardcoding ₹ mislabels non-INR orders.
const CURRENCY_SYMBOLS: Record<string, string> = { INR: '₹', USD: '$', EUR: '€', GBP: '£', AUD: 'A$', CAD: 'C$' };
function money(value?: number, currency?: string) {
    const code = (currency || 'INR').toUpperCase();
    const symbol = CURRENCY_SYMBOLS[code] || `${code} `;
    return `${symbol}${Number(value || 0).toFixed(2)}`;
}

function fmt(value?: string) {
    if (!value) return '—';
    const d = new Date(value);
    if (isNaN(d.getTime()) || d.getUTCFullYear() < 2000) return '—';
    return d.toLocaleDateString('en-GB', { day: '2-digit', month: 'short', year: 'numeric' });
}

export default function PlansPage() {
    const [plans, setPlans] = useState<Plan[]>([]);
    const [current, setCurrent] = useState<CurrentPlan | null>(null);
    const [orders, setOrders] = useState<Order[]>([]);
    const [invoices, setInvoices] = useState<InvoiceRow[]>([]);
    const [loading, setLoading] = useState(true);
    const [notice, setNotice] = useState<string | null>(null);
    const [noticeType, setNoticeType] = useState<'success' | 'error'>('success');
    const [error, setError] = useState<string | null>(null);
    const [checkout, setCheckout] = useState<Checkout | null>(null);
    const [starting, setStarting] = useState<string | null>(null);
    const [paying, setPaying] = useState(false);

    const load = useCallback(async () => {
        setLoading(true);
        setError(null);
        try {
            const [plansRes, currentRes, ordersRes, invoicesRes] = await Promise.all([
                fetch(`${API_URL}/api/subscription/plans`, { credentials: 'include' }),
                fetch(`${API_URL}/api/subscription/current`, { credentials: 'include' }),
                fetch(`${API_URL}/api/subscription/orders`, { credentials: 'include' }),
                fetch(`${API_URL}/api/subscription/invoices`, { credentials: 'include' }),
            ]);
            if (plansRes.ok) {
                const data = await plansRes.json();
                setPlans(Array.isArray(data?.plans) ? data.plans : []);
            }
            if (currentRes.ok) {
                const data = await currentRes.json();
                setCurrent(data?.subscription ?? null);
            }
            if (ordersRes.ok) {
                const data = await ordersRes.json();
                setOrders(Array.isArray(data?.orders) ? data.orders : []);
            }
            if (invoicesRes.ok) {
                const data = await invoicesRes.json();
                setInvoices(Array.isArray(data?.invoices) ? data.invoices : []);
            }
            if (!plansRes.ok) setError('Could not load the plans. Please try again.');
            // Partial failures must not masquerade as "No active plan" or an empty
            // billing history — the user would think they have no plan when they do.
            if (!currentRes.ok || !ordersRes.ok) {
                setError((prev) => prev
                    ? prev + ' Some billing details also failed to load — what you see may be incomplete.'
                    : 'Some billing details failed to load — what you see may be incomplete. Please try again.');
            }
        } catch {
            setError('Could not load billing details. Please check your connection.');
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        void load();
    }, [load]);

    const startCheckout = async (plan: Plan) => {
        setStarting(plan.id);
        setNotice(null);
        try {
            const res = await fetch(`${API_URL}/api/subscription/checkout`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ plan_id: plan.id }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                setNotice(body?.error || 'Could not start checkout. Please try again.');
                return;
            }
            setCheckout(body as Checkout);
        } catch {
            setNoticeType('error');
            setNotice('Could not start checkout. Please try again.');
        } finally {
            setStarting(null);
        }
    };

    const pay = async () => {
        if (!checkout) return;
        setPaying(true);
        try {
            const res = await fetch(`${API_URL}/api/subscription/confirm`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ order_id: checkout.order.id }),
            });
            const body = await res.json().catch(() => null);
            if (!res.ok) {
                setNotice(body?.error || 'Payment could not be confirmed. Please try again.');
                return;
            }
            const order = checkout.order;
            setCheckout(null);
            setNotice(
                order.change_type === 'downgrade'
                    ? `Payment confirmed. ${order.plan_name} starts on ${fmt(order.effective_at)}.`
                    : `Payment confirmed. Your plan is now ${order.plan_name}.`
            );
            await load();
        } catch {
            setNoticeType('error');
            setNotice('Payment could not be confirmed. Please try again.');
        } finally {
            setPaying(false);
        }
    };

    const cancelOrder = async (order: Order) => {
        if (!confirm(`Cancel the pending ${order.plan_name} order?`)) return;
        try {
            const res = await fetch(`${API_URL}/api/subscription/orders/${encodeURIComponent(order.id)}/cancel`, {
                method: 'POST', credentials: 'include',
            });
            if (!res.ok) { setNoticeType('error');
            setNotice('Could not cancel the order.'); return; }
            setNoticeType('success');
            setNotice('Order cancelled.');
            await load();
        } catch { setNoticeType('error');
            setNotice('Could not cancel the order.'); }
    };

    const pendingLabel = current?.pending_plan_name
        ? `Downgrade to ${current.pending_plan_name} on ${fmt(current.pending_effective_at)}`
        : null;

    return (
        <div className="analytics-report">
            <div className="d-flex justify-content-between align-items-center mb-3">
                <h3 className="mb-0">Plans &amp; Billing</h3>
                <Link href="/student" className="btn btn-outline-secondary btn-sm">
                    <i className="fa-solid fa-arrow-left me-2" /> Back to Dashboard
                </Link>
            </div>

            {notice && <div className={`alert ${noticeType === 'error' ? 'alert-danger' : 'alert-success'}`} role={noticeType === 'error' ? 'alert' : 'status'}>{notice}</div>}
            {error && <div className="alert alert-danger">{error}</div>}

            <div className="card mb-4" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                <div className="card-body">
                    <div className="d-flex flex-wrap justify-content-between align-items-center gap-3">
                        <div>
                            <div className="text-muted" style={{ fontSize: 12, textTransform: 'uppercase', letterSpacing: 0.5 }}>
                                Current Plan
                            </div>
                            <h4 className="mb-1" style={{ color: '#070642' }}>
                                {loading ? 'Loading…' : current?.plan_name || 'No active plan'}
                            </h4>
                            <div className="text-muted" style={{ fontSize: 13 }}>
                                {current
                                    ? `${current.plan_start_date || '—'} → ${current.plan_end_date || 'Lifetime'}`
                                    : 'Choose a plan below to get started.'}
                            </div>
                            {current?.discontinued && (
                                <div className="alert alert-warning py-1 px-2 mt-2 mb-0" style={{ fontSize: 12 }}>
                                    <i className="fa-solid fa-circle-info me-1" />
                                    This plan was discontinued. You keep access until {current.plan_end_date || 'the paid end date'}, then your account moves to the Free plan.
                                </div>
                            )}
                            {pendingLabel && (
                                <div className="alert alert-warning py-1 px-2 mt-2 mb-0" style={{ fontSize: 12 }}>
                                    <i className="fa-solid fa-clock me-1" /> {pendingLabel}
                                </div>
                            )}
                        </div>
                        <div className="d-flex flex-wrap gap-4">
                            <div>
                                <div className="text-muted" style={{ fontSize: 12 }}>Price</div>
                                <strong>{money(current?.plan_amount)}</strong>
                            </div>
                            <div>
                                <div className="text-muted" style={{ fontSize: 12 }}>Find Your Fit</div>
                                <strong>
                                    {current?.find_your_fit_limit
                                        ? `${current.surveys_used ?? 0} / ${current.find_your_fit_limit} used`
                                        : 'N/A'}
                                </strong>
                            </div>
                            <div>
                                <div className="text-muted" style={{ fontSize: 12 }}>Payment</div>
                                <strong>{current?.payment_method && current.payment_method !== 'none' ? current.payment_method : '—'}</strong>
                            </div>
                            <div>
                                <div className="text-muted" style={{ fontSize: 12 }}>Status</div>
                                <span className={`badge ${current?.status === 'active' ? 'bg-success' : 'bg-secondary'}`}>
                                    {current?.status || 'none'}
                                </span>
                            </div>
                        </div>
                    </div>
                    {current?.find_your_fit_limit ? (
                        <div className="progress mt-3" style={{ height: 8 }}>
                            <div
                                className="progress-bar"
                                role="progressbar"
                                style={{ width: `${Math.min(current.percent_used ?? 0, 100)}%`, backgroundColor: '#070642' }}
                                aria-valuenow={current.percent_used ?? 0}
                                aria-valuemin={0}
                                aria-valuemax={100}
                            />
                        </div>
                    ) : null}
                </div>
            </div>

            <h4 className="mb-3">Available Plans</h4>
            <div className="row g-3">
                {plans.length === 0 && !loading && (
                    <div className="col-12">
                        <div className="alert alert-info mb-0">No plans are available right now. Please check back later.</div>
                    </div>
                )}
                {plans.map((plan) => {
                    const isUpgrade = Number(plan.plan_amount) > Number(current?.plan_amount || 0);
                    const isDowngrade = Number(plan.plan_amount) > 0 && Number(plan.plan_amount) < Number(current?.plan_amount || 0);
                    return (
                        <div className="col-md-6 col-xl-4" key={plan.id}>
                            <div
                                className="card h-100 position-relative"
                                style={{
                                    border: plan.is_current ? '2px solid #070642' : '1px solid #e5e0d5',
                                    borderRadius: 10,
                                }}
                            >
                                {plan.discount_percent > 0 && (
                                    <span className="badge bg-danger position-absolute" style={{ top: 12, right: 12 }}>
                                        {plan.discount_percent}% Off
                                    </span>
                                )}
                                <div className="card-body d-flex flex-column">
                                    <h5 className="card-title text-center" style={{ color: '#070642' }}>
                                        {plan.plan_name}
                                    </h5>
                                    <p className="text-muted text-center mb-3">
                                        {plan.plan_duration} {plan.duration_type}
                                    </p>
                                    {(plan.features || []).length > 0 ? (
                                        <ul className="mb-3 ps-3" style={{ fontSize: 13, color: '#4b5563' }}>
                                            {(plan.features || []).map((feature) => <li key={feature} className="mb-1">{feature}</li>)}
                                        </ul>
                                    ) : (
                                        <div
                                            className="mb-3 ps-2"
                                            style={{ fontSize: 13, color: '#4b5563' }}
                                            dangerouslySetInnerHTML={{ __html: (plan.plan_details || '')
                                            .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
                                            .replace(/"/g, '&quot;').replace(/'/g, '&#39;')
                                            .replace(/\n/g, '<br/>') || '&nbsp;' }}
                                        />
                                    )}
                                    <div className="mt-auto text-center">
                                        {plan.discount_percent > 0 && (
                                            <div className="text-muted" style={{ fontSize: 12 }}>
                                                <s>{money(plan.plan_amount)}</s>
                                            </div>
                                        )}
                                        <div className="h4 mb-1">{money(plan.final_amount)}</div>
                                        <div className="text-muted mb-3" style={{ fontSize: 12 }}>
                                            {plan.find_your_fit_limit > 0
                                                ? `${plan.find_your_fit_limit} Find Your Fit surveys`
                                                : 'No survey allowance'}
                                        </div>
                                        {plan.is_current ? (
                                            <button type="button" className="btn btn-outline-secondary w-100" disabled>
                                                Current Plan
                                            </button>
                                        ) : (
                                            <button
                                                type="button"
                                                className={`btn w-100 ${isDowngrade ? 'btn-outline-primary' : 'btn-primary'}`}
                                                onClick={() => void startCheckout(plan)}
                                                disabled={starting === plan.id}
                                            >
                                                {starting === plan.id
                                                    ? <><span className="spinner-border spinner-border-sm me-2" aria-hidden="true" />Preparing…</>
                                                    : isUpgrade
                                                        ? `Upgrade to ${plan.plan_name}`
                                                        : isDowngrade
                                                            ? `Downgrade to ${plan.plan_name}`
                                                            : `Switch to ${plan.plan_name}`}
                                            </button>
                                        )}
                                    </div>
                                </div>
                            </div>
                        </div>
                    );
                })}
            </div>

            {invoices.length > 0 && (
                <>
                    <h4 className="mt-5 mb-3">Invoices &amp; Receipts</h4>
                    <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                        <div className="table-responsive">
                            <table className="table table-bordered table-striped mb-0 align-middle" style={{ fontSize: 13 }}>
                                <thead style={{ backgroundColor: '#070642', color: '#fff' }}>
                                    <tr>
                                        <th>Invoice</th>
                                        <th>Description</th>
                                        <th>Amount</th>
                                        <th>Paid</th>
                                        <th>Status</th>
                                        <th>Download</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {invoices.map((inv) => (
                                        <tr key={inv.id}>
                                            <td>
                                                <div style={{ fontWeight: 600 }}>{inv.invoice_no}</div>
                                                <div className="text-muted" style={{ fontSize: 11 }}>{inv.receipt_no}</div>
                                            </td>
                                            <td>{inv.lines?.[0]?.description || 'Subscription payment'}</td>
                                            <td>{money(inv.amount_paid, inv.currency)}</td>
                                            <td>{fmt(inv.paid_at)}</td>
                                            <td>
                                                <span className={`badge ${inv.status === 'paid' ? 'bg-success' : inv.status === 'partially_refunded' ? 'bg-warning text-dark' : 'bg-danger'}`}>{inv.status.replace('_', ' ')}</span>
                                                {inv.credit_note_no && <div className="text-muted" style={{ fontSize: 10 }}>{inv.credit_note_no}</div>}
                                            </td>
                                            <td style={{ whiteSpace: 'nowrap' }}>
                                                <a className="btn btn-sm btn-link p-0 me-3" href={`${API_URL}/api/subscription/invoices/${inv.id}/download?kind=invoice`} target="_blank" rel="noreferrer">Invoice</a>
                                                <a className="btn btn-sm btn-link p-0" href={`${API_URL}/api/subscription/invoices/${inv.id}/download?kind=receipt`} target="_blank" rel="noreferrer">Receipt</a>
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    </div>
                </>
            )}

            <h4 className="mt-5 mb-3">Payments &amp; Orders</h4>
            <div className="card" style={{ border: '1px solid #e5e0d5', borderRadius: 10 }}>
                <div className="table-responsive">
                    <table className="table table-bordered table-striped mb-0 align-middle" style={{ fontSize: 13 }}>
                        <thead style={{ backgroundColor: '#dd6236', color: '#fff' }}>
                            <tr>
                                <th>S.No</th>
                                <th>Plan</th>
                                <th>Type</th>
                                <th>Amount</th>
                                <th>Status</th>
                                <th>Effective</th>
                                <th>Action</th>
                            </tr>
                        </thead>
                        <tbody>
                            {loading ? (
                                <tr><td colSpan={7} className="text-center py-4 text-muted">Loading…</td></tr>
                            ) : orders.length === 0 ? (
                                <tr><td colSpan={7} className="text-center py-4 text-muted">No orders yet.</td></tr>
                            ) : (
                                orders.map((order, index) => (
                                    <tr key={order.id}>
                                        <td>{index + 1}</td>
                                        <td>{order.plan_name || 'N/A'}</td>
                                        <td className="text-capitalize">{order.change_type}</td>
                                        <td>{money(order.amount, order.currency)}</td>
                                        <td>
                                            <span className={`badge ${order.status === 'paid' ? 'bg-success' : order.status === 'pending' || order.status === 'partially_refunded' ? 'bg-warning text-dark' : 'bg-secondary'}`}>
                                                {order.status.replace('_', ' ')}
                                            </span>
                                        </td>
                                        <td>{order.status === 'paid' || order.status === 'partially_refunded' ? fmt(order.change_type === 'downgrade' ? order.effective_at : order.paid_at || order.created_at) : '—'}</td>
                                        <td>
                                            {order.status === 'pending' ? (
                                                <button type="button" className="btn btn-sm btn-link p-0 text-danger" onClick={() => void cancelOrder(order)}>Cancel</button>
                                            ) : '—'}
                                        </td>
                                    </tr>
                                ))
                            )}
                        </tbody>
                    </table>
                </div>
            </div>

            {checkout && (
                <div
                    style={{
                        position: 'fixed', inset: 0, zIndex: 1080,
                        backgroundColor: 'rgba(7,6,66,0.45)',
                        display: 'flex', alignItems: 'center', justifyContent: 'center',
                        padding: 16,
                    }}
                    onClick={() => (paying ? null : setCheckout(null))}
                >
                    <div
                        className="card border-0 shadow-lg"
                        style={{ width: '100%', maxWidth: 480, borderRadius: 10 }}
                        onClick={(e) => e.stopPropagation()}
                    >
                        <div className="card-header" style={{ backgroundColor: '#070642', color: '#fff' }}>
                            <h5 className="mb-0" style={{ fontSize: 16 }}>
                                {checkout.order.change_type === 'downgrade' ? 'Confirm downgrade' : 'Confirm payment'}
                            </h5>
                        </div>
                        <div className="card-body">
                            <div className="d-flex justify-content-between mb-2">
                                <span className="text-muted">Plan</span>
                                <strong>{checkout.order.plan_name}</strong>
                            </div>
                            <div className="d-flex justify-content-between mb-2">
                                <span className="text-muted">Change</span>
                                <strong className="text-capitalize">{checkout.order.change_type}</strong>
                            </div>
                            <div className="d-flex justify-content-between mb-2">
                                <span className="text-muted">Amount</span>
                                <strong>{money(checkout.order.amount, checkout.order.currency)}</strong>
                            </div>
                            <div className="d-flex justify-content-between mb-2">
                                <span className="text-muted">Starts</span>
                                <strong>{fmt(checkout.order.effective_at)}</strong>
                            </div>
                            {checkout.order.change_type === 'downgrade' && (
                                <div className="alert alert-warning py-2 mt-3 mb-0" style={{ fontSize: 13 }}>
                                    Your current plan stays active until {fmt(checkout.current_plan?.plan_end_date)}. The new plan starts after that.
                                </div>
                            )}
                            <p className="text-muted mt-3 mb-0" style={{ fontSize: 13 }}>
                                Payment is collected offline by our billing team. Click <strong>Confirm order</strong> to place the order and activate your plan; the invoice is available immediately.
                            </p>
                        </div>
                        <div className="card-body border-top d-flex justify-content-end gap-2 pt-3">
                            <button type="button" className="btn btn-outline-secondary" onClick={() => setCheckout(null)} disabled={paying}>
                                Cancel
                            </button>
                            <button type="button" className="btn btn-primary px-4" onClick={() => void pay()} disabled={paying}>
                                {paying ? (<><span className="spinner-border spinner-border-sm me-2" aria-hidden="true" />Processing…</>) : `Confirm order · ${money(checkout.order.amount)}`}
                            </button>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
