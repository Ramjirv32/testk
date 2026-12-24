import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { renderHook } from '@testing-library/react';
import { useTestRegistrationWebSocket } from './useTestRegistrationWebSocket';

// Regression: the hook used to connect to /ws/user/{id}, a route the backend
// never registered — every approval socket 404'd and approval never arrived live.
class FakeSocket {
  static instances: FakeSocket[] = [];
  url: string;
  readyState = 0;
  onopen: (() => void) | null = null;
  onmessage: (() => void) | null = null;
  onclose: ((e: { code: number }) => void) | null = null;
  onerror: (() => void) | null = null;
  constructor(url: string) {
    this.url = url;
    FakeSocket.instances.push(this);
  }
  close() {
    this.readyState = 3;
    this.onclose?.({ code: 1000 });
  }
}

describe('useTestRegistrationWebSocket', () => {
  beforeEach(() => {
    FakeSocket.instances = [];
    vi.stubGlobal('WebSocket', FakeSocket as unknown as typeof WebSocket);
    vi.stubGlobal('WebSocket.OPEN', 1);
    vi.stubGlobal('WebSocket.CONNECTING', 0);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('connects to /ws?user_id= (the route the backend actually serves)', () => {
    renderHook(() => useTestRegistrationWebSocket({ userId: 'student-42', testType: 'mbti' }));

    expect(FakeSocket.instances.length).toBeGreaterThan(0);
    const url = FakeSocket.instances[0].url;
    expect(url).toContain('/ws?user_id=student-42');
    expect(url).not.toContain('/ws/user/');
  });

  it('does not open a second socket while one is still connecting', () => {
    const { rerender } = renderHook(() => useTestRegistrationWebSocket({ userId: 'student-42', testType: 'mbti' }));
    rerender();
    rerender();
    expect(FakeSocket.instances.length).toBe(1);
  });
});