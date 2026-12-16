import { parseMetricsSnapshot, type MetricsSnapshot } from '../types/metrics';

export const METRICS_REFRESH_INTERVAL_MS = 1000;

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
  let response: Response;
  try {
    response = await fetch('/api/v1/metrics', {
      headers: { Accept: 'application/json' },
      signal,
    });
  } catch (error) {
    if (signal.aborted) {
      throw error;
    }
    throw new MetricsRequestError('Could not connect to the metrics API.');
  }

  if (!response.ok) {
    throw new MetricsRequestError(`Metrics API returned HTTP ${response.status}.`, response.status);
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
}
