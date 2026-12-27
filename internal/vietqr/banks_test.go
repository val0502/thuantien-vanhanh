package vietqr

import "testing"

// TC-01, FR-902, 009 câu chuyện 7.3: danh sách ngân hàng đủ theo VietQR lúc làm (78 ngân hàng, ví; 50 tạo được QR).
// Chạy tools/capnhat-nganhang thì số đổi theo VietQR: sửa hai số này cùng commit cập nhật danh sách.
func TestTC9_DanhSachNganHang(t *testing.T) {
	all := Banks()
	if len(all) != 78 {
		t.Fatalf("có %d ngân hàng, muốn 78", len(all))
	}
	qr, codes := 0, map[string]bool{}
	for _, b := range all {
		if b.Code == "" || b.Short == "" || b.Name == "" || len(b.BIN) != 6 {
			t.Errorf("dòng thiếu: %+v", b)
		}
		if codes[b.Code] {
			t.Errorf("mã %s trùng", b.Code)
		}
		codes[b.Code] = true
		if b.QR {
			qr++
		}
	}
	if qr != 50 {
		t.Errorf("%d ngân hàng tạo được QR, muốn 50", qr)
	}
	vcb, ok := ByCode("VCB")
	if !ok || vcb.BIN != "970436" || vcb.Short != "Vietcombank" || !vcb.QR {
		t.Errorf("VCB = %+v, %v", vcb, ok)
	}
	if h, ok := ByCode("HSBC"); !ok || h.QR {
		t.Errorf("HSBC phải có và không tạo được QR: %+v, %v", h, ok)
	}
	if _, ok := ByCode("XYZ"); ok {
		t.Error("mã lạ phải báo không có")
	}
	// Trả bản sao: sửa danh sách lấy ra không đổi danh sách gốc.
	all[0].Short = "đổi"
	if Banks()[0].Short == "đổi" {
		t.Error("Banks() phải trả bản sao")
	}
}

// T11: tên ngân hàng gõ tay khớp theo tên viết tắt, mã, tên đầy đủ; không dấu, không phân biệt hoa thường, khoảng trắng.
func TestTC9_KhopTenNganHangCu(t *testing.T) {
	for in, want := range map[string]string{
		"Vietcombank": "VCB", " vietcom bank ": "VCB", "vcb": "VCB", "VCB": "VCB",
		"Ngân hàng TMCP Ngoại Thương Việt Nam": "VCB", "ngan hang tmcp ngoai thuong viet nam": "VCB",
		"MB": "MB", "mbbank": "MB", "MB Bank": "MB", "agribank": "VBA", "Agri bank": "VBA",
		"Vietinbank": "ICB", "BIDV": "BIDV",
	} {
		b, ok := Match(in)
		if !ok || b.Code != want {
			t.Errorf("Match(%q) = %q, %v; muốn %s", in, b.Code, ok, want)
		}
	}
	for _, in := range []string{"", "  ", "Ngân hàng không có", "vietcom", "ngoại thương"} {
		if b, ok := Match(in); ok {
			t.Errorf("Match(%q) phải không khớp, được %s", in, b.Code)
		}
	}
}

// BIN cũ (thiết lập bank.name trước 0.10.0) vẫn chạy, nay theo Match.
func TestTC9_BINTheoDanhSach(t *testing.T) {
	if bin, ok := BIN("Ngân hàng TMCP Ngoại Thương Việt Nam"); !ok || bin != "970436" {
		t.Errorf("BIN tên đầy đủ = %q, %v", bin, ok)
	}
	if bin, ok := BIN("HSBC"); ok {
		t.Errorf("HSBC không tạo được QR, BIN phải báo không có, được %q", bin)
	}
}
