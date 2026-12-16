# DevPulse
## Software Requirements Specification (SRS)

**Project:** DevPulse  
**Version:** 1.0  
**Status:** Initial specification  
**Priority platform:** Windows 10 / Windows 11  
**Backend:** Go  
**Frontend:** React + TypeScript  
**Database:** SQLite  

---

# 1. Introduction

## 1.1 Purpose

DevPulse is a real-time system monitoring and performance analytics platform designed to provide users with detailed insights into their computer's hardware performance and resource utilization.

The application collects system metrics, processes the information, stores historical data and displays it through a modern interactive dashboard.

The primary objective is to provide a lightweight, reliable and extensible alternative to traditional system monitoring tools.

## 1.2 Project objectives

- Monitor CPU, RAM, disk and network usage in real time.
- Display system performance through interactive charts.
- Monitor running processes and their resource consumption.
- Provide historical performance analytics.
- Detect abnormal resource utilization through configurable alerts.
- Offer a modern and responsive user interface.
- Maintain low resource consumption.
- Support future expansion to Linux and macOS.

## 1.3 Scope

The initial release (MVP) will be a locally hosted web application.

It will consist of:
- A Go backend responsible for collecting and processing system metrics.
- A React frontend responsible for visualization.
- A WebSocket connection for real-time updates.
- SQLite for historical data persistence.

The application will initially prioritize Windows compatibility.

GPU monitoring will be implemented through optional platform-specific providers. Unsupported hardware must be reported as unavailable rather than represented with fabricated values.

---

# 2. User requirements

## 2.1 Target users

- Developers.
- Gamers.
- IT professionals.
- Computer enthusiasts.
- Users interested in system performance optimization.

## 2.2 User stories

**US-01:** As a user, I want to monitor CPU utilization so that I can understand processor performance.

**US-02:** As a user, I want to monitor RAM usage so that I can identify memory bottlenecks.

**US-03:** As a user, I want to monitor disk utilization and storage capacity.

**US-04:** As a user, I want to see network upload and download speeds.

**US-05:** As a user, I want to inspect running processes and identify resource-intensive applications.

**US-06:** As a user, I want to visualize historical system performance.

**US-07:** As a user, I want configurable alerts when resource utilization exceeds defined thresholds.

**US-08:** As a user, I want to configure metric collection and history retention.

---

# 3. Functional requirements

## FR-01: System overview

The dashboard MUST display:
- CPU utilization percentage.
- RAM utilization percentage.
- Used and available memory.
- Disk usage and capacity.
- Network upload speed.
- Network download speed.
- System uptime.
- Last successful metrics update.

## FR-02: CPU monitoring

The system MUST:
- Collect total CPU utilization.
- Collect per-core utilization where supported.
- Display processor information.
- Collect CPU frequency where supported.
- Display historical CPU utilization.
- Handle unavailable measurements gracefully.

## FR-03: Memory monitoring

The system MUST:
- Collect total physical memory.
- Collect used memory.
- Collect available memory.
- Calculate memory utilization.
- Display historical memory usage.

## FR-04: Disk monitoring

The system MUST:
- Detect available disk partitions.
- Detect logical volumes mounted at drive letters or directory mount points, and report each logical volume once even when it has multiple mount paths.
- Display total storage capacity.
- Display used and available storage.
- Collect disk read/write statistics where supported.
- Handle removable or unavailable volumes.

For the Windows MVP, disk partitions means local logical volumes, including drive-letter volumes and volumes mounted into directories. Remote SMB shares are network resources rather than disk partitions and are outside this requirement; inaccessible or unsupported local volumes must remain explicitly unavailable.

## FR-05: Network monitoring

The system MUST:
- Detect network interfaces.
- Collect transmitted and received bytes.
- Calculate upload and download rates.
- Display network throughput in real time.
- Support multiple network interfaces.

## FR-06: Process monitoring

The system MUST display:
- Process ID.
- Process name.
- CPU utilization.
- Memory utilization.
- Memory consumption.
- Process status where supported.

Users MUST be able to sort and filter processes.

The initial release is read-only. Terminating processes is outside MVP scope.

## FR-07: GPU monitoring

The system SHOULD support:
- GPU name.
- GPU utilization.
- GPU temperature.
- Dedicated video memory usage.
- GPU memory capacity.

GPU measurements must use a supported hardware-specific provider. Unsupported metrics must display an unavailable state.

## FR-08: Real-time updates

The backend MUST expose a WebSocket endpoint.

Requirements:
- Configurable collection interval.
- Default interval: 1 second.
- Real-time frontend updates.
- Reconnection after connection interruption.
- Graceful handling of missing measurements.
- No uncontrolled memory growth from historical chart data.

## FR-09: Historical analytics

The application MUST:
- Persist collected metrics in SQLite.
- Display historical CPU utilization.
- Display historical RAM utilization.
- Display historical disk and network metrics where available.
- Support time ranges of 1 hour, 24 hours, 7 days and 30 days.
- Support configurable retention.
- Avoid unnecessary database writes.

## FR-10: Alert management

Users MUST be able to:
- Configure CPU thresholds.
- Configure RAM thresholds.
- Configure disk thresholds.
- Enable or disable alerts.
- Select the duration a threshold must remain exceeded before triggering an alert.
- View active and previous alerts.

Default thresholds:
- CPU: 90%.
- RAM: 90%.
- Disk: 90%.

Alerts should include timestamps and metric information.

## FR-11: Application settings

The application SHOULD provide:
- Metrics collection interval.
- Historical data retention period.
- Alert configuration.
- Temperature display units.
- Theme selection.
- Network interface selection.

---

# 4. Non-functional requirements

## NFR-01: Performance

- Metric collection should not noticeably affect normal computer usage.
- Dashboard updates should feel responsive.
- The application should avoid unnecessary CPU and memory consumption.
- Historical queries should be efficient.

## NFR-02: Reliability

- Backend failures must not crash the frontend.
- Missing sensor data must be handled safely.
- WebSocket disconnections must trigger reconnection attempts.
- Database errors must be logged.
- The application must recover gracefully from temporary failures.

## NFR-03: Security

- Backend must bind to localhost by default (127.0.0.1).
- No public network exposure by default.
- Validate incoming API requests.
- Validate WebSocket origins.
- Use parameterized SQL queries.
- Avoid executing shell commands using untrusted input.
- Do not require administrator privileges for ordinary monitoring.
- Never expose sensitive system information unnecessarily.

## NFR-04: Maintainability

- Follow clean architecture principles.
- Separate collection, business logic, storage and API layers.
- Use interfaces for hardware-specific monitoring providers.
- Use dependency injection where appropriate.
- Maintain clear documentation.
- Write unit and integration tests.

## NFR-05: Compatibility

Initial target:
- Windows 10.
- Windows 11.
- Modern Chromium-based browsers.
- Firefox.

Future targets:
- Linux.
- macOS.

---

# 5. Technical architecture

## 5.1 Backend

**Language:** Go

Recommended libraries:
- `github.com/shirou/gopsutil/v4` – system metrics.
- `github.com/gorilla/websocket` – WebSocket communication.
- `modernc.org/sqlite` – SQLite driver.
- `github.com/go-chi/chi/v5` – HTTP routing.
- `github.com/rs/zerolog` – structured logging.

Backend responsibilities:
- Hardware metrics collection.
- Metrics normalization.
- WebSocket communication.
- REST API.
- Historical data storage.
- Alert evaluation.
- Application configuration.

## 5.2 Frontend

**Stack:**
- React.
- TypeScript.
- Vite.
- Tailwind CSS.
- Recharts.
- Lucide React.

Frontend responsibilities:
- Dashboard rendering.
- Live metric visualization.
- Historical charts.
- Process table.
- Alert notifications.
- Application settings.

## 5.3 Database

SQLite will be used for the initial release.

Suggested tables:

**metrics**
- id
- timestamp
- cpu_usage
- memory_used
- memory_total
- disk_read_bytes
- disk_write_bytes
- network_upload_bytes
- network_download_bytes

**alerts**
- id
- metric_type
- threshold
- actual_value
- triggered_at
- resolved_at
- status

**settings**
- key
- value
- updated_at

The schema may be extended as additional metrics are implemented.

Use database migrations rather than relying on ad hoc schema creation.

## 5.4 Architecture diagram

System metrics collector → Metrics service → WebSocket / REST API → React dashboard.

Metrics service → SQLite database → Historical analytics.

Metrics service → Alert engine → Frontend notifications.

---

# 6. API specifications

## REST endpoints

| Method | Endpoint | Purpose |
|---|---|---|
| GET | /api/v1/health | Backend health |
| GET | /api/v1/system | System information (planned; not implemented; currently included in /api/v1/metrics) |
| GET | /api/v1/metrics | Current metrics snapshot (Milestone 3 endpoint) |
| GET | /api/v1/metrics/history | Historical metrics |
| GET | /api/v1/processes | Running processes |
| GET | /api/v1/interfaces | Network interfaces |
| GET | /api/v1/alerts | Alert history |
| POST | /api/v1/alerts | Create alert |
| PUT | /api/v1/alerts/{id} | Update alert |
| DELETE | /api/v1/alerts/{id} | Delete alert |
| GET | /api/v1/settings | Application settings |
| PUT | /api/v1/settings | Update settings |

All endpoints must use consistent JSON response formats and appropriate HTTP status codes.

Milestone 3 currently implements `GET /api/v1/health` and `GET /api/v1/metrics`. System metrics are included in the /api/v1/metrics snapshot; the separate `GET /api/v1/system` endpoint is planned and not implemented. The history, process, interface, alert, and settings endpoints above also remain planned and are not exposed by this milestone.

## WebSocket

Endpoint:

`/ws/v1/metrics`

Example message:

```json
{
  "type": "metrics.update",
  "timestamp": "2026-12-09T12:00:00Z",
  "data": {
    "cpu": {
      "usage": 34.5
    },
    "memory": {
      "used": 8589934592,
      "total": 17179869184,
      "usage": 50
    }
  }
}
```

The payload is illustrative. The final schema must be documented and consistently implemented.

---

# 7. User interface requirements

The design must follow a professional dark dashboard aesthetic.

## Main pages

**1. Overview**
- System summary.
- CPU and RAM cards.
- Disk and network cards.
- Live performance charts.

**2. Processes**
- Searchable process table.
- Sortable columns.
- Resource usage indicators.

**3. Analytics**
- Historical charts.
- Time range selection.
- Performance trends.

**4. Alerts**
- Active alerts.
- Alert history.
- Threshold management.

**5. Settings**
- Collection interval.
- Retention configuration.
- Theme.
- Alert configuration.

## Design principles

- Clean and modern interface.
- Consistent spacing and typography.
- Responsive layout.
- Accessible color contrast.
- Clear loading and error states.
- Smooth but restrained animations.
- No unnecessary visual clutter.

---

# 8. Project structure

```text
devpulse/
├── backend/
│   ├── cmd/
│   │   └── server/
│   ├── internal/
│   │   ├── collector/
│   │   ├── metrics/
│   │   ├── api/
│   │   ├── websocket/
│   │   ├── storage/
│   │   ├── alerts/
│   │   ├── config/
│   │   └── system/
│   ├── migrations/
│   ├── tests/
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── src/
│   │   ├── components/
│   │   ├── pages/
│   │   ├── hooks/
│   │   ├── services/
│   │   ├── types/
│   │   └── utils/
│   └── package.json
├── docs/
├── scripts/
├── .github/
│   └── workflows/
├── .gitignore
├── docker-compose.yml
├── README.md
└── LICENSE
```

---

# 9. Testing requirements

## Backend
- Unit tests for metric calculations.
- Collector tests.
- API tests.
- WebSocket tests.
- Database tests.
- Alert evaluation tests.

## Frontend
- Component tests.
- Hook tests.
- WebSocket reconnection tests.
- Loading and error-state tests.

## Integration
- Backend/frontend communication.
- Real-time metric updates.
- Database persistence.
- Alert triggering.
- Application recovery after disconnection.

Use Go's built-in testing package and Vitest with React Testing Library.

---

# 10. Development phases

| Phase | Deliverable |
|---|---|
| 1 | Repository and architecture setup |
| 2 | Backend system collector |
| 3 | REST API |
| 4 | WebSocket infrastructure |
| 5 | React dashboard |
| 6 | Historical analytics |
| 7 | Process monitoring |
| 8 | Alert management |
| 9 | GPU provider integration |
| 10 | Testing, CI/CD and documentation |

GPU monitoring and cross-platform support may extend beyond the first MVP.

---

# 11. MVP acceptance criteria

The first release is considered functional when:

1. The application starts successfully on Windows.
2. The backend detects basic system information.
3. CPU utilization is collected correctly.
4. RAM usage is collected correctly.
5. Disk and network metrics are available where supported.
6. Metrics are transmitted through WebSockets.
7. The dashboard displays live metrics.
8. Historical data is persisted in SQLite.
9. The application handles backend disconnections.
10. Automated tests pass.
11. Documentation explains installation and usage.
12. No fabricated metrics are displayed.

---

# 12. Future enhancements

- GPU vendor-specific monitoring.
- Multi-machine monitoring.
- Remote monitoring agent.
- Docker container monitoring.
- Export metrics to CSV.
- Custom dashboard widgets.
- Performance anomaly detection.
- System benchmarking.
- Desktop application packaging.
- Prometheus-compatible metrics endpoint.

---

**End of specification**

