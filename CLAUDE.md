# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

`AGENTS.md` holds the binding product/release rules for this project. Read it (and `HANDOVER.md`) before changing anything; this file adds the operational detail behind it.

## What this is

One React codebase serving two clients over one data service:

- `linkflow-dashboard/src/` — shared React 19 + Vite + Tailwind 4 interface.
- `linkflow-dashboard/src-tauri/` — Rust/Tauri v2 Windows shell (the primary client).
- `server/` — the LinkFlow server: a Go app (standard library HTTP, pure-Go SQLite) on vmcloud1 at `https://linkflow.controll.co.za`. JSON API, Google sign-in, device tokens, revision history, the desktop update feed, and the online version as static files. It replaced the WordPress plugin in December 2026 (the plugin is in git history only).

Private-only by design: no public workspaces, no anonymous endpoints, no shared tab. Everything is scoped to a user signed in with Google.

## Commands

Server (from `server/`):

```bash
go test ./...         # the server's test suite
go vet ./...
```

Frontend (from `linkflow-dashboard/`):

```bash
npm run lint          # tsc --noEmit (3 errors already exist on master; see HANDOVER.md)
npm run build:web     # -> linkflow-dashboard/dist-web/ (online version, served from the server's WEB_DIR)
npm run build:desktop # -> linkflow-dashboard/dist/ (Tauri frontend)
npm run tauri:dev     # dev shell; runs `npm run dev` on port 3000 first
```

Windows production installer — must use Tauri's packager, and must force the MSVC target **and** the MSVC toolchain on this workstation (the default GNU toolchain makes `windres`/`dlltool.exe` fail):

```bash
RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc npx tauri build --target x86_64-pc-windows-msvc
```

Signing key: `~/.tauri-keys/linkflow-updater.key` (+ `.pub`, password in `~/.tauri-keys/linkflow-updater.password.txt`; backed up in the private `Signing-keys` repo, `LinkFlow/windows-updater/`).

Output lands in `linkflow-dashboard/src-tauri/target/x86_64-pc-windows-msvc/release/bundle/`. Server deploy and desktop release steps: `server/README.md`.

## Data flow

**Auth.** Google only. The desktop app opens `BASE_URL/auth/google/start?client=desktop` in the system browser; the callback issues a 256-bit hex device token and hands it to the app via `linkflow://auth-callback?token=…&restUrl=…`. The server stores only its SHA-256 hash (`devices`); Tauri stores the raw token in Windows Credential Manager (service `za.co.controll.linkflow`, via `save_desktop_session`/`load_desktop_session` in `src-tauri/src/lib.rs`). Requests authenticate with `X-LinkFlow-Token`. The online version signs in at `/auth/google/start?client=web` → HttpOnly `lf_session` cookie; the page injects `window.linkflowConfig` with `restUrl`, `nonce` (the session's CSRF token, sent as `X-WP-Nonce`), `user` and `logoutUrl`. `linkflowApi.ts` picks the auth mode from whichever fields are present, so both clients share one request path.

**Writes.** React state and localStorage update immediately; an 800 ms debounce in `App.tsx` then sends the *entire* workspace document to `POST /wp-json/linkflow/v1/workspace` with `X-LinkFlow-Version`. The server compares that against the stored version and returns 409 on mismatch; on success it bumps the version, writes a revision, and prunes to 20 — all in one SQLite transaction. Do not change this verb or replace the write path with polling.

**Reads.** A single cache-busted `GET /workspace` at initialization. There is no downward sync for an already-open client — do not describe it as if there were. When the server has no workspace yet (`workspace: null`), the app's local copy becomes the first save.

## Constraints that are easy to break

- **Stored bookmarks may point at localhost, private networks, and custom ports.** `sanitizeWorkspace()` (`server/internal/app/sanitize.go`, a port of the plugin's `sanitize_workspace()`) validates HTTP/HTTPS syntax only.
- **CORS.** `allowDesktopOrigin()` whitelists `tauri://localhost` and `http(s)://tauri.localhost` and must allow/expose every `X-LinkFlow-*` header the client uses. Adding a new custom header means updating that list.
- **Schema changes** only through a new `server/internal/store/migrations/NNN_*.sql`; migrations run at start-up.
- **Versions are independent.** Server `Version` in `server/internal/app/app.go`. Desktop version must be updated in all three of `linkflow-dashboard/package.json`, `src-tauri/Cargo.toml`, and `src-tauri/tauri.conf.json`.
- **Retired address.** `controll.co.za` (the old plugin) no longer serves LinkFlow; `linkflowApi.ts` clears saved sessions pointing there.
- **vmcloud1 and DNS changes need the owner's go-ahead each time.** Secrets only via `server/deploy/set-secret.sh`, never in the repo or chat.

## Temporary diagnostics

`SyncDiagnosticsPanel.tsx` + `lib/syncDiagnostics.ts` on the client and `diagnostics()`/`diagResponse()` in `server/internal/app/app.go` form a deliberately verbose, always-visible sync console (500 entries in localStorage, correlated by `X-LinkFlow-Request-ID`). It is scaffolding for diagnosing the POST path and is meant to be removed or hidden behind a support mode once downward sync is verified.

Redaction happens at the logging boundary in `sanitizeForLog()` (key-name matching plus `Bearer` and URL-parameter patterns) before anything is persisted or displayed. Any new logging must route through `logSync` so it inherits that, and must never log a usable password, token, authorization value, or nonce. The server's diagnostics never include tokens or nonces.

## Documentation duty

Every substantive change updates `README.md`, `Changelog.md`, `HANDOVER.md`, and the relevant component README (`linkflow-dashboard/README.md`, `server/README.md`) — including version, deployment steps, pending work, and lessons learned. Update `AGENTS.md` when a product boundary or release process changes. Verify `go test`, `npm run lint`, the Vite builds and native artifact paths before reporting anything complete.
