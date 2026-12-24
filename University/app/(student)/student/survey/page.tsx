'use client';

import React, { useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { API_URL, GRE_API_URL } from '@/lib/config';
import SelectMenu from '@/components/student/SelectMenu';
import MultiSelectMenu from '@/components/student/MultiSelectMenu';
import { useCurrency } from '@/contexts/CurrencyContext';

/**
 * Find Your Fit — port of resources/views/components/survey.blade.php
 * and resources/js/survey.js (the 6-step #msform wizard).
 *
 * Class names (#msform, #progressbar, .form-card, .action-button,
 * .dynamic-questions-container …) match the Blade source so
 * public/css/includes/survey.css styles it unchanged.
 */

type QuestionType = 'radio' | 'text' | 'select';

interface SurveyQuestion {
    type: QuestionType;
    question: string;
    options?: string[];
}

interface PriorityBlock {
    questions: SurveyQuestion[];
}

const BUDGET_Q = 'What is your budget? (Tuition Fees + Living Expense)';

// Local currency code for each country the wizard can offer. The *rate* is
// read live from the currencies master (units per 1 USD, same source as the
// header selector); the numbers below are only a fallback for a country whose
// currency has no rate yet, so the budget picker never breaks.
const COUNTRY_CURRENCY: Record<string, { currency: string; rate: number }> = {
    algeria: { currency: 'DZD', rate: 0.69 },
    argentina: { currency: 'ARS', rate: 0.10 },
    armenia: { currency: 'AMD', rate: 0.24 },
    australia: { currency: 'AUD', rate: 60 },
    austria: { currency: 'EUR', rate: 100 },
    azerbaijan: { currency: 'AZN', rate: 54 },
    bahrain: { currency: 'BHD', rate: 245 },
    bangladesh: { currency: 'BDT', rate: 0.77 },
    belarus: { currency: 'BYN', rate: 28 },
    belgium: { currency: 'EUR', rate: 100 },
    benin: { currency: 'XOF', rate: 0.15 },
    brazil: { currency: 'BRL', rate: 16.5 },
    brunei: { currency: 'BND', rate: 69 },
    canada: { currency: 'CAD', rate: 67 },
    chile: { currency: 'CLP', rate: 0.095 },
    china: { currency: 'CNY', rate: 12.8 },
    colombia: { currency: 'COP', rate: 0.023 },
    cyprus: { currency: 'EUR', rate: 100 },
    'czech republic': { currency: 'CZK', rate: 4.0 },
    denmark: { currency: 'DKK', rate: 13.4 },
    ecuador: { currency: 'USD', rate: 92.6 },
    egypt: { currency: 'EGP', rate: 1.9 },
    estonia: { currency: 'EUR', rate: 100 },
    ethiopia: { currency: 'ETB', rate: 1.6 },
    finland: { currency: 'EUR', rate: 100 },
    france: { currency: 'EUR', rate: 100 },
    germany: { currency: 'EUR', rate: 100 },
    greece: { currency: 'EUR', rate: 100 },
    india: { currency: 'INR', rate: 1 },
    indonesia: { currency: 'IDR', rate: 0.0057 },
    iran: { currency: 'IRR', rate: 0.0022 },
    lebanon: { currency: 'LBP', rate: 0.001 },
    libya: { currency: 'LYD', rate: 19 },
    macau: { currency: 'MOP', rate: 11.5 },
    malaysia: { currency: 'MYR', rate: 20.8 },
    malta: { currency: 'EUR', rate: 100 },
    mexico: { currency: 'MXN', rate: 4.8 },
    moldova: { currency: 'MDL', rate: 5.2 },
    morocco: { currency: 'MAD', rate: 9.3 },
    netherlands: { currency: 'EUR', rate: 100 },
    'new zealand': { currency: 'NZD', rate: 55 },
    nigeria: { currency: 'NGN', rate: 0.06 },
    'northern cyprus': { currency: 'EUR', rate: 100 },
    norway: { currency: 'NOK', rate: 8.6 },
    oman: { currency: 'OMR', rate: 240 },
    pakistan: { currency: 'PKR', rate: 0.33 },
    palestine: { currency: 'ILS', rate: 25 },
    peru: { currency: 'PEN', rate: 24.5 },
    philippines: { currency: 'PHP', rate: 1.6 },
    poland: { currency: 'PLN', rate: 23.5 },
    romania: { currency: 'RON', rate: 20.2 },
    russia: { currency: 'RUB', rate: 1.0 },
    'saudi arabia': { currency: 'SAR', rate: 24.7 },
    singapore: { currency: 'SGD', rate: 69 },
    slovakia: { currency: 'EUR', rate: 100 },
    slovenia: { currency: 'EUR', rate: 100 },
    'south africa': { currency: 'ZAR', rate: 5.0 },
    'south korea': { currency: 'KRW', rate: 0.067 },
    spain: { currency: 'EUR', rate: 100 },
    sweden: { currency: 'SEK', rate: 8.8 },
    switzerland: { currency: 'CHF', rate: 105 },
    'united kingdom': { currency: 'GBP', rate: 120 },
    'united states': { currency: 'USD', rate: 92.6 },
};

const BUDGET_STEPS_INR = [500000, 1000000, 2000000, 3500000];

type CurrencyRow = { name: string; exchange_rate: number };

// INR per one unit of the country's currency. The country → code map comes
// from the backend (seeded for 190+ countries, so a new destination works
// without a code change); the static table is only an offline fallback.
function budgetCurrency(
    countryName: string,
    currencies?: CurrencyRow[],
    countryCurrencyMap?: Record<string, string>
): { currency: string; rate: number } {
    const key = (countryName || '').trim().toLowerCase();
    const staticEntry = COUNTRY_CURRENCY[key];
    const currency = (
        countryCurrencyMap?.[key] ||
        staticEntry?.currency ||
        'USD'
    ).toUpperCase();
    const fallbackRate =
        staticEntry && staticEntry.currency.toUpperCase() === currency ? staticEntry.rate : 92.6;
    const rateOf = (code: string) =>
        currencies?.find((c) => c.name.toUpperCase() === code.toUpperCase())?.exchange_rate || 0;
    const inr = rateOf('INR');
    const local = rateOf(currency);
    if (inr > 0 && local > 0) {
        return { currency, rate: inr / local };
    }
    return { currency, rate: fallbackRate };
}

function moneyLocal(amount: number, currency: string): string {
    try {
        return new Intl.NumberFormat('en', { style: 'currency', currency, maximumFractionDigits: 0 }).format(amount);
    } catch {
        return `${currency} ${Math.round(amount).toLocaleString('en')}`;
    }
}

function moneyINR(amount: number): string {
    try {
        return new Intl.NumberFormat('en-IN', { style: 'currency', currency: 'INR', maximumFractionDigits: 0 }).format(amount);
    } catch {
        return `₹${Math.round(amount).toLocaleString('en-IN')}`;
    }
}

function BudgetPicker({
    value,
    onChange,
    countryName,
    countryCurrencyMap,
}: {
    value: string;
    onChange: (value: string) => void;
    countryName: string;
    countryCurrencyMap?: Record<string, string>;
}) {
    const { currencies } = useCurrency();
    const { currency, rate } = budgetCurrency(countryName, currencies, countryCurrencyMap);
    const [custom, setCustom] = useState('');

    const ranges = useMemo(() => {
        return BUDGET_STEPS_INR.map((inr, i) => {
            const local = inr / rate;
            const nextInr = BUDGET_STEPS_INR[i + 1];
            const label = nextInr
                ? `${moneyLocal(local, currency)} – ${moneyLocal(nextInr / rate, currency)}`
                : `${moneyLocal(local, currency)}+`;
            const inrLabel = nextInr
                ? `${moneyINR(inr)} – ${moneyINR(nextInr)}`
                : `${moneyINR(inr)}+`;
            return { label, inrLabel };
        });
    }, [currency, rate]);

    // The first range is "under": it needs its own wording.
    const options = [
        { label: `Under ${moneyLocal(BUDGET_STEPS_INR[0] / rate, currency)}`, inrLabel: `Under ${moneyINR(BUDGET_STEPS_INR[0])}` },
        ...ranges.map((r, i) => (i === ranges.length - 1
            ? { label: `Over ${moneyLocal(BUDGET_STEPS_INR[BUDGET_STEPS_INR.length - 1] / rate, currency)}`, inrLabel: `Over ${moneyINR(BUDGET_STEPS_INR[BUDGET_STEPS_INR.length - 1])}` }
            : r)),
    ];

    const customNumber = Number(custom.replace(/[^0-9.]/g, ''));
    const customValid = custom.trim() !== '' && Number.isFinite(customNumber) && customNumber > 0;
    const customLabel = customValid ? moneyLocal(customNumber, currency) : '';
    const customINR = customValid ? moneyINR(customNumber * rate) : '';

    return (
        <div>
            <p className="text-muted mb-2" style={{ fontSize: 12 }}>
                Amounts are shown in {currency}
                {currency !== 'INR' ? ` because you chose ${countryName || 'this country'}` : ''}. The rupee
                equivalent is guidance only — tuition and living costs vary by city.
            </p>
            {options.map((opt) => (
                <div className="form-check" key={opt.label}>
                    <input
                        className="form-check-input"
                        type="radio"
                        name="budget-range"
                        id={`budget-${opt.label}`.replace(/\W+/g, '-')}
                        checked={value === opt.label}
                        onChange={() => { setCustom(''); onChange(opt.label); }}
                    />
                    <label className="form-check-label" htmlFor={`budget-${opt.label}`.replace(/\W+/g, '-')}>
                        {opt.label} <span className="text-muted" style={{ fontSize: 12 }}>({opt.inrLabel})</span>
                    </label>
                </div>
            ))}
            <div className="mt-3">
                <label htmlFor="budget-custom" style={{ fontSize: 13 }}>
                    Or enter an exact amount in {currency}
                </label>
                <div className="d-flex align-items-center gap-2">
                    <input
                        id="budget-custom"
                        type="number"
                        min={0}
                        inputMode="numeric"
                        className="form-control"
                        placeholder={`e.g. ${Math.round(BUDGET_STEPS_INR[0] / rate)}`}
                        value={custom}
                        onChange={(e) => { setCustom(e.target.value); onChange(''); }}
                        style={{ maxWidth: 220 }}
                    />
                    {customValid && (
                        <button
                            type="button"
                            className="btn btn-sm btn-outline-primary"
                            onClick={() => onChange(`${customLabel} (approx ${customINR})`)}
                        >
                            Use {customLabel}
                        </button>
                    )}
                </div>
                {customValid && value !== `${customLabel} (approx ${customINR})` && (
                    <small className="text-muted d-block mt-1">≈ {customINR} in rupees</small>
                )}
                {value && value.includes('(approx') && (
                    <small className="text-success d-block mt-1">Saved: {value}</small>
                )}
            </div>
        </div>
    );
}

const RANKING_QUESTION = 'What is the university ranking you are targeting?';
const PREFER_RANKING_Q = 'Do you prefer World Ranking and High Quality Institutions?';
const RANK_OPTIONS = ['Top 50', 'Top 100', 'Top 200', 'Top 500', 'Top 1000', 'Custom range'] as const;
const CUSTOM_RANGE = 'Custom range';

const PRIORITIES = [
    'Budget',
    'Location',
    'Quality/ranking',
    'Part time',
    'PR opportunities',
    'Job opportunities',
    'Stay back',
    'Diversity',
    'Research',
] as const;

type Priority = (typeof PRIORITIES)[number];

const PRIORITY_QUESTIONS: Record<Priority, PriorityBlock> = {
    Budget: {
        questions: [
            { type: 'radio', question: 'Are you willing to learn a foreign language in order to get your PR?', options: ['Yes', 'No'] },
            { type: 'text', question: 'What is your budget? (Tuition Fees + Living Expense)' },
        ],
    },
    Location: {
        questions: [
            { type: 'text', question: 'What is your city preference?' },
            { type: 'select', question: 'Reason for choosing this city', options: ['Relative / Friends', 'Part-time / Job opportunities', 'Dream City'] },
        ],
    },
    'Quality/ranking': {
        questions: [
            { type: 'radio', question: 'Do you prefer World Ranking and High Quality Institutions?', options: ['Yes', 'No'] },
            { type: 'radio', question: RANKING_QUESTION, options: [...RANK_OPTIONS] },
        ],
    },
    'Part time': {
        questions: [
            { type: 'radio', question: 'What are the most important factors for you when choosing a part-time job while studying abroad?', options: ['Hourly pay', 'Availability of Jobs', 'Jobs on Campus', 'Jobs in the labs'] },
            { type: 'radio', question: 'Is your preference to work Part time while doing your study?', options: ['Yes', 'No'] },
        ],
    },
    'PR opportunities': {
        questions: [
            { type: 'radio', question: 'Are you willing to learn a foreign language in order to get your PR?', options: ['Yes', 'No'] },
            { type: 'radio', question: 'Do you plan to get your Permanent Residency after studying abroad?', options: ['Yes', 'No'] },
        ],
    },
    'Job opportunities': {
        questions: [
            { type: 'radio', question: 'Are you looking for countries that give a Job Search visa/Stay back after studies?', options: ['Yes', 'No'] },
            { type: 'radio', question: 'What is the duration of stay back you are looking for?', options: ['1 Year', '2 Years', '3 Years'] },
        ],
    },
    'Stay back': {
        questions: [
            { type: 'radio', question: 'Are you looking for Post Study Work visa/Stay Back option after your graduation?', options: ['Yes', 'No'] },
            { type: 'radio', question: 'What is the duration of stay-back you are looking for?', options: ['1 Year', '2 Years', '3 Years', '4 Years'] },
        ],
    },
    Diversity: {
        questions: [
            { type: 'radio', question: 'Is diverse faculty important for you?', options: ['Yes', 'No'] },
            { type: 'radio', question: 'Do you prefer to study in a multicultural environment?', options: ['Yes', 'No'] },
        ],
    },
    Research: {
        questions: [
            { type: 'radio', question: "Are you looking for a master's with research?", options: ['Yes', 'No'] },
            { type: 'radio', question: 'Would you like to continue your Research/PhD after Graduation?', options: ['Yes', 'No'] },
        ],
    },
};

interface Option {
    id: string;
    name: string;
}

const MAX_STEPS = 7;

interface GREScore {
    overall: number;
    quant?: number;
    verbal?: number;
    awa?: number;
    taken_at?: string;
}

interface IELTSScore {
    overall: number;
    listening?: number;
    reading?: number;
    writing?: number;
    speaking?: number;
    complete?: boolean;
    status?: string;
    taken_at?: string;
}

interface TOEFLScore {
    overall: number;
    reading?: number;
    listening?: number;
    writing?: number;
    speaking?: number;
    objective?: number;
    complete?: boolean;
    pending?: boolean;
    status?: string;
    result_status?: string;
    taken_at?: string;
}

interface TestScores {
    gre?: GREScore | null;
    ielts?: IELTSScore | null;
    toefl?: TOEFLScore | null;
}
// Mirrors studentsvc.MaxSurveyDisciplines on the backend.
const MAX_DISCIPLINES = 3;

interface RankFilter {
    mode: 'top' | 'range' | 'ai';
    min?: number;
    max?: number;
}

// The ranking band used to live only inside the free-text answers. Promote it
// to a first-class filter so "Top 500" actually narrows the shortlist.
function rankFilterFromAnswers(answers: Record<string, Record<string, string>>): RankFilter | null {
    const block = answers['Quality/ranking'] || {};
    // "Do you prefer world ranking?" = No means the student opted out of the
    // ranking filter even if a band is still recorded in the second answer.
    const prefer = block['Do you prefer World Ranking and High Quality Institutions?'];
    if (prefer && prefer.trim().toLowerCase() === 'no') return null;

    // Only ranking-flavoured answers may define a band; a loose scan of every
    // answer used to treat a budget ("10-20 lakhs") as a ranking range.
    const candidates: string[] = [];
    for (const entry of Object.values(answers)) {
        for (const [question, value] of Object.entries(entry || {})) {
            if (!value) continue;
            if (/rank/i.test(question) || /university/i.test(question)) candidates.push(value);
        }
    }
    const fromRanking = (raw: string): RankFilter | null => {
        if (/^\s*decide by ai\s*$/i.test(raw)) return { mode: 'ai' };
        const top = /top\s*(\d+)/i.exec(raw);
        if (top) {
            const max = Number(top[1]);
            if (max > 0) return { mode: 'top', max };
        }
        const band = /(\d+)\s*[-–—]\s*(\d+)/.exec(raw);
        if (band) {
            const min = Number(band[1]);
            const max = Number(band[2]);
            if (min > 0 && max >= min) return { mode: 'range', min, max };
        }
        return null;
    };
    for (const raw of candidates) {
        const f = fromRanking(raw);
        if (f) return f;
    }
    // Fallback: an answer that is exactly "Top N" anywhere in the survey.
    for (const entry of Object.values(answers)) {
        for (const value of Object.values(entry || {})) {
            const m = /^\s*top\s*(\d+)\s*$/i.exec(value || '');
            if (m) {
                const max = Number(m[1]);
                if (max > 0) return { mode: 'top', max };
            }
        }
    }
    return null;
}

function fmtScoreDate(value?: string): string {
    if (!value) return '';
    const d = new Date(value);
    if (isNaN(d.getTime())) return '';
    return d.toLocaleDateString('en-US', { day: '2-digit', month: 'short', year: 'numeric' });
}


function parseRangeValue(value: string): { from: string; to: string } | null {
    const m = /(\d+)\s*[-–—]\s*(\d+)/.exec(value || '');
    return m ? { from: m[1], to: m[2] } : null;
}

/**
 * Ranking band picker: the five presets plus a custom from–to range. The range
 * is written back as "300 - 800" so the same parser that reads older surveys
 * turns it into a filter, and "Custom range" alone (no numbers yet) is caught
 * by validation instead of silently disabling the filter.
 */
function RankingPicker({
    value,
    onChange,
    disabled,
}: {
    value: string;
    onChange: (value: string) => void;
    disabled?: boolean;
}) {
    const parsed = parseRangeValue(value);
    const [from, setFrom] = useState(parsed?.from || '');
    const [to, setTo] = useState(parsed?.to || '');
    const [rangeError, setRangeError] = useState('');

    const emit = (nextFrom: string, nextTo: string) => {
        if (!nextFrom || !nextTo) {
            setRangeError('');
            return;
        }
        const a = Number(nextFrom);
        const b = Number(nextTo);
        if (!Number.isFinite(a) || !Number.isFinite(b) || a < 1 || b < 1) {
            setRangeError('Use positive rank numbers.');
            return;
        }
        if (a > b) {
            setRangeError('The first number must be smaller than the second.');
            return;
        }
        if (b > 5000) {
            setRangeError('Ranks above 5000 are not supported.');
            return;
        }
        setRangeError('');
        onChange(`${a} - ${b}`);
    };

    const pick = (option: string) => {
        if (option !== CUSTOM_RANGE) {
            onChange(option);
            return;
        }
        onChange(CUSTOM_RANGE);
        // Restore the numbers this student typed before switching presets.
        if (from && to) emit(from, to);
    };

    const custom = value === CUSTOM_RANGE || parsed !== null;

    return (
        <div>
            {RANK_OPTIONS.map((option) => {
                const checked = option === CUSTOM_RANGE ? custom : value === option;
                const id = `rank-${option}`.replace(/\W+/g, '-');
                return (
                    <div className="form-check" key={option}>
                        <input
                            className="form-check-input"
                            type="radio"
                            name="ranking-band"
                            value={option}
                            id={id}
                            checked={checked}
                            disabled={disabled}
                            onChange={() => pick(option)}
                        />
                        <label className="form-check-label" htmlFor={id}>
                            {option}
                        </label>
                    </div>
                );
            })}

            {custom && !disabled && (
                <div className="d-flex align-items-end gap-2 mt-2 mb-1">
                    <div>
                        <label className="form-label mb-1" htmlFor="rank-from" style={{ fontSize: 13 }}>From</label>
                        <input
                            id="rank-from"
                            type="number"
                            min={1}
                            max={5000}
                            className="form-control"
                            style={{ width: 120 }}
                            value={from}
                            onChange={(e) => {
                                setFrom(e.target.value);
                                emit(e.target.value, to);
                            }}
                        />
                    </div>
                    <div>
                        <label className="form-label mb-1" htmlFor="rank-to" style={{ fontSize: 13 }}>To</label>
                        <input
                            id="rank-to"
                            type="number"
                            min={1}
                            max={5000}
                            className="form-control"
                            style={{ width: 120 }}
                            value={to}
                            onChange={(e) => {
                                setTo(e.target.value);
                                emit(from, e.target.value);
                            }}
                        />
                    </div>
                    <div className="text-muted pb-2" style={{ fontSize: 13 }}>
                        e.g. 300 to 800
                    </div>
                </div>
            )}

            {rangeError && <div className="text-danger small">{rangeError}</div>}
        </div>
    );
}

function intakeMonths(): string[] {
    const now = new Date();
    const out: string[] = [];
    for (let i = 0; i < 24; i += 1) {
        const d = new Date(now.getFullYear(), now.getMonth() + i, 1);
        out.push(d.toLocaleDateString('en-US', { month: 'long', year: 'numeric' }));
    }
    return out;
}

export default function SurveyPage() {
    // 0 country/course, 1 test scores, 2 priorities, 3-5 questions, 6 intake
    const [step, setStep] = useState(0);
    const [countries, setCountries] = useState<Option[]>([]);
    // Country name (lower-cased) → ISO code, served by the backend so the
    // budget picker covers every seeded country, not just the static table.
    const [countryCurrencyMap, setCountryCurrencyMap] = useState<Record<string, string>>({});
    const [disciplines, setDisciplines] = useState<Option[]>([]);
    const [countryId, setCountryId] = useState('');
    const [disciplineIds, setDisciplineIds] = useState<string[]>([]);
    const [level, setLevel] = useState('');
    const [gpaScore, setGpaScore] = useState('');
    const [gpaScale, setGpaScale] = useState('10');
    const [priorities, setPriorities] = useState<Priority[]>([]);
    const [answers, setAnswers] = useState<Record<string, Record<string, string>>>({});
    const [intake, setIntake] = useState('');
    const [error, setError] = useState<string | null>(null);
    const [metaError, setMetaError] = useState<string | null>(null);
    const [submitting, setSubmitting] = useState(false);
    const [done, setDone] = useState(false);
    const [quota, setQuota] = useState<{ limit: number; used: number; left: number } | null>(null);
    const [scores, setScores] = useState<TestScores | null>(null);
    const [greGuidance, setGreGuidance] = useState('');
    const [scoresLoaded, setScoresLoaded] = useState(false);
    const [scoresLoading, setScoresLoading] = useState(false);
    const [scoresError, setScoresError] = useState<string | null>(null);
    const [useScores, setUseScores] = useState(true);
    const [submitResult, setSubmitResult] = useState<{
        tier?: string;
        note?: string;
        survey?: { scores_error?: string };
        shortlist?: { id: string; name: string; country_name?: string; address?: string; global_ranking?: string | number; reason?: string; score_fit?: string; score_note?: string; level_note?: string }[];
        top_colleges?: { id: string; name: string; country_name?: string; global_ranking?: string | number }[];
    } | null>(null);

    const intakeOptions = useMemo(intakeMonths, []);

    const hasScores = Boolean(
        (scores?.gre && scores.gre.overall > 0) ||
        (scores?.ielts && scores.ielts.overall > 0) ||
        (scores?.toefl && ((scores.toefl.overall ?? 0) > 0 || (scores.toefl.objective ?? 0) > 0)),
    );

    // Scores come from TRU Achievable (matched by email server-side). Fetch once,
    // when the student reaches the step, so the wizard stays fast otherwise.
    useEffect(() => {
        if (step !== 1 || scoresLoaded) return;
        let alive = true;
        setScoresLoading(true);
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/survey/test-scores`, { credentials: 'include' });
                if (!res.ok) throw new Error('scores unavailable');
                const data = await res.json();
                if (!alive) return;
                setScores(data?.scores ?? null);
                setGreGuidance(typeof data?.gre_guidance === 'string' ? data.gre_guidance : '');
                setUseScores(Boolean(data?.has_scores));
            } catch {
                if (alive) setScoresError('We could not check your GRE / IELTS results. You can continue without them.');
            } finally {
                if (alive) setScoresLoaded(true);
                setScoresLoading(false);
            }
        })();
        // Changing step abandons the request; the loading flag is cleared so a
        // later visit can retry instead of showing a spinner forever.
        return () => {
            alive = false;
            setScoresLoading(false);
        };
    }, [step, scoresLoaded]);

    // Country → ISO currency map (public endpoint, seeded for 190+ countries).
    // The budget picker falls back to its static table if this is unavailable.
    useEffect(() => {
        let alive = true;
        (async () => {
            try {
                const res = await fetch(`${API_URL}/api/country-currencies`);
                if (!res.ok) return;
                const data = await res.json();
                const map = data?.map;
                if (alive && map && typeof map === 'object') {
                    const normalised: Record<string, string> = {};
                    Object.entries(map).forEach(([country, code]) => {
                        normalised[String(country).trim().toLowerCase()] = String(code).toUpperCase();
                    });
                    setCountryCurrencyMap(normalised);
                }
            } catch {
                /* static fallback still covers the common countries */
            }
        })();
        return () => {
            alive = false;
        };
    }, []);

    useEffect(() => {
        (async () => {
            let loadedAny = false;
            try {
                const res = await fetch(`${API_URL}/api/survey/meta`, { credentials: 'include' });
                if (res.ok) {
                    const meta = await res.json();
                    setCountries(meta.countries ?? []);
                    setDisciplines(meta.disciplines ?? []);
                    if (meta.academic) {
                        // Saved on a previous survey / in the profile.
                        if (meta.academic.level) setLevel(meta.academic.level);
                        if (meta.academic.gpa_score) {
                            setGpaScore(String(meta.academic.gpa_score));
                            setGpaScale(String(meta.academic.gpa_scale || 10));
                        }
                    }
                    loadedAny = true;
                    if (typeof meta.tries_left === 'number') {
                        setQuota({
                            limit: Number(meta.find_your_fit_limit) || 0,
                            used: Number(meta.surveys_used) || 0,
                            left: meta.tries_left,
                        });
                    }
                    return;
                }
            } catch {
                /* fall through */
            }
            // /api/survey/meta is the primary source; /api/countries is the
            // fallback for older deployments.
            try {
                const res = await fetch(`${API_URL}/api/countries`, { credentials: 'include' });
                if (res.ok) {
                    const payload = await res.json();
                    const list = Array.isArray(payload) ? payload : payload.countries ?? payload.data ?? [];
                    const mapped = list.map((c: { id?: string; _id?: string; name?: string; country?: string }) => ({
                        id: String(c.id ?? c._id ?? c.name ?? c.country),
                        name: c.name ?? c.country ?? '',
                    }));
                    setCountries(mapped);
                    if (mapped.length > 0) loadedAny = true;
                }
            } catch {
                /* leave empty */
            }
            // Both sources failed — the country dropdown is empty because of a
            // service problem, not because the user must "select a country".
            if (!loadedAny) {
                setMetaError('We could not load the survey options. Please check your connection and try again.');
            }
        })();
        setIntake(intakeMonths()[0]);
    }, []);

    const togglePriority = (p: Priority) => {
        setError(null);
        setPriorities((prev) => {
            if (prev.includes(p)) return prev.filter((x) => x !== p);
            if (prev.length >= 3) return prev;
            return [...prev, p];
        });
    };

    const setAnswer = (priority: string, question: string, value: string) => {
        setAnswers((prev) => {
            const block = { ...(prev[priority] || {}), [question]: value };
            // Saying "No" to world ranking removes the band answer entirely, so
            // a previously picked "Custom range" cannot linger and block Next.
            if (question === PREFER_RANKING_Q && value === 'No') {
                delete block[RANKING_QUESTION];
            }
            return { ...prev, [priority]: block };
        });
    };

    const next = () => {
        setError(null);
        if (step === 0) {
            if (!countryId) return setError('Please select a country to proceed.');
            if (disciplineIds.length === 0) return setError('Please select at least one course / discipline to proceed.');
            if (gpaScore) {
                const score = Number(gpaScore);
                const scale = Number(gpaScale);
                if (!Number.isFinite(score) || score < 0 || score > scale) {
                    return setError('Your GPA / percentage cannot be higher than the scale you picked.');
                }
            }
        }
        if (step === 2 && priorities.length !== 3) {
            return setError('Please select exactly 3 options to proceed.');
        }
        if (step >= 3 && step <= 5) {
            const priority = priorities[step - 3];
            if (!priority) return setError('No priority is selected for this step.');
            let qs = PRIORITY_QUESTIONS[priority]?.questions || [];
            // Saying "no" to ranking means the follow-up band is not required.
            if (priority === 'Quality/ranking' && answers[priority]?.[PREFER_RANKING_Q] === 'No') {
                qs = qs.filter((q: SurveyQuestion) => q.question !== RANKING_QUESTION);
            }
            const missing = qs.find((q: SurveyQuestion) => !answers[priority]?.[q.question]);
            if (missing) {
                return setError(`Please answer "${missing.question}" before continuing.`);
            }
            if (
                priority === 'Quality/ranking' &&
                answers[priority]?.[PREFER_RANKING_Q] !== 'No' &&
                answers[priority]?.[RANKING_QUESTION] === CUSTOM_RANGE
            ) {
                return setError('Enter the ranking range you want (for example 300 to 800).');
            }
        }
        setStep((s) => Math.min(s + 1, MAX_STEPS - 1));
    };

    const prev = () => setStep((s) => Math.max(s - 1, 0));

    const submit = async () => {
        // Double-submit guard: two clicks used to consume two units of quota.
        if (submitting) return;
        setSubmitting(true);
        setError(null);
        try {
            // Only answers for the currently selected priorities go to the
            // server — answers left over from a deselected priority used to be
            // posted anyway.
            const prunedAnswers: Record<string, Record<string, string>> = {};
            for (const p of priorities) {
                if (answers[p]) prunedAnswers[p] = answers[p];
            }
            const res = await fetch(`${API_URL}/api/survey`, {
                method: 'POST',
                credentials: 'include',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    country_id: countryId,
                    discipline_id: disciplineIds[0] || '',
                    discipline_ids: disciplineIds,
                    // AI ranking is the default for every survey.
                    use_ai: true,
                    intake_targeting: intake,
                    rank_filter: rankFilterFromAnswers(prunedAnswers),
                    skip_scores: !useScores || !hasScores,
                    academic: (level || gpaScore)
                        ? {
                              level,
                              gpa_score: gpaScore ? Number(gpaScore) : 0,
                              gpa_scale: gpaScore ? Number(gpaScale) : 0,
                          }
                        : null,
                    priorities,
                    answers: prunedAnswers,
                }),
            });
            if (res.ok) {
                setSubmitResult(await res.json().catch(() => null));
                setDone(true);
            } else {
                const payload = await res.json().catch(() => null);
                if (payload?.code === 'survey_limit_reached') {
                    setError('You have used all the Find Your Fit surveys on your plan. Please upgrade to continue.');
                } else {
                    setError(payload?.error || 'Could not submit the survey. Please try again.');
                }
            }
        } catch {
            setError('Could not submit the survey. Please try again.');
        } finally {
            setSubmitting(false);
        }
    };

    if (done) {
        const shortlist = submitResult?.shortlist || [];
        const topColleges = submitResult?.top_colleges || [];
        return (
            <div className="main-content container py-5">
                <div className="card">
                    <h2 id="heading">Survey submitted</h2>
                    <p className="mb-2">Your answers are saved. Here is what we found for you.</p>
                    {submitResult?.survey?.scores_error && (
                        <div className="alert alert-warning py-2" role="status">{submitResult.survey.scores_error}</div>
                    )}
                    {submitResult?.tier === 'rag' && (
                        <span className="badge bg-primary mb-2">Ranked by AI</span>
                    )}
                    {submitResult?.tier === 'vector' && (
                        <span className="badge bg-secondary mb-2">AI semantic match</span>
                    )}
                    {submitResult?.note && (
                        <div className="alert alert-info py-2">{submitResult.note}</div>
                    )}

                    <h4 className="mt-3 mb-2" style={{ fontSize: 18 }}>Your shortlist</h4>
                    {shortlist.length === 0 ? (
                        <p className="text-muted">No matches were found for this combination.</p>
                    ) : (
                        <div className="table-responsive">
                            <table className="table table-bordered align-middle mb-4" style={{ fontSize: 13 }}>
                                <thead style={{ backgroundColor: '#dd6236', color: '#fff' }}>
                                    <tr>
                                        <th>University</th>
                                        <th>Location</th>
                                        <th>Ranking</th>
                                        <th>Why</th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {shortlist.map((u) => (
                                        <tr key={u.id}>
                                            <td className="fw-semibold">
                                                {u.name}
                                                {(u as { level_note?: string }).level_note && (
                                                    <div className="small text-muted fw-normal">
                                                        {(u as { level_note?: string }).level_note}
                                                    </div>
                                                )}
                                            </td>
                                            <td>{u.country_name || u.address || '—'}</td>
                                            <td>{u.global_ranking ?? '—'}</td>
                                            <td>
                                                {u.reason || '—'}
                                                {u.score_note && (
                                                    <div className="small text-muted mt-1">{u.score_note}</div>
                                                )}
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </div>
                    )}

                    {topColleges.length > 0 && (
                        <>
                            <h4 className="mb-2" style={{ fontSize: 18 }}>Top colleges for you</h4>
                            <ol className="ps-3">
                                {topColleges.map((u) => (
                                    <li key={`top-${u.id}`} className="mb-1" style={{ fontSize: 14 }}>
                                        <strong>{u.name}</strong>
                                        {u.country_name ? ` — ${u.country_name}` : ''}
                                        {u.global_ranking ? ` (rank ${u.global_ranking})` : ''}
                                    </li>
                                ))}
                            </ol>
                        </>
                    )}

                    <Link href="/student/survey/history" className="btn btn-outline-secondary me-2">See all surveys</Link>
                    <Link href="/student" className="btn btn-primary">Back to dashboard</Link>
                </div>
            </div>
        );
    }

    const dynamicSteps = [0, 1, 2];

    return (
        <div className="main-content container py-5" style={{ position: 'relative' }}>
            <link rel="stylesheet" href="/css/includes/survey.css" />

            {/* Submission takes ~15s while the AI ranks the catalogue. Cover the
                wizard (not the sidebar) with a real loading state instead of a
                button that says "Submitting…". */}
            {submitting && (
                <div
                    role="status"
                    aria-live="polite"
                    style={{
                        position: 'absolute', inset: 0, zIndex: 60,
                        background: 'rgba(255,255,255,0.94)',
                        display: 'flex', flexDirection: 'column',
                        alignItems: 'center', justifyContent: 'center',
                        gap: 14, textAlign: 'center', padding: 24, borderRadius: 12,
                    }}
                >
                    <div className="spinner-border" style={{ width: '3.2rem', height: '3.2rem', color: '#9a3197' }} aria-hidden="true" />
                    <strong style={{ fontSize: 20 }}>Fetching your universities…</strong>
                    <span className="text-muted" style={{ maxWidth: 460 }}>
                        We are analysing your profile and matching it against our catalogue. This usually takes about 15 seconds.
                    </span>
                </div>
            )}

            <div className="card find-fit-wizard-card">
                <h2 id="heading">Help us to find your dream university</h2>
                <p>From your information we can help you to get better results.</p>
                {quota && quota.limit > 0 && (
                    <div className={`alert ${quota.left > 0 ? 'alert-info' : 'alert-warning'} py-2`} role="status">
                        {quota.left > 0
                            ? `${quota.left} of ${quota.limit} Find Your Fit surveys left on your plan.`
                            : 'You have used every Find Your Fit survey included in your plan.'}
                    </div>
                )}

                <form id="msform" onSubmit={(e) => e.preventDefault()}>
                    <ul id="progressbar">
                        {Array.from({ length: MAX_STEPS }).map((_, i) => (
                            <li key={i} className={i === step ? 'active' : undefined}>
                                <p className="progress_ptag">{i + 1}</p>
                            </li>
                        ))}
                    </ul>

                    {/* Step 1 — country & course */}
                    {metaError && step === 0 && (
                        <div role="alert" className="alert alert-danger d-flex align-items-center justify-content-between flex-wrap gap-2" style={{ marginBottom: 16 }}>
                            <span>{metaError}</span>
                            <button type="button" className="btn btn-outline-danger btn-sm" onClick={() => window.location.reload()}>Try again</button>
                        </div>
                    )}
                    <fieldset style={{ display: step === 0 ? 'block' : 'none' }}>
                        <div className="form-card">
                            <div className="row row_display">
                                <div className="col-7">
                                    <h2 className="fs-title">Country &amp; Course:</h2>
                                </div>
                            </div>
                            <div className="inner_form_section">
                                <label className="fieldlabels">1. Which country do you want to choose?</label>
                                <SelectMenu
                                    ariaLabel="Country"
                                    value={countryId}
                                    onChange={(next) => {
                                        setCountryId(next);
                                        // The budget answer is denominated in the old
                                        // country's currency, so it cannot carry over.
                                        setAnswers((prev) => {
                                            if (!prev.Budget) return prev;
                                            const rest = { ...prev.Budget };
                                            delete rest[BUDGET_Q];
                                            return { ...prev, Budget: rest };
                                        });
                                    }}
                                    placeholder="Select Country"
                                    options={[
                                        { value: 'all', label: 'All countries' },
                                        // The countries master has case-duplicate rows
                                        // ("INDIA"/"India"); show each country once.
                                        ...countries
                                            .filter((c, i, all) => all.findIndex((x) => x.name.trim().toLowerCase() === c.name.trim().toLowerCase()) === i)
                                            .map((c) => ({ value: c.id, label: c.name })),
                                    ]}
                                />
                            </div>
                            <div className="inner_form_section">
                                <label className="fieldlabels">2. Which course and specialization you are open to?</label>
                                <MultiSelectMenu
                                    ariaLabel="Discipline"
                                    value={disciplineIds}
                                    onChange={setDisciplineIds}
                                    placeholder="Select Your Discipline (up to 3)"
                                    max={MAX_DISCIPLINES}
                                    options={disciplines.map((d) => ({ value: d.id, label: d.name }))}
                                />
                                <small className="text-muted d-block mt-1">
                                    Pick up to {MAX_DISCIPLINES} fields — we rank colleges that cover every one you choose.
                                </small>
                                {disciplines.length === 0 && (
                                    <p className="text-danger mb-0">Courses could not be loaded. Please refresh the page.</p>
                                )}
                            </div>

                            <div className="inner_form_section">
                                <label className="fieldlabels">3. Which level are you applying for?</label>
                                <SelectMenu
                                    ariaLabel="Study level"
                                    value={level}
                                    onChange={setLevel}
                                    placeholder="Select level (optional)"
                                    options={[
                                        { value: 'bachelor', label: "Bachelor's" },
                                        { value: 'master', label: "Master's" },
                                        { value: 'doctorate', label: 'Doctorate / PhD' },
                                    ]}
                                />
                                <small className="text-muted d-block mt-1">
                                    We only shortlist colleges that teach this level in your field. Leave it empty to see every level.
                                </small>
                            </div>

                            <div className="inner_form_section">
                                <label className="fieldlabels">4. Your current academic score (optional)</label>
                                <div className="d-flex gap-2 align-items-end flex-wrap">
                                    <input
                                        type="number"
                                        className="form-control"
                                        style={{ maxWidth: 160 }}
                                        placeholder="e.g. 7.5"
                                        min={0}
                                        step="0.01"
                                        value={gpaScore}
                                        onChange={(e) => setGpaScore(e.target.value)}
                                        aria-label="GPA or percentage"
                                    />
                                    <select
                                        className="form-select"
                                        style={{ maxWidth: 140 }}
                                        value={gpaScale}
                                        onChange={(e) => setGpaScale(e.target.value)}
                                        aria-label="GPA scale"
                                    >
                                        <option value="4">out of 4</option>
                                        <option value="5">out of 5</option>
                                        <option value="10">out of 10</option>
                                        <option value="100">percentage</option>
                                    </select>
                                </div>
                                <small className="text-muted d-block mt-1">
                                    Most universities here do not publish a numeric cut-off, so this is shown to you and used
                                    as context — never as an automatic rejection. We do not ask for backlogs: this portal is
                                    for students who have completed (or are completing) their degree.
                                </small>
                            </div>
                        </div>
                        <input type="button" name="next" className="next action-button" value="Next" style={{ color: '#fff' }} onClick={next} />
                    </fieldset>

                    {/* Step 2 — test scores (optional, read from TRU Achievable) */}
                    <fieldset style={{ display: step === 1 ? 'block' : 'none' }}>
                        <div className="form-card">
                            <div className="row row_display">
                                <div className="col-7">
                                    <h2 className="fs-title">Your Test Scores:</h2>
                                </div>
                            </div>
                            <div className="inner_form_section">
                                <p className="mb-3">
                                    If you have taken GRE, IELTS or TOEFL with TRU Achievable, we use the result to check each
                                    university&apos;s English requirement. You can continue without scores.
                                </p>

                                {scoresLoading && <p className="text-muted mb-3">Checking your TRU Achievable results…</p>}
                                {scoresError && <div className="alert alert-warning py-2">{scoresError}</div>}

                                {!scoresLoading && hasScores && (
                                    <div className="d-flex flex-wrap gap-3 mb-3">
                                        {scores?.gre && scores.gre.overall > 0 && (
                                            <div className="border rounded p-3" style={{ minWidth: 260 }}>
                                                <div className="text-muted small text-uppercase">GRE</div>
                                                <div style={{ fontSize: 24, fontWeight: 700, lineHeight: 1.2 }}>{scores.gre.overall}</div>
                                                <div className="small text-muted">
                                                    Q {scores.gre.quant || '—'} · V {scores.gre.verbal || '—'}
                                                    {scores.gre.awa ? ` · AWA ${scores.gre.awa}` : ''}
                                                </div>
                                                {scores.gre.taken_at && (
                                                    <div className="small text-muted">{fmtScoreDate(scores.gre.taken_at)}</div>
                                                )}
                                                {greGuidance && <div className="small mt-2">{greGuidance}</div>}
                                            </div>
                                        )}

                                        {scores?.ielts && scores.ielts.overall > 0 && (
                                            <div className="border rounded p-3" style={{ minWidth: 260 }}>
                                                <div className="text-muted small text-uppercase">IELTS</div>
                                                <div style={{ fontSize: 24, fontWeight: 700, lineHeight: 1.2 }}>
                                                    {scores.ielts.overall.toFixed(1)}
                                                </div>
                                                <div className="small text-muted">
                                                    L {scores.ielts.listening || '—'} · R {scores.ielts.reading || '—'} · W{' '}
                                                    {scores.ielts.writing || '—'} · S {scores.ielts.speaking || '—'}
                                                </div>
                                                {scores.ielts.taken_at && (
                                                    <div className="small text-muted">{fmtScoreDate(scores.ielts.taken_at)}</div>
                                                )}
                                            </div>
                                        )}

                                        {scores?.toefl && ((scores.toefl.overall ?? 0) > 0 || (scores.toefl.objective ?? 0) > 0) && (
                                            <div className="border rounded p-3" style={{ minWidth: 260 }}>
                                                <div className="text-muted small text-uppercase">TOEFL</div>
                                                <div style={{ fontSize: 24, fontWeight: 700, lineHeight: 1.2 }}>
                                                    {scores.toefl.complete && (scores.toefl.overall ?? 0) > 0
                                                        ? scores.toefl.overall
                                                        : `${scores.toefl.objective ?? 0}/60 objective`}
                                                </div>
                                                <div className="small text-muted">
                                                    R {scores.toefl.reading ?? '—'} · L {scores.toefl.listening ?? '—'} · W{' '}
                                                    {scores.toefl.writing || '—'} · S {scores.toefl.speaking || '—'}
                                                </div>
                                                {scores.toefl.pending && (
                                                    <div className="small text-warning mt-1">
                                                        Writing and Speaking are awaiting evaluation — no total yet.
                                                    </div>
                                                )}
                                                {scores.toefl.taken_at && (
                                                    <div className="small text-muted">{fmtScoreDate(scores.toefl.taken_at)}</div>
                                                )}
                                            </div>
                                        )}
                                    </div>
                                )}

                                {!scoresLoading && !hasScores && (
                                    <div className="alert alert-info py-2">
                                        No GRE, IELTS or TOEFL result is linked to your account yet. You can still run the
                                        survey — each university&apos;s requirement is shown so you know what to aim for.
                                    </div>
                                )}

                                {!scoresLoading && scores?.ielts && scores.ielts.overall === 0 &&
                                    ((scores.ielts.listening || 0) + (scores.ielts.reading || 0) +
                                        (scores.ielts.writing || 0) + (scores.ielts.speaking || 0) > 0) && (
                                        <div className="alert alert-secondary py-2">
                                            Some IELTS sections are recorded but the overall band is not available yet.
                                            It appears here once every section has been evaluated.
                                        </div>
                                    )}

                                {!scoresLoading && hasScores && (
                                    <div className="form-check mb-3">
                                        <input
                                            className="form-check-input"
                                            type="checkbox"
                                            id="use-scores"
                                            checked={useScores}
                                            onChange={(e) => setUseScores(e.target.checked)}
                                        />
                                        <label className="form-check-label" htmlFor="use-scores">
                                            Use these scores in my recommendations
                                        </label>
                                    </div>
                                )}

                                <a
                                    className="btn btn-outline-primary btn-sm"
                                    href={GRE_API_URL}
                                    target="_blank"
                                    rel="noopener noreferrer"
                                >
                                    {hasScores ? 'Improve my score on TRU Achievable' : 'Take a GRE / IELTS / TOEFL test on TRU Achievable'}
                                </a>
                            </div>
                        </div>
                        <input type="button" name="next" className="next action-button" value="Next" style={{ color: '#fff' }} onClick={next} />
                        <input type="button" name="previous" className="previous action-button-previous" value="Previous" style={{ color: '#fff' }} onClick={prev} />
                    </fieldset>

                    {/* Step 3 — priorities */}
                    <fieldset style={{ display: step === 2 ? 'block' : 'none' }}>
                        <div className="form-card">
                            <div className="row row_display">
                                <div className="col-7">
                                    <h2 className="fs-title">Your Priority:</h2>
                                </div>
                            </div>
                            <div className="inner_form_section">
                                <label className="fieldlabels">3. What is your main Priority?*</label>
                                <p>You can only choose any three options</p>
                                {PRIORITIES.map((p) => (
                                    <div className="form-check form-check-inline inner_form_ckeck" key={p}>
                                        <input
                                            className="form-check-input"
                                            type="checkbox"
                                            id={`priority-${p.replace(/\W+/g, '-')}`}
                                            value={p}
                                            checked={priorities.includes(p)}
                                            onChange={() => togglePriority(p)}
                                        />
                                        <label className="form-check-label" htmlFor={`priority-${p.replace(/\W+/g, '-')}`}>
                                            {p}
                                        </label>
                                    </div>
                                ))}
                            </div>
                        </div>
                        <input type="button" name="next" className="next action-button" value="Next" style={{ color: '#fff' }} onClick={next} />
                        <input type="button" name="previous" className="previous action-button-previous" value="Previous" style={{ color: '#fff' }} onClick={prev} />
                    </fieldset>

                    {/* Steps 3-5 — dynamic questions, one priority per step */}
                    {dynamicSteps.map((slot) => {
                        const priority = priorities[slot];
                        return (
                            <fieldset key={slot} style={{ display: step === 3 + slot ? 'block' : 'none' }}>
                                <div className="form-card mb-2">
                                    <div className="dynamic-questions-container">
                                        {priority ? (
                                            <div className="card mb-3">
                                                <div className="card-header">
                                                    <h5>{priority}</h5>
                                                </div>
                                                <div className="card-body">
                                                    {PRIORITY_QUESTIONS[priority].questions
                                                        .filter((q) => !(priority === 'Quality/ranking' && q.question === RANKING_QUESTION && answers[priority]?.[PREFER_RANKING_Q] === 'No'))
                                                        .map((q) => (
                                                        <div className="form-group" key={q.question}>
                                                            <label>{q.question}</label>
                                                            <br />
                                                            {q.question === RANKING_QUESTION ? (
                                                                <RankingPicker
                                                                    value={answers[priority]?.[q.question] || ''}
                                                                    onChange={(next) => setAnswer(priority, q.question, next)}
                                                                    disabled={answers[priority]?.[PREFER_RANKING_Q] === 'No'}
                                                                />
                                                            ) : q.question === BUDGET_Q ? (
                                                                <BudgetPicker
                                                                    value={answers[priority]?.[q.question] || ''}
                                                                    onChange={(next) => setAnswer(priority, q.question, next)}
                                                                    countryName={countries.find((c) => c.id === countryId)?.name || ''}
                                                                    countryCurrencyMap={countryCurrencyMap}
                                                                />
                                                            ) : (
                                                                q.type === 'radio' &&
                                                                (q.options || []).map((opt) => (
                                                                    <div className="form-check" key={opt}>
                                                                        <input
                                                                            className="form-check-input"
                                                                            type="radio"
                                                                            name={`${priority}-${q.question}`}
                                                                            value={opt}
                                                                            id={`${priority}-${q.question}-${opt}`.replace(/\W+/g, '-')}
                                                                            checked={answers[priority]?.[q.question] === opt}
                                                                            onChange={() => setAnswer(priority, q.question, opt)}
                                                                        />
                                                                        <label
                                                                            className="form-check-label"
                                                                            htmlFor={`${priority}-${q.question}-${opt}`.replace(/\W+/g, '-')}
                                                                        >
                                                                            {opt}
                                                                        </label>
                                                                    </div>
                                                                ))
                                                            )}
                                                            {q.type === 'text' && q.question !== BUDGET_Q && (
                                                                <input
                                                                    type="text"
                                                                    className="form-control"
                                                                    name={q.question}
                                                                    value={answers[priority]?.[q.question] || ''}
                                                                    onChange={(e) => setAnswer(priority, q.question, e.target.value)}
                                                                />
                                                            )}
                                                            {q.type === 'select' && (
                                                                <SelectMenu
                                                                    value={answers[priority]?.[q.question] || ''}
                                                                    onChange={(next) => setAnswer(priority, q.question, next)}
                                                                    placeholder="Select"
                                                                    options={(q.options || []).map((opt) => ({ value: opt, label: opt }))}
                                                                />
                                                            )}
                                                            {q.question === RANKING_QUESTION && (
                                                                <small className="text-muted d-block mt-1">
                                                                    We shortlist universities inside this world-ranking band (QS where the
                                                                    university is QS-ranked). If our catalogue has too few of them, we widen
                                                                    the band — or use all colleges — and tell you on the result page.
                                                                    <br />
                                                                    Our AI recommender re-orders the matches inside the band you
                                                                    choose (or all colleges when you skip the band); it takes about
                                                                    15 seconds.
                                                                </small>
                                                            )}
                                                        </div>
                                                    ))}
                                                </div>
                                            </div>
                                        ) : (
                                            <p className="text-muted mb-0">No priority selected for this step.</p>
                                        )}
                                    </div>
                                </div>
                                <input type="button" name="next" className="next action-button" value="Next" style={{ color: '#fff' }} onClick={next} />
                                <input type="button" name="previous" className="previous action-button-previous" value="Previous" style={{ color: '#fff' }} onClick={prev} />
                            </fieldset>
                        );
                    })}

                    {/* Step 6 — intake + submit */}
                    <fieldset style={{ display: step === MAX_STEPS - 1 ? 'block' : 'none' }}>
                        <div className="form-card">
                            <div className="inner_form_section">
                                <p>Which intake you are targeting?</p>
                                <SelectMenu
                                    value={intake}
                                    onChange={setIntake}
                                    placeholder="Select intake"
                                    options={intakeOptions.map((m) => ({ value: m, label: m }))}
                                />
                            </div>
                        </div>
                        <input
                            type="button"
                            name="submit"
                            className="submit action-button"
                            value="Submit"
                            style={{ color: '#fff' }}
                            onClick={submit}
                            disabled={submitting || (quota !== null && quota.left <= 0)}
                        />
                        {quota !== null && quota.left <= 0 && (
                            <p className="text-warning mt-2 mb-0">
                                You have no surveys left on your plan.{' '}
                                <Link href="/student/plans" className="fw-semibold">Upgrade your plan</Link> to continue.
                            </p>
                        )}
                        <input type="button" name="previous" className="previous action-button-previous" value="Previous" style={{ color: '#fff' }} onClick={prev} />
                    </fieldset>

                    {error && <p className="text-danger mt-3">{error}</p>}
                </form>
            </div>
        </div>
    );
}
