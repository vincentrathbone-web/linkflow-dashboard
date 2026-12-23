<div align="center">

# LinkFlow Dashboard

**A private, cross-platform link workspace.**
One account, one dataset, one interface — shared between a native Windows desktop app and an online version.

[![Desktop](https://img.shields.io/badge/desktop-0.2.0-2563eb)](./linkflow-dashboard/README.md)
[![Server](https://img.shields.io/badge/server-1.0.0%20(Go)-00ADD8?logo=go&logoColor=white)](./server/README.md)
[![Platform](https://img.shields.io/badge/platform-Windows-0078D6?logo=windows&logoColor=white)](#)
[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=white)](#)
[![Tauri](https://img.shields.io/badge/Tauri-v2-FFC131?logo=tauri&logoColor=white)](#)

</div>

---

LinkFlow is a private link organizer — sections, collections, drag-to-sort, custom theming — plus a To-Do list and a timesheet with a Play/Pause/Stop clock, all synced to a single per-user cloud workspace. There are no public workspaces, no shared tabs, and no anonymous endpoints: every byte is scoped to a user signed in with Google.

## Why two clients, one app

The React interface is written once and runs in two places:

- **Windows desktop app** (Tauri v2) — the primary client. Signs in once with Google (in the system browser), then talks to the server's JSON API directly with a per-device token in `X-LinkFlow-Token`.
- **Online version** at `https://linkflow.controll.co.za` — the same React build, served as static files by the server, signed in with Google in the browser. Useful as a recovery/device-switch path.

Until December 2026 a WordPress plugin on `controll.co.za` was the server. It disappeared from that site (found missing in December 2026, broken since about early November), and was replaced by a small Go app with its own SQLite database on the owner's server, vmcloud1 — see [`server/README.md`](./server/README.md) and [`HANDOVER.md`](./HANDOVER.md).

## Features

| | |
| --- | --- |
| **Link workspace** | Sections and collections, drag-to-sort onboarding wizard, bulk import, custom theming (font pairs + accent presets, fully tokenized — no hardcoded colors) |
| **To-Do list** | Grouped Today/This Week, optional priority flags and due dates |
| **Timesheet** | A real idle → running → paused → stopped clock (not just on/off), manual time entry, an activity prompt on stop, and a one-click Excel/email export of the day's sessions |
| **Floating timer widget** | An always-on-top, embossed Play/Pause/Stop button that floats over the desktop — click to start/resume/pause, hold 1.5s to stop |
| **System tray control** | The same three-state control from the notification area, including a real press-and-hold-to-stop gesture, with "minimize to tray" on window close |
| **Daily inspiration** | An optional quote or Bible-verse bubble, fetched and cached server-side — no client-side third-party calls |
| **Virtual pet** | An optional, lifelike cat that climbs the cards, plays with copies of link icons, chases the mouse, naps, and can be picked up and dropped (3D model by lin-pycom, CC BY 4.0, rendered to pictures) |
| **Auto-updates** | Signed releases via `@tauri-apps/plugin-updater`; the LinkFlow server reads the newest GitHub Release and hands the updater its manifest |

## Architecture

```mermaid
flowchart LR
    subgraph Clients
        Desktop["Windows Desktop App<br/>Tauri v2 + React 19"]
        Online["Online version<br/>same React bundle"]
    end

    subgraph Server["LinkFlow server (Go, vmcloud1)"]
        API["JSON API<br/>/wp-json/linkflow/v1"]
        DB[("SQLite: per-user workspace<br/>+ 20-revision history")]
        Feed["Update feed"]
        Static["Static files<br/>(online version)"]
    end

    Google["Google sign-in"]
    GH[("GitHub Releases<br/>(public)")]

    Desktop -- "X-LinkFlow-Token" --> API
    Online -- "session cookie + CSRF header" --> API
    Online --> Static
    API --> DB
    Desktop -. "sign in via system browser" .-> Google
    Online -. "sign in" .-> Google
    Desktop -- "checks for updates" --> Feed
    Feed --> GH
```

Writes are debounced 800ms client-side, versioned server-side (`X-LinkFlow-Version`), and rejected with a 409 on a stale write — the desktop app is the authoritative, always-push client; the server is the recovery/device-switch path, not a live-sync backend. (The API keeps the old `/wp-json/linkflow/v1/` paths so the apps' request code did not have to change.)

## Current releases

| Component | Version | Status | Source |
| --- | ---: | --- | --- |
| Windows desktop app | **0.2.0** | Built from source; signed release waits for the server go-live | `linkflow-dashboard/src-tauri/` |
| LinkFlow server | **1.0.0** | Live on vmcloud1 since 2026-12-15, Google sign-in working | `server/` |
| Online version | (desktop's React build) | Served by the server once live | `linkflow-dashboard/src/` |

Desktop 0.1.24 and older talk to the retired WordPress plugin and no longer sign in or sync; they need one manual install of 0.2.0.

## Getting started

```powershell
cd linkflow-dashboard
npm ci
npm run lint            # tsc --noEmit
npm run tauri:dev       # desktop dev shell
npm run build:web       # online version -> dist-web/
```

```powershell
cd server
go test ./...           # the server's test suite
```

Build a signed Windows installer:

```powershell
npx tauri build --target x86_64-pc-windows-msvc
```

Deploying the server and releasing the desktop app: [`server/README.md`](./server/README.md).

## Documentation

| Doc | What's in it |
| --- | --- |
| [`HANDOVER.md`](./HANDOVER.md) | Current state, how to build/test/release, decisions, lessons learned, open tasks |
| [`Changelog.md`](./Changelog.md) | Client-facing release notes |
| [`AGENTS.md`](./AGENTS.md) | Binding product/release rules (private-only, versioning discipline, deployment order) |
| [`linkflow-dashboard/README.md`](./linkflow-dashboard/README.md) | Desktop client changelog and architecture |
| [`server/README.md`](./server/README.md) | Server API, settings, tests, go-live and desktop release steps |

The retired WordPress plugin (`wordpress-plugin/`), its packaging script (`package.ps1`) and the WordPress/Elementor embedding notes (`block-elementor.md`) were removed in December 2026; they remain in git history.

## Release discipline

Every release updates the applicable version declarations and documentation:

- `README.md` (this file), `Changelog.md`, `HANDOVER.md`
- `linkflow-dashboard/README.md` and/or `server/README.md`
- `AGENTS.md`, when a product boundary or release process changes

<div align="center">

Private by design — no public workspaces, shared tabs, or anonymous endpoints.

</div>
