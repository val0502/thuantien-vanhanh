package web

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// FR-037: mỗi yêu cầu một dòng log (tài khoản, phương thức, địa chỉ, mã kết quả, thời gian); không
// có mật khẩu, mã phiên, mã máy.
func TestLogYeuCau(t *testing.T) {
	s, owner, _ := newTestServer(t)
	var buf bytes.Buffer
	s.Log = slog.New(slog.NewTextHandler(&buf, nil))

	get(owner, "/products", url.Values{"q": {"sat hop"}})
	get(owner, "/khong-co", nil)
	anon := &client{t: t, srv: s}
	anon.do("POST", "/login", url.Values{"username": {"chu"}, "password": {"sai-mat-khau-9"}})
	anon.login("chu", "mat-khau-chu-1")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	find := func(sub ...string) string {
		for _, l := range lines {
			ok := true
			for _, s := range sub {
				ok = ok && strings.Contains(l, s)
			}
			if ok {
				return l
			}
		}
		t.Fatalf("không có dòng log chứa %q:\n%s", sub, buf.String())
		return ""
	}
	l := find("method=GET", "path=/products", "status=200", "user=chu")
	if !strings.Contains(l, "query=") || !strings.Contains(l, "ms=") {
		t.Fatalf("thiếu query hoặc thời gian: %s", l)
	}
	find("path=/khong-co", "status=404")
	find("method=POST", "path=/login", "status=401", "user=-")
	find("method=POST", "path=/login", "status=303")

	for _, secret := range []string{"sai-mat-khau-9", "mat-khau-chu-1", owner.cookie.Value, anon.cookie.Value, anon.device.Value} {
		if strings.Contains(buf.String(), secret) {
			t.Fatalf("log lộ %q:\n%s", secret, buf.String())
		}
	}
	if owner.cookie == nil || owner.cookie.Value == "" {
		t.Fatal("thiếu cookie")
	}
}

// Yêu cầu làm máy chủ lỗi (panic) vẫn có dòng log, mã 500.
func TestLogYeuCau_Panic(t *testing.T) {
	s, _, _ := newTestServer(t)
	var buf bytes.Buffer
	s.Log = slog.New(slog.NewTextHandler(&buf, nil))
	h := s.logRequests(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("hỏng") }))
	func() {
		defer func() { _ = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/x", nil))
	}()
	if !strings.Contains(buf.String(), "path=/x") || !strings.Contains(buf.String(), "status=500") {
		t.Fatalf("log: %s", buf.String())
	}
}
