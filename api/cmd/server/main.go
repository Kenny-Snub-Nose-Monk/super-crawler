// 搜尋 API。
//
//	本機： go run ./cmd/server                      讀 ../site/data
//	雲端： DATA_BUCKET=nexus-ma-prod-data server    讀 Cloud Storage 的版本包
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Kenny-Snub-Nose-Monk/super-crawler/api/internal/data"
	"github.com/Kenny-Snub-Nose-Monk/super-crawler/api/internal/server"
)

func main() {
	// Cloud Logging 認的欄位名是 severity 與 message
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 {
				switch a.Key {
				case slog.LevelKey:
					a.Key = "severity"
				case slog.MessageKey:
					a.Key = "message"
				}
			}
			return a
		},
	})))
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err.Error())
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var src data.Source = data.Dir(cmp.Or(os.Getenv("DATA_DIR"), "../site/data"))
	if bucket := os.Getenv("DATA_BUCKET"); bucket != "" {
		src = data.NewGCS(bucket)
	}
	store, err := data.Open(ctx, src, time.Minute)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              ":" + cmp.Or(os.Getenv("PORT"), "8080"),
		Handler:           (&server.Server{Store: store, Now: time.Now}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", srv.Addr)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// Cloud Run 縮減實例時先送 SIGTERM，把手上的請求做完
	shutdown, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
