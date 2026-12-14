package applog

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

func files(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// FR-037: log ra màn hình và file theo ngày; qua ngày thì sang file mới.
func TestDaily_MoiNgayMotFile(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 14, 23, 59, 0, 0, time.Local)
	var screen bytes.Buffer
	log, closer, err := New(Options{Dir: dir, Screen: &screen, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()

	log.Info("yêu cầu", "path", "/products")
	now = now.Add(2 * time.Minute)
	log.Error("lỗi", "err", "hỏng")

	if got := strings.Join(files(t, dir), " "); got != "2026-12-14.log 2026-12-15.log" {
		t.Fatalf("file: %s", got)
	}
	if s := read(t, filepath.Join(dir, "2026-12-14.log")); !strings.Contains(s, "/products") || strings.Contains(s, "hỏng") {
		t.Fatalf("file ngày 14: %s", s)
	}
	if s := read(t, filepath.Join(dir, "2026-12-15.log")); !strings.Contains(s, "hỏng") || !strings.Contains(s, "level=ERROR") {
		t.Fatalf("file ngày 15: %s", s)
	}
	if !strings.Contains(screen.String(), "/products") || !strings.Contains(screen.String(), "hỏng") {
		t.Fatalf("màn hình: %s", screen.String())
	}
}

// Mở file mới thì xóa file log quá 30 ngày; file khác trong thư mục không đụng tới.
func TestDaily_XoaFileCu(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"2026-11-13.log", "2026-11-14.log", "2026-11-15.log", "ghi-chu.txt", "2025-01-01.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 14, 8, 0, 0, 0, time.Local)
	log, closer, err := New(Options{Dir: dir, Screen: &bytes.Buffer{}, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	log.Info("chạy")
	// Giữ 30 ngày: 14/11 tới 14/12; 13/11 bị xóa.
	if got := strings.Join(files(t, dir), " "); got != "2025-01-01.txt 2026-11-14.log 2026-11-15.log 2026-12-14.log ghi-chu.txt" {
		t.Fatalf("file: %s", got)
	}
}

// Dir trống: chỉ ra màn hình.
func TestDaily_KhongThuMuc(t *testing.T) {
	var screen bytes.Buffer
	log, closer, err := New(Options{Screen: &screen})
	if err != nil {
		t.Fatal(err)
	}
	defer closer.Close()
	log.Info("chạy")
	if !strings.Contains(screen.String(), "chạy") {
		t.Fatal(screen.String())
	}
}
