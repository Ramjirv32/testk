const DATE_TIME_OPTIONS: Intl.DateTimeFormatOptions = {
    year: 'numeric',
    month: 'short',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: true,
};

const TIME_OPTIONS: Intl.DateTimeFormatOptions = {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: true,
};

function toDate(value: string | number | Date | null | undefined): Date | null {
    if (value === null || value === undefined || value === '') return null;
    const date = value instanceof Date ? value : new Date(value);
    return Number.isNaN(date.getTime()) ? null : date;
}

/** Admin timestamps always read as "20 Oct 2026, 07:16:27 pm" regardless of browser locale. */
export function formatAdminDateTime(value?: string | number | Date | null, fallback = '—'): string {
    const date = toDate(value);
    if (!date) return value ? String(value) : fallback;
    return date.toLocaleString('en-US', DATE_TIME_OPTIONS);
}

export function formatAdminTime(value?: string | number | Date | null, fallback = '—'): string {
    const date = toDate(value);
    if (!date) return value ? String(value) : fallback;
    return date.toLocaleTimeString('en-US', TIME_OPTIONS);
}
