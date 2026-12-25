import { NextRequest, NextResponse } from 'next/server';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';
import { fetchUpstream } from '@/lib/server-proxy';

const GO_API_URL = process.env.NEXT_PUBLIC_GO_API_URL || 'http://localhost:7500';

export async function GET(request: NextRequest) {
  const upstream = new URL('/api/qs-rankings', GO_API_URL);
  request.nextUrl.searchParams.forEach((value: string, key: string) => upstream.searchParams.set(key, value));

  try {
    const response = await fetchUpstream(upstream.toString(), {
      next: { revalidate: 300 },
    } as RequestInit & { next: { revalidate: number } });
    if (!response.ok) {
      return NextResponse.json({ error: safeApiErrorMessage(response.status) }, { status: response.status });
    }
    return NextResponse.json(await response.json());
  } catch (error) {
    console.error('Unable to load QS rankings from Go Engine:', error);
    return NextResponse.json(
      { error: 'QS rankings service is unavailable' },
      { status: 503 },
    );
  }
}
