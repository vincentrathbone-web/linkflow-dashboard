package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/vincentrathbone-web/linkflow-dashboard/server/internal/store"
)

// Workspace sync contract (unchanged from the plugin): the app sends the whole document with
// X-LinkFlow-Version set to the version it last saw; a different stored version is refused with
// 409; each accepted save bumps the version and keeps a revision (last 20).

func (a *App) getWorkspace(w http.ResponseWriter, r *http.Request, info *authInfo) {
	ws, err := a.st.Workspace(r.Context(), info.user.ID)
	if errors.Is(err, store.ErrNotFound) {
		zero := int64(0)
		a.diagResponse(w, r, info, http.StatusOK, map[string]any{"workspace": nil, "version": 0},
			map[string]any{"operation": "pull_workspace", "databaseRowFound": false, "sectionCount": 0, "linkCount": 0}, &zero)
		return
	}
	if err != nil {
		a.serverError(w, r, info, err)
		return
	}
	var counts struct {
		Sections []json.RawMessage `json:"sections"`
		Links    []json.RawMessage `json:"links"`
	}
	decoded := json.Unmarshal(ws.Doc, &counts) == nil
	a.diagResponse(w, r, info, http.StatusOK,
		map[string]any{"workspace": ws.Doc, "version": ws.Version, "updatedAt": ws.UpdatedAt},
		map[string]any{"operation": "pull_workspace", "databaseRowFound": true, "storedBytes": len(ws.Doc), "jsonDecoded": decoded,
			"sectionCount": len(counts.Sections), "linkCount": len(counts.Links), "databaseVersion": ws.Version, "databaseUpdatedAt": ws.UpdatedAt},
		&ws.Version)
}

func (a *App) saveWorkspace(w http.ResponseWriter, r *http.Request, info *authInfo) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		a.apiError(w, r, info, http.StatusRequestEntityTooLarge, "linkflow_workspace_too_large", "This workspace exceeds its supported size.", nil)
		return
	}
	expected, _ := strconv.ParseInt(strings.TrimSpace(r.Header.Get("X-LinkFlow-Version")), 10, 64)
	if expected < 0 {
		expected = -expected
	}
	a.storeWorkspace(w, r, info, body, expected)
}

// storeWorkspace validates doc against the stored one and saves it as the next version.
func (a *App) storeWorkspace(w http.ResponseWriter, r *http.Request, info *authInfo, body []byte, expected int64) {
	var raw any
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&raw); err != nil {
		raw = nil
	}
	var clean *cleanWorkspace
	res, err := a.st.SaveWorkspace(r.Context(), info.user.ID, expected, func(previous json.RawMessage) ([]byte, error) {
		var prev map[string]any
		if len(previous) > 0 {
			_ = json.Unmarshal(previous, &prev)
		}
		c, err := sanitizeWorkspace(raw, prev, a.now())
		if err != nil {
			return nil, err
		}
		clean = c
		return json.Marshal(c)
	})
	var bad *workspaceError
	var conflict *store.ConflictError
	switch {
	case errors.As(err, &bad):
		data := map[string]any{"diagnostics": a.diagnostics(r, info, map[string]any{"operation": "push_workspace", "validation": "refused"})}
		for k, v := range bad.Extra {
			data[k] = v
		}
		a.apiError(w, r, info, http.StatusBadRequest, bad.Code, bad.Message, data)
	case errors.As(err, &conflict):
		a.apiError(w, r, info, http.StatusConflict, "linkflow_conflict",
			"This workspace was updated on another device. Refresh before saving again.",
			map[string]any{"currentVersion": conflict.Current, "diagnostics": a.diagnostics(r, info, map[string]any{
				"operation": "push_workspace", "writeDecision": "refused_version_conflict", "expectedVersion": expected,
				"currentVersion": conflict.Current, "sectionCount": len(clean.Sections), "linkCount": len(clean.Links)})})
	case err != nil:
		a.serverError(w, r, info, err)
	default:
		writeMode := "update"
		if res.Previous == 0 {
			writeMode = "insert"
		}
		a.diagResponse(w, r, info, http.StatusOK, map[string]any{"version": res.Version, "updatedAt": res.UpdatedAt},
			map[string]any{"operation": "push_workspace", "writeDecision": "accepted_and_persisted", "writeMode": writeMode,
				"expectedVersion": expected, "previousVersion": res.Previous, "newVersion": res.Version, "encodedBytes": res.Bytes,
				"sectionCount": len(clean.Sections), "linkCount": len(clean.Links), "databaseUpdatedAt": res.UpdatedAt},
			&res.Version)
	}
}

func (a *App) listRevisions(w http.ResponseWriter, r *http.Request, info *authInfo) {
	revs, err := a.st.Revisions(r.Context(), info.user.ID)
	if err != nil {
		a.serverError(w, r, info, err)
		return
	}
	a.noCache(w)
	writeJSON(w, http.StatusOK, map[string]any{"revisions": revs})
}

// restoreRevision saves an old version again as the newest one.
func (a *App) restoreRevision(w http.ResponseWriter, r *http.Request, info *authInfo) {
	version, _ := strconv.ParseInt(r.PathValue("version"), 10, 64)
	doc, err := a.st.RevisionDoc(r.Context(), info.user.ID, version)
	if errors.Is(err, store.ErrNotFound) {
		a.apiError(w, r, info, http.StatusNotFound, "linkflow_revision_not_found", "The requested workspace revision no longer exists.", nil)
		return
	}
	if err != nil {
		a.serverError(w, r, info, err)
		return
	}
	current, err := a.st.CurrentVersion(r.Context(), info.user.ID)
	if err != nil {
		a.serverError(w, r, info, err)
		return
	}
	a.storeWorkspace(w, r, info, doc, current)
}
