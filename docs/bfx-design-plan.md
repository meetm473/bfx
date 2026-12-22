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
- A destination folder selected in the operator browser.
- A single file per upload request. The UI uploads several files one by one.
- A recent upload list in the operator view.
- Simple Go tests and simple UI tests.

### 2.2 Version 0 excludes

- File download from the phone.
- File removal, rename, or edit.
- User accounts and multiple users.
- A database.
- TLS, public internet access, and tunneling.
- Resumable or chunked upload.
- File preview, thumbnails, and virus scan.
- Authentication. Version 0 adds it later.
- File hashing. Version 0 adds it later.
- Security hardening. Version 0 deals with it later.
- A host path typed directly in the browser. See section 4.

## 3. Two browser roles

The embedded UI has two routes.

### 3.1 Operator view: `/`

The operator runs this view in a browser on the host machine. The view shows:

- The QR code image.
- The upload URL.
- The current destination folder.
- A folder picker for the destination.
- A list of recent uploads.

### 3.2 Upload view: `/upload`

The phone runs this view. The QR code points to this route. The view shows:

- A file picker.
- Upload progress for the current file.
- A result for each file.

## 4. Destination folder decision

Read this section before building the folder picker.

A browser cannot give the server a host machine path. A desktop browser can read files on its own machine. It cannot write to the server. A phone browser has no access to the host file system.

A Docker container sees only mounted volumes. The server cannot write to a host folder that Docker did not mount.

So "selectable from the browser" means this in version 0:

1. Docker mounts one storage root. The default root is `/data/incoming`.
2. The operator picks a subfolder inside that root in the operator view.
3. The server lists only subfolders of the root.
4. The server rejects any path outside the root.
5. The operator changes the host base folder by editing the Docker volume map and restarting the container.

The server persists the chosen subfolder in a state file. The state file lives at `/data/state.json`. The container keeps the state file when `/data` is a volume.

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
  |     +-- /api/info, /api/qr.png, /api/browse
  |     +-- /api/settings, /api/upload, /api/uploads
  |     +-- request logging
  |
  +-- Destination root /data/incoming
        (mounted volume, subfolder chosen in browser)
  |
Host machine folder ./data/incoming
```

| Component | Responsibility | Stack |
| --- | --- | --- |
| Server | Routes, handlers, logging | Go, `net/http` |
| Storage | Safe path join, unique names, atomic write | Go |
| QR | Build a PNG from the upload URL | Go, `github.com/skip2/go-qrcode` |
| Network info | Choose a LAN address for the QR URL | Go, `net` package |
| UI | Operator view and upload view | Svelte 5, Vite, TypeScript |
| Runtime | Build and run the binary | Docker, multi-stage build |

### 5.1 Overview chart

The chart below shows the main flow.

```mermaid
flowchart TD
    Phone["Phone browser"] -->|"scan QR code"| Server["BFX server<br/>Go in Docker"]
    Operator["Operator browser"] -->|"choose destination folder"| Server
    Server --> QR["QR code"]
    Server --> UI["Svelte UI<br/>embedded in the binary"]
    Server --> Store["Store"]
    Store --> Host["Host folder<br/>./data/incoming"]
```

## 6. Repository layout

```text
bfx/
  cmd/
    bfx/
      main.go            # flags, config, start server. No business logic.
  internal/
    config/
      config.go          # flags, env vars, validation, defaults
    server/
      server.go          # router and HTTP handlers
      middleware.go      # request logging
    store/
      store.go           # path join, unique names, atomic write
    qr/
      qr.go              # upload URL to PNG bytes
    netinfo/
      netinfo.go         # choose a LAN IPv4 address
    web/
      embed.go           # //go:embed dist, SPA handler
      dist/
        .gitkeep         # placeholder. Real files come from the build.
  web/
    package.json
    vite.config.ts
    tsconfig.json
    index.html
    src/
      App.svelte
      main.ts
      lib/
        api.ts          # fetch wrapper
      views/
        OperatorView.svelte
        UploadView.svelte
  scripts/
    smoke.sh             # Phase 3. Docker build plus curl upload check.
  docs/
    bfx-design-plan.md
  Dockerfile
  docker-compose.yml
  justfile
  .dockerignore
  .gitignore
  go.mod
  README.md              # Phase 3. Run instructions.
```

Rules for the layout:

- All Go code stays in `internal/`. Version 0 has no `pkg/` directory. Add `pkg/` only if an external project reuses the code.
- `cmd/bfx/main.go` stays small. It loads config and starts the server.
- The Vite build writes to `web/dist`. The build copies `web/dist` to `internal/web/dist` before `go build`. The Dockerfile does the same copy in its Go stage.
- `internal/web/dist/.gitkeep` keeps the embed pattern valid before the first UI build.

## 7. API

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/healthz` | Return `{ "status": "ok" }`. |
| GET | `/api/info` | Version, advertise URL, root, destination, max upload size. |
| GET | `/api/qr.png` | PNG image. It encodes `/upload`. |
| GET | `/api/browse?path=...` | List subdirectories under the root. Directory names only. |
| POST | `/api/settings` | Set the destination. Body: `{ "destination": "relative/sub/path" }`. |
| POST | `/api/upload` | Multipart form field `file`. Store one file. Return `{ "name": "...", "size": 0 }`. |
| GET | `/api/uploads` | Recent uploads, newest first. In memory only. Cap at 50. |
| GET | `/` and `/upload` | Serve the embedded UI. |

`/api/browse` returns directory names only. It never lists files.

## 8. Upload handling

The server processes one upload request in this order:

1. Limit the request body to the max upload size.
2. Parse the multipart form. Take the `file` part.
3. Use the base name only. Reject an empty name, `.`, and `..`.
4. Write to a temporary file in the destination folder. Copy the file part to the temporary file.
5. Rename the temporary file to a unique final name. If `photo.jpg` exists, use `photo (1).jpg`, then `photo (2).jpg`.
6. Remove the temporary file on any error.
7. Log one line per upload: name, size, duration.

The server streams the file to disk. It does not load the whole file in memory.

## 9. Configuration

Precedence: flag beats env var. Env var beats the default.

| Flag | Env var | Default | Meaning |
| --- | --- | --- | --- |
| `-addr` | `BFX_ADDR` | `:8080` | Listen address inside the container. |
| `-root` | `BFX_ROOT` | `/data/incoming` | Destination root. Must be a mounted volume. |
| `-state-file` | `BFX_STATE_FILE` | `/data/state.json` | Persisted destination. |
| `-max-upload-bytes` | `BFX_MAX_UPLOAD_BYTES` | `1073741824` | Max size per file. Default is 1 GiB. |
| `-advertise-host` | `BFX_ADVERTISE_HOST` | auto | Host part of the QR URL. Auto picks a LAN IPv4 address. |

The server creates the destination folder if it does not exist. It rejects a destination that escapes the root.

## 10. Networking and QR code

The server listens on `BFX_ADDR` on all container interfaces. Compose publishes port `8080:8080` on the host.

The advertise URL has this form:

```text
http://<advertise-host>:8080/upload
```

`netinfo` picks the first non-loopback, non-link-local IPv4 address. Docker NAT and VPNs can break this pick. The operator fixes this with `BFX_ADVERTISE_HOST`. The operator view shows the chosen URL so the operator can check it.

The server uses plain HTTP on the local network.

## 11. Docker

### 11.1 Dockerfile

The Dockerfile has three stages.

1. Node stage: `node:22-alpine`. Run `npm ci`. Run `npm run build`. Output goes to `web/dist`.
2. Go stage: `golang:1.24-alpine`. Copy `web/dist` to `internal/web/dist`. Run `go build -trimpath -ldflags "-s -w"`. Output is a single binary named `bfx`.
3. Final stage: `alpine:3.21`. Run as a non-root user named `bfx`. Copy only the binary. Declare `VOLUME /data`. Expose port `8080`. Add a `HEALTHCHECK` that calls `/healthz`. Set `ENTRYPOINT ["/bfx"]`.

Pin both builder versions in the Dockerfile. Update them at build time, not by hand in code.

The `.dockerignore` excludes `.git`, `node_modules`, `web/dist`, and `internal/web/dist`.

### 11.2 Compose example

```yaml
services:
  bfx:
    build: .
    ports:
      - "8080:8080"
    environment:
      BFX_ROOT: /data/incoming
      BFX_ADVERTISE_HOST: "" # leave empty for auto detection
    volumes:
      - ./data:/data
```

The host folder is `./data/incoming`. The state file is `./data/state.json`. The operator picks a subfolder of `./data/incoming` in the browser. The operator changes the base folder by editing the volume map and restarting the container.

## 12. Local development

The repo uses a `justfile` at the repo root. Run `just --list` to see the recipes.

| Recipe | Action |
| --- | --- |
| `just web` | Build the Svelte app into `web/dist`. |
| `just build` | Build the UI, copy it into `internal/web/dist`, then run `go build`. |
| `just run` | Run the binary with `BFX_ROOT=./incoming`. Serve the embedded UI. |
| `just dev` | Run the Vite dev server. It proxies `/api` and `/healthz` to `localhost:8080`. Run `go run ./cmd/bfx` in a second terminal. |
| `just test` | Run `go test ./...` and the Vitest tests. |
| `just docker` | Build the image as `bfx`. |
| `just compose-up` | Start the container with Compose. |
| `just compose-down` | Stop the container. |

For a phone test on a real network, run the Go binary with `BFX_ROOT=./incoming` and `BFX_ADVERTISE_HOST` set to the host LAN address. The phone and the computer must share the network.

## 13. Tests

### 13.1 Go tests

| Package | Cases |
| --- | --- |
| `internal/store` | Destination join stays under the root, unique names on collision, temporary file cleanup on error. |
| `internal/server` | Upload success, oversize returns `413`, browse outside root returns `400`, valid and invalid settings. |
| `internal/config` | Env var precedence, invalid values return an error. |
| `internal/netinfo` | The code rejects loopback and link-local addresses. |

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
- `internal/web` embed with the `.gitkeep` placeholder.
- `main.go` loads config and serves `/healthz` and the UI shell.

Exit check: `just build` produces a binary. The binary serves the UI shell and `/healthz`.

### Phase 1: Backend core

Deliverables:

- `internal/config` and `internal/store`.
- Handlers: `info`, `browse`, `settings`, `upload`, `uploads`.
- Go tests from section 13.1.

Exit check: `curl` uploads a file into the root. Destination selection works. Oversize files fail.

### Phase 2: UI

Deliverables:

- Operator view: QR image, advertise URL, folder picker, recent uploads.
- Upload view: file picker, progress, per-file result.
- Vitest tests for the API client.

Exit check: a phone scans the QR code, uploads a file, and the file appears in the chosen destination.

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
| Destination | One root, subfolder chosen in browser | Browsers cannot set host paths. Docker mounts volumes only. | A host-side folder picker agent exists. |
| Upload size | One file per request | Simple, testable, streams to disk. | A need for resumable upload appears. |
| QR generation | Server-side PNG | One place builds the URL. Tests can check the PNG bytes. | The UI needs a live QR preview. |
| Downloads | None in version 0 | Version 0 keeps the scope small. | A download need appears. |
| UI stack | Svelte 5, Vite, TypeScript | Small bundle, single-page UI. | The UI grows beyond two views. |
| State | JSON state file, in-memory recent list | No database for version 0. | Multiple containers share storage. |
| Final image | Alpine | Small image with a shell for debugging. | A scratch image becomes safe to debug. |
| Authentication | None in version 0 | Version 0 focuses on the upload flow. | The team adds authentication. |
| File hashing | None in version 0 | Version 0 focuses on the upload flow. | The team adds file hashing. |
| Build runner | `justfile` | One file holds the build recipes. | The team switches build tools. |

## 16. Risks and open questions

Risks:

- LAN address detection can pick the wrong interface. Mitigation: `BFX_ADVERTISE_HOST` override and a visible URL check in the operator view.
- A slow WiFi link has no resume. A dropped upload starts again from zero.
- A host base folder change needs a Compose edit and a restart.
- Version 0 has no authentication. Anyone on the local network can upload. Use version 0 for local testing only.

Open questions with defaults set:

- Is 1 GiB the right default max upload size? Change it with `BFX_MAX_UPLOAD_BYTES`.
- Does version 0 need more than one destination root? The plan says one root.
- Should the operator view also allow a download later? The plan says no for version 0.

These defaults let work start without waiting for answers.

## 17. Next step

Build Phase 0 only. Stop after the scaffold passes its exit check. Review the API contract in section 7 before Phase 1.
