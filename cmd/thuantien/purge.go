package main

import (
	"context"
	"log/slog"
	"time"

	"thuantien/internal/db"
	"thuantien/internal/sales"
)

// runEvery chạy fn ngay, rồi mỗi interval, tới khi ctx hủy.
func runEvery(ctx context.Context, interval time.Duration, fn func(context.Context)) {
	fn(ctx)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn(ctx)
		}
	}
}

// purgeDrafts xóa nháp hết hạn (FR-075), ghi log số nháp đã xóa hoặc lỗi.
func purgeDrafts(c db.Conn, log *slog.Logger) func(context.Context) {
	return func(ctx context.Context) {
		n, err := sales.PurgeExpiredDrafts(ctx, c, time.Now())
		if err != nil {
			log.Error("dọn nháp hết hạn", "err", err)
			return
		}
		if n > 0 {
			log.Info("dọn nháp hết hạn", "so_nhap", n)
		}
	}
}
