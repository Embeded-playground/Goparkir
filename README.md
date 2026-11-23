<p align="center">
  <img src="doc/asset/logo.png" width="160" height="160" alt="GoParkir Logo">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Go-1.27+-00ADD8?style=for-the-badge&logo=go&logoColor=white" alt="Go Version">
  <img src="https://img.shields.io/badge/Container-Podman%20%7C%20Docker-892CA0?style=for-the-badge&logo=podman&logoColor=white" alt="Podman and Docker">
  <a href="docs/openapi.yaml"><img src="https://img.shields.io/badge/OpenAPI-3.1-6BA539?style=for-the-badge&logo=openapiinitiative&logoColor=white" alt="OpenAPI Spec"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/MIT-white?style=for-the-badge&logo=opensourceinitiative&logoColor=black&label=License&labelColor=222" alt="License"></a>
</p>

## About GoParkir
GoParkir is a smart parking guidance gateway service implemented in Go. It connects edge computer vision telemetries from the Python CarVision microservice with a PostgreSQL database and an Astro frontend dashboard.

Documentation and API contracts are defined using OpenAPI 3.1 and served directly by the gateway.

> [!NOTE]
> All HTTP routes follow a clean unversioned structure without prefix routing, and all responses use a standard unified JSON envelope format.

## Features
- **Guidance Engine**: Real-time proximity calculation recommending optimal parking slots by row priority.
- **WebSocket Hub**: Multiplexed broadcast channel pushing immediate bay state changes to connected dashboard clients.
- **CarVision Ingestion**: Webhook handler with HMAC-SHA256 signature verification and anti-replay protection.
- **Bay Override Locking**: Transaction-isolated slot management ensuring operator overrides take precedence over automated feeds.
- **Embedded API Documentation**: Integrated OpenAPI 3.1 specification accessible directly via `/openapi.yaml` and `/docs`.
- **Rootless Container**: Multi-stage distroless build compatible with both Podman and Docker environments.

## Architecture
```text
[ CarVision (Python) ] ──(HMAC Webhook)──> [ GoParkir Gateway (:8080) ] <──(WebSocket / REST)── [ Astro Frontend ]
                                                     │
                                                     ▼
                                           [ PostgreSQL Database ]
```

## Quick Start

### Using Podman
```bash
# Pull the latest image
podman pull ghcr.io/embeded-playground/goparkir:latest

# Start with Podman Compose
podman-compose up -d
```

### Using Docker
```bash
# Pull the latest image
docker pull ghcr.io/embeded-playground/goparkir:latest

# Start with Docker Compose
docker compose up -d
```

### Native Binary Compilation
```bash
CGO_ENABLED=0 go build -ldflags="-w -s" -o bin/server ./cmd/server
./bin/server
```

## API Endpoints

The interactive reference is available at `http://localhost:8080/docs`, and raw schema at `http://localhost:8080/openapi.yaml`.

| Method | Endpoint | Description | Access |
| :---: | :--- | :--- | :---: |
| `GET` | `/health` | Service health status | Public |
| `POST` | `/auth/login` | Operator and admin authentication | Public |
| `GET` | `/auth/me` | Fetch authenticated identity | Bearer JWT |
| `GET` | `/slots` | List all 15 Main Hall parking bays | Public |
| `PATCH` | `/slots/{id}/override` | Manual override and state lock | Bearer JWT |
| `POST` | `/slots/reset` | Clear locks and reset all bays | Admin JWT |
| `GET` | `/public/guidance` | Driver proximity recommendation | Public |
| `GET` | `/ws/live-slots` | WebSocket real-time slot stream | Public |
| `POST` | `/webhooks/carvision` | Ingest CV camera detection telemetry | HMAC-SHA256 |
| `GET` | `/analytics/summary` | Occupancy, turnover, and duration | Public |
| `GET` | `/analytics/hourly-traffic` | Hourly vehicle distribution curve | Public |
| `GET` | `/analytics/duration-distribution` | Duration interval buckets | Public |
| `GET` | `/analytics/telemetry-logs` | Sensor audit logs with pagination | Public |
| `GET` | `/settings/microservices` | Retrieve microservice configuration | Bearer JWT |
| `PUT` | `/settings/microservices` | Update microservice parameters | Admin JWT |

## Resources
- [PRD Specification](PRD.md)
- [Project Roadmap (TODO)](TODO.md)
- [Containerfile](Containerfile)
- [Podman Compose](podman-compose.yml)
- [OpenAPI Specification](docs/openapi.yaml)

## License
This project is open-source software licensed under the MIT License.
