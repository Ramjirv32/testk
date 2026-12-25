import FetchUniversities, {
  type DraftFilterOptions,
} from '@/components/home/dontsettle/FetchUniversities';
import { API_URL } from '@/lib/config';

export const metadata = {
  title: 'TRU Overseas | Top Ranking University',
  description: 'Filter and explore global universities with TRU Overseas tools.',
};

const FILTER_KEYS = ['disciplines', 'countries', 'formats', 'degrees', 'universityType', 'specialPrograms', 'attendances'] as const;

function asString(value: string | string[] | undefined): string {
  if (Array.isArray(value)) return value[0] ?? '';
  return value ?? '';
}

type PageProps = {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
};

async function getJson(url: string, revalidate: number): Promise<any> {
  try {
    const res = await fetch(url, {
      next: { revalidate },
    } as RequestInit & { next: { revalidate: number } });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

/**
 * Server-renders the first page of universities plus the filter option lists so
 * the directory has real content and dropdowns in the initial HTML. Client-side
 * filter/pagination changes still hit the API as before.
 */
export default async function FilterUniversityPage({ searchParams }: PageProps) {
  const sp = await searchParams;
  const filters: Record<string, any> = {};
  for (const key of FILTER_KEYS) {
    const raw = asString(sp[key]);
    if (raw) filters[key] = raw.split(',').filter(Boolean);
  }
  const program = asString(sp.program);
  if (program) filters.program = program;
  const page = Math.max(1, Number(asString(sp.page)) || 1);

  const [initialData, countries, disciplines, locations, attendances] = await Promise.all([
    (async () => {
      try {
        const res = await fetch(`${API_URL}/api/dontsettle/data?page=${page}`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(filters),
        });
        if (!res.ok) return null;
        return await res.json();
      } catch {
        return null;
      }
    })(),
    getJson(`${API_URL}/api/dontsettle/countries`, 3600),
    getJson(`${API_URL}/api/dontsettle/disciplines`, 3600),
    getJson(`${API_URL}/api/dontsettle/locations`, 3600),
    getJson(`${API_URL}/api/attendances`, 3600),
  ]);

  const initialOptions: DraftFilterOptions = {
    countries: Array.isArray(countries) ? countries : [],
    disciplines: Array.isArray(disciplines) ? disciplines : [],
    locations: Array.isArray(locations) ? locations : [],
    attendances: Array.isArray(attendances?.attendances) ? attendances.attendances : [],
  };

  return (
    <FetchUniversities
      initialData={initialData}
      initialFilters={filters}
      initialPage={page}
      initialOptions={initialOptions}
    />
  );
}
