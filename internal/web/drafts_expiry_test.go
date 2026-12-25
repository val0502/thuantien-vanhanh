package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Nháp hết hạn trên trang tạm, phiếu tạm tính ghi hạn giá (tiêu chí 10.3, 10.10, 10.12; FR-072, FR-074,
// FR-075; tasks.md T074).
func TestUS10_NhapHetHan_Web(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	path := newDraftWeb(t, staff)
	staff.do("POST", path+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"2"}})
	id := strings.TrimPrefix(path, "/drafts/")
	setUpdated := func(at time.Time) {
		t.Helper()
		tag, err := s.DB.Exec(context.Background(), `UPDATE sale_drafts SET updated_at = $2 WHERE id = $1`, id, at)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("đặt lúc sửa nháp: %v, %d dòng", err, tag.RowsAffected())
		}
	}

	// Sửa lần cuối cách đây 3 ngày, 2 giờ: tạm tính ghi hạn = lần sửa + 7 ngày; danh sách ghi "còn 3 ngày".
	last := time.Now().Add(-(3*24 + 2) * time.Hour).Truncate(time.Minute)
	setUpdated(last)
	_, body := get(staff, path+"/print", nil)
	want := "Giá có hiệu lực đến " + last.AddDate(0, 0, 7).In(vnZone).Format("15:04 02/01/2006")
	if !strings.Contains(body, want) {
		t.Errorf("phiếu tạm tính thiếu %q", want)
	}
	if _, list := get(staff, "/sell/waiting", nil); !strings.Contains(list, "còn 3 ngày") {
		t.Error("danh sách nháp thiếu \"còn 3 ngày\"")
	}
	// Còn dưới 1 ngày: "còn N giờ", tô màu nhắc.
	last = time.Now().Add(-(6*24 + 21) * time.Hour) // còn 3 giờ
	setUpdated(last)
	if _, list := get(staff, "/sell/waiting", nil); !strings.Contains(list, "còn 3 giờ") || !strings.Contains(list, `class="expiring"`) {
		t.Error("danh sách nháp thiếu \"còn 3 giờ\" tô màu (class expiring)")
	}

	// Quá 7 ngày: không mở, không in, không trong danh sách, không thanh toán.
	setUpdated(time.Now().AddDate(0, 0, -8))
	if code, _ := get(staff, sellDraftPath(path), nil); code != http.StatusGone {
		t.Errorf("mở nháp hết hạn: %d, muốn 410", code)
	}
	if code, _ := get(staff, path+"/print", nil); code != http.StatusNotFound {
		t.Errorf("in nháp hết hạn: %d, muốn 404", code)
	}
	if _, list := get(staff, "/sell/waiting", nil); strings.Contains(list, `data-draft="`+id+`"`) {
		t.Error("nháp hết hạn vẫn trong danh sách")
	}
	if rec := staff.do("POST", path+"/pay", url.Values{"cash": {"240.000"}}); rec.Code == http.StatusSeeOther {
		t.Error("thanh toán được nháp hết hạn")
	}
}
