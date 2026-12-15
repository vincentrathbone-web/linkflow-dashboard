// Command linkflow runs the LinkFlow server (linkflow.controll.co.za): the API for the desktop
// and online apps, Google sign-in, the desktop update feed and the online app itself.
//
// Settings come from environment variables (on the server: the .env file systemd reads; locally
// a .env file in the working folder is read too):
//
//	ADDR                 listen address (default 127.0.0.1:8099)
//	DATA_DIR             folder for linkflow.db and its nightly copies (default ./data)
//	WEB_DIR              the built online app, from `npm run build:web` (default ./web)
//	BASE_URL             public address (default http://localhost:8099)
//	TIMEZONE             for "today" in the daily verse/quote (default Africa/Johannesburg)
//	GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET   Google sign-in (redirect URI BASE_URL/auth/google/callback)
//	ALLOWED_EMAILS       optional: comma-separated addresses and @domains that may sign in
//	YOUVERSION_APP_KEY   optional: official YouVersion Verse of the Day
//	GITHUB_REPO          release repository (default vincentrathbone-web/linkflow-dashboard)
//	GITHUB_TOKEN         optional: only if that repository becomes private
package main

import (
	"bufio"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/app"
	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/store"
)

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

// loadDotEnv sets variables from ./.env that are not already set (local runs only).
func loadDotEnv() {
	f, err := os.Open(".env")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, strings.Trim(strings.TrimSpace(v), `"'`))
		}
	}
}

func main() {
	loadDotEnv()
	tz, err := time.LoadLocation(env("TIMEZONE", "Africa/Johannesburg"))
	if err != nil {
		log.Fatalf("TIMEZONE: %v", err)
	}
	var allowed []string
	for _, e := range strings.Split(env("ALLOWED_EMAILS", ""), ",") {
		if e = strings.ToLower(strings.TrimSpace(e)); e != "" {
			allowed = append(allowed, e)
		}
	}
	cfg := app.Config{
		Addr:               env("ADDR", "127.0.0.1:8099"),
		DataDir:            env("DATA_DIR", "data"),
		WebDir:             env("WEB_DIR", "web"),
		BaseURL:            env("BASE_URL", "http://localhost:8099"),
		Timezone:           tz,
		GoogleClientID:     env("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: env("GOOGLE_CLIENT_SECRET", ""),
		AllowedEmails:      allowed,
		YouVersionAppKey:   env("YOUVERSION_APP_KEY", ""),
		GitHubRepo:         env("GITHUB_REPO", ""),
		GitHubToken:        env("GITHUB_TOKEN", ""),
	}
	if err := os.MkdirAll(filepath.Join(cfg.DataDir, "backup"), 0o750); err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "linkflow.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()

	a := app.New(cfg, st)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go a.PurgeLoop(ctx)
	go backupLoop(ctx, st, filepath.Join(cfg.DataDir, "backup"))

	srv := &http.Server{Addr: cfg.Addr, Handler: a.Handler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 60 * time.Second, WriteTimeout: 15 * time.Minute, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()
	log.Printf("LinkFlow server %s on %s (%s)", app.Version, cfg.Addr, cfg.BaseURL)
	if cfg.GoogleClientID == "" || cfg.GoogleClientSecret == "" {
		log.Printf("Google sign-in is off: GOOGLE_CLIENT_ID / GOOGLE_CLIENT_SECRET are not set")
	}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

// backupLoop writes a consistent copy of the database once a day (7 kept), because the
// server's file backup cannot safely copy a live SQLite file.
func backupLoop(ctx context.Context, st *store.Store, dir string) {
	run := func() {
		name := filepath.Join(dir, "linkflow-"+time.Now().UTC().Format("2006-01-02")+".db")
		if _, err := os.Stat(name); err == nil {
			return
		}
		if err := st.Snapshot(ctx, name); err != nil {
			log.Printf("backup: %v", err)
			return
		}
		old, _ := filepath.Glob(filepath.Join(dir, "linkflow-*.db"))
		for len(old) > 7 {
			os.Remove(old[0])
			old = old[1:]
		}
	}
	run()
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
