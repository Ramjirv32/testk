import Link from 'next/link';

export default function NotFound() {
    return (
        <div className="min-h-screen flex flex-col items-center justify-center px-6 text-center" style={{ backgroundColor: '#faf4ec' }}>
            <h1 style={{ fontSize: '56px', fontWeight: 800, color: '#9a3197', marginBottom: '8px' }}>404</h1>
            <h2 style={{ fontSize: '22px', fontWeight: 700, color: '#1f2937', marginBottom: '8px' }}>Page not found</h2>
            <p style={{ color: '#6b7280', marginBottom: '24px', maxWidth: '420px' }}>
                The page you are looking for does not exist or may have moved.
            </p>
            <Link href="/" style={{ display: 'inline-block', padding: '12px 32px', backgroundColor: '#9a3197', color: 'white', borderRadius: '8px', textDecoration: 'none', fontWeight: 600 }}>
                Back to Home
            </Link>
        </div>
    );
}
