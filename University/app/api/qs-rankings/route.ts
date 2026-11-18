import { NextRequest, NextResponse } from 'next/server';
import { safeApiErrorMessage } from '@/lib/fetch-wrapper';

const GO_API_URL = process.env.NEXT_PUBLIC_GO_API_URL || 'http://localhost:7000';

export async function GET(request: NextRequest) {
  const upstream = new URL('/api/qs-rankings', GO_API_URL);
  request.nextUrl.searchParams.forEach((value: string, key: string) => upstream.searchParams.set(key, value));

  try {
    const response = await fetch(upstream, { cache: 'no-store' });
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
