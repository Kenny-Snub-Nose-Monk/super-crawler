// Package server 是搜尋 API 的 HTTP 介面。全部唯讀。
//
//	POST /api/search          搜尋頁與 Events 頁共用；q 可以是空的
//	GET  /api/events/{uid}    單一活動
//	GET  /api/health          目前用的是哪一版資料
package server

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Kenny-Snub-Nose-Monk/super-crawler/api/internal/data"
	"github.com/Kenny-Snub-Nose-Monk/super-crawler/api/internal/search"
)

const (
	maxBody      = 16 << 10
	maxQuery     = 200 // 字元
	defaultLimit = 20
	maxLimit     = 25
)

// 內部欄位，不對外回傳
var hiddenFields = []string{"content_hash", "schema_version", "feedback", "last_seen"}

type Server struct {
	Store *data.Store
	Now   func() time.Time
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/search", s.search)
	mux.HandleFunc("GET /api/events/{uid...}", s.event)
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, http.StatusNotFound, "not_found", "No such endpoint.")
	})
	return logged(mux)
}

type searchRequest struct {
	Q       string  `json:"q"`
	Filters filters `json:"filters"`
	Sort    string  `json:"sort"` // soonest（預設）或 newest
	Limit   int     `json:"limit"`
	Cursor  string  `json:"cursor"`
}

// filters 是 Events 頁左欄的條件，欄位名與網址參數相同。
type filters struct {
	Keyword       string   `json:"keyword"`
	Types         []string `json:"types"`
	City          string   `json:"city"`
	StartAfter    string   `json:"start_after"`  // YYYY-MM-DD（台北時間整天）或 ISO 8601
	StartBefore   string   `json:"start_before"` // 同上
	FreeOnly      bool     `json:"free_only"`
	SignupOpen    bool     `json:"signup_open"`
	ExcludeOnline bool     `json:"exclude_online"`
	English       bool     `json:"english"`
	New           bool     `json:"new"`
}

type searchResponse struct {
	DataVersion string            `json:"data_version"`
	GeneratedAt string            `json:"generated_at"`
	Query       *search.Parsed    `json:"query"` // 沒有 q 時是 null
	Events      eventPage         `json:"events"`
	Summary     *summary          `json:"summary"` // 只在第一頁
	Guides      []search.GuideHit `json:"guides"`  // 只在第一頁
}

type eventPage struct {
	Total      int         `json:"total"`
	Items      []eventJSON `json:"items"`
	NextCursor string      `json:"next_cursor"`
}

type summary struct {
	*search.Glance
	Soonest eventJSON `json:"soonest"`
}

type eventJSON map[string]any

// apiError 是使用者給錯條件，訊息可以直接回給呼叫端。
type apiError string

func (e apiError) Error() string { return string(e) }

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	req, err := decode(w, r)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "too_large", "Request body is too large.")
			return
		}
		fail(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	bundle := s.Store.Current(r.Context())
	res, err := run(bundle, req, s.Now())
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	reply(w, http.StatusOK, res)
}

func decode(w http.ResponseWriter, r *http.Request) (searchRequest, error) {
	var req searchRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields() // 條件打錯字要說出來，不能安靜地回傳沒篩選過的結果
	if err := dec.Decode(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return req, err
		}
		if errors.Is(err, io.EOF) {
			return req, apiError("Request body must be a JSON object.")
		}
		return req, apiError("Invalid JSON: " + strings.TrimPrefix(err.Error(), "json: "))
	}
	if dec.More() {
		return req, apiError("Request body must be a single JSON object.")
	}
	return req, nil
}

// run 是一次搜尋，不碰 HTTP，方便測試。
func run(b *data.Bundle, req searchRequest, now time.Time) (*searchResponse, error) {
	if utf8.RuneCountInString(req.Q) > maxQuery || utf8.RuneCountInString(req.Filters.Keyword) > maxQuery {
		return nil, apiError(fmt.Sprintf("Query is longer than %d characters.", maxQuery))
	}
	params, err := req.Filters.params(b.Types)
	if err != nil {
		return nil, err
	}
	if req.Limit < 0 || req.Limit > maxLimit {
		return nil, apiError(fmt.Sprintf("limit must be between 1 and %d.", maxLimit))
	}
	limit := req.Limit
	if limit == 0 {
		limit = defaultLimit
	}
	if req.Sort != "" && req.Sort != "soonest" && req.Sort != "newest" {
		return nil, apiError("sort must be soonest or newest.")
	}
	offset, err := decodeCursor(req.Cursor)
	if err != nil {
		return nil, err
	}

	// 先套左欄的條件，再套搜尋框的。兩邊的條件要同時成立
	rows := search.Query(search.RowsAt(b.Events, b.LatestCrawl, now), params, now)
	if req.Filters.New {
		rows = search.OnlyNew(rows)
	}
	res := &searchResponse{DataVersion: b.Version, GeneratedAt: b.GeneratedAt, Guides: []search.GuideHit{}}
	if strings.TrimSpace(req.Q) != "" {
		q := search.Parse(req.Q, now)
		res.Query = &q
		rows = search.Events(rows, q, now)
		if offset == 0 {
			// 稅務問題：指南是答案，多給幾筆；找活動時指南只當補充
			n := 2
			if q.Tax {
				n = 6
			}
			res.Guides = search.Guides(b.Guides, q, n)
		}
	}
	if req.Sort == "newest" {
		search.SortNewest(rows)
	}

	if g := search.Summarize(rows); g != nil && offset == 0 {
		res.Summary = &summary{Glance: g}
		if g.Soonest != nil {
			res.Summary.Soonest = present(*g.Soonest)
		}
	}
	res.Events = eventPage{Total: len(rows), Items: []eventJSON{}}
	from := min(offset, len(rows))
	to := min(from+limit, len(rows))
	for _, row := range rows[from:to] {
		res.Events.Items = append(res.Events.Items, present(row))
	}
	if to < len(rows) {
		res.Events.NextCursor = encodeCursor(to)
	}
	return res, nil
}

func (f filters) params(knownTypes []string) (search.Params, error) {
	p := search.Params{Types: f.Types, City: f.City, Keyword: f.Keyword, FreeOnly: f.FreeOnly,
		SignupOpen: f.SignupOpen, ExcludeOnline: f.ExcludeOnline}
	for _, t := range f.Types {
		if !slices.Contains(knownTypes, t) {
			return p, apiError(fmt.Sprintf("Unknown type %q. Use one of: %s.", t, strings.Join(knownTypes, ", ")))
		}
	}
	if f.English {
		p.Tags = []string{"lang:en"}
	}
	var err error
	if p.StartAfter, err = normalizeDate("start_after", f.StartAfter, "00:00:00"); err != nil {
		return p, err
	}
	p.StartBefore, err = normalizeDate("start_before", f.StartBefore, "23:59:59")
	return p, err
}

var dayRx = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// normalizeDate：只給日期就當成台北時間的整天。
func normalizeDate(field, value, clock string) (string, error) {
	if value == "" {
		return "", nil
	}
	full := value
	if dayRx.MatchString(value) {
		full = value + "T" + clock + "+08:00"
	}
	if _, err := time.Parse(time.RFC3339, full); err != nil {
		return "", apiError(field + " must be YYYY-MM-DD or an ISO 8601 time with a time zone.")
	}
	return full, nil
}

func encodeCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o" + strconv.Itoa(offset)))
}

func decodeCursor(c string) (int, error) {
	if c == "" {
		return 0, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err == nil && strings.HasPrefix(string(b), "o") {
		if n, err := strconv.Atoi(string(b[1:])); err == nil && n > 0 {
			return n, nil
		}
	}
	return 0, apiError("Invalid cursor.")
}

// present 把活動轉成回應：原始欄位照帶，狀態與 is_new 換成現在的，拿掉內部欄位。
func present(r search.Row) eventJSON {
	out := make(eventJSON, len(r.Raw))
	for k, v := range r.Raw {
		out[k] = v
	}
	maps.DeleteFunc(out, func(k string, _ any) bool { return slices.Contains(hiddenFields, k) })
	out["status"] = r.Status
	out["is_new"] = r.IsNew
	return out
}

func (s *Server) event(w http.ResponseWriter, r *http.Request) {
	b := s.Store.Current(r.Context())
	e := b.Find(r.PathValue("uid"))
	if e == nil {
		fail(w, http.StatusNotFound, "not_found", "No event with this id.")
		return
	}
	row := search.RowsAt([]*search.Event{e}, b.LatestCrawl, s.Now())[0]
	reply(w, http.StatusOK, map[string]any{"data_version": b.Version, "event": present(row)})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	b := s.Store.Current(r.Context())
	reply(w, http.StatusOK, map[string]any{"status": "ok", "data_version": b.Version,
		"generated_at": b.GeneratedAt, "latest_crawl": b.LatestCrawl, "events": len(b.Events)})
}

func reply(w http.ResponseWriter, status int, body any) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(body); err != nil {
		slog.Warn("write response", "error", err.Error())
	}
}

func fail(w http.ResponseWriter, status int, code, message string) {
	reply(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

// logged 記錄每個請求。刻意不記查詢內容：使用者可能把自己的稅務狀況打進搜尋框。
func logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("request", "method", r.Method, "route", r.Pattern, "status", sw.status,
			"ms", float64(time.Since(start).Microseconds())/1000)
	})
}
