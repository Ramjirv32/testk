import { handleAuthenticatedUnauthorized, safeApiErrorMessage } from '@/lib/fetch-wrapper';

export class AdminApiError extends Error {
  /** Machine-readable backend error code, when the server sent one. */
  code?: string;

  constructor(message: string, code?: string) {
    super(message);
    this.name = 'AdminApiError';
    this.code = code;
  }
}

/**
 * Fetch for admin pages. On non-OK responses the backend error body
 * ({error, code}) is surfaced instead of a generic status-only message, so
 * admin users see what actually happened (e.g. "registration already approved")
 * rather than "This request conflicts with the current data".
 */
export async function adminFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(input, { credentials: 'include', ...init });
  } catch {
    throw new AdminApiError('Could not reach the service. Please check your connection and try again.');
  }
  handleAuthenticatedUnauthorized(response, init);
  if (!response.ok) {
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
      // Non-JSON error body — fall back to the status map.
    }
    throw new AdminApiError(serverError || safeApiErrorMessage(response.status), serverCode);
  }
  return response;
}
