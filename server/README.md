# LinkFlow server

A small Go program that replaced the LinkFlow WordPress plugin (December 2026). It runs on
vmcloud1 at **https://linkflow.controll.co.za** and does four things:

1. the JSON API that the desktop app and the online app use (workspace, sign-in, devices, daily verse/quote);
2. Google sign-in for both apps;
3. the desktop app's update feed (from this repository's public GitHub releases);
4. the online app itself: the same React app as the desktop, served as plain static files.

Plain Go (`net/http`, `html/template`), SQLite through the pure-Go `modernc.org/sqlite` driver, no
C compiler needed, one binary. Same build/deploy pattern as the Controll Support portal
(`D:\VS Code\Controll Support`).

## Layout

```text
server/
├── cmd/linkflow/          main: settings from environment, nightly database copy, HTTP server
├── internal/app/          routes, auth, Google sign-in, workspace, validator, feeds, online app
├── internal/store/        SQLite access + embedded migrations (migrations/*.sql)
└── deploy/                systemd unit, Hestia nginx proxy templates, env.example, set-secret.sh
```

## API

The paths of the old plugin are kept (`/wp-json/linkflow/v1/...`) so the apps' request code did
not have to change. Everything except the update feed and the Google start needs a signed-in user.

| Method and path | What it does |
| --- | --- |
| `GET /auth/google/start?client=desktop\|web` | Starts Google sign-in (PKCE). `desktop` ends in a `linkflow://auth-callback?token=…&restUrl=…` hand-off page; `web` sets the browser sign-in cookie and goes to `/`. |
| `GET /auth/google/callback` | Google's redirect URI (the only one to register). |
| `GET …/desktop/google/start` | Old desktop start path; redirects to `/auth/google/start?client=desktop`. |
| `POST …/desktop/session` | Old username/password exchange: now **410 Gone** (`linkflow_password_signin_removed`). |
| `DELETE …/desktop/session` | Sign out: revokes the device token used (or ends the browser sign-in). 204. |
| `GET …/desktop/devices` / `DELETE …/desktop/devices/{id}` | List / revoke the user's desktop devices. |
| `GET …/me` | `{id, displayName, email, avatarUrl}`. |
| `GET …/workspace` | `{workspace, version, updatedAt}`; `workspace: null, version: 0` before the first save. |
| `POST …/workspace` | Whole document, header `X-LinkFlow-Version: <last seen>`. Wrong version → **409** `linkflow_conflict` with `data.currentVersion`. Bad document → 400 with the plugin's error codes. Each save bumps the version and keeps a revision (last 20). |
| `GET …/workspace/revisions`, `POST …/workspace/revisions/{v}/restore` | Recovery points; restore saves the old version as the newest. |
| `GET …/daily-inspiration?type=quote\|verse` | ZenQuotes / YouVersion (with key) or bible-api.com; cached per day in memory. |
| `GET …/desktop/latest-release?current_version=x` | Tauri updater: 204 when up to date, else the manifest (signature read from the `*-setup.exe.sig` asset). Release cached 10 minutes. |
| `GET …/desktop/latest-release/download?asset=name` | Redirects to the GitHub download (or streams it when `GITHUB_TOKEN` is set). |
| `GET /`, `/assets/*` | The online app (signed in) or the sign-in page; files from `WEB_DIR`. |
| `GET /logout?t=<csrf>` | Ends the browser sign-in. |
| `GET /healthz` | `ok`. |

Authentication:

- **Desktop:** a 64-hex device token in `X-LinkFlow-Token` (shared hosts strip `Authorization`;
  `Authorization: Bearer` is also accepted). Only its SHA-256 hash is stored (`devices`). The app
  keeps the raw token in Windows Credential Manager.
- **Online app:** an HttpOnly, SameSite=Lax cookie `lf_session` (hash stored in `web_sessions`,
  30 days) plus its CSRF token, which the page hands the app as `linkflowConfig.nonce` and the app
  sends as `X-WP-Nonce` (the header name it already used with WordPress). Cookie without the right
  header → 401.
- CORS: `tauri://localhost`, `http://tauri.localhost`, `https://tauri.localhost` only. Every
  `X-LinkFlow-*` header the app sends or reads must be listed in `allowDesktopOrigin()`.

The workspace validator (`internal/app/sanitize.go`) is a line-by-line port of the plugin's
`sanitize_workspace()`: same limits (100 sections, 5,000 links, 500 to-dos, 2,000 timesheet
sessions, 20 widgets), same defaults and clamps, same error codes, and the same rule that
`todos`, `timesheet`, `panelLayout`, `sessionStartedAt` and `pausedElapsedMs` missing from a save
keep their stored value (so an older client cannot wipe them). Links are checked for HTTP/HTTPS
syntax only; they may point at localhost, private networks and custom ports.

## Settings

Environment variables (on the server: `/home/controll1/apps/linkflow/.env`, mode 600; locally a
`.env` in the working folder is read too). See [`deploy/env.example`](deploy/env.example).

| Variable | Default | Notes |
| --- | --- | --- |
| `ADDR` | `127.0.0.1:8099` | 8097 is the support portal, 8098 is taken. |
| `DATA_DIR` | `./data` | `linkflow.db` plus `backup/` (a `VACUUM INTO` copy a day, 7 kept). |
| `WEB_DIR` | `./web` | The built online app (`npm run build:web` → `linkflow-dashboard/dist-web/`). |
| `BASE_URL` | `http://localhost:8099` | Public address; used for the redirect URI and the apps' REST address. |
| `TIMEZONE` | `Africa/Johannesburg` | "Today" for the daily verse/quote. |
| `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | — | Existing client in Google Cloud project "Controll login WP MS and Google". Sign-in is off until both are set. |
| `ALLOWED_EMAILS` | (anyone) | Comma-separated addresses and `@domain`s that may sign in. Blank = any Google account with a verified email. |
| `YOUVERSION_APP_KEY` | — | Optional official Verse of the Day. |
| `GITHUB_REPO` / `GITHUB_TOKEN` | `vincentrathbone-web/linkflow-dashboard` / — | The repository is public, so no token is needed. |

Secrets go into `.env` only with `deploy/set-secret.sh` (reads the value hidden). Never put them
in this repository, a chat or `HANDOVER.md`.

## Build and test

```powershell
cd server
go test ./...
go vet ./...
```

The tests cover the workspace contract (versions, 409, revisions, restore, older-client field
keeping, every refusal code), the validator, device tokens and revocation, browser sessions and
CSRF, CORS, static files, Google sign-in against a fake token endpoint (PKCE, nonce, state,
verified email, allow list), the update feed against a fake GitHub and the daily feeds.

Run locally (with a built online app):

```powershell
cd linkflow-dashboard; npm run build:web; cd ..\server
$env:WEB_DIR = '..\linkflow-dashboard\dist-web'; go run ./cmd/linkflow
```

Google sign-in locally needs `http://localhost:8099/auth/google/callback` registered on the
OAuth client and the client ID/secret in `server/.env` (git-ignored).

Linux build for vmcloud1:

```powershell
cd server
$env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
go build -trimpath -ldflags "-s -w" -o bin/linux/linkflow ./cmd/linkflow
Remove-Item Env:GOOS, Env:GOARCH, Env:CGO_ENABLED
```

## Go-live on vmcloud1 (ask the owner before each step)

Facts checked read-only on 2026-12-15: ports 8097 (support) and 8098 are in use, 8099 is free;
`/home/controll1/apps/` holds `support`. Server address 102.218.215.205; DNS is the Cloudflare
zone `controll.co.za`.

| # | Step | Undo |
| --- | --- | --- |
| 1 | **Google:** the owner adds `https://linkflow.controll.co.za/auth/google/callback` (and `http://localhost:8099/auth/google/callback` for local tests) as Authorized redirect URIs on the existing OAuth client. | Remove the URIs. |
| 2 | **DNS:** Cloudflare A record `linkflow` → 102.218.215.205, **DNS only** (grey cloud) so Let's Encrypt works. | Delete the record. |
| 3 | **Web proxy:** copy `deploy/nginx/linkflow.tpl` and `.stpl` to `/usr/local/hestia/data/templates/web/nginx/` (root, 644); `v-add-web-domain controll1 linkflow.controll.co.za 102.218.215.205 yes none`; `v-change-web-domain-proxy-tpl controll1 linkflow.controll.co.za linkflow`; `v-add-letsencrypt-domain controll1 linkflow.controll.co.za`; `v-add-web-domain-ssl-force controll1 linkflow.controll.co.za`; `nginx -t`. | `v-delete-web-domain controll1 linkflow.controll.co.za`; remove the two templates. |
| 4 | **App folder:** `/home/controll1/apps/linkflow` (controll1, 750) with `linkflow` (755), `web/` (contents of `dist-web/`), `data/` (750), `.env` (600, from `env.example`, `GOOGLE_CLIENT_ID` filled). Set the secret with `bash /root/linkflow-set-secret.sh GOOGLE_CLIENT_SECRET` (copy of `deploy/set-secret.sh`; `/root/set-secret.sh` is the support portal's). On go-live it was copied server-side from the support portal's `.env` (same OAuth client). | Remove the folder. |
| 5 | **Service:** copy `deploy/linkflow.service` to `/etc/systemd/system/`, `systemctl daemon-reload`, `systemctl enable --now linkflow`; check `https://linkflow.controll.co.za/healthz` → `ok`, `/` shows the sign-in page, `GET /wp-json/linkflow/v1/workspace` → 401. | `systemctl disable --now linkflow`; remove the unit. |
| 6 | **Test:** the owner signs in to the online app with Google; then installs desktop 0.2.0 (below) and signs in there. | — |

Backups: the server's nightly restic backup of `/home/controll1` picks up `data/backup/*.db`
(consistent copies); do not rely on it copying the live `linkflow.db`.

### Later updates of the server

Build the Linux binary and/or `npm run build:web`, copy them up (`scp` to `/tmp`), then as root:
`install -o controll1 -g controll1 -m 755 /tmp/linkflow /home/controll1/apps/linkflow/linkflow`
and/or replace `web/` with the new `dist-web/` contents, then `systemctl restart linkflow`.
Migrations run by themselves at start-up and only when a new `internal/store/migrations/*.sql`
file exists.

## Desktop release (0.2.0 and later)

The desktop app's updater asks `https://linkflow.controll.co.za/wp-json/linkflow/v1/desktop/latest-release`
(set in `src-tauri/tauri.conf.json` since 0.2.0). Installs of 0.1.24 and older still ask the old
`controll.co.za` address, which answers 404 since the plugin disappeared, so **every existing
install needs one manual install of 0.2.0**; later versions update themselves again.

1. Server live and Google sign-in working in the online app.
2. Set `TAURI_SIGNING_PRIVATE_KEY` (the key itself, not a path) and
   `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` from `~/.tauri-keys/linkflow-updater.key` (+ `.pub`, password in `~/.tauri-keys/linkflow-updater.password.txt`; backed up in the private `Signing-keys` repo, `LinkFlow/windows-updater/`). The 0.2.0 key is new (ID
   `8F8F5B8717C396B8`); the earlier key was lost.
3. `cd linkflow-dashboard; RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc npx tauri build --target x86_64-pc-windows-msvc` → installers under
   `src-tauri/target/x86_64-pc-windows-msvc/release/bundle/` (`nsis/*-setup.exe` and `.sig`).
4. Install it over 0.1.24 on the PC with the most up-to-date data **first**: the old saved session
   (pointing at controll.co.za) is cleared, the user signs in with Google, and because the new server
   has no workspace yet, that PC's local copy becomes the first cloud save. Devices that sign in
   afterwards receive the server copy and replace their local one.
5. `gh release create v0.2.0` with the `*-setup.exe` and `*-setup.exe.sig` assets (the feed looks for
   those suffixes).
6. `systemctl restart linkflow` (or wait 10 minutes for the release cache), then check
   `…/desktop/latest-release?current_version=0.1.24` → 200 with a signature, and
   `current_version=0.2.0` → 204.
