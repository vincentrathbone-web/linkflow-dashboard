package app

import (
	"encoding/json"
	"testing"
	"time"
)

func sanitizeJSON(t *testing.T, doc string) (*cleanWorkspace, error) {
	t.Helper()
	var raw any
	if err := json.Unmarshal([]byte(doc), &raw); err != nil {
		t.Fatal(err)
	}
	return sanitizeWorkspace(raw, nil, time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC))
}

func TestSanitizeLinks(t *testing.T) {
	c, err := sanitizeJSON(t, `{
		"sections":[{"id":"Work Stuff!","name":" <b>Work</b>\n tools ","order":"3"}],
		"links":[
			{"id":"A1","name":"Router","url":"192.168.1.1:8443/admin","sectionId":"workstuff","clickCount":-4,"description":"line 1\nline   2"},
			{"id":"a2","name":"Local","url":"http://localhost:3000/x y","sectionId":"WorkStuff","isFavorite":"0","isArchived":1}
		],
		"theme":{"accentColor":"#ABCDEF","bgBlur":250,"cardOpacity":0.1,"headingWeight":"950","headingScale":2,"canvasImageUrl":"javascript:alert(1)","preset":"neon"}
	}`)
	if err != nil {
		t.Fatal(err)
	}
	s := c.Sections[0]
	if s.ID != "workstuff" || s.Name != "Work tools" || s.Order != 3 || s.Icon != "folder" || s.DefaultState != "expanded" {
		t.Errorf("section: %+v", s)
	}
	l := c.Links[0]
	if l.ID != "a1" || l.URL != "https://192.168.1.1:8443/admin" || l.ClickCount != 4 || l.Description != "line 1\nline 2" || l.Icon != "link" {
		t.Errorf("link 0: %+v", l)
	}
	if l.CreatedAt != "2026-12-15T10:00:00+00:00" {
		t.Errorf("createdAt default: %q", l.CreatedAt)
	}
	l = c.Links[1]
	if l.URL != "http://localhost:3000/x%20y" || l.IsFavorite || !l.IsArchived {
		t.Errorf("link 1: %+v", l)
	}
	th := c.Theme
	if th.Preset != "light" || th.AccentColor != "#ABCDEF" || th.BgBlur != 100 || th.CardOpacity != 0.2 ||
		th.HeadingWeight != 900 || th.HeadingScale != 1.2 || th.CanvasImageURL != "" || th.LinkTextScale != 1 || th.BgOverlayOpacity != 0.65 {
		t.Errorf("theme: %+v", th)
	}
	if c.Timesheet.WeeklyTargetHours != 40 || c.Timesheet.Sessions == nil || c.Todos == nil || c.PanelLayout.Widgets == nil {
		t.Errorf("defaults: %+v", c.Timesheet)
	}
}

func TestSanitizeTodosAndTimesheet(t *testing.T) {
	c, err := sanitizeJSON(t, `{"sections":[],"links":[],"theme":{"accentColor":"#000000"},
		"todos":[{"id":"t1","text":"Do it","priority":"urgent","dueDate":"next week","done":true},
		         {"id":"t2","text":"Later","priority":"low","dueDate":"2026-12-20"}],
		"timesheet":{"currentSessionStart":"bad","sessionStartedAt":null,"pausedElapsedMs":-5,"weeklyTargetHours":500,"sessions":[]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if c.Todos[0].Priority != nil || c.Todos[0].DueDate != nil || !c.Todos[0].Done {
		t.Errorf("todo 0: %+v", c.Todos[0])
	}
	if *c.Todos[1].Priority != "low" || *c.Todos[1].DueDate != "2026-12-20" {
		t.Errorf("todo 1: %+v", c.Todos[1])
	}
	ts := c.Timesheet
	if ts.CurrentSessionStart != nil || ts.SessionStartedAt != nil || ts.PausedElapsedMs != 0 || ts.WeeklyTargetHours != 168 {
		t.Errorf("timesheet: %+v", ts)
	}
}

func TestPHPHelpers(t *testing.T) {
	for v, want := range map[any]bool{nil: true, false: true, 0.0: true, "": true, "0": true, "a": false, 1.0: false, true: false} {
		if phpEmpty(v) != want {
			t.Errorf("phpEmpty(%#v) = %v", v, !want)
		}
	}
	if phpEmpty([]any{}) != true || phpEmpty([]any{1.0}) != false {
		t.Error("phpEmpty arrays")
	}
	if absint("-12abc") != 12 || absint(3.9) != 3 || absint(true) != 1 || absint("x") != 0 {
		t.Error("absint")
	}
	if phpString(5.0) != "5" || phpString(true) != "1" || phpString(nil) != "" {
		t.Error("phpString")
	}
	if sanitizeKey("Ab-C_d!é") != "ab-c_d" || sanitizeKey(map[string]any{}) != "" {
		t.Error("sanitizeKey")
	}
	if got := sanitizeTextField("a <script>x()</script>b\t\tc  <i>d</i> 1 < 2"); got != "a b c d 1 < 2" {
		t.Errorf("sanitizeTextField: %q", got)
	}
	for _, bad := range []string{"https://", "mailto:x@y.z", "file:///c:/x", "javascript:alert(1)"} {
		if _, ok := cleanHTTPURL(bad); ok {
			t.Errorf("cleanHTTPURL accepted %q", bad)
		}
	}
	for _, good := range []string{"http://10.0.0.5:8080", "https://intranet.local/a?b=c#d", "http://[::1]:3000/"} {
		if _, ok := cleanHTTPURL(good); !ok {
			t.Errorf("cleanHTTPURL refused %q", good)
		}
	}
}
