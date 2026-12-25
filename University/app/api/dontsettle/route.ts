import { NextRequest, NextResponse } from 'next/server';
import { API_URL } from '@/lib/config';
import { fetchUpstream, forwardUpstreamError, upstreamUnreachable } from '@/lib/server-proxy';


export async function GET(request: NextRequest) {
    const searchParams = request.nextUrl.searchParams;
    const page = searchParams.get('page') || '1';

    try {
        const response = await fetchUpstream(`${API_URL}/api/dontsettle/data?page=${page}`, {
            method: 'GET',
            headers: {
                'Content-Type': 'application/json',
            },
            next: { revalidate: 300 },
        } as RequestInit & { next: { revalidate: number } });

        if (!response.ok) {
            return forwardUpstreamError(response, 'Failed to fetch universities');
        }

        const data = await response.json();
        return NextResponse.json(data);
    } catch (error) {
        return upstreamUnreachable("DontSettle GET", error);
    }
}

export async function POST(request: NextRequest) {
    const searchParams = request.nextUrl.searchParams;
    const page = searchParams.get('page') || '1';

    try {
        const filters = await request.json();

        const response = await fetchUpstream(`${API_URL}/api/dontsettle/data?page=${page}`, {
            method: 'POST',
            headers: {
                'Content-Type': 'application/json',
            },
            body: JSON.stringify(filters),
        });

        if (!response.ok) {
            return forwardUpstreamError(response, 'Failed to fetch universities');
        }

        const data = await response.json();
        return NextResponse.json(data);
    } catch (error) {
        return upstreamUnreachable("DontSettle POST", error);
    }
}
