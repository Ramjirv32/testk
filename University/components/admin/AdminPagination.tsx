'use client';

/**
 * Numbered pagination for the admin tables — same shape as the student test
 * dashboard: ‹ 1 2 3 … last ›, current page highlighted, with a
 * "Page X of Y · N items" caption.
 */
export default function AdminPagination({
    page,
    totalPages,
    total,
    onChange,
    color = '#070642',
    itemLabel = 'items',
}: {
    page: number;
    totalPages: number;
    total: number;
    onChange: (page: number) => void;
    color?: string;
    itemLabel?: string;
}) {
    if (total <= 0 || totalPages <= 0) return null;

    const pages: (number | '…')[] = [];
    if (totalPages <= 7) {
        for (let i = 1; i <= totalPages; i++) pages.push(i);
    } else {
        pages.push(1);
        if (page > 3) pages.push('…');
        for (let i = Math.max(2, page - 1); i <= Math.min(totalPages - 1, page + 1); i++) pages.push(i);
        if (page < totalPages - 2) pages.push('…');
        pages.push(totalPages);
    }

    const navBtn = (label: string, target: number, disabled: boolean) => (
        <button
            type="button"
            disabled={disabled}
            onClick={() => onChange(target)}
            style={{
                padding: '5px 10px', borderRadius: 6, border: '1px solid #e5e7eb',
                background: 'white', color: disabled ? '#cbd5e1' : '#374151',
                fontWeight: 700, fontSize: 12, cursor: disabled ? 'not-allowed' : 'pointer',
            }}
        >
            {label}
        </button>
    );

    return (
        <div
            style={{
                display: 'flex', justifyContent: 'space-between', alignItems: 'center',
                gap: 8, flexWrap: 'wrap', padding: '10px 16px', borderTop: '1px solid #f3f4f6',
            }}
        >
            <span style={{ fontSize: 12, color: '#6b7280' }}>
                Page {page} of {totalPages} · {total} {itemLabel}
            </span>
            <div style={{ display: 'flex', gap: 6, alignItems: 'center' }}>
                {navBtn('‹', Math.max(1, page - 1), page === 1)}
                {pages.map((p, idx) =>
                    p === '…' ? (
                        <span key={`e-${idx}`} style={{ color: '#9ca3af', padding: '0 4px' }}>…</span>
                    ) : (
                        <button
                            key={p}
                            type="button"
                            onClick={() => onChange(p)}
                            aria-current={p === page ? 'page' : undefined}
                            style={{
                                minWidth: 32, padding: '5px 8px', borderRadius: 6,
                                border: p === page ? '1px solid transparent' : '1px solid #e5e7eb',
                                background: p === page ? color : 'white',
                                color: p === page ? 'white' : '#374151',
                                fontWeight: 700, fontSize: 12, cursor: 'pointer',
                            }}
                        >
                            {p}
                        </button>
                    ),
                )}
                {navBtn('›', Math.min(totalPages, page + 1), page === totalPages)}
            </div>
        </div>
    );
}
