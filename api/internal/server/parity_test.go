package server

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"testing"
	"time"

	"github.com/Kenny-Snub-Nose-Monk/super-crawler/api/internal/data"
	"github.com/Kenny-Snub-Nose-Monk/super-crawler/api/internal/search"
)

// 同一批查詢讓網站的 JS 與 Go 各跑一次，用真實資料逐筆比對（含順序）。
// 需要 node 與 site/data（scripts/export_site_data.py）。PARITY=1 時缺了就算失敗，不能略過。
func TestParityWithSite(t *testing.T) {
	skip := t.Skipf
	if os.Getenv("PARITY") != "" {
		skip = t.Fatalf
	}
	store, err := data.Open(t.Context(), data.Dir("../../../site/data"), time.Hour)
	if err != nil {
		skip("no exported site data: %v", err)
	}
	cmd := exec.Command("node", "../../parity/dump.mjs")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	golden, err := cmd.Output()
	if err != nil {
		skip("dump.mjs: %v\n%s", err, stderr.String())
	}
	var want struct {
		Nows []struct {
			Now      time.Time `json:"now"`
			Searches []struct {
				Q      string        `json:"q"`
				Parsed search.Parsed `json:"parsed"`
				Events []string      `json:"events"`
				Glance *struct {
					search.Glance
					Soonest string `json:"soonest"`
				} `json:"glance"`
				Guides []search.GuideHit `json:"guides"`
			} `json:"searches"`
			Lists []struct {
				Filters filters  `json:"filters"`
				Sort    string   `json:"sort"`
				Events  []string `json:"events"`
			} `json:"lists"`
		} `json:"nows"`
	}
	dec := json.NewDecoder(bytes.NewReader(golden))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&want); err != nil {
		t.Fatal(err)
	}

	b := store.Current(t.Context())
	compared, bad := 0, 0
	diff := func(now time.Time, what, field string, got, want any) {
		compared++
		if reflect.DeepEqual(got, want) {
			return
		}
		if bad++; bad <= 20 {
			g, _ := json.Marshal(got)
			w, _ := json.Marshal(want)
			t.Errorf("%s %q %s\n  go: %.400s\n  js: %.400s", now.Format(time.RFC3339), what, field, g, w)
		}
	}
	for _, n := range want.Nows {
		rows := search.RowsAt(b.Events, b.LatestCrawl, n.Now)
		for _, s := range n.Searches {
			p := search.Parse(s.Q, n.Now)
			diff(n.Now, s.Q, "parsed", p, s.Parsed)
			found := search.Events(rows, p, n.Now)
			diff(n.Now, s.Q, "events", uids(found), s.Events)
			g := search.Summarize(found)
			if (g == nil) != (s.Glance == nil) {
				t.Errorf("%q glance: go %v, js %v", s.Q, g, s.Glance)
			} else if g != nil {
				soonest := ""
				if g.Soonest != nil {
					soonest = g.Soonest.UID
				}
				diff(n.Now, s.Q, "soonest", soonest, s.Glance.Soonest)
				g.Soonest = nil
				diff(n.Now, s.Q, "glance", *g, s.Glance.Glance)
			}
			limit := 2
			if p.Tax {
				limit = 6
			}
			hits := search.Guides(b.Guides, p, limit)
			for i := range hits {
				hits[i].Score = 0
			}
			diff(n.Now, s.Q, "guides", hits, s.Guides)
		}
		for _, l := range n.Lists {
			// 走完整的 API 路徑，連分頁一起驗
			name, _ := json.Marshal(l.Filters)
			got, cursor := []string{}, ""
			for {
				res, err := run(b, searchRequest{Filters: l.Filters, Sort: l.Sort, Limit: maxLimit, Cursor: cursor}, n.Now)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				for _, item := range res.Events.Items {
					var uid string
					if err := json.Unmarshal(item["uid"].(json.RawMessage), &uid); err != nil {
						t.Fatal(err)
					}
					got = append(got, uid)
				}
				if cursor = res.Events.NextCursor; cursor == "" {
					break
				}
			}
			diff(n.Now, string(name)+" "+l.Sort, "list", got, l.Events)
		}
	}
	t.Logf("%d comparisons, %d different", compared, bad)
	if compared < 1000 {
		t.Errorf("only %d comparisons ran", compared)
	}
}

func uids(rows []search.Row) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.UID)
	}
	return out
}
