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

1. Open `http://localhost:6173` on the computer. It shows the upload page
   and the files stored so far.
2. On the phone, on the same network, open `http://<computer-LAN-IP>:6173/upload`
   and pick a file to upload.

> There is no authentication yet. Anyone on the local network can upload —
> use bfx only on a trusted LAN.

## Building from source

Requires Go (see `go.mod`), Node 22, and [`just`](https://github.com/casey/just):

```bash
just build   # build the web UI, embed it, and produce build/bfx
just run     # build and run
```

## Development

```bash
just test    # Go tests + web (Vitest) tests
just lint    # golangci-lint, ESLint, svelte-check
just dev     # Vite dev server (run `go run .` in a second terminal)
```

## License

[MIT](LICENSE)
