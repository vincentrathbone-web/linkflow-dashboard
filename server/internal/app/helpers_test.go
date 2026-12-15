package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/store"
)

type testEnv struct {
	t   *testing.T
	app *App
	srv *httptest.Server
	st  *store.Store
}

func newTestEnv(t *testing.T, mutate ...func(*Config)) *testEnv {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	web := filepath.Join(dir, "web")
	os.MkdirAll(filepath.Join(web, "assets"), 0o755)
	os.WriteFile(filepath.Join(web, "index.html"), []byte(`<!doctype html><html><head><title>LinkFlow</title></head><body><div id="root"></div><script type="module" src="/assets/app.js"></script></body></html>`), 0o644)
	os.WriteFile(filepath.Join(web, "assets", "app.js"), []byte(`console.log("app")`), 0o644)
	os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("TOP-SECRET-CONTENT"), 0o644)

	cfg := Config{WebDir: web, BaseURL: "http://linkflow.test", Timezone: time.UTC,
		GoogleClientID: "client-id", GoogleClientSecret: "client-secret"}
	for _, m := range mutate {
		m(&cfg)
	}
	a := New(cfg, st)
	srv := httptest.NewServer(a.Handler())
	t.Cleanup(srv.Close)
	return &testEnv{t: t, app: a, srv: srv, st: st}
}

// user creates an account and a desktop device token for it.
func (e *testEnv) user(email string) (*store.User, string) {
	e.t.Helper()
	u, err := e.st.UpsertGoogleUser(context.Background(), "sub-"+email, email, "Name "+email, "")
	if err != nil {
		e.t.Fatal(err)
	}
	token := store.RandomHex(32)
	if _, err := e.st.CreateDevice(context.Background(), u.ID, "test", token); err != nil {
		e.t.Fatal(err)
	}
	return u, token
}

type resp struct {
	Status int
	Header http.Header
	Body   []byte
}

func (r resp) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("not JSON (%d): %s", r.Status, r.Body)
	}
	return m
}

// do sends a request; headers alternate name, value.
func (e *testEnv) do(method, path string, body any, headers ...string) resp {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = bytes.NewReader(b)
	default:
		j, _ := json.Marshal(b)
		rd = bytes.NewReader(j)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Add(headers[i], headers[i+1])
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{Status: res.StatusCode, Header: res.Header, Body: b}
}

func api(path string) string { return APIPrefix + path }

// minimalWorkspace is a small valid document.
func minimalWorkspace() map[string]any {
	return map[string]any{
		"sections": []any{map[string]any{"id": "work", "name": "Work", "icon": "folder", "isExpanded": true, "order": 1}},
		"links": []any{map[string]any{"id": "l1", "name": "Portal", "url": "https://portal.example.com", "sectionId": "work",
			"createdAt": "2026-01-01T00:00:00.000Z"}},
		"theme": map[string]any{"preset": "dark", "accentColor": "#2563eb"},
	}
}
