import { useEffect, useState } from 'react';

import { fetchMetrics, METRICS_REFRESH_INTERVAL_MS, MetricsRequestError } from './services/metrics';
import type { Measurement, MetricsSnapshot } from './types/metrics';

type BackendStatus = 'checking' | 'online' | 'offline';

const statusLabels: Record<BackendStatus, string> = {
  checking: 'Checking API',
  online: 'API connected',
  offline: 'API unavailable',
};

function formatBytes(value: number): string {
  if (value === 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
  const unitIndex = Math.min(Math.floor(Math.log(value) / Math.log(1024)), units.length - 1);
  return `${(value / 1024 ** unitIndex).toFixed(unitIndex === 0 ? 0 : 1)} ${units[unitIndex]}`;
}

function valueText<T>(
  measurement: Measurement<T> | undefined,
  format: (value: T) => string,
  loading: boolean,
): string {
  if (!measurement) return loading ? 'Loading' : 'Unavailable';
  if (!measurement.available || measurement.value === undefined) return 'Unavailable';
  return format(measurement.value);
}

function networkRateText(measurement: Measurement<number>): string {
  if (measurement.available && measurement.value !== undefined) {
    return `${formatBytes(measurement.value)}/s`;
  }
  if (measurement.reason?.includes('baseline')) return 'Establishing baseline';
  return 'Unavailable';
}

function MetricCard({
  title,
  value,
  detail,
  percent,
}: {
  title: string;
  value: string;
  detail: string;
  percent?: number;
}) {
  return (
    <article className="metric-card">
      <div className="metric-card-heading">
        <h2>{title}</h2>
      </div>
      <p className="metric-value">{value}</p>
      <p className="metric-detail">{detail}</p>
      {percent !== undefined && (
        <div
          className="metric-meter"
          role="progressbar"
          aria-label={`${title} utilization`}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={percent}
        >
          <span style={{ width: `${Math.max(0, Math.min(100, percent))}%` }} />
        </div>
      )}
    </article>
  );
}

function App() {
  const [backendStatus, setBackendStatus] = useState<BackendStatus>('checking');
  const [healthAttempt, setHealthAttempt] = useState(0);
  const [metricsAttempt, setMetricsAttempt] = useState(0);
  const [snapshot, setSnapshot] = useState<MetricsSnapshot | null>(null);
  const [metricsError, setMetricsError] = useState<string | null>(null);
  const [snapshotStale, setSnapshotStale] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    fetch('/api/v1/health', { signal: controller.signal })
      .then((response) => {
        if (!response.ok) throw new Error('Health request failed');
        return response.json() as Promise<{ status: string }>;
      })
      .then((health) => {
        if (!controller.signal.aborted) {
          setBackendStatus(health.status === 'ok' ? 'online' : 'offline');
        }
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted || (error instanceof Error && error.name === 'AbortError'))
          return;
        setBackendStatus('offline');
      });

    return () => controller.abort();
  }, [healthAttempt]);

  useEffect(() => {
    const controller = new AbortController();
    let timeout: number | undefined;

    const refresh = async () => {
      try {
        const nextSnapshot = await fetchMetrics(controller.signal);
        if (controller.signal.aborted) return;
        setSnapshot(nextSnapshot);
        setMetricsError(null);
        setSnapshotStale(false);
        setBackendStatus('online');
      } catch (error: unknown) {
        if (controller.signal.aborted || (error instanceof Error && error.name === 'AbortError'))
          return;
        setBackendStatus(
          error instanceof MetricsRequestError && error.status !== undefined ? 'online' : 'offline',
        );
        setMetricsError(error instanceof Error ? error.message : 'Metrics are unavailable.');
      } finally {
        if (!controller.signal.aborted) {
          timeout = window.setTimeout(() => void refresh(), METRICS_REFRESH_INTERVAL_MS);
        }
      }
    };

    void refresh();
    return () => {
      controller.abort();
      if (timeout !== undefined) window.clearTimeout(timeout);
    };
  }, [metricsAttempt]);

  useEffect(() => {
    if (!snapshot) return;

    const staleAfter =
      Date.parse(snapshot.timestamp) + METRICS_REFRESH_INTERVAL_MS * 3 - Date.now();
    const timeout = window.setTimeout(() => setSnapshotStale(true), Math.max(0, staleAfter));
    return () => window.clearTimeout(timeout);
  }, [snapshot]);

  const collectionIssues = [
    ...(snapshot?.errors?.map((error) => error.collector) ?? []),
    ...(snapshot?.disk?.warnings?.map((warning) => warning.collector) ?? []),
    ...(snapshot?.network?.warnings?.map((warning) => warning.collector) ?? []),
    ...(snapshot?.system?.warnings?.map((warning) => warning.collector) ?? []),
  ];
  const failedCollectors = new Set(collectionIssues);
  const missingCollectors = snapshot
    ? (['cpu', 'memory', 'disk', 'network', 'system'] as const).filter((key) => !snapshot[key])
    : [];
  const partialSnapshot = !!snapshot && (failedCollectors.size > 0 || missingCollectors.length > 0);
  const staleSnapshot = !!snapshot && snapshotStale;
  const snapshotIndicator = metricsError
    ? 'status-offline'
    : snapshot && !partialSnapshot && !staleSnapshot
      ? 'status-online'
      : '';
  const metricsState = !snapshot
    ? metricsError
      ? 'Metrics unavailable'
      : 'Waiting for first snapshot'
    : metricsError
      ? 'Showing last snapshot'
      : staleSnapshot
        ? 'Stale snapshot'
        : partialSnapshot
          ? 'Partial snapshot'
          : 'Live metrics';

  const cpuPercent = snapshot?.cpu?.total_usage_percent;
  const memoryPercent = snapshot?.memory?.usage_percent;
  const cpuPercentValue = cpuPercent?.available ? cpuPercent.value : undefined;
  const memoryPercentValue = memoryPercent?.available ? memoryPercent.value : undefined;

  const retryHealth = () => {
    setBackendStatus('checking');
    setHealthAttempt((current) => current + 1);
  };
  const retryMetrics = () => {
    setMetricsError(null);
    setMetricsAttempt((current) => current + 1);
  };

  return (
    <div className="app-shell">
      <header className="topbar">
        <a className="brand" href="/" aria-label="DevPulse home">
          <span className="brand-mark" aria-hidden="true">
            D
          </span>
          <span>DevPulse</span>
        </a>
        <span className="topbar-label">LOCAL SYSTEM MONITOR</span>
      </header>

      <main className="content">
        <section className="hero" aria-labelledby="page-title">
          <div className="eyebrow">
            <span className="eyebrow-dot" />
            SYSTEM OVERVIEW
          </div>
          <div className="hero-heading-row">
            <div>
              <h1 id="page-title">System pulse</h1>
              <p className="hero-copy">Live readings collected locally from this machine.</p>
            </div>
            <div className="snapshot-status" aria-live="polite">
              <span className={`status-indicator ${snapshotIndicator}`} aria-hidden="true" />
              <span>{metricsState}</span>
              <small>
                {snapshot
                  ? `Updated ${new Date(snapshot.timestamp).toLocaleTimeString()}`
                  : 'No snapshot yet'}
              </small>
            </div>
          </div>
          <div className="connection-row">
            <span className={`status-indicator status-${backendStatus}`} aria-hidden="true" />
            <span className="connection-label" aria-live="polite">
              {statusLabels[backendStatus]}
            </span>
            {backendStatus === 'offline' && (
              <button className="retry-button" type="button" onClick={retryHealth}>
                Retry API
              </button>
            )}
            {metricsError && (
              <button className="retry-button" type="button" onClick={retryMetrics}>
                Retry readings
              </button>
            )}
          </div>
        </section>

        {metricsError && (
          <div className="notice notice-error" role="alert">
            <span>{metricsError}</span>
            {snapshot && <span>The values below are from the last successful snapshot.</span>}
          </div>
        )}
        {snapshot && (partialSnapshot || staleSnapshot) ? (
          <div className="notice notice-warning" role="status">
            <strong>
              {staleSnapshot
                ? 'The most recent metrics snapshot is stale.'
                : 'Some measurements are partial or unavailable.'}
            </strong>
            <span>{[...new Set([...collectionIssues, ...missingCollectors])].join(', ')}</span>
          </div>
        ) : null}

        <section className="metric-grid" aria-label="Live system metrics">
          <MetricCard
            title="CPU"
            value={valueText(cpuPercent, (value) => `${value.toFixed(1)}%`, !snapshot)}
            detail={snapshot?.cpu?.processor_model.value ?? 'Total processor utilization'}
            percent={cpuPercentValue}
          />
          <MetricCard
            title="Memory"
            value={valueText(memoryPercent, (value) => `${value.toFixed(1)}%`, !snapshot)}
            detail={
              snapshot?.memory
                ? `${formatBytes(snapshot.memory.used_bytes)} used of ${formatBytes(snapshot.memory.total_bytes)}`
                : snapshot
                  ? 'Memory collector unavailable'
                  : 'Waiting for first snapshot'
            }
            percent={memoryPercentValue}
          />
          <MetricCard
            title="Disk volumes"
            value={
              snapshot?.disk
                ? `${snapshot.disk.partitions.length} detected`
                : snapshot
                  ? 'Unavailable'
                  : 'Loading'
            }
            detail={
              snapshot?.disk?.partitions.length
                ? snapshot.disk.partitions
                    .map((partition) => partition.mount_point || partition.name)
                    .join(' · ')
                : 'Capacity is shown per volume below'
            }
          />
          <MetricCard
            title="Network"
            value={
              snapshot?.network
                ? `${snapshot.network.interfaces.length} ${snapshot.network.interfaces.length === 1 ? 'interface' : 'interfaces'}`
                : snapshot
                  ? 'Unavailable'
                  : 'Loading'
            }
            detail="Upload and download rates by interface"
          />
        </section>

        <section className="detail-grid" aria-label="Metric details">
          <article className="detail-card">
            <div className="section-heading">
              <h2>Disk capacity</h2>
              <span>PER VOLUME</span>
            </div>
            {!snapshot?.disk ? (
              <p className="empty-state">
                {snapshot ? 'Disk collector unavailable.' : 'Loading disk readings…'}
              </p>
            ) : snapshot.disk.partitions.length === 0 ? (
              <p className="empty-state">No disk volumes reported.</p>
            ) : (
              <div className="reading-list">
                {snapshot.disk.partitions.map((partition, index) => {
                  const capacity = partition.capacity.available
                    ? partition.capacity.value
                    : undefined;
                  const label = partition.mount_point || partition.name || 'Volume';
                  return (
                    <div
                      className="reading-row"
                      key={`${partition.name}-${partition.mount_point}-${index}`}
                    >
                      <div className="reading-row-heading">
                        <strong>{label}</strong>
                        <span>
                          {valueText(
                            capacity?.usage_percent,
                            (value) => `${value.toFixed(1)}% used`,
                            false,
                          )}
                        </span>
                      </div>
                      <p>
                        {capacity
                          ? `${formatBytes(capacity.used_bytes)} used · ${formatBytes(capacity.free_bytes)} free of ${formatBytes(capacity.total_bytes)}`
                          : 'Capacity unavailable'}
                      </p>
                    </div>
                  );
                })}
              </div>
            )}
          </article>

          <article className="detail-card">
            <div className="section-heading">
              <h2>Network interfaces</h2>
              <span>BY INTERFACE</span>
            </div>
            {!snapshot?.network ? (
              <p className="empty-state">
                {snapshot ? 'Network collector unavailable.' : 'Loading network readings…'}
              </p>
            ) : snapshot.network.interfaces.length === 0 ? (
              <p className="empty-state">No network interfaces reported.</p>
            ) : (
              <div className="reading-list">
                {snapshot.network.interfaces.map((networkInterface) => (
                  <div className="reading-row" key={networkInterface.id}>
                    <div className="reading-row-heading">
                      <strong>{networkInterface.name || networkInterface.id}</strong>
                      <span>{valueText(networkInterface.status, (value) => value, false)}</span>
                    </div>
                    <p>
                      ↓ {networkRateText(networkInterface.download_bytes_per_second)}
                      {' · '}↑ {networkRateText(networkInterface.upload_bytes_per_second)}
                    </p>
                  </div>
                ))}
              </div>
            )}
          </article>

          <article className="detail-card system-card">
            <div className="section-heading">
              <h2>System information</h2>
              <span>LOCAL</span>
            </div>
            {!snapshot?.system ? (
              <p className="empty-state">
                {snapshot ? 'System collector unavailable.' : 'Loading system information…'}
              </p>
            ) : (
              <dl className="system-list">
                <div>
                  <dt>Operating system</dt>
                  <dd>{valueText(snapshot.system.operating_system, (value) => value, false)}</dd>
                </div>
                <div>
                  <dt>Version</dt>
                  <dd>{valueText(snapshot.system.os_version, (value) => value, false)}</dd>
                </div>
                <div>
                  <dt>Architecture</dt>
                  <dd>{valueText(snapshot.system.architecture, (value) => value, false)}</dd>
                </div>
                <div>
                  <dt>Uptime</dt>
                  <dd>
                    {valueText(
                      snapshot.system.uptime_seconds,
                      (value) => `${Math.floor(value / 3600)}h ${Math.floor((value % 3600) / 60)}m`,
                      false,
                    )}
                  </dd>
                </div>
                <div>
                  <dt>Logical CPUs</dt>
                  <dd>{valueText(snapshot.system.logical_cores, (value) => `${value}`, false)}</dd>
                </div>
              </dl>
            )}
          </article>
        </section>

        <footer className="page-footer">
          <span>Collected on this device. Hostname is not sent to the dashboard API.</span>
          <span>Refresh interval: {METRICS_REFRESH_INTERVAL_MS / 1000}s</span>
        </footer>
      </main>
    </div>
  );
}

export default App;
