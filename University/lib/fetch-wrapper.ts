/**
 * Fetch wrapper to handle API calls with better error handling and CORS support
 */

export interface FetchOptions extends RequestInit {
  timeout?: number;
  retries?: number;
}

export interface FetchResponse<T = any> {
  ok: boolean;
  status: number;
  data?: T;
  error?: string;
  /** Machine-readable code from the backend error contract, when present. */
  code?: string;
  /** Seconds the server asked us to wait before retrying (429 responses). */
  retryAfter?: number;
  raw?: Response;
}

const DEFAULT_TIMEOUT = 30000;
const DEFAULT_RETRIES = 0;

export function safeApiErrorMessage(status: number): string {
  if (status === 401) return 'Your session has expired. Please sign in again.';
  if (status === 403) return 'You do not have permission to complete this request.';
  if (status === 404) return 'The requested information could not be found.';
  if (status === 409) return 'This request conflicts with the current data. Refresh and try again.';
  if (status === 400 || status === 422) return 'Please review the information and try again.';
  if (status === 429) return 'Too many requests. Please wait a moment and try again.';
  return 'The service is temporarily unavailable. Please try again.';
}

export function handleAuthenticatedUnauthorized(response: Response, _options?: RequestInit): void {
  if (response.status !== 401 || typeof window === 'undefined') return;

  // The session lives in an HttpOnly cookie, so most requests carry no
  // Authorization header. Redirecting only when that header exists meant the
  // cookie-only case never reached the login page.
  const path = window.location.pathname;
  if (path.startsWith('/login') || path.startsWith('/signup')) return;
  window.location.assign('/login');
}

/**
 * Make an API call with timeout, retry, and better error handling
 */
export async function apiFetch<T = any>(
  url: string,
  options: FetchOptions = {}
): Promise<FetchResponse<T>> {
  const {
    timeout = DEFAULT_TIMEOUT,
    retries = DEFAULT_RETRIES,
    ...fetchOptions
  } = options;

  let attempt = 0;

  while (attempt <= retries) {
    try {
      let response: Response;
      const doFetch = async (init: RequestInit): Promise<Response> => {
        const controller = new AbortController();
        const timeoutId = setTimeout(() => controller.abort(), timeout);
        try {
          return await fetch(url, {
            credentials: 'include',
            ...init,
            signal: controller.signal,
          });
        } finally {
          // Also runs when fetch throws, so the abort timer is never leaked.
          clearTimeout(timeoutId);
        }
      };

      response = await doFetch(fetchOptions);
      if (response.status === 401) {
        // The in-memory Bearer token outlives nothing useful: if it is stale,
        // favour the HttpOnly cookie session and retry once without it.
        const headers = new Headers((fetchOptions.headers as HeadersInit | undefined) ?? undefined);
        if (headers.has('Authorization')) {
          headers.delete('Authorization');
          response = await doFetch({ ...fetchOptions, headers });
        }
      }

      handleAuthenticatedUnauthorized(response, fetchOptions);

      // Handle response
      if (response.ok) {
        try {
          const data = await response.json();
          return { ok: true, status: response.status, data, raw: response };
        } catch {
          // Response is ok but not JSON
          return { ok: true, status: response.status, raw: response };
        }
      } else {
        // Read the backend error body: the contract is {error, code} where
        // `error` is already a safe user-facing sentence. The status-only
        // fallback map is the last resort for non-JSON or legacy responses.
        let serverError = '';
        let serverCode: string | undefined;
        try {
          const body = await response.clone().json();
          if (body && typeof body === 'object') {
            if (typeof (body as any).error === 'string' && (body as any).error.trim()) {
              serverError = (body as any).error;
            }
            if (typeof (body as any).code === 'string' && (body as any).code.trim()) {
              serverCode = (body as any).code;
            }
          }
        } catch {
          // Non-JSON error body — the status fallback covers it.
        }
        const retryAfterHeader = response.headers.get('Retry-After');
        const retryAfter = retryAfterHeader ? parseInt(retryAfterHeader, 10) || undefined : undefined;
        return {
          ok: false,
          status: response.status,
          error: serverError || safeApiErrorMessage(response.status),
          code: serverCode,
          retryAfter,
          raw: response,
        };
      }
    } catch (err: any) {
      attempt++;

      // Don't retry on abort or other client errors
      if (err.name === 'AbortError') {
        return {
          ok: false,
          status: 0,
          error: 'The request timed out. Please try again.',
        };
      }

      // Retry on network errors
      if (attempt <= retries) {
        await new Promise(resolve => setTimeout(resolve, 1000 * attempt)); // Exponential backoff
      }
    }
  }

  return {
    ok: false,
    status: 0,
    error: 'Could not reach the service. Please check your connection and try again.',
  };
}

/**
 * Helper for GET requests
 */
export function get<T = any>(url: string, options?: FetchOptions) {
  return apiFetch<T>(url, {
    method: 'GET',
    ...options,
  });
}

/**
 * Helper for POST requests
 */
export function post<T = any>(url: string, body?: any, options?: FetchOptions) {
  return apiFetch<T>(url, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...options?.headers,
    },
    body: body ? JSON.stringify(body) : undefined,
    ...options,
  });
}

/**
 * Helper for PATCH requests
 */
export function patch<T = any>(url: string, body?: any, options?: FetchOptions) {
  return apiFetch<T>(url, {
    method: 'PATCH',
    headers: {
      'Content-Type': 'application/json',
      ...options?.headers,
    },
    body: body ? JSON.stringify(body) : undefined,
    ...options,
  });
}

/**
 * Helper for DELETE requests
 */
export function deleteFetch<T = any>(url: string, options?: FetchOptions) {
  return apiFetch<T>(url, {
    method: 'DELETE',
    ...options,
  });
}
