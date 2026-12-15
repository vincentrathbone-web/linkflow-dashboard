package app

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Daily quote or Bible verse, fetched server-side and cached for the day (in memory; a restart
// fetches again). Server-side fetching keeps third-party APIs and keys away from the apps.

type inspiration struct {
	Type      string  `json:"type"`
	Text      string  `json:"text"`
	Author    *string `json:"author"`
	Reference *string `json:"reference"`
	Source    string  `json:"source"`
	SourceURL string  `json:"sourceUrl"`
}

// dailyVerseReferences: only the references are curated; the text is fetched live so no
// copyrighted translation text is redistributed from here. (Same list as the plugin.)
var dailyVerseReferences = []string{
	"Joshua 1:9", "Psalm 23:1", "Psalm 27:1", "Psalm 34:18", "Psalm 37:4",
	"Psalm 46:1", "Psalm 55:22", "Psalm 56:3", "Psalm 62:1", "Psalm 90:17",
	"Psalm 118:24", "Psalm 119:105", "Psalm 121:1-2", "Psalm 138:8", "Psalm 143:8",
	"Proverbs 3:5-6", "Proverbs 16:3", "Proverbs 16:9", "Proverbs 18:10", "Proverbs 31:25",
	"Isaiah 40:31", "Isaiah 41:10", "Isaiah 43:2", "Isaiah 26:3", "Isaiah 54:10",
	"Jeremiah 29:11", "Lamentations 3:22-23", "Zephaniah 3:17",
	"Matthew 6:33", "Matthew 6:34", "Matthew 11:28", "Matthew 19:26",
	"Mark 11:24", "Luke 1:37", "John 3:16", "John 14:27", "John 16:33",
	"Romans 8:28", "Romans 8:31", "Romans 12:2", "Romans 15:13",
	"1 Corinthians 13:4-7", "2 Corinthians 4:16-18", "2 Corinthians 5:17", "2 Corinthians 12:9",
	"Galatians 6:9", "Ephesians 2:10", "Ephesians 3:20", "Philippians 4:6-7", "Philippians 4:13",
	"Philippians 4:19", "Colossians 3:23", "1 Thessalonians 5:16-18",
	"2 Timothy 1:7", "Hebrews 11:1", "Hebrews 12:1", "James 1:2-3", "James 1:17",
	"1 Peter 5:7", "1 John 4:18", "Joshua 1:9",
}

func (a *App) dailyInspiration(w http.ResponseWriter, r *http.Request, info *authInfo) {
	kind := "quote"
	if r.URL.Query().Get("type") == "verse" {
		kind = "verse"
	}
	today := a.now().In(a.cfg.Timezone)
	key := kind + "_" + today.Format("2006-01-02")

	a.inspireMu.Lock()
	cached := a.inspireCache[key]
	a.inspireMu.Unlock()
	if cached != nil {
		writeJSON(w, http.StatusOK, cached)
		return
	}

	var result *inspiration
	if kind == "verse" {
		if a.cfg.YouVersionAppKey != "" {
			result = a.verseFromYouVersion(r.Context(), today)
		}
		if result == nil {
			result = a.verseFromBibleAPI(r.Context(), today)
		}
	} else {
		result = a.quoteFromZenQuotes(r.Context())
	}
	if result == nil {
		writeJSON(w, http.StatusOK, map[string]any{"text": "", "source": nil})
		return
	}
	a.inspireMu.Lock()
	for k := range a.inspireCache { // keep only today's entries
		if !strings.HasSuffix(k, today.Format("2006-01-02")) {
			delete(a.inspireCache, k)
		}
	}
	a.inspireCache[key] = result
	a.inspireMu.Unlock()
	writeJSON(w, http.StatusOK, result)
}

func (a *App) getJSON(ctx context.Context, rawURL string, headers map[string]string, v any) bool {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "LinkFlow-Server/"+Version)
	for k, val := range headers {
		req.Header.Set(k, val)
	}
	res, err := a.http.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return false
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return err == nil && json.Unmarshal(body, v) == nil
}

func strPtr(s string) *string { return &s }

func (a *App) quoteFromZenQuotes(ctx context.Context) *inspiration {
	var body []struct {
		Q string `json:"q"`
		A string `json:"a"`
	}
	if !a.getJSON(ctx, a.zenQuotesURL, nil, &body) || len(body) == 0 || body[0].Q == "" {
		return nil
	}
	author := body[0].A
	if author == "" {
		author = "Unknown"
	}
	return &inspiration{Type: "quote", Text: sanitizeTextField(body[0].Q), Author: strPtr(sanitizeTextField(author)),
		Source: "ZenQuotes", SourceURL: "https://zenquotes.io/"}
}

// verseFromYouVersion: the official YouVersion Verse of the Day (needs YOUVERSION_APP_KEY).
// Bible 3034 is the Berean Standard Bible, whose text is dedicated to the public domain.
func (a *App) verseFromYouVersion(ctx context.Context, today time.Time) *inspiration {
	headers := map[string]string{"X-YVP-App-Key": a.cfg.YouVersionAppKey}
	var votd struct {
		PassageID string `json:"passage_id"`
	}
	if !a.getJSON(ctx, a.youVersionURL+"verse_of_the_days/"+strconv.Itoa(today.YearDay()), headers, &votd) || votd.PassageID == "" {
		return nil
	}
	var passage struct {
		Content   string `json:"content"`
		Reference string `json:"reference"`
	}
	if !a.getJSON(ctx, a.youVersionURL+"bibles/3034/passages/"+url.PathEscape(votd.PassageID)+"?format=text", headers, &passage) || passage.Content == "" {
		return nil
	}
	ref := passage.Reference
	if ref == "" {
		ref = votd.PassageID
	}
	return &inspiration{Type: "verse", Text: sanitizeTextareaField(strings.TrimSpace(passage.Content)), Reference: strPtr(sanitizeTextField(ref)),
		Source: "YouVersion (Berean Standard Bible)", SourceURL: "https://www.bible.com/verse-of-the-day"}
}

// verseFromBibleAPI: a curated reference picked by day of the year, text from bible-api.com (no key).
func (a *App) verseFromBibleAPI(ctx context.Context, today time.Time) *inspiration {
	ref := dailyVerseReferences[(today.YearDay()-1)%len(dailyVerseReferences)]
	var body struct {
		Text            string `json:"text"`
		Reference       string `json:"reference"`
		TranslationName string `json:"translation_name"`
	}
	if !a.getJSON(ctx, a.bibleAPIURL+url.PathEscape(ref), nil, &body) || body.Text == "" {
		return nil
	}
	if body.Reference != "" {
		ref = body.Reference
	}
	source := body.TranslationName
	if source == "" {
		source = "World English Bible"
	}
	return &inspiration{Type: "verse", Text: sanitizeTextareaField(strings.TrimSpace(body.Text)), Reference: strPtr(sanitizeTextField(ref)),
		Source: sanitizeTextField(source), SourceURL: "https://bible-api.com/"}
}
