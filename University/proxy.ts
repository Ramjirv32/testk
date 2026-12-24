import { NextResponse, type NextRequest } from 'next/server';

/**
 * Server-side route guard for protected areas (Next.js 16 proxy convention).
 *
 * IMPORTANT: this is a *presence* check only. It verifies the HttpOnly session
 * cookie (bos_jwt) is attached to the request so a logged-out user (or one with
 * JS disabled) is redirected before any protected DOM renders.
 *
 * It does NOT validate the token — real authorization always happens on the Go
 * API (AuthMiddleware / AdminMiddleware). The client-side guards in AuthContext
 * and AdminLayout remain as defense-in-depth.
 *
 * Cookie contract:
 *   bos_jwt     — HttpOnly API session cookie (api.<domain>); never visible here.
 *   tru_session — non-sensitive first-party marker set by this frontend after a
 *                 successful login, so the presence check works when the API is
 *                 on another registrable domain (toprankinguniversity.com vs
 *                 api.cloudlab.works). Real authorization stays on the API.
 */
const SESSION_COOKIE = 'bos_jwt';
const SESSION_MARKER = 'tru_session';

// Paths that require a session cookie. `/admin/login` is intentionally excluded
// so the admin sign-in page itself stays reachable while logged out.
const PROTECTED_PREFIXES = ['/student', '/user-dashboard', '/admin'];

function isProtected(pathname: string): boolean {
  if (pathname === '/admin/login') return false;
  return PROTECTED_PREFIXES.some(
    (prefix) => pathname === prefix || pathname.startsWith(`${prefix}/`),
  );
}

// Canonical blog routes: one list (/all-blogs) and one detail (/blog/[slug]).
// Legacy Laravel-era mirrors are 301'd so SEO and bookmarks converge on the
// canonical URL instead of splitting across four implementations.
function blogRedirect(request: NextRequest): NextResponse | null {
  const { pathname } = request.nextUrl;
  if (pathname === '/allblogs' || pathname.startsWith('/allblogs/')) {
    return NextResponse.redirect(
      new URL('/all-blogs' + pathname.slice('/allblogs'.length), request.url),
      301,
    );
  }
  if (pathname.startsWith('/footer/all-blogs')) {
    return NextResponse.redirect(
      new URL('/all-blogs' + pathname.slice('/footer/all-blogs'.length), request.url),
      301,
    );
  }
  if (pathname.startsWith('/innerblog')) {
    // /innerblog/blog/[id] and /innerblog/home/all-blogs both map to the
    // canonical list; there is no id->slug mapping to preserve.
    return NextResponse.redirect(new URL('/all-blogs', request.url), 301);
  }
  return null;
}

export function proxy(request: NextRequest) {
  const { pathname } = request.nextUrl;

  const blogRedirectResponse = blogRedirect(request);
  if (blogRedirectResponse) {
    return blogRedirectResponse;
  }

  if (!isProtected(pathname)) {
    return NextResponse.next();
  }

  const hasSession =
    Boolean(request.cookies.get(SESSION_MARKER)?.value) ||
    Boolean(request.cookies.get(SESSION_COOKIE)?.value);
  if (hasSession) {
    return NextResponse.next();
  }

  const loginUrl = request.nextUrl.clone();
  // Admins should land on the admin sign-in page, not the student login.
  loginUrl.pathname = pathname === '/admin' || pathname.startsWith('/admin/')
    ? '/admin/login'
    : '/login';
  loginUrl.search = '';
  return NextResponse.redirect(loginUrl);
}

export const config = {
  matcher: [
    '/student', '/student/:path*', '/user-dashboard/:path*', '/admin/:path*',
    '/allblogs/:path*', '/innerblog/:path*', '/footer/all-blogs/:path*',
  ],
};
