# DevPulse

DevPulse is a locally hosted system monitoring and performance analytics platform for Windows 10 and Windows 11. It is designed to grow into a lightweight alternative to traditional monitoring tools, with a Go service collecting system data and a React dashboard presenting it.

## Objectives

- Provide clear, responsive views of CPU, memory, disk, network, process, and optional GPU activity.
- Preserve historical readings in SQLite and make trends easy to explore.
- Let users configure resource thresholds and review alerts.
- Keep ordinary monitoring local, low overhead, and usable without administrator privileges.
- Keep hardware collection behind interfaces so future Linux and macOS providers can be added.

## Project status

Milestone 1 establishes the repository, documentation, Go HTTP service, and React + TypeScript development environment. The only backend route implemented in this milestone is GET /api/v1/health. Collectors, metric APIs, WebSockets, persistence, alerts, and monitoring screens are future work. The starter UI does not contain sample or fabricated readings.

## Planned capabilities

- Real-time CPU, memory, disk, network, process, and supported GPU monitoring.
- Historical analytics with configurable retention.
- Configurable threshold alerts.
- Responsive dashboard with clear connection, loading, and error states.
- Local-only backend by default.

## Technology stack

| Area                   | Technology                                          |
| ---------------------- | --------------------------------------------------- |
| Backend                | Go, standard library HTTP server for the foundation |
| Frontend               | React, TypeScript, Vite                             |
| Historical storage     | SQLite, planned                                     |
| Realtime transport     | WebSocket, planned                                  |
| System collection      | Platform-specific providers, planned                |
| Formatting and quality | gofmt, go vet, Prettier, ESLint                     |

The SRS recommends gopsutil, Gorilla WebSocket, modernc SQLite, chi, and zerolog for later backend work, plus Tailwind, Recharts, and Lucide React for the full frontend. They are intentionally not dependencies of the foundation milestone.

## Architecture

The system follows clean architecture. Collection providers and storage adapters will sit behind interfaces; application services will own the use cases; HTTP and WebSocket handlers will translate between transport formats and application operations. The React app will communicate with the local API through a same-origin development proxy.

The current backend is a small vertical slice: HTTP server to API router to health handler. See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the planned boundaries and [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) for setup.

## Repository layout

    backend/
      cmd/server/                 Application entry point
      internal/api/               HTTP routes and handlers
      internal/collector/         Future provider boundary
      internal/metrics/           Future metric use cases and types
      internal/storage/           Future persistence adapter
      internal/alerts/            Future alert use cases
      internal/config/            Future configuration boundary
      internal/system/             Future system information provider
      internal/websocket/          Future realtime transport
      migrations/                  Future SQLite migrations
      tests/                       Future integration tests
    frontend/
      src/                         React + TypeScript application
    docs/
    scripts/
    .github/workflows/

## Roadmap

| Phase | Deliverable                       | Status      |
| ----- | --------------------------------- | ----------- |
| 1     | Repository and architecture setup | In progress |
| 2     | Backend system collector          | Planned     |
| 3     | REST API                          | Planned     |
| 4     | WebSocket infrastructure          | Planned     |
| 5     | React dashboard                   | Planned     |
| 6     | Historical analytics              | Planned     |
| 7     | Process monitoring                | Planned     |
| 8     | Alert management                  | Planned     |
| 9     | GPU provider integration          | Planned     |
| 10    | Testing, CI/CD, and documentation | Planned     |

For requirements and acceptance criteria, see [docs/SRS.md](docs/SRS.md).
