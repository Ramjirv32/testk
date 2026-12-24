'use client';

import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';

/**
 * Multi-currency display — port of Laravel's /currencies + /change-currency.
 *
 * Rates are "units per 1 USD" (same convention as the seeders and the admin
 * masters CRUD). Conversion formula:
 *
 *   target = amount / sourceRate * targetRate
 *
 * The provider fetches /api/currencies once, remembers the user's selection
 * in localStorage, and exposes convertAmount + convertFeeText. Fee strings
 * like "INR 1,73,000 - 4,90,000 (B.Tech)" are converted per-number and the
 * source currency code/symbol is rewritten to the target.
 */

export interface CurrencyInfo {
    id: string;
    name: string;
    symbol: string;
    exchange_rate: number;
    /** Shown in the public header selector. The rest convert only. */
    display?: boolean;
}

interface CurrencyContextValue {
    currencies: CurrencyInfo[];
    selected: CurrencyInfo | null;
    selectCurrency: (code: string) => void;
    /** Convert a numeric amount expressed in sourceCode into the selected currency. */
    convertAmount: (amount: number, sourceCode: string) => number | null;
    /**
     * Convert every amount inside a fee string into the selected currency.
     * Handles Indian (1,73,000) and western (173,000) grouping, ranges with
     * dashes, and both "INR 1,000" and "₹1,000" styles. Non-numeric suffixes
     * (notes in brackets, "/ year") are preserved.
     */
    convertFeeText: (text: string, sourceCode?: string) => string;
    loading: boolean;
}

const CurrencyContext = createContext<CurrencyContextValue>({
    currencies: [],
    selected: null,
    selectCurrency: () => {},
    convertAmount: () => null,
    convertFeeText: (text) => text,
    loading: true,
});

const STORAGE_KEY = 'tru.currency';

// Symbols/codes the fee text may carry, longest first so "US$" wins over "$".
const KNOWN_CODES = [
    'INR', 'USD', 'EUR', 'GBP',
    // currencies the scraped fee tables are published in
    'AUD', 'DZD', 'ARS', 'AMD', 'AZN', 'BHD', 'BDT', 'BYN',
    // common destinations
    'CAD', 'SGD', 'AED', 'JPY', 'CNY',
];
const SYMBOL_TO_CODE: Record<string, string> = {
    '₹': 'INR', '₨': 'INR', '$': 'USD', 'US$': 'USD', '€': 'EUR', '£': 'GBP',
    'A$': 'AUD', 'C$': 'CAD', 'S$': 'SGD', '¥': 'JPY', 'د.إ': 'AED',
};

function parseGroupedNumber(raw: string): number | null {
    // Accept digits with either Indian (1,73,000) or western (173,000)
    // grouping, or plain digits. Anything else is not an amount.
    if (!/^[0-9][0-9,]*$/.test(raw)) return null;
    const digits = raw.replace(/,/g, '');
    if (digits.length === 0 || digits.length > 12) return null;
    const value = Number(digits);
    return Number.isFinite(value) ? value : null;
}

function formatGrouped(value: number, useIndianGrouping: boolean): string {
    const rounded = Math.round(value);
    if (!useIndianGrouping) {
        return rounded.toLocaleString('en-US');
    }
    // Indian grouping: last 3 digits, then pairs — 1,73,000.
    const s = String(rounded);
    if (s.length <= 3) return s;
    const last3 = s.slice(-3);
    let rest = s.slice(0, -3);
    const parts: string[] = [];
    while (rest.length > 2) {
        parts.unshift(rest.slice(-2));
        rest = rest.slice(0, -2);
    }
    if (rest) parts.unshift(rest);
    return parts.join(',') + ',' + last3;
}

export function CurrencyProvider({ children }: { children: React.ReactNode }) {
    // `currencies` is the short selector list; `allCurrencies` keeps every
    // stored code so a fee published in any currency can still convert.
    const [currencies, setCurrencies] = useState<CurrencyInfo[]>([]);
    const [allCurrencies, setAllCurrencies] = useState<CurrencyInfo[]>([]);
    const [code, setCode] = useState<string>('USD');
    const [loading, setLoading] = useState(true);

    useEffect(() => {
        const saved = typeof window !== 'undefined' ? window.localStorage.getItem(STORAGE_KEY) : null;
        if (saved) setCode(saved);
        let cancelled = false;
        fetch('/api/currencies')
            .then((res) => (res.ok ? res.json() : null))
            .then((data) => {
                if (cancelled || !data) return;
                const list: CurrencyInfo[] = Array.isArray(data.currencies) ? data.currencies : [];
                const usable = list.filter((c) => c && c.name && c.exchange_rate > 0);
                setAllCurrencies(usable);
                // Older rows predate the flag: show them unless explicitly hidden.
                setCurrencies(usable.filter((c) => c.display !== false));
            })
            .catch(() => {})
            .finally(() => {
                if (!cancelled) setLoading(false);
            });
        return () => {
            cancelled = true;
        };
    }, []);

    const selected = useMemo(() => {
        if (currencies.length === 0) return null;
        return currencies.find((c) => c.name.toUpperCase() === code.toUpperCase()) || currencies.find((c) => c.name === 'USD') || currencies[0];
    }, [currencies, code]);

    const selectCurrency = useCallback((next: string) => {
        setCode(next);
        try {
            window.localStorage.setItem(STORAGE_KEY, next);
        } catch {
            /* private mode — selection simply resets on reload */
        }
    }, []);

    // Scraped data spells the code as "DZD (Algerian Dinar)" or "BYN / USD";
    // only the leading ISO code identifies the currency.
    const isoCode = (value: string) => {
        const raw = (value || '').trim().toUpperCase();
        const iso = raw.match(/^[A-Z]{3}/);
        return iso ? iso[0] : raw;
    };

    const rateFor = useCallback(
        (currencyCode: string): number | null => {
            const code = isoCode(currencyCode);
            const hit = allCurrencies.find((c) => c.name.toUpperCase() === code);
            return hit && hit.exchange_rate > 0 ? hit.exchange_rate : null;
        },
        [allCurrencies]
    );

    const convertAmount = useCallback(
        (amount: number, sourceCode: string): number | null => {
            if (!selected) return null;
            const sourceRate = rateFor(sourceCode);
            if (!sourceRate || !selected.exchange_rate) return null;
            return (amount / sourceRate) * selected.exchange_rate;
        },
        [selected, rateFor]
    );

    const convertFeeText = useCallback(
        (text: string, sourceCode?: string): string => {
            if (!selected || !text) return text;
            // Detect the source currency from the string itself when the caller
            // does not say. Default INR — most of the scraped data is Indian.
            let detected = (sourceCode || '').trim().toUpperCase();
            // Scraped fees spell the source as "DZD (Algerian Dinar)" or
            // "BYN / USD" — keep only the leading ISO code.
            const iso = detected.match(/^[A-Z]{3}/);
            if (iso) detected = iso[0];
            if (!detected) {
                for (const c of KNOWN_CODES) {
                    if (text.toUpperCase().includes(c)) {
                        detected = c;
                        break;
                    }
                }
            }
            if (!detected) {
                for (const [sym, c] of Object.entries(SYMBOL_TO_CODE)) {
                    if (text.includes(sym)) {
                        detected = c;
                        break;
                    }
                }
            }
            if (!detected) detected = 'INR';
            if (detected === selected.name.toUpperCase()) return text;

            const sourceRate = rateFor(detected);
            if (!sourceRate) return text;
            const factor = selected.exchange_rate / sourceRate;
            const useIndianGrouping = detected === 'INR';

            // Convert each grouped/plain number. Values under 100 are almost
            // never fee amounts (they are category numbers, counts, years) —
            // leave them alone.
            let converted = text.replace(/[0-9][0-9,]*/g, (raw) => {
                const value = parseGroupedNumber(raw);
                if (value === null || value < 100) return raw;
                return formatGrouped(value * factor, useIndianGrouping);
            });

            // Rewrite the currency marker itself: explicit codes first, then
            // symbols. Replace only the leading/clearly-currency occurrences
            // to avoid touching "USD" inside notes.
            for (const c of KNOWN_CODES) {
                if (c === detected) {
                    converted = converted.split(c).join(selected.name);
                }
            }
            if (SYMBOL_TO_CODE[detected] === undefined || !text.includes(detected)) {
                const sym = Object.entries(SYMBOL_TO_CODE).find(([, c]) => c === detected)?.[0];
                if (sym) converted = converted.split(sym).join(selected.symbol);
            }

            return converted;
        },
        [selected, rateFor]
    );

    const value = useMemo(
        () => ({ currencies, selected, selectCurrency, convertAmount, convertFeeText, loading }),
        [currencies, selected, selectCurrency, convertAmount, convertFeeText, loading]
    );

    return <CurrencyContext.Provider value={value}>{children}</CurrencyContext.Provider>;
}

export function useCurrency() {
    return useContext(CurrencyContext);
}
