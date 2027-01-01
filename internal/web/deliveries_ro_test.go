package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/booking"
)

// specs/010-bao-cao câu chuyện 1.7, FR-1012 (anh Dũng chốt 28/12/2026) [QT-03]: thủ kho (Xem danh mục, không Bán hàng)
// mở Chờ giao chỉ xem: thấy thẻ, mở khung thẻ, xuất Excel, menu có Chờ giao; không có nút thao tác; gửi thẳng lệnh
// thao tác bị chặn, thẻ không đổi.
func TestQT10_Web_ChoGiaoChiXem(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	id := webBooking(t, s, staff, pid, "10", "0")
	p := onlyPart(t, s, id, booking.ColOrder)
	keeper := loginRole(t, s, "thukho", auth.RoleStorekeeper)

	code, page := get(keeper, "/deliveries", nil)
	if code != http.StatusOK {
		t.Fatalf("thủ kho mở Chờ giao: %d", code)
	}
	mustHave(t, "bảng chỉ xem", page, fmt.Sprintf(`data-part="%d"`, p.ID), "data-deliv-ro", `href="/deliveries"`,
		`href="/deliveries?format=xlsx"`)
	main := mainPart(page)
	for _, no := range []string{"Soạn cả đơn", `data-act=`, `data-next=`, `draggable="true"`} {
		if strings.Contains(main, no) {
			t.Errorf("bảng chỉ xem còn %q", no)
		}
	}
	code, sh := get(keeper, fmt.Sprintf("/deliveries/part/%d", p.ID), nil, hxSell...)
	if code != http.StatusOK || !strings.Contains(sh, fmt.Sprintf(`data-part-detail="%d"`, p.ID)) {
		t.Fatalf("khung thẻ: %d", code)
	}
	for _, no := range []string{"Đưa món đã chọn sang Soạn hàng", "Lập phiếu thu", "Bớt hàng chưa giao", "Khách không lấy", `data-act=`, `data-sub=`, `method="post"`} {
		if strings.Contains(sh, no) {
			t.Errorf("khung thẻ chỉ xem còn %q", no)
		}
	}
	if !strings.Contains(sh, ">Xong<") {
		t.Error("khung thẻ chỉ xem vẫn có nút đóng")
	}
	if code, _ := get(keeper, "/deliveries/board", nil, hxSell...); code != http.StatusOK {
		t.Errorf("làm mới bảng: %d", code)
	}
	if rec := keeper.do("GET", "/deliveries?format=xlsx", nil); rec.Code != http.StatusOK {
		t.Errorf("xuất Excel: %d", rec.Code)
	}
	// Gửi thẳng lệnh thao tác: chặn, thẻ vẫn ở Đơn đặt.
	rec := keeper.do("POST", fmt.Sprintf("/deliveries/part/%d/move", p.ID), url.Values{"to": {"prep"}, "v": {vOf(p)}}, hxSell...)
	if rec.Code != http.StatusForbidden {
		t.Errorf("thủ kho gửi lệnh chuyển thẻ: %d, muốn 403", rec.Code)
	}
	if again := onlyPart(t, s, id, booking.ColOrder); again.ID != p.ID {
		t.Error("thẻ bị chuyển")
	}
	// Người bán vẫn thấy đủ nút.
	_, page = get(staff, "/deliveries", nil)
	if strings.Contains(page, "data-deliv-ro") || !strings.Contains(page, "Soạn cả đơn") {
		t.Error("thu ngân mất nút thao tác")
	}
}
