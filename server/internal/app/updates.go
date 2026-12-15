package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Desktop update feed for the Tauri updater: 204 when the caller is up to date, else a manifest
// for the newest GitHub release. The release repository is public, so no token is needed; with
// GITHUB_TOKEN set the server can also read a private one and streams the installer itself.
// The installer and its .sig come from the release assets "*-setup.exe" and "*-setup.exe.sig".

const releaseCacheTTL = 10 * time.Minute

type releaseAsset struct {
	ID                 int64  `json:"id"`
	Name               string `json:"name"`
	URL                string `json:"url"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type releaseInfo struct {
	TagName     string         `json:"tag_name"`
	Body        string         `json:"body"`
	PublishedAt string         `json:"published_at"`
	Assets      []releaseAsset `json:"assets"`
	signature   string
}

func (rel *releaseInfo) asset(suffix, exact string) *releaseAsset {
	for i := range rel.Assets {
		n := rel.Assets[i].Name
		if (exact != "" && n == exact) || (exact == "" && suffix != "" && strings.HasSuffix(n, suffix)) {
			return &rel.Assets[i]
		}
	}
	return nil
}

func (a *App) latestRelease(w http.ResponseWriter, r *http.Request, info *authInfo) {
	a.noCache(w)
	rel, err := a.release(r.Context())
	if err != nil {
		log.Printf("latest release: %v", err)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	latest := strings.TrimPrefix(rel.TagName, "v")
	current := r.URL.Query().Get("current_version")
	installer := rel.asset("-setup.exe", "")
	if current == "" || compareVersions(latest, current) <= 0 || installer == nil || rel.signature == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	pub := rel.PublishedAt
	if pub == "" {
		pub = a.now().UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":  latest,
		"notes":    rel.Body,
		"pub_date": pub,
		"platforms": map[string]any{
			"windows-x86_64": map[string]any{
				"signature": rel.signature,
				"url":       a.restURL() + "desktop/latest-release/download?asset=" + url.QueryEscape(installer.Name),
			},
		},
	})
}

// downloadRelease sends the installer: a redirect to GitHub for a public repository, or the
// bytes themselves when a token is needed.
func (a *App) downloadRelease(w http.ResponseWriter, r *http.Request, info *authInfo) {
	rel, err := a.release(r.Context())
	if err != nil {
		a.apiError(w, r, nil, http.StatusNotFound, "linkflow_no_release", "No release is available.", nil)
		return
	}
	asset := rel.asset("", r.URL.Query().Get("asset"))
	if asset == nil {
		a.apiError(w, r, nil, http.StatusNotFound, "linkflow_asset_not_found", "The requested release asset was not found.", nil)
		return
	}
	a.noCache(w)
	if a.cfg.GitHubToken == "" {
		http.Redirect(w, r, asset.BrowserDownloadURL, http.StatusFound)
		return
	}
	res, err := a.fetchAsset(r.Context(), asset, 10*time.Minute)
	if err != nil {
		log.Printf("download asset: %v", err)
		a.apiError(w, r, nil, http.StatusBadGateway, "linkflow_asset_fetch_failed", "Unable to download the release asset from GitHub.", nil)
		return
	}
	defer res.Body.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(asset.Name, `"`, "")+`"`)
	if res.ContentLength > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(res.ContentLength, 10))
	}
	io.Copy(w, res.Body)
}

// release returns the newest release with its signature text, cached for releaseCacheTTL.
func (a *App) release(ctx context.Context) (*releaseInfo, error) {
	a.releaseMu.Lock()
	defer a.releaseMu.Unlock()
	if a.releaseCache != nil && a.now().Sub(a.releaseFetched) < releaseCacheTTL {
		return a.releaseCache, nil
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, a.githubAPIURL+"repos/"+a.cfg.GitHubRepo+"/releases/latest", nil)
	a.githubHeaders(req, "application/vnd.github+json")
	res, err := a.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github releases/latest: status %d", res.StatusCode)
	}
	rel := &releaseInfo{}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(rel); err != nil {
		return nil, err
	}
	if rel.TagName == "" {
		return nil, errors.New("release without tag")
	}
	if sig := rel.asset("-setup.exe.sig", ""); sig != nil {
		sres, err := a.fetchAsset(ctx, sig, 15*time.Second)
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(sres.Body, 64<<10))
		sres.Body.Close()
		if err != nil {
			return nil, err
		}
		rel.signature = strings.TrimSpace(string(b))
	}
	a.releaseCache, a.releaseFetched = rel, a.now()
	return rel, nil
}

func (a *App) githubHeaders(req *http.Request, accept string) {
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "LinkFlow-Server/"+Version)
	if a.cfg.GitHubToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.cfg.GitHubToken)
	}
}

// fetchAsset opens a release asset: through the API with the token, else its public download link.
func (a *App) fetchAsset(ctx context.Context, asset *releaseAsset, timeout time.Duration) (*http.Response, error) {
	target := asset.BrowserDownloadURL
	if a.cfg.GitHubToken != "" && asset.URL != "" {
		target = asset.URL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	a.githubHeaders(req, "application/octet-stream")
	client := *a.http
	client.Timeout = timeout
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("asset %s: status %d", asset.Name, res.StatusCode)
	}
	return res, nil
}

// compareVersions compares dotted numeric versions ("0.1.24" vs "0.2.0"): -1, 0 or 1.
// Anything after a "-" or "+" is ignored.
func compareVersions(x, y string) int {
	parse := func(v string) []int {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			v = v[:i]
		}
		var out []int
		for _, p := range strings.Split(v, ".") {
			n, _ := strconv.Atoi(p)
			out = append(out, n)
		}
		return out
	}
	a, b := parse(x), parse(y)
	for i := 0; i < len(a) || i < len(b); i++ {
		var p, q int
		if i < len(a) {
			p = a[i]
		}
		if i < len(b) {
			q = b[i]
		}
		if p != q {
			if p < q {
				return -1
			}
			return 1
		}
	}
	return 0
}
