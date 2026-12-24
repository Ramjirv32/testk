'use client';

import { useCurrency } from '@/contexts/CurrencyContext';

/**
 * Currency selector — sits in the public site header, mirroring the Laravel
 * header dropdown fed by /currencies. Hidden until rates have loaded; if the
 * currency service is down the site simply shows original amounts.
 */
export default function CurrencySelector() {
    const { currencies, selected, selectCurrency, loading } = useCurrency();

    if (loading || currencies.length === 0 || !selected) return null;

    return (
        <label
            className="d-flex align-items-center"
            style={{ gap: '4px', marginLeft: '10px' }}
            title="Display fees in your currency (approximate conversion)"
        >
            <i className="fas fa-coins" style={{ color: '#ca8a04', fontSize: '14px' }} aria-hidden="true" />
            <select
                aria-label="Currency"
                value={selected.name}
                onChange={(e) => selectCurrency(e.target.value)}
                style={{
                    border: '1px solid rgba(0,0,0,.15)',
                    borderRadius: '6px',
                    padding: '2px 6px',
                    fontSize: '13px',
                    fontWeight: 600,
                    color: '#212529',
                    backgroundColor: '#fff',
                    cursor: 'pointer',
                }}
            >
                {currencies.map((c) => (
                    <option key={c.id} value={c.name}>
                        {c.symbol ? `${c.symbol} ` : ''}{c.name}
                    </option>
                ))}
            </select>
        </label>
    );
}
