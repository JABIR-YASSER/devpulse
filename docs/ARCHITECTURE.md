# DevPulse Architecture

## Goals and constraints

DevPulse is a local-first Windows application with future Linux and macOS support. The architecture separates system-specific collection from application rules, persistence, and transports. Unsupported measurements must be represented as unavailable when their providers are implemented; the application must never substitute invented readings.

Milestone 1 deliberately implements only the health endpoint and a React application shell. It does not collect metrics, persist data, open a WebSocket, or evaluate alerts.

## Planned system view

System providers feed collection adapters. Adapters feed metric use cases. Use cases coordinate the REST API, WebSocket transport, SQLite storage, and alert rules. Historical queries and alert state are exposed to the React dashboard through the API and realtime transport.

## Clean architecture boundaries

### Domain and application

The metrics and alert packages will own domain types and business rules. Application services will coordinate collection, persistence, history queries, and alert evaluation. These layers should not import HTTP, WebSocket, SQLite, or operating-system packages.

### Ports and adapters

Interfaces will describe the operations the use cases require, such as reading a metric snapshot, storing a sample, querying history, or notifying subscribers. Platform-specific providers will implement collection interfaces. SQLite and transport handlers will be adapters around the application layer. Dependencies point inward toward domain and application rules.

### Transport

The REST API will expose the versioned paths in the SRS. WebSocket support will use /ws/v1/metrics when that phase begins. Transport handlers will validate inputs, map errors to HTTP status codes, and avoid embedding collection or persistence rules.

### Frontend

The React application will keep presentation components separate from API access and domain-facing TypeScript types. The Vite development server proxies /api to the Go service on 127.0.0.1:8080; production hosting and packaging are future decisions.

## Implemented vertical slice

The browser calls GET /api/v1/health through the Vite development proxy. The proxy forwards to the Go server bound to 127.0.0.1:8080. The API router delegates to a health handler, which reports service liveness.

The backend binds to 127.0.0.1:8080 by default. DEVPULSE_ADDR can override the listen address for development. The health handler is a liveness check only and does not report system metrics.

## Repository mapping

| Directory                  | Responsibility                                   | Milestone 1 state                   |
| -------------------------- | ------------------------------------------------ | ----------------------------------- |
| backend/cmd/server         | Process entry point and server lifecycle         | Implemented                         |
| backend/internal/api       | HTTP routing and response mapping                | Health route implemented            |
| backend/internal/collector | Hardware collection adapters                     | Reserved                            |
| backend/internal/metrics   | Metric domain and use cases                      | Reserved                            |
| backend/internal/system    | System information provider                      | Reserved                            |
| backend/internal/storage   | SQLite persistence adapter                       | Reserved                            |
| backend/internal/alerts    | Alert rules and persistence                      | Reserved                            |
| backend/internal/websocket | Realtime transport                               | Reserved                            |
| backend/internal/config    | Configuration loading                            | Listen address only, in entry point |
| backend/migrations         | Versioned database migrations                    | Reserved                            |
| frontend/src               | React application and UI boundaries              | Foundation shell                    |
| docs                       | Requirements, architecture, and development docs | Implemented                         |

## Security and runtime

- Bind the HTTP server to loopback by default.
- Keep API and hardware-provider inputs validated at their boundaries.
- Validate WebSocket origins when that transport is introduced.
- Use parameterized SQL when persistence is added.
- Avoid shell execution for metric collection.
- Do not require administrator privileges for ordinary monitoring.
- Give the HTTP server a bounded header-read timeout and graceful shutdown.
