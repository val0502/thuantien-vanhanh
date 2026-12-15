package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"thuantien/internal/catalog"
)

// Tiêu chí 4.18: khung Nguyên liệu là bảng nhiều dòng; lưu 2 nguyên liệu; lưu lỗi vẽ lại đủ dòng; trùng
// nguyên liệu báo lỗi ô; sửa thấy đủ dòng.
func TestUS4_AC18_BangNguyenLieu(t *testing.T) {
	s, owner, _ := newTestServer(t)
	loadSmall(t, s)
	ctx := context.Background()

	_, body := get(owner, "/products/new?kind=processed", nil, hx...)
	if !strings.Contains(body, `id="mat-rows"`) || !strings.Contains(body, `data-add-row="mat-rows"`) ||
		!strings.Contains(body, "+ Thêm nguyên liệu") || strings.Count(body, `name="material"`) != 1 ||
		!strings.Contains(body, `hx-target="next .pick-list"`) {
		t.Fatalf("form chế biến: %s", body)
	}

	f := newProductForm("MANG-XOI-1")
	f.Set("kind", "processed")
	f["material"] = []string{"TON-HS-SV-4D", "sh-2x4-12", ""}
	f["material_qty"] = []string{"0.5", "0.2", ""}
	f["material_name"] = []string{"", "", ""}
	if rec := owner.do("POST", "/products", f, hx...); rec.Code != http.StatusOK {
		t.Fatalf("lưu: %d %s", rec.Code, rec.Body.String())
	}
	p, err := catalog.GetProductByCode(ctx, s.DB, "MANG-XOI-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Recipes) != 2 || p.Recipes[0].MaterialCode != "SH-2X4-12" || p.Recipes[1].MaterialCode != "TON-HS-SV-4D" {
		t.Fatalf("công thức: %+v", p.Recipes)
	}

	// Sửa: đủ 2 dòng, có tên từng nguyên liệu.
	_, body = get(owner, fmt.Sprintf("/products/%d/edit", p.ID), nil, hx...)
	if strings.Count(body, `name="material"`) != 2 || !strings.Contains(body, `value="TON-HS-SV-4D"`) ||
		!strings.Contains(body, "Tôn 9 sóng vuông") || strings.Contains(body[strings.Index(body, `id="mat-rows"`):], `data-del-row disabled`) {
		t.Fatalf("form sửa: %s", body)
	}

	// Trùng nguyên liệu: 422, lỗi ô nguyên liệu, vẽ lại đủ 2 dòng đã gửi.
	f = newProductForm("MANG-XOI-2")
	f.Set("kind", "processed")
	f["material"] = []string{"SH-2X4-12", "SH-2X4-12"}
	f["material_qty"] = []string{"1", "2"}
	rec := owner.do("POST", "/products", f, hx...)
	b := rec.Body.String()
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(b, "ghi hai lần") || strings.Count(b, `name="material"`) != 2 {
		t.Fatalf("trùng: %d %s", rec.Code, b)
	}
	// Dòng có số lượng mà không có mã: lỗi, không lặng lẽ bỏ.
	f["material"] = []string{"SH-2X4-12", ""}
	rec = owner.do("POST", "/products", f, hx...)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "thiếu mã nguyên liệu") {
		t.Fatalf("dòng thiếu mã: %d %s", rec.Code, rec.Body.String())
	}
}
