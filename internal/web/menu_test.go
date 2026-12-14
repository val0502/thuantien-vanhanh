package web

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// Menu chỉ có link tới trang đã làm (sửa 14/12/2026, contracts/man-hinh.md): chủ thấy đủ mục, bấm mục
// nào cũng không ra 404.
func TestMenu_KhongCoLinkChet(t *testing.T) {
	_, owner, _ := newTestServer(t)
	code, body := get(owner, "/products", nil)
	if code != http.StatusOK {
		t.Fatalf("%d", code)
	}
	header := body[:strings.Index(body, "</header>")]
	links := regexp.MustCompile(`href="(/[^"]*)"`).FindAllStringSubmatch(header, -1)
	if len(links) < 3 {
		t.Fatalf("menu quá ít link: %s", header)
	}
	for _, l := range links {
		if strings.HasPrefix(l[1], "/static/") {
			continue
		}
		if code, _ := get(owner, l[1], nil); code == http.StatusNotFound {
			t.Errorf("link menu %s ra 404", l[1])
		}
	}
}
