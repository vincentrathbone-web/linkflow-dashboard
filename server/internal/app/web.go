package app

import (
	"bytes"
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/store"
)

// The online version: the same React app as the desktop, built with `npm run build:web` and
// copied to WEB_DIR. "/" serves its index.html with window.linkflowConfig written in (the REST
// address, the CSRF token the app sends as X-WP-Nonce, the user and the sign-out link). People
// who are not signed in get the sign-in page instead.

// appCSP: the app loads Google Fonts and shows bookmark icons and background pictures from
// anywhere; scripts only from this site plus the one config script (by nonce).
func appCSP(nonce string) string {
	return "default-src 'self'; script-src 'self' 'nonce-" + nonce + "'; " +
		"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src 'self' data: https://fonts.gstatic.com; " +
		"img-src * data: blob:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'self'"
}

func (a *App) webApp(w http.ResponseWriter, r *http.Request) {
	u, csrf, _ := a.webUser(r)
	if u == nil {
		a.loginPage(w)
		return
	}
	index, err := os.ReadFile(filepath.Join(a.cfg.WebDir, "index.html"))
	if err != nil {
		log.Printf("web app: %v", err)
		a.messagePage(w, http.StatusServiceUnavailable, "LinkFlow is being updated", "The online app is not installed on this server yet. Please try again shortly.", "")
		return
	}
	nonce := store.RandomHex(16)
	cfg, _ := json.Marshal(map[string]any{
		"restUrl":   a.restURL(),
		"nonce":     csrf,
		"logoutUrl": "/logout?t=" + csrf,
		"user":      userJSON(u),
	})
	script := []byte(`<script nonce="` + nonce + `">window.linkflowConfig = ` + string(cfg) + `;</script>`)
	if i := bytes.Index(index, []byte("</head>")); i >= 0 {
		index = append(index[:i:i], append(script, index[i:]...)...)
	} else {
		index = append(script, index...)
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", appCSP(nonce))
	a.noCache(w)
	w.Write(index)
}

// webLogout ends the browser sign-in. The CSRF token in ?t= stops other sites signing people out.
func (a *App) webLogout(w http.ResponseWriter, r *http.Request) {
	if u, csrf, raw := a.webUser(r); u != nil && r.URL.Query().Get("t") == csrf {
		if err := a.st.DeleteWebSession(r.Context(), raw); err != nil {
			log.Printf("logout: %v", err)
		}
		a.setSessionCookie(w, "", -1)
	}
	a.noCache(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// static serves the built app's files (scripts, styles, pictures). No folder listings, and
// index.html only through "/".
func (a *App) static(w http.ResponseWriter, r *http.Request) {
	clean := path.Clean("/" + r.URL.Path)
	if clean == "/index.html" {
		http.Redirect(w, r, "/", http.StatusMovedPermanently)
		return
	}
	full := filepath.Join(a.cfg.WebDir, filepath.FromSlash(strings.TrimPrefix(clean, "/")))
	st, err := os.Stat(full)
	if err != nil || st.IsDir() || strings.Contains(clean, "/.") {
		http.NotFound(w, r)
		return
	}
	if strings.HasPrefix(clean, "/assets/") {
		// Vite puts a content hash in these names, so they never change.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFile(w, r, full)
}

var loginTmpl = template.Must(template.New("login").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>LinkFlow – Sign in</title><meta name="robots" content="noindex"><style>
body{font:15px/1.5 -apple-system,"Segoe UI",sans-serif;background:#020617;color:#f1f5f9;display:grid;place-items:center;min-height:100vh;margin:0;padding:1.5rem;box-sizing:border-box}
main{width:100%;max-width:28rem;background:#0f172a;border:1px solid #334155;border-radius:1.5rem;padding:2rem;box-sizing:border-box}
h1{font-size:1.25rem;margin:0}.sub{color:#94a3b8;font-size:.875rem;margin:0 0 2rem}
a.g{display:flex;gap:.75rem;align-items:center;justify-content:center;background:#fff;color:#1e293b;text-decoration:none;font-weight:600;font-size:.875rem;border-radius:.75rem;padding:.65rem 1rem}
a.g:hover{background:#f1f5f9}.note{color:#94a3b8;font-size:.75rem;margin-top:1.5rem}</style></head>
<body><main><h1>LinkFlow</h1><p class="sub">Your private cloud workspace</p>
<a class="g" href="/auth/google/start?client=web"><svg width="18" height="18" viewBox="0 0 48 48" aria-hidden="true"><path fill="#FFC107" d="M43.6 20.5H42V20H24v8h11.3C33.7 32.9 29.3 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.9 1.1 8 3l5.7-5.7C34.6 6.1 29.6 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.7-.4-3.5z"/><path fill="#FF3D00" d="M6.3 14.7l6.6 4.8C14.6 15.9 18.9 13 24 13c3.1 0 5.9 1.1 8 3l5.7-5.7C34.6 6.1 29.6 4 24 4 16.3 4 9.6 8.3 6.3 14.7z"/><path fill="#4CAF50" d="M24 44c5.5 0 10.4-1.9 14.3-5.1l-6.6-5.4C29.6 35.4 26.9 36 24 36c-5.3 0-9.7-3.1-11.3-7.9l-6.6 5.1C9.5 39.6 16.2 44 24 44z"/><path fill="#1976D2" d="M43.6 20.5H42V20H24v8h11.3c-.8 2.3-2.3 4.3-4.2 5.7l6.6 5.4C39.9 37 44 31.5 44 24c0-1.3-.1-2.7-.4-3.5z"/></svg>Continue with Google</a>
<p class="note">LinkFlow is private: only you can see your workspace.</p></main></body></html>`))

func (a *App) loginPage(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	a.noCache(w)
	if err := loginTmpl.Execute(w, nil); err != nil {
		log.Printf("login page: %v", err)
	}
}
