# Product Requirement Document (PRD)
# GoParkir Backend Gateway & Service (Golang)

* **System Name**: GoParkir Campus CV Monitoring & Smart Parking Guidance  
* **Language & Runtime**: Golang (Go 1.22+)  
* **Endpoint Pattern**: **Clean Unversioned REST & WebSocket** (Strictly NO `/api/v1` prefix)  
* **Frontend Consumer**: Astro + Tailwind CSS Web Client (`Embeded-playground/www`)  
* **Vision Service**: Python FastAPI + YOLO (`CarVision` Port 8000)  
* **Container Runtime**: **Podman** (OCI-compliant, Rootless Containerization with `Containerfile`)  
* **Document Status**: Production Specification  

---

## 1. System Architecture & Communication Flow

The GoParkir platform consists of three distributed subsystems operating asynchronously in real time:

```mermaid
flowchart TD
    subgraph EdgeVision["Vision Subsystem (Python)"]
        Cam["CCTV Camera (24-30 FPS)"] --> PyCV["CarVision Microservice (:8000)"]
    end

    subgraph GoBackend["Backend Core & Gateway (Golang :8080) - NO API VERSIONING"]
        WH["Webhook Ingestion (/webhooks/carvision)"]
        WSHub["WebSocket Hub (/ws/live-slots)"]
        AuthMux["Auth & RBAC Middleware"]
        GuideEngine["Driver Guidance Engine"]
        AnalyticsEngine["Analytics Aggregator"]
        SlotMux["Slot & Override Service"]
        DB[("PostgreSQL / SQLite Storage")]
        
        WH -->|"Verify HMAC-SHA256"| SlotMux
        SlotMux --> DB
        SlotMux -->|"Publish Event"| WSHub
        GuideEngine <--> DB
        AnalyticsEngine <--> DB
    end

    subgraph AstroFE["Frontend Website (Astro + Tailwind CSS :4321)"]
        DriverUI["Driver Portal & Gate Display (/index)"]
        LiveUI["Live Bays Management (/dashboard/live-slots)"]
        AnalyticsUI["Traffic & Duration Analytics (/dashboard/analytics)"]
        AdminUI["User Settings & Accounts (/dashboard/settings)"]
    end

    PyCV -->|"POST /webhooks/carvision (Payload + HMAC)"| WH
    SlotMux <-->|"Proxy Polygons & Health"| PyCV

    WSHub -.->|"WS Push: SLOT_STATE_CHANGED (JSON)"| DriverUI
    WSHub -.->|"WS Push: SLOT_STATE_CHANGED (JSON)"| LiveUI
    DriverUI <-->|"GET /public/guidance"| GuideEngine
    LiveUI <-->|"REST CRUD /slots"| SlotMux
    AnalyticsUI <-->|"REST /analytics/*"| AnalyticsEngine
    AdminUI <-->|"REST /auth/* & /admin/*"| AuthMux
```

---

## 2. Entity-Relationship Diagram (ERD)

The relational schema stores operational state, administrative staff credentials, parking session history, telemetry audit logs, and dynamic system configurations:

```mermaid
erDiagram
    USERS ||--o{ AUDIT_LOGS : performs
    PARKING_SLOTS ||--o{ PARKING_SESSIONS : records
    PARKING_SLOTS ||--o{ SLOT_OVERRIDES : maintains

    USERS {
        string id PK "UUID"
        string name "Full Name"
        string email UK "Campus Email"
        string password_hash "Bcrypt Hash (Cost 12)"
        string role "Super Administrator / Operator / Auditor"
        string status "active / inactive"
        string avatar_initials "SA"
        timestamp last_active_at
        timestamp created_at
        timestamp updated_at
    }

    PARKING_SLOTS {
        string id PK "Slot_1 through Slot_15"
        string name "Slot 01"
        string sector "Baris Depan / Tengah / Belakang"
        string status "available / occupied / reserved / maintenance"
        boolean is_occupied "Real camera ground contact flag"
        float confidence "YOLO detection confidence 0.00-1.00"
        string ground_point "Tire contact point [x, y]"
        jsonb polygon "4-Point Quadrilateral Coordinates"
        boolean state_locked "Manual operator lock flag"
        string notes "Booth / Maintenance remarks"
        int distance_weight "Proximity weight to Main Lobby (1-3)"
        timestamp updated_at
    }

    PARKING_SESSIONS {
        bigint id PK "Auto Increment"
        string slot_id FK "Slot Identifier"
        string vehicle_plate "License Plate (e.g., B 1409 UMN)"
        string sector "Sector Name"
        timestamp entered_at "Arrival Timestamp"
        timestamp exited_at "Departure Timestamp"
        int duration_minutes "Total Duration in Minutes"
        string status "Entered / Parked / Departed"
    }

    TELEMETRY_LOGS {
        bigint id PK "Auto Increment"
        timestamp recorded_at "Log Timestamp"
        string location "Location (e.g., Main Hall Front Row)"
        string occupancy_label "80% (4/5)"
        string status "Smooth / Peak / Controlled"
        string recommendation "System action recommendation"
        timestamp created_at
    }

    SYSTEM_SETTINGS {
        string key PK "Configuration Key (e.g., carvision_url)"
        text value "Configuration Value"
        timestamp updated_at
    }
```

---

## 3. Workflows & Interaction Diagrams

### 3.1. Real-Time Camera Detection to Browser Pipeline (Sequence Diagram)

```mermaid
sequenceDiagram
    autonumber
    actor Driver as Driver / Gate Display
    participant FE as Astro Frontend (Browser)
    participant Go as Golang Backend Gateway
    participant DB as Relational Database
    participant Py as CarVision (Python YOLO)

    Py->>Go: POST /webhooks/carvision (X-Webhook-Signature, slot_state_changed)
    activate Go
    Go->>Go: Validate HMAC-SHA256 Signature (Constant-Time Compare)
    alt Invalid Signature
        Go-->>Py: 401 Unauthorized (Invalid Webhook Signature)
    else Valid Signature
        Go->>DB: Query slot_id (Check state_locked)
        alt state_locked == true
            Go->>Go: Ignore AI update (Slot is manually reserved/locked)
        else state_locked == false
            Go->>DB: UPDATE parking_slots (status, is_occupied, confidence, ground_point)
            Go->>DB: INSERT / UPDATE parking_sessions (record vehicle stay duration)
            Go->>Go: Recalculate Nearest Driver Recommendation
            Go->>FE: WebSocket Broadcast Event "SLOT_STATE_CHANGED"
        end
        Go-->>Py: 200 OK (Telemetry Ingested & Processed)
    end
    deactivate Go

    FE->>FE: Update DOM (Slot Badge, SVG Animation, Gate Display Banner)
    FE-->>Driver: Immediate UI Refresh without Page Reload
```

### 3.2. Parking Slot State Machine Lifecycle

```mermaid
stateDiagram-v2
    [*] --> Available : System Initialization
    
    Available --> Occupied : Vehicle Arrives (AI detects tire contact point inside polygon)
    Occupied --> Available : Vehicle Departs (AI detects vacant slot across K consecutive frames)
    
    Available --> Reserved : Operator Manual Override (Campus Booth / VIP Event)
    Occupied --> Reserved : Operator Manual Override
    Reserved --> Available : Operator Unlocks Slot
    
    Available --> Maintenance : Sensor Malfunction / Surface Repainting
    Occupied --> Maintenance : Damage Report
    Maintenance --> Available : Repairs Completed (Unlock)
```

### 3.3. Driver Guidance Recommendation Algorithm (Decision Flow)

```mermaid
flowchart TD
    Start(["Driver Arrives at Main Gate"]) --> QCheck{"Are there slots where status == 'available' AND is_occupied == false AND state_locked == false?"}
    
    QCheck -- "No (0 Slots Available)" --> FullState["Set Gate Display: 'AREA PENUH (ANTRE)' (Red Banner)<br>Guidance: 'Main Hall parking lot is full. Please proceed to Building B overflow parking.'"]
    
    QCheck -- "Yes (Slots Available)" --> SortCandidates["Sort Candidate Slots by Proximity to Lobby:<br>1. Baris Depan (Slots 01-05, Weight 1)<br>2. Baris Tengah (Slots 06-10, Weight 2)<br>3. Baris Belakang (Slots 11-15, Weight 3)"]
    
    SortCandidates --> PickBest["Select Top Candidate (e.g., Slot 02)"]
    PickBest --> AvailableState["Set Gate Display: 'SILAKAN MASUK' (Green Banner)<br>Guidance: 'Proceed to Slot 02'<br>Details: 'Closest to the Main Hall lobby entrance.'"]
    
    FullState --> Output(["Push via REST /public/guidance & WebSocket /ws/live-slots"])
    AvailableState --> Output
```

---

## 4. API Contract & JSON Standardization (Unversioned / Clean Routes)

> **Core Architectural Rules**:
> 1. **Clean Routes (Strictly NO API Versioning)**: No `/api/v1/` prefix on any endpoint.
> 2. **Standard Unified JSON Envelope**: Every HTTP response (success or failure) MUST be enclosed within a standardized JSON wrapper containing `request_id`, `status_code`, `status`, `message`, `data`, `error`, and `meta`.
> 3. **Distributed Tracing Header**: The server propagates and emits an `X-Request-ID` header matching the `request_id` in the JSON response body.

---

### 4.1. Global Standard JSON Envelope

#### Golang Struct Definition
```go
// ResponseEnvelope defines the unified JSON contract across all GoParkir HTTP endpoints
type ResponseEnvelope[T any] struct {
    RequestID  string        `json:"request_id"`  // Unique trace ID UUID v4 (alias id_req)
    StatusCode int           `json:"status_code"` // Numeric HTTP status code (200, 201, 400, 401, etc.)
    Status     string        `json:"status"`      // "success" or "error"
    Message    string        `json:"message"`     // Human-readable summary message
    Data       *T            `json:"data"`        // Typed payload on success (null on error)
    Error      *ErrorDetail  `json:"error"`       // Error details on failure (null on success)
    Meta       ResponseMeta  `json:"meta"`        // Server execution metadata and pagination
}

type ErrorDetail struct {
    Code             string            `json:"code"`                        // Domain error code (e.g., "AUTH_UNAUTHORIZED")
    Details          string            `json:"details"`                     // Detailed technical error explanation
    ValidationErrors []ValidationError `json:"validation_errors,omitempty"` // Per-field validation failures (HTTP 422)
}

type ValidationError struct {
    Field   string `json:"field"`   // Input field name (e.g., "email")
    Rule    string `json:"rule"`    // Violated rule (e.g., "required,email")
    Message string `json:"message"` // User-friendly error message
}

type ResponseMeta struct {
    Timestamp  string      `json:"timestamp"`            // ISO 8601 UTC
    LatencyMs  float64     `json:"latency_ms"`           // Server processing duration in milliseconds
    Pagination *Pagination `json:"pagination,omitempty"` // Included in paginated collection responses
}

type Pagination struct {
    CurrentPage int `json:"current_page"`
    PerPage     int `json:"per_page"`
    TotalItems  int `json:"total_items"`
    TotalPages  int `json:"total_pages"`
}
```

#### Standard Success Envelope Example (HTTP 200 OK)
```json
{
  "request_id": "req-9f8e7d6c-5b4a-3210-fedc-ba9876543210",
  "status_code": 200,
  "status": "success",
  "message": "Parking slot data successfully retrieved",
  "data": { ... },
  "error": null,
  "meta": {
    "timestamp": "2026-11-23T18:50:00Z",
    "latency_ms": 1.45
  }
}
```

#### Standard Unauthorized Envelope Example (HTTP 401 Unauthorized)
```json
{
  "request_id": "req-8a7b6c5d-4e3f-2109-abcd-ef0123456789",
  "status_code": 401,
  "status": "error",
  "message": "Access denied: Authentication token is missing, invalid, or expired",
  "data": null,
  "error": {
    "code": "AUTH_TOKEN_EXPIRED",
    "details": "JWT signature verification failed: token has expired",
    "validation_errors": []
  },
  "meta": {
    "timestamp": "2026-11-23T18:50:00Z",
    "latency_ms": 0.82
  }
}
```

#### Standard Validation Error Envelope Example (HTTP 422 Unprocessable Entity)
```json
{
  "request_id": "req-7b6a5c4d-3e2f-1098-bcde-fa9876543210",
  "status_code": 422,
  "status": "error",
  "message": "Request payload validation failed",
  "data": null,
  "error": {
    "code": "VALIDATION_FAILED",
    "details": "One or more input fields failed validation constraints",
    "validation_errors": [
      {
        "field": "email",
        "rule": "required,email",
        "message": "Email must be a valid campus email address"
      },
      {
        "field": "password",
        "rule": "min=8",
        "message": "Password must be at least 8 characters long"
      }
    ]
  },
  "meta": {
    "timestamp": "2026-11-23T18:50:00Z",
    "latency_ms": 1.10
  }
}
```

---

### 4.2. Authentication & Administration Endpoints (`/auth` & `/admin`)

#### 1. Administrator Login
* **Method & Path**: `POST /auth/login`
* **Headers**: `Content-Type: application/json`, `X-Request-ID: <optional-uuid>`
* **Request Body**:
  ```json
  {
    "email": "admin@goparkir.ac.id",
    "password": "admin123"
  }
  ```
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-01h8x9p3qj4r7s8t9v0w1x2y3z",
    "status_code": 200,
    "status": "success",
    "message": "Authentication successful",
    "data": {
      "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
      "token_type": "Bearer",
      "expires_in": 86400,
      "user": {
        "id": "u-admin-01",
        "name": "Super Admin",
        "email": "admin@goparkir.ac.id",
        "role": "Super Administrator",
        "status": "active",
        "last_active": "2026-11-23T18:50:00Z"
      }
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:00Z",
      "latency_ms": 42.15
    }
  }
  ```
* **Response 401 Unauthorized**:
  ```json
  {
    "request_id": "req-01h8x9p3qj4r7s8t9v0w1x2y3z",
    "status_code": 401,
    "status": "error",
    "message": "Invalid email or password",
    "data": null,
    "error": {
      "code": "AUTH_INVALID_CREDENTIALS",
      "details": "Password mismatch for provided email address",
      "validation_errors": []
    },
    "meta": {
      "timestamp": "2026-11-23T18:50:00Z",
      "latency_ms": 41.80
    }
  }
  ```

#### 2. Get Current Authenticated Profile
* **Method & Path**: `GET /auth/me`
* **Headers**: `Authorization: Bearer <token>`
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-02h8x9p3qj4r7s8t9v0w1x2y3a",
    "status_code": 200,
    "status": "success",
    "message": "User profile successfully retrieved",
    "data": {
      "id": "u-admin-01",
      "name": "Super Admin",
      "email": "admin@goparkir.ac.id",
      "role": "Super Administrator",
      "status": "active",
      "created_at": "2026-01-10T08:00:00Z",
      "last_active": "2026-11-23T18:50:00Z"
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:01Z",
      "latency_ms": 1.20
    }
  }
  ```

#### 3. Update Current Profile
* **Method & Path**: `PUT /auth/me`
* **Headers**: `Authorization: Bearer <token>`, `Content-Type: application/json`
* **Request Body**:
  ```json
  {
    "name": "Super Admin Updated",
    "email": "admin@goparkir.ac.id"
  }
  ```
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-03h8x9p3qj4r7s8t9v0w1x2y3b",
    "status_code": 200,
    "status": "success",
    "message": "Profile updated successfully",
    "data": {
      "id": "u-admin-01",
      "name": "Super Admin Updated",
      "email": "admin@goparkir.ac.id",
      "role": "Super Administrator",
      "updated_at": "2026-11-23T18:50:05Z"
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:05Z",
      "latency_ms": 3.40
    }
  }
  ```

#### 4. List All Administrative Accounts
* **Method & Path**: `GET /admin/users`
* **Headers**: `Authorization: Bearer <token>` [Role: Super Administrator]
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-04h8x9p3qj4r7s8t9v0w1x2y3c",
    "status_code": 200,
    "status": "success",
    "message": "Administrator account list loaded",
    "data": [
      {
        "id": "u-01",
        "name": "Super Admin",
        "email": "admin@goparkir.ac.id",
        "role": "Super Administrator",
        "status": "active",
        "last_active": "Just now"
      },
      {
        "id": "u-02",
        "name": "Budi Santoso",
        "email": "budi.satpam@goparkir.ac.id",
        "role": "Operator Lapangan",
        "status": "active",
        "last_active": "2 hours ago"
      },
      {
        "id": "u-03",
        "name": "Siti Rahma",
        "email": "siti.sarpras@goparkir.ac.id",
        "role": "Auditor Sarpras",
        "status": "inactive",
        "last_active": "Yesterday"
      }
    ],
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:10Z",
      "latency_ms": 2.10,
      "pagination": {
        "current_page": 1,
        "per_page": 10,
        "total_items": 3,
        "total_pages": 1
      }
    }
  }
  ```

#### 5. Create Administrator Account
* **Method & Path**: `POST /admin/users`
* **Headers**: `Authorization: Bearer <token>`, `Content-Type: application/json` [Role: Super Administrator]
* **Request Body**:
  ```json
  {
    "name": "Ahmad Fauzi",
    "email": "ahmad.operator@goparkir.ac.id",
    "password": "Password123!",
    "role": "Operator Lapangan"
  }
  ```
* **Response 201 Created**:
  ```json
  {
    "request_id": "req-05h8x9p3qj4r7s8t9v0w1x2y3d",
    "status_code": 201,
    "status": "success",
    "message": "New administrator account created",
    "data": {
      "id": "u-04",
      "name": "Ahmad Fauzi",
      "email": "ahmad.operator@goparkir.ac.id",
      "role": "Operator Lapangan",
      "status": "active",
      "created_at": "2026-11-23T18:50:15Z"
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:15Z",
      "latency_ms": 44.50
    }
  }
  ```
* **Response 409 Conflict**:
  ```json
  {
    "request_id": "req-05h8x9p3qj4r7s8t9v0w1x2y3d",
    "status_code": 409,
    "status": "error",
    "message": "Creation failed: Email already registered",
    "data": null,
    "error": {
      "code": "USER_EMAIL_ALREADY_EXISTS",
      "details": "The email address ahmad.operator@goparkir.ac.id is already assigned to an existing user",
      "validation_errors": []
    },
    "meta": {
      "timestamp": "2026-11-23T18:50:15Z",
      "latency_ms": 1.30
    }
  }
  ```

#### 6. Delete Administrator Account
* **Method & Path**: `DELETE /admin/users/:id`
* **Headers**: `Authorization: Bearer <token>` [Role: Super Administrator]
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-06h8x9p3qj4r7s8t9v0w1x2y3e",
    "status_code": 200,
    "status": "success",
    "message": "Administrator account removed",
    "data": {
      "deleted_user_id": "u-04"
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:20Z",
      "latency_ms": 3.80
    }
  }
  ```

---

### 4.3. Public Driver Services (`/public`) - Unauthenticated

#### 1. Real-Time Driver Guidance & Gate Display
* **Method & Path**: `GET /public/guidance`
* **Description**: Consumed by physical LED Variable Message Signs (VMS) at the entrance gate and the `UserRecommendation.astro` component on the landing page.
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-10h8x9p3qj4r7s8t9v0w1x2y3f",
    "status_code": 200,
    "status": "success",
    "message": "Driver guidance recommendation calculated",
    "data": {
      "gate_display": {
        "status": "SILAKAN MASUK",
        "status_color": "green",
        "sub_text": "Kapasitas Parkir Tersedia",
        "is_full": false
      },
      "recommendation": {
        "slot_id": "Slot_2",
        "slot_name": "Slot 02",
        "sector": "Baris Depan",
        "distance_weight": 1,
        "primary_instruction": "Silakan Menuju ke Slot 2",
        "secondary_instruction": "Paling dekat dengan akses pintu masuk lobby Main Hall.",
        "badge_label": "Direkomendasikan Sistem"
      },
      "capacity": {
        "total_slots": 15,
        "available_slots": 6,
        "occupied_slots": 7,
        "reserved_slots": 1,
        "maintenance_slots": 1,
        "occupancy_rate_percent": 46.67
      }
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:25Z",
      "latency_ms": 0.85
    }
  }
  ```

#### 2. Public Interactive Slot Cards
* **Method & Path**: `GET /public/slots`
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-11h8x9p3qj4r7s8t9v0w1x2y3g",
    "status_code": 200,
    "status": "success",
    "message": "Homepage interactive slot cards loaded",
    "data": [
      {
        "id": "Slot_1",
        "name": "Slot 01",
        "sector": "Baris Depan",
        "status": "occupied",
        "status_label": "TERISI",
        "car_plate": "B 1409 UMN",
        "duration": "1j 15m",
        "is_recommended": false
      },
      {
        "id": "Slot_2",
        "name": "Slot 02",
        "sector": "Baris Depan",
        "status": "available",
        "status_label": "TERSEDIA",
        "car_plate": null,
        "duration": null,
        "is_recommended": true
      },
      {
        "id": "Slot_3",
        "name": "Slot 03",
        "sector": "Baris Depan",
        "status": "reserved",
        "status_label": "BOOTH",
        "car_plate": null,
        "duration": null,
        "is_recommended": false
      },
      {
        "id": "Slot_4",
        "name": "Slot 04",
        "sector": "Baris Depan",
        "status": "occupied",
        "status_label": "TERISI",
        "car_plate": "D 8892 ABC",
        "duration": "45m",
        "is_recommended": false
      }
    ],
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:26Z",
      "latency_ms": 1.15
    }
  }
  ```

---

### 4.4. Live Bays Management & Slot Overrides (`/slots`) - Authenticated

#### 1. Retrieve All 15 Parking Slots
* **Method & Path**: `GET /slots`
* **Headers**: `Authorization: Bearer <token>`
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-20h8x9p3qj4r7s8t9v0w1x2y3h",
    "status_code": 200,
    "status": "success",
    "message": "All 15 campus parking slots loaded",
    "data": [
      {
        "id": "Slot_1",
        "name": "Slot 01",
        "sector": "Baris Depan",
        "status": "occupied",
        "is_occupied": true,
        "confidence": 0.94,
        "ground_point": [642, 810],
        "polygon": [[520, 750], [764, 750], [780, 870], [504, 870]],
        "state_locked": false,
        "notes": "",
        "distance_weight": 1,
        "last_updated": "2026-11-23T18:49:12Z"
      },
      {
        "id": "Slot_2",
        "name": "Slot 02",
        "sector": "Baris Depan",
        "status": "available",
        "is_occupied": false,
        "confidence": 0.00,
        "ground_point": null,
        "polygon": [[770, 750], [1014, 750], [1030, 870], [754, 870]],
        "state_locked": false,
        "notes": "",
        "distance_weight": 1,
        "last_updated": "2026-11-23T18:48:00Z"
      },
      {
        "id": "Slot_3",
        "name": "Slot 03",
        "sector": "Baris Depan",
        "status": "reserved",
        "is_occupied": false,
        "confidence": 0.00,
        "ground_point": [1458, 483],
        "polygon": [[1020, 750], [1264, 750], [1280, 870], [1004, 870]],
        "state_locked": true,
        "notes": "Booth Bazar Dies Natalis BEM",
        "distance_weight": 1,
        "last_updated": "2026-11-23T17:30:00Z"
      },
      {
        "id": "Slot_10",
        "name": "Slot 10",
        "sector": "Baris Tengah",
        "status": "maintenance",
        "is_occupied": false,
        "confidence": 0.00,
        "ground_point": [1340, 540],
        "polygon": [[1270, 600], [1514, 600], [1530, 720], [1254, 720]],
        "state_locked": true,
        "notes": "Perbaikan Sensor Kontak Roda",
        "distance_weight": 2,
        "last_updated": "2026-11-23T16:00:00Z"
      }
    ],
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:30Z",
      "latency_ms": 1.70,
      "pagination": {
        "current_page": 1,
        "per_page": 15,
        "total_items": 15,
        "total_pages": 1
      }
    }
  }
  ```

#### 2. Manual Slot Status Override & Lock
* **Method & Path**: `PATCH /slots/:id/override`
* **Headers**: `Authorization: Bearer <token>`, `Content-Type: application/json`
* **Request Body**:
  ```json
  {
    "status": "reserved",
    "notes": "Booth Bazar Dies Natalis BEM",
    "state_locked": true
  }
  ```
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-21h8x9p3qj4r7s8t9v0w1x2y3i",
    "status_code": 200,
    "status": "success",
    "message": "Parking slot status updated and locked against AI detection",
    "data": {
      "id": "Slot_3",
      "name": "Slot 03",
      "sector": "Baris Depan",
      "status": "reserved",
      "state_locked": true,
      "notes": "Booth Bazar Dies Natalis BEM",
      "updated_by": "u-admin-01",
      "updated_at": "2026-11-23T18:50:35Z"
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:35Z",
      "latency_ms": 2.90
    }
  }
  ```

#### 3. Reset Baseline Parking Slots
* **Method & Path**: `POST /slots/reset`
* **Headers**: `Authorization: Bearer <token>` [Role: Super Administrator]
* **Request Body**: `{}`
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-22h8x9p3qj4r7s8t9v0w1x2y3j",
    "status_code": 200,
    "status": "success",
    "message": "All parking slots reset to default campus baseline",
    "data": {
      "reset_slots_count": 15,
      "unlocked_slots_count": 3,
      "reset_at": "2026-11-23T18:50:40Z"
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:40Z",
      "latency_ms": 5.80
    }
  }
  ```

---

### 4.5. Webhook Ingestion from CarVision (`/webhooks`)

* **Method & Path**: `POST /webhooks/carvision`
* **Headers**:
  * `Content-Type: application/json`
  * `X-Webhook-Signature: sha256=d5b94f1c7e...` (HMAC-SHA256 signature generated over the raw body with `WEBHOOK_SECRET`)
* **Request Body (Emitted from Python Microservice)**:
  ```json
  {
    "timestamp": "2026-11-23T18:50:45Z",
    "summary": {
      "total_slots": 15,
      "occupied_slots": 9,
      "empty_slots": 6
    },
    "changed_slots": [
      {
        "slot_id": "Slot_1",
        "previous_is_occupied": false,
        "is_occupied": true,
        "confidence": 0.94,
        "ground_point": [642, 810]
      }
    ]
  }
  ```
* **Response 200 OK (Processed)**:
  ```json
  {
    "request_id": "req-30h8x9p3qj4r7s8t9v0w1x2y3k",
    "status_code": 200,
    "status": "success",
    "message": "CarVision telemetry event processed and synchronized",
    "data": {
      "processed_slots_count": 1,
      "ignored_locked_slots_count": 0,
      "broadcasted_websocket_clients": 12,
      "new_gate_status": "SILAKAN MASUK"
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:45Z",
      "latency_ms": 3.10
    }
  }
  ```
* **Response 401 Unauthorized (Signature Mismatch)**:
  ```json
  {
    "request_id": "req-30h8x9p3qj4r7s8t9v0w1x2y3k",
    "status_code": 401,
    "status": "error",
    "message": "Webhook integrity validation failed: Invalid HMAC signature",
    "data": null,
    "error": {
      "code": "WEBHOOK_INVALID_SIGNATURE",
      "details": "HMAC-SHA256 signature verification failed via subtle.ConstantTimeCompare",
      "validation_errors": []
    },
    "meta": {
      "timestamp": "2026-11-23T18:50:45Z",
      "latency_ms": 0.45
    }
  }
  ```

---

### 4.6. Real-Time WebSocket Service (`/ws`)

* **Endpoint**: `GET /ws/live-slots`
* **Protocol**: RFC 6455 WebSocket Handshake
* **Optional Query Param**: `?token=<jwt_token>` (for privileged operator actions; public read connection requires no token)
* **Broadcast Message Frame (Server -> Client)**:
  ```json
  {
    "event": "SLOT_STATE_CHANGED",
    "request_id": "ws-evt-40h8x9p3qj4r7s8t9v0w1x2y3l",
    "timestamp": "2026-11-23T18:50:46Z",
    "data": {
      "slot": {
        "id": "Slot_1",
        "name": "Slot 01",
        "sector": "Baris Depan",
        "status": "occupied",
        "is_occupied": true,
        "confidence": 0.94,
        "ground_point": [642, 810],
        "state_locked": false,
        "notes": ""
      },
      "guidance": {
        "gate_status": "SILAKAN MASUK",
        "gate_color": "green",
        "recommended_slot": "Slot_2",
        "available_count": 5
      }
    }
  }
  ```
* **Client Heartbeat Ping Frame (Client -> Server)**:
  ```json
  {
    "action": "PING",
    "timestamp": "2026-11-23T18:50:50Z"
  }
  ```
* **Server Heartbeat Pong Frame (Server -> Client)**:
  ```json
  {
    "event": "PONG",
    "request_id": "ws-pong-01h8x9",
    "timestamp": "2026-11-23T18:50:50Z"
  }
  ```

---

### 4.7. Analytics & Operational Telemetry (`/analytics`)

#### 1. KPI Summary Cards
* **Method & Path**: `GET /analytics/summary?period=today`
* **Headers**: `Authorization: Bearer <token>`
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-50h8x9p3qj4r7s8t9v0w1x2y3m",
    "status_code": 200,
    "status": "success",
    "message": "Parking analytics summary metrics calculated",
    "data": {
      "period": "today",
      "total_vehicles_served": 482,
      "peak_occupancy_rate_percent": 93.3,
      "peak_hour": "11:00 - 12:00",
      "average_duration_minutes": 84,
      "turnover_ratio": 32.1,
      "current_occupancy_percent": 60.0
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:50:55Z",
      "latency_ms": 2.40
    }
  }
  ```

#### 2. Hourly Traffic Inflow & Outflow Trends
* **Method & Path**: `GET /analytics/hourly-traffic?period=today`
* **Headers**: `Authorization: Bearer <token>`
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-51h8x9p3qj4r7s8t9v0w1x2y3n",
    "status_code": 200,
    "status": "success",
    "message": "Hourly parking traffic series loaded",
    "data": [
      { "hour": "07:00", "capacity_percent": 30, "vehicles_count": 4, "inflow": 4, "outflow": 0, "net_flow": 4, "is_peak": false },
      { "hour": "08:00", "capacity_percent": 65, "vehicles_count": 9, "inflow": 7, "outflow": 2, "net_flow": 5, "is_peak": false },
      { "hour": "09:00", "capacity_percent": 80, "vehicles_count": 12, "inflow": 5, "outflow": 2, "net_flow": 3, "is_peak": false },
      { "hour": "10:00", "capacity_percent": 85, "vehicles_count": 13, "inflow": 4, "outflow": 3, "net_flow": 1, "is_peak": false },
      { "hour": "11:00", "capacity_percent": 95, "vehicles_count": 14, "inflow": 6, "outflow": 5, "net_flow": 1, "is_peak": true },
      { "hour": "12:00", "capacity_percent": 90, "vehicles_count": 13, "inflow": 3, "outflow": 4, "net_flow": -1, "is_peak": true },
      { "hour": "13:00", "capacity_percent": 75, "vehicles_count": 11, "inflow": 2, "outflow": 4, "net_flow": -2, "is_peak": false },
      { "hour": "14:00", "capacity_percent": 70, "vehicles_count": 10, "inflow": 3, "outflow": 4, "net_flow": -1, "is_peak": false },
      { "hour": "15:00", "capacity_percent": 60, "vehicles_count": 9, "inflow": 2, "outflow": 3, "net_flow": -1, "is_peak": false },
      { "hour": "16:00", "capacity_percent": 45, "vehicles_count": 6, "inflow": 1, "outflow": 4, "net_flow": -3, "is_peak": false },
      { "hour": "17:00", "capacity_percent": 25, "vehicles_count": 3, "inflow": 0, "outflow": 3, "net_flow": -3, "is_peak": false }
    ],
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:51:00Z",
      "latency_ms": 3.10
    }
  }
  ```

#### 3. Parking Duration Distribution
* **Method & Path**: `GET /analytics/duration-distribution`
* **Headers**: `Authorization: Bearer <token>`
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-52h8x9p3qj4r7s8t9v0w1x2y3o",
    "status_code": 200,
    "status": "success",
    "message": "Parking duration histogram distribution loaded",
    "data": {
      "buckets": [
        { "label": "< 30 Minutes", "percentage": 18, "count": 87 },
        { "label": "1 - 2 Hours", "percentage": 42, "count": 202 },
        { "label": "2 - 4 Hours", "percentage": 28, "count": 135 },
        { "label": "> 4 Hours", "percentage": 12, "count": 58 }
      ],
      "average_wait_time_seconds": 18.5
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:51:05Z",
      "latency_ms": 1.95
    }
  }
  ```

#### 4. Operational Telemetry Audit Logs
* **Method & Path**: `GET /analytics/telemetry-logs?page=1&per_page=10`
* **Headers**: `Authorization: Bearer <token>`
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-53h8x9p3qj4r7s8t9v0w1x2y3p",
    "status_code": 200,
    "status": "success",
    "message": "Telemetry audit logs loaded",
    "data": [
      {
        "id": 1092,
        "time": "14:22:10",
        "location": "Main Hall (Baris Depan)",
        "occupancy_rate": "80% (4/5)",
        "status": "Peak",
        "recommendation": "Divert traffic to Middle Row",
        "recorded_at": "2026-11-23T14:22:10Z"
      },
      {
        "id": 1091,
        "time": "14:15:02",
        "location": "Main Hall (Baris Tengah)",
        "occupancy_rate": "40% (2/5)",
        "status": "Smooth",
        "recommendation": "Capacity Optimal",
        "recorded_at": "2026-11-23T14:15:02Z"
      }
    ],
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:51:10Z",
      "latency_ms": 2.50,
      "pagination": {
        "current_page": 1,
        "per_page": 10,
        "total_items": 124,
        "total_pages": 13
      }
    }
  }
  ```

---

### 4.8. Microservice Integration Settings (`/settings`)

#### 1. Get Microservice Settings
* **Method & Path**: `GET /settings/microservices`
* **Headers**: `Authorization: Bearer <token>` [Role: Super Administrator]
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-60h8x9p3qj4r7s8t9v0w1x2y3q",
    "status_code": 200,
    "status": "success",
    "message": "Microservice configuration loaded",
    "data": {
      "carvision_base_url": "http://localhost:8000",
      "go_backend_base_url": "http://localhost:8080",
      "model_weights": "yolo26m.pt",
      "temporal_buffer_size": 15,
      "detection_confidence_threshold": 0.50,
      "webhook_secret_set": true
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:51:15Z",
      "latency_ms": 1.10
    }
  }
  ```

#### 2. Update Microservice Settings
* **Method & Path**: `PUT /settings/microservices`
* **Headers**: `Authorization: Bearer <token>`, `Content-Type: application/json` [Role: Super Administrator]
* **Request Body**:
  ```json
  {
    "carvision_base_url": "http://localhost:8000",
    "go_backend_base_url": "http://localhost:8080",
    "model_weights": "yolo26m.pt",
    "temporal_buffer_size": 15,
    "detection_confidence_threshold": 0.55
  }
  ```
* **Response 200 OK**:
  ```json
  {
    "request_id": "req-61h8x9p3qj4r7s8t9v0w1x2y3r",
    "status_code": 200,
    "status": "success",
    "message": "Microservice configuration updated",
    "data": {
      "carvision_base_url": "http://localhost:8000",
      "go_backend_base_url": "http://localhost:8080",
      "model_weights": "yolo26m.pt",
      "temporal_buffer_size": 15,
      "detection_confidence_threshold": 0.55,
      "updated_at": "2026-11-23T18:51:20Z"
    },
    "error": null,
    "meta": {
      "timestamp": "2026-11-23T18:51:20Z",
      "latency_ms": 3.70
    }
  }
  ```

---

## 5. Security Architecture

### 5.1. Tiered Authentication & RBAC
1. **Password Hashing**: **Bcrypt** with cost factor 12 (`golang.org/x/crypto/bcrypt`).
2. **Stateless JWT**:
   * Signed with HMAC-SHA256 (`HS256`) using a cryptographically secure 256-bit secret loaded from environment variable (`JWT_SECRET`).
   * Token lifespan limited to 24 hours.
3. **Role-Based Access Control (RBAC)**:
   * `Super Administrator`: Unrestricted access (User management, Microservice configuration, Manual overrides, Database reset).
   * `Operator Lapangan`: Operational monitoring, slot override, maintenance logging. Read-only on staff accounts and microservice connection URLs.
   * `Auditor Sarpras`: Read-only access to overview dashboards, traffic analytics, and telemetry audit tables.

### 5.2. Webhook Integrity & Anti-Replay Security
Protects `/webhooks/carvision` against spoofing and event injection:
1. **Shared Secret**: Coordinated between Python `CarVision` and Go Gateway via `WEBHOOK_SECRET`.
2. **Signature Verification**: Evaluates `HMAC-SHA256(secret, raw_payload)` matching header `X-Webhook-Signature`.
3. **Constant-Time Comparison**: Employs `crypto/subtle.ConstantTimeCompare` to eradicate timing side-channel attacks.
4. **Replay Window Enforcement**: Rejects incoming requests whose payload timestamp diverges from server time by $> 30\text{ seconds}$.

### 5.3. Network Protection & Input Sanitization
1. **Token Bucket Rate Limiting**:
   * Public endpoints (`/public/*`): 60 requests/minute per client IP.
   * Login endpoint (`/auth/login`): 5 failed attempts per 5 minutes per IP (anti brute-force).
2. **Strict CORS**:
   * Explicitly restricts allowed origins to registered frontend domains (default: `http://localhost:4321` and production domains).
   * Prohibits `Access-Control-Allow-Origin: *` on credentialed paths.
3. **HTTP Security Headers**:
   * `X-Content-Type-Options: nosniff`
   * `X-Frame-Options: DENY`
   * `X-XSS-Protection: 1; mode=block`
   * `Strict-Transport-Security: max-age=31536000; includeSubDomains` (when on TLS)
4. **Parameterized SQL Queries**: All queries execute via prepared statements; zero raw SQL string concatenation.

---

## 6. Comprehensive Golang Testing Strategy

Testing is conducted using modern Go standards (`testing.T`, `testing.B`, `testify`, and `go.uber.org/goleak`).

### 6.1. Best Case (Happy Path Unit & Integration Tests)
* **Auth**: Valid email and password produce HTTP 200, valid JWT token, and correct user role claims.
* **Guidance Engine**: When Slot 1 is occupied and Slot 2 is vacant, returns `Slot 2` (Front row, lowest distance weight). When $\ge 1$ slot is available, sets gate banner to `"SILAKAN MASUK"` (Green).
* **Webhook Processing**: Valid payload and valid HMAC signature update the slot in DB, record session start, and dispatch WebSocket frame within $< 5\text{ ms}$.

### 6.2. Worst Case & Edge Case Testing
* **Degenerate Inputs**:
  * Malformed email syntax, empty password, or huge Unicode payloads (buffer overflow protection).
  * Truncated/corrupted JSON payloads return HTTP 400 Bad Request with zero server panic.
* **Token Tampering & Expiry**:
  * Expired JWT returns 401 Unauthorized.
  * Tampered HMAC signature returns 401 Unauthorized.
  * Unauthorized role (e.g., Operator attempting `POST /admin/users`) returns 403 Forbidden.
* **Capacity Extremes**:
  * All 15 slots occupied: Guidance returns `null`, gate display switches to `"AREA PENUH (ANTRE)"` (Red).
  * All slots locked in `reserved` or `maintenance`: System marks lot at 100% full and rejects directing drivers to locked bays.
* **Concurrency Race Testing**:
  * Executed with `-race` flag (`go test -race ./...`).
  * Concurrent requests overriding the same slot simultaneously resolve deterministically via mutex / DB transaction isolation without lost updates.

### 6.3. Chaos & Fault Injection Testing
* **Webhook Flood**:
  * Burst 2,000 webhooks/sec to `/webhooks/carvision`.
  * Target: Zero out-of-memory errors; worker pool buffers and ingests cleanly; DB connection pool remains healthy.
* **Database Connection Failure & Self-Healing**:
  * Simulate database severance during runtime.
  * Target: Endpoints gracefully respond with 503 Service Unavailable without panic, and automatically reconnect once DB recovers.
* **Context Cancellation & Slow Vision Microservice**:
  * Emulate CarVision Python hanging $> 5\text{ seconds}$ during sync.
  * Target: Go Gateway applies `context.WithTimeout(ctx, 3*time.Second)`, freeing goroutines from hanging.
* **Goroutine Leak Detection**:
  * Verified via `go.uber.org/goleak` across all WebSocket hub test cases to guarantee that disconnected clients leave zero orphaned goroutines.

### 6.4. Benchmark Testing (`testing.B`)
* Recommendation engine evaluation:
  $$\text{Target}: > 500,000\text{ calculations/second per core}.$$
* WebSocket multiplexing throughput:
  $$\text{Target}: \text{Broadcast to 500 concurrent connections completes in } < 2\text{ ms}.$$

---

## 7. Podman Containerization & Deployment

This project utilizes **Podman** as its primary container engine, leveraging rootless container execution and OCI standards.

### 7.1. Containerfile (Multi-Stage Distroless Build)
File: `Containerfile` (or `Containerfile.dev` for local development):

```dockerfile
# Stage 1: Build binary using official Golang compiler
FROM docker.io/library/golang:1.22-alpine AS builder

WORKDIR /app

# Cache Go modules
COPY go.mod go.sum ./
RUN go mod download

# Copy source code and build statically linked binary
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /bin/goparkir-server ./cmd/server

# Stage 2: Minimal rootless distroless runtime
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder /bin/goparkir-server /app/goparkir-server

USER nonroot:nonroot
EXPOSE 8080

ENTRYPOINT ["/app/goparkir-server"]
```

### 7.2. Podman Commands (Rootless Execution)

```bash
# 1. Build the OCI container image using Podman
podman build -t goparkir-backend:latest -f Containerfile .

# 2. Run the container in rootless mode
podman run -d \
  --name goparkir-api \
  -p 8080:8080 \
  --env-file .env \
  goparkir-backend:latest

# 3. Inspect container logs and status
podman logs -f goparkir-api
podman ps
```

### 7.3. Podman Compose / Pod Definition
For orchestrated local development with PostgreSQL:

```yaml
# podman-compose.yml
version: '3.8'

services:
  db:
    image: docker.io/library/postgres:16-alpine
    container_name: goparkir-db
    environment:
      POSTGRES_USER: goparkir
      POSTGRES_PASSWORD: secretpassword
      POSTGRES_DB: goparkir_db
    ports:
      - "5432:5432"
    volumes:
      - postgres_data:/var/lib/postgresql/data:Z

  api:
    build:
      context: .
      dockerfile: Containerfile
    container_name: goparkir-api
    ports:
      - "8080:8080"
    environment:
      - PORT=8080
      - DB_DSN=postgres://goparkir:secretpassword@db:5432/goparkir_db?sslmode=disable
      - JWT_SECRET=supersecretcampuskey2026
      - WEBHOOK_SECRET=supersecretwebhooksignaturekey
    depends_on:
      - db

volumes:
  postgres_data:
```

Execution with `podman-compose`:
```bash
podman-compose up -d
```

---

## 8. Repository Layout & Project Structure

The project follows standard Golang idiomatic package layout:

```text
.
├── cmd/
│   └── server/
│       └── main.go                 # HTTP & WebSocket entrypoint
├── internal/
│   ├── config/
│   │   └── config.go               # Environment loader (JWT, Port, DB, Secret)
│   ├── domain/
│   │   ├── user.go                 # User & RBAC domain models
│   │   ├── slot.go                 # ParkingSlot & Status models
│   │   ├── session.go              # ParkingSession model
│   │   └── analytics.go            # Telemetry & Metrics models
│   ├── handler/
│   │   ├── auth_handler.go         # /auth/* & /admin/*
│   │   ├── slot_handler.go         # /slots/*
│   │   ├── guidance_handler.go     # /public/*
│   │   ├── webhook_handler.go      # /webhooks/carvision
│   │   ├── analytics_handler.go    # /analytics/*
│   │   ├── settings_handler.go     # /settings/*
│   │   └── ws_handler.go           # /ws/live-slots hub
│   ├── service/
│   │   ├── auth_service.go         # Bcrypt + JWT logic
│   │   ├── guidance_service.go     # Proximity ranking recommendation engine
│   │   ├── slot_service.go         # Manual override & lock logic
│   │   ├── analytics_service.go    # Hourly traffic aggregation logic
│   │   └── webhook_service.go      # HMAC verification & event dispatcher
│   ├── repository/
│   │   ├── postgres/               # Relational SQL queries & transactions
│   │   │   ├── user_repo.go
│   │   │   ├── slot_repo.go
│   │   │   └── session_repo.go
│   │   └── memory/                 # In-memory mock repositories for testing
│   └── middleware/
│       ├── auth_jwt.go             # Bearer token verification & RBAC check
│       ├── hmac_validator.go       # X-Webhook-Signature verification
│       ├── rate_limiter.go         # Token bucket IP rate limiter
│       ├── cors.go                 # Strict CORS headers for Astro (:4321)
│       ├── request_id.go           # X-Request-ID propagation & envelope injection
│       └── recoverer.go            # Structured logger & panic recovery
├── migrations/
│   ├── 000001_create_tables.up.sql
│   └── 000002_seed_baseline_slots.up.sql
├── tests/
│   ├── auth_test.go                # Best & Worst case auth test suite
│   ├── guidance_test.go            # Best, Worst & Benchmark guidance tests
│   ├── webhook_chaos_test.go       # Flood & signature tampering tests
│   ├── concurrency_race_test.go    # Concurrency race detection (-race)
│   └── ws_leak_test.go             # Goroutine leak assertions (goleak)
├── Containerfile                   # Multi-stage rootless Podman build
├── podman-compose.yml              # Podman Compose orchestration
├── go.mod
└── go.sum
```
