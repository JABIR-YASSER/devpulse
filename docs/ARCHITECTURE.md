# DevPulse Architecture

## Goals and scope

DevPulse is local-first and initially targets Windows 10 and Windows 11. Hardware collection is separated from application logic, storage, transport, and presentation so future platform providers can be added without changing the domain model.

Milestone 3 connects the existing monitoring engine to a local read-only metrics endpoint and a live overview dashboard. It does not add WebSockets, SQLite history, alerts, process management, or GPU telemetry.

## Dependency direction

The metrics package contains platform-independent data types and normalization conventions. It does not import gopsutil, HTTP, or operating-system packages.

The collector package contains independent typed collectors and narrow provider interfaces. Production providers use gopsutil/v4 except for disk collection on Windows, which uses read-only kernel32 volume APIs. Tests inject deterministic provider implementations.

The monitoring package coordinates typed collectors and returns a metrics snapshot. Its `SnapshotStore` publishes the latest completed snapshot behind a read/write mutex. The store has no HTTP, WebSocket, database, or frontend dependency.

The API package is a transport adapter for health and current metrics. `GET /api/v1/metrics` reads the latest snapshot through a narrow source interface; it never calls collectors itself. Before the first completed snapshot it returns HTTP 503. Later snapshots return HTTP 200 and can include partial results with per-collector errors. The endpoint redacts hostname and kernel version data.

## Metric models and serialization

All timestamps are UTC. Memory and disk capacity are represented in bytes; network throughput is bytes per second; CPU and memory utilization percentages are in the range 0 through 100.

Measurement[T] contains a pointer to the value, an Available flag, and an optional reason. A valid zero is encoded as an available zero; unsupported or missing data has no value and is marked unavailable. This avoids using zero as a missing-value sentinel.

CPU frequency is labeled as reported provider information. It is not a claim of live frequency telemetry. Memory total, used, available, and free values follow gopsutil's operating-system definitions. Available memory estimates what can be used without swapping and includes free memory. On Windows, gopsutil reports `Free` as the same value as `Available`; DevPulse preserves that provider result rather than implying those fields are distinct measurements on that platform.

Disk partition capacity and device I/O counters are separate. I/O counters are cumulative counters, not throughput. Windows does not report physical-device I/O counters in this milestone; non-Windows gopsutil counters use milliseconds for I/O times.

Network interface IDs use an OS interface index where available and fall back to the interface name. MAC addresses and interface addresses are not collected. Byte and packet counters are per interface. The first observation has unavailable speeds; later speeds use counter deltas divided by the measured elapsed time. Counter decreases, down interfaces, disappearance, reconnection, and invalid elapsed times establish a new baseline rather than producing negative or artificial rates. Baseline state is bounded to currently observed interfaces.

## Collectors

The CPU collector uses gopsutil's interval-based CPU percent API and requests per-core samples. Total usage is the mean of the per-core percentages. The sampling interval is configurable and must be positive. Percentages are validated before returning a sample.

The memory collector uses physical memory values and calculates usage percentage from used and total bytes. Zero total memory and inconsistent values are errors rather than fabricated percentages.

The disk collector enumerates volumes, queries each capacity independently, and preserves accessible volumes when another is unavailable. Non-Windows builds use the gopsutil disk provider for partition capacity and physical-device I/O counters. Windows builds do not import gopsutil/disk: they enumerate volume GUID paths with `FindFirstVolumeW`/`FindNextVolumeW`, then use `GetVolumePathNamesForVolumeNameW` to discover drive-letter and directory mount paths. The volume GUID is the deduplication identity, so one volume with several mount paths appears once; a drive-letter path is preferred for display and capacity queries, then a directory mount path. Capacity uses `GetDiskSpaceInformationW` actual total and actual available allocation units, converted to bytes with checked arithmetic; caller/quota-limited fields are not used. Used bytes are calculated as actual total minus actual available only when both values and the conversion are valid. The provider does not fall back to `GetDiskFreeSpaceExW`, whose total-bytes value may reflect a user quota. `GetDiskSpaceInformationW` requires Windows 10 build 17763 (version 1809) or later; on earlier Windows 10 builds, unsupported filesystems, inaccessible volumes, or unavailable native APIs, capacity is marked unavailable. Volumes without a mount path use the GUID root for the query and do not expose the GUID in the metrics response. A failed query, including for a remote or unsupported volume, yields unavailable capacity rather than an estimate. Filesystem metadata failures remain warnings while capacity is collected where possible. Windows physical-device I/O counters are explicitly unavailable. The implementation uses read-only filesystem APIs without registry writes or elevation. `IOCTL_DISK_GET_LENGTH_INFO` is not used because direct volume-device access is restricted and may require administrator privileges. Removable volumes without media and inaccessible volumes can report capacity unavailable. Network shares are not local disk partitions and are outside FR-04; Windows volume APIs do not guarantee enumeration of remote SMB shares.

The network collector joins gopsutil counters with interface metadata. Stable indexes are preferred; names are the fallback. Counters are never converted to rates without a previous observation.

The system collector gathers basic host information and marks individual missing values unavailable. The metrics API redacts hostname and kernel version values. Provider diagnostic text is replaced with safe collector-level categories before the snapshot is serialized; internal logs may retain provider errors for local troubleshooting.

## Collection orchestration

The monitoring service defaults to a one-second interval, configurable at startup with `DEVPULSE_COLLECTION_INTERVAL` using Go duration syntax such as `750ms` or `2s`. `CollectOnce` runs a fixed set of five collectors concurrently and waits for all results. This bounds concurrency and allows unrelated collectors to return data when one fails. Failed collectors are omitted from the snapshot and represented in its Errors list. Recoverable per-volume or metadata problems remain as metric warnings.

`Run` collects immediately, publishes each completed snapshot, then waits for the next interval. Collection cycles do not overlap. The server forwards each snapshot into `SnapshotStore`; HTTP readers receive a consistent copy under its read lock. Cancellation is triggered when shutdown begins and is passed to all collectors. The server waits for the collection loop and snapshot forwarder to stop, with a bounded timeout. Structured warnings use Go's standard log/slog package.

## Cancellation and platform limitations

CPU utilization uses a real sampling interval. gopsutil's PercentWithContext obtains CPU counters before and after the interval and uses a context-aware wait, so cancellation during the sampling wait returns promptly. Some gopsutil counter and metadata functions and the Windows native volume APIs are synchronous operating-system calls that cannot be interrupted mid-call; collectors check context before and after those calls, so cancellation may wait for the current call to return.

Network rates are unavailable until a valid baseline exists. Disk I/O counters, CPU metadata, and other platform-specific readings may be unavailable depending on Windows edition, hardware, permissions, or provider support. The application does not request elevation; unsupported data is marked unavailable.

Windows is the implementation and validation target for this milestone. Other operating systems use gopsutil's platform providers but have not been validated here. GPU telemetry is not implemented.

Windows disk collection intentionally avoids the gopsutil disk package because its initializer attempts a registry write. The Windows build uses only the read-only volume APIs described above; consequently, physical-device I/O counters are unavailable on Windows in this implementation. Context cancellation is checked before and after native calls, but cannot interrupt a synchronous Windows API call already in progress.

## Server lifecycle

The server binds to 127.0.0.1:8080 by default. `DEVPULSE_ADDR` and `DEVPULSE_COLLECTION_INTERVAL` are development overrides. Monitoring starts with the server and stops when shutdown begins. The production serving path is testable with an injected listener. On os.Interrupt it cancels collection, calls `http.Server.Shutdown` with a five-second timeout, waits for active requests, and force-closes only if graceful shutdown times out.

## Repository mapping

| Directory                   | Responsibility                                   | Milestone 3 state                                 |
| --------------------------- | ------------------------------------------------ | ------------------------------------------------- |
| backend/cmd/server          | HTTP server, collection startup and lifecycle    | Background monitoring and graceful shutdown       |
| backend/internal/metrics    | Typed metrics, availability and snapshots        | Implemented                                       |
| backend/internal/collector  | Independent gopsutil provider adapters           | CPU, memory, disk, network, system implemented    |
| backend/internal/monitoring | Bounded collection and latest snapshot           | Periodic collection and concurrent snapshot store |
| backend/internal/api        | Versioned HTTP routes and response mapping       | Health and current metrics                        |
| backend/internal/storage    | SQLite persistence adapter                       | Reserved                                          |
| backend/internal/alerts     | Alert rules and persistence                      | Reserved                                          |
| backend/internal/websocket  | Realtime transport                               | Deferred; dashboard polls REST                    |
| frontend/src                | React live metrics overview and tests            | CPU, memory, disk, network and system readings    |
| docs                        | Requirements, architecture, and development docs | Updated                                           |

## Security and runtime

- Bind the backend to loopback by default.
- The API middleware requires the TCP peer address to be loopback and the Host authority to be `localhost` or a loopback IP literal, optionally with a valid port. It ignores forwarded client-address headers. If Origin is supplied, it must be a same-origin HTTP origin, including an equivalent default port; opaque `null`, HTTPS, malformed, or mismatched origins are rejected. These checks apply to both health and metrics routes and return structured errors before handlers run. They complement, but do not replace, loopback binding and are not designed to trust custom reverse proxies.
- Do not require administrator privileges for ordinary monitoring.
- Do not collect MAC addresses, interface addresses, disk serial numbers, or unrelated host identifiers.
- Expose current readings only through the loopback `/api/v1/metrics` endpoint; redact hostname and kernel version and sanitize provider diagnostics.
- The frontend applies a five-second deadline to health and metrics requests, including response-body parsing. Component cleanup aborts in-flight fetches; timeout errors are distinct from parent/unmount cancellation, and deadline timers and abort listeners are cleared on completion. Metrics polling schedules the next request only after the current request settles, so timeouts and transient failures recover without overlapping requests. A metrics failure does not override the independent health endpoint state.
- Validate future API inputs, WebSocket origins, and use parameterized SQL when those layers are introduced.
