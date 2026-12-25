import { NextRequest, NextResponse } from 'next/server';
import { API_URL } from '@/lib/config';
import { fetchUpstream, forwardUpstreamError, upstreamUnreachable } from '@/lib/server-proxy';


export async function GET() {
    try {
        const response = await fetchUpstream(`${API_URL}/api/dontsettle/disciplines`, {
                credentials: 'include',
            method: 'GET',
            headers: {
                'Content-Type': 'application/json',
            },
            next: { revalidate: 3600 },
        } as RequestInit & { next: { revalidate: number } });

        if (!response.ok) {
            return forwardUpstreamError(response, 'Failed to fetch disciplines');
        }

        const data = await response.json();
        return NextResponse.json(data);
    } catch (error) {
        return upstreamUnreachable("dontsettle disciplines", error);
    }
}
