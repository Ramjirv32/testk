import { NextResponse } from 'next/server';
import { API_URL } from '@/lib/config';
import { fetchUpstream, forwardUpstreamError, upstreamUnreachable } from '@/lib/server-proxy';

// Public currency list — proxied like the dontsettle endpoints so the
// browser never talks cross-origin to the Go backend.
export async function GET() {
    try {
        const response = await fetchUpstream(`${API_URL}/api/currencies`, {
            method: 'GET',
            headers: { 'Content-Type': 'application/json' },
            // No cache: an admin can add/rename a currency and the header
            // selector must reflect it on the next page load. The daily rate
            // refresh happens in the Go backend, not here.
            cache: 'no-store',
        });

        if (!response.ok) {
            return forwardUpstreamError(response, 'Failed to fetch currencies');
        }

        const data = await response.json();
        return NextResponse.json(data);
    } catch (error) {
        return upstreamUnreachable("currencies proxy", error);
    }
}
