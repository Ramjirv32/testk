import path from "node:path";
import type { NextConfig } from "next";

const projectRoot = __dirname;

const nextConfig: NextConfig = {
  // Docker images run the traced standalone server (see Dockerfile).
  output: 'standalone',
  serverExternalPackages: ['mongodb', 'ioredis'],

  reactCompiler: true,
  poweredByHeader: false,
  productionBrowserSourceMaps: false,
  outputFileTracingRoot: path.join(projectRoot),
  turbopack: {
    root: projectRoot,
  },
  experimental: {
    optimizePackageImports: ['lucide-react', 'chart.js', 'react-chartjs-2', 'recharts', '@tanstack/react-table'],
  },
  images: {
    remotePatterns: [
      {
        protocol: 'https',
        hostname: 'www.toprankinguniversity.com',
        port: '',
        pathname: '/**',
      },
    ],
  },
  async headers() {
    const securityHeaders = [
      { key: 'Strict-Transport-Security', value: 'max-age=31536000; includeSubDomains' },
      { key: 'X-Content-Type-Options', value: 'nosniff' },
      { key: 'Referrer-Policy', value: 'strict-origin-when-cross-origin' },
      { key: 'X-Frame-Options', value: 'SAMEORIGIN' },
      { key: 'Permissions-Policy', value: 'camera=(), microphone=(self), geolocation=()' },
      {
        key: 'Content-Security-Policy-Report-Only',
        value: [
          "default-src 'self'",
          "img-src 'self' data: https:",
          "style-src 'self' 'unsafe-inline'",
          "script-src 'self' 'unsafe-inline' 'unsafe-eval'",
          "connect-src 'self' https: wss: http://localhost:7500 http://localhost:4300 ws://localhost:7500 ws://localhost:4300",
          "font-src 'self' data: https:",
          "frame-ancestors 'self'",
        ].join('; '),
      },
    ];
    const staticCache = [
      // Public assets are content-addressed by path; a week is safe and avoids
      // re-downloading the vendor bundle / images on every navigation.
      { key: 'Cache-Control', value: 'public, max-age=604800, stale-while-revalidate=86400' },
    ];
    // HTML must never be cached for a year: after a deploy, a stale document
    // references chunks that no longer exist and client navigation hangs.
    // "no-cache, must-revalidate" forces an ETag revalidation on every request
    // (cheap 304 when unchanged) while still allowing the browser back/forward
    // cache; "no-store" blocked bfcache and made back-navigation feel slow.
    // Hashed assets keep their long cache below.
    const noStoreHtml = [{ key: 'Cache-Control', value: 'no-cache, must-revalidate' }];
    return [
      { source: '/(.*)', headers: securityHeaders },
      {
        source: '/((?!_next|images|css|js|fonts|vendor|uploads|favicon.ico).*)',
        headers: noStoreHtml,
      },
      { source: '/vendor/:path*', headers: staticCache },
      { source: '/images/:path*', headers: staticCache },
      { source: '/css/:path*', headers: staticCache },
      { source: '/js/:path*', headers: staticCache },
      { source: '/fonts/:path*', headers: staticCache },
    ];
  },
  async redirects() {
    return [
      // Approved Colleges was merged into the Universities control page.
      { source: '/admin/approved', destination: '/admin/universities?status=approved', permanent: true },
      { source: '/allblogs', destination: '/all-blogs', permanent: true },
      { source: '/footer/all-blogs', destination: '/all-blogs', permanent: true },
      { source: '/innerblog/home/all-blogs', destination: '/all-blogs', permanent: true },
      {
        source: '/learning_hub',
        destination: 'https://learning.toprankinguniversity.com',
        permanent: false,
      },
      {
        source: '/footer/learning_hub',
        destination: 'https://learning.toprankinguniversity.com',
        permanent: false,
      },
    ];
  },
  async rewrites() {
    return [

      {
        source: '/academic_institution',
        destination: '/footer/academic_institution',
      },
      {
        source: '/contact',
        destination: '/footer/contact',
      },
      {
        source: '/career',
        destination: '/footer/career',
      },
      {
        source: '/terms_condition',
        destination: '/footer/terms_condition',
      },
      {
        source: '/privacy_policy',
        destination: '/footer/privacy_policy',
      },
      {
        source: '/school_solution',
        destination: '/footer/school_solution',
      },

      {
        source: '/blogs/category/new-technology',
        destination: '/all-blogs',
      },
      {
        source: '/blogs/category/education',
        destination: '/all-blogs',
      },
      {
        source: '/blogs/category/industry-connect',
        destination: '/all-blogs',
      },
      {
        source: '/blogs/category/no-message',
        destination: '/all-blogs',
      },
    ];
  },

};

export default nextConfig;
