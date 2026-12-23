# LinkFlow handover

Last updated: 2026-12-24

Status/pending/lessons digest for the next developer or agent. Client-facing notes are in
[`Changelog.md`](./Changelog.md); per-release detail in [`linkflow-dashboard/README.md`](./linkflow-dashboard/README.md)
(desktop) and [`server/README.md`](./server/README.md) (server: API, settings, go-live, release).

## Status (2026-12-15)

- **The WordPress plugin is gone and has been replaced by a Go server (live since 2026-12-15, Google sign-in working).**
  In December 2026 the plugin and its tables were found missing from controll.co.za — not in any
  database on vmcloud1 nor in the pre-move dump of the 5 Nov 2026 move — so LinkFlow sign-in, sync
  and updates have been broken since about early November. controll.co.za is now a static Astro site
  on Cloudflare (WordPress only behind it for back-office paths). The owner chose (2026-12-15) a Go
  app with its own SQLite database on vmcloud1 at `https://linkflow.controll.co.za`, Google-only
  sign-in, reusing the Google OAuth client of project "Controll login WP MS and Google".
- **Server 1.0.0** (`server/`): every route the apps use (see `server/README.md`), with tests
  (`go test ./...` green). Smoke-tested locally on 2026-12-15 with the real online build: sign-in
  page, app page with injected config and CSP (no console errors), onboarding skip → `POST
  /workspace` 200, a new task stored server-side (version 3) and still there after reload, CORS
  preflight from `http://tauri.localhost` 204, old Google start path redirect, and the update feed
  against the **real** public GitHub release (manifest with signature for `current_version=0.1.23`,
  download → 302 to GitHub). Real Google sign-in on the live server tested OK on 2026-12-15 (online version).
- **Desktop 0.2.0** (versions bumped in all three files): Google-only sign-in screen (server address
  under "Advanced", default `https://linkflow.controll.co.za`), saved sessions pointing at
  `controll.co.za` are cleared at start-up, updater endpoint moved to the new server. `npm run
  build:desktop` and `build:web` pass. Signed installer built 2026-12-15 (`LinkFlow_0.2.0_x64-setup.exe`
  + `.sig`) with a **new updater key** (ID `8F8F5B8717C396B8`; the 2026-09-23 key could not be
  found anywhere, and 0.2.0 needs a manual install anyway, so the owner chose a new key). Published as GitHub release
  `v0.2.0`. **Not tested hands-on yet.**
- **Desktop 0.2.1** (2026-12-16): fixes a false "could not authenticate" error on the sign-in screen
  after sign-out. GitHub release `v0.2.1`; 0.2.0 installs update themselves to it.
- **vmcloud1 unreachable (seen 2026-12-24 00:47-00:55 SAST):** ping and ports 22, 80, 443 and 8083 on 102.218.215.205 get no
  answer; `linkflow.` and `support.controll.co.za` give Cloudflare 522 (so it is not only this PC's connection).
  Cause unknown; the owner must look in the provider's control panel. Until it is back there is no sign-in, sync or update feed.
- **Desktop 0.2.2** (2026-12-24): the realistic cat. Signed installer, signature checked against the app's public key;
  GitHub release `v0.2.2`. The update feed could not be checked because the server was down.
- **Realistic cat companion** (2026-12-23, in desktop 0.2.2, **not in the online version yet**): a
  pre-rendered 3D cat (`src/cat/`, details in `linkflow-dashboard/README.md`, how to re-render in
  `linkflow-dashboard/tools/cat/README.md`). Second version the same day: longer, leaner body and hand-posed
  movements the owner approved on a preview page; cards, link tiles, To-Do List and Timesheet are now all things to
  climb, land on and push. The old engine, animator and drawn SVG cat are gone (git history).
  Tested in headless Edge on a production build with a mock server: 25 simulated minutes at 960, 1360 and
  1920 px wide with scrolling, collapsing sections, tab changes and pick-ups; real mouse input for clicking
  through the cat, carrying, chasing and reaching; Light and Dark theme; reduced motion.
  Flicker the owner saw in the test version fixed on 2026-12-24 (see "Why the cat flickered" below).
- `wordpress-plugin/`, `package.ps1` and `block-elementor.md` were removed (in git history).
- The old data may still turn up on the previous host (Cyber Circuit / rs60); the owner is looking.
  Until then every user's desktop app holds its own local copy: on first sign-in against the empty
  new server that copy becomes the first cloud save (see "Go-live order" below).

- **Go-live on vmcloud1 (done 2026-12-15, owner's go-ahead):**
  - DNS: Cloudflare zone controll.co.za (`0b589e0f8574030d048360cdde7c1ed2`), A `linkflow` →
    102.218.215.205, DNS only (grey cloud), TTL auto, record ID `a11d388a2fdc25bf7e6b2eba31c28d2b`.
    Undo: delete that record.
  - Web domain: templates `linkflow.tpl/.stpl` in `/usr/local/hestia/data/templates/web/nginx/`
    (root, 644); `v-add-web-domain controll1 linkflow.controll.co.za 102.218.215.205 yes none`, proxy
    template `linkflow`, Let's Encrypt + forced HTTPS. nginx -t OK, controll.co.za still 200.
    Undo: `v-delete-web-domain controll1 linkflow.controll.co.za`, remove the two templates.
  - App: `/home/controll1/apps/linkflow` (controll1, 750): `linkflow`, `web/` (online build),
    `data/`, `.env` (600; `GOOGLE_CLIENT_ID` copied from the support portal's `.env`, same OAuth
    client). `GOOGLE_CLIENT_SECRET` copied server-side from the support portal's `.env` on
    2026-12-15 (owner's choice; never shown in chat) — both apps share one OAuth client, so rotating
    that secret means updating both `.env` files. Secret script at `/root/linkflow-set-secret.sh` (the support
    portal's `/root/set-secret.sh` is a different script — do not mix them up).
  - Service `linkflow` enabled and running: `/healthz` ok, `/` 200 (sign-in page), `/workspace`
    401 unauthenticated, update feed 200 for `current_version=0.1.23`. Undo: `systemctl disable --now linkflow`, remove the unit and folder.
  - Google (2026-12-15, with the owner in the browser): redirect URIs
    `https://linkflow.controll.co.za/auth/google/callback` and `http://localhost:8099/auth/google/callback`
    added to "Web client 1" (the old `controll.co.za/wp-json/.../desktop/google/callback` URI is still
    listed; harmless, can be removed later). Online sign-in tested: Google account chooser → app
    loaded, `/me` 200.
  - **The test sign-in saved an EMPTY workspace** for the owner's account (version 1, no links): a
    fresh browser with no local data and a null server workspace pushes its empty state as the first
    save. A desktop app that signs in afterwards **loads the server copy and replaces its local
    links**. The owner chose to keep it: users were asked to back up their workspaces locally first.

## Open tasks

1. **First desktop sign-in overwrites local data with the server copy** (see the empty workspace
   above). Consider an app guard before or after 0.2.0: do not push an empty first save, and/or
   ask before replacing a non-empty local workspace with a server copy. Restore point: the backups
   users made, or revisions via `/workspace/revisions`.
2. **Decide `ALLOWED_EMAILS`** (blank = any verified Google account may create a private workspace).
3. **Desktop 0.2.0 hands-on test.** Released 2026-12-15 as GitHub release `v0.2.0`
   (`LinkFlow_0.2.0_x64-setup.exe` + `.sig`); feed checked: `current_version=0.1.24` → 0.2.0 manifest
   with signature, `0.2.0` → 204, download → 302 to GitHub. Every existing install (0.1.24 or older)
   needs one manual install. Not yet installed and tried by hand.
4. If the old WordPress data is found: write a one-off import (old tables `wp_linkflow_workspaces`
   etc., mapped to users by email) — not built yet.
5. `npm run lint` reports 3 type errors that already exist on master (`App.tsx` spread of `any`,
   `SortBoard.tsx` `key` prop) — looks like missing `@types/react`/`@types/react-dom` in
   devDependencies; Vite builds are unaffected.
6. Carried over: confirm 0.1.23's Google avatar and widget-overflow fade and 0.1.24's link-tile wrap
   live; `npm run tauri:dev` hang (undiagnosed); copy signed installers to a root `dist/` after
   `tauri build`; reconfirm the YouVersion key (now `YOUVERSION_APP_KEY` in the server `.env`).

7. **Finish the 0.2.2 release once vmcloud1 answers** (owner approved desktop and online on 2026-12-24): put the online
   build up (packed as `server/bin/web-2026-12-24.tgz`, git-ignored; or `npm run build:web`), keeping the old `web/` as a
   copy, `systemctl restart linkflow`, then check `latest-release?current_version=0.2.1` → 200 with a signature,
   `0.2.2` → 204, and the cat in the online version.
8. **A stray `D:\VS Code\package.json`** (outside this repo) sets a `browserslist` that needs
   `@wordpress/browserslist-config`, so Vite here fails with "Cannot find module". Until that file is
   cleaned up, set `BROWSERSLIST=defaults` in the environment for `npm run dev` and both builds.

## How to build, test and release

- Server: `cd server; go test ./...; go vet ./...`. Linux binary: `GOOS=linux GOARCH=amd64
  CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/linux/linkflow ./cmd/linkflow`.
- Frontend: `cd linkflow-dashboard; npm ci; npm run lint; npm run build:web; npm run build:desktop`.
- Desktop installer: `npx tauri build --target x86_64-pc-windows-msvc` with
  `TAURI_SIGNING_PRIVATE_KEY` (the key text, not a path) and `TAURI_SIGNING_PRIVATE_KEY_PASSWORD`
  set from `~/.tauri-keys/linkflow-updater.key` (+ `.pub`, password in `~/.tauri-keys/linkflow-updater.password.txt`; backed up in the private `Signing-keys` repo, `LinkFlow/windows-updater/`), and `RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc` → `gh release create`
  with `*-setup.exe` + `*-setup.exe.sig` → `systemctl restart linkflow` → curl-check
  `…/desktop/latest-release?current_version=<previous>` → 200.
- Server update: copy the new binary and/or `dist-web/` to `/home/controll1/apps/linkflow/`,
  `systemctl restart linkflow`.
- Commit and push to `master` (direct commits, no PR — repo convention).

## Go-live order (why it matters)

Online first, then the desktop. Install 0.2.0 on the PC with the most complete data **first**: the
new server has no workspaces, so the first device to sign in uploads its local copy; devices that
sign in later receive the server copy and replace their local one.

## Key decisions and why

- **Go + SQLite on vmcloud1, not WordPress and not Cloudflare Worker + D1** (owner, 2026-12-15):
  WordPress is overkill for a JSON store and its loss is what broke LinkFlow; the owner wants the
  data on their own server. Same stack and deploy pattern as the support portal (support.controll.co.za).
- **API paths kept as `/wp-json/linkflow/v1/…`** so the apps' request code, CORS headers and the
  diagnostics console did not need to change.
- **One Google redirect URI** (`/auth/google/callback`) for both apps; which app started it rides in
  a short-lived HttpOnly cookie with state, nonce and the PKCE verifier.
- **Online version auth = cookie + CSRF token sent as `X-WP-Nonce`** — the app already sent that
  header for WordPress, so `linkflowApi.ts` needed no request-path change.
- **No GitHub token**: the release repository is public, so the update feed reads the latest release
  anonymously (10-minute cache keeps it far below GitHub's 60 requests/hour) and the download simply
  redirects to GitHub. `GITHUB_TOKEN` remains possible should the repo go private.
- **Validator ported line by line** from the plugin (limits, defaults, error codes, older-client
  field fallbacks) so stored documents keep exactly the same shape. Dropped one WordPress quirk:
  `sanitize_text_field` removing `%xx` sequences from text.
- **Tailwind `important` kept** in `index.css` even though the WordPress isolation reason is gone:
  removing it would change which rule wins across the app (see the cascade lesson below).
- **The cat is pre-rendered pictures, not live 3D** (2026-12-23): it is only ever seen from the side at
  about 100 px, so real fur rendered once in Blender looks better than anything WebGL can do at that size,
  and costs almost nothing while it sits on screen all day. It also avoids WebGL fallbacks and CSP
  changes. The model is CC BY 4.0: **keep the credit line in Settings > Virtual Pet**.
- **Port 8099** (8097 = support portal, 8098 taken).

## Architecture — essentials not obvious from the code

- Desktop is the primary, authoritative client: an 800ms-debounced `POST /workspace` is the real sync
  path. The server is read once (cache-busted `GET`) at startup only — no polling, no push. This is
  deliberate (recovery/device-switch path), not a gap to fix. See `AGENTS.md`.
- Device tokens are stored only as SHA-256 hashes; the raw token lives in Windows Credential
  Manager. Requests use `X-LinkFlow-Token`, not `Authorization`.
- A save runs version check, write, revision insert and prune in one SQLite transaction on a single
  connection, so two near-simultaneous saves cannot both win.
- The server writes a `VACUUM INTO` copy of the database once a day to `data/backup/` (7 kept);
  the host's file backup cannot safely copy a live SQLite file.

## Lessons learned (the ones worth remembering)

- **A server dependency can vanish silently.** The plugin disappeared from WordPress without anyone
  noticing for weeks, because the desktop app keeps working offline from its local cache. Watch
  `/healthz` (and consider an uptime check) now that LinkFlow has its own server.
- **Go's `ServeMux` refuses overlapping patterns** where neither is more specific (e.g. `GET /` and
  a method-less `/wp-json/...` catch-all) — it panics at start-up. Register per-method catch-alls.
- **Silent Tauri/Windows failures, no error anywhere:** a bare `data-tauri-drag-region` only matches an
  exact click target, not descendants — use `="deep"` for anything with child content. A missing window
  capability (e.g. `core:window:allow-start-dragging`) makes the JS call a silent no-op. `tauri build`
  reads `TAURI_SIGNING_PRIVATE_KEY`, not `_PATH` (only the separate `signer sign` CLI takes that one).
- **React/event races:** a `useCallback`-memoized handler's captured state can go stale mid-gesture when
  a fast async round-trip (e.g. an event-bus reply) updates that state before a trailing native event
  (e.g. `pointerup`) fires. Track "already resolved" in a ref — don't trust the closure's captured flag.
- **CSS containment/cascade traps:** `contain: layout` makes its element the containing block for every
  `position: fixed` descendant, not just the one being debugged — decide per-element whether it wants
  the true viewport or the host's chrome-aware frame. Tailwind v4 utilities live inside a `@layer`,
  which *reverses* `!important` priority — an unlayered override can't beat a layered `!important` no
  matter how specific its selector is.
- **Ops:** the update feed caches GitHub's latest release (10 minutes in the Go server; it was a
  30-minute WordPress transient before) — restart the service after publishing or a fresh release
  looks invisible. Never generate a signing key without saving its password immediately — there's no recovery, only rotation (harmless
  pre-release, breaks every installed client if done post-release). `keyring` needs the
  `windows-native` Cargo feature or it silently falls back to a non-persistent mock store.
- **Process:** type-checking and a successful build have caught none of the bugs that actually shipped
  on this project — drag hit-testing, tray click routing, event-timing races, CSS isolation. Every one
  was found by the user running the real build by hand. Don't report a UI/interaction change as done
  until it's been exercised live.
- **CSS transform-origin depends on alignment, not just element type:** `.link-text-scale`'s font-size
  slider (`index.css`) copied `transform-origin: left center` from the heading-scale rule without
  checking that headings are left-aligned and link tiles are center-aligned — scaling from the left edge
  of a centered, shrink-to-fit box visibly grows it off-center to the right. Match the transform origin
  to how the element is actually aligned in its container, not to a rule that happened to work elsewhere.
- **The predicted post-release key-loss scenario actually happened (2026-09-23):** the original updater
  signing key's password was lost with no record anywhere — exactly the "breaks every installed client"
  case flagged above, since v0.1.23 had already shipped signed with it. Generated a fresh keypair
  (`tauri signer generate`), updated the embedded `pubkey` in `tauri.conf.json`, and shipped 0.1.24
  signed with the new key. Net effect: any client on 0.1.23 or earlier needs one manual install; every
  release after that auto-updates normally again. **That key was then lost too** (not on the PC nor in
  `Signing-keys` on 2026-12-15), so 0.2.0 ships with a third key, this time backed up in the private
  `Signing-keys` repo straight away (owner's global rule). Never in a committed file of this repo.
- **The cat draws outside React on purpose:** `Cat.tsx` writes position and canvas from one loop, at
  about 15 ticks a second while the cat rests and none while the page is hidden. Do not move it back
  into React state.
- **The cat never blocks the page:** its layer has `pointer-events: none` and listens on `window`; only a press
  on the cat that then moves 5 px picks it up. Do not give it a hit box again.
- **Cards wobble through the CSS `translate` and `rotate` properties**, not `transform`, because motion/react owns
  `transform` on the same elements. While a card moves, `transition-property` is `none` (sections carry
  `transition-all`, which smears every step). All three are cleared at rest. `catWorld.ts` measures
  resting places with `offsetLeft/Top` and box centres, which such movement does not disturb.
- **Why the cat flickered (fixed 2026-12-24), so it does not come back:** (1) dissolves painted one see-through picture
  over another, so the page shone through; `CatMind.layers` now gives shares that add up to 1 and `Cat.tsx` adds them
  with `lighter`. (2) At a draw scale of exactly 0.5 or less Chromium samples a half-size copy of the sheet, and
  sharpness jumped about 50 % between frames on even and odd sheet pixels; hence `CRISP` (1.001), "low" smoothing and
  positions snapped to one sheet pixel. (3) Frames were shown one by one; each now blends into the next. A clip that
  runs in a circle must be in `LOOPS`. A window narrower than 620 px on a 100 % screen still draws below half size.
- **The cat's clip times and strides are tied to its pictures:** numbers in `catMind.ts` (leap 0.66 s, stride 0.80, ...)
  match frames in `tools/cat/moves.py`.
- **Testing the cat:** `vite build --mode cat-test --outDir <somewhere else>` exposes `window.catTest` (`cat.ask('climb')`,
  `world`, `draw`), so a script can step it quickly. Normal builds leave that out.
- **Deep links are sticky:** `@tauri-apps/plugin-deep-link`'s `getCurrent()` returns the last link the
  app received for as long as it runs, not just the launch link. Anything that reads it on mount must
  ignore links it already handled (see `DesktopSignIn.tsx`).
- **Windows build needs the MSVC *toolchain*, not just the MSVC target:** the default rustup toolchain
  on this PC is `stable-x86_64-pc-windows-gnu`, so build scripts run as GNU binaries and
  `embed-resource` calls GNU `windres`, which fails on the spaces in `D:\VS Code\LinkFlow Dashboard`
  ("windres: preprocessing failed"). Set `RUSTUP_TOOLCHAIN=stable-x86_64-pc-windows-msvc` for the build.

## Repository layout

```text
LinkFlow Dashboard/
├── linkflow-dashboard/   React/Vite + Tauri source (src/, src-tauri/; build output dist/ and dist-web/)
├── server/               Go server (cmd/, internal/, deploy/) — see server/README.md
├── README.md / HANDOVER.md / AGENTS.md / CLAUDE.md / Changelog.md
```
