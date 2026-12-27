package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kenny-Snub-Nose-Monk/super-crawler/api/internal/data"
)

func testServer(t *testing.T) http.Handler {
	t.Helper()
	var evs []string
	for i := range 30 {
		evs = append(evs, fmt.Sprintf(`{"uid":"t:%02d","title":"Jazz %d","type":"music","status":"upcoming","tags":[],"is_free":null,`+
			`"starts_at":"2026-12-%02dT19:00:00+08:00","content_hash":"h","feedback":null,"is_new":true}`, i, i, i%8+24))
	}
	evs = append(evs, `{"uid":"t:past","title":"Past","type":"talk","status":"upcoming","starts_at":"2026-12-01T19:00:00+08:00"}`)
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("events.json", `{"generated_at":"g","latest_crawl":"2026-12-18T00:00:00+08:00","types":["music","talk"],"aliases":{"dup:1":"t:01"},"events":[`+strings.Join(evs, ",")+`]}`)
	write("content.json", `{"guides":[{"slug":"tax","title":"Tax","sections":[{"id":"s","heading":"Refund","blocks":[{"p":"Get a refund"}]}]}],"tax":{"facts":{}}}`)
	store, err := data.Open(t.Context(), data.Dir(dir), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.FixedZone("", 8*3600))
	return (&Server{Store: store, Now: func() time.Time { return now }}).Handler()
}

func call(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	out := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: %d %q", method, path, w.Code, w.Body.String())
	}
	return w.Code, out
}

func TestSearchPaging(t *testing.T) {
	h := testServer(t)
	seen, cursor := map[string]bool{}, ""
	for page := 1; ; page++ {
		code, res := call(t, h, "POST", "/api/search", `{"q":"jazz","limit":25,"cursor":"`+cursor+`"}`)
		if code != http.StatusOK {
			t.Fatalf("page %d: %d %v", page, code, res)
		}
		events := res["events"].(map[string]any)
		if events["total"] != 30.0 {
			t.Fatalf("total %v", events["total"])
		}
		if (res["summary"] != nil) != (page == 1) {
			t.Errorf("page %d: summary only belongs on the first page", page)
		}
		for _, it := range events["items"].([]any) {
			ev := it.(map[string]any)
			seen[ev["uid"].(string)] = true
			if _, leaked := ev["content_hash"]; leaked {
				t.Fatal("internal field in the response")
			}
		}
		if cursor = events["next_cursor"].(string); cursor == "" {
			break
		}
	}
	if len(seen) != 30 {
		t.Errorf("paged through %d events, want 30", len(seen))
	}
}

func TestSearchRejectsBadInput(t *testing.T) {
	h := testServer(t)
	for name, body := range map[string]string{
		"empty body":     ``,
		"not json":       `nope`,
		"unknown filter": `{"filters":{"fre_only":true}}`,
		"unknown type":   `{"filters":{"types":["concert"]}}`,
		"bad date":       `{"filters":{"start_after":"2026-13-45"}}`,
		"limit":          `{"limit":26}`,
		"negative limit": `{"limit":-1}`,
		"cursor":         `{"cursor":"zzz"}`,
		"sort":           `{"sort":"random"}`,
		"long query":     `{"q":"` + strings.Repeat("爵", 201) + `"}`,
		"two objects":    `{} {}`,
	} {
		code, res := call(t, h, "POST", "/api/search", body)
		if code != http.StatusBadRequest || res["error"] == nil {
			t.Errorf("%s: %d %v", name, code, res)
		}
	}
	if code, _ := call(t, h, "POST", "/api/search", `{"q":"`+strings.Repeat("a", maxBody)+`"}`); code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized body: %d", code)
	}
	if code, res := call(t, h, "POST", "/api/search", `{"q":"`+strings.Repeat("爵", 200)+`"}`); code != http.StatusOK {
		t.Errorf("200 characters should be accepted: %d %v", code, res)
	}
}

func TestEventAndHealth(t *testing.T) {
	h := testServer(t)
	code, res := call(t, h, "GET", "/api/events/dup:1", "")
	if code != http.StatusOK || res["event"].(map[string]any)["uid"] != "t:01" {
		t.Errorf("alias: %d %v", code, res)
	}
	// 匯出時還沒開始，現在已經過了
	if _, res := call(t, h, "GET", "/api/events/t:past", ""); res["event"].(map[string]any)["status"] != "expired" {
		t.Errorf("status should be recomputed: %v", res)
	}
	if code, _ := call(t, h, "GET", "/api/events/none", ""); code != http.StatusNotFound {
		t.Errorf("missing event: %d", code)
	}
	if code, res := call(t, h, "GET", "/api/health", ""); code != http.StatusOK || res["events"] != 31.0 {
		t.Errorf("health: %d %v", code, res)
	}
	if code, _ := call(t, h, "GET", "/api/search", ""); code != http.StatusNotFound {
		t.Errorf("GET search: %d", code)
	}
}
