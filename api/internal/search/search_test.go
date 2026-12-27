package search

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func at(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func uids(rows []Row) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.UID)
	}
	return out
}

// 共用契約：Python（tests/test_query_cases.py）與 JS（tests/test_query_js.mjs）跑同一份。
func TestSharedQueryCases(t *testing.T) {
	var spec struct {
		Now    string   `json:"now"`
		Events []*Event `json:"events"`
		Cases  []struct {
			Name   string   `json:"name"`
			Params Params   `json:"params"`
			Expect []string `json:"expect"`
		} `json:"cases"`
	}
	readJSON(t, "../../../tests/fixtures/query_cases.json", &spec)
	if len(spec.Cases) == 0 {
		t.Fatal("no cases")
	}
	rows := make([]Row, len(spec.Events))
	for i, e := range spec.Events {
		rows[i] = Row{Event: e, Status: e.Status}
	}
	for _, c := range spec.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if got := uids(Query(rows, c.Params, at(spec.Now))); !slices.Equal(got, c.Expect) {
				t.Errorf("got %v, want %v", got, c.Expect)
			}
		})
	}
}

func TestStatusAt(t *testing.T) {
	now := at("2026-10-15T12:00:00+08:00")
	for _, c := range []struct{ name, status, start, end, want string }{
		{"開始於過去、沒有結束時間", "upcoming", "2026-10-01T19:00:00+08:00", "", "expired"},
		{"開始了還沒結束", "upcoming", "2026-10-01T00:00:00+08:00", "2026-11-30T23:59:59+08:00", "ongoing"},
		{"還沒開始", "ongoing", "2026-10-20T19:00:00+08:00", "", "upcoming"},
		{"沒有時間", "upcoming", "", "", "upcoming"},
		{"手動取消的不動", "cancelled", "2026-10-01T19:00:00+08:00", "", "cancelled"},
	} {
		e := &Event{Status: c.status, start: parseTime(c.start), end: parseTime(c.end)}
		if got := statusAt(e, now); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

// 抓取停擺超過兩週，舊的那批就不再標成新的。
func TestStaleCrawlIsNotNew(t *testing.T) {
	events := []*Event{{UID: "a", IsNew: true}}
	if !RowsAt(events, "2026-10-10T00:00:00+08:00", at("2026-10-15T00:00:00+08:00"))[0].IsNew {
		t.Error("5 天前抓的應該是新的")
	}
	if RowsAt(events, "2026-10-01T00:00:00+08:00", at("2026-10-16T00:00:00+08:00"))[0].IsNew {
		t.Error("15 天前抓的不該是新的")
	}
}

func TestWithout(t *testing.T) {
	now := at("2026-10-15T12:00:00+08:00")
	p := Parse("Free English　this weekend", now) // 全形空白
	if len(p.Chips) != 3 || len(p.Tokens) != 0 {
		t.Fatalf("chips %v tokens %v", p.Chips, p.Tokens)
	}
	for _, c := range p.Chips {
		if c.Key == "free" && c.Without != "English this weekend" {
			t.Errorf("got %q", c.Without)
		}
	}
}
