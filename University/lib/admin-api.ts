import { handleAuthenticatedUnauthorized, safeApiErrorMessage } from '@/lib/fetch-wrapper';

export class AdminApiError extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'AdminApiError';
  }
}

function safeMessageForStatus(status: number): string {
  return safeApiErrorMessage(status);
}

export async function adminFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  let response: Response;
  try {
    response = await fetch(input, init);
  } catch {
    throw new AdminApiError('Could not reach the service. Please check your connection and try again.');
  }
  handleAuthenticatedUnauthorized(response, init);
  if (!response.ok) throw new AdminApiError(safeMessageForStatus(response.status));
  return response;
}
