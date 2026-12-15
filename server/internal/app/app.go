// Package app is the LinkFlow server: the JSON API the desktop and online apps use, Google
// sign-in, the desktop update feed, and the online app's static files.
package app

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/store"
)

// Version is the server's own version (independent of the desktop app's).
const Version = "1.0.0"

// APIPrefix is kept from the WordPress plugin so the apps' request paths do not change.
const APIPrefix = "/wp-json/linkflow/v1/"

// Config holds the settings (see cmd/linkflow for the environment variables).
type Config struct {
	Addr     string
	DataDir  string
	WebDir   string
	BaseURL  string // public address, no trailing slash
	Timezone *time.Location

	GoogleClientID     string
	GoogleClientSecret string
	// AllowedEmails limits who may sign in: exact addresses and "@domain" entries, lower case.
	// Empty means any Google account with a verified email address.
	AllowedEmails []string

	YouVersionAppKey string
	GitHubRepo       string
	GitHubToken      string // optional; only needed if the release repository becomes private
}

// App is the running server.
type App struct {
	cfg  Config
	st   *store.Store
	http *http.Client
	now  func() time.Time

	// Outside addresses; tests point them at fake servers.
	googleAuthURL  string
	googleTokenURL string
	zenQuotesURL   string
	bibleAPIURL    string
	youVersionURL  string
	githubAPIURL   string

	inspireMu    sync.Mutex
	inspireCache map[string]*inspiration

	releaseMu      sync.Mutex
	releaseCache   *releaseInfo
	releaseFetched time.Time
}

// New builds the app.
func New(cfg Config, st *store.Store) *App {
	if cfg.Timezone == nil {
		cfg.Timezone = time.UTC
	}
	if cfg.GitHubRepo == "" {
		cfg.GitHubRepo = "vincentrathbone-web/linkflow-dashboard"
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return &App{
		cfg:            cfg,
		st:             st,
		http:           &http.Client{Timeout: 30 * time.Second},
		now:            time.Now,
		googleAuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
		googleTokenURL: "https://oauth2.googleapis.com/token",
		zenQuotesURL:   "https://zenquotes.io/api/today",
		bibleAPIURL:    "https://bible-api.com/",
		youVersionURL:  "https://api.youversion.com/v1/",
		githubAPIURL:   "https://api.github.com/",
		inspireCache:   map[string]*inspiration{},
	}
}

// restURL is the API base the apps are given.
func (a *App) restURL() string { return a.cfg.BaseURL + APIPrefix }

// Handler is the whole site.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	api := func(pattern string, h func(http.ResponseWriter, *http.Request, *authInfo), needAuth bool) {
		method, path, _ := strings.Cut(pattern, " ")
		mux.HandleFunc(method+" "+APIPrefix+path, func(w http.ResponseWriter, r *http.Request) {
			info := a.authenticate(r)
			if needAuth && info.user == nil {
				a.apiError(w, r, info, http.StatusUnauthorized, "linkflow_not_authenticated", "LinkFlow could not authenticate this request.", nil)
				return
			}
			h(w, r, info)
		})
	}

	api("POST desktop/session", a.passwordSignInRemoved, false)
	api("DELETE desktop/session", a.signOut, true)
	api("GET desktop/devices", a.listDevices, true)
	api("DELETE desktop/devices/{id}", a.revokeDevice, true)
	api("GET me", a.me, true)
	api("GET daily-inspiration", a.dailyInspiration, true)
	api("GET workspace", a.getWorkspace, true)
	api("POST workspace", a.saveWorkspace, true)
	api("GET workspace/revisions", a.listRevisions, true)
	api("POST workspace/revisions/{version}/restore", a.restoreRevision, true)
	api("GET desktop/latest-release", a.latestRelease, false)
	api("GET desktop/latest-release/download", a.downloadRelease, false)

	// The desktop app opens this in the system browser (path kept from the plugin).
	mux.HandleFunc("GET "+APIPrefix+"desktop/google/start", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/auth/google/start?client=desktop", http.StatusFound)
	})
	mux.HandleFunc("GET /auth/google/start", a.googleStart)
	mux.HandleFunc("GET /auth/google/callback", a.googleCallback)
	mux.HandleFunc("GET /logout", a.webLogout)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /{$}", a.webApp)
	mux.HandleFunc("GET /", a.static)
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		mux.HandleFunc(m+" "+APIPrefix, func(w http.ResponseWriter, r *http.Request) {
			a.apiError(w, r, a.authenticate(r), http.StatusNotFound, "rest_no_route", "No route was found matching the URL and request method.", nil)
		})
	}

	return a.withCommon(mux)
}

// withCommon adds security headers, CORS for the desktop app and the API's preflight answers.
func (a *App) withCommon(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, APIPrefix) {
			allowDesktopOrigin(w, r)
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
		} else {
			h.Set("X-Frame-Options", "DENY")
		}
		next.ServeHTTP(w, r)
	})
}

// desktopOrigins are the Tauri WebView origins (Windows uses http://tauri.localhost).
var desktopOrigins = map[string]bool{"tauri://localhost": true, "http://tauri.localhost": true, "https://tauri.localhost": true}

// allowDesktopOrigin lets the desktop WebView call the API. Every X-LinkFlow-* header the app
// sends or reads must be listed here.
func allowDesktopOrigin(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if !desktopOrigins[origin] {
		return
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", origin)
	h.Add("Vary", "Origin")
	h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-LinkFlow-Token, X-LinkFlow-Version, X-LinkFlow-Request-ID, X-WP-Nonce")
	h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	h.Set("Access-Control-Expose-Headers", "X-LinkFlow-Server-Version, X-LinkFlow-Server-Time, X-LinkFlow-User-ID, X-LinkFlow-Workspace-Version")
	h.Set("Access-Control-Max-Age", "600")
}

// ---- responses ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

// diagnostics is the temporary, secret-free request snapshot the app's sync console shows,
// correlated by X-LinkFlow-Request-ID. Never put tokens, nonces or passwords in it.
func (a *App) diagnostics(r *http.Request, info *authInfo, extra map[string]any) map[string]any {
	d := map[string]any{
		"requestId":      r.Header.Get("X-LinkFlow-Request-ID"),
		"serverVersion":  Version,
		"serverTimeUtc":  a.now().UTC().Format(time.RFC3339),
		"requestMethod":  r.Method,
		"requestUri":     r.URL.Path,
		"userId":         info.userID(),
		"authentication": info.diag,
	}
	for k, v := range extra {
		d[k] = v
	}
	return d
}

// diagResponse sends data plus diagnostics with no-cache headers.
func (a *App) diagResponse(w http.ResponseWriter, r *http.Request, info *authInfo, status int, data map[string]any, extra map[string]any, workspaceVersion *int64) {
	data["diagnostics"] = a.diagnostics(r, info, extra)
	a.noCache(w)
	h := w.Header()
	h.Set("X-LinkFlow-Server-Version", Version)
	h.Set("X-LinkFlow-Server-Time", a.now().UTC().Format(time.RFC3339))
	h.Set("X-LinkFlow-User-ID", jsonInt(info.userID()))
	if workspaceVersion != nil {
		h.Set("X-LinkFlow-Workspace-Version", jsonInt(*workspaceVersion))
	}
	writeJSON(w, status, data)
}

func (a *App) noCache(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	w.Header().Set("Pragma", "no-cache")
}

// apiError answers in the WordPress REST error shape the app already reads:
// {"code": ..., "message": ..., "data": {"status": ..., ...}}.
func (a *App) apiError(w http.ResponseWriter, r *http.Request, info *authInfo, status int, code, msg string, data map[string]any) {
	if data == nil {
		data = map[string]any{}
	}
	data["status"] = status
	if _, ok := data["diagnostics"]; !ok && info != nil {
		data["diagnostics"] = a.diagnostics(r, info, nil)
	}
	a.noCache(w)
	writeJSON(w, status, map[string]any{"code": code, "message": msg, "data": data})
}

func jsonInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// PurgeLoop removes expired sign-ins once an hour until ctx ends.
func (a *App) PurgeLoop(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := a.st.PurgeExpired(ctx); err != nil && ctx.Err() == nil {
			log.Printf("purge: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
