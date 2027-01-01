package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/customers"
)

// Ô Khách theo số điện thoại (specs/011-chuyen-du-lieu câu chuyện 1; KHG-01). Số giả.

func TestKHG11_Web_GoSoRaKhach(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	a := newCustomer(t, s, customers.Input{Name: "Chủ nhà A", Phone: "0900 000 010"})
	// Khách mới tạo sau (xếp trước khi tìm theo chữ): không được đứng trước A khi gõ đủ số của A.
	b := newCustomer(t, s, customers.Input{Name: "Chủ nhà B", Phone: "0990 000 010"})
	if _, err := s.DB.Exec(context.Background(), `UPDATE customers SET created_at = now() + interval '1 hour' WHERE id = $1`, b.ID); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"0900000010", "0900 000 010", "+84 900 000 010", "0900.000.010"} {
		_, body := get(staff, "/customers/search", url.Values{"q": {q}}, hxSell...)
		first := strings.Index(body, "data-cpick-id=")
		if first < 0 || !strings.HasPrefix(body[first:], fmt.Sprintf(`data-cpick-id="%d"`, a.ID)) {
			t.Errorf("gõ %q: A không đứng đầu: %s", q, body)
		}
		// Số đã có chủ: không có dòng thêm khách mới (một số một khách).
		if strings.Contains(body, "data-cpick-new") {
			t.Errorf("gõ %q: số đã có khách mà vẫn có dòng khách mới", q)
		}
	}
	// 1.2: số chưa ai có: dòng "Thêm khách mới với số này", mở khung có sẵn số.
	_, body := get(staff, "/customers/search", url.Values{"q": {"0911 222 444"}}, hxSell...)
	if !strings.Contains(body, `data-cpick-new="0911 222 444"`) || !strings.Contains(body, "+ Thêm khách mới với số này") {
		t.Errorf("số mới: %s", body)
	}
	_, body = get(staff, "/customers/new", url.Values{"ten": {"0911 222 444"}}, hxSell...)
	if !strings.Contains(body, `name="phone" value="0911 222 444"`) || !strings.Contains(body, `name="name" value=""`) {
		t.Errorf("khung khách mới không có sẵn số: %s", body)
	}
	// Gõ chữ: như cũ.
	_, body = get(staff, "/customers/search", url.Values{"q": {"chu nha"}}, hxSell...)
	if !strings.Contains(body, `+ Khách mới "chu nha"`) {
		t.Errorf("gõ chữ: %s", body)
	}
}

func TestKHG11_Web_XinSoKhachCu(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	if _, err := s.DB.Exec(context.Background(), `INSERT INTO customers (code, name, phone, created_at, created_by)
		VALUES ('KH000048', 'Khách cũ', '', now(), (SELECT id FROM users ORDER BY id LIMIT 1))`); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := s.DB.QueryRow(context.Background(), `SELECT id FROM customers WHERE code = 'KH000048'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	other := newCustomer(t, s, customers.Input{Name: "Khác", Phone: "0900 000 077"})
	path, _ := draftWithLine(t, s, staff, pid)
	rec := staff.do("POST", path+"/customer", url.Values{"customer": {fmt.Sprint(id)}}, hxSell...)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Khách chưa có số – xin số") || !strings.Contains(body, `action="`+path+`/customer-phone"`) {
		t.Fatalf("chọn khách không số: %d %s", rec.Code, body)
	}
	// Số trùng: 422, báo của ai; số sai dạng: 422.
	rec = staff.do("POST", path+"/customer-phone", url.Values{"phone": {"0900000077"}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "Số này là của "+other.Code) {
		t.Errorf("số trùng: %d %s", rec.Code, rec.Body.String())
	}
	rec = staff.do("POST", path+"/customer-phone", url.Values{"phone": {"123"}}, hxSell...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), customers.MsgPhoneForm) {
		t.Errorf("số sai: %d", rec.Code)
	}
	rec = staff.do("POST", path+"/customer-phone", url.Values{"phone": {"0900 000 048"}}, hxSell...)
	body = rec.Body.String()
	if rec.Code != http.StatusOK || strings.Contains(body, "xin số") || !strings.Contains(body, "0900 000 048") {
		t.Errorf("thêm số: %d %s", rec.Code, body)
	}
	c, _ := customers.Get(context.Background(), s.DB, id)
	if c.Phone != "0900 000 048" {
		t.Errorf("số lưu %q", c.Phone)
	}
	// Nháp không có khách: 422.
	path2, _ := draftWithLine(t, s, staff, pid)
	if rec := staff.do("POST", path2+"/customer-phone", url.Values{"phone": {"0900000049"}}, hxSell...); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("nháp khách lẻ: %d", rec.Code)
	}
}
