/**
 * Cross-app returnTo validation for the TRU ↔ TRU Achievable account flow.
 *
 * TRU Achievable sends new users here to create their account:
 *   /signup?returnTo=<achiever>/signin?... 
 * After signup and login, TRU must hand the browser back to that URL. Because
 * the value is an attacker-controlled redirect, only HTTPS URLs on the
 * toprankinguniversity.com domain family (plus localhost in development) are
 * accepted; everything else is ignored and the normal in-app redirect runs.
 */

export function isAllowedCrossAppUrl(value: string): boolean {
    try {
        const u = new URL(value);
        const host = u.hostname;
        const isLocal = host === 'localhost' || host === '127.0.0.1';
        if (u.protocol !== 'https:' && !isLocal) return false;
        if (u.protocol !== 'http:' && u.protocol !== 'https:') return false;
        if (u.username || u.password) return false;
        return (
            isLocal ||
            host === 'toprankinguniversity.com' ||
            host.endsWith('.toprankinguniversity.com')
        );
    } catch {
        return false;
    }
}

export function getReturnToFromLocation(): string | null {
    if (typeof window === 'undefined') return null;
    const v = new URLSearchParams(window.location.search).get('returnTo');
    return v && isAllowedCrossAppUrl(v) ? v : null;
}

const STASH_KEY = 'tru_returnTo';

export function stashReturnTo(value: string) {
    try {
        if (isAllowedCrossAppUrl(value)) sessionStorage.setItem(STASH_KEY, value);
    } catch {
        /* storage unavailable */
    }
}

export function readStashedReturnTo(): string | null {
    try {
        const v = sessionStorage.getItem(STASH_KEY);
        return v && isAllowedCrossAppUrl(v) ? v : null;
    } catch {
        return null;
    }
}

export function clearStashedReturnTo() {
    try {
        sessionStorage.removeItem(STASH_KEY);
    } catch {
        /* storage unavailable */
    }
}
