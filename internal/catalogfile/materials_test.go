package catalogfile

import (
	"strings"
	"testing"
)

// Nhiều nguyên liệu (contracts/mau-nhap-danh-muc.md, sửa 15/12/2026): dòng hàng ghi một nguyên liệu,
// mỗi nguyên liệu nữa một dòng cùng mã; ghi ra rồi đọc lại y hệt.
func TestNhieuNguyenLieu_GhiDocLai(t *testing.T) {
	f := sample()
	f.Materials = []MaterialRow{{ProductCode: "TON-HS-SV-4D", Code: "SH-2X4-12", Qty: dec("0.2")}}
	got := roundTrip(t, f)
	if len(got.Errors) != 0 {
		t.Fatalf("lỗi: %+v", got.Errors)
	}
	if len(got.Materials) != 1 || got.Materials[0].ProductCode != "TON-HS-SV-4D" || got.Materials[0].Code != "SH-2X4-12" ||
		got.Materials[0].Qty.RatString() != "1/5" || got.Materials[0].Row == 0 {
		t.Fatalf("nguyên liệu thêm: %+v", got.Materials)
	}
	for _, p := range got.Products {
		if p.Code == "TON-HS-SV-4D" && p.MaterialCode != "TON-HS-PHANG-4D" {
			t.Fatalf("nguyên liệu ở dòng hàng: %+v", p)
		}
	}
	if len(got.Products) != len(f.Products) {
		t.Fatalf("dòng nguyên liệu đọc thành dòng hàng: %d", len(got.Products))
	}
}

// Dòng sau cùng mã: chỉ ghi nguyên liệu → thêm nguyên liệu; chép y hệt dòng hàng (cả nguyên liệu) kèm
// đơn vị → chỉ là dòng đơn vị; có số lượng mà không có nguyên liệu → dòng lỗi; không đơn vị, không
// nguyên liệu → trùng mã.
func TestNhieuNguyenLieu_DocDongSau(t *testing.T) {
	head := []any{"Mã hàng", "Tên hàng", "Nhóm hàng", "Đơn vị cơ bản", "Nguyên liệu", "Số lượng nguyên liệu", "Đơn vị", "Đơn vị lớn", "N"}
	r := rawFile(t, [][]any{head,
		{"MANG-XOI", "Máng xối", "TÔN", "mét", "TON-SV", 0.5},
		{"mang-xoi", "", "", "", "ton-phang", "0.2"},
		{"MANG-XOI", "Máng xối", "TÔN", "mét", "TON-SV", 0.5, "cây", "cây", 6},
		{"HOP-CHUP", "Hộp chụp", "TÔN", "cái", "TON-SV", 1},
		{"HOP-CHUP", "", "", "", "", 2},
		{"HOP-CHUP"},
	})
	f, err := Read(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Materials) != 2 || f.Materials[0].ProductCode != "MANG-XOI" || f.Materials[0].Code != "TON-PHANG" || f.Materials[0].Row != 3 ||
		f.Materials[1].ProductCode != "HOP-CHUP" || f.Materials[1].Code != "" { // dòng chỉ có số lượng: Validate báo lỗi
		t.Fatalf("nguyên liệu thêm: %+v", f.Materials)
	}
	if len(f.Units) != 1 || f.Units[0].Unit != "cây" {
		t.Fatalf("đơn vị: %+v", f.Units)
	}
	res := Validate(f)
	if res.Bad["MANG-XOI"] {
		t.Fatalf("MANG-XOI không lỗi: %+v", res.Errors)
	}
	var reasons []string
	for _, e := range res.Errors {
		if e.Code == "HOP-CHUP" {
			reasons = append(reasons, e.Reason)
		}
	}
	all := strings.Join(reasons, "; ")
	if !strings.Contains(all, "không có nguyên liệu") || !strings.Contains(all, "trùng trong file") {
		t.Fatalf("lỗi HOP-CHUP: %s", all)
	}
}

// Kiểm từ file: nguyên liệu ghi hai lần, nguyên liệu là chính nó, số lượng không dương ở dòng thêm.
func TestNhieuNguyenLieu_LoiTrongFile(t *testing.T) {
	f := sample()
	f.Materials = []MaterialRow{
		{Row: 10, ProductCode: "TON-HS-SV-4D", Code: "TON-HS-PHANG-4D", Qty: dec("2")},
		{Row: 11, ProductCode: "SH-2X4-12", Code: "SH-2X4-12", Qty: dec("1")},
		{Row: 12, ProductCode: "GACH-8080-XO", Code: "SH-2X4-12", Qty: dec("0")},
		{Row: 13, ProductCode: "KHONG-CO", Code: "SH-2X4-12", Qty: dec("1")},
	}
	res := Validate(f)
	want := map[int]string{10: "ghi hai lần", 11: "chính nó", 12: "số dương", 13: "không có trong file"}
	for row, part := range want {
		found := false
		for _, e := range res.Errors {
			found = found || e.Row == row && strings.Contains(e.Reason, part)
		}
		if !found {
			t.Errorf("dòng %d: muốn lỗi %q, có %+v", row, part, res.Errors)
		}
	}
	// GACH-8080-XO là hàng đặt: thêm nguyên liệu thành chế biến + hàng đặt (FR-039).
	if !res.Bad["GACH-8080-XO"] {
		t.Errorf("GACH-8080-XO phải lỗi")
	}
}

// Review: dòng đơn vị chép số lượng nguyên liệu của dòng hàng nhưng để trống ô Nguyên liệu: vẫn là chép,
// không thành nguyên liệu thêm.
func TestNhieuNguyenLieu_ChepSoLuongDeTrongMa(t *testing.T) {
	head := []any{"Mã hàng", "Tên hàng", "Nhóm hàng", "Đơn vị cơ bản", "Nguyên liệu", "Số lượng nguyên liệu", "Đơn vị", "Đơn vị lớn", "N"}
	f, err := Read(rawFile(t, [][]any{head,
		{"MANG-XOI", "Máng xối", "TÔN", "mét", "TON-SV", 1},
		{"MANG-XOI", "", "", "", "", 1, "cây", "cây", 6},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Materials) != 0 || len(f.Units) != 1 || Validate(f).Bad["MANG-XOI"] {
		t.Fatalf("nguyên liệu %+v đơn vị %+v lỗi %+v", f.Materials, f.Units, Validate(f).Errors)
	}
}

// Review: dòng nguyên liệu thêm vừa là chính nó vừa số lượng 0: báo đủ cả hai lỗi.
func TestNhieuNguyenLieu_BaoDuLoi(t *testing.T) {
	f := sample()
	f.Materials = []MaterialRow{{Row: 10, ProductCode: "SH-2X4-12", Code: "SH-2X4-12", Qty: dec("0")}}
	var all []string
	for _, e := range Validate(f).Errors {
		all = append(all, e.Reason)
	}
	s := strings.Join(all, "; ")
	if !strings.Contains(s, "chính nó") || !strings.Contains(s, "số dương") {
		t.Fatalf("lỗi: %s", s)
	}
}
