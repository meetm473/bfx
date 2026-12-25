# bfx

[![CI](https://github.com/meetm473/bfx/actions/workflows/lint.yaml/badge.svg)](https://github.com/meetm473/bfx/actions/workflows/lint.yaml)
[![tests](https://github.com/meetm473/bfx/actions/workflows/test.yaml/badge.svg)](https://github.com/meetm473/bfx/actions/workflows/test.yaml)

bfx (Browser File Exchange) sends files from a phone to a computer over your
local network, through the browser. It is a single Go binary with the web UI
embedded in it. No account, app install, or cloud service is needed — run it
on the computer, open the URL on the phone, and upload.

## Quick start

Prebuilt binaries will be published under [Releases](https://github.com/meetm473/bfx/releases).
Download `bfx` for your platform, then run it:

```bash
./bfx                            # listen on port 6173
./bfx --serverPort 9000          # listen on port 9000 (-P)
```

Uploaded files are saved flat in `~/bfx/data` (created if missing), up to
20 MiB per file by default.

1. Open `http://localhost:6173` on the computer. Click the key button — it
   shows a 6-digit pass number. Only one host browser holds the key button
   at a time; on another device it reappears once the first browser closes
   (within about a minute).
2. On the phone, on the same network, scan the QR code shown next to the
   pass number (or open `http://<computer-LAN-IP>:6173/upload` and enter
   the pass number shown on the computer), and pick a file to upload.

> Pass numbers and upload sessions last 30 minutes and clear on restart.
> API checks, for example:
>
> ```bash
> curl -X POST http://localhost:6173/api/passcode/verify \
>   -H 'Content-Type: application/json' -d '{"passcode":"123456"}'
> ```

## Building from source

Requires Go (see `go.mod`), Node 22, and [`just`](https://github.com/casey/just):

```bash
just build   # build the web UI, embed it, and produce build/bfx
just run     # build and run
```

## Docker

```bash
docker compose up --build
```

Runs the same binary in a container on port 6173, with uploads stored in
`./data`. Open the operator page through the computer's LAN address
(e.g. `http://192.168.1.10:6173`): the QR code encodes the address used
to open it, so it stays reachable from a phone instead of pointing at
the container IP.

## Plain HTTP on the LAN

bfx serves plain HTTP — no certificates to install on any phone or desktop.
Traffic (pass numbers, session tokens, uploads) is unencrypted, so run it
only on a trusted local network.

## Development

```bash
just test    # Go tests + web (Vitest) tests
just lint    # golangci-lint, ESLint, svelte-check
just dev     # Vite dev server (run `go run .` in a second terminal)
```

## License

[MIT](LICENSE)
