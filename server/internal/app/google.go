package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/store"
)

// Google sign-in: OpenID Connect authorization code flow with PKCE, standard library only
// (the same approach as the Controll Support portal). One redirect URI serves both apps:
//
//	BASE_URL/auth/google/callback
//
// client=desktop: the desktop app opened this in the system browser (Google blocks embedded
// WebViews). The callback issues a device token and hands it to the app through the
// linkflow://auth-callback link, which Windows routes to the installed app.
// client=web: the online app; the callback starts a browser sign-in (cookie) and goes to "/".
//
// The ID token comes straight from Google's token endpoint over HTTPS in exchange for our client
// secret, so OpenID Connect Core 3.1.3.7 allows trusting it without checking its signature. We
// still check issuer, audience, expiry, nonce and that the email address is verified.

const oidcCookie = "lf_oidc"

func (a *App) googleRedirectURI() string { return a.cfg.BaseURL + "/auth/google/callback" }

func (a *App) googleStart(w http.ResponseWriter, r *http.Request) {
	if a.cfg.GoogleClientID == "" || a.cfg.GoogleClientSecret == "" {
		a.messagePage(w, http.StatusServiceUnavailable, "LinkFlow sign-in failed", "Google sign-in is not set up on this server yet.", "")
		return
	}
	client := "web"
	if r.URL.Query().Get("client") == "desktop" {
		client = "desktop"
	}
	state, nonce, verifier := store.RandomHex(24), store.RandomHex(24), store.RandomHex(48)
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Value: strings.Join([]string{client, state, nonce, verifier}, "|"),
		Path: "/auth/google/", HttpOnly: true, Secure: a.secureCookies(), SameSite: http.SameSiteLaxMode, MaxAge: 600})
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"client_id": {a.cfg.GoogleClientID}, "response_type": {"code"}, "redirect_uri": {a.googleRedirectURI()},
		"scope": {"openid email profile"}, "state": {state}, "nonce": {nonce}, "prompt": {"select_account"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	a.noCache(w)
	http.Redirect(w, r, a.googleAuthURL+"?"+q.Encode(), http.StatusFound)
}

type googleClaims struct {
	Iss           string `json:"iss"`
	Aud           any    `json:"aud"`
	Exp           int64  `json:"exp"`
	Nonce         string `json:"nonce"`
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified any    `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

func (a *App) googleCallback(w http.ResponseWriter, r *http.Request) {
	a.noCache(w)
	c, err := r.Cookie(oidcCookie)
	http.SetCookie(w, &http.Cookie{Name: oidcCookie, Value: "", Path: "/auth/google/", MaxAge: -1})
	var parts []string
	if err == nil {
		parts = strings.Split(c.Value, "|")
	}
	q := r.URL.Query()
	if len(parts) != 4 || q.Get("state") == "" || q.Get("state") != parts[1] {
		a.signInFailed(w, "", "This sign-in link expired or was started in another window. Please try again from LinkFlow.")
		return
	}
	client, nonce, verifier := parts[0], parts[2], parts[3]
	if e := q.Get("error"); e != "" {
		if e != "access_denied" {
			log.Printf("google sign-in error: %s %s", e, q.Get("error_description"))
		}
		a.signInFailed(w, client, "Google sign-in was cancelled or failed: "+e)
		return
	}
	cl, err := a.googleExchange(r.Context(), q.Get("code"), verifier)
	if err != nil {
		log.Printf("google token: %v", err)
		a.signInFailed(w, client, "We could not finish signing you in with Google. Please try again.")
		return
	}
	if cl.Nonce != nonce || !audHas(cl.Aud, a.cfg.GoogleClientID) || a.now().Unix() > cl.Exp+60 {
		a.signInFailed(w, client, "That sign-in could not be checked. Please try again.")
		return
	}
	email := strings.ToLower(strings.TrimSpace(cl.Email))
	if cl.Sub == "" || email == "" || !truthy(cl.EmailVerified) {
		a.signInFailed(w, client, "Google did not give a verified email address for this account.")
		return
	}
	if !a.emailAllowed(email) {
		a.signInFailed(w, client, "The Google account "+email+" does not have access to LinkFlow.")
		return
	}
	avatar := ""
	if p, ok := cleanHTTPURL(cl.Picture); ok && strings.HasPrefix(p, "https://") {
		avatar = p
	}
	u, err := a.st.UpsertGoogleUser(r.Context(), cl.Sub, email, sanitizeTextField(cl.Name), avatar)
	if err != nil {
		log.Printf("google user: %v", err)
		a.signInFailed(w, client, "Could not find or create a LinkFlow account for this Google account.")
		return
	}

	if client == "desktop" {
		token := store.RandomHex(32)
		if _, err := a.st.CreateDevice(r.Context(), u.ID, deviceLabel, token); err != nil {
			log.Printf("create device: %v", err)
			a.signInFailed(w, client, "Unable to create this desktop session.")
			return
		}
		v := url.Values{"token": {token}, "restUrl": {a.restURL()}, "displayName": {u.DisplayName},
			"email": {u.Email}, "userId": {strconv.FormatInt(u.ID, 10)}, "avatarUrl": {u.AvatarURL}}
		a.messagePage(w, http.StatusOK, "Signed in with Google", "Taking you back to LinkFlow…", "linkflow://auth-callback?"+v.Encode())
		return
	}

	raw := store.RandomHex(32)
	if _, err := a.st.CreateWebSession(r.Context(), u.ID, raw, sessionTTL); err != nil {
		log.Printf("create session: %v", err)
		a.signInFailed(w, client, "Unable to sign you in right now. Please try again.")
		return
	}
	a.setSessionCookie(w, raw, int(sessionTTL.Seconds()))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) signInFailed(w http.ResponseWriter, client, msg string) {
	back := ""
	if client == "web" {
		back = "/"
	}
	a.messagePage(w, http.StatusBadRequest, "LinkFlow sign-in failed", msg, back)
}

func (a *App) googleExchange(ctx context.Context, code, verifier string) (*googleClaims, error) {
	if code == "" {
		return nil, errors.New("no code")
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {a.googleRedirectURI()},
		"client_id": {a.cfg.GoogleClientID}, "client_secret": {a.cfg.GoogleClientSecret}, "code_verifier": {verifier}}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, a.googleTokenURL, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := a.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d: %.300s", res.StatusCode, body)
	}
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tok); err != nil {
		return nil, err
	}
	seg := strings.Split(tok.IDToken, ".")
	if len(seg) != 3 {
		return nil, errors.New("bad id token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(seg[1], "="))
	if err != nil {
		return nil, err
	}
	cl := &googleClaims{}
	if err := json.Unmarshal(payload, cl); err != nil {
		return nil, err
	}
	if cl.Iss != "https://accounts.google.com" && cl.Iss != "accounts.google.com" {
		return nil, fmt.Errorf("issuer %q", cl.Iss)
	}
	return cl, nil
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t == "true" || t == "1"
	case float64:
		return t == 1
	}
	return false
}

func audHas(aud any, id string) bool {
	switch t := aud.(type) {
	case string:
		return t == id
	case []any:
		for _, v := range t {
			if s, _ := v.(string); s == id {
				return true
			}
		}
	}
	return false
}

var messageTmpl = template.Must(template.New("msg").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.Title}}</title>{{if .Redirect}}<meta http-equiv="refresh" content="0;url={{.Redirect}}">{{end}}<style>body{font:15px/1.5 -apple-system,"Segoe UI",sans-serif;background:#0f172a;color:#e2e8f0;display:grid;place-items:center;min-height:100vh;margin:0}main{max-width:26rem;text-align:center;padding:2rem}a{color:#60a5fa}</style></head><body><main><h1>{{.Title}}</h1><p>{{.Message}}</p>{{if .Redirect}}<p><a href="{{.Redirect}}">Click here if LinkFlow does not open automatically.</a></p>{{else if .Back}}<p><a href="{{.Back}}">Back to LinkFlow</a></p>{{end}}</main></body></html>`))

// messagePage shows a small page; with redirect set it opens that link (the linkflow:// hand-off).
func (a *App) messagePage(w http.ResponseWriter, status int, title, msg, redirectOrBack string) {
	data := struct {
		Title, Message string
		Redirect, Back template.URL
	}{Title: title, Message: msg}
	if strings.HasPrefix(redirectOrBack, "linkflow://") {
		data.Redirect = template.URL(redirectOrBack)
	} else {
		data.Back = template.URL(redirectOrBack)
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	a.noCache(w)
	w.WriteHeader(status)
	if err := messageTmpl.Execute(w, data); err != nil {
		log.Printf("message page: %v", err)
	}
}
