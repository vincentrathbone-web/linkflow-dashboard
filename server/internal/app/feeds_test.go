package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func fakeGitHub(t *testing.T, tag string) (*httptest.Server, *int32) {
	var calls int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/vincentrathbone-web/linkflow-dashboard/releases/latest":
			atomic.AddInt32(&calls, 1)
			json.NewEncoder(w).Encode(map[string]any{
				"tag_name": tag, "body": "Release notes", "published_at": "2026-12-15T10:00:00Z",
				"assets": []any{
					map[string]any{"id": 1, "name": "LinkFlow_0.2.0_x64-setup.exe", "browser_download_url": srv.URL + "/dl/setup.exe"},
					map[string]any{"id": 2, "name": "LinkFlow_0.2.0_x64-setup.exe.sig", "browser_download_url": srv.URL + "/dl/setup.exe.sig"},
				},
			})
		case "/dl/setup.exe.sig":
			w.Write([]byte("  SIGNATURE-TEXT\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func TestUpdateFeed(t *testing.T) {
	e := newTestEnv(t)
	gh, calls := fakeGitHub(t, "v0.2.0")
	e.app.githubAPIURL = gh.URL + "/"

	r := e.do("GET", api("desktop/latest-release?current_version=0.1.24"), nil)
	if r.Status != 200 {
		t.Fatalf("update available: %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	win := m["platforms"].(map[string]any)["windows-x86_64"].(map[string]any)
	if m["version"] != "0.2.0" || win["signature"] != "SIGNATURE-TEXT" ||
		win["url"] != "http://linkflow.test/wp-json/linkflow/v1/desktop/latest-release/download?asset=LinkFlow_0.2.0_x64-setup.exe" {
		t.Fatalf("manifest: %s", r.Body)
	}
	for _, v := range []string{"0.2.0", "0.3.0", ""} {
		if r := e.do("GET", api("desktop/latest-release?current_version="+v), nil); r.Status != 204 {
			t.Errorf("current %q: %d", v, r.Status)
		}
	}
	if *calls != 1 {
		t.Errorf("GitHub asked %d times; the release should be cached", *calls)
	}
	r = e.do("GET", api("desktop/latest-release/download?asset=LinkFlow_0.2.0_x64-setup.exe"), nil)
	if r.Status != http.StatusFound || r.Header.Get("Location") != gh.URL+"/dl/setup.exe" {
		t.Fatalf("download: %d %v", r.Status, r.Header.Get("Location"))
	}
	if r := e.do("GET", api("desktop/latest-release/download?asset=other.exe"), nil); r.Status != 404 {
		t.Fatalf("unknown asset: %d", r.Status)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{{"0.2.0", "0.1.24", 1}, {"0.1.24", "0.1.24", 0}, {"v0.1.9", "0.1.10", -1}, {"1.0", "1.0.0", 0}, {"1.0.0-beta", "1.0.0", 0}}
	for _, c := range cases {
		if got := compareVersions(c.a, c.b); got != c.want {
			t.Errorf("compare(%s, %s) = %d", c.a, c.b, got)
		}
	}
}

func TestDailyInspiration(t *testing.T) {
	e := newTestEnv(t)
	_, tok := e.user("a@example.com")
	var zenCalls int32
	feeds := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/zen":
			atomic.AddInt32(&zenCalls, 1)
			w.Write([]byte(`[{"q":"Keep <b>going</b>.","a":"Someone"}]`))
		case strings.HasPrefix(r.URL.Path, "/bible/"):
			w.Write([]byte(`{"text":"For God so loved the world\n","reference":"John 3:16","translation_name":"World English Bible"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(feeds.Close)
	e.app.zenQuotesURL = feeds.URL + "/zen"
	e.app.bibleAPIURL = feeds.URL + "/bible/"

	for i := 0; i < 2; i++ {
		r := e.do("GET", api("daily-inspiration?type=quote"), nil, "X-LinkFlow-Token", tok)
		m := r.json(t)
		if m["text"] != "Keep going." || m["author"] != "Someone" || m["type"] != "quote" {
			t.Fatalf("quote: %s", r.Body)
		}
	}
	if zenCalls != 1 {
		t.Errorf("quote fetched %d times; it should be cached for the day", zenCalls)
	}
	m := e.do("GET", api("daily-inspiration?type=verse"), nil, "X-LinkFlow-Token", tok).json(t)
	if m["text"] != "For God so loved the world" || m["reference"] != "John 3:16" || m["author"] != nil {
		t.Fatalf("verse: %v", m)
	}
	if r := e.do("GET", api("daily-inspiration"), nil); r.Status != 401 {
		t.Fatalf("needs sign-in: %d", r.Status)
	}
}
