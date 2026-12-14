// Package applog là log vận hành (FR-037): ra màn hình và ra file theo ngày, giữ 30 ngày.
// Log vận hành để dò lỗi; nhật ký thay đổi và nhật ký đăng nhập nằm ở cơ sở dữ liệu (gói audit, auth).
package applog

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

// KeepDays là số ngày giữ file log.
const KeepDays = 30

// Options cấu hình New. Để trống Dir thì chỉ ra màn hình.
type Options struct {
	Dir    string
	Screen io.Writer        // mặc định os.Stdout
	Now    func() time.Time // mặc định time.Now (test thay)
}

// New tạo logger ghi cùng lúc ra Screen và ra file <Dir>/YYYY-MM-DD.log. Gọi Close khi tắt máy chủ.
func New(o Options) (*slog.Logger, io.Closer, error) {
	if o.Screen == nil {
		o.Screen = os.Stdout
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Dir == "" {
		return slog.New(slog.NewTextHandler(o.Screen, nil)), io.NopCloser(nil), nil
	}
	if err := os.MkdirAll(o.Dir, 0o755); err != nil {
		return nil, nil, err
	}
	d := &daily{dir: o.Dir, now: o.Now}
	h := slog.NewTextHandler(io.MultiWriter(o.Screen, d), nil)
	return slog.New(h), d, nil
}

var logName = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})\.log$`)

// daily là file log đổi theo ngày (giờ máy chủ).
type daily struct {
	dir string
	now func() time.Time

	mu  sync.Mutex
	day string
	f   *os.File
}

func (d *daily) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	if day := now.Format(time.DateOnly); day != d.day || d.f == nil {
		if d.f != nil {
			_ = d.f.Close()
			d.f = nil
		}
		f, err := os.OpenFile(filepath.Join(d.dir, day+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return 0, err
		}
		d.f, d.day = f, day
		d.prune(now)
	}
	return d.f.Write(p)
}

// prune xóa file log cũ hơn KeepDays ngày; chỉ đụng file tên YYYY-MM-DD.log.
func (d *daily) prune(now time.Time) {
	oldest := now.AddDate(0, 0, -KeepDays).Format(time.DateOnly)
	es, err := os.ReadDir(d.dir)
	if err != nil {
		return
	}
	for _, e := range es {
		if m := logName.FindStringSubmatch(e.Name()); m != nil && m[1] < oldest {
			_ = os.Remove(filepath.Join(d.dir, e.Name()))
		}
	}
}

func (d *daily) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.f == nil {
		return nil
	}
	err := d.f.Close()
	d.f = nil
	return err
}
