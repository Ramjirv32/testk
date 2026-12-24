'use client';

import { useCallback, useEffect, useState } from 'react';

// Client-side cooldown for "send link" buttons. The deadline is kept in
// localStorage so a page refresh cannot be used to skip the wait.
export function useCooldown(storageKey: string) {
  const [remaining, setRemaining] = useState(0);

  useEffect(() => {
    const tick = () => {
      const until = Number(window.localStorage.getItem(storageKey) || 0);
      setRemaining(Math.max(0, Math.ceil((until - Date.now()) / 1000)));
    };
    tick();
    const interval = window.setInterval(tick, 1000);
    return () => window.clearInterval(interval);
  }, [storageKey]);

  const start = useCallback((seconds: number) => {
    window.localStorage.setItem(storageKey, String(Date.now() + seconds * 1000));
    setRemaining(seconds);
  }, [storageKey]);

  return { remaining, active: remaining > 0, start };
}

export function formatCooldown(seconds: number) {
  const minutes = Math.floor(seconds / 60);
  const secs = seconds % 60;
  return `${minutes}m ${secs}s`;
}
