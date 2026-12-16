import { afterEach, describe, expect, it, vi } from 'vitest';

import {
  fetchHealth,
  fetchMetrics,
  MetricsRequestError,
  RequestTimeoutError,
  REQUEST_TIMEOUT_MS,
} from './metrics';

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('API request deadlines', () => {
  it('classifies timeout separately and aborts the underlying request', async () => {
    vi.useFakeTimers();
    let signal: AbortSignal | undefined;
    vi.stubGlobal(
      'fetch',
      vi.fn((_url, init) => {
        signal = init?.signal;
        return new Promise<Response>(() => {});
      }),
    );
    const request = fetchHealth(new AbortController().signal);
    const rejected = expect(request).rejects.toBeInstanceOf(RequestTimeoutError);
    await vi.advanceTimersByTimeAsync(REQUEST_TIMEOUT_MS);
    await rejected;
    expect(signal?.aborted).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('preserves intentional parent cancellation and clears its deadline', async () => {
    vi.useFakeTimers();
    const parent = new AbortController();
    let child: AbortSignal | undefined;
    vi.stubGlobal(
      'fetch',
      vi.fn((_url, init) => {
        child = init?.signal;
        return new Promise<Response>(() => {});
      }),
    );
    const request = fetchMetrics(parent.signal);
    parent.abort();
    await expect(request).rejects.toMatchObject({ name: 'AbortError' });
    expect(child?.aborted).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('classifies network failure as recoverable API failure', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('offline')));
    await expect(fetchHealth(new AbortController().signal)).rejects.toBeInstanceOf(
      MetricsRequestError,
    );
  });

  it('keeps the deadline active while the response body is being read', async () => {
    vi.useFakeTimers();
    let signal: AbortSignal | undefined;
    vi.stubGlobal(
      'fetch',
      vi.fn((_url, init) => {
        signal = init?.signal;
        return Promise.resolve({
          ok: true,
          status: 200,
          json: () => new Promise<unknown>(() => {}),
        } as Response);
      }),
    );

    const request = fetchHealth(new AbortController().signal);
    const rejected = expect(request).rejects.toBeInstanceOf(RequestTimeoutError);
    await vi.advanceTimersByTimeAsync(REQUEST_TIMEOUT_MS);
    await rejected;
    expect(signal?.aborted).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('cancels body parsing when the parent signal aborts and removes its timer', async () => {
    vi.useFakeTimers();
    const parent = new AbortController();
    let child: AbortSignal | undefined;
    vi.stubGlobal(
      'fetch',
      vi.fn((_url, init) => {
        child = init?.signal;
        return Promise.resolve({
          ok: true,
          status: 200,
          json: () => new Promise<unknown>(() => {}),
        } as Response);
      }),
    );

    const request = fetchHealth(parent.signal);
    await Promise.resolve();
    parent.abort();
    await expect(request).rejects.toMatchObject({ name: 'AbortError' });
    expect(child?.aborted).toBe(true);
    expect(vi.getTimerCount()).toBe(0);
  });

  it('clears its request deadline after success', async () => {
    vi.useFakeTimers();
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        status: 200,
        json: vi.fn().mockResolvedValue({ status: 'ok' }),
      }),
    );

    await expect(fetchHealth(new AbortController().signal)).resolves.toBe(true);
    expect(vi.getTimerCount()).toBe(0);
  });
});
