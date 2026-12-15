package catalogfile_test

import (
	"errors"
	"strings"
	"testing"

	"thuantien/internal/catalogfile"
)

func hasReason(pv *catalogfile.Preview, code, part string) bool {
	for _, e := range pv.Errors {
		if e.Code == code && strings.Contains(e.Reason, part) {
			return true
		}
	}
	return false
}

// FR-009: đổi tên một hàng trong nhóm cùng loại mà file không có hàng còn lại của nhóm thì báo lỗi,
// không để nhóm lệch tên.
func TestNhap_NhomCungLoaiSoVoiHangKhongCoTrongFile(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	f := fixture()
	f.Products = f.Products[:1] // chỉ SH-2X4-12, thiếu SH-2X4-14 cùng nhóm
	f.Units = nil
	f.Units = append(f.Units, fixture().Units[0]) // đơn vị m của SH-2X4-12 giữ nguyên
	f.Products[0].Name = "Sắt hộp đổi tên"
	_, pv := e.upload(f)
	if !hasReason(pv, "SH-2X4-12", "SH-2X4-14") {
		t.Fatalf("phải báo lệch tên với SH-2X4-14: %+v", pv.Errors)
	}
}

// FR-011: hàng trong file trùng toàn bộ thuộc tính với hàng cùng nhóm không có trong file: báo lỗi
// dòng, không để giao dịch vỡ vì ràng buộc cơ sở dữ liệu.
func TestNhap_TrungThuocTinhVoiHangKhongCoTrongFile(t *testing.T) {
	e := newEnv(t)
	e.load(fixture())
	f := fixture()
	f.Products = f.Products[:1]
	f.Units = []catalogfile.UnitRow{fixture().Units[0]}
	f.Products[0].Attributes[1].Value = "1.4mm" // giống SH-2X4-14
	id, pv := e.upload(f)
	if !hasReason(pv, "SH-2X4-12", "SH-2X4-14") {
		t.Fatalf("phải báo trùng thuộc tính với SH-2X4-14: %+v", pv.Errors)
	}
	e.confirm(id, true) // bỏ qua dòng lỗi: không vỡ
}

// Trọng lượng phải > 0 (data-model products.weight_kg): báo dòng lỗi, không vỡ khi ghi.
func TestNhap_TrongLuongKhongDuong(t *testing.T) {
	for _, w := range []string{"0", "-1"} {
		f := fixture()
		f.Products[0].WeightKg = dec(w)
		res := catalogfile.Validate(f)
		if !res.Bad["SH-2X4-12"] {
			t.Errorf("trọng lượng %s phải là dòng lỗi: %+v", w, res.Errors)
		}
	}
}

// File sai mẫu: không tạo lần nhập.
func TestNhap_FileSaiMauKhongTaoLanNhap(t *testing.T) {
	e := newEnv(t)
	_, _, err := catalogfile.Upload(e.ctx, e.tx, e.op, "x.xlsx", []byte("không phải excel"))
	var fe *catalogfile.FormatError
	if !errors.As(err, &fe) {
		t.Fatalf("phải là FormatError: %v", err)
	}
	var n int
	if err := e.tx.QueryRow(e.ctx, `SELECT count(*) FROM import_batches`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("có %d lần nhập (%v)", n, err)
	}
}

// FR-039: một hàng một loại; dòng vừa có nguyên liệu vừa là hàng đặt là dòng lỗi.
func TestNhap_CheBienKhongLaHangDat(t *testing.T) {
	f := fixture()
	for i := range f.Products {
		if f.Products[i].Code == "TON-HS-SV-4D" {
			f.Products[i].MadeToOrder = true
		}
	}
	res := catalogfile.Validate(f)
	if !res.Bad["TON-HS-SV-4D"] {
		t.Fatalf("chế biến + hàng đặt phải là dòng lỗi: %+v", res.Errors)
	}
}
