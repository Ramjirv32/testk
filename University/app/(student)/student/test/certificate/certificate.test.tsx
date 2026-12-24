import { describe, it, expect, vi, afterEach } from 'vitest';
import { render, screen, cleanup } from '@testing-library/react';

// The certificate must be built ONLY from the server-side result. Query-string
// score/name/type are forgeable, so a crafted URL must not produce a certificate.

const push = vi.fn();

vi.mock('next/navigation', () => ({
  useSearchParams: () => new URLSearchParams('id=res-1&type=MVTI&name=Anyone&score=999&maxScore=70'),
  useRouter: () => ({ push }),
}));

const stableUser = { id: 'u1', name: 'Real Student' };
vi.mock('@/contexts/AuthContext', () => ({
  useAuth: () => ({ user: stableUser, isLoading: false }),
}));

import CertificatePage from './page';

describe('certificate page', () => {
  afterEach(() => {
    cleanup();
    vi.unstubAllGlobals();
    push.mockClear();
  });

  it('renders the stored result, ignoring forged query-string score and name', async () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => Promise.resolve(
      new Response(JSON.stringify({
        results: [{
          id: 'res-1',
          test_type: 'mvti',
          mbti_type: 'INTJ',
          total_score: 42,
          max_score: 70,
          completed_at: '2026-01-01T00:00:00Z',
        }],
      }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    )));

    render(<CertificatePage />);

    // Name comes from the authenticated user, never the ?name= param.
    expect(await screen.findByText(/Real Student/i)).toBeInTheDocument();
    expect(screen.queryByText(/Anyone/i)).not.toBeInTheDocument();
  });

  it('rejects a result id that is not in the caller’s own results', async () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => Promise.resolve(
      new Response(JSON.stringify({ results: [] }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      })
    )));

    render(<CertificatePage />);

    expect(await screen.findByRole('alert')).toHaveTextContent(/could not be verified/i);
  });

  it('does not certify a result with impossible numbers', async () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(() => Promise.resolve(
      new Response(JSON.stringify({
        results: [{ id: 'res-1', test_type: 'mvti', total_score: 999, max_score: 70, completed_at: '2026-01-01T00:00:00Z' }],
      }), { status: 200, headers: { 'Content-Type': 'application/json' } })
    )));

    render(<CertificatePage />);

    expect(await screen.findByRole('alert')).toHaveTextContent(/invalid/i);
  });
});