import Link from 'next/link';

export default function AdminNotFound() {
    return (
        <div className="min-h-screen flex flex-col items-center justify-center px-6 text-center" style={{ backgroundColor: '#f8f9fa' }}>
            <h1 style={{ fontSize: '48px', fontWeight: 800, color: '#070642', marginBottom: '8px' }}>404</h1>
            <h2 style={{ fontSize: '20px', fontWeight: 700, color: '#1f2937', marginBottom: '8px' }}>Admin page not found</h2>
            <p style={{ color: '#6b7280', marginBottom: '24px', maxWidth: '420px' }}>
                This admin route does not exist. Check the URL or return to the dashboard.
            </p>
            <Link href="/admin" style={{ display: 'inline-block', padding: '10px 24px', backgroundColor: '#070642', color: 'white', borderRadius: '8px', textDecoration: 'none', fontWeight: 600 }}>
                Back to Admin Dashboard
            </Link>
        </div>
    );
}
