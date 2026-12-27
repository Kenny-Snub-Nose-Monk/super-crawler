package data

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const content = `{"guides":[{"slug":"g","title":"G","keywords":[183],"sections":[{"id":"s","heading":"H","blocks":[{"p":"{{fact:x}}"}]}]}],"tax":{"facts":{"x":{"display":"NT$1"}}}}`

func eventsJSON(uid string) string {
	return `{"generated_at":"2026-12-23T00:00:00+08:00","latest_crawl":"2026-12-18T00:00:00+08:00","types":["music"],` +
		`"aliases":{"old":"` + uid + `"},"events":[{"uid":"` + uid + `","title":"T","type":"music","status":"upcoming","starts_at":null}]}`
}

// fakeGCS 模擬 metadata server 與 Cloud Storage 的 JSON API。
type fakeGCS struct {
	objects atomic.Pointer[map[string]string]
	tokens  atomic.Int32
}

func (f *fakeGCS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/token" {
		if r.Header.Get("Metadata-Flavor") != "Google" {
			http.Error(w, "missing header", http.StatusForbidden)
			return
		}
		f.tokens.Add(1)
		w.Write([]byte(`{"access_token":"tok","expires_in":3600}`))
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	// 物件名稱裡的 / 必須編碼成 %2F，否則真的 GCS 會回 404
	name, ok := strings.CutPrefix(r.URL.EscapedPath(), "/storage/v1/b/bkt/o/")
	body, found := (*f.objects.Load())[strings.ReplaceAll(name, "%2F", "/")]
	if !ok || !found || strings.Contains(name, "/") || r.URL.Query().Get("alt") != "media" {
		http.NotFound(w, r)
		return
	}
	w.Write([]byte(body))
}

func TestGCSVersionSwitch(t *testing.T) {
	fake := &fakeGCS{}
	publish := func(active string, versions ...string) {
		m := map[string]string{"bundles/active.json": `{"version":"` + active + `"}`}
		for _, v := range versions {
			m["bundles/"+v+"/events.json"], m["bundles/"+v+"/content.json"] = eventsJSON("ev-"+v), content
		}
		fake.objects.Store(&m)
	}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	g := NewGCS("bkt")
	g.BaseURL, g.TokenURL = srv.URL, srv.URL+"/token"

	ctx := context.Background()
	publish("v1", "v1")
	s, err := Open(ctx, g, 0) // 每個請求都檢查
	if err != nil {
		t.Fatal(err)
	}
	expect := func(step, version string) {
		t.Helper()
		if got := s.Current(ctx).Version; got != version {
			t.Errorf("%s: version %s, want %s", step, got, version)
		}
	}
	expect("第一版", "v1")
	if b := s.Current(ctx); b.Find("ev-v1") == nil || b.Find("old") == nil || b.Find("nope") != nil {
		t.Error("Find：uid 與別名都要找得到，不存在的回 nil")
	}
	publish("v2", "v1", "v2")
	expect("換到新版", "v2")
	publish("v3", "v1", "v2")
	expect("指到不存在的版本就留在原版", "v2")
	publish("../secret", "v1", "v2")
	expect("版本名稱不合法就留在原版", "v2")
	publish("v1", "v1", "v2")
	expect("回滾", "v1")
	if n := fake.tokens.Load(); n != 1 {
		t.Errorf("fetched the token %d times, want 1", n)
	}
}

func TestOpenFailsWithoutData(t *testing.T) {
	if _, err := Open(context.Background(), Dir(t.TempDir()), 0); err == nil {
		t.Error("沒有資料時要啟動失敗")
	}
	if _, err := Parse("v", []byte(`{"events":[]}`), []byte(content)); err == nil {
		t.Error("空的活動表要當成錯誤")
	}
}
