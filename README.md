# GoParkir Gateway

Gateway utama GoParkir (Go + Chi + GORM/PostgreSQL). Tugasnya: API/REST + auth, sumber kebenaran slot (NeonDB), webhook ingest dari vision, WebSocket realtime ke web, dan **worker FFmpeg** untuk ambil frame video lalu memanggil Vision.

## Tanggung Jawab Aktual

- REST API (port `:8080`) untuk auth, slot, guidance, analytics, settings.
- WebSocket `/ws/live-slots` untuk event realtime.
- Webhook receiver `POST /webhooks/carvision` (dipakai mode webhook; butuh `X-API-Key`/HMAC sesuai middleware).
- **Frame worker terintegrasi** (`internal/service/frame_worker_service.go`): ambil frame terbaru per kamera → POST ke Vision `/api/v1/infer` → apply hasil ke DB (Mode B) → broadcast WS.
- **Video stream MJPEG** (`/stream/video`, `/stream/snapshot.jpg`) dari FFmpeg.

## Alur Frame Worker (Multi-camera)

- Konfigurasi kamera dari env (`CAM01_SOURCE`, `CAM02_SOURCE`, `CAM03_SOURCE`) di `internal/config/config.go`. Default demo: `./dummy_vid/vid1.mp4`, `vid2.mp4`, `vid3.mp4` (cam01 fallback ke `VIDEO_SOURCE_PATH`).
- `VIDEO_MODE=demo` → loop file lokal (`-stream_loop -1 -re`), cocok untuk dummy video 1920x1080. `VIDEO_MODE=production` → sumber RTSP/HTTP (reconnect + opsi rtsp tcp).
- `VideoStreamService` menjalankan FFmpeg per kamera dan menyimpan frame JPEG terbaru.
- `FrameWorkerService` berjalan round-robin **1 inferensi per tick** (fair, hindari antrean vision) pada interval `WORKER_INTERVAL_MS`/`INFERENCE_INTERVAL_MS`:
  1. Ambil frame terbaru kamera (`cam01` → `cam02` → `cam03`).
  2. Ambil slot+polygon dari DB (`GetAllSlots(camera_id)`), kirim multipart `file` ke Vision:
     `POST {CARVISION_URL}/api/v1/infer?camera_id=...&session_id=default&frame_id=...&annotated=false&slots=<json polygon>`
     dengan header `X-API-Key: CARVISION_API_KEY` (fallback `WEBHOOK_SECRET`).
  3. (`WORKER_APPLY_RESULT=true`, default) Terapkan hasil deteksi ke slot DB dengan debounce transisi (`SlotTransitionTracker`), lalu broadcast event WS.

## WebSocket Payload

Endpoint: `ws://localhost:8080/ws/live-slots`

Envelope umum:
```json
{ "event": "SLOT_STATE_CHANGED|VISION_FRAME|...", "request_id": "ws-evt-...", "timestamp": "RFC3339", "data": { ... } }
```

Event yang dipancarkan worker:
- **`VISION_FRAME`** (setiap frame yang diproses): `{ camera_id, frame_id, detections, summary, slots }` — dipakai UI untuk overlay bbox & sinkron status.
- **`SLOT_STATE_CHANGED`** (hanya saat transisi slot terkonfirmasi): `{ camera_id, slot, summary, changed_slots, detections, slots }`.

`detections` berisi bbox kendaraan (`track_id`, `class_id`, `class_name`, `confidence`, `bbox:[x1,y1,x2,y2]`).

## Env Wajib / Penting

Sumber utama: root `.env` (lihat root `.env.example`). Gateway juga memuat `.env` (cwd), `../../.env`, `../.env` (tanpa override env proses).

| Variabel | Wajib | Keterangan |
|---|:---:|---|
| `PORT` | ya | Port HTTP (default workspace `8080`) |
| `DB_DSN` | ya | DSN Postgres/Neon (bisa sama dengan `DATABASE_URL`) |
| `JWT_SECRET` | ya | Secret JWT auth |
| `WEBHOOK_SECRET` | ya | Secret webhook/HMAC; juga fallback API key ke Vision |
| `CARVISION_URL` | ya | Base URL Vision, mis. `http://127.0.0.1:8000` |
| `CARVISION_API_KEY` | disarankan | API key ke Vision (fallback ke `WEBHOOK_SECRET`) — harus sama dengan `API_KEY` di Vision |
| `ALLOWED_ORIGINS` | ya | CORS/WS origin, mis. `http://localhost:4321` |
| `ENABLE_VIDEO_WORKER` | - | `true` untuk aktifkan stream+worker |
| `VIDEO_MODE` | - | `demo` / `production` |
| `CAM01_SOURCE..CAM03_SOURCE` | - | Sumber video per kamera (file/RTSP) |
| `WORKER_INTERVAL_MS` | - | Interval round-robin inferensi (ms) |
| `WORKER_APPLY_RESULT` | - | Terapkan hasil deteksi langsung ke DB+WS |

## Menjalankan Lokal

Prasyarat: Go, PostgreSQL/Neon, FFmpeg (jika worker video aktif), Vision service jalan.

```bash
# dari root (disarankan, env root otomatis)
./dev.sh        # atau .\dev.ps1

# manual
cd services/gateway
go run ./cmd/server
```

Cek cepat:
```bash
curl -s http://127.0.0.1:8080/health
```

## Catatan

- DB schema + seed dijalankan saat startup (`database.SeedAll`).
- Kamera default: `cam01..cam03`; stream MJPEG: `GET /stream/video?camera_id=cam01`, snapshot: `GET /stream/snapshot.jpg?camera_id=cam01`.
