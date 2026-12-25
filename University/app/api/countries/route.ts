import { NextResponse } from 'next/server';
import { API_URL, SERPER_API_URL } from '@/lib/config';

const DEFAULT_COUNTRIES = [
  { id: '1', name: 'India' },
  { id: '2', name: 'United States' },
  { id: '3', name: 'United Kingdom' },
  { id: '4', name: 'Germany' },
  { id: '5', name: 'Netherlands' },
  { id: '6', name: 'Canada' },
  { id: '7', name: 'Australia' },
  { id: '8', name: 'France' },
  { id: '9', name: 'Japan' },
  { id: '10', name: 'Singapore' },
];

export async function GET() {
  const urls = [
    `${API_URL}/api/countries`,
    `${SERPER_API_URL}/api/countries`,
  ];

  for (const url of urls) {
    try {
      const controller = new AbortController();
      const timeoutId = setTimeout(() => controller.abort(), 2000);
      const res = await fetch(url, {
        signal: controller.signal,
        headers: { Accept: 'application/json' },
        next: { revalidate: 3600 },
      } as RequestInit & { next: { revalidate: number } });
      clearTimeout(timeoutId);

      if (res.ok) {
        const data = await res.json();
        if (Array.isArray(data) && data.length > 0) {
          return NextResponse.json(data);
        }
      }
    } catch {
      // Continue to next URL or fallback
    }
  }

  return NextResponse.json(DEFAULT_COUNTRIES);
}
