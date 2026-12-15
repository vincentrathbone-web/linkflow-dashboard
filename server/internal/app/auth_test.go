package app

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/store"
)

func TestDeviceTokens(t *testing.T) {
	e := newTestEnv(t)
	u, tok := e.user("a@example.com")

	r := e.do("GET", api("me"), nil)
	if r.Status != 401 || r.json(t)["code"] != "linkflow_not_authenticated" {
		t.Fatalf("no token: %d %s", r.Status, r.Body)
	}
	if r := e.do("GET", api("me"), nil, "X-LinkFlow-Token", "short"); r.Status != 401 ||
		!strings.Contains(string(r.Body), "refused_malformed_token") {
		t.Fatalf("malformed token: %d %s", r.Status, r.Body)
	}
	if r := e.do("GET", api("me"), nil, "X-LinkFlow-Token", strings.Repeat("a", 64)); r.Status != 401 {
		t.Fatalf("unknown token: %d", r.Status)
	}
	r = e.do("GET", api("me"), nil, "X-LinkFlow-Token", tok)
	if m := r.json(t); r.Status != 200 || m["email"] != "a@example.com" || m["id"].(float64) != float64(u.ID) {
		t.Fatalf("me: %d %s", r.Status, r.Body)
	}
	if strings.Contains(string(r.Body), tok) {
		t.Fatal("the raw token must never be echoed back")
	}
	if r := e.do("GET", api("me"), nil, "Authorization", "Bearer "+tok); r.Status != 200 {
		t.Fatalf("bearer: %d", r.Status)
	}

	// Only the hash is stored.
	var n int
	e.st.DB.QueryRow(`SELECT COUNT(*) FROM devices WHERE token_hash = ?`, tok).Scan(&n)
	if n != 0 {
		t.Fatal("raw token found in the database")
	}

	// Devices: list, someone else's device is not found, sign-out revokes the token.
	_, tokB := e.user("b@example.com")
	devs := e.do("GET", api("desktop/devices"), nil, "X-LinkFlow-Token", tok).json(t)["devices"].([]any)
	if len(devs) != 1 {
		t.Fatalf("devices: %v", devs)
	}
	devB := e.do("GET", api("desktop/devices"), nil, "X-LinkFlow-Token", tokB).json(t)["devices"].([]any)[0].(map[string]any)
	if r := e.do("DELETE", api("desktop/devices/")+jsonInt(int64(devB["id"].(float64))), nil, "X-LinkFlow-Token", tok); r.Status != 404 {
		t.Fatalf("deleting someone else's device: %d", r.Status)
	}
	if r := e.do("DELETE", api("desktop/session"), nil, "X-LinkFlow-Token", tok); r.Status != 204 {
		t.Fatalf("sign out: %d", r.Status)
	}
	if r := e.do("GET", api("me"), nil, "X-LinkFlow-Token", tok); r.Status != 401 {
		t.Fatalf("revoked token still works: %d", r.Status)
	}
	if r := e.do("DELETE", api("desktop/devices/")+jsonInt(int64(devB["id"].(float64))), nil, "X-LinkFlow-Token", tokB); r.Status != 204 {
		t.Fatalf("revoke own device: %d", r.Status)
	}
	if r := e.do("GET", api("me"), nil, "X-LinkFlow-Token", tokB); r.Status != 401 {
		t.Fatalf("revoked device still works: %d", r.Status)
	}
}

func TestPasswordSignInIsGone(t *testing.T) {
	e := newTestEnv(t)
	r := e.do("POST", api("desktop/session"), map[string]any{"username": "a", "password": "b"})
	if r.Status != http.StatusGone || r.json(t)["code"] != "linkflow_password_signin_removed" {
		t.Fatalf("got %d %s", r.Status, r.Body)
	}
}

func TestCORSForDesktop(t *testing.T) {
	e := newTestEnv(t)
	r := e.do("OPTIONS", api("workspace"), nil, "Origin", "http://tauri.localhost", "Access-Control-Request-Method", "POST")
	if r.Status != 204 || r.Header.Get("Access-Control-Allow-Origin") != "http://tauri.localhost" {
		t.Fatalf("preflight: %d %v", r.Status, r.Header)
	}
	for _, h := range []string{"X-LinkFlow-Token", "X-LinkFlow-Version", "X-LinkFlow-Request-ID"} {
		if !strings.Contains(r.Header.Get("Access-Control-Allow-Headers"), h) {
			t.Errorf("%s not allowed", h)
		}
	}
	if !strings.Contains(r.Header.Get("Access-Control-Allow-Methods"), "DELETE") {
		t.Error("DELETE not allowed")
	}
	r = e.do("GET", api("me"), nil, "Origin", "https://evil.example")
	if r.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("foreign origin allowed")
	}
	if r := e.do("GET", api("nope"), nil); r.Status != 404 || r.json(t)["code"] != "rest_no_route" {
		t.Fatalf("unknown route: %d %s", r.Status, r.Body)
	}
}

func webSession(t *testing.T, e *testEnv, email string) (raw, csrf string) {
	t.Helper()
	u, _ := e.user(email)
	raw = store.RandomHex(32)
	csrf, err := e.st.CreateWebSession(context.Background(), u.ID, raw, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return raw, csrf
}

func TestBrowserSession(t *testing.T) {
	e := newTestEnv(t)
	raw, csrf := webSession(t, e, "a@example.com")
	cookie := sessionCookie + "=" + raw

	if r := e.do("GET", api("me"), nil, "Cookie", cookie); r.Status != 401 {
		t.Fatalf("cookie without nonce must be refused (CSRF): %d", r.Status)
	}
	if r := e.do("GET", api("me"), nil, "Cookie", cookie, "X-WP-Nonce", "wrong"); r.Status != 401 {
		t.Fatalf("wrong nonce: %d", r.Status)
	}
	if r := e.do("GET", api("me"), nil, "Cookie", cookie, "X-WP-Nonce", csrf); r.Status != 200 {
		t.Fatalf("cookie + nonce: %d %s", r.Status, r.Body)
	}

	// The page: signed out shows the sign-in page, signed in gets the app with its config.
	r := e.do("GET", "/", nil)
	if r.Status != 200 || !strings.Contains(string(r.Body), "/auth/google/start?client=web") {
		t.Fatalf("signed-out page: %d %s", r.Status, r.Body)
	}
	r = e.do("GET", "/", nil, "Cookie", cookie)
	body := string(r.Body)
	if !strings.Contains(body, "window.linkflowConfig = ") || !strings.Contains(body, `"nonce":"`+csrf+`"`) ||
		!strings.Contains(body, `"restUrl":"http://linkflow.test/wp-json/linkflow/v1/"`) || !strings.Contains(body, `/assets/app.js`) {
		t.Fatalf("app page: %s", body)
	}
	if csp := r.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self' 'nonce-") {
		t.Fatalf("CSP: %q", csp)
	}

	// Sign-out link needs the right token.
	e.do("GET", "/logout?t=wrong", nil, "Cookie", cookie)
	if r := e.do("GET", api("me"), nil, "Cookie", cookie, "X-WP-Nonce", csrf); r.Status != 200 {
		t.Fatal("logout without the right token signed the user out")
	}
	r = e.do("GET", "/logout?t="+csrf, nil, "Cookie", cookie)
	if r.Status != http.StatusSeeOther || !strings.Contains(r.Header.Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("logout: %d %v", r.Status, r.Header)
	}
	if r := e.do("GET", api("me"), nil, "Cookie", cookie, "X-WP-Nonce", csrf); r.Status != 401 {
		t.Fatal("session still works after logout")
	}
}

func TestStaticFiles(t *testing.T) {
	e := newTestEnv(t)
	if r := e.do("GET", "/assets/app.js", nil); r.Status != 200 || !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: %d %v", r.Status, r.Header)
	}
	if r := e.do("GET", "/index.html", nil); r.Status != http.StatusMovedPermanently {
		t.Fatalf("index.html: %d", r.Status)
	}
	for _, p := range []string{"/assets/", "/nope.js", "/secret.txt", "/%2e%2e/secret.txt", "/../secret.txt"} {
		r := e.do("GET", p, nil)
		// The router answers "/../x" with a redirect to the cleaned "/x"; either way no file outside WEB_DIR.
		if r.Status != 404 && !(r.Status == http.StatusTemporaryRedirect && r.Header.Get("Location") == "/secret.txt") {
			t.Errorf("%s: %d", p, r.Status)
		}
		if strings.Contains(string(r.Body), "TOP-SECRET-CONTENT") {
			t.Errorf("%s leaked a file outside WEB_DIR", p)
		}
	}
	if r := e.do("GET", "/healthz", nil); r.Status != 200 {
		t.Fatalf("healthz: %d", r.Status)
	}
}

func TestAllowedEmails(t *testing.T) {
	e := newTestEnv(t, func(c *Config) { c.AllowedEmails = []string{"vincent@controll.co.za", "@family.example"} })
	for email, want := range map[string]bool{"Vincent@Controll.co.za": true, "kid@family.example": true, "x@controll.co.za": false, "a@family.example.com": false} {
		if e.app.emailAllowed(email) != want {
			t.Errorf("%s: want %v", email, want)
		}
	}
}
