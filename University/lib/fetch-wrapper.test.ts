import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { apiFetch, safeApiErrorMessage } from './fetch-wrapper';

function jsonResponse(status: number, body: unknown, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });
}

describe('apiFetch error contract', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('surfaces the backend error message and code on non-OK responses', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      jsonResponse(404, { error: 'No account found for this email. Please create an account first.', code: 'account_not_found' })
    ));
    const res = await apiFetch('/api/auth/login', { method: 'POST' });
    expect(res.ok).toBe(false);
    expect(res.status).toBe(404);
    expect(res.error).toBe('No account found for this email. Please create an account first.');
    expect(res.code).toBe('account_not_found');
  });

  it('falls back to the status map when the body has no usable error', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      jsonResponse(403, { unexpected: true })
    ));
    const res = await apiFetch('/api/x');
    expect(res.error).toBe(safeApiErrorMessage(403));
    expect(res.code).toBeUndefined();
  });

  it('falls back when the error body is not JSON', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      new Response('<html>Bad Gateway</html>', { status: 502, headers: { 'Content-Type': 'text/html' } })
    ));
    const res = await apiFetch('/api/x');
    expect(res.error).toBe(safeApiErrorMessage(502));
  });

  it('captures Retry-After on 429 responses', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      jsonResponse(429, { error: 'Too many attempts. Please wait a moment and try again.', code: 'rate_limited' }, { 'Retry-After': '300' })
    ));
    const res = await apiFetch('/api/x');
    expect(res.code).toBe('rate_limited');
    expect(res.retryAfter).toBe(300);
  });

  it('reports network failure distinctly from HTTP errors', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    const res = await apiFetch('/api/x');
    expect(res.ok).toBe(false);
    expect(res.status).toBe(0);
    expect(res.error).toMatch(/check your connection/i);
  });

  it('returns parsed data on success', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(
      jsonResponse(200, { message: 'ok', user: { id: 1 } })
    ));
    const res = await apiFetch('/api/x');
    expect(res.ok).toBe(true);
    expect((res.data as any).user.id).toBe(1);
  });
});

describe('safeApiErrorMessage', () => {
  it('maps every auth-relevant status to a user-safe sentence', () => {
    for (const status of [400, 401, 403, 404, 409, 429, 500]) {
      const msg = safeApiErrorMessage(status);
      expect(msg.length).toBeGreaterThan(10);
      // never leaks technical detail
      expect(msg).not.toMatch(/mongo|bson|deadline exceeded|nil pointer/i);
    }
  });
});
