# Development Setup

## Prerequisites

- Go 1.26 or newer.
- Node.js 22.22.2+, 24.15+, or 26+ and npm (as required by the locked Vitest and jsdom versions).
- Git.
- PowerShell on Windows for the integration smoke-test script.

The primary target is Windows 10 and Windows 11. gopsutil also provides collectors for other operating systems, but they have not been validated in this milestone.

Windows disk capacity uses read-only logical-volume APIs. The Windows build excludes gopsutil's disk package and does not change registry settings. Physical-device disk I/O counters are unavailable on Windows; non-Windows builds retain the gopsutil disk provider.

## First-time setup

From the repository root:

    npm install
    npm install --prefix frontend

Download Go modules from the backend directory:

    Set-Location backend
    go mod download
    Set-Location ..

## Run the applications

Open two terminals from the repository root.

Terminal 1, start the backend:

    npm run dev:backend

The server listens on http://127.0.0.1:8080 by default. Set `DEVPULSE_ADDR` to override the address for local development. Collection starts immediately and repeats every second. Set `DEVPULSE_COLLECTION_INTERVAL` to a positive Go duration such as `500ms` or `2s` to change the collection and CPU sampling interval.

Terminal 2, start the frontend:

    npm run dev:frontend

Open http://127.0.0.1:5173. Vite proxies /api requests to the Go service.

## Test commands

Backend and frontend suites are separate:

    npm run test:backend
    npm run test:frontend

Run both suites with:

    npm test

The backend command invokes go test ./... and includes the production HTTP shutdown test. The frontend command invokes Vitest. The optional host integration test collects real metrics from the current machine and is separate from deterministic unit tests:

    Set-Location backend
    go test -tags=integration -v ./tests/integration

The host integration test logs counts only; it does not print hostnames, interface names, or raw metric values.

## Backend verification and formatting

From the repository root:

    npm run lint
    npm run format:check
    npm run build

These run frontend ESLint, go vet, Prettier/gofmt checks, and the frontend/backend builds. The format:check command does not modify files.

## Continuous integration

GitHub Actions runs the backend and frontend checks as separate jobs. The workflow runs for pushes to `main`, `feat/**`, `feature/**`, and `chore/**`, and for pull requests targeting `main`. Both jobs install their language toolchains from the versions used by the repository: Go 1.26 from `backend/go.mod` and Node.js 24.15.0, which satisfies the frontend tooling requirements above. Go modules and npm packages are cached using their lock/manifests.

The backend job runs `go test -count=1 ./...`, `go test -race -count=1 ./...`, `go vet ./...`, and a Windows amd64 cross-build. The frontend job installs the root and frontend dependencies with `npm ci`, then runs the frontend tests, ESLint, repository Prettier/gofmt checks, a standalone TypeScript project check, and the production frontend build. The race test runs on GitHub's Linux runner with its supported C toolchain.

Direct Go equivalents from backend:

    go test ./...
    go vet ./...
    gofmt -d .

## Repeatable backend/frontend smoke test

Start the backend and frontend as described above, then run from a third terminal at the repository root:

    npm run test:integration

The script verifies that the frontend shell returns HTTP 200, the direct backend health route returns HTTP 200 JSON status=ok, and health plus current metrics work through both the backend and Vite proxy. It waits up to ten seconds for the first real metrics snapshot and does not create sample metrics.

To verify backend unavailability handling, keep Vite running, stop the backend with Ctrl+C, then run:

    powershell -NoProfile -ExecutionPolicy Bypass -File scripts/smoke-test.ps1 -ExpectBackendUnavailable

This checks that the frontend shell remains available while direct and proxied health and metrics checks are unavailable. Vitest checks dashboard loading, real readings, unavailable measurements, API errors, polling without overlapping requests, and cancellation when the component unmounts. Restart the backend after the check, then stop both development servers with Ctrl+C.

The script uses the default local ports 8080 and 5173. Stop any process already using either port before starting the smoke test.

## Local API access protections

The Go server binds to `127.0.0.1` by default, and both `/api/v1/health` and `/api/v1/metrics` additionally require the TCP remote peer to be a loopback IP. Forwarded headers such as `X-Forwarded-For` are ignored. The HTTP Host must be `localhost` or a loopback IP literal (IPv4 or bracketed IPv6), optionally with a valid port. A supplied Origin must be a matching HTTP origin; default port 80 is treated as equivalent to an omitted port. HTTPS, opaque `null`, malformed, and cross-origin values are rejected. This policy assumes direct local access and does not trust a reverse proxy.

Health and metrics requests use a five-second client-side deadline that covers response parsing. Unmounting or replacing a polling effect aborts its request. Cancellation does not display as a network error; timeouts are reported distinctly. Polling waits for the current request to settle before scheduling the next one, then continues after transient failures, without overlapping requests.

## Health endpoint

    Invoke-RestMethod http://127.0.0.1:8080/api/v1/health

Expected response:

    {"status":"ok"}

The health response is a liveness check, not a metric sample.

## Current metrics endpoint

    Invoke-RestMethod http://127.0.0.1:8080/api/v1/metrics

The endpoint returns the latest completed snapshot as JSON. It returns HTTP 503 with a structured error until the first collection completes. Subsequent snapshots return HTTP 200, including partial collector results and sanitized collector-level error categories when a collector fails. Unsupported measurements remain explicitly unavailable. The API redacts hostname and kernel version; it retains basic OS/version and architecture information. Raw provider diagnostics are kept out of API responses.

## Scope notes

The SRS repository-tree example lists LICENSE and docker-compose.yml. Neither is required for the monitoring engine milestone. Docker deployment is explicitly outside Milestone 2 scope, and a project license must be selected by the owner. Both remain deferred; no placeholder files are added.

## Development conventions

- Format Go code with gofmt; format repository text and frontend files with Prettier.
- Run ESLint and go vet before review.
- Use injected providers and deterministic fixtures for unit tests.
- Run the integration-tagged host test when validating real collector behavior.
- Keep unsupported values explicitly unavailable and do not introduce fake metrics.
- Keep WebSockets, history storage, alerts, process controls, and GPU telemetry for later milestones.
