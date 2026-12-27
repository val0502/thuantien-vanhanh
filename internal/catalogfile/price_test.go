package catalogfile_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/money"
	"thuantien/internal/pricing"
)

// Giá trong mẫu nhập, xuất (specs/002-ban-hang-tai-quay contracts/mau-nhap-gia.md; FR-003, tiêu chí 1.2).

func pp(v int64) *int64 { return &v }

// priced là fixture có giá: SH-2X4-12 cây 200.000 (sàn 190.000), m 36.000; gạch cho bán dưới giá sàn.
func priced() *catalogfile.File {
	f := fixture()
	for i := range f.Products {
		switch f.Products[i].Code {
		case "SH-2X4-12":
			f.Products[i].Price, f.Products[i].Floor = pp(200000), pp(190000)
		case "GACH-8080-XO":
			f.Products[i].Price, f.Products[i].AllowBelowFloor = pp(150000), true
		}
	}
	for i := range f.Units {
		if f.Units[i].ProductCode == "SH-2X4-12" {
			f.Units[i].Price = pp(36000)
		}
	}
	f.PriceColumns = catalogfile.AllPriceColumns
	return f
}

func rawXLSX(t *testing.T, rows [][]any) []byte {
	t.Helper()
	x := excelize.NewFile()
	for r, row := range rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+1)
			if err := x.SetCellValue("Sheet1", cell, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	var b bytes.Buffer
	if err := x.Write(&b); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func priceOf(t *testing.T, e *env, code, unit string) pricing.UnitPrice {
	t.Helper()
	p, err := catalog.GetProductByCode(e.ctx, e.tx, code)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := pricing.Get(e.ctx, e.tx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range ps.Units {
		if u.UnitName == unit {
			return u
		}
	}
	t.Fatalf("%s không có đơn vị %s", code, unit)
	return pricing.UnitPrice{}
}

func show(p *int64) string {
	if p == nil {
		return "trống"
	}
	return money.Format(*p)
}

var priceHeader = []any{"Mã hàng*", "Tên hàng*", "Nhóm hàng*", "Đơn vị cơ bản*", "Đơn vị", "Đơn vị lớn", "N",
	"Giá lẻ", "Giá sàn", "Cho bán dưới giá sàn"}

// Ba cách viết 209.000 đọc như nhau; số lẻ đồng, giá âm, giá sàn > giá lẻ, dấu viết sai là lỗi dòng.
func TestGia_DocVaLoiDong(t *testing.T) {
	e := newEnv(t)
	b := rawXLSX(t, [][]any{
		priceHeader,
		{"A1", "Hàng A1", "G", "cây", "", "", "", "209.000"},
		{"A2", "Hàng A2", "G", "cây", "", "", "", "209,000", "200.000", "Có"},
		{"A3", "Hàng A3", "G", "cây", "", "", "", 209000},
		{"A3", "", "", "", "m", "cây", 6, "41.000", "40000"},
		{"B1", "Hàng B1", "G", "cây", "", "", "", "1500.5"},
		{"B2", "Hàng B2", "G", "cây", "", "", "", -5},
		{"B3", "Hàng B3", "G", "cây", "", "", "", "209.000", "210.000"},
		{"B4", "Hàng B4", "G", "cây", "", "", "", "", "", "x"},
		{"B5", "Hàng B5", "G", "cây", "", "", "", "", "", "Có"},
		{"B5", "", "", "", "m", "cây", 6, "", "", "Không"},
	})
	_, pv, err := catalogfile.Upload(e.ctx, e.tx, e.op, "Gia.xlsx", b)
	if err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{}
	for _, er := range pv.Errors {
		bad[er.Code] += er.Reason + "; "
	}
	for _, code := range []string{"A1", "A2", "A3"} {
		if bad[code] != "" {
			t.Errorf("%s không được lỗi: %s", code, bad[code])
		}
	}
	for _, code := range []string{"B1", "B2", "B3", "B4", "B5"} {
		if bad[code] == "" {
			t.Errorf("%s phải lỗi", code)
		}
	}
	if !strings.Contains(bad["B3"], "Giá sàn 210.000 lớn hơn giá lẻ 209.000") {
		t.Errorf("lời báo giá sàn: %q", bad["B3"])
	}
	if len(pv.Added) != 3 {
		t.Fatalf("thêm %d hàng, muốn 3 (A1, A2, A3)", len(pv.Added))
	}
	f, err := catalogfile.Read(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range f.Products[:3] {
		if show(p.Price) != "209.000" {
			t.Errorf("%s giá lẻ = %s, muốn 209.000", p.Code, show(p.Price))
		}
	}
	if !f.Products[1].AllowBelowFloor || show(f.Products[1].Floor) != "200.000" {
		t.Errorf("A2: %+v", f.Products[1])
	}
	if show(f.Units[0].Price) != "41.000" || show(f.Units[0].Floor) != "40.000" {
		t.Errorf("đơn vị m của A3: %+v", f.Units[0])
	}
}

// Tiêu chí 1.2: xuất rồi nhập lại không sửa gì; file xuất có đủ giá.
func TestUS1_AC2_XuatNhapLai0Sua(t *testing.T) {
	e := newEnv(t)
	e.load(priced())
	if u := priceOf(t, e, "SH-2X4-12", "m"); show(u.Price) != "36.000" {
		t.Fatalf("giá m sau khi nhập: %s", show(u.Price))
	}
	out := e.export()
	byCode := map[string]catalogfile.ProductRow{}
	for _, p := range out.Products {
		byCode[p.Code] = p
	}
	if p := byCode["SH-2X4-12"]; show(p.Price) != "200.000" || show(p.Floor) != "190.000" {
		t.Errorf("xuất SH-2X4-12: giá %s sàn %s", show(p.Price), show(p.Floor))
	}
	if !byCode["GACH-8080-XO"].AllowBelowFloor || byCode["SH-2X4-12"].AllowBelowFloor {
		t.Error("xuất dấu cho bán dưới giá sàn sai")
	}
	id, pv := e.upload(out)
	if len(pv.Added) != 0 || len(pv.Updated) != 0 || len(pv.Errors) != 0 {
		t.Fatalf("nhập lại: thêm %d, sửa %+v, lỗi %+v", len(pv.Added), pv.Updated, pv.Errors)
	}
	if res := e.confirm(id, false); res.Updated != 0 {
		t.Errorf("sửa %d hàng", res.Updated)
	}
}

// File cũ không có cột giá: nhập được, không đổi giá đang có.
func TestGia_FileKhongCoCotGiaGiuGia(t *testing.T) {
	e := newEnv(t)
	e.load(priced())
	f := e.export()
	f.PriceColumns = catalogfile.PriceColumns{}
	var buf bytes.Buffer
	if err := catalogfile.Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	head, _ := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	rows, _ := head.GetRows(head.GetSheetList()[0])
	if strings.Contains(strings.Join(rows[0], "|"), "Giá lẻ") {
		t.Fatal("ghi file không cột giá vẫn có cột Giá lẻ")
	}
	id, pv, err := catalogfile.Upload(e.ctx, e.tx, e.op, "Cu.xlsx", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Updated) != 0 {
		t.Fatalf("file không cột giá mà sửa: %+v", pv.Updated)
	}
	e.confirm(id, false)
	if u := priceOf(t, e, "SH-2X4-12", "cây"); show(u.Price) != "200.000" || show(u.Floor) != "190.000" {
		t.Errorf("giá bị đổi: %s / %s", show(u.Price), show(u.Floor))
	}
}

// Xem trước liệt kê thay đổi giá; xác nhận thì ghi giá, nhật ký kèm lần nhập; ô trống là xóa giá.
func TestGia_XemTruocVaGhi(t *testing.T) {
	e := newEnv(t)
	e.load(priced())
	f := priced()
	f.Products[0].Price = pp(209000) // SH-2X4-12 (fixture: hàng đầu)
	for i := range f.Units {
		if f.Units[i].ProductCode == "SH-2X4-12" {
			f.Units[i].Price = nil
		}
	}
	id, pv := e.upload(f)
	if len(pv.Updated) != 1 || pv.Updated[0].Code != "SH-2X4-12" {
		t.Fatalf("sửa: %+v", pv.Updated)
	}
	got := map[string]string{}
	for _, ch := range pv.Updated[0].Changes {
		got[ch.Label] = ch.Old + " → " + ch.New
	}
	if got["Giá lẻ (cây)"] != "200.000 → 209.000" || got["Giá lẻ (m)"] != "36.000 → " || len(got) != 2 {
		t.Errorf("thay đổi: %v", got)
	}
	e.confirm(id, false)
	if u := priceOf(t, e, "SH-2X4-12", "cây"); show(u.Price) != "209.000" || show(u.Floor) != "190.000" {
		t.Errorf("cây: %s / %s", show(u.Price), show(u.Floor))
	}
	if u := priceOf(t, e, "SH-2X4-12", "m"); u.Price != nil {
		t.Errorf("m phải bị xóa giá: %s", show(u.Price))
	}
	p, _ := catalog.GetProductByCode(e.ctx, e.tx, "SH-2X4-12")
	rows, err := audit.List(e.ctx, e.tx, audit.ProductUnitPrice, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	last := rows[len(rows)-2:]
	for _, r := range last {
		if r.ImportBatchID == nil || *r.ImportBatchID != id {
			t.Errorf("nhật ký %s không gắn lần nhập %d", r.Field, id)
		}
	}
	if prows, _ := audit.List(e.ctx, e.tx, audit.Product, p.ID); len(prows) != 1 {
		t.Errorf("sửa giá không được ghi thành sửa trường hàng: %d dòng nhật ký hàng", len(prows))
	}
}

// Không có quyền sửa giá: xác nhận file có đổi giá bị từ chối cả file, không ghi gì.
func TestGia_KhongQuyenSuaGiaTuChoiCaFile(t *testing.T) {
	e := newEnv(t)
	e.load(priced())
	staff, err := auth.CreateUser(e.ctx, e.tx, "nv_nhap", "mat-khau-dai-du-2", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	f := priced()
	f.Products[0].Price = pp(250000)
	f.Products[0].WeightKg = dec("6")
	id, pv := e.upload(f)
	if !pv.PriceChanges {
		t.Error("xem trước phải báo file có đổi giá")
	}
	_, err = catalogfile.Confirm(e.ctx, e.tx, catalog.Op{ActorID: staff.ID}, id, catalog.ImportOptions{})
	var fe *auth.ForbiddenError
	if !errors.As(err, &fe) || fe.Perm != auth.PermEditPrice {
		t.Fatalf("lỗi = %v, muốn không có quyền sửa giá", err)
	}
	if u := priceOf(t, e, "SH-2X4-12", "cây"); show(u.Price) != "200.000" {
		t.Errorf("giá bị đổi: %s", show(u.Price))
	}
	p, _ := catalog.GetProductByCode(e.ctx, e.tx, "SH-2X4-12")
	if p.WeightKg.Cmp(dec("5.94")) != 0 {
		t.Error("trường khác cũng không được ghi")
	}
	if res := e.confirm(id, false); res.Updated != 1 {
		t.Errorf("chủ xác nhận lại: sửa %d", res.Updated)
	}
}

// File mẫu để điền có ví dụ giá.
func TestMauDeDien_CoViDuGia(t *testing.T) {
	b, err := catalogfile.Template()
	if err != nil {
		t.Fatal(err)
	}
	f, err := catalogfile.Read(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, p := range f.Products {
		if p.Price != nil {
			n++
		}
	}
	if n == 0 || f.PriceColumns != catalogfile.AllPriceColumns {
		t.Errorf("mẫu để điền: %d hàng có giá, cột %+v", n, f.PriceColumns)
	}
}
