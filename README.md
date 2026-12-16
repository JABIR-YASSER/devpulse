# DevPulse

DevPulse is a local-first system monitoring and performance analytics application for Windows 10 and Windows 11, built with a Go backend and a React + TypeScript frontend.

## Objectives

- Collect accurate CPU, memory, disk, network, and basic system information.
- Keep collectors independent and testable so platform-specific providers can evolve.
- Represent unsupported or unavailable readings explicitly; never substitute fabricated values.
- Keep ordinary monitoring local and avoid requiring administrator privileges.
- Preserve a clear path to future Linux and macOS providers.

## Project status

Milestone 1 provides the local Go HTTP health endpoint and React application shell.

Milestone 2 added real, reusable CPU, memory, disk, network, and system collectors. Milestone 3 connects them to periodic backend collection, the read-only `GET /api/v1/metrics` endpoint, and a live React overview. The dashboard displays actual readings and explicit unavailable or partial states; it does not invent sample data.

## Implemented monitoring engine

- CPU total and per-core utilization sampled over a real configurable interval, logical and physical CPU counts, processor model, and reported frequency where available.
- Physical memory totals, used, available, free, and calculated utilization.
- Disk volumes and capacities, with physical-device I/O counters where supported. Windows uses read-only native volume APIs and reports physical-device I/O counters unavailable.
- Network interface byte and packet counters, with throughput calculated from successive samples and actual elapsed time. The initial speed is unavailable while a baseline is established.
- Basic OS, version, architecture, hostname, kernel, uptime, and logical CPU information where supported. Hostname and kernel version are redacted from the API response.
- One-second default collection interval, configurable with `DEVPULSE_COLLECTION_INTERVAL`, context-aware orchestration, partial results, structured collection errors, and graceful cancellation.
- Thread-safe latest snapshot and a metrics endpoint that reports 503 until the first collection completes.
- Live overview for CPU, memory, disk volumes, network interfaces, and system details, refreshed through non-overlapping HTTP polling.

Reported CPU frequency is provider information and is not presented as live frequency telemetry. Disk capacity and device I/O are separate measurements. WebSockets, historical database persistence, alerts, process monitoring, and GPU telemetry are not implemented in this milestone.

## Technology stack

| Area               | Technology                                         |
| ------------------ | -------------------------------------------------- |
| Backend            | Go 1.26, standard library HTTP server, gopsutil/v4 |
| Frontend           | React, TypeScript, Vite                            |
| Frontend tests     | Vitest, React Testing Library, jsdom               |
| Backend tests      | Go standard testing package                        |
| Historical storage | SQLite, planned                                    |
| Realtime transport | WebSocket, planned                                 |

The SRS recommends additional libraries for later milestones. They are not added until needed by their scope.

## Architecture

The backend separates strongly typed metric models, gopsutil-backed collectors, and a monitoring service. Collectors can be injected independently for deterministic tests. The service runs a bounded fixed set of collectors and returns partial snapshots when one collector fails. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

The HTTP server exposes `GET /api/v1/health` and `GET /api/v1/metrics`. The API reads the monitoring service's latest snapshot, redacts hostname and kernel version data, and sanitizes provider diagnostics. The frontend uses the Vite `/api` proxy and polls the metrics route once per second after each response completes. See [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) for setup, tests, and smoke checks.

## Roadmap

| Phase | Deliverable                                    | Status   |
| ----- | ---------------------------------------------- | -------- |
| 1     | Repository and architecture setup              | Complete |
| 2     | Backend system collector and monitoring engine | Complete |
| 3     | Current metrics REST API                       | Complete |
| 4     | WebSocket infrastructure                       | Deferred |
| 5     | Live metrics overview dashboard                | Complete |
| 6     | Historical analytics                           | Planned  |
| 7     | Process monitoring                             | Planned  |
| 8     | Alert management                               | Planned  |
| 9     | GPU provider integration                       | Planned  |
| 10    | Broader testing, CI/CD, and documentation      | Planned  |

For requirements and acceptance criteria, see [docs/SRS.md](docs/SRS.md).
