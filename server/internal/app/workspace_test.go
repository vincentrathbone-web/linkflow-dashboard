package app

import (
	"fmt"
	"net/http"
	"testing"
)

func TestWorkspaceSaveConflictRevisionsRestore(t *testing.T) {
	e := newTestEnv(t)
	_, tok := e.user("a@example.com")
	auth := []string{"X-LinkFlow-Token", tok}

	r := e.do("GET", api("workspace"), nil, auth...)
	if r.Status != 200 {
		t.Fatalf("first GET: %d %s", r.Status, r.Body)
	}
	if m := r.json(t); m["workspace"] != nil || m["version"].(float64) != 0 {
		t.Fatalf("empty workspace expected, got %v", m)
	}

	first := minimalWorkspace()
	r = e.do("POST", api("workspace"), first, append(auth, "X-LinkFlow-Version", "0")...)
	if r.Status != 200 || r.json(t)["version"].(float64) != 1 {
		t.Fatalf("first save: %d %s", r.Status, r.Body)
	}
	if r.Header.Get("X-LinkFlow-Workspace-Version") != "1" {
		t.Fatalf("version header: %q", r.Header.Get("X-LinkFlow-Workspace-Version"))
	}

	// A save based on version 0 is now stale.
	r = e.do("POST", api("workspace"), first, append(auth, "X-LinkFlow-Version", "0")...)
	if r.Status != http.StatusConflict {
		t.Fatalf("stale save: want 409, got %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	if m["code"] != "linkflow_conflict" || m["data"].(map[string]any)["currentVersion"].(float64) != 1 {
		t.Fatalf("conflict body: %v", m)
	}

	second := minimalWorkspace()
	second["sections"].([]any)[0].(map[string]any)["name"] = "Changed"
	r = e.do("POST", api("workspace"), second, append(auth, "X-LinkFlow-Version", "1")...)
	if r.Status != 200 || r.json(t)["version"].(float64) != 2 {
		t.Fatalf("second save: %d %s", r.Status, r.Body)
	}

	r = e.do("GET", api("workspace"), nil, auth...)
	m = r.json(t)
	ws := m["workspace"].(map[string]any)
	if m["version"].(float64) != 2 || ws["sections"].([]any)[0].(map[string]any)["name"] != "Changed" {
		t.Fatalf("GET after save: %v", m)
	}
	if _, ok := ws["todos"]; !ok {
		t.Fatalf("stored document should carry todos: %v", ws)
	}

	r = e.do("GET", api("workspace/revisions"), nil, auth...)
	revs := r.json(t)["revisions"].([]any)
	if len(revs) != 2 || revs[0].(map[string]any)["version"].(float64) != 2 {
		t.Fatalf("revisions: %s", r.Body)
	}

	r = e.do("POST", api("workspace/revisions/1/restore"), nil, auth...)
	if r.Status != 200 || r.json(t)["version"].(float64) != 3 {
		t.Fatalf("restore: %d %s", r.Status, r.Body)
	}
	ws = e.do("GET", api("workspace"), nil, auth...).json(t)["workspace"].(map[string]any)
	if ws["sections"].([]any)[0].(map[string]any)["name"] != "Work" {
		t.Fatalf("restore did not bring back version 1: %v", ws)
	}
	if r := e.do("POST", api("workspace/revisions/99/restore"), nil, auth...); r.Status != 404 {
		t.Fatalf("missing revision: %d", r.Status)
	}
}

func TestRevisionsKeepTwenty(t *testing.T) {
	e := newTestEnv(t)
	_, tok := e.user("a@example.com")
	for v := 0; v < 25; v++ {
		r := e.do("POST", api("workspace"), minimalWorkspace(), "X-LinkFlow-Token", tok, "X-LinkFlow-Version", fmt.Sprint(v))
		if r.Status != 200 {
			t.Fatalf("save %d: %d %s", v, r.Status, r.Body)
		}
	}
	revs := e.do("GET", api("workspace/revisions"), nil, "X-LinkFlow-Token", tok).json(t)["revisions"].([]any)
	if len(revs) != 20 || revs[0].(map[string]any)["version"].(float64) != 25 || revs[19].(map[string]any)["version"].(float64) != 6 {
		t.Fatalf("want versions 25..6, got %d entries", len(revs))
	}
}

// An older client that does not know todos/timesheet/panelLayout must not wipe them.
func TestOlderClientKeepsNewerFields(t *testing.T) {
	e := newTestEnv(t)
	_, tok := e.user("a@example.com")
	auth := []string{"X-LinkFlow-Token", tok}

	full := minimalWorkspace()
	full["todos"] = []any{map[string]any{"id": "t1", "text": "Call Bob", "priority": "high"}}
	full["timesheet"] = map[string]any{"sessionStartedAt": "2026-12-15T08:00:00.000Z", "pausedElapsedMs": 5000,
		"sessions": []any{map[string]any{"id": "s1", "start": "2026-12-14T08:00:00Z", "end": "2026-12-14T09:00:00Z", "durationSeconds": 3600}}}
	full["panelLayout"] = map[string]any{"widgets": []any{map[string]any{"id": "todo", "column": "right", "order": 0, "heightUnits": 99}}}
	if r := e.do("POST", api("workspace"), full, append(auth, "X-LinkFlow-Version", "0")...); r.Status != 200 {
		t.Fatalf("save: %d %s", r.Status, r.Body)
	}
	if r := e.do("POST", api("workspace"), minimalWorkspace(), append(auth, "X-LinkFlow-Version", "1")...); r.Status != 200 {
		t.Fatalf("old-client save: %d %s", r.Status, r.Body)
	}
	ws := e.do("GET", api("workspace"), nil, auth...).json(t)["workspace"].(map[string]any)
	if n := len(ws["todos"].([]any)); n != 1 {
		t.Fatalf("todos lost: %v", ws["todos"])
	}
	ts := ws["timesheet"].(map[string]any)
	if ts["sessionStartedAt"] != "2026-12-15T08:00:00.000Z" || ts["pausedElapsedMs"].(float64) != 5000 || len(ts["sessions"].([]any)) != 1 {
		t.Fatalf("timesheet lost: %v", ts)
	}
	w := ws["panelLayout"].(map[string]any)["widgets"].([]any)[0].(map[string]any)
	if w["column"] != "right" || w["heightUnits"].(float64) != 60 {
		t.Fatalf("widget: %v", w)
	}

	// An explicit empty list still clears.
	cleared := minimalWorkspace()
	cleared["todos"] = []any{}
	e.do("POST", api("workspace"), cleared, append(auth, "X-LinkFlow-Version", "2")...)
	ws = e.do("GET", api("workspace"), nil, auth...).json(t)["workspace"].(map[string]any)
	if n := len(ws["todos"].([]any)); n != 0 {
		t.Fatalf("todos should be cleared, got %d", n)
	}
}

func TestBadWorkspaceRefused(t *testing.T) {
	e := newTestEnv(t)
	_, tok := e.user("a@example.com")
	cases := map[string]func(map[string]any){
		"linkflow_invalid_workspace": func(w map[string]any) { delete(w, "theme") },
		"linkflow_invalid_section":   func(w map[string]any) { w["sections"] = []any{map[string]any{"id": "x"}} },
		"linkflow_invalid_link": func(w map[string]any) {
			w["links"].([]any)[0].(map[string]any)["sectionId"] = "nope"
		},
		"linkflow_invalid_url": func(w map[string]any) {
			w["links"].([]any)[0].(map[string]any)["url"] = "ftp://files.example.com"
		},
		"linkflow_invalid_theme": func(w map[string]any) { w["theme"].(map[string]any)["accentColor"] = "blue" },
		"linkflow_invalid_todo":  func(w map[string]any) { w["todos"] = []any{map[string]any{"id": "t", "text": "  "}} },
		"linkflow_invalid_session": func(w map[string]any) {
			w["timesheet"] = map[string]any{"sessions": []any{map[string]any{"id": "s", "start": "yesterday", "end": "today"}}}
		},
		"linkflow_invalid_widget": func(w map[string]any) {
			w["panelLayout"] = map[string]any{"widgets": []any{map[string]any{"id": "weather"}}}
		},
		"linkflow_workspace_too_large": func(w map[string]any) {
			s := []any{}
			for i := 0; i <= maxSections; i++ {
				s = append(s, map[string]any{"id": fmt.Sprint("s", i), "name": "S"})
			}
			w["sections"] = s
		},
	}
	for code, mutate := range cases {
		w := minimalWorkspace()
		mutate(w)
		r := e.do("POST", api("workspace"), w, "X-LinkFlow-Token", tok, "X-LinkFlow-Version", "0")
		if r.Status != 400 || r.json(t)["code"] != code {
			t.Errorf("%s: got %d %s", code, r.Status, r.Body)
		}
	}
	if r := e.do("POST", api("workspace"), "not json", "X-LinkFlow-Token", tok, "X-LinkFlow-Version", "0"); r.Status != 400 {
		t.Errorf("non-JSON body: %d", r.Status)
	}
	// A refused document never bumps the version.
	if v := e.do("GET", api("workspace"), nil, "X-LinkFlow-Token", tok).json(t)["version"].(float64); v != 0 {
		t.Fatalf("version moved to %v", v)
	}
}

func TestUsersAreKeptApart(t *testing.T) {
	e := newTestEnv(t)
	_, tokA := e.user("a@example.com")
	_, tokB := e.user("b@example.com")
	e.do("POST", api("workspace"), minimalWorkspace(), "X-LinkFlow-Token", tokA, "X-LinkFlow-Version", "0")
	m := e.do("GET", api("workspace"), nil, "X-LinkFlow-Token", tokB).json(t)
	if m["workspace"] != nil || m["version"].(float64) != 0 {
		t.Fatalf("user B sees user A's workspace: %v", m)
	}
}
