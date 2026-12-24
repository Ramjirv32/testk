import type { Metadata } from 'next';

const SITE_URL = process.env.NEXT_PUBLIC_SITE_URL || 'https://toprankinguniversity.com';

function pretty(name: string) {
    try {
        return decodeURIComponent(name).replace(/[-_]+/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
    } catch {
        return name;
    }
}

export async function generateMetadata({ params }: { params: Promise<{ name: string }> }): Promise<Metadata> {
    const { name } = await params;
    const college = pretty(name);
    const title = `${college} — Rankings, Courses, Fees & Admissions`;
    const description = `Explore ${college}: rankings, courses, tuition fees, scholarships, placements, campus life, admissions and student reviews. Compare it with other universities on Top Ranking University.`;
    return {
        title,
        description,
        alternates: { canonical: `/college-details/${encodeURIComponent(name)}` },
        openGraph: {
            type: 'website',
            title,
            description,
            url: `${SITE_URL}/college-details/${encodeURIComponent(name)}`,
            images: [{ url: '/images/tru-icon.png' }],
        },
        twitter: { card: 'summary_large_image', title, description },
    };
}

export default async function CollegeLayout({
    children,
    params,
}: {
    children: React.ReactNode;
    params: Promise<{ name: string }>;
}) {
    const { name } = await params;
    const college = pretty(name);
    const jsonLd = {
        '@context': 'https://schema.org',
        '@type': 'CollegeOrUniversity',
        name: college,
        url: `${SITE_URL}/college-details/${encodeURIComponent(name)}`,
        description: `${college} — rankings, courses, fees, scholarships and admissions.`,
        mainEntityOfPage: { '@type': 'WebPage', '@id': `${SITE_URL}/college-details/${encodeURIComponent(name)}` },
    };
    return (
        <>
            <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd) }} />
            {children}
            <a
                href={`/enquiry?university=${encodeURIComponent(college)}`}
                style={{
                    position: 'fixed', right: 20, bottom: 20, zIndex: 1400,
                    background: '#070642', color: '#fff', textDecoration: 'none',
                    padding: '12px 18px', borderRadius: 999, fontWeight: 700,
                    boxShadow: '0 10px 28px rgba(7,6,66,.35)', fontSize: 14,
                }}
            >
                Enquire about this university
            </a>
        </>
    );
}
