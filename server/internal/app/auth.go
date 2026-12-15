package app

import (
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/store"
)

// Two ways in, both scoped to one user:
//   - desktop: a 64-hex device token in X-LinkFlow-Token (or "Authorization: Bearer"), stored
//     server-side only as its SHA-256 hash;
//   - online app: the lf_session cookie plus its CSRF token in X-WP-Nonce (the header name the
//     app already sends; kept so the app needs no change).

const (
	sessionCookie = "lf_session"
	sessionTTL    = 30 * 24 * time.Hour
	deviceLabel   = "LinkFlow for Windows (Google)"
)

var deviceTokenPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type authInfo struct {
	user     *store.User
	deviceID int64  // set for a desktop token
	session  string // raw web-session token, set for a browser sign-in
	diag     map[string]any
}

func (i *authInfo) userID() int64 {
	if i == nil || i.user == nil {
		return 0
	}
	return i.user.ID
}

// authenticate works out who is calling. It never fails the request itself; handlers that need a
// user check info.user.
func (a *App) authenticate(r *http.Request) *authInfo {
	info := &authInfo{}
	token := strings.TrimSpace(r.Header.Get("X-LinkFlow-Token"))
	mode := "x-linkflow-token"
	if token == "" {
		if h := r.Header.Get("Authorization"); len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
			token, mode = strings.TrimSpace(h[7:]), "authorization-bearer"
		}
	}
	if token != "" {
		if !deviceTokenPattern.MatchString(token) {
			info.diag = map[string]any{"state": "refused_malformed_token", "mode": mode, "tokenHeaderPresent": true,
				"tokenLength": len(token), "expectedFormat": "64 lowercase hexadecimal characters"}
			return info
		}
		deviceID, userID, err := a.st.DeviceByToken(r.Context(), token)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				log.Printf("device lookup: %v", err)
			}
			info.diag = map[string]any{"state": "refused_unknown_revoked_or_expired_token", "mode": mode, "tokenHeaderPresent": true, "tokenFormatValid": true}
			return info
		}
		u, err := a.st.UserByID(r.Context(), userID)
		if err != nil {
			info.diag = map[string]any{"state": "refused_user_missing", "mode": mode}
			return info
		}
		info.user, info.deviceID = u, deviceID
		info.diag = map[string]any{"state": "accepted_device_token", "mode": mode, "tokenHeaderPresent": true,
			"tokenFormatValid": true, "deviceId": deviceID, "userId": userID}
		return info
	}

	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		info.diag = map[string]any{"state": "refused_missing_token", "mode": "none", "tokenHeaderPresent": false}
		return info
	}
	userID, csrf, err := a.st.WebSession(r.Context(), c.Value)
	if err != nil {
		info.diag = map[string]any{"state": "refused_unknown_or_expired_session", "mode": "browser-session"}
		return info
	}
	nonce := r.Header.Get("X-WP-Nonce")
	if subtle.ConstantTimeCompare([]byte(nonce), []byte(csrf)) != 1 {
		info.diag = map[string]any{"state": "refused_missing_or_wrong_nonce", "mode": "browser-session", "noncePresent": nonce != ""}
		return info
	}
	u, err := a.st.UserByID(r.Context(), userID)
	if err != nil {
		info.diag = map[string]any{"state": "refused_user_missing", "mode": "browser-session"}
		return info
	}
	info.user, info.session = u, c.Value
	info.diag = map[string]any{"state": "accepted_browser_session", "mode": "browser-session", "userId": userID}
	return info
}

// webUser is the signed-in user for a page request (cookie only, no CSRF check: pages change nothing).
func (a *App) webUser(r *http.Request) (*store.User, string, string) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return nil, "", ""
	}
	userID, csrf, err := a.st.WebSession(r.Context(), c.Value)
	if err != nil {
		return nil, "", ""
	}
	u, err := a.st.UserByID(r.Context(), userID)
	if err != nil {
		return nil, "", ""
	}
	return u, csrf, c.Value
}

func (a *App) secureCookies() bool { return strings.HasPrefix(a.cfg.BaseURL, "https://") }

func (a *App) setSessionCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", HttpOnly: true,
		Secure: a.secureCookies(), SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

// emailAllowed applies ALLOWED_EMAILS.
func (a *App) emailAllowed(email string) bool {
	if len(a.cfg.AllowedEmails) == 0 {
		return true
	}
	email = strings.ToLower(strings.TrimSpace(email))
	for _, rule := range a.cfg.AllowedEmails {
		if rule == email || (strings.HasPrefix(rule, "@") && strings.HasSuffix(email, rule)) {
			return true
		}
	}
	return false
}

// ---- API handlers ----

// passwordSignInRemoved answers the old WordPress username/password exchange.
func (a *App) passwordSignInRemoved(w http.ResponseWriter, r *http.Request, info *authInfo) {
	a.apiError(w, r, info, http.StatusGone, "linkflow_password_signin_removed",
		"Username and password sign-in has been replaced by Google sign-in. Please use Continue with Google.", nil)
}

// signOut revokes the device token used for this request, or ends the browser sign-in.
func (a *App) signOut(w http.ResponseWriter, r *http.Request, info *authInfo) {
	if info.deviceID != 0 {
		if err := a.st.DeleteDevice(r.Context(), info.user.ID, info.deviceID); err != nil && !errors.Is(err, store.ErrNotFound) {
			log.Printf("sign out: %v", err)
		}
	}
	if info.session != "" {
		if err := a.st.DeleteWebSession(r.Context(), info.session); err != nil {
			log.Printf("sign out: %v", err)
		}
		a.setSessionCookie(w, "", -1)
	}
	a.noCache(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) listDevices(w http.ResponseWriter, r *http.Request, info *authInfo) {
	devices, err := a.st.Devices(r.Context(), info.user.ID)
	if err != nil {
		a.serverError(w, r, info, err)
		return
	}
	a.noCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (a *App) revokeDevice(w http.ResponseWriter, r *http.Request, info *authInfo) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := a.st.DeleteDevice(r.Context(), info.user.ID, id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			a.apiError(w, r, info, http.StatusNotFound, "linkflow_device_not_found", "The desktop device could not be found.", nil)
			return
		}
		a.serverError(w, r, info, err)
		return
	}
	a.noCache(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) me(w http.ResponseWriter, r *http.Request, info *authInfo) {
	a.diagResponse(w, r, info, http.StatusOK, userJSON(info.user), map[string]any{"operation": "verify_authenticated_user"}, nil)
}

func userJSON(u *store.User) map[string]any {
	return map[string]any{"id": u.ID, "displayName": u.DisplayName, "email": u.Email, "avatarUrl": u.AvatarURL}
}

func (a *App) serverError(w http.ResponseWriter, r *http.Request, info *authInfo, err error) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	a.apiError(w, r, info, http.StatusInternalServerError, "linkflow_server_error", "Something went wrong on the LinkFlow server.", nil)
}
