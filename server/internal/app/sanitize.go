package app

// A port of the WordPress plugin's sanitize_workspace() (class-linkflow-dashboard.php, plugin
// 0.4.36). The rules, limits, defaults and error codes are kept the same, so a document the plugin
// accepted is accepted here and stored in the same shape. The small PHP helpers it relied on
// (empty(), absint(), (string), (float), sanitize_key(), sanitize_text_field() ...) are rebuilt
// below for JSON values as decoded by encoding/json (map[string]any, []any, float64, string, bool, nil).

import (
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits, as in the plugin.
const (
	maxSections = 100
	maxLinks    = 5000
	maxTodos    = 500
	maxSessions = 2000
	maxWidgets  = 20
)

// workspaceError is a refused document: HTTP 400 with a WordPress-style error code.
type workspaceError struct {
	Code    string
	Message string
	Extra   map[string]any
}

func (e *workspaceError) Error() string { return e.Message }

func badWorkspace(code, msg string) *workspaceError { return &workspaceError{Code: code, Message: msg} }

// Output shapes. Field order matches the plugin's json_encode output.

type outSection struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Icon          string `json:"icon"`
	IsExpanded    bool   `json:"isExpanded"`
	AllowCollapse bool   `json:"allowCollapse"`
	DefaultState  string `json:"defaultState"`
	Order         int64  `json:"order"`
}

type outLink struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	SectionID   string `json:"sectionId"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	Category    string `json:"category"`
	IsFavorite  bool   `json:"isFavorite"`
	IsArchived  bool   `json:"isArchived"`
	ClickCount  int64  `json:"clickCount"`
	CreatedAt   string `json:"createdAt"`
}

type outTodo struct {
	ID        string  `json:"id"`
	Text      string  `json:"text"`
	Done      bool    `json:"done"`
	Priority  *string `json:"priority"`
	DueDate   *string `json:"dueDate"`
	CreatedAt string  `json:"createdAt"`
}

type outSession struct {
	ID              string `json:"id"`
	Start           string `json:"start"`
	End             string `json:"end"`
	DurationSeconds int64  `json:"durationSeconds"`
	Activity        string `json:"activity"`
}

type outTimesheet struct {
	CurrentSessionStart *string      `json:"currentSessionStart"`
	SessionStartedAt    *string      `json:"sessionStartedAt"`
	PausedElapsedMs     int64        `json:"pausedElapsedMs"`
	Sessions            []outSession `json:"sessions"`
	WeeklyTargetHours   float64      `json:"weeklyTargetHours"`
}

type outWidget struct {
	ID          string `json:"id"`
	Column      string `json:"column"`
	Order       int64  `json:"order"`
	HeightUnits *int64 `json:"heightUnits"`
}

type outPanelLayout struct {
	Widgets []outWidget `json:"widgets"`
}

type outTheme struct {
	Preset           string  `json:"preset"`
	AccentColor      string  `json:"accentColor"`
	BgBlur           int64   `json:"bgBlur"`
	ShowCanvasImage  bool    `json:"showCanvasImage"`
	CanvasImageURL   string  `json:"canvasImageUrl"`
	CardOpacity      float64 `json:"cardOpacity"`
	FontPairID       string  `json:"fontPairId"`
	HeadingWeight    int64   `json:"headingWeight"`
	HeadingScale     float64 `json:"headingScale"`
	LinkTextScale    float64 `json:"linkTextScale"`
	BgOverlayOpacity float64 `json:"bgOverlayOpacity"`
}

// cleanWorkspace is the stored document.
type cleanWorkspace struct {
	Sections    []outSection   `json:"sections"`
	Links       []outLink      `json:"links"`
	PanelLayout outPanelLayout `json:"panelLayout"`
	Todos       []outTodo      `json:"todos"`
	Timesheet   outTimesheet   `json:"timesheet"`
	Theme       outTheme       `json:"theme"`
}

var (
	isoDateTime  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})?)?$`)
	hexColour    = regexp.MustCompile(`^#[a-fA-F0-9]{6}$`)
	hasScheme    = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://`)
	urlBadChars  = regexp.MustCompile(`(?i)[^a-z0-9\-~+_.?#=!&;,/:%@$|*'()\[\]\x{80}-\x{10FFFF}]`)
	keyBadChars  = regexp.MustCompile(`[^a-z0-9_\-]`)
	htmlTag      = regexp.MustCompile(`(?s)<[a-zA-Z/!?][^>]*>`)
	scriptStyle  = regexp.MustCompile(`(?is)<(script|style)[^>]*?>.*?</(script|style)>`)
	runOfSpace   = regexp.MustCompile(`[\r\n\t ]+`)
	runOfInlineW = regexp.MustCompile(`[\t ]+`)
)

// sanitizeWorkspace checks and cleans an untrusted workspace document. previous is the stored
// document (nil when there is none): todos, timesheet and panelLayout missing from the request
// fall back to it, so a save from an older client that does not know those fields keeps them.
func sanitizeWorkspace(raw any, previous map[string]any, now time.Time) (*cleanWorkspace, error) {
	ws, ok := raw.(map[string]any)
	sectionsRaw, okS := listOf(ws, "sections")
	linksRaw, okL := listOf(ws, "links")
	theme, okT := ws["theme"].(map[string]any)
	if !ok || !okS || !okL || !okT {
		return nil, badWorkspace("linkflow_invalid_workspace", "A workspace must contain sections, links, and theme settings.")
	}

	prevTodos, _ := listOf(previous, "todos")
	prevTimesheet, _ := previous["timesheet"].(map[string]any)
	prevPanel, _ := previous["panelLayout"].(map[string]any)

	rawTodos, ok := listOf(ws, "todos")
	if !ok {
		rawTodos = prevTodos
	}
	rawTimesheet, ok := ws["timesheet"].(map[string]any)
	if !ok {
		rawTimesheet = prevTimesheet
	}
	rawSessions, _ := listOf(rawTimesheet, "sessions")
	rawPanel, ok := ws["panelLayout"].(map[string]any)
	if !ok {
		rawPanel = prevPanel
	}
	rawWidgets, _ := listOf(rawPanel, "widgets")

	if len(sectionsRaw) > maxSections || len(linksRaw) > maxLinks || len(rawTodos) > maxTodos ||
		len(rawSessions) > maxSessions || len(rawWidgets) > maxWidgets {
		return nil, badWorkspace("linkflow_workspace_too_large", "This workspace exceeds its supported size.")
	}

	nowISO := now.UTC().Format("2006-01-02T15:04:05+00:00")
	out := &cleanWorkspace{Sections: []outSection{}, Links: []outLink{}, Todos: []outTodo{}}

	sectionIDs := map[string]bool{}
	for _, item := range sectionsRaw {
		s, ok := item.(map[string]any)
		if !ok || phpEmpty(s["id"]) || phpEmpty(s["name"]) {
			return nil, badWorkspace("linkflow_invalid_section", "Every section needs an ID and a name.")
		}
		order := int64(len(out.Sections) + 1)
		if isset(s, "order") {
			order = absint(s["order"])
		}
		defaultState := "expanded"
		if str, ok := s["defaultState"].(string); ok && str == "collapsed" {
			defaultState = "collapsed"
		}
		sec := outSection{
			ID:            sanitizeKey(s["id"]),
			Name:          sanitizeTextField(phpString(s["name"])),
			Icon:          sanitizeKey(orDefault(s, "icon", "folder")),
			IsExpanded:    !phpEmpty(s["isExpanded"]),
			AllowCollapse: !phpEmpty(s["allowCollapse"]),
			DefaultState:  defaultState,
			Order:         order,
		}
		out.Sections = append(out.Sections, sec)
		sectionIDs[sec.ID] = true
	}

	for _, item := range linksRaw {
		l, ok := item.(map[string]any)
		if !ok || phpEmpty(l["id"]) || phpEmpty(l["name"]) || phpEmpty(l["url"]) || phpEmpty(l["sectionId"]) || !sectionIDs[sanitizeKey(l["sectionId"])] {
			return nil, badWorkspace("linkflow_invalid_link", "Every link needs a valid section, name, and URL.")
		}
		rawURL := strings.TrimSpace(phpString(l["url"]))
		// Older local workspaces can hold a bare domain ("portal.example.com"): upgrade it to HTTPS.
		if !hasScheme.MatchString(rawURL) {
			rawURL = "https://" + strings.TrimLeft(rawURL, "/")
		}
		clean, ok := cleanHTTPURL(rawURL)
		if !ok {
			e := badWorkspace("linkflow_invalid_url", `The URL saved for "`+sanitizeTextField(phpString(l["name"]))+`" is not a valid HTTP or HTTPS address.`)
			e.Extra = map[string]any{"linkId": sanitizeKey(l["id"])}
			return nil, e
		}
		createdAt := nowISO
		if isset(l, "createdAt") {
			createdAt = sanitizeTextField(phpString(l["createdAt"]))
		}
		var clicks int64
		if isset(l, "clickCount") {
			clicks = absint(l["clickCount"])
		}
		out.Links = append(out.Links, outLink{
			ID:          sanitizeKey(l["id"]),
			Name:        sanitizeTextField(phpString(l["name"])),
			URL:         clean,
			SectionID:   sanitizeKey(l["sectionId"]),
			Icon:        sanitizeKey(orDefault(l, "icon", "link")),
			Description: sanitizeTextareaField(phpString(orDefault(l, "description", ""))),
			Category:    sanitizeTextField(phpString(orDefault(l, "category", ""))),
			IsFavorite:  !phpEmpty(l["isFavorite"]),
			IsArchived:  !phpEmpty(l["isArchived"]),
			ClickCount:  clicks,
			CreatedAt:   createdAt,
		})
	}

	accent, _ := theme["accentColor"].(string)
	if phpEmpty(theme["accentColor"]) || !hexColour.MatchString(phpString(theme["accentColor"])) {
		return nil, badWorkspace("linkflow_invalid_theme", "The accent colour must be a six-digit hexadecimal value.")
	}
	if accent == "" {
		accent = phpString(theme["accentColor"])
	}

	for _, item := range rawTodos {
		t, ok := item.(map[string]any)
		if !ok || phpEmpty(t["id"]) || !isset(t, "text") || strings.TrimSpace(phpString(t["text"])) == "" {
			return nil, badWorkspace("linkflow_invalid_todo", "Every task needs an ID and text.")
		}
		var priority *string
		if p, ok := t["priority"].(string); ok && (p == "low" || p == "medium" || p == "high") {
			priority = &p
		}
		var due *string
		if !phpEmpty(t["dueDate"]) && isoDateTime.MatchString(phpString(t["dueDate"])) {
			d := sanitizeTextField(phpString(t["dueDate"]))
			due = &d
		}
		createdAt := nowISO
		if isset(t, "createdAt") {
			createdAt = sanitizeTextField(phpString(t["createdAt"]))
		}
		out.Todos = append(out.Todos, outTodo{
			ID:        sanitizeKey(t["id"]),
			Text:      sanitizeTextField(runeSubstr(phpString(t["text"]), 500)),
			Done:      !phpEmpty(t["done"]),
			Priority:  priority,
			DueDate:   due,
			CreatedAt: createdAt,
		})
	}

	sessions := []outSession{}
	for _, item := range rawSessions {
		s, ok := item.(map[string]any)
		if !ok || phpEmpty(s["id"]) || phpEmpty(s["start"]) || phpEmpty(s["end"]) ||
			!isoDateTime.MatchString(phpString(s["start"])) || !isoDateTime.MatchString(phpString(s["end"])) {
			return nil, badWorkspace("linkflow_invalid_session", "Every timesheet session needs a valid start and end time.")
		}
		var dur int64
		if isset(s, "durationSeconds") {
			dur = absint(s["durationSeconds"])
		}
		activity := ""
		if !phpEmpty(s["activity"]) {
			activity = sanitizeTextareaField(runeSubstr(phpString(s["activity"]), 1000))
		}
		sessions = append(sessions, outSession{
			ID:              sanitizeKey(s["id"]),
			Start:           sanitizeTextField(phpString(s["start"])),
			End:             sanitizeTextField(phpString(s["end"])),
			DurationSeconds: dur,
			Activity:        activity,
		})
	}

	var currentStart *string
	if !phpEmpty(rawTimesheet["currentSessionStart"]) && isoDateTime.MatchString(phpString(rawTimesheet["currentSessionStart"])) {
		v := sanitizeTextField(phpString(rawTimesheet["currentSessionStart"]))
		currentStart = &v
	}
	// sessionStartedAt / pausedElapsedMs follow the same "missing falls back to what was stored"
	// rule, so an older client that predates pausing cannot wipe a paused session.
	var startedAt *string
	if v, present := rawTimesheet["sessionStartedAt"]; present {
		if !phpEmpty(v) && isoDateTime.MatchString(phpString(v)) {
			s := sanitizeTextField(phpString(v))
			startedAt = &s
		}
	} else if !phpEmpty(prevTimesheet["sessionStartedAt"]) {
		s := sanitizeTextField(phpString(prevTimesheet["sessionStartedAt"]))
		startedAt = &s
	}
	var paused int64
	if v, present := rawTimesheet["pausedElapsedMs"]; present {
		if v != nil {
			paused = max(0, phpInt(v))
		}
	} else if isset(prevTimesheet, "pausedElapsedMs") {
		paused = max(0, phpInt(prevTimesheet["pausedElapsedMs"]))
	}
	weekly := 40.0
	if isset(rawTimesheet, "weeklyTargetHours") {
		weekly = phpFloat(rawTimesheet["weeklyTargetHours"])
	}
	out.Timesheet = outTimesheet{
		CurrentSessionStart: currentStart,
		SessionStartedAt:    startedAt,
		PausedElapsedMs:     paused,
		Sessions:            sessions,
		WeeklyTargetHours:   math.Min(168, math.Max(0, weekly)),
	}

	// Mirrors WIDGET_MIN_ROWS/WIDGET_MAX_ROWS in
	// linkflow-dashboard/src/components/widgets/gridConstants.ts — keep in sync.
	widgets := []outWidget{}
	for _, item := range rawWidgets {
		w, ok := item.(map[string]any)
		id, _ := w["id"].(string)
		if !ok || (id != "todo" && id != "timesheet") {
			return nil, badWorkspace("linkflow_invalid_widget", "Every panel-layout widget needs a valid ID.")
		}
		var height *int64
		if v, present := w["heightUnits"]; present && v != nil {
			h := min(60, max(6, absint(v)))
			height = &h
		}
		column := "left"
		if c, ok := w["column"].(string); ok && c == "right" {
			column = "right"
		}
		order := int64(len(widgets))
		if isset(w, "order") {
			order = absint(w["order"])
		}
		widgets = append(widgets, outWidget{ID: id, Column: column, Order: order, HeightUnits: height})
	}
	out.PanelLayout = outPanelLayout{Widgets: widgets}

	preset := "light"
	if p, ok := theme["preset"].(string); ok && (p == "light" || p == "dark" || p == "glass") {
		preset = p
	}
	canvas := ""
	if isset(theme, "canvasImageUrl") {
		canvas = escURLRaw(phpString(theme["canvasImageUrl"]))
	}
	fontPair := ""
	if isset(theme, "fontPairId") {
		fontPair = sanitizeKey(theme["fontPairId"])
	}
	out.Theme = outTheme{
		Preset:           preset,
		AccentColor:      accent,
		BgBlur:           min(100, max(0, absintOr(theme, "bgBlur", 0))),
		ShowCanvasImage:  !phpEmpty(theme["showCanvasImage"]),
		CanvasImageURL:   canvas,
		CardOpacity:      math.Min(1, math.Max(0.2, floatOr(theme, "cardOpacity", 0.85))),
		FontPairID:       fontPair,
		HeadingWeight:    min(900, max(300, absintOr(theme, "headingWeight", 700))),
		HeadingScale:     math.Min(1.2, math.Max(0.85, floatOr(theme, "headingScale", 1))),
		LinkTextScale:    math.Min(1.2, math.Max(0.85, floatOr(theme, "linkTextScale", 1))),
		BgOverlayOpacity: math.Min(1, math.Max(0, floatOr(theme, "bgOverlayOpacity", 0.65))),
	}
	return out, nil
}

// ---- PHP-like helpers ----

// listOf returns m[key] as a JSON array (PHP is_array on a list).
func listOf(m map[string]any, key string) ([]any, bool) {
	if m == nil {
		return nil, false
	}
	l, ok := m[key].([]any)
	return l, ok
}

// isset is PHP isset($m[$key]): present and not null.
func isset(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	v, ok := m[key]
	return ok && v != nil
}

func orDefault(m map[string]any, key string, def any) any {
	if isset(m, key) {
		return m[key]
	}
	return def
}

// phpEmpty is PHP empty(): null, false, 0, 0.0, "", "0" and empty arrays.
func phpEmpty(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case bool:
		return !t
	case float64:
		return t == 0
	case string:
		return t == "" || t == "0"
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}

// phpString is PHP (string) cast.
func phpString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "1"
		}
		return ""
	case float64:
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'G', 14, 64)
	case []any, map[string]any:
		return "Array"
	}
	return ""
}

var numericPrefix = regexp.MustCompile(`^\s*[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?`)

// phpFloat is PHP (float) cast.
func phpFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case bool:
		if t {
			return 1
		}
		return 0
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(numericPrefix.FindString(t)), 64)
		return f
	case []any:
		if len(t) > 0 {
			return 1
		}
	case map[string]any:
		if len(t) > 0 {
			return 1
		}
	}
	return 0
}

// phpInt is PHP (int) cast (truncates toward zero).
func phpInt(v any) int64 {
	f := phpFloat(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	if f > math.MaxInt64/2 {
		return math.MaxInt64 / 2
	}
	if f < math.MinInt64/2 {
		return math.MinInt64 / 2
	}
	return int64(f)
}

// absint is WordPress absint(): abs((int) v).
func absint(v any) int64 {
	n := phpInt(v)
	if n < 0 {
		return -n
	}
	return n
}

func absintOr(m map[string]any, key string, def int64) int64 {
	if isset(m, key) {
		return absint(m[key])
	}
	return def
}

func floatOr(m map[string]any, key string, def float64) float64 {
	if isset(m, key) {
		return phpFloat(m[key])
	}
	return def
}

// sanitizeKey is WordPress sanitize_key(): lowercase, only a-z 0-9 _ -.
func sanitizeKey(v any) string {
	switch v.(type) {
	case string, float64, bool:
	default:
		return ""
	}
	return keyBadChars.ReplaceAllString(strings.ToLower(phpString(v)), "")
}

func stripTags(s string) string {
	if !strings.Contains(s, "<") {
		return s
	}
	s = scriptStyle.ReplaceAllString(s, "")
	return htmlTag.ReplaceAllString(s, "")
}

// sanitizeTextField is WordPress sanitize_text_field() for plain text: valid UTF-8 only, tags
// removed, line breaks, tabs and runs of spaces folded into one space, trimmed. (WordPress also
// drops "%xx" sequences; that quirk mangles real text such as "100%ff" and is left out.)
func sanitizeTextField(s string) string {
	if !utf8.ValidString(s) {
		return ""
	}
	return strings.TrimSpace(runOfSpace.ReplaceAllString(stripTags(s), " "))
}

// sanitizeTextareaField is sanitize_textarea_field(): as above, but line breaks are kept.
func sanitizeTextareaField(s string) string {
	if !utf8.ValidString(s) {
		return ""
	}
	s = strings.ReplaceAll(stripTags(s), "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = runOfInlineW.ReplaceAllString(l, " ")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func runeSubstr(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// escURLRaw is a cut-down esc_url_raw() for http(s) addresses: spaces become %20, characters a
// URL cannot hold are removed, anything that is not http(s) with a host becomes "".
func escURLRaw(s string) string {
	clean, ok := cleanHTTPURL(s)
	if !ok {
		return ""
	}
	return clean
}

// cleanHTTPURL checks HTTP/HTTPS syntax only. Bookmarks may point at localhost, private networks
// and custom ports, so there is deliberately no check of where the address leads.
func cleanHTTPURL(s string) (string, bool) {
	s = strings.ReplaceAll(strings.TrimLeft(s, " \t\r\n"), " ", "%20")
	s = urlBadChars.ReplaceAllString(s, "")
	if s == "" {
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	return s, true
}
