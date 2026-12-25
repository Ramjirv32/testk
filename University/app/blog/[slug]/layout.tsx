import type { Metadata } from 'next';
import { API_URL } from '@/lib/config';

const SITE_URL = process.env.NEXT_PUBLIC_SITE_URL || 'https://toprankinguniversity.com';

async function getBlog(slug: string) {
    try {
        const res = await fetch(`${API_URL}/api/blogs/${encodeURIComponent(slug)}`, { next: { revalidate: 600 } });
        if (!res.ok) return null;
        const body = await res.json().catch(() => null);
        return body?.blog ?? null;
    } catch {
        return null;
    }
}

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }): Promise<Metadata> {
    const { slug } = await params;
    const blog = await getBlog(slug);
    if (!blog) {
        return { title: 'Article not found', robots: { index: false, follow: false } };
    }
    const title = blog.meta_title || blog.title;
    const description = blog.meta_description || blog.description || 'Insights from Top Ranking University.';
    const image = blog.image || '/images/tru-icon.png';
    return {
        title,
        description,
        keywords: blog.meta_keywords ? String(blog.meta_keywords).split(',').map((s: string) => s.trim()) : undefined,
        alternates: { canonical: blog.canonical_url || `/blog/${slug}` },
        openGraph: {
            type: 'article',
            title,
            description,
            url: `${SITE_URL}/blog/${slug}`,
            images: [{ url: image }],
            publishedTime: blog.date || blog.created_at || undefined,
            authors: blog.author ? [blog.author] : undefined,
        },
        twitter: { card: 'summary_large_image', title, description, images: [image] },
    };
}

export default async function BlogLayout({
    children,
    params,
}: {
    children: React.ReactNode;
    params: Promise<{ slug: string }>;
}) {
    const { slug } = await params;
    const blog = await getBlog(slug);
    const jsonLd = blog
        ? {
              '@context': 'https://schema.org',
              '@type': 'Article',
              headline: blog.meta_title || blog.title,
              description: blog.meta_description || blog.description,
              image: blog.image ? [blog.image.startsWith('http') ? blog.image : `${SITE_URL}${blog.image}`] : undefined,
              datePublished: blog.date || blog.created_at,
              dateModified: blog.updated_at || blog.date || blog.created_at,
              author: { '@type': blog.author ? 'Person' : 'Organization', name: blog.author || 'Top Ranking University' },
              publisher: { '@type': 'Organization', name: 'Top Ranking University', url: SITE_URL },
              mainEntityOfPage: { '@type': 'WebPage', '@id': `${SITE_URL}/blog/${slug}` },
          }
        : null;

    return (
        <>
            <link rel="stylesheet" href="/css/blog/blog-page.css" precedence="default" />
            <link rel="stylesheet" href="/css/blog/blog-detail.css" precedence="default" />
            {jsonLd && (
                <script
                    type="application/ld+json"
                    // JSON.stringify escapes quotes; content comes from our own CMS.
                    dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd) }}
                />
            )}
            {children}
        </>
    );
}
