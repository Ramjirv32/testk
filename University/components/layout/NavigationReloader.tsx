'use client';

import { useEffect } from 'react';
import { usePathname } from 'next/navigation';

/**
 * Refreshes legacy scroll animations after client-side navigation.
 *
 * Previously this component forced a full `window.location.reload()` whenever
 * the user navigated back to `/`, which turned every return-home click into a
 * multi-hundred-millisecond reload. Refreshing AOS in place keeps the SPA
 * navigation instant while still animating [data-aos] elements on the home page.
 */
export default function NavigationReloader() {
  const pathname = usePathname();

  useEffect(() => {
    const timer = window.setTimeout(() => {
      const w = window as typeof window & { AOS?: { refreshHard?: () => void } };
      try {
        w.AOS?.refreshHard?.();
      } catch {
        /* AOS not loaded yet or already torn down */
      }
    }, 60);
    return () => window.clearTimeout(timer);
  }, [pathname]);

  return null;
}
