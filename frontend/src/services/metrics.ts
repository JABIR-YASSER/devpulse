import { parseMetricsSnapshot, type MetricsSnapshot } from '../types/metrics';

export const METRICS_REFRESH_INTERVAL_MS = 1000;
export const REQUEST_TIMEOUT_MS = 5000;

export class RequestTimeoutError extends Error {
  constructor() {
    super('The API request timed out.');
    this.name = 'RequestTimeoutError';
  }
}

export class MetricsRequestError extends Error {
  constructor(
    message: string,
    readonly status?: number,
  ) {
    super(message);
    this.name = 'MetricsRequestError';
  }
}

export async function fetchMetrics(signal: AbortSignal): Promise<MetricsSnapshot> {
  return withDeadline(signal, async (childSignal) => {
    const response = await request('/api/v1/metrics', childSignal);
    if (!response.ok) {
      throw new MetricsRequestError(
        `Metrics API returned HTTP ${response.status}.`,
        response.status,
      );
    }
    let payload: unknown;
    try {
      payload = await response.json();
    } catch {
      throw new MetricsRequestError('Metrics API returned invalid JSON.', response.status);
    }
    try {
      return parseMetricsSnapshot(payload);
    } catch {
      throw new MetricsRequestError('Metrics API returned an invalid snapshot.', response.status);
    }
  });
}

export async function fetchHealth(signal: AbortSignal): Promise<boolean> {
  return withDeadline(signal, async (childSignal) => {
    const response = await request('/api/v1/health', childSignal);
    if (!response.ok)
      throw new MetricsRequestError(
        `Health API returned HTTP ${response.status}.`,
        response.status,
      );
    try {
      const body: unknown = await response.json();
      return typeof body === 'object' && body !== null && 'status' in body && body.status === 'ok';
    } catch {
      throw new MetricsRequestError('Health API returned invalid JSON.', response.status);
    }
  });
}

async function request(path: string, signal: AbortSignal): Promise<Response> {
  return fetch(path, { headers: { Accept: 'application/json' }, signal });
}

async function withDeadline<T>(
  parentSignal: AbortSignal,
  operation: (signal: AbortSignal) => Promise<T>,
): Promise<T> {
  if (parentSignal.aborted) {
    throw new DOMException('The request was cancelled.', 'AbortError');
  }
  const controller = new AbortController();
  let expired = false;
  let timer: number | undefined;
  let abortListener: (() => void) | undefined;
  const cancelled = new Promise<never>((_, reject) => {
    abortListener = () => {
      controller.abort();
      reject(new DOMException('The request was cancelled.', 'AbortError'));
    };
    if (parentSignal.aborted) abortListener();
    else parentSignal.addEventListener('abort', abortListener, { once: true });
  });
  const timedOut = new Promise<never>((_, reject) => {
    timer = window.setTimeout(() => {
      expired = true;
      controller.abort();
      reject(new RequestTimeoutError());
    }, REQUEST_TIMEOUT_MS);
  });
  try {
    const work = operation(controller.signal).catch((error: unknown) => {
      if (parentSignal.aborted) throw new DOMException('The request was cancelled.', 'AbortError');
      if (expired) throw new RequestTimeoutError();
      if (error instanceof MetricsRequestError) throw error;
      throw new MetricsRequestError('Could not connect to the API.');
    });
    return await Promise.race([work, cancelled, timedOut]);
  } catch (error) {
    if (expired) throw new RequestTimeoutError();
    throw error;
  } finally {
    if (timer !== undefined) window.clearTimeout(timer);
    if (abortListener) parentSignal.removeEventListener('abort', abortListener);
    // This also stops a fetch that is still in progress if JSON parsing failed.
    if (!controller.signal.aborted) controller.abort();
  }
}
