# Development Setup

## Prerequisites

- Go 1.26 or newer.
- Node.js 20.19+ or 22.12+ and npm.
- Git.

The project targets Windows 10 and Windows 11. The commands below use PowerShell; the Go and npm commands also work in other shells.

## First-time setup

From the repository root:

    npm install
    npm install --prefix frontend

There are no third-party Go modules in the foundation, so Go can build it with the standard library.

## Run the applications

Open two terminals from the repository root.

Terminal 1, start the backend:

    Set-Location backend
    go run ./cmd/server

The server listens on http://127.0.0.1:8080 by default. Set DEVPULSE_ADDR to override the address for local development.

Terminal 2, start the frontend:

    Set-Location frontend
    npm run dev

Open the Vite URL printed in the terminal, normally http://127.0.0.1:5173. The frontend proxies /api requests to the local Go server.

## Available checks

Run these from the repository root:

    npm run format
    npm run format:check
    npm run lint
    npm test
    npm run build

npm test runs Go's built-in test suite. Frontend component and browser tests will be added with their implementation phases.

## Health endpoint

    Invoke-RestMethod http://127.0.0.1:8080/api/v1/health

Expected response:

    {"status":"ok"}

The health response is not a metric sample. No collector or sample-metric source is part of this milestone.

## Development conventions

- Format Go code with gofmt; format repository text and frontend files with Prettier.
- Run ESLint for frontend source and go vet for the backend.
- Keep dependencies minimal and introduce platform-specific monitoring providers behind interfaces.
- Keep Phase 1 limited to foundations; implement monitoring behavior in later phases against the SRS.
