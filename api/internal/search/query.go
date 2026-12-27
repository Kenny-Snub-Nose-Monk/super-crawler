// Package search 是搜尋邏輯：把一句話解析成條件、篩選活動、找指南。
//
// 搬遷期間，這裡的行為必須與網站的 site/query.js、site/lib/search.js 完全一致：
//   - tests/fixtures/query_cases.json 是 Python、JS、Go 三邊共用的契約
//   - parity_test.go 拿同一批查詢讓 JS 與 Go 各跑一次，逐筆比對
//
// 要改行為（QA 卡片）等網站改呼叫 API、JS 那份刪掉之後再改。
package search

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// Event 是匯出檔裡的一場活動。Raw 保留原始欄位，回應時原樣帶出去。
type Event struct {
	UID            string   `json:"uid"`
	Title          string   `json:"title"`
	TitleEN        string   `json:"title_en"`
	Description    string   `json:"description"`
	Type           string   `json:"type"`
	Organizer      string   `json:"organizer"`
	Tags           []string `json:"tags"`
	StartsAt       string   `json:"starts_at"`
	EndsAt         string   `json:"ends_at"`
	SignupDeadline string   `json:"signup_deadline"`
	Venue          string   `json:"venue"`
	Address        string   `json:"address"`
	District       string   `json:"district"`
	City           string   `json:"city"`
	IsFree         *bool    `json:"is_free"` // 三態：nil 是「不知道」
	PriceText      string   `json:"price_text"`
	Status         string   `json:"status"`
	FirstSeen      string   `json:"first_seen"`
	Feedback       string   `json:"feedback"`
	IsNew          bool     `json:"is_new"`

	Raw map[string]json.RawMessage `json:"-"`

	start, end, deadline *time.Time
	blob                 string // 不含地址：共用查詢與主題子分類用
	blobAddr             string // 含地址：搜尋框用
	titleLower, badBlob  string
}

func (e *Event) UnmarshalJSON(b []byte) error {
	type plainEvent Event
	if err := json.Unmarshal(b, (*plainEvent)(e)); err != nil {
		return err
	}
	if err := json.Unmarshal(b, &e.Raw); err != nil {
		return err
	}
	e.start, e.end, e.deadline = parseTime(e.StartsAt), parseTime(e.EndsAt), parseTime(e.SignupDeadline)
	tags := strings.Join(e.Tags, " ")
	e.blob = joinLower(e.Title, e.TitleEN, e.Description, e.Venue, e.Organizer, tags)
	e.blobAddr = joinLower(e.Title, e.TitleEN, e.Description, e.Venue, e.Address, e.Organizer, tags)
	e.titleLower = strings.ToLower(e.Title + " " + e.TitleEN)
	e.badBlob = strings.ToLower(e.Title + " " + e.Description)
	return nil
}

func (e *Event) hasTag(tag string) bool { return slices.Contains(e.Tags, tag) }

// Row 是「某個時間點看到的」活動。Event 載入後不再改動、可以多個請求共用；
// 會隨時間變的只有狀態與是不是新的，放在這裡。
type Row struct {
	*Event
	Status string
	IsNew  bool
}

// StaleAfter：超過這麼久沒有新的抓取（排程壞了），那批活動就不再算新的。
const StaleAfter = 14 * 24 * time.Hour

// RowsAt 依現在時間重算 upcoming / ongoing / expired。手動標成 cancelled 的不動。
func RowsAt(events []*Event, latestCrawl string, now time.Time) []Row {
	crawl := parseTime(latestCrawl)
	stale := crawl == nil || now.Sub(*crawl) > StaleAfter
	rows := make([]Row, len(events))
	for i, e := range events {
		rows[i] = Row{Event: e, Status: statusAt(e, now), IsNew: e.IsNew && !stale}
	}
	return rows
}

func statusAt(e *Event, now time.Time) string {
	if e.Status == "cancelled" {
		return e.Status
	}
	end := e.end
	if end == nil {
		end = e.start
	}
	switch {
	case end != nil && end.Before(now):
		return "expired"
	case e.start != nil && !e.start.After(now):
		return "ongoing"
	default:
		return "upcoming"
	}
}

// Params 是共用查詢的條件，欄位名與 query_cases.json 相同。
type Params struct {
	Types           []string `json:"types"`
	Tags            []string `json:"tags"`
	City            string   `json:"city"`
	Keyword         string   `json:"keyword"`
	FreeOnly        bool     `json:"free_only"`
	ExcludeKeywords []string `json:"exclude_keywords"`
	ExcludeOnline   bool     `json:"exclude_online"`
	RequireVenue    bool     `json:"require_venue"`
	StartAfter      string   `json:"start_after"`
	StartBefore     string   `json:"start_before"`
	SignupOpen      bool     `json:"signup_open"`
	ExcludeFeedback []string `json:"exclude_feedback"` // nil 用預設；空陣列是「不排除」
	Statuses        []string `json:"statuses"`         // nil 用預設
}

// Query 篩選並排序：upcoming 在前、ongoing 在後，同一種狀態內依開始時間。
func Query(rows []Row, p Params, now time.Time) []Row {
	statuses := p.Statuses
	if statuses == nil {
		statuses = []string{"upcoming", "ongoing"}
	}
	skip := p.ExcludeFeedback
	if skip == nil {
		skip = []string{"not_my_thing"}
	}
	bad := make([]string, len(p.ExcludeKeywords))
	for i, w := range p.ExcludeKeywords {
		bad[i] = strings.ToLower(w)
	}
	needle := strings.ToLower(trim(p.Keyword))
	after, before := parseTime(p.StartAfter), parseTime(p.StartBefore)

	keep := func(r Row) bool {
		switch {
		case !slices.Contains(statuses, r.Status),
			r.Feedback != "" && slices.Contains(skip, r.Feedback),
			p.ExcludeOnline && r.hasTag("online"),
			p.RequireVenue && r.Address == "" && r.Venue == "",
			slices.ContainsFunc(bad, func(w string) bool { return strings.Contains(r.badBlob, w) }),
			len(p.Types) > 0 && !slices.Contains(p.Types, r.Type),
			slices.ContainsFunc(p.Tags, func(t string) bool { return !r.hasTag(t) }),
			p.City != "" && r.City != p.City,
			// is_free 是三態，nil（不知道）不算免費
			p.FreeOnly && (r.IsFree == nil || !*r.IsFree),
			needle != "" && !strings.Contains(r.blob, needle),
			after != nil && (r.start == nil || r.start.Before(*after)),
			before != nil && (r.start == nil || r.start.After(*before)):
			return false
		}
		if p.SignupOpen {
			// 沒有截止日代表「來源沒給」，不是「沒有截止日」，退回用開始時間判斷
			deadline := r.deadline
			if deadline == nil {
				deadline = r.start
			}
			if deadline != nil && deadline.Before(now) {
				return false
			}
		}
		return true
	}

	out := []Row{}
	for _, r := range rows {
		if keep(r) {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b Row) int {
		if d := statusRank(a.Status) - statusRank(b.Status); d != 0 {
			return d
		}
		return strings.Compare(sortKey(a), sortKey(b))
	})
	return out
}

func statusRank(s string) int {
	switch s {
	case "upcoming":
		return 0
	case "ongoing":
		return 1
	}
	return 9
}

func sortKey(r Row) string {
	if r.StartsAt == "" {
		return "9999"
	}
	return r.StartsAt
}

// OnlyNew 留下最近一次抓取才新增的。
func OnlyNew(rows []Row) []Row {
	out := []Row{}
	for _, r := range rows {
		if r.IsNew {
			out = append(out, r)
		}
	}
	return out
}

// SortNewest 依第一次看到的時間，新的在前。
func SortNewest(rows []Row) {
	slices.SortStableFunc(rows, func(a, b Row) int { return strings.Compare(b.FirstSeen, a.FirstSeen) })
}

func parseTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil
	}
	return &t
}

func joinLower(parts ...string) string {
	kept := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.ToLower(strings.Join(kept, " "))
}
