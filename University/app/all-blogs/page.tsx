import AllBlogsClient, {
  type BlogCard,
  type BlogCategory,
} from '@/components/Footer/all-blogs/AllBlogsClient';
import { API_URL } from '@/lib/config';

export const metadata = {
  title: 'Blogs | Top Ranking University',
  description: 'Browse blog categories, insights, and stories from TRU.',
};

const BLOG_REVALIDATE_SECONDS = 300;

async function getJson(url: string): Promise<any> {
  try {
    const res = await fetch(url, {
      next: { revalidate: BLOG_REVALIDATE_SECONDS },
    } as RequestInit & { next: { revalidate: number } });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

/**
 * Server-renders the blog list + categories from cached CMS endpoints so the
 * page has real HTML content immediately instead of fetching after hydration.
 */
export default async function AllBlogsPage() {
  const [blogsData, categoriesData] = await Promise.all([
    getJson(`${API_URL}/api/blogs`),
    getJson(`${API_URL}/api/blog-categories`),
  ]);

  const initialBlogs: BlogCard[] | undefined = blogsData
    ? (Array.isArray(blogsData?.blogs) ? blogsData.blogs : []).map(
        (b: Record<string, unknown>, idx: number): BlogCard => ({
          id: String(b.id || b.slug || `blog-${idx}`),
          title: String(b.title ?? ''),
          slug: String(b.slug ?? ''),
          category_id: Number(b.category_id || 0),
          image: String(b.image || '/images/blog-1.jpg'),
          date: String(b.date || ''),
          description: String(b.description || ''),
        }),
      )
    : undefined;

  const initialCategories: BlogCategory[] | undefined = categoriesData
    ? (Array.isArray(categoriesData?.categories) ? categoriesData.categories : [])
        .filter((c: Record<string, unknown>) => c.status !== 'inactive')
        .map((c: Record<string, unknown>, idx: number): BlogCategory => ({
          id: Number(c.id) || -(idx + 1),
          name: String(c.name ?? ''),
          image: String(c.image || '/images/blog-1.jpg'),
          href: `/innerblog/home/blog-category/${c.id}`,
        }))
    : undefined;

  return <AllBlogsClient initialBlogs={initialBlogs} initialCategories={initialCategories} />;
}
