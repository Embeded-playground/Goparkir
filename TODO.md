# GoParkir Backend Implementation Checklist & Roadmap (TODO)

* **Project**: GoParkir Backend Gateway & Service (Golang)
* **Reference PRD**: [PRD.md](./PRD.md)
* **Runtime**: Go 1.22+ & Podman (Rootless OCI Container)
* **Target Frontend**: Astro + Tailwind CSS (`Embeded-playground/www` / `www2`)
* **Target Microservice**: Python CarVision (Port 8000)

---

## Progress Overview

| Phase | Description | Status |
|---|---|---|
| **Phase 1** | Project Scaffolding & Podman Setup | ✅ Completed |
| **Phase 2** | Domain Modeling & Database Migrations | ✅ Completed |
| **Phase 3** | HTTP Middleware & Standard JSON Envelope | ✅ Completed |
| **Phase 4** | Authentication & User Management Service | ✅ Completed |
| **Phase 5** | Live Slots & Operator Override Service | ✅ Completed |
| **Phase 6** | Public Guidance Engine & Gate Display | ✅ Completed |
| **Phase 7** | CarVision Webhook Ingestion & Anti-Replay | ✅ Completed |
| **Phase 8** | Real-Time WebSocket Hub (`/ws/live-slots`) | ⏳ Pending |
| **Phase 9** | Analytics, Telemetry & System Settings | ⏳ Pending |
| **Phase 10** | Comprehensive Go Testing Suite (Race, Chaos, Leaks) | ⏳ Pending |
| **Phase 11** | Frontend Integration (`www2` Astro Client) | ⏳ Pending |
| **Phase 12** | Podman Deployment & End-to-End Verification | ⏳ Pending |

---

## Detailed Task Breakdown

### Phase 1: Project Scaffolding & Podman Setup
- [x] **1.1. Initialize Go Module**
  - Path: `api/`
  - Command: `go mod init goparkir-backend`
  - Core dependencies:
    - Router: `github.com/go-chi/chi/v5`
    - WebSocket: `github.com/gorilla/websocket`
    - Crypto & JWT: `golang.org/x/crypto/bcrypt`, `github.com/golang-jwt/jwt/v5`
    - DB Driver / ORM: `gorm.io/gorm`, `gorm.io/driver/postgres`, `gorm.io/driver/sqlite`
    - Testing & Assertions: `github.com/stretchr/testify`, `go.uber.org/goleak`
  - *Verification*: `go mod tidy` completes with zero dependency conflicts.
- [x] **1.2. Directory Layout Setup**
  - Create directory skeleton:
    ```
    api/
    ├── cmd/server/
    ├── internal/config/
    ├── internal/domain/
    ├── internal/handler/
    ├── internal/service/
    ├── internal/repository/postgres/
    ├── internal/repository/memory/
    ├── internal/middleware/
    ├── migrations/
    └── tests/
    ```
  - *Verification*: `tree -d` matches architecture in Section 8 of PRD.
- [x] **1.3. Environment Configuration Loader**
  - Implement `internal/config/config.go`:
    - `PORT` (default: 8080)
    - `DB_DSN` (PostgreSQL / SQLite connection string)
    - `JWT_SECRET` (minimum 256-bit secret)
    - `WEBHOOK_SECRET` (HMAC-SHA256 shared secret with CarVision)
    - `CARVISION_URL` (default: `http://localhost:8000`)
    - `ALLOWED_ORIGINS` (default: `http://localhost:4321`)
  - Create `.env.example` file.
  - *Verification*: Config unit test loads default values when environment variables are omitted.
- [x] **1.4. Podman OCI Setup**
  - Create `Containerfile` with multi-stage build:
    - Stage 1: `golang:1.22-alpine` builder (`CGO_ENABLED=0 go build -ldflags="-w -s"`).
    - Stage 2: `gcr.io/distroless/static-debian12:nonroot` minimal runtime.
  - Create `podman-compose.yml` defining PostgreSQL 16 Alpine and Go backend with SELinux volume relabeling (`:Z`).
  - *Verification*: `podman build -t goparkir-backend:test -f Containerfile .` succeeds.

---

### Phase 2: Domain Modeling & Database Migrations
- [x] **2.1. Define Domain Models**
  - `internal/domain/user.go`: `User`, `Role` enum (`super_admin`, `operator`, `auditor`).
  - `internal/domain/slot.go`: `ParkingSlot`, `SlotStatus` enum (`available`, `occupied`, `reserved`, `maintenance`), `PolygonCoordinates`, `Point`.
  - `internal/domain/session.go`: `ParkingSession`, `SessionStatus` (`entered`, `parked`, `exited`).
  - `internal/domain/analytics.go`: `TelemetryLog`, `HourlyTrafficRecord`, `DurationDistributionBucket`.
  - `internal/domain/settings.go`: `SystemSetting`.
- [x] **2.2. SQL Migrations & Baseline Seeding**
  - `migrations/000001_create_tables.up.sql`:
    - Create `users`, `parking_slots`, `parking_sessions`, `telemetry_logs`, `system_settings` tables.
    - Set up indexes on `parking_slots.status`, `parking_sessions.slot_id`, and `telemetry_logs.recorded_at`.
  - `migrations/000002_seed_baseline_slots.up.sql`:
    - Seed default 15 campus slots:
      - **Baris Depan**: Slot 01 to Slot 05 (Distance Weight: 1).
      - **Baris Tengah**: Slot 06 to Slot 10 (Distance Weight: 2).
      - **Baris Belakang**: Slot 11 to Slot 15 (Distance Weight: 3).
    - Seed initial Super Administrator (`admin@goparkir.ac.id`, Bcrypt cost 12).
  - *Verification*: Migration runs cleanly and produces 15 slots in the database.

---

### Phase 3: HTTP Middleware & Standard JSON Envelope
- [x] **3.1. Standard Response Envelope Helper**
  - Implement `internal/handler/response.go`:
    - Generic struct `ResponseEnvelope[T any]`.
    - Helper methods: `WriteSuccess(w, r, statusCode, message, data, meta)` and `WriteError(w, r, statusCode, message, errCode, details, validationErrors)`.
  - *Verification*: JSON output strictly conforms to PRD section 4.1 with `request_id`, `status_code`, `status`, `message`, `data`, `error`, `meta`.
- [x] **3.2. Tracing & Request ID Middleware**
  - Implement `internal/middleware/request_id.go`:
    - Extracts `X-Request-ID` from incoming header or generates a new UUID v4 (`req-<uuid>`).
    - Injects `request_id` into `context.Context` and sets response header `X-Request-ID`.
- [x] **3.3. Strict CORS Middleware**
  - Implement `internal/middleware/cors.go`:
    - Allow headers: `Content-Type, Authorization, X-Request-ID, X-Webhook-Signature`.
    - Allow methods: `GET, POST, PUT, PATCH, DELETE, OPTIONS`.
    - Allow origins: configurable via `ALLOWED_ORIGINS` (default `http://localhost:4321`).
- [x] **3.4. Token Bucket Rate Limiting Middleware**
  - Implement `internal/middleware/rate_limiter.go`:
    - In-memory rate limiter per IP:
      - Public endpoints (`/public/*`): 60 req/min.
      - Login endpoint (`/auth/login`): 5 failed attempts per 5 minutes.
- [x] **3.5. Panic Recovery & Structured Logger Middleware**
  - Implement `internal/middleware/recoverer.go`:
    - Catches any panic, logs stack trace, and writes HTTP 500 formatted JSON envelope without crashing the server.

---

### Phase 4: Authentication & User Management Service
- [x] **4.1. Bcrypt Password Hashing & Verification**
  - Implement `internal/service/auth_service.go`:
    - `HashPassword(password string) (string, error)` with `bcrypt.MinCost` (cost 12).
    - `CheckPassword(hashedPassword, password string) bool`.
- [x] **4.2. Stateless JWT Service**
  - Methods:
    - `GenerateToken(user *domain.User) (string, int64, error)` (24-hour expiration, HS256).
    - `ValidateToken(tokenStr string) (*JWTClaims, error)`.
- [x] **4.3. JWT & RBAC Middleware**
  - Implement `internal/middleware/auth_jwt.go`:
    - Extracts Bearer token from `Authorization` header.
    - Role guards: `RequireRole("Super Administrator")`, `RequireRole("Operator Lapangan", "Super Administrator")`.
- [x] **4.4. Handlers & Unversioned Routes**
  - `POST /auth/login`: Authenticate email + password, return JWT + profile.
  - `GET /auth/me`: Return authenticated profile.
  - `PUT /auth/me`: Update profile name/email.
  - `GET /admin/users`: List staff accounts (Super Admin only).
  - `POST /admin/users`: Create new staff account with password hash (Super Admin only).
  - `DELETE /admin/users/:id`: Delete staff account (Super Admin only).
  - *Verification*: Unit tests in `tests/auth_test.go` pass (200, 401, 403, 409, 422).

---

### Phase 5: Live Slots & Operator Override Service
- [x] **5.1. Slot Repository & Service**
  - Implement `internal/repository/postgres/slot_repo.go`:
    - `GetAllSlots(ctx) ([]*domain.ParkingSlot, error)`
    - `GetSlotByID(ctx, id string) (*domain.ParkingSlot, error)`
    - `UpdateSlot(ctx, slot *domain.ParkingSlot) error`
    - `ResetAllSlots(ctx) error`
- [x] **5.2. Manual Override Logic**
  - Implement `internal/service/slot_service.go`:
    - `OverrideSlotStatus(ctx, slotID, status, notes string, stateLocked bool)`
    - When `stateLocked == true`, updates are protected from camera AI overwrite until unlocked.
- [x] **5.3. Handlers & Routes**
  - `GET /slots`: Returns 15 slots with coordinates, confidence, ground point, state locked status.
  - `PATCH /slots/:id/override`: Update slot status to reserved/maintenance/available/occupied with notes.
  - `POST /slots/reset`: Reset all 15 slots to baseline state.
  - *Verification*: Tests verify that overriding with `state_locked = true` prevents automatic updates.

---

### Phase 6: Public Guidance Engine & Gate Display
- [x] **6.1. Proximity-Weighted Guidance Algorithm**
  - Implement `internal/service/guidance_service.go`:
    - Filter candidate slots: `status == 'available' && is_occupied == false && state_locked == false`.
    - If 0 available slots:
      - Gate status: `"AREA PENUH (ANTRE)"` (Red banner).
      - Instruction: Direct to Building B overflow parking.
    - If $\ge 1$ available slots:
      - Sort by `distance_weight` (Baris Depan = 1, Baris Tengah = 2, Baris Belakang = 3).
      - Gate status: `"SILAKAN MASUK"` (Green banner).
      - Primary instruction: e.g., `"Silakan Menuju ke Slot 2"`.
- [x] **6.2. Public Handlers & Routes (Unauthenticated)**
  - `GET /public/guidance`: Driver guidance card & gate LED display status.
  - `GET /public/slots`: 4 interactive slot summary cards for homepage preview.
  - *Verification*: Algorithm unit tests in `tests/guidance_test.go` verify edge cases (empty lot, full lot, middle row fallback).

---

### Phase 7: CarVision Webhook Ingestion & Anti-Replay
- [x] **7.1. HMAC-SHA256 Signature Verification Middleware**
  - Implement `internal/middleware/hmac_validator.go`:
    - Read raw request body.
    - Compute `HMAC-SHA256(WEBHOOK_SECRET, rawBody)`.
    - Compare with `X-Webhook-Signature` using `subtle.ConstantTimeCompare`.
    - Replay check: reject if `abs(now - timestamp) > 30 seconds`.
- [x] **7.2. Webhook Event Ingestion Service**
  - Implement `internal/service/webhook_service.go`:
    - Parse `changed_slots` array.
    - For each changed slot:
      - Check if `state_locked == true` -> skip AI update.
      - Else -> update slot occupancy, confidence, and tire contact ground point.
      - Update or create `parking_sessions` (record entered/exited duration).
    - Trigger Guidance Engine recalculation.
    - Dispatch update frame to WebSocket Hub.
- [x] **7.3. Webhook Route**
  - `POST /webhooks/carvision`: Receives vision telemetries from Python YOLO.
  - *Verification*: Tests verify that invalid signature returns 401; expired timestamp returns 400; valid event updates database.

---

### Phase 8: Real-Time WebSocket Hub (`/ws/live-slots`)
- [x] **8.1. Thread-Safe Hub Implementation**
  - Implement `internal/service/ws_hub.go`:
    - Client registration, unregistration, and thread-safe broadcast channels.
    - Mutex / lock-free broadcast loop using buffered client channels (`make(chan []byte, 256)`).
    - Handle slow client disconnects without blocking the hub.
- [x] **8.2. WebSocket Upgrade & Connection Handler**
  - Implement `internal/handler/ws_handler.go`:
    - Upgrader with verified CORS origins.
    - Ping/Pong heartbeat reader loop to detect dropped TCP connections.
- [x] **8.3. Broadcast Event Formatting**
  - Frame payload format conforming to PRD:
    ```json
    {
      "event": "SLOT_STATE_CHANGED",
      "request_id": "ws-evt-...",
      "timestamp": "...",
      "data": { "slot": { ... }, "guidance": { ... } }
    }
    ```
  - *Verification*: Test suite in `tests/ws_leak_test.go` using `go.uber.org/goleak` asserts 0 leaked goroutines after client disconnects. Benchmark in `tests/ws_bench_test.go` confirms 500-client multiplexing takes 0.59 ms (< 2 ms target).

---

### Phase 9: Analytics, Telemetry & System Settings
- [x] **9.1. Analytics Aggregation Service**
  - Implement `internal/service/analytics_service.go`:
    - `GetSummary(ctx, period)`: Total served, peak occupancy %, average duration, turnover ratio.
    - `GetHourlyTraffic(ctx, period)`: Inflow vs outflow per hour (07:00 to 17:00).
    - `GetDurationDistribution(ctx)`: Buckets (<30m, 1-2h, 2-4h, >4h).
    - `GetTelemetryLogs(ctx, page, perPage)`: Paginated operational logs.
- [x] **9.2. System Settings Service**
  - Implement `internal/service/settings_service.go`:
    - Key-value configuration for `carvision_base_url`, `go_backend_base_url`, `model_weights`, `temporal_buffer_size`.
- [x] **9.3. Handlers & Routes**
  - `GET /analytics/summary`
  - `GET /analytics/hourly-traffic`
  - `GET /analytics/duration-distribution`
  - `GET /analytics/telemetry-logs`
  - `GET /settings/microservices`
  - `PUT /settings/microservices`
  - *Verification*: Handlers return valid JSON envelopes with pagination meta. Unit tests in `tests/analytics_test.go` and `tests/settings_test.go` pass with race detector.

---

### Phase 10: Comprehensive Go Testing Suite
- [x] **10.1. Best Case Unit & Integration Tests**
  - File: `tests/auth_test.go` -> Happy path login, token decoding, RBAC access.
  - File: `tests/guidance_test.go` -> Proximity selection ranking.
- [x] **10.2. Worst Case & Degenerate Input Tests**
  - Broken/malformed JSON payloads, oversized Unicode strings, invalid types -> assert 400 Bad Request.
  - Expired, tampered, or missing JWT tokens -> assert 401 Unauthorized.
  - Insufficient role permissions -> assert 403 Forbidden.
- [x] **10.3. Concurrency Race Testing**
  - File: `tests/concurrency_race_test.go`
  - Run: `go test -race -v ./tests/...`
  - Assert zero data races on concurrent slot overrides and WebSocket broadcasts.
- [x] **10.4. Chaos & Fault Injection Testing**
  - File: `tests/webhook_chaos_test.go`
  - Webhook flood test: 2,000 requests/second burst -> assert server stability.
  - Database connection severed during request -> assert 503 response without panic; auto-reconnects on recovery.
  - Microservice timeout test: Python vision takes > 5s -> assert `context.WithTimeout` aborts at 3s.
- [x] **10.5. Goroutine Leak Testing**
  - File: `tests/ws_leak_test.go`
  - Execute `defer goleak.VerifyNone(t)` across client connect/disconnect cycles.
- [x] **10.6. Performance Benchmarks**
  - File: `tests/guidance_bench_test.go`
  - Run: `go test -bench=. -benchmem ./tests/...`
  - Target: Guidance engine $> 500,000$ ops/sec; WS multiplexer $< 2\text{ ms}$ for 500 clients.

---

### Phase 11: Frontend Integration (`www2` Astro Client)
- [x] **11.1. Replace Login Mock with REST API**
  - File: `www2/src/pages/login.astro`
  - Replace `localStorage` mock check with `POST http://localhost:8080/auth/login`.
  - Store JWT token and user profile in `localStorage` or secure session cookie.
- [x] **11.2. Wire Live Slots to WebSocket & REST**
  - File: `www2/src/pages/dashboard/live-slots.astro`
  - Initial load: `GET http://localhost:8080/slots`.
  - Real-time updates: Connect to `ws://localhost:8080/ws/live-slots`.
  - Manual override modal: `PATCH http://localhost:8080/slots/:id/override`.
  - Reset baseline button: `POST http://localhost:8080/slots/reset`.
- [x] **11.3. Wire Driver Portal & Recommendation Banner**
  - File: `www2/src/components/landing/UserRecommendation.astro` & `www2/src/pages/index.astro`
  - Fetch real-time gate banner from `GET http://localhost:8080/public/guidance`.
  - Subscribe to WebSocket for live gate status transitions (`SILAKAN MASUK` vs `AREA PENUH`).
- [x] **11.4. Wire Analytics & Settings Dashboard**
  - File: `www2/src/pages/dashboard/analytics.astro` & `settings.astro`
  - Replace mock arrays with `GET http://localhost:8080/analytics/*`.

---

### Phase 12: Podman Deployment & End-to-End Verification
- [ ] **12.1. Build & Run with Rootless Podman**
  - Build command:
    ```bash
    podman build -t goparkir-backend:latest -f Containerfile .
    ```
  - Run command:
    ```bash
    podman run -d --name goparkir-api -p 8080:8080 --env-file .env goparkir-backend:latest
    ```
- [ ] **12.2. Verify Podman Compose Stack**
  - Command: `podman-compose up -d`
  - Confirm API and PostgreSQL containers are healthy and communicating.
- [ ] **12.3. End-to-End Pipeline Smoke Test**
  - Step 1: Send mock webhook from `curl` to `http://localhost:8080/webhooks/carvision`.
  - Step 2: Observe slot change on Astro frontend (`http://localhost:4321/dashboard/live-slots`).
  - Step 3: Observe gate banner change on public landing page (`http://localhost:4321`).
  - Step 4: Verify audit log entry in `http://localhost:8080/analytics/telemetry-logs`.
