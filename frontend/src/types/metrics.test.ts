import { describe, expect, it } from 'vitest';

import { parseMetricsSnapshot } from './metrics';

const timestamp = '2026-12-11T12:00:00Z';

function memorySnapshot(usagePercent: number, overrides: Record<string, unknown> = {}): unknown {
  return {
    timestamp,
    memory: {
      timestamp,
      total_bytes: 1000,
      used_bytes: 500,
      available_bytes: 500,
      free_bytes: { available: true, value: 300 },
      usage_percent: { available: true, value: usagePercent },
      ...overrides,
    },
  };
}

function diskSnapshot(usagePercent: number, usedBytes = 430, freeBytes = 570): unknown {
  return {
    timestamp,
    disk: {
      timestamp,
      partitions: [
        {
          name: 'C:',
          mount_point: 'C:\\',
          filesystem: 'NTFS',
          capacity: {
            available: true,
            value: {
              total_bytes: 1000,
              used_bytes: usedBytes,
              free_bytes: freeBytes,
              usage_percent: { available: true, value: usagePercent },
            },
          },
        },
      ],
    },
  };
}

describe('metrics snapshot validation', () => {
  it('accepts consistent memory utilization within the shared rounding tolerance', () => {
    expect(() => parseMetricsSnapshot(memorySnapshot(50.1))).not.toThrow();
  });

  it('rejects memory utilization inconsistent with used and total bytes', () => {
    expect(() => parseMetricsSnapshot(memorySnapshot(45))).toThrow('invalid snapshot');
  });

  it('rejects memory byte counts outside their valid ranges', () => {
    expect(() => parseMetricsSnapshot(memorySnapshot(50, { used_bytes: 1001 }))).toThrow(
      'invalid snapshot',
    );
    expect(() => parseMetricsSnapshot(memorySnapshot(50, { available_bytes: 1001 }))).toThrow(
      'invalid snapshot',
    );
    expect(() => parseMetricsSnapshot(memorySnapshot(50, { available_bytes: 501 }))).toThrow(
      'invalid snapshot',
    );
    expect(() => parseMetricsSnapshot(memorySnapshot(0, { total_bytes: 0 }))).toThrow(
      'invalid snapshot',
    );
    expect(() =>
      parseMetricsSnapshot(memorySnapshot(50, { free_bytes: { available: true, value: 501 } })),
    ).toThrow('invalid snapshot');
  });

  it('accepts consistent disk capacity and a percentage within rounding tolerance', () => {
    expect(() => parseMetricsSnapshot(diskSnapshot(43.1))).not.toThrow();
  });

  it('rejects disk capacity whose used and free bytes exceed total', () => {
    expect(() => parseMetricsSnapshot(diskSnapshot(80, 80, 80))).toThrow('invalid snapshot');
  });

  it('rejects disk utilization percentage inconsistent with capacity', () => {
    expect(() => parseMetricsSnapshot(diskSnapshot(50))).toThrow('invalid snapshot');
  });

  it('rejects zero total capacity when a capacity reading is available', () => {
    const snapshot = diskSnapshot(0, 0, 0) as {
      disk: { partitions: Array<{ capacity: { value: { total_bytes: number } } }> };
    };
    snapshot.disk.partitions[0].capacity.value.total_bytes = 0;
    expect(() => parseMetricsSnapshot(snapshot)).toThrow('invalid snapshot');
  });
});
