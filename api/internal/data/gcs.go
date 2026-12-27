package data

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// GCS 從 Cloud Storage 讀版本包。只需要「讀一個物件」，所以直接呼叫 JSON API，
// 不為了這件事帶進整套 SDK。身分是 Cloud Run 的服務帳戶（ma-api，只能讀）。
type GCS struct {
	Bucket string
	Client *http.Client

	// 測試時換掉
	BaseURL  string
	TokenURL string

	mu      sync.Mutex
	token   string
	expires time.Time
}

const maxObject = 64 << 20

func NewGCS(bucket string) *GCS {
	return &GCS{
		Bucket:   bucket,
		Client:   &http.Client{Timeout: 10 * time.Second},
		BaseURL:  "https://storage.googleapis.com",
		TokenURL: "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token",
	}
}

func (g *GCS) ActiveVersion(ctx context.Context) (string, error) {
	b, err := g.object(ctx, "bundles/active.json")
	if err != nil {
		return "", err
	}
	var active struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(b, &active); err != nil {
		return "", fmt.Errorf("active.json: %w", err)
	}
	return active.Version, nil
}

func (g *GCS) Read(ctx context.Context, version, name string) ([]byte, error) {
	return g.object(ctx, "bundles/"+version+"/"+name)
}

func (g *GCS) object(ctx context.Context, name string) ([]byte, error) {
	token, err := g.accessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("access token: %w", err)
	}
	u := fmt.Sprintf("%s/storage/v1/b/%s/o/%s?alt=media", g.BaseURL, url.PathEscape(g.Bucket), url.PathEscape(name))
	b, err := g.get(ctx, u, "Authorization", "Bearer "+token)
	if err != nil {
		return nil, fmt.Errorf("gs://%s/%s: %w", g.Bucket, name, err)
	}
	return b, nil
}

func (g *GCS) accessToken(ctx context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.token != "" && time.Now().Before(g.expires) {
		return g.token, nil
	}
	b, err := g.get(ctx, g.TokenURL, "Metadata-Flavor", "Google")
	if err != nil {
		return "", err
	}
	var t struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return "", err
	}
	g.token, g.expires = t.AccessToken, time.Now().Add(time.Duration(t.ExpiresIn)*time.Second-time.Minute)
	return g.token, nil
}

func (g *GCS) get(ctx context.Context, u, header, value string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set(header, value)
	res, err := g.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxObject+1))
	if err == nil && len(b) > maxObject {
		err = fmt.Errorf("object larger than %d bytes", maxObject)
	}
	return b, err
}
