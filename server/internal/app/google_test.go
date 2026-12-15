package app

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// fakeGoogle is a token endpoint that checks PKCE and returns an ID token with the given claims.
type fakeGoogle struct {
	t         *testing.T
	challenge string
	claims    map[string]any
}

func (f *fakeGoogle) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge || r.Form.Get("code") != "the-code" ||
		r.Form.Get("client_secret") != "client-secret" || r.Form.Get("redirect_uri") != "http://linkflow.test/auth/google/callback" {
		http.Error(w, `{"error":"invalid_grant"}`, 400)
		return
	}
	payload, _ := json.Marshal(f.claims)
	idToken := "e30." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"
	json.NewEncoder(w).Encode(map[string]string{"id_token": idToken})
}

// startGoogle runs /auth/google/start and returns the state cookie and the auth URL's query.
func startGoogle(t *testing.T, e *testEnv, client string) (string, url.Values) {
	t.Helper()
	r := e.do("GET", "/auth/google/start?client="+client, nil)
	if r.Status != http.StatusFound {
		t.Fatalf("start: %d %s", r.Status, r.Body)
	}
	loc, _ := url.Parse(r.Header.Get("Location"))
	q := loc.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("client_id") != "client-id" || q.Get("redirect_uri") != "http://linkflow.test/auth/google/callback" {
		t.Fatalf("auth URL: %s", loc)
	}
	cookie := strings.Split(r.Header.Get("Set-Cookie"), ";")[0]
	return cookie, q
}

func setupGoogle(t *testing.T, e *testEnv, q url.Values, email string, verified bool) {
	fg := &fakeGoogle{t: t, challenge: q.Get("code_challenge"), claims: map[string]any{
		"iss": "https://accounts.google.com", "aud": "client-id", "exp": time.Now().Add(time.Hour).Unix(),
		"nonce": q.Get("nonce"), "sub": "google-sub-1", "email": email, "email_verified": verified,
		"name": "Vincent", "picture": "https://lh3.googleusercontent.com/a/pic",
	}}
	srv := httptest.NewServer(fg)
	t.Cleanup(srv.Close)
	e.app.googleTokenURL = srv.URL
}

func TestGoogleDesktopSignIn(t *testing.T) {
	e := newTestEnv(t)
	// The desktop app's old start path still works.
	if r := e.do("GET", api("desktop/google/start"), nil); r.Status != http.StatusFound || r.Header.Get("Location") != "/auth/google/start?client=desktop" {
		t.Fatalf("legacy start: %d %v", r.Status, r.Header.Get("Location"))
	}
	cookie, q := startGoogle(t, e, "desktop")
	setupGoogle(t, e, q, "Vincent@Example.com", true)

	r := e.do("GET", "/auth/google/callback?code=the-code&state="+q.Get("state"), nil, "Cookie", cookie)
	body := html.UnescapeString(string(r.Body))
	i := strings.Index(body, "linkflow://auth-callback?")
	if r.Status != 200 || i < 0 {
		t.Fatalf("callback: %d %s", r.Status, r.Body)
	}
	link := body[i:]
	link = link[:strings.IndexAny(link, `"`)]
	cb, _ := url.Parse(link)
	token := cb.Query().Get("token")
	if !deviceTokenPattern.MatchString(token) || cb.Query().Get("restUrl") != "http://linkflow.test/wp-json/linkflow/v1/" ||
		cb.Query().Get("email") != "vincent@example.com" || cb.Query().Get("avatarUrl") != "https://lh3.googleusercontent.com/a/pic" {
		t.Fatalf("hand-off link: %s", link)
	}
	me := e.do("GET", api("me"), nil, "X-LinkFlow-Token", token)
	if me.Status != 200 || me.json(t)["displayName"] != "Vincent" {
		t.Fatalf("token from Google sign-in: %d %s", me.Status, me.Body)
	}

	// The state can be used once only.
	if r := e.do("GET", "/auth/google/callback?code=the-code&state="+q.Get("state"), nil); r.Status != 400 {
		t.Fatalf("replay without cookie: %d", r.Status)
	}
}

func TestGoogleWebSignIn(t *testing.T) {
	e := newTestEnv(t)
	cookie, q := startGoogle(t, e, "web")
	setupGoogle(t, e, q, "vincent@example.com", true)
	r := e.do("GET", "/auth/google/callback?code=the-code&state="+q.Get("state"), nil, "Cookie", cookie)
	if r.Status != http.StatusSeeOther || r.Header.Get("Location") != "/" {
		t.Fatalf("web callback: %d %s", r.Status, r.Body)
	}
	var session string
	for _, c := range r.Header.Values("Set-Cookie") {
		if strings.HasPrefix(c, sessionCookie+"=") {
			session = strings.Split(c, ";")[0]
			if !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Lax") {
				t.Fatalf("cookie flags: %s", c)
			}
		}
	}
	page := e.do("GET", "/", nil, "Cookie", session)
	if !strings.Contains(string(page.Body), `"email":"vincent@example.com"`) {
		t.Fatalf("app page after sign-in: %s", page.Body)
	}
}

func TestGoogleRefusals(t *testing.T) {
	e := newTestEnv(t, func(c *Config) { c.AllowedEmails = []string{"boss@example.com"} })

	cookie, q := startGoogle(t, e, "desktop")
	setupGoogle(t, e, q, "stranger@example.com", true)
	r := e.do("GET", "/auth/google/callback?code=the-code&state="+q.Get("state"), nil, "Cookie", cookie)
	if r.Status != 400 || !strings.Contains(string(r.Body), "does not have access") {
		t.Fatalf("not on the list: %d %s", r.Status, r.Body)
	}

	cookie, q = startGoogle(t, e, "desktop")
	setupGoogle(t, e, q, "boss@example.com", false)
	if r := e.do("GET", "/auth/google/callback?code=the-code&state="+q.Get("state"), nil, "Cookie", cookie); r.Status != 400 {
		t.Fatalf("unverified email: %d", r.Status)
	}

	cookie, q = startGoogle(t, e, "desktop")
	setupGoogle(t, e, q, "boss@example.com", true)
	if r := e.do("GET", "/auth/google/callback?code=the-code&state=other", nil, "Cookie", cookie); r.Status != 400 {
		t.Fatalf("wrong state: %d", r.Status)
	}
	if r := e.do("GET", "/auth/google/callback?error=access_denied&state="+q.Get("state"), nil, "Cookie", cookie); r.Status != 400 ||
		!strings.Contains(string(r.Body), "cancelled") {
		t.Fatalf("cancelled: %d %s", r.Status, r.Body)
	}
	var n int
	e.st.DB.QueryRow(`SELECT COUNT(*) FROM devices`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d device tokens issued by refused sign-ins", n)
	}
}

func TestGoogleNotConfigured(t *testing.T) {
	e := newTestEnv(t, func(c *Config) { c.GoogleClientSecret = "" })
	if r := e.do("GET", "/auth/google/start?client=desktop", nil); r.Status != 503 {
		t.Fatalf("got %d", r.Status)
	}
}
