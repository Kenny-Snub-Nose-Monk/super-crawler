// Package data 載入搜尋用的資料，並在有新版本時換上。
//
// 一個版本就是網站匯出的兩個檔案：events.json 與 content.json。
//   - 本機：直接讀 site/data
//   - 雲端：gs://<bucket>/bundles/active.json 指到 bundles/<version>/，
//     回滾就是把 active.json 改指回上一版
package data

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Kenny-Snub-Nose-Monk/super-crawler/api/internal/search"
)

// Bundle 是載入後的一個版本，之後不再改動，可以多個請求共用。
type Bundle struct {
	Version     string
	GeneratedAt string
	LatestCrawl string
	Types       []string
	Events      []*search.Event
	Guides      []search.GuideEntry

	byUID   map[string]*search.Event
	aliases map[string]string
}

// Find 用 uid 找活動。重複刊登被收起來的 uid 也找得到留下的那一筆。
func (b *Bundle) Find(uid string) *search.Event {
	if e := b.byUID[uid]; e != nil {
		return e
	}
	return b.byUID[b.aliases[uid]]
}

// Parse 解析一個版本。空的資料當成錯誤：寧可繼續用上一版，也不要換上空的網站。
func Parse(version string, eventsJSON, contentJSON []byte) (*Bundle, error) {
	var ev struct {
		GeneratedAt string            `json:"generated_at"`
		LatestCrawl string            `json:"latest_crawl"`
		Types       []string          `json:"types"`
		Events      []*search.Event   `json:"events"`
		Aliases     map[string]string `json:"aliases"`
	}
	if err := json.Unmarshal(eventsJSON, &ev); err != nil {
		return nil, fmt.Errorf("events.json: %w", err)
	}
	guides, err := search.ParseGuides(contentJSON)
	if err != nil {
		return nil, fmt.Errorf("content.json: %w", err)
	}
	if len(ev.Events) == 0 || len(guides) == 0 {
		return nil, fmt.Errorf("empty bundle: %d events, %d guide sections", len(ev.Events), len(guides))
	}
	b := &Bundle{Version: version, GeneratedAt: ev.GeneratedAt, LatestCrawl: ev.LatestCrawl, Types: ev.Types,
		Events: ev.Events, Guides: guides, byUID: make(map[string]*search.Event, len(ev.Events)), aliases: ev.Aliases}
	for _, e := range ev.Events {
		b.byUID[e.UID] = e
	}
	return b, nil
}

// Source 是資料的來源。
type Source interface {
	// ActiveVersion 回傳現在該用哪一版。
	ActiveVersion(ctx context.Context) (string, error)
	// Read 讀某一版的一個檔案。
	Read(ctx context.Context, version, name string) ([]byte, error)
}

// Dir 讀本機資料夾，版本取自檔案的修改時間。
type Dir string

func (d Dir) ActiveVersion(context.Context) (string, error) {
	st, err := os.Stat(filepath.Join(string(d), "events.json"))
	if err != nil {
		return "", err
	}
	return "local-" + st.ModTime().UTC().Format("20060102T150405Z"), nil
}

func (d Dir) Read(_ context.Context, _, name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(string(d), name))
}

var versionRx = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// Load 讀進某一版。
func Load(ctx context.Context, src Source, version string) (*Bundle, error) {
	if !versionRx.MatchString(version) {
		return nil, fmt.Errorf("invalid bundle version %q", version)
	}
	ev, err := src.Read(ctx, version, "events.json")
	if err != nil {
		return nil, err
	}
	content, err := src.Read(ctx, version, "content.json")
	if err != nil {
		return nil, err
	}
	return Parse(version, ev, content)
}

// Store 保存目前的版本，隔一段時間檢查有沒有新版。
//
// 檢查是在收到請求時順便做的，不是背景排程：Cloud Run 沒有請求時不給 CPU，
// 背景的 goroutine 不會準時跑。
type Store struct {
	src     Source
	every   time.Duration
	cur     atomic.Pointer[Bundle]
	mu      sync.Mutex
	checked atomic.Int64 // 上次檢查的時間（UnixNano）
}

// Open 載入目前版本；載不到就回傳錯誤，讓服務啟動失敗、流量留在舊的修訂版。
func Open(ctx context.Context, src Source, every time.Duration) (*Store, error) {
	s := &Store{src: src, every: every}
	if err := s.refresh(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

// Current 回傳目前版本，需要時先檢查更新。更新失敗就繼續用手上這一版。
func (s *Store) Current(ctx context.Context) *Bundle {
	if time.Now().UnixNano()-s.checked.Load() > int64(s.every) && s.mu.TryLock() {
		// 只有一個請求去檢查，其他的照用舊版，不排隊等
		defer s.mu.Unlock()
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := s.refresh(ctx); err != nil {
			slog.Error("bundle refresh failed, keeping current version", "version", s.cur.Load().Version, "error", err.Error())
		}
	}
	return s.cur.Load()
}

func (s *Store) refresh(ctx context.Context) error {
	defer func() { s.checked.Store(time.Now().UnixNano()) }()
	version, err := s.src.ActiveVersion(ctx)
	if err != nil {
		return fmt.Errorf("active version: %w", err)
	}
	if version == "" {
		return errors.New("active version is empty")
	}
	if cur := s.cur.Load(); cur != nil && cur.Version == version {
		return nil
	}
	b, err := Load(ctx, s.src, version)
	if err != nil {
		return fmt.Errorf("load %s: %w", version, err)
	}
	s.cur.Store(b)
	slog.Info("bundle loaded", "version", b.Version, "events", len(b.Events), "guide_sections", len(b.Guides))
	return nil
}
