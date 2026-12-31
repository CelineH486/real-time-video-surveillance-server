# Production deployment

This guide prepares the application for a Linux server with Docker Compose,
NGINX, a DNS name, and a TLS certificate.

## 1. DNS and environment

Point both production DNS names to the server's public IP:

- `monitor.example.com` for the dashboard and API.
- `stream.monitor.example.com` for MediaMTX WHEP signaling.

Create the production environment file:

```bash
cp .env.production.example .env.production
chmod 600 .env.production
```

Replace every `change-me` value and both example DNS names.
Generate independent random values for the database password, stream signing
key, and publisher password. Do not commit `.env.production`.

`MEDIAMTX_WEBRTC_ADDITIONAL_HOSTS` must contain the public DNS name or IP that
the browser can use for WebRTC ICE connections.

OTP mail delivery uses `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`,
`SMTP_PASSWORD`, `SMTP_FROM_EMAIL`, and `SMTP_FROM_NAME`. Use a Gmail-authorized
account or sender alias for the `noreply` address; `SMTP_FROM_EMAIL` must not
be an arbitrary, unauthorized Gmail address. Keep SMTP credentials and
`OTP_SIGNING_KEY` in deployment secrets, not in version control.

For OTP IP rate limits, leave `TRUSTED_PROXY_CIDRS` empty until the API's TCP
peer address for NGINX has been verified. Configure only that exact peer CIDR
or narrowly scoped network. The API reads `X-Real-IP` only from a configured
trusted peer; with no trusted proxy configured it uses the socket `RemoteAddr`.
It does not trust `X-Forwarded-For`. Do not assume the API container sees
`127.0.0.1` when NGINX runs on the host, and do not configure a broad private
network as trusted.

## 2. Initialize or upgrade PostgreSQL

For a new PostgreSQL volume, the PostgreSQL image initializes the schema from
`db/migrations/` before the database becomes healthy. For an existing volume,
Compose restart does not rerun those initialization files. Start PostgreSQL,
back up the existing database, then explicitly apply and record pending
migrations. Do not delete or recreate the volume to apply a migration.

```bash
docker compose --env-file .env.production \
  -f compose.yaml -f compose.prod.yaml up -d postgres

docker compose --env-file .env.production \
  -f compose.yaml -f compose.prod.yaml exec -T postgres \
  sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' > pre-migration.sql

docker compose --env-file .env.production \
  --profile tools -f compose.yaml -f compose.prod.yaml run --rm migrate
```

The migration command is explicit and safe to repeat after a partial failure:
it skips recorded versions, resumes pending versions, and reports gaps or
unknown versions. The first run on a legacy database without migration history
reapplies the idempotent baseline SQL before recording it. Keep the backup
until the upgraded application has been verified.

Super User accounts are managed with the SQL templates mounted read-only at
`/db-operations`:

- `create_super_user.sql` reads `SUPER_USER_EMAIL`,
  `SUPER_USER_DISPLAY_NAME`, and `SUPER_USER_PASSWORD`; PostgreSQL stores a
  bcrypt-compatible hash, not the plaintext password.
- `disable_super_user.sql` and `enable_super_user.sql` read `SUPER_USER_ID`.
  Disable updates the status, removes API tokens, and increments
  `auth_version` only on an active-to-disabled transition in one transaction.
  Enable restores only the status and does not restore tokens.

Provide these values only for the specific database operation through a
controlled administrative shell or SQL session. Do not store initial passwords
or credentials in versioned files or a persistent application environment file.

## 3. Start the application

Validate the merged Compose configuration before starting:

```bash
docker compose --env-file .env.production \
  -f compose.yaml -f compose.prod.yaml config --quiet

docker compose --env-file .env.production \
  -f compose.yaml -f compose.prod.yaml up -d --build
```

Check the API locally on the server:

```bash
curl http://127.0.0.1:8080/health
docker compose --env-file .env.production \
  -f compose.yaml -f compose.prod.yaml ps
```

The production Compose file intentionally binds ports `8080`, `8889`, and
`9996` to `127.0.0.1`. They are reached through NGINX and must not be opened
directly to the internet.

## 4. NGINX and TLS

Install NGINX and Certbot using the server distribution's package manager.
Obtain a certificate only after DNS points to the server and inbound TCP ports
80 and 443 are open.

Copy `deploy/nginx/surveillance.conf.example` to the NGINX sites directory,
replace both example DNS names, and enable the site. The certificate paths in
the example use the standard Let's Encrypt layout.

Example certificate request:

```bash
sudo certbot --nginx \
  -d monitor.example.com \
  -d stream.monitor.example.com
sudo nginx -t
sudo systemctl reload nginx
```

After deployment, open:

```text
https://monitor.example.com/web/
```

## 5. Firewall

Allow only the ports required by the deployment:

| Port | Protocol | Purpose | Recommended source |
|---|---|---|---|
| 80 | TCP | ACME and HTTPS redirect | Internet |
| 443 | TCP | HTTPS dashboard, API, WHEP signaling | Internet |
| 8189 | TCP/UDP | WebRTC ICE media | Internet |
| 8554 | TCP | Truck RTSP publishing | Truck networks only |
| 5000 | UDP | Truck heartbeat | Truck networks only |
| 22 | TCP | SSH administration | Administrator IPs only |

Do not expose PostgreSQL, `8080`, `8889`, `9996`, or `9997` publicly.
Configure both the cloud-provider firewall and the server firewall.

## 6. Verification

Verify these items from a device outside the server network:

1. `https://<domain>/health` returns a successful response.
2. `https://<domain>/login` opens without a certificate warning.
3. Login and logout work.
4. An authorized truck and its cameras are visible.
5. WHEP requests use `https://stream.<domain>/...`.
6. Live video plays through WebRTC on desktop and mobile.
7. Ports `8080`, `8889`, `9996`, `9997`, and PostgreSQL are unreachable from
   the public internet.

## Recording validation and GCS upload

Completed segments are queued using `.mp4.pending` files in the persistent
`recording-status` volume. The recorder retains the video file while a fixed
number of workers run metadata validation. Successful validation creates the
existing `.mp4.complete` marker and allows the storage worker to upload it.
Failures remain pending and are retried. Restart recovery also re-enqueues
unmarked recordings; assess crash-truncated files before relying on metadata
validation alone. Metadata checks do not prove that every frame can be decoded.

MediaMTX runs under Docker's init process to reap orphaned validation
children. Recreating the container is required to apply this setting; a
restart alone does not change container configuration. Verify the running
container's init setting and monitor zombie counts and cgroup PID events after
deployment. This does not repair unclosed, invalid, or missing recordings.

`RECORDING_VALIDATION_WORKERS` sets concurrent validation workers (default 1,
range 1–32), and `RECORDING_VALIDATION_RETRY_SECONDS` controls retry polling
(default 10). `RECORDING_UPLOAD_WORKERS` sets cloud upload worker concurrency
(default 1, range 1–64) when passed to the storage-worker container. Increase
these only after measuring CPU, disk I/O, queue age, network use, and stream
continuity. They do not control the number of incoming camera streams.

The validation worker logs `recording validation pending` while work remains;
the storage worker logs `pending_at_scan` and failures when applicable. Monitor
the pending files, upload states, oldest waiting age, and available disk space.
These log messages are not automated alerts. Upload worker scans include complete
markers for already-uploaded recordings, so `checked` is not a backlog count.

For GCS, make sure the **actual** Compose deployment disables MediaMTX's
independent `recordDeleteAfter` (for example, the protected GCS overlay sets
`MTX_PATHDEFAULTS_RECORDDELETEAFTER: 0s`). Do not rely on the example overlay
unless it is included in the running deployment. Otherwise unuploaded local
files can expire before upload. Stop recording or expand disk capacity before
the local volume fills; no finite disk can buffer an unlimited outage. Keep
recordings, status and upload-state volumes during upgrades.

Deploy the matching `mediamtx.yml` and MediaMTX image together. Recreating
MediaMTX interrupts live streams briefly. Validate segment recovery, GCS
upload, playback and free disk on representative hardware before production.

For single-track H.264 `/main` recordings, recording timestamps are gradually
aligned to server frame-arrival time with a maximum 20% per-frame adjustment.
If frames stop arriving for over three seconds, source timestamps are invalid,
or the corrected timeline differs from arrival by over three seconds, the
recorder restarts rather than hiding an unbounded gap. Other formats and
multi-track recordings retain upstream behavior. Live output is unchanged.

To exercise a locally built patched MediaMTX using simulated drift, B-frames,
and a genuine reception gap, install FFmpeg with libx264 and run:

```bash
python3 deploy/mediamtx/test-recording-arrival.py /path/to/mediamtx
```

This is not a substitute for observing production vehicle networks. Before a
wide rollout, compare a development vehicle and a pilot vehicle, check segment
durations against wall time, decode and play recordings, and verify GCS uploads
and timeline gaps. Keep the previous MediaMTX image available for rollback.
