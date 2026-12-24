import { NextResponse } from 'next/server';

/**
 * Shared helpers for the app/api/* proxy routes. Goals:
 *  - upstream calls time out instead of hanging the route forever
 *  - the Go backend's error body ({error, code}) is forwarded to the browser
 *    at the upstream status instead of being flattened into a generic 500
 *  - network failures produce one consistent shape: {error, code}
 */

const UPSTREAM_TIMEOUT_MS = 20000;

export async function fetchUpstream(input: string, init?: RequestInit): Promise<Response> {
  return fetch(input, { ...init, signal: AbortSignal.timeout(UPSTREAM_TIMEOUT_MS) });
}

/** Forward an upstream non-OK response preserving status and error body. */
export async function forwardUpstreamError(response: Response, fallbackMessage: string): Promise<NextResponse> {
  let body: any = { error: fallbackMessage };
  try {
    const parsed = await response.clone().json();
    if (parsed && typeof parsed === 'object' && typeof parsed.error === 'string') {
      body = parsed;
    }
  } catch {
    // upstream sent a non-JSON error body — use the fallback shape
  }
  return NextResponse.json(body, { status: response.status });
}

/** Consistent response when the upstream cannot be reached at all. */
export function upstreamUnreachable(context: string, error: unknown): NextResponse {
  console.error(`${context}:`, error);
  const timedOut = error instanceof Error && (error.name === 'TimeoutError' || error.name === 'AbortError');
  return NextResponse.json(
    {
      error: timedOut
        ? 'The data service is taking too long to respond. Please try again in a few minutes.'
        : 'The data service is temporarily unavailable. Please try again in a few minutes.',
      code: 'service_unavailable',
    },
    { status: 502 },
  );
}
