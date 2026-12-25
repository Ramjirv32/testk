import QSRankingDirectory, {
  type DirectoryInitialQuery,
  type RankingResponse,
} from './QSRankingDirectory';
import { API_URL } from '@/lib/config';

export const metadata = {
  title: 'All Colleges & QS Rankings',
  description: 'Browse our detailed college profiles and QS World University Rankings with official ranks, scores and locations.',
};

const PAGE_SIZE = 25;
const DIRECTORY_REVALIDATE_SECONDS = 300;

function asString(value: string | string[] | undefined): string {
  if (Array.isArray(value)) return value[0] ?? '';
  return value ?? '';
}

type PageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

/**
 * Server-renders the first page of the QS/all-colleges directory from the
 * cached Go endpoint so the HTML already contains university cards. Subsequent
 * filter/search/page interactions stay client-side through the same Next API
 * proxy (which is cached with revalidate=300).
 */
export default async function AllUniversityPage({ searchParams }: PageProps) {
  const sp = await searchParams;
  const dataset: 'qs' | 'all' = asString(sp.dataset) === 'all' ? 'all' : 'qs';
  const page = Math.max(1, Number(asString(sp.page)) || 1);

  const query: DirectoryInitialQuery = {
    dataset,
    page,
    search: asString(sp.q),
    country: asString(sp.country),
    year: dataset === 'qs' ? asString(sp.year) : '',
    rankBand: dataset === 'qs' ? asString(sp.rank) : '',
    scoreMin: dataset === 'qs' ? asString(sp.score) : '',
    discipline: asString(sp.discipline),
    format: dataset === 'all' ? asString(sp.format) : '',
    degree: dataset === 'all' ? asString(sp.degree) : '',
    special_program: dataset === 'all' ? asString(sp.special_program) : '',
  };

  const params = new URLSearchParams({ page: String(page), limit: String(PAGE_SIZE) });
  if (query.search) params.set('search', query.search);
  if (query.country) params.set('country', query.country);
  if (dataset === 'qs') {
    if (query.year) params.set('year', query.year);
    if (query.rankBand) {
      const [rankMin, rankMax] = query.rankBand.split('-');
      params.set('rank_min', rankMin);
      if (rankMax) params.set('rank_max', rankMax);
    }
    if (query.scoreMin) params.set('score_min', query.scoreMin);
    if (query.discipline) params.set('discipline', query.discipline);
  } else {
    if (query.discipline) params.set('discipline', query.discipline);
    if (query.format) params.set('format', query.format);
    if (query.degree) params.set('degree', query.degree);
    if (query.special_program) params.set('special_program', query.special_program);
  }

  let initialData: RankingResponse | null = null;
  try {
    const endpoint = dataset === 'qs' ? '/api/qs-rankings' : '/api/all-universities';
    const res = await fetch(`${API_URL}${endpoint}?${params.toString()}`, {
      next: { revalidate: DIRECTORY_REVALIDATE_SECONDS },
    } as RequestInit & { next: { revalidate: number } });
    if (res.ok) {
      initialData = (await res.json()) as RankingResponse;
    }
  } catch {
    initialData = null;
  }

  return <QSRankingDirectory initialData={initialData} initialQuery={query} />;
}
