# Real-time video surveillance server

Go control API for truck status, camera metadata, live-stream access, and recording indexes. Live video flows directly between the truck, MediaMTX, and the browser. Historical MP4 responses are authorized and proxied by the Go API.

## Project structure

```text
controllers/  HTTP request validation and responses
services/     streaming tokens, recordings, and status synchronization
routes/       all HTTP route registration
db/           PostgreSQL queries and migrations
models/       shared data models
apps/mobile/  shared Flutter/Dart application for Web and mobile
web/          generated Flutter Web assets (not committed)
truck/        truck-side FFmpeg publisher scripts
main.go       dependency wiring, server startup, and migration command
```

## Streaming layout

Each truck publishes a main and sub stream for each of its eight cameras:

```text
truck001/cam01/main  high-quality single-camera view
truck001/cam01/sub   low-bandwidth overview view
```

The truck publishes RTSP. MediaMTX exposes WebRTC/WHEP to the shared Flutter application. The responsive overview requests eight `sub` streams; opening one camera requests its `main` stream.

## Configuration

Copy `.env.example` values into the process environment. `STREAM_PUBLIC_BASE_URL` is the browser-facing WebRTC endpoint of the streaming server. `STREAM_SIGNING_KEY` signs five-minute stream tokens and must be replaced in production. Configure the streaming server to validate the same token before exposing it publicly.

User-facing API routes require an `Authorization: Bearer <api-token>` header. API tokens are stored only as SHA-256 hashes in `user_api_tokens`, and truck visibility is granted through `user_trucks`. The local Docker seed creates a development user that can view `truck001` with token `dev-user-token`; replace this with a real login/JWT flow before production.

API exceptions are returned as JSON:

```json
{
  "error": {
    "code": "truck_access_denied",
    "message": "The authenticated user is not assigned to this truck"
  }
}
```

PostgreSQL runs the numbered SQL files in `db/migrations/` when it initializes a
new `postgres-data` volume. The final migration records the initialized
versions in `schema_migrations`. An existing volume is not upgraded by a
Compose restart. Back up the database, then explicitly run the migration
service; it records successful versions, skips recorded migrations, and reports
gaps or unknown versions:

```powershell
docker compose --profile tools -f compose.yaml -f compose.dev.yaml run --rm migrate
```

The first explicit run on a legacy database without migration history reapplies
the existing idempotent baseline SQL before recording its versions and applying
the new migration. It does not delete or recreate the volume.

## Environment and Compose profiles

Copy `.env.example` to the Git-ignored `.env` file and replace every
`change-me` value. Secrets must not be written into Compose files or committed
to Git.

- `compose.yaml` contains the shared application architecture.
- `compose.dev.yaml` publishes local ports, mounts the development Seed for
  explicit execution, and enables the test-video publisher.
- `compose.prod.yaml` publishes only the host ports needed by the production
  reverse proxy, truck heartbeat, RTSP publishing, and WebRTC.

Initialize and start development:

```powershell
# On a new volume, PostgreSQL initializes the schema before becoming healthy.
docker compose -f compose.yaml -f compose.dev.yaml up -d postgres

# This is safe to run on a new database and explicitly upgrades an existing one.
docker compose --profile tools -f compose.yaml -f compose.dev.yaml run --rm migrate

# Seed only after migrations; this command is never run automatically on restart.
docker compose -f compose.yaml -f compose.dev.yaml exec -T postgres `
  psql -v ON_ERROR_STOP=1 -U surveillance -d surveillance -f /dev-seed.sql

docker compose -f compose.yaml -f compose.dev.yaml up -d --build
```

Validate and start production:

```bash
cp .env.production.example .env.production
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml config
docker compose --env-file .env.production -f compose.yaml -f compose.prod.yaml up -d --build
```

The complete DNS, TLS, NGINX, MediaMTX, and firewall procedure is documented
in [`deploy/PRODUCTION.md`](deploy/PRODUCTION.md).

## API

- `GET /api/trucks`
- `GET /api/trucks/{truckID}/cameras` — cameras plus overview `subUrl`
- `POST /api/trucks/{truckID}/cameras/{cameraID}/play` — validated main-stream information
- `GET /api/trucks/{truckID}/recordings?cameraId=cam01&start=...&end=...` — recorded spans with signed playback URLs
- `POST /api/trucks/{truckID}/cameras/{cameraID}/recordings/play` — signed MP4 playback URL
- `GET /health`

Truck status continues to arrive over UDP port 5000. Camera heartbeats can be included without breaking the original payload:

```json
{
  "truckId": "truck001",
  "status": "online",
  "cameras": [
    {"cameraId": "cam01", "status": "online"},
    {"cameraId": "cam02", "status": "offline"}
  ]
}
```

The server updates `last_seen_at` for each camera heartbeat. A camera without a heartbeat for `CAMERA_OFFLINE_TIMEOUT` (15 seconds by default) is marked offline.

## Start MediaMTX

To start PostgreSQL, the Go API, and MediaMTX together:

```powershell
docker compose -f compose.yaml -f compose.dev.yaml up -d --build
```

Open the responsive Flutter dashboard at `http://localhost:8080/web/`. It shows eight low-bandwidth sub-streams, switches to the high-quality main stream when a camera is opened, and provides historical recordings in the same viewer. The Docker build compiles `apps/mobile` for Web and embeds the generated assets in the Go server.

For Flutter development without rebuilding the Go image:

```powershell
cd apps/mobile
flutter run -d chrome --dart-define=API_BASE_URL=http://localhost:8080
```

The Web and mobile targets share the same Dart screens, API client, session
storage, and WHEP player. There is no separate handwritten JavaScript
dashboard to maintain.

The development database is seeded with `truck001`, `cam01` through `cam08`, and a development viewer token. These values are for local testing only.

Open RTSP `8554/tcp`, WebRTC signaling `8889/tcp`, and WebRTC ICE `8189/tcp+udp` on the server firewall. For access across the internet, set MediaMTX `webrtcAdditionalHosts` to the server's public IP or DNS name.

MediaMTX calls `POST /internal/mediamtx/auth` for every publish, live-read, and playback request. Truck publishers use their `truckId` as the RTSP username and `STREAM_PUBLISH_PASSWORD` as the password. Web viewers use the five-minute token returned by the Go API.

Live API responses contain a WHEP URL ending in `/whep` and a separate `accessToken`. The Web client must pass that token to `MediaMTXWebRTCReader`; it must not append it to the iframe or URL query string.

## Start eight truck streams

On the truck computer, copy `truck/streams.example.json` to the ignored file `truck/streams.json`, fill in the eight camera RTSP URLs and server address, then run:

```powershell
powershell -ExecutionPolicy Bypass -File truck/start-streams.ps1
```

Each camera publishes an unchanged high-quality `main` stream and a 360p/12fps `sub` stream. MediaMTX records only `main` in 30-minute fMP4 segments and automatically removes recordings older than seven days. With eight 1080p H.264 cameras at 2–4 Mbps, plan for approximately 1.2–2.4 TB per truck for seven days, plus operational free space.

Recording segments begin when a vehicle starts publishing rather than on clock
half-hours. A stream that starts at 11:24 records 11:24–11:54, then continues in
30-minute segments. The segment containing Taiwan midnight ends at 24:00, and
the next day's sequence starts at 00:00. Segment rotation occurs on the next
video keyframe, so file boundaries can differ by a few seconds.

## End-to-end video test

Place local test files `cam1.mp4` through `cam8.mp4` in the ignored directory `testdata/videos/`. The test script publishes them as eight main/sub camera pairs:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/e2e-video-test.ps1 `
  -LoopCount 20
```

`-VideoDirectory` remains available when you want to test a different set of `cam1.mp4` through `cam8.mp4` files.

During publishing, `GET /api/trucks/truck001/cameras` reports all cameras as `online`. They become `offline` after the configured timeout when the publishers stop. Completed main streams are available through the recordings API.

## Authorization E2E test

After starting the target stack with seeded or equivalent test data, run the authorization E2E test with an explicit API base URL and API token:

```bash
E2E_API_BASE_URL=http://localhost:8080 \
E2E_API_TOKEN=dev-user-token \
go test -tags=e2e ./tests/e2e
```

The test uses AAA structure and validates the viewer authorization flow only: missing API tokens are rejected, the configured user can access `truck001`, unassigned trucks are forbidden, stream tokens are issued for assigned cameras, and the issued token passes the MediaMTX auth hook. `E2E_API_BASE_URL` and `E2E_API_TOKEN` are required. Override seeded identifiers with `E2E_TRUCK_ID`, `E2E_CAMERA_ID`, or `E2E_UNASSIGNED_TRUCK_ID`.

The Web dashboard authenticates with a `.com` email address and password through `POST /api/auth/login` and revokes the session through `POST /api/auth/logout`. Passwords are stored as bcrypt hashes; the server requires 8-72 characters with at least one uppercase letter, one lowercase letter, and one number. The development login is `dev@example.com` / `Dev12345`.

### New account password setup

Configure `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`,
`SMTP_FROM_EMAIL` (a noreply address), and an `OTP_SIGNING_KEY` of at least
32 bytes before creating accounts. New accounts receive a five-minute code by
email and can set their password using the sign-in screen's password setup
flow. If sending fails, the account is still created but cannot sign in until
its owner requests and completes password reset; the administrator sees the
delivery failure. There is no shared initial password.

## Real-time vehicle location

Authenticated clients submit valid location fixes to
`POST /api/trucks/{truckID}/locations`. The shared Flutter Web and mobile client
loads the latest fix from `GET /api/trucks/{truckID}/location`, then receives
new fixes from the WebSocket endpoint
`GET /api/trucks/{truckID}/locations/ws`.

The location screen uses OpenStreetMap, follows the vehicle marker between
updates, displays dates in Taiwan time, calculates stopped duration, and marks
the GPS connection as interrupted after 30 seconds without a new fix. The
WebSocket authenticates with the `bearer` subprotocol followed by the API token,
so credentials are not placed in the URL.
