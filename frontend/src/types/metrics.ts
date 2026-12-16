export type Measurement<T> = {
  available: boolean;
  value?: T;
  reason?: string;
};

export type CollectionError = {
  collector: string;
  operation: string;
  recoverable: boolean;
  message: string;
};

export type CpuMetrics = {
  timestamp: string;
  total_usage_percent: Measurement<number>;
  per_core_usage_percent: Measurement<number[]>;
  logical_cores: Measurement<number>;
  physical_cores: Measurement<number>;
  processor_model: Measurement<string>;
  reported_frequency_mhz: Measurement<number>;
};

export type MemoryMetrics = {
  timestamp: string;
  total_bytes: number;
  used_bytes: number;
  available_bytes: number;
  free_bytes: Measurement<number>;
  usage_percent: Measurement<number>;
};

export type DiskCapacity = {
  total_bytes: number;
  used_bytes: number;
  free_bytes: number;
  usage_percent: Measurement<number>;
};

export type DiskPartition = {
  name: string;
  mount_point: string;
  filesystem: string;
  capacity: Measurement<DiskCapacity>;
};

export type DiskMetrics = {
  timestamp: string;
  partitions: DiskPartition[];
  warnings?: CollectionError[];
};

export type NetworkInterfaceMetrics = {
  id: string;
  name: string;
  index: Measurement<number>;
  status: Measurement<string>;
  bytes_received: number;
  bytes_sent: number;
  packets_received: number;
  packets_sent: number;
  download_bytes_per_second: Measurement<number>;
  upload_bytes_per_second: Measurement<number>;
};

export type NetworkMetrics = {
  timestamp: string;
  interfaces: NetworkInterfaceMetrics[];
  warnings?: CollectionError[];
};

export type SystemMetrics = {
  timestamp: string;
  warnings?: CollectionError[];
  operating_system: Measurement<string>;
  os_version: Measurement<string>;
  architecture: Measurement<string>;
  kernel_version: Measurement<string>;
  uptime_seconds: Measurement<number>;
  logical_cores: Measurement<number>;
};

export type MetricsSnapshot = {
  timestamp: string;
  cpu?: CpuMetrics;
  memory?: MemoryMetrics;
  disk?: DiskMetrics;
  network?: NetworkMetrics;
  system?: SystemMetrics;
  errors?: CollectionError[];
};

type JsonObject = Record<string, unknown>;

const PERCENTAGE_ROUNDING_TOLERANCE = 0.1;

function isObject(value: unknown): value is JsonObject {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isTimestamp(value: unknown): value is string {
  return typeof value === 'string' && !Number.isNaN(Date.parse(value));
}

function isNonNegativeNumber(value: unknown): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0;
}

function isPercentage(value: unknown): value is number {
  return isNonNegativeNumber(value) && value <= 100;
}

function isMeasurement<T>(
  value: unknown,
  isValue: (value: unknown) => value is T,
): value is Measurement<T> {
  if (
    !isObject(value) ||
    typeof value.available !== 'boolean' ||
    (value.reason !== undefined && !isString(value.reason))
  ) {
    return false;
  }
  if (value.available) {
    return isValue(value.value);
  }
  return value.value === undefined || isValue(value.value);
}

function isString(value: unknown): value is string {
  return typeof value === 'string';
}

function isCollectionError(value: unknown): value is CollectionError {
  return (
    isObject(value) &&
    isString(value.collector) &&
    isString(value.operation) &&
    typeof value.recoverable === 'boolean' &&
    isString(value.message)
  );
}

function isErrors(value: unknown): value is CollectionError[] {
  return Array.isArray(value) && value.every(isCollectionError);
}

function isOptionalErrors(value: unknown): boolean {
  return value === undefined || isErrors(value);
}

function isCpu(value: unknown): value is CpuMetrics {
  return (
    isObject(value) &&
    isTimestamp(value.timestamp) &&
    isMeasurement(value.total_usage_percent, isPercentage) &&
    isMeasurement(
      value.per_core_usage_percent,
      (cores): cores is number[] => Array.isArray(cores) && cores.every(isPercentage),
    ) &&
    isMeasurement(value.logical_cores, isNonNegativeNumber) &&
    isMeasurement(value.physical_cores, isNonNegativeNumber) &&
    isMeasurement(value.processor_model, isString) &&
    isMeasurement(value.reported_frequency_mhz, isNonNegativeNumber)
  );
}

function isMemory(value: unknown): value is MemoryMetrics {
  if (
    !isObject(value) ||
    !isTimestamp(value.timestamp) ||
    !isNonNegativeNumber(value.total_bytes) ||
    value.total_bytes === 0 ||
    !isNonNegativeNumber(value.used_bytes) ||
    !isNonNegativeNumber(value.available_bytes) ||
    !isMeasurement(value.free_bytes, isNonNegativeNumber) ||
    !isMeasurement(value.usage_percent, isPercentage)
  ) {
    return false;
  }
  if (
    value.used_bytes > value.total_bytes ||
    value.available_bytes > value.total_bytes - value.used_bytes ||
    (value.free_bytes.available &&
      (value.free_bytes.value === undefined ||
        value.free_bytes.value > value.total_bytes ||
        value.free_bytes.value > value.available_bytes))
  ) {
    return false;
  }
  if (value.usage_percent.available && value.usage_percent.value !== undefined) {
    const expectedPercent = (value.used_bytes / value.total_bytes) * 100;
    // The API percentage is unrounded; allow 0.1 percentage points for display rounding.
    if (
      Math.abs(value.usage_percent.value - expectedPercent) >
      PERCENTAGE_ROUNDING_TOLERANCE + 1e-9
    ) {
      return false;
    }
  }
  return true;
}

function isDiskCapacity(value: unknown): value is DiskCapacity {
  if (
    !isObject(value) ||
    !isNonNegativeNumber(value.total_bytes) ||
    !isNonNegativeNumber(value.used_bytes) ||
    !isNonNegativeNumber(value.free_bytes) ||
    !isMeasurement(value.usage_percent, isPercentage)
  ) {
    return false;
  }
  if (
    value.total_bytes === 0 ||
    value.used_bytes > value.total_bytes ||
    value.free_bytes > value.total_bytes - value.used_bytes
  ) {
    return false;
  }
  if (value.usage_percent.available && value.usage_percent.value !== undefined) {
    const expectedPercent = (value.used_bytes / value.total_bytes) * 100;
    // API values are unrounded; allow the same display-rounding tolerance as memory.
    if (
      Math.abs(value.usage_percent.value - expectedPercent) >
      PERCENTAGE_ROUNDING_TOLERANCE + 1e-9
    ) {
      return false;
    }
  }
  return true;
}

function isDiskPartition(value: unknown): value is DiskPartition {
  return (
    isObject(value) &&
    isString(value.name) &&
    isString(value.mount_point) &&
    isString(value.filesystem) &&
    isMeasurement(value.capacity, isDiskCapacity)
  );
}

function isDisk(value: unknown): value is DiskMetrics {
  return (
    isObject(value) &&
    isTimestamp(value.timestamp) &&
    Array.isArray(value.partitions) &&
    value.partitions.every(isDiskPartition) &&
    isOptionalErrors(value.warnings)
  );
}

function isNetworkInterface(value: unknown): value is NetworkInterfaceMetrics {
  return (
    isObject(value) &&
    isString(value.id) &&
    isString(value.name) &&
    isMeasurement(value.index, isNonNegativeNumber) &&
    isMeasurement(value.status, isString) &&
    isNonNegativeNumber(value.bytes_received) &&
    isNonNegativeNumber(value.bytes_sent) &&
    isNonNegativeNumber(value.packets_received) &&
    isNonNegativeNumber(value.packets_sent) &&
    isMeasurement(value.download_bytes_per_second, isNonNegativeNumber) &&
    isMeasurement(value.upload_bytes_per_second, isNonNegativeNumber)
  );
}

function isNetwork(value: unknown): value is NetworkMetrics {
  return (
    isObject(value) &&
    isTimestamp(value.timestamp) &&
    Array.isArray(value.interfaces) &&
    value.interfaces.every(isNetworkInterface) &&
    isOptionalErrors(value.warnings)
  );
}

function isSystem(value: unknown): value is SystemMetrics {
  return (
    isObject(value) &&
    isTimestamp(value.timestamp) &&
    isMeasurement(value.operating_system, isString) &&
    isMeasurement(value.os_version, isString) &&
    isMeasurement(value.architecture, isString) &&
    isMeasurement(value.kernel_version, isString) &&
    isMeasurement(value.uptime_seconds, isNonNegativeNumber) &&
    isMeasurement(value.logical_cores, isNonNegativeNumber) &&
    isOptionalErrors(value.warnings)
  );
}

function isOptionalObject<T>(value: unknown, validate: (value: unknown) => value is T): boolean {
  return value === undefined || validate(value);
}

export function parseMetricsSnapshot(value: unknown): MetricsSnapshot {
  if (
    !isObject(value) ||
    !isTimestamp(value.timestamp) ||
    !isOptionalObject(value.cpu, isCpu) ||
    !isOptionalObject(value.memory, isMemory) ||
    !isOptionalObject(value.disk, isDisk) ||
    !isOptionalObject(value.network, isNetwork) ||
    !isOptionalObject(value.system, isSystem) ||
    !isOptionalErrors(value.errors)
  ) {
    throw new Error('The metrics endpoint returned an invalid snapshot.');
  }
  return value as MetricsSnapshot;
}
