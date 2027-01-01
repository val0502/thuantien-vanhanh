package catalogfile_test

import (
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
)

// specs/001-danh-muc-hang-hoa câu chuyện 2 mục đổi từ 010, tiêu chí 16; specs/010-bao-cao FR-1011 [QT-05]: file chỉ có 4
// cột bắt buộc, Giá lẻ và cột chỉ xem: nhập chỉ đổi giá; mọi trường của cột vắng mặt (thương hiệu, thuộc tính, trọng
// lượng, mã nhóm cùng loại, mã vạch, mã cũ, hàng đặt, ảnh, nguyên liệu, đơn vị quy đổi và giá của đơn vị đó) giữ nguyên;
// cột chỉ xem bỏ qua, xem trước liệt kê.
func TestQT10_NhapThieuCot_GiuNguyen(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	// Giá đơn vị viên của gạch có sẵn (file đủ cột đơn vị, cột giá).
	full := fixture()
	full.PriceColumns = catalogfile.PriceColumns{Price: true}
	p40 := int64(40000)
	full.Units[2].Price = &p40
	e.load(full)
	before := map[string]catalog.ProductInput{}
	for _, code := range []string{"SH-2X4-12", "SH-2X4-14", "GACH-8080-XO", "TON-HS-SV-4D"} {
		p, err := catalog.GetProductByCode(e.ctx, e.tx, code)
		if err != nil {
			t.Fatal(err)
		}
		before[code] = p.Input()
	}

	content := rawXLSX(t, [][]any{
		[]any{"Mã hàng", "Tên hàng", "Nhóm hàng", "Đơn vị cơ bản", "Giá lẻ", "Tồn", "Giá vốn"},
		[]any{"SH-2X4-12", "Sắt hộp chữ nhật mạ kẽm Cường Phát", "SẮT THÉP>>SẮT HỘP", "cây", 209000, 12, 150000},
		[]any{"SH-2X4-14", "Sắt hộp chữ nhật mạ kẽm Cường Phát", "SẮT THÉP>>SẮT HỘP", "cây", nil, 3, nil},
		[]any{"GACH-8080-XO", "Gạch men 80x80 bán xô", "GẠCH", "m2", nil, 0, nil},
		[]any{"TON-HS-SV-4D", "Tôn lạnh Hoa Sen AZ100 9 sóng vuông", "TÔN - MÁI>>TÔN LẠNH", "m", nil, 1, nil},
	})
	id, pv, err := catalogfile.Upload(e.ctx, e.tx, e.op, "HangHoa.xlsx", content)
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Errors) != 0 || len(pv.Added) != 0 || len(pv.Updated) != 1 || pv.Unchanged != 3 {
		t.Fatalf("xem trước: thêm %d, sửa %d, giữ %d, lỗi %+v", len(pv.Added), len(pv.Updated), pv.Unchanged, pv.Errors)
	}
	if ch := pv.Updated[0].Changes; pv.Updated[0].Code != "SH-2X4-12" || len(ch) != 1 || ch[0].Label != "Giá lẻ (cây)" {
		t.Errorf("sửa đúng 1 hàng, chỉ Giá lẻ: %+v", pv.Updated[0])
	}
	if got := pv.ExtraColumns; len(got) != 2 || got[0] != "Tồn" || got[1] != "Giá vốn" {
		t.Errorf("cột chỉ xem: %v", got)
	}
	e.confirm(id, false)
	for code, was := range before {
		p, err := catalog.GetProductByCode(e.ctx, e.tx, code)
		if err != nil {
			t.Fatal(err)
		}
		now := p.Input()
		if code == "SH-2X4-12" {
			if c := now.Prices.Base.Price; c == nil || *c != 209000 {
				t.Errorf("giá lẻ mới SH-2X4-12: %v", c)
			}
			now.Prices, was.Prices = nil, nil
		}
		if diff := catalog.Diff(was, now); len(diff) != 0 {
			t.Errorf("%s đổi trường vắng mặt trong file: %+v", code, diff)
		}
	}
}

// Có cột Đơn vị nhưng không có Mã vạch đơn vị, Mã cũ đơn vị: đơn vị theo file, mã vạch và mã cũ của đơn vị cùng tên giữ.
func TestQT10_NhapThieuCot_MaVachDonVi(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	content := rawXLSX(t, [][]any{
		{"Mã hàng", "Tên hàng", "Nhóm hàng", "Đơn vị cơ bản", "Mã vạch", "Đơn vị", "Đơn vị lớn", "N"},
		{"GACH-8080-XO", "Gạch men 80x80 bán xô", "GẠCH", "m2", "0893000000012"},
		{"GACH-8080-XO", "", "", "", "", "viên", "viên", "0.64"},
	})
	id, pv, err := catalogfile.Upload(e.ctx, e.tx, e.op, "HangHoa.xlsx", content)
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Errors) != 0 || len(pv.Updated) != 0 || pv.Unchanged != 1 {
		t.Fatalf("xem trước: sửa %+v, giữ %d, lỗi %+v", pv.Updated, pv.Unchanged, pv.Errors)
	}
	e.confirm(id, false)
	p, err := catalog.GetProductByCode(e.ctx, e.tx, "GACH-8080-XO")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Units) != 1 || p.Units[0].Barcode != "0893000000099" || len(p.Units[0].OldCodes) != 1 || p.Units[0].OldCodes[0] != "GACH-8080-XO-VIEN" {
		t.Errorf("đơn vị viên: %+v", p.Units)
	}
}
