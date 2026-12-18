package main

import "testing"

func TestListenURL(t *testing.T) {
	cases := map[string]string{
		":8080":          "http://localhost:8080",
		"127.0.0.1:8080": "http://127.0.0.1:8080",
		"0.0.0.0:9000":   "http://localhost:9000",
		"localhost:8080": "http://localhost:8080",
	}
	for addr, want := range cases {
		if got := listenURL(addr); got != want {
			t.Errorf("listenURL(%q) = %q, muốn %q", addr, got, want)
		}
	}
}

// Review T082: chế độ thử menu chỉ cho máy phát triển; chạy qua HTTPS (COOKIE_SECURE=1, staging, chạy
// thật) mà bật UI_DEMO_MENU thì báo lỗi, không chạy.
func TestDemoMenuChiMayPhatTrien(t *testing.T) {
	cases := []struct {
		demo, secure string
		on           bool
		bad          bool
	}{
		{"", "", false, false},
		{"1", "", true, false},
		{"", "1", false, false},
		{"1", "1", false, true},
	}
	for _, c := range cases {
		on, err := demoMenu(c.demo, c.secure)
		if on != c.on || (err != nil) != c.bad {
			t.Errorf("UI_DEMO_MENU=%q COOKIE_SECURE=%q: %v %v", c.demo, c.secure, on, err)
		}
	}
}
