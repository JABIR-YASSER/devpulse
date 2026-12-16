import { act, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import App from './App';
import type { Measurement, MetricsSnapshot } from './types/metrics';

const fetchMock = vi.fn<typeof fetch>();

function available<T>(value: T): Measurement<T> {
  return { available: true, value };
}

function unavailable<T>(reason: string): Measurement<T> {
  return { available: false, reason };
}

function sampleSnapshot(): MetricsSnapshot {
  const timestamp = new Date().toISOString();
  return {
    timestamp,
    cpu: {
      timestamp,
      total_usage_percent: available(34.5),
      per_core_usage_percent: available([30, 39]),
      logical_cores: available(8),
      physical_cores: available(4),
      processor_model: available('Example CPU'),
      reported_frequency_mhz: available(3200),
    },
    memory: {
      timestamp,
      total_bytes: 16 * 1024 ** 3,
      used_bytes: 8 * 1024 ** 3,
      available_bytes: 8 * 1024 ** 3,
      free_bytes: available(4 * 1024 ** 3),
      usage_percent: available(50),
    },
    disk: {
      timestamp,
      partitions: [
        {
          name: 'C:',
          mount_point: 'C:',
          filesystem: 'NTFS',
          capacity: available({
            total_bytes: 500 * 1024 ** 3,
            used_bytes: 200 * 1024 ** 3,
            free_bytes: 300 * 1024 ** 3,
            usage_percent: available(40),
          }),
        },
      ],
    },
    network: {
      timestamp,
      interfaces: [
        {
          id: 'index:4',
          name: 'Ethernet',
          index: available(4),
          status: available('up'),
          bytes_received: 5000,
          bytes_sent: 1000,
          packets_received: 50,
          packets_sent: 10,
          download_bytes_per_second: available(120 * 1024),
          upload_bytes_per_second: available(2 * 1024),
        },
      ],
    },
    system: {
      timestamp,
      operating_system: available('windows'),
      os_version: available('Windows 11'),
      architecture: available('amd64'),
      kernel_version: available('10.0'),
      uptime_seconds: available(7200),
      logical_cores: available(8),
    },
  };
}

function jsonResponse(payload: unknown, status = 200): Response {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: vi.fn().mockResolvedValue(payload),
  } as unknown as Response;
}

function requestPath(input: RequestInfo | URL): string {
  if (typeof input === 'string') return input;
  if (input instanceof URL) return input.pathname;
  return new URL(input.url).pathname;
}

function metricsRequestCount(): number {
  return fetchMock.mock.calls.filter(([input]) => requestPath(input) === '/api/v1/metrics').length;
}

function useDefaultResponses(): void {
  fetchMock.mockImplementation((input) => {
    if (requestPath(input) === '/api/v1/health')
      return Promise.resolve(jsonResponse({ status: 'ok' }));
    if (requestPath(input) === '/api/v1/metrics')
      return Promise.resolve(jsonResponse(sampleSnapshot()));
    return Promise.reject(new Error(`Unexpected request to ${requestPath(input)}`));
  });
}

describe('live metrics dashboard', () => {
  beforeEach(() => {
    fetchMock.mockReset();
    useDefaultResponses();
    vi.stubGlobal('fetch', fetchMock);
  });

  it('shows loading states before the first metrics snapshot', () => {
    fetchMock.mockImplementation((input) => {
      if (requestPath(input) === '/api/v1/health')
        return Promise.resolve(jsonResponse({ status: 'ok' }));
      return new Promise<Response>(() => {});
    });

    render(<App />);

    expect(screen.getAllByText('Waiting for first snapshot').length).toBeGreaterThan(0);
    expect(screen.getAllByText('Loading').length).toBeGreaterThan(0);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/v1/metrics',
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
  });

  it('renders live CPU, memory, disk, network and system readings', async () => {
    render(<App />);

    expect(await screen.findByText('Live metrics')).toBeInTheDocument();
    expect(screen.getByText('API connected')).toBeInTheDocument();
    expect(screen.getByText('34.5%')).toBeInTheDocument();
    expect(screen.getByText('50.0%')).toBeInTheDocument();
    expect(screen.getByText('1 detected')).toBeInTheDocument();
    expect(screen.getByText('1 interface')).toBeInTheDocument();
    expect(screen.getByText(/120\.0 KB\/s/)).toBeInTheDocument();
    expect(screen.getByText('Windows 11')).toBeInTheDocument();
    expect(screen.queryByText('READY')).not.toBeInTheDocument();
  });

  it('shows unavailable measurements and the network baseline state without substituting zero', async () => {
    const snapshot = sampleSnapshot();
    snapshot.cpu!.total_usage_percent = unavailable('collector failed');
    snapshot.network!.interfaces[0].download_bytes_per_second = unavailable(
      'initializing interface baseline',
    );
    fetchMock.mockImplementation((input) =>
      Promise.resolve(
        jsonResponse(requestPath(input) === '/api/v1/health' ? { status: 'ok' } : snapshot),
      ),
    );

    render(<App />);

    expect(await screen.findByText('Live metrics')).toBeInTheDocument();
    expect(screen.getByText('Unavailable')).toBeInTheDocument();
    expect(screen.getByText(/Establishing baseline/)).toBeInTheDocument();
    expect(screen.queryByText('0.0%')).not.toBeInTheDocument();
  });

  it('labels an old snapshot as stale instead of live', async () => {
    const snapshot = sampleSnapshot();
    snapshot.timestamp = new Date(Date.now() - 10_000).toISOString();
    fetchMock.mockImplementation((input) =>
      Promise.resolve(
        jsonResponse(requestPath(input) === '/api/v1/health' ? { status: 'ok' } : snapshot),
      ),
    );

    render(<App />);

    expect(await screen.findByText('Stale snapshot')).toBeInTheDocument();
    expect(screen.getByText(/metrics snapshot is stale/)).toBeInTheDocument();
  });

  it('shows disk, network, and system warnings and labels the snapshot partial', async () => {
    const snapshot = sampleSnapshot();
    snapshot.disk!.warnings = [
      {
        collector: 'disk',
        operation: 'collect',
        recoverable: true,
        message: 'Volume unavailable.',
      },
    ];
    snapshot.network!.warnings = [
      {
        collector: 'network',
        operation: 'collect',
        recoverable: true,
        message: 'Interface metadata unavailable.',
      },
    ];
    snapshot.system!.warnings = [
      {
        collector: 'system',
        operation: 'collect',
        recoverable: true,
        message: 'Host info unavailable.',
      },
    ];
    fetchMock.mockImplementation((input) =>
      Promise.resolve(
        jsonResponse(requestPath(input) === '/api/v1/health' ? { status: 'ok' } : snapshot),
      ),
    );

    render(<App />);

    expect(await screen.findByText('Partial snapshot')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('disk, network, system');
    expect(screen.queryByText('Live metrics')).not.toBeInTheDocument();
  });

  it('shows an API error state for unsuccessful or malformed metrics responses', async () => {
    fetchMock.mockImplementation((input) => {
      if (requestPath(input) === '/api/v1/health')
        return Promise.resolve(jsonResponse({ status: 'ok' }));
      return Promise.resolve(jsonResponse({ status: 'error' }, 503));
    });

    const { unmount } = render(<App />);
    expect(await screen.findByRole('alert')).toHaveTextContent('HTTP 503');
    expect(screen.getByText('API connected')).toBeInTheDocument();
    unmount();

    fetchMock.mockImplementation((input) => {
      if (requestPath(input) === '/api/v1/health')
        return Promise.resolve(jsonResponse({ status: 'ok' }));
      return Promise.resolve({
        ok: true,
        status: 200,
        json: vi.fn().mockRejectedValue(new SyntaxError('Invalid JSON')),
      } as unknown as Response);
    });

    render(<App />);
    expect(await screen.findByRole('alert')).toHaveTextContent('invalid JSON');
  });

  it('keeps API health separate from an unavailable metrics request', async () => {
    fetchMock.mockImplementation((input) => {
      if (requestPath(input) === '/api/v1/health')
        return Promise.resolve(jsonResponse({ status: 'ok' }));
      return Promise.reject(new TypeError('Failed to fetch'));
    });

    render(<App />);

    expect(await screen.findByText('API connected')).toBeInTheDocument();
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not connect');
  });

  it('does not start another poll while a metrics request is still pending', async () => {
    vi.useFakeTimers();
    let resolveFirst!: (response: Response) => void;
    const firstRequest = new Promise<Response>((resolve) => {
      resolveFirst = resolve;
    });
    fetchMock.mockImplementation((input) => {
      if (requestPath(input) === '/api/v1/health')
        return Promise.resolve(jsonResponse({ status: 'ok' }));
      if (metricsRequestCount() === 1) return firstRequest;
      return Promise.resolve(jsonResponse(sampleSnapshot()));
    });

    render(<App />);
    expect(metricsRequestCount()).toBe(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(metricsRequestCount()).toBe(1);

    await act(async () => {
      resolveFirst(jsonResponse(sampleSnapshot()));
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(screen.getByText('34.5%')).toBeInTheDocument();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(metricsRequestCount()).toBe(2);
  });

  it('aborts metrics requests when the component unmounts', () => {
    let metricsSignal: AbortSignal | undefined;
    fetchMock.mockImplementation((input, init) => {
      if (requestPath(input) === '/api/v1/health')
        return Promise.resolve(jsonResponse({ status: 'ok' }));
      metricsSignal = init?.signal ?? undefined;
      return new Promise<Response>(() => {});
    });

    const { unmount } = render(<App />);
    expect(metricsSignal?.aborted).toBe(false);
    unmount();
    expect(metricsSignal?.aborted).toBe(true);
  });

  it('recovers polling after a timed out metrics request', async () => {
    vi.useFakeTimers();
    let resolveFirst!: (response: Response) => void;
    fetchMock.mockImplementation((input) => {
      if (requestPath(input) === '/api/v1/health')
        return Promise.resolve(jsonResponse({ status: 'ok' }));
      if (metricsRequestCount() === 1) {
        return new Promise<Response>((resolve) => {
          resolveFirst = resolve;
        });
      }
      return Promise.resolve(jsonResponse(sampleSnapshot()));
    });
    render(<App />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5000);
    });
    expect(screen.getByRole('alert')).toHaveTextContent('timed out');
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(screen.getByText('Live metrics')).toBeInTheDocument();
    expect(metricsRequestCount()).toBe(2);

    const obsoleteSnapshot = sampleSnapshot();
    obsoleteSnapshot.cpu!.total_usage_percent = available(99.9);
    await act(async () => {
      resolveFirst(jsonResponse(obsoleteSnapshot));
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(screen.getByText('34.5%')).toBeInTheDocument();
    expect(screen.queryByText('99.9%')).not.toBeInTheDocument();
  });

  it('recovers polling after a transient metrics error without overlapping requests', async () => {
    vi.useFakeTimers();
    fetchMock.mockImplementation((input) => {
      if (requestPath(input) === '/api/v1/health')
        return Promise.resolve(jsonResponse({ status: 'ok' }));
      return metricsRequestCount() === 1
        ? Promise.resolve(jsonResponse({ status: 'error' }, 503))
        : Promise.resolve(jsonResponse(sampleSnapshot()));
    });

    render(<App />);
    await act(async () => {
      await Promise.resolve();
      await Promise.resolve();
    });
    expect(screen.getByRole('alert')).toHaveTextContent('HTTP 503');
    expect(metricsRequestCount()).toBe(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1000);
    });
    expect(screen.getByText('Live metrics')).toBeInTheDocument();
    expect(metricsRequestCount()).toBe(2);
  });
});
