package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// Dọn nháp hết hạn (FR-075): chạy ngay lúc khởi động, rồi mỗi chu kỳ; dừng khi ctx hủy (tasks.md T074).
func TestRunEvery_ChayNgayRoiLapLai(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var n atomic.Int32
	done := make(chan struct{})
	go func() { runEvery(ctx, 20*time.Millisecond, func(context.Context) { n.Add(1) }); close(done) }()
	time.Sleep(5 * time.Millisecond)
	if n.Load() != 1 {
		t.Errorf("lúc khởi động chạy %d lần, muốn 1", n.Load())
	}
	time.Sleep(70 * time.Millisecond)
	if n.Load() < 3 {
		t.Errorf("sau 3 chu kỳ chạy %d lần, muốn ít nhất 3", n.Load())
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("runEvery không dừng khi hủy")
	}
}
