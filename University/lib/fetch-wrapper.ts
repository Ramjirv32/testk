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

export function handleAuthenticatedUnauthorized(response: Response, options?: RequestInit): void {
  if (response.status !== 401 || typeof window === 'undefined') return;
  const headers = new Headers(options?.headers);
  if (!headers.has('Authorization')) return;

  localStorage.removeItem('token');
  localStorage.removeItem('user');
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
      const controller = new AbortController();
      const timeoutId = setTimeout(() => controller.abort(), timeout);

      const response = await fetch(url, {
        ...fetchOptions,
        signal: controller.signal,
      });

      clearTimeout(timeoutId);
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
        return {
          ok: false,
          status: response.status,
          error: safeApiErrorMessage(response.status),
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
