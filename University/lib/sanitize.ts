// Allowlist-based HTML sanitizer for rich blog content rendered with
// dangerouslySetInnerHTML. Uses the browser's own parser (DOMParser) rather
// than regexes, keeps only known-safe formatting tags/attributes, enforces
// safe URL protocols, and drops everything else — including SVG/MathML
// namespaces entirely, which closes the mutation-XSS vectors that plague
// naive sanitizers. Runs client-side where blog content is fetched.

const ALLOWED_TAGS = new Set([
    'a', 'abbr', 'b', 'blockquote', 'br', 'caption', 'cite', 'code', 'col',
    'colgroup', 'dd', 'div', 'dl', 'dt', 'em', 'figcaption', 'figure', 'h1',
    'h2', 'h3', 'h4', 'h5', 'h6', 'hr', 'i', 'img', 'kbd', 'li', 'mark', 'ol',
    'p', 'pre', 'q', 's', 'small', 'span', 'strong', 'sub', 'sup', 'table',
    'tbody', 'td', 'tfoot', 'th', 'thead', 'tr', 'u', 'ul',
]);

// Tags removed together with their contents (never unwrapped).
const DROP_WITH_CONTENTS = new Set([
    'script', 'style', 'iframe', 'object', 'embed', 'form', 'input', 'button',
    'textarea', 'select', 'option', 'svg', 'math', 'template', 'noscript',
    'link', 'meta', 'base', 'audio', 'video', 'source', 'track', 'canvas',
]);

const ALLOWED_ATTRS = new Set([
    'href', 'src', 'alt', 'title', 'width', 'height', 'colspan', 'rowspan',
    'class', 'id', 'target', 'rel', 'cite', 'datetime', 'start', 'type',
]);

const URL_ATTRS = new Set(['href', 'src', 'cite']);

function isSafeUrl(value: string): boolean {
    const v = value.trim().replace(/[\x00-\x20\s]+/g, '').toLowerCase();
    if (v === '') return true;
    if (v.startsWith('#') || v.startsWith('/') || v.startsWith('./') || v.startsWith('../')) return true;
    return /^(https?:|mailto:|tel:)/.test(v);
}

export function sanitizeHtml(dirty: string | undefined | null): string {
    if (!dirty) return '';
    if (typeof window === 'undefined' || typeof DOMParser === 'undefined') return '';

    const doc = new DOMParser().parseFromString(dirty, 'text/html');

    const walk = (node: Node): void => {
        // Copy children first — we mutate the tree while walking it.
        const children = Array.from(node.childNodes);
        for (const child of children) {
            if (child.nodeType === Node.COMMENT_NODE) {
                child.remove();
                continue;
            }
            if (child.nodeType !== Node.ELEMENT_NODE) continue;

            const el = child as Element;
            const tag = el.tagName.toLowerCase();

            if (DROP_WITH_CONTENTS.has(tag)) {
                el.remove();
                continue;
            }
            if (!ALLOWED_TAGS.has(tag)) {
                // Unwrap: keep the children, drop the unknown wrapper.
                while (el.firstChild) {
                    el.parentNode?.insertBefore(el.firstChild, el);
                }
                el.remove();
                continue;
            }

            for (const attr of Array.from(el.attributes)) {
                const name = attr.name.toLowerCase();
                const stripped = !ALLOWED_ATTRS.has(name) || name.startsWith('on') || name === 'srcdoc' || name === 'formaction' || name === 'style';
                if (stripped) {
                    el.removeAttribute(attr.name);
                    continue;
                }
                if (URL_ATTRS.has(name) && !isSafeUrl(attr.value)) {
                    el.removeAttribute(attr.name);
                    continue;
                }
                if (name === 'target') {
                    el.setAttribute('rel', 'noopener noreferrer');
                }
            }

            walk(el);
        }
    };

    walk(doc.body);
    return doc.body.innerHTML;
}
