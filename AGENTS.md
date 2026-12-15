# LinkFlow agent instructions

## Product boundaries

- LinkFlow is private-only. Do not add public workspaces, public URLs, anonymous endpoints, or a Shared tab.
- The LinkFlow server (`server/`, a Go app with its own SQLite database on vmcloud1, `https://linkflow.controll.co.za`) is the cloud identity/data service. It replaced the WordPress plugin in December 2026; do not reintroduce WordPress as a dependency.
- Sign-in is Google only (OpenID Connect with PKCE, standard library). The owner decides who may sign in through `ALLOWED_EMAILS`.
- Tauri is the primary Windows interface. The online version is the same React build, served by the server as static files.
- All workspace and device operations must remain scoped to the signed-in user.

## Cloud contract

- Desktop and online changes write through authenticated `POST /wp-json/linkflow/v1/workspace` requests after the current 800 ms debounce. The `/wp-json/linkflow/v1/` paths are kept from the plugin on purpose.
- Desktop: device credentials in `X-LinkFlow-Token` (shared hosting may strip `Authorization`); only the token's SHA-256 hash is stored. Online: the `lf_session` cookie plus its CSRF token in `X-WP-Nonce`; a cookie without the right header is refused.
- Preserve `X-LinkFlow-Version` optimistic concurrency (409 on a stale write) and the bounded revision history (20).
- Preserve the validator's rule that `todos`, `timesheet`, `panelLayout`, `sessionStartedAt` and `pausedElapsedMs` missing from a save keep their stored value, so an older client cannot wipe newer fields.
- While the temporary diagnostic release is active, preserve correlated `X-LinkFlow-Request-ID` logging and redact all passwords, tokens, authorization values, nonces, and secrets.
- Do not introduce polling as a substitute for diagnosing or fixing the POST write path.
- Downward sync (server to an already-open client) is intentionally startup-only, not continuous. The desktop app is the primary, authoritative client; its debounced `POST` is the real-time synchronization contract, and the server exists as the recovery/device-switch path so a user moving to another device or the online version sees their last-saved state instead of starting over. Do not add continuous polling/push to "fix" this without a concrete multi-device-concurrent-editing requirement.
- Stored bookmarks may target localhost, private networks, or custom ports. Validate HTTP/HTTPS syntax only.
- Every `X-LinkFlow-*` header the app sends or reads must be listed in the server's CORS answer (`allowDesktopOrigin()`).

## Server operations

- Ask the owner before every change on vmcloud1 and every DNS change. Read-only checks are fine.
- Never put passwords, keys or tokens in the repository, a chat, or `HANDOVER.md`. Secrets live in the server's `.env` (mode 600) and are set by the owner with `server/deploy/set-secret.sh`.
- Database changes only through a new file in `server/internal/store/migrations/`; never edit an applied migration.

## Versions and releases

- Keep server and desktop versions independent and explicit: server `Version` in `server/internal/app/app.go`; desktop in all three of `linkflow-dashboard/package.json`, `src-tauri/Cargo.toml`, and `src-tauri/tauri.conf.json`.
- Preserve prior installers (GitHub Releases).
- Use `tauri build --target x86_64-pc-windows-msvc` on this workstation; do not hand off a direct Cargo build as the production app.
- A desktop release needs the `*-setup.exe` and `*-setup.exe.sig` assets on the GitHub Release; the server's update feed looks for those suffixes.
- Verify `go test ./...` and `go vet ./...` (server), `npm run lint` and both Vite builds (`build:web`, `build:desktop`), and native artifact paths before reporting completion.

## Documentation

- After every substantive change, update `README.md`, `Changelog.md`, `HANDOVER.md`, and the relevant component README (`linkflow-dashboard/README.md`, `server/README.md`).
- Record version changes, deployment steps, pending work, and lessons learned.
- Keep documentation truthful about synchronization direction and frequency. A startup GET is not continuous downward synchronization.
- Update this `AGENTS.md` whenever a product boundary, architectural decision, or release process changes.
- Never call a release complete while its documentation still describes an obsolete authentication or synchronization flow.

## Handoff

- Lead with verified artifacts and exact paths.
- Separate completed work from deployment/testing still required.
- When coding is complete, suggest the next safe verification step.
