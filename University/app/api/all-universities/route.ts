import { NextRequest, NextResponse } from 'next/server';
import { API_URL } from '@/lib/config';
import { fetchUpstream, forwardUpstreamError, upstreamUnreachable } from '@/lib/server-proxy';

// The university directory is public and read-mostly; a short revalidate window
// keeps the sitemap and the directory page from hammering the Go API on every
// request. It still goes through the shared proxy so it gets the timeout and
// the consistent error shape.
const DIRECTORY_CACHE_SECONDS = 300;

export async function GET(request: NextRequest) {
  const upstream = new URL('/api/all-universities', API_URL);
  request.nextUrl.searchParams.forEach((value: string, key: string) => {
    upstream.searchParams.set(key, value);
  });

  try {
    const response = await fetchUpstream(upstream.toString(), {
      next: { revalidate: DIRECTORY_CACHE_SECONDS },
    } as RequestInit & { next: { revalidate: number } });

    if (!response.ok) {
      return forwardUpstreamError(response, 'Unable to load the university directory.');
    }
    return NextResponse.json(await response.json());
  } catch (error) {
    return upstreamUnreachable('university directory proxy', error);
  }
}
