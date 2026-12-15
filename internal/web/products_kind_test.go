package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/catalog"
)

// Tiêu chí 4.12: "+ Thêm hàng" có menu chọn loại; mỗi loại một form.
func TestUS4_AC12_FormTheoLoai(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)

	_, page := get(owner, "/products", nil)
	for _, k := range []string{"normal", "processed", "made_to_order"} {
		if !strings.Contains(page, `hx-get="/products/new?kind=`+k+`"`) {
			t.Errorf("menu thêm hàng thiếu loại %s", k)
		}
	}
	for _, want := range []string{"Hàng thường", "Hàng chế biến", "Hàng đặt"} {
		if !strings.Contains(page, want) {
			t.Errorf("menu thiếu chữ %q", want)
		}
	}
	fam := makeFamily(t, s)
	_, fbody := get(owner, fmt.Sprintf("/families/%d", fam), nil, hx...)
	if !strings.Contains(fbody, fmt.Sprintf("/products/new?family=%d&amp;kind=processed", fam)) {
		t.Errorf("nhóm cùng loại: menu thêm hàng thiếu loại chế biến")
	}

	for _, c := range []struct {
		kind, title string
		material    bool
	}{
		{"processed", "Thêm hàng chế biến", true},
		{"normal", "Thêm hàng thường", false},
		{"made_to_order", "Thêm hàng đặt", false},
		{"la-lung", "Thêm hàng thường", false},
		{"", "Thêm hàng thường", false},
	} {
		_, body := get(owner, "/products/new", url.Values{"kind": {c.kind}}, hx...)
		if !strings.Contains(body, c.title) {
			t.Errorf("kind %q: thiếu tiêu đề %q", c.kind, c.title)
		}
		if got := strings.Contains(body, `name="material"`); got != c.material {
			t.Errorf("kind %q: có khung nguyên liệu = %v, muốn %v", c.kind, got, c.material)
		}
		if strings.Contains(body, `name="made_to_order"`) {
			t.Errorf("kind %q: không còn ô tick hàng đặt", c.kind)
		}
	}
	_, body := get(owner, fmt.Sprintf("/products/new?family=%d&kind=processed", fam), nil, hx...)
	if !strings.Contains(body, "Thêm hàng chế biến vào nhóm SH-2X4") || !strings.Contains(body, `name="material"`) {
		t.Errorf("thêm hàng chế biến vào nhóm: %s", body)
	}

	// Chế biến thiếu nguyên liệu: 422, lỗi ngay khung nguyên liệu, form vẫn là chế biến.
	f := newProductForm("TON-HS-SV-6D")
	f.Set("kind", "processed")
	rec := owner.do("POST", "/products", f, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "nguyên liệu") ||
		!strings.Contains(rec.Body.String(), `name="material"`) {
		t.Fatalf("thiếu nguyên liệu: %d %s", rec.Code, rec.Body.String())
	}
	f.Set("material", "TON-HS-PHANG-4D")
	rec = owner.do("POST", "/products", f, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "số lượng nguyên liệu") {
		t.Fatalf("thiếu số lượng: %d %s", rec.Code, rec.Body.String())
	}

	// Form hàng đặt: lưu thành hàng đặt.
	f = newProductForm("GACH-DAT-1")
	f.Set("kind", "made_to_order")
	if rec := owner.do("POST", "/products", f, hx...); rec.Code != http.StatusOK {
		t.Fatalf("hàng đặt: %d %s", rec.Code, rec.Body.String())
	}
	if p, _ := catalog.GetProductByCode(context.Background(), s.DB, "GACH-DAT-1"); p == nil || !p.MadeToOrder || len(p.Recipes) != 0 {
		t.Fatalf("hàng đặt: %+v", p)
	}
	// Form hàng thường gửi kèm nguyên liệu, cờ hàng đặt (gửi thẳng): loại quyết định, không thành chế biến.
	f = newProductForm("SO-THUONG-1")
	f.Set("kind", "normal")
	f.Set("material", "TON-HS-PHANG-4D")
	f.Set("material_qty", "1")
	f.Set("made_to_order", "1")
	if rec := owner.do("POST", "/products", f, hx...); rec.Code != http.StatusOK {
		t.Fatalf("hàng thường: %d %s", rec.Code, rec.Body.String())
	}
	if p, _ := catalog.GetProductByCode(context.Background(), s.DB, "SO-THUONG-1"); p == nil || p.MadeToOrder || len(p.Recipes) != 0 {
		t.Fatalf("hàng thường: %+v", p)
	}
}

// Tiêu chí 4.13: form Sửa mở đúng loại; đổi loại thì vẽ lại form, giữ chữ đã gõ, chưa ghi gì; lưu
// hàng chế biến thành hàng thường thì bỏ công thức, nhật ký ghi lại.
func TestUS4_AC13_DoiLoaiKhiSua(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)
	ctx := context.Background()

	sv := productID(t, s, "TON-HS-SV-4D")
	_, body := get(owner, fmt.Sprintf("/products/%d/edit", sv), nil, hx...)
	if !strings.Contains(body, `name="kind"`) || !strings.Contains(body, `value="processed" selected`) || !strings.Contains(body, `name="material"`) {
		t.Fatalf("form sửa hàng chế biến: %s", body)
	}
	id := productID(t, s, "SH-2X4-12")
	path := fmt.Sprintf("/products/%d", id)
	_, body = get(owner, path+"/edit", nil, hx...)
	if !strings.Contains(body, `value="normal" selected`) || strings.Contains(body, `name="material"`) ||
		!strings.Contains(body, `hx-post="`+path+`/form"`) {
		t.Fatalf("form sửa hàng thường: %s", body)
	}

	logs := auditRows(t, s)
	f := url.Values{"kind": {"processed"}, "name": {"Tên đang gõ dở"}, "category": {"SẮT THÉP>>SẮT HỘP"},
		"base_unit": {"cây"}, "attr_name": {"KÍCH THƯỚC"}, "attr_value": {"20x40mm"}}
	rec := owner.do("POST", path+"/form", f, hx...)
	b := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(b, `name="material"`) || !strings.Contains(b, `value="Tên đang gõ dở"`) ||
		!strings.Contains(b, `value="processed" selected`) || strings.Contains(b, "field-error") {
		t.Fatalf("đổi loại: %d %s", rec.Code, b)
	}
	if rec.Header().Get("HX-Trigger") != "" || auditRows(t, s) != logs {
		t.Fatal("đổi loại mà đã ghi")
	}
	if p, _ := catalog.GetProduct(ctx, s.DB, id); p.Name != "Sắt hộp chữ nhật mạ kẽm Cường Phát" {
		t.Fatalf("đổi loại mà tên đã đổi: %s", p.Name)
	}
	// Form thêm mới cũng đổi loại được.
	rec = owner.do("POST", "/products/new/form", url.Values{"kind": {"made_to_order"}, "code": {"MOI-1"}}, hx...)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Thêm hàng đặt") || !strings.Contains(rec.Body.String(), `value="MOI-1"`) {
		t.Fatalf("đổi loại form thêm: %d %s", rec.Code, rec.Body.String())
	}

	// Lưu hàng chế biến với loại hàng thường: bỏ công thức, nhật ký có dòng công thức.
	p, _ := catalog.GetProduct(ctx, s.DB, sv)
	f = url.Values{"kind": {"normal"}, "name": {p.Name}, "category": {p.CategoryPath}, "brand": {p.Brand},
		"base_unit": {p.BaseUnit}, "material": {"TON-HS-PHANG-4D"}, "material_qty": {"1"}}
	if rec := owner.do("POST", fmt.Sprintf("/products/%d", sv), f, hx...); rec.Code != http.StatusOK {
		t.Fatalf("lưu thành hàng thường: %d %s", rec.Code, rec.Body.String())
	}
	if p, _ := catalog.GetProduct(ctx, s.DB, sv); len(p.Recipes) != 0 || p.MadeToOrder {
		t.Fatalf("còn công thức: %+v", p.Recipes)
	}
	rows, _ := audit.List(ctx, s.DB, audit.Product, sv)
	found := false
	for _, r := range rows {
		found = found || r.Field == "recipe" && r.ActorName == "chu"
	}
	if !found {
		t.Fatal("nhật ký không ghi bỏ công thức")
	}
}
