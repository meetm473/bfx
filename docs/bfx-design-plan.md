# BFX Design Plan

Status: plan only. No code exists yet.

## 1. Goal

BFX is a browser file exchange system.

A person sends files from a phone to a computer. The computer runs a Docker container. The container shows a QR code. The person scans the code and uploads files. The server saves each file in a folder on the host machine.

The server uses Go. The user interface uses Svelte. The build embeds the Svelte output in the Go binary.

## 2. Scope

### 2.1 Version 0 includes

- A Go HTTP server in a Docker container.
- A QR code that opens the upload page on a phone.
- File upload from a phone browser.
- All files stored flat in one root folder on the host. No subfolder choice.
- A single file per upload request. The UI uploads several files one by one.
- A QR code shown on the host browser that opens the upload page on a phone.
- Simple Go tests and simple UI tests.

### 2.2 Version 0 excludes

- File download from the phone.
- File removal, rename, or edit.
- User accounts and multiple users.
- A database.
- Public internet access and tunneling.
- Resumable or chunked upload.
- File preview, thumbnails, and virus scan.
- File hashing. Version 0 adds it later.
- Security hardening. Version 0 deals with it later.
- A host path typed directly in the browser. See section 4.

## 3. Two browser roles

The embedded UI has two routes.

### 3.1 Operator view: `/`

The operator runs this view in a browser on the host machine. The view shows:

- The QR code image.
- The upload URL.
- The storage root folder.
- A file picker (camera or gallery), an upload button, and a QR code button.
- A pass number button. It shows a 6-digit pass number for phone uploads.

### 3.2 Upload view: `/upload`

The phone runs this view. The QR code points to this route. The view shows:

- A pass number entry (6 digits) until a valid pass session exists.
- A file picker.
- Upload progress for the current file.
- A result for each file.

## 4. Storage root decision

There is one flat storage root. The default root is `~/bfx/data`.

1. Docker mounts one storage root. The server writes every upload directly into it.
2. There is no subfolder choice, no destination setting, and no state file.
3. The operator changes the host base folder by editing the Docker volume map and restarting the container.

## 5. Architecture

```text
Phone browser
  |  scan QR code
  |  HTTP, multipart upload
  v
Docker container
  |
  +-- Go HTTP server (net/http)
  |     +-- Svelte UI, embedded with go:embed
  |     +-- /api/info, /api/qr.png, /api/passcode, /api/passcode/verify, /api/session, /api/upload
  |     +-- in-memory pass store (pass numbers and 30-minute sessions)
  |     +-- request logging
  |
  +-- Storage root ~/bfx/data
        (mounted volume, all files stored flat)
  |
Host machine folder ~/bfx/data
```

| Component | Responsibility | Stack |
| --- | --- | --- |
| Server | Routes, handlers, logging, session guard, rate limiting | Go, `net/http` |
| Storage | Flat writes to the root, unique names, atomic rename | Go |
| QR | Build a PNG from the upload URL | Go, `github.com/skip2/go-qrcode` |
| Pass pairing | 6-digit pass numbers, 30-minute sessions, one generator device at a time | Go |
| Network info | Choose a LAN address for the QR URL | Go, `net` package |
| UI | Operator view and upload view | Svelte 5, Vite, TypeScript |
| Runtime | Build and run the binary | Docker, multi-stage build |

### 5.1 Overview chart

The chart below shows the main flow.

```mermaid
flowchart TD
    Phone["Phone browser"] -->|"scan QR code"| Server["BFX server<br/>Go in Docker"]
    Operator["Operator browser"] -->|"show QR code"| Server
    Operator -->|"generate pass number"| Server
    Phone -->|"enter pass number"| Server
    Server --> QR["QR code"]
    Server --> Pass["Pass store<br/>in-memory, 30 min"]
    Server --> UI["Svelte UI<br/>embedded in the binary"]
    Server --> Store["Store"]
    Store --> Host["Host folder<br/>~/bfx/data"]
```

### 5.2 Authentication

Only one device holds the generator role at a time: it claims a 45-second lease with `POST /api/passcode/heartbeat` (the host browser heartbeats every 15 seconds) and generation from any other device fails with `409 generator_busy` until the lease lapses, about a minute after that browser closes. Multiple pass numbers can be active at once.

```mermaid
sequenceDiagram
    participant Host as Host browser
    participant Phone as Phone browser
    participant Server as BFX server
    participant Pass as Pass store
    Host->>Server: POST /api/passcode
    Server->>Pass: mint pass + host session
    Server-->>Host: passcode + session token
    Phone->>Server: scan QR, open /upload
    Phone->>Server: GET /api/session
    Server-->>Phone: 401 pass_required
    Phone->>Server: POST /api/passcode/verify
    Server->>Pass: check + consume pass
    Pass-->>Server: valid
    Server-->>Phone: session token, 30 min
    Phone->>Server: POST /api/upload with Bearer session
    Server-->>Phone: 201 stored file
    alt Wrong or expired pass
        Server-->>Phone: 401 invalid_passcode
    end
    alt Upload without session
        Server-->>Phone: 401 pass_required
    end
    alt Unknown path
        Phone-->>Phone: humorous 404 view
    end
```

### 5.3 Pass and session lifecycle

Restart clears all passes and sessions.

```mermaid
stateDiagram-v2
    [*] --> PassActive: generated on host
    PassActive --> PassConsumed: correct pass entered
    PassActive --> PassExpired: 30 min pass
    [*] --> SessionValid: pass verified
    SessionValid --> SessionExpired: 30 min session
    PassConsumed --> [*]
    PassExpired --> [*]
    SessionExpired --> [*]
```

### 5.4 Request flow

Public paths skip the session guard and the limiter.

```mermaid
flowchart TD
    Req["Request"] --> Pub{"Public path?"}
    Pub -->|"/healthz or UI"| Handler1["Handler"]
    Pub -->|"/api request"| Sess["Session context"]
    Sess --> Guard{"Upload with valid session?"}
    Guard -->|no| E401["401 pass_required"]
    Guard -->|yes| Limit{"Under limit - session or IP?"}
    Limit -->|no| E429["429 rate limited"]
    Limit -->|yes| Handler2["Handler"]
    Handler1 --> Log["http log line"]
    Handler2 --> Log
    E401 --> Log
    E429 --> Log
```

## 6. Repository layout

The tree below shows the repo as it exists today.

```text
bfx/
  main.go                # entry point. Create logger. Run root command.
  cmd/
    root.go              # Cobra root command and flags
  internal/
    config.go            # BfxConfig type, defaults, validation
    config_test.go
    logger.go            # zap logger in and out of context
    server/
      server.go          # server setup, graceful shutdown
      server_test.go
      middleware.go      # router, session guard, rate limiter, request logging, UI fallback
      handlers.go        # /api/info, qr, upload
      passcodes.go       # pass store, sessions
      handlers_test.go
    store/
      store.go           # flat-root writes, unique names
      store_test.go
      host.go            # host pick for the advertise URL
      host_test.go
    web/
      embed.go           # //go:embed dist, DistFS
      dist/              # generated by just build. Not committed.
  web/
    package.json
    package-lock.json
    vite.config.ts
    tsconfig.json
    index.html
    src/
      App.svelte
      main.ts
      lib/
        health.ts
        health.test.ts
  docs/
    bfx-design-plan.md
  .github/
    .golangci.yaml
    workflows/
      lint.yaml
  .dockerignore
  .gitignore
  go.mod
  go.sum
  justfile
  build/                  # generated by just build. Not committed.
```

Rules for the layout:

- `main.go` stays small. It creates a zap logger and wires `cmd.NewRootCmd(logger)`. It logs a root command error.
- `cmd/root.go` holds the Cobra root command and its flags. It builds `BfxConfig` from flags and validates it.
- Config and logger live flat in `internal/`. They share package `internal`. `internal/config.go` holds `BfxConfig`, its defaults, and validation. `internal/logger.go` stores the zap logger in context.
- Version 0 has no `pkg/` directory. Add `pkg/` only if an external project reuses the code.
- The Vite build writes to `web/dist`. The `ui-dist` just recipe copies `web/dist` to `internal/web/dist` before `go build`. `just build` and `just test` depend on `ui-dist`. There is no `.gitkeep` placeholder. A bare `go build` or `go test` needs `just build` or `just test` first.

## 7. API

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/healthz` | Return `{ "status": "ok" }`. |
| GET | `/api/info` | Version, advertise URL, root, max upload size. |
| GET | `/api/qr.png` | PNG image. It encodes `/upload`, plus `?pass=<code>` when a valid pass number is given; the page redeems it on load and strips the parameter. |
| POST | `/api/passcode` | Mint a 6-digit pass number plus a host session. Fails `409 generator_busy` when another device holds the generator lease. |
| POST | `/api/passcode/heartbeat` | Claim or refresh the single-generator lease (45 s) for the caller's device id. `409 generator_busy` when another device holds it. | Return `{ "passcode": "...", "session_token": "...", "expires_at": "..." }`. |
| POST | `/api/passcode/verify` | JSON `{ "passcode": "123456" }`. Consume the pass and return `{ "session_token": "...", "expires_at": "..." }`. Wrong or expired pass: `401 invalid_passcode`. |
| GET | `/api/session` | `200 { "valid": true, "expires_at": "..." }` with a valid session token, else `401`. |
| POST | `/api/upload` | Requires a pass session, else `401 pass_required`. Multipart form field `file`. Store one file flat in the root. Return `{ "name": "...", "size": 0 }`. |
| GET | `/` and `/upload` | Serve the embedded UI. |

API routes are rate limited per session (else per IP). Over the limit returns `429` with `Retry-After`. Every browser sends a persistent `X-Device-Id` header; log lines carry `device` (per-browser) and `session` (per-pass-entry) ids — there are no user accounts.

## 8. Upload handling

Uploads require a valid pass session (see section 7). The server processes one upload request in this order:

1. Limit the request body to the max upload size.
2. Parse the multipart form. Take the `file` part.
3. Use the base name only. Reject an empty name, `.`, and `..`.
4. Write to a temporary file in the root folder. Copy the file part to the temporary file.
5. Rename the temporary file to a unique final name. If `photo.jpg` exists, use `photo (1).jpg`, then `photo (2).jpg`.
6. Remove the temporary file on any error.
7. Log one line per upload: name, size, duration.

The server streams the file to disk. It does not load the whole file in memory.

## 9. Configuration

Use the existing `BfxConfig` in `internal/config.go`. Keep the existing `ServerPort` field and validation.

Add the other settings as defaults in `BfxConfig`. Add no env vars. Add CLI flags for these settings later.

| Setting | Default | Meaning |
| --- | --- | --- |
| Server port | `6173` | Listen port inside the container. |
| Root | `~/bfx/data` | Storage root. Must be a mounted volume. |
| Max upload size | `20971520` | Max size per file. Default is 20 MiB. |
| Advertise host | auto | Host part of the QR URL. Auto picks a LAN IPv4 address. |
| Rate limit per minute | `60` | API requests per session or IP. `0` disables. Flag `--rateLimitPerMinute`. |

The server creates the root folder if it does not exist. There is no state file.

## 10. Networking and QR code

The server listens on all container interfaces. It uses `BfxConfig.ServerPort`. Compose publishes port `6173:6173` on the host.

The advertise URL has this form:

```text
http://<advertise-host>:6173/upload
```

`internal/store/host.go` picks the first non-loopback, non-link-local IPv4 address. Docker NAT and VPNs can break this pick. The operator view shows the chosen URL. The operator checks the URL. Add a CLI flag for the advertise host later.

The server serves plain HTTP on the LAN: no certificates on any device (Android browsers cannot install a local CA directly, so HTTPS would force a Settings install on phones). Pass numbers and sessions travel unencrypted, so use this only on a trusted network; both last 30 minutes and clear on restart.

## 11. Docker

### 11.1 Dockerfile

The Dockerfile has three stages.

1. Node stage: `node:22-alpine`. Run `npm ci`. Run `npm run build`. Output goes to `web/dist`.
2. Go stage: `golang:1.27-alpine`. Copy `web/dist` to `internal/web/dist`. Run `go build -trimpath -ldflags "-s -w"`. Output is a single binary named `bfx`.
3. Final stage: `alpine:3.21`. Run as a non-root user named `bfx`. Copy only the binary. Declare `VOLUME /home/bfx`. Expose port `6173`. Add a `HEALTHCHECK` that calls `/healthz`. Set `ENTRYPOINT ["/bfx"]`.

Pin both builder versions in the Dockerfile. Update them at build time, not by hand in code.

The `.dockerignore` excludes `.git`, `node_modules`, `web/dist`, and `internal/web/dist`.

### 11.2 Compose example

```yaml
services:
  bfx:
    build: .
    ports:
      - "6173:6173"
    volumes:
      - ~/bfx:/home/bfx
```

The host folder is `~/bfx/data`. Every upload is stored flat in that folder. The operator changes the base folder by editing the volume map and restarting the container.

## 12. Local development

The repo uses a `justfile` at the repo root. Run `just --list` to see the recipes.

| Recipe | Action |
| --- | --- |
| `just web` | Build the Svelte app into `web/dist`. |
| `just build` | Build the UI, copy it into `internal/web/dist`, then run `go build`. |
| `just run` | Run the binary. Serve the embedded UI. Use the defaults in `BfxConfig`. |
| `just dev` | Run the Vite dev server. It proxies `/api` and `/healthz` to `localhost:6173`. Run `go run .` in a second terminal. |
| `just test` | Run `go test ./...` and the Vitest tests. |
| `just docker` | Build the image as `bfx`. |
| `just compose-up` | Start the container with Compose. |
| `just compose-down` | Stop the container. |

For a phone test on a real network, run the Go binary. Use the defaults in `BfxConfig`. The phone and the computer must share the network.

## 13. Tests

### 13.1 Go tests

| Package | Cases |
| --- | --- |
| `internal/store` | Unique names on collision, temporary file cleanup on error. |
| `internal/server` | Upload success, oversize returns `413`, QR returns a PNG, pass pairing, session gate, rate limit. |
| `internal` (`config.go`) | Defaults. Validation rejects empty paths and non-positive limits. |
| `internal/store` (`host.go`) | The code rejects loopback and link-local addresses. |

Tests use `httptest` and `t.TempDir`. They need no Docker and no network. Use table-driven tests.

### 13.2 UI tests

Vitest covers the API client. A Playwright smoke test is later work. It is not a gate for version 0.

### 13.3 Smoke test

`scripts/smoke.sh` builds the Docker image. It starts the container. It calls `/healthz`. It uploads a fixture file with `curl`. It checks that the file exists in the host folder. Phase 3 adds this script.

The version 0 gate is `just test` and `go vet ./...` pass.

## 14. Phased plan

### Phase 0: Scaffold

Deliverables:

- `go.mod`, layout from section 6, `justfile`, `.dockerignore`.
- A minimal Svelte app that builds.
- `internal/web` embed. The `ui-dist` just recipe populates `internal/web/dist` from the Vite build.
- `cmd/root.go` defines the Cobra root command and its flags. It serves `/healthz` and the UI shell.

Exit check: `just build` produces a binary. The binary serves the UI shell and `/healthz`.

### Phase 1: Backend core

Deliverables:

- Extend `BfxConfig` in `internal/config.go`. Add fields with defaults. Keep validation. Add no env vars. Add CLI flags later. See section 9.
- `internal/store`: flat writes to the root and unique names. See section 8.
- Handlers: `info`, `qr`, and `upload`. Follow section 7.
- Go tests from section 13.1.

Exit check:

- `curl` uploads one file into the root.
- `GET /api/qr.png` returns a PNG of the upload URL.
- An oversize upload returns `413`.

### Phase 2: UI

Deliverables:

- Operator view: advertise URL, file picker, upload button, QR code button.
- Upload view: file picker, progress, per-file result.
- Vitest tests for the API client.

Exit check: a phone scans the QR code, uploads a file, and the file is saved in the root folder.

### Phase 3: Docker and docs

Deliverables:

- Multi-stage `Dockerfile`.
- `docker-compose.yml`.
- `README.md` with build and run steps.
- `scripts/smoke.sh`.

Exit check: `docker compose up` works. The QR code works on the local network.

### Phase 4: Polish

Deliverables:

- Error message review. Return JSON errors with a stable `code` field.
- Log line review. One line per request, one line per upload.
- Release build flags checked in the Dockerfile.

Exit check: `scripts/smoke.sh` passes. `just test` passes.

Build the backend first. The API contract drives the UI. The UI comes second.

## 15. Decisions log

| Decision | Choice | Reason | Revisit when |
| --- | --- | --- | --- |
| Storage | One flat root, no subfolder choice | Simplest design that validates the upload framework. | A need for folders appears. |
| Upload size | One file per request | Simple, testable, streams to disk. | A need for resumable upload appears. |
| QR generation | Server-side PNG | One place builds the URL. Tests can check the PNG bytes. | The UI needs a live QR preview. |
| Downloads | None in version 0 | Version 0 keeps the scope small. | A download need appears. |
| UI stack | Svelte 5, Vite, TypeScript | Small bundle, single-page UI. | The UI grows beyond two views. |
| State | None. No state file, no database. | The server keeps no listing or history. | Multiple containers share storage. |
| Final image | Alpine | Small image with a shell for debugging. | A scratch image becomes safe to debug. |
| Authentication | Pass-number pairing, 30-minute sessions | No accounts or provisioning. The host browser mints 6-digit codes; one device at a time holds the generator lease. | A need for named users appears. |
| Transport | Plain HTTP on the LAN | No certificate install on any device; pass numbers still gate uploads. | Encrypted transport or real domains appear. |
| Rate limiting | Per session/IP fixed window, 60/min default | Bounds pass guessing. | Usage grows. |
| File hashing | None in version 0 | Version 0 focuses on the upload flow. | The team adds file hashing. |
| Build runner | `justfile` | One file holds the build recipes. | The team switches build tools. |

## 16. Risks and open questions

Risks:

- LAN address detection can pick the wrong interface. Mitigation: a visible URL check in the operator view.
- A slow WiFi link has no resume. A dropped upload starts again from zero.
- A host base folder change needs a Compose edit and a restart.
- Anyone who can see the host screen can mint a pass number. Keep the operator view out of sight; the rate limiter only slows pass guessing.

Open questions with defaults set:

- Is 20 MiB the right default max upload size? Change the default in `BfxConfig`.
- Does version 0 need more than one storage root? The plan says one root.
- Should the operator view also allow a download later? The plan says no for version 0.

These defaults let work start without waiting for answers.

## 17. Next step

Build Phase 0 only. Stop after the scaffold passes its exit check. Review the API contract in section 7 before Phase 1.
