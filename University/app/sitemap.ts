import type { MetadataRoute } from 'next';
import { API_URL } from '@/lib/config';

const BASE = process.env.NEXT_PUBLIC_SITE_URL || 'https://toprankinguniversity.com';

const staticRoutes: Array<{ path: string; priority: number; changeFrequency: 'daily' | 'weekly' | 'monthly' | 'yearly' }> = [
    { path: '/', priority: 1, changeFrequency: 'daily' },
    { path: '/all-university', priority: 0.9, changeFrequency: 'daily' },
    { path: '/ranking', priority: 0.9, changeFrequency: 'weekly' },
    { path: '/find_your_fit', priority: 0.9, changeFrequency: 'weekly' },
    { path: '/filter_university', priority: 0.8, changeFrequency: 'weekly' },
    { path: '/compare', priority: 0.8, changeFrequency: 'weekly' },
    { path: '/all-blogs', priority: 0.8, changeFrequency: 'daily' },
    { path: '/about', priority: 0.6, changeFrequency: 'monthly' },
    { path: '/vision_mission', priority: 0.5, changeFrequency: 'yearly' },
    { path: '/study_abroad', priority: 0.8, changeFrequency: 'weekly' },
    { path: '/scholarships', priority: 0.7, changeFrequency: 'weekly' },
    { path: '/enquiry', priority: 0.6, changeFrequency: 'monthly' },
    { path: '/psychometric', priority: 0.7, changeFrequency: 'monthly' },
    { path: '/career-interest-survey', priority: 0.7, changeFrequency: 'monthly' },
    { path: '/verify-certificate', priority: 0.4, changeFrequency: 'yearly' },
    { path: '/privacy_policy', priority: 0.3, changeFrequency: 'yearly' },
    { path: '/terms_condition', priority: 0.3, changeFrequency: 'yearly' },
];

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
    const now = new Date();
    const entries: MetadataRoute.Sitemap = staticRoutes.map((r) => ({
        url: `${BASE}${r.path}`,
        lastModified: now,
        changeFrequency: r.changeFrequency,
        priority: r.priority,
    }));

    try {
        const res = await fetch(`${API_URL}/api/blogs`, { next: { revalidate: 3600 } });
        if (res.ok) {
            const body = await res.json().catch(() => null);
            const blogs: Array<{ slug?: string; updated_at?: string }> = Array.isArray(body?.blogs) ? body.blogs : [];
            for (const blog of blogs) {
                if (!blog.slug) continue;
                entries.push({
                    url: `${BASE}/blog/${encodeURIComponent(blog.slug)}`,
                    lastModified: blog.updated_at ? new Date(blog.updated_at) : now,
                    changeFrequency: 'monthly',
                    priority: 0.6,
                });
            }
        }
    } catch {
        // A sitemap without the blog list is still useful; never fail the build.
    }

    // College detail pages are the core directory. The list endpoint is paged
    // (500/page) so the sitemap never requests the full unpaged payload.
    // Pages after the first are fetched in parallel batches; a failure is
    // reported loudly instead of silently publishing a sitemap with no
    // college URLs.
    let collegeEntries = 0;
    try {
        const limit = 500;
        const maxPages = 40;
        const fetchPage = async (page: number) => {
            const res = await fetch(`${API_URL}/api/all-colleges?page=${page}&limit=${limit}`, {
                next: { revalidate: 86400 },
            });
            if (!res.ok) return null;
            return res.json().catch(() => null);
        };

        const firstBody = await fetchPage(1);
        if (!firstBody) {
            console.error('[sitemap] college directory page 1 was unavailable; college URLs were omitted.');
        } else {
            const total = typeof firstBody?.total === 'number' ? firstBody.total : 0;
            const totalPages = Math.min(maxPages, Math.max(1, Math.ceil(total / limit)));
            const bodies: Array<{ colleges?: unknown[]; total?: number } | null> = [firstBody];

            const rest = Array.from({ length: Math.max(0, totalPages - 1) }, (_, i) => i + 2);
            const batchSize = 8;
            for (let i = 0; i < rest.length; i += batchSize) {
                const batch = rest.slice(i, i + batchSize);
                const results = await Promise.all(batch.map((page) => fetchPage(page)));
                bodies.push(...results);
            }

            for (const body of bodies) {
                if (!body) continue;
                const colleges = (Array.isArray(body.colleges) ? body.colleges : []) as Array<{ college_name?: string }>;
                for (const college of colleges) {
                    if (!college.college_name) continue;
                    entries.push({
                        url: `${BASE}/college-details/${encodeURIComponent(college.college_name)}`,
                        lastModified: now,
                        changeFrequency: 'weekly',
                        priority: 0.7,
                    });
                    collegeEntries += 1;
                }
            }

            if (collegeEntries === 0) {
                console.error('[sitemap] the college directory returned zero rows; the sitemap has no college URLs this build.');
            }
        }
    } catch (error) {
        console.error('[sitemap] college directory unavailable:', error);
    }

    return entries;
}
