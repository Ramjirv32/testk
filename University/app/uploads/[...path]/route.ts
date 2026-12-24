import { NextRequest, NextResponse } from 'next/server';
import { API_URL } from '@/lib/config';

/**
 * Uploaded media proxy.
 *
 * Images are stored in object storage and served by the Go API under
 * /uploads/<name>. Older blog rows saved a relative "/uploads/..." path, so
 * the site origin must be able to serve it too. This forwards to the API,
 * which streams the object from MinIO (or local disk in development).
 */
export async function GET(req: NextRequest, ctx: { params: Promise<{ path: string[] }> }) {
    try {
        const { path } = await ctx.params;
        const target = `${API_URL}/uploads/${path.map(encodeURIComponent).join('/')}`;
        const upstream = await fetch(target, { cache: 'no-store' });
        if (!upstream.ok) {
            return new NextResponse(null, { status: upstream.status });
        }
        const body = await upstream.arrayBuffer();
        return new NextResponse(body, {
            status: 200,
            headers: {
                'content-type': upstream.headers.get('content-type') || 'application/octet-stream',
                'cache-control': 'public, max-age=604800, stale-while-revalidate=86400',
            },
        });
    } catch {
        return new NextResponse(null, { status: 502 });
    }
}
