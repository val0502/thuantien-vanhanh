package sales_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/sales"
)

// Tiêu chí nghiệm thu câu chuyện 10, đơn nháp, phiếu tạm tính, thanh toán (spec.md; FR-070–FR-074;
// BH-02). Phần in tạm tính (10.3) kiểm ở internal/web/drafts_test.go.

func (f *fx) newDraft(actor *auth.User) *sales.Draft {
	f.t.Helper()
	d, err := sales.NewDraft(f.ctx, f.tx, actor, f.now)
	if err != nil {
		f.t.Fatalf("tạo nháp: %v", err)
	}
	return d
}

func (f *fx) draft(id int64) *sales.Draft {
	f.t.Helper()
	d, err := sales.GetDraft(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatalf("đọc nháp %d: %v", id, err)
	}
	return d
}

// addLine thêm hàng code, đơn vị unit, số lượng q vào nháp; trả mã số dòng mới.
func (f *fx) addLine(actor *auth.User, draftID int64, code, unit, q string) int64 {
	f.t.Helper()
	l := f.line(code, unit, q)
	id, err := sales.AddDraftLine(f.ctx, f.tx, actor, f.now, draftID, sales.DraftLineAdd{ProductID: l.ProductID, UnitID: l.UnitID, Qty: l.Qty})
	if err != nil {
		f.t.Fatalf("thêm %s vào nháp: %v", code, err)
	}
	return id
}

func (f *fx) editLine(actor *auth.User, draftID, lineID int64, e sales.DraftLineEdit) error {
	return sales.UpdateDraftLine(f.ctx, f.tx, actor, f.now, draftID, lineID, e)
}

func (f *fx) pay(actor *auth.User, draftID int64, p sales.Payment) (*sales.Order, error) {
	return sales.Pay(f.ctx, f.tx, actor, f.now, draftID, p)
}

func (f *fx) count(sql string) int {
	f.t.Helper()
	var n int
	if err := f.tx.QueryRow(f.ctx, sql).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func wantForbidden(t *testing.T, err error, what string) {
	t.Helper()
	var fe *auth.ForbiddenError
	if !errors.As(err, &fe) {
		t.Errorf("%s: muốn *auth.ForbiddenError, có %v", what, err)
	}
}

func inDrafts(t *testing.T, f *fx, id int64) bool {
	t.Helper()
	ds, err := sales.ListDrafts(f.ctx, f.tx, f.now)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.ID == id {
			return true
		}
	}
	return false
}

// 10.1: thêm SH-3X6-12 22 cây vào nháp → nháp lưu, chưa có mã BH, tổng như câu chuyện 2. (Phần "mở ở
// máy khác vẫn còn" kiểm ở pay_concurrency_test.go, ghi thật vào cơ sở dữ liệu.)
func TestUS10_AC1_ThemVaoNhap(t *testing.T) {
	f := newFx(t)
	before := f.state()
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "22")
	got := f.draft(d.ID)
	if got.Status != sales.DraftOpen || got.OrderID != nil || got.CreatedByName != "nv_ban" {
		t.Errorf("nháp = %s, đơn %v, người lập %s", got.Status, got.OrderID, got.CreatedByName)
	}
	if len(got.Lines) != 1 {
		t.Fatalf("nháp có %d dòng, muốn 1", len(got.Lines))
	}
	l := got.Lines[0]
	if l.ProductCode != "SH-3X6-12" || l.UnitName != "cây" || !ratEq(l.Qty, rat("22")) || !i64Eq(l.ListPrice, i64(209000)) ||
		l.UnitPrice != 209000 || l.Amount != 4598000 {
		t.Errorf("dòng = %+v; muốn SH-3X6-12 22 cây × 209.000 = 4.598.000", l)
	}
	if got.Totals.GoodsTotal != 4598000 || got.Totals.AmountDue != 4598000 {
		t.Errorf("tổng = %+v, muốn 4.598.000", got.Totals)
	}
	if f.state() != before {
		t.Error("nháp không được tạo đơn hay lấy mã BH")
	}
}

// 10.2: sửa số lượng, giá, giảm, thu khác, ghi chú, bỏ dòng → tổng tính lại; không ghi nhật ký.
func TestUS10_AC2_SuaNhap(t *testing.T) {
	f := newFx(t)
	f.setPrice(f.product("TON-DASV-SLP-3D"), "mét", i64(85000), nil)
	d := f.newDraft(f.staff)
	sh := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "22")
	ton := f.addLine(f.staff, d.ID, "TON-DASV-SLP-3D", "mét", "1")
	logs := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'sale_draft'`)

	if err := f.editLine(f.staff, d.ID, sh, sales.DraftLineEdit{Qty: rat("20"), Disc: i64(9000), Note: "cắt đôi"}); err != nil {
		t.Fatal(err)
	}
	if err := f.editLine(f.staff, d.ID, ton, sales.DraftLineEdit{Qty: rat("10.3")}); err != nil {
		t.Fatal(err)
	}
	got := f.draft(d.ID)
	if l := got.Lines[0]; l.Amount != 4000000 || l.UnitPrice != 200000 || !i64Eq(l.Disc, i64(9000)) || l.Note != "cắt đôi" {
		t.Errorf("dòng 1 sau sửa = %+v; muốn 20 × 200.000 = 4.000.000", l)
	}
	if got.Totals.GoodsTotal != 4875500 {
		t.Errorf("tiền hàng = %d, muốn 4.875.500", got.Totals.GoodsTotal)
	}
	if err := f.editLine(f.staff, d.ID, ton, sales.DraftLineEdit{Qty: rat("10.3"), Price: i64(80000)}); err != nil {
		t.Fatal(err)
	}
	err := sales.UpdateDraftOrder(f.ctx, f.tx, f.staff, f.now, d.ID, sales.DraftOrderEdit{OrderDiscPct: rat("5"),
		Charges: []sales.ChargeInput{{Name: "Phí giao", Amount: 50000}}, Note: "giao chiều"})
	if err != nil {
		t.Fatal(err)
	}
	got = f.draft(d.ID)
	// 4.000.000 + 824.000 = 4.824.000; giảm 5% = 241.200; + 50.000 = 4.632.800.
	tt := got.Totals
	if tt.GoodsTotal != 4824000 || tt.DiscountAmount != 241200 || tt.ChargesTotal != 50000 || tt.AmountDue != 4632800 {
		t.Errorf("tổng = %+v; muốn 4.824.000, giảm 241.200, thu khác 50.000, cần trả 4.632.800", tt)
	}
	if got.Note != "giao chiều" || !ratEq(got.OrderDiscPct, rat("5")) || len(got.Charges) != 1 {
		t.Errorf("phần đơn = %q, %v, %+v", got.Note, got.OrderDiscPct, got.Charges)
	}
	if err := sales.RemoveDraftLine(f.ctx, f.tx, f.staff, f.now, d.ID, sh); err != nil {
		t.Fatal(err)
	}
	got = f.draft(d.ID)
	// còn 824.000; giảm 5% = 41.200; + 50.000 = 832.800.
	if len(got.Lines) != 1 || got.Lines[0].ID != ton || got.Totals.AmountDue != 832800 {
		t.Errorf("sau bỏ dòng: %d dòng, cần trả %d; muốn 1 dòng, 832.800", len(got.Lines), got.Totals.AmountDue)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'sale_draft'`); n != logs {
		t.Errorf("sửa nháp ghi %d dòng nhật ký, muốn 0", n-logs)
	}

	// Số sai bị từ chối ngay, nháp giữ giá trị cũ.
	for name, e := range map[string]sales.DraftLineEdit{
		"số lượng 0":        {Qty: rat("0")},
		"4 chữ số lẻ":       {Qty: rat("1.2345")},
		"giá âm":            {Qty: rat("1"), Price: i64(-1)},
		"giảm lớn hơn giá":  {Qty: rat("1"), Disc: i64(85001)},
		"giá và giảm":       {Qty: rat("1"), Price: i64(1), Disc: i64(1)},
		"giảm quá 100%":     {Qty: rat("1"), DiscPct: rat("101")},
		"không có số lượng": {},
	} {
		wantInputErr(t, f.editLine(f.staff, d.ID, ton, e), name)
	}
	err = sales.UpdateDraftOrder(f.ctx, f.tx, f.staff, f.now, d.ID, sales.DraftOrderEdit{OrderDisc: i64(824001)})
	wantInputErr(t, err, "giảm đơn lớn hơn tiền hàng")
	err = sales.UpdateDraftOrder(f.ctx, f.tx, f.staff, f.now, d.ID, sales.DraftOrderEdit{Charges: []sales.ChargeInput{{Name: " ", Amount: 1}}})
	wantInputErr(t, err, "thu khác không tên")
	if g := f.draft(d.ID); g.Totals.AmountDue != 832800 || !ratEq(g.Lines[0].Qty, rat("10.3")) || g.Note != "giao chiều" {
		t.Errorf("bị từ chối mà nháp vẫn đổi: %+v", g.Totals)
	}
	if _, err := sales.AddDraftLine(f.ctx, f.tx, f.staff, f.now, d.ID, sales.DraftLineAdd{ProductID: f.product("SH-3X6-12").ID, Qty: rat("-1")}); err == nil {
		t.Error("thêm số lượng âm phải bị từ chối")
	} else {
		wantInputErr(t, err, "thêm số lượng âm")
	}
	if err := f.editLine(f.staff, d.ID, 987654321, sales.DraftLineEdit{Qty: rat("1")}); !errors.Is(err, sales.ErrDraftLineNotFound) {
		t.Errorf("sửa dòng không có: %v, muốn ErrDraftLineNotFound", err)
	}
}

// 10.2 (hàng chưa có giá lẻ): thêm được, dòng báo phải nhập giá bán; nhập giá thì tính tiền.
func TestUS10_AC2_HangChuaCoGia(t *testing.T) {
	f := newFx(t)
	p := f.product("SH-3X6-12")
	f.setPrice(p, "cây", nil, nil)
	d := f.newDraft(f.staff)
	ln := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2")
	got := f.draft(d.ID)
	if l := got.Lines[0]; l.ListPrice != nil || l.Amount != 0 || !strings.Contains(l.Problem, "giá bán") {
		t.Errorf("dòng chưa có giá = %+v; muốn báo phải nhập giá bán", l)
	}
	if got.Totals.Problem == "" {
		t.Error("tổng nháp phải báo còn dòng chưa có giá")
	}
	if err := f.editLine(f.staff, d.ID, ln, sales.DraftLineEdit{Qty: rat("2"), Price: i64(150000)}); err != nil {
		t.Fatal(err)
	}
	if g := f.draft(d.ID); g.Lines[0].Amount != 300000 || g.Lines[0].Problem != "" || g.Totals.Problem != "" {
		t.Errorf("sau nhập giá: %+v, %q", g.Lines[0], g.Totals.Problem)
	}
}

// 10.4: một người mở hai nháp; danh sách nháp có người lập, lúc lập, lúc sửa, tổng.
func TestUS10_AC4_NhieuNhap(t *testing.T) {
	f := newFx(t)
	start := f.now
	a := f.newDraft(f.staff)
	f.now = start.Add(time.Minute)
	b := f.newDraft(f.staff)
	f.now = start.Add(10 * time.Minute)
	f.addLine(f.staff, a.ID, "SH-3X6-12", "cây", "1")
	ds, err := sales.ListDrafts(f.ctx, f.tx, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 || ds[0].ID != a.ID || ds[1].ID != b.ID {
		t.Fatalf("danh sách nháp = %+v; muốn 2 nháp, sửa gần nhất trước", ds)
	}
	if da := ds[0]; da.CreatedByName != "nv_ban" || !da.CreatedAt.Equal(start) || !da.UpdatedAt.Equal(start.Add(10*time.Minute)) ||
		da.Totals.AmountDue != 209000 {
		t.Errorf("nháp a = người %s, lập %v, sửa %v, tổng %d", da.CreatedByName, da.CreatedAt, da.UpdatedAt, da.Totals.AmountDue)
	}
	if db := ds[1]; db.Totals.AmountDue != 0 || !db.UpdatedAt.Equal(start.Add(time.Minute)) {
		t.Errorf("nháp b = %+v", db)
	}
}

// 10.5: chủ đổi giá lẻ sau khi thêm → nháp giữ giá cũ, hóa đơn ghi giá của nháp.
func TestUS10_AC5_GiuGiaLucThem(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2")
	f.setPrice(f.product("SH-3X6-12"), "cây", i64(250000), nil)
	if l := f.draft(d.ID).Lines[0]; !i64Eq(l.ListPrice, i64(209000)) || l.Amount != 418000 {
		t.Errorf("dòng nháp sau đổi giá = giá lẻ %v, thành tiền %d; muốn 209.000, 418.000", l.ListPrice, l.Amount)
	}
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 418000})
	if err != nil {
		t.Fatal(err)
	}
	if l := f.get(o.ID).Lines[0]; !i64Eq(l.ListPrice, i64(209000)) || l.UnitPrice != 209000 || l.Amount != 418000 {
		t.Errorf("hóa đơn ghi giá lẻ %v, giá bán %d; muốn 209.000 của nháp", l.ListPrice, l.UnitPrice)
	}
}

// 10.6: thanh toán ra hóa đơn BH đúng dòng, giá, giảm; nháp ra khỏi danh sách; thanh toán lần hai trả
// lại đúng hóa đơn đó.
func TestUS10_AC6_ThanhToan(t *testing.T) {
	f := newFx(t)
	f.setPrice(f.product("TON-DASV-SLP-3D"), "mét", i64(85000), nil)
	d := f.newDraft(f.staff)
	sh := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "22")
	f.addLine(f.staff, d.ID, "TON-DASV-SLP-3D", "mét", "10.3")
	if err := f.editLine(f.staff, d.ID, sh, sales.DraftLineEdit{Qty: rat("22"), DiscPct: rat("5"), Note: "hàng mới"}); err != nil {
		t.Fatal(err)
	}
	if err := sales.UpdateDraftOrder(f.ctx, f.tx, f.staff, f.now, d.ID, sales.DraftOrderEdit{OrderDisc: i64(10000),
		Charges: []sales.ChargeInput{{Name: "Phí giao", Amount: 50000}}, Note: "giao chiều"}); err != nil {
		t.Fatal(err)
	}
	// Trả thiếu (còn nợ): từ 003 khách lẻ không được nợ, nên nháp có khách (anh Dũng duyệt 24/12/2026).
	if err := f.setCust(d.ID, f.cust("Chủ nhà A", false).ID); err != nil {
		t.Fatal(err)
	}
	want := f.draft(d.ID).Totals
	f.now = f.now.Add(time.Hour)
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 1000000, Transfer: 500000})
	if err != nil {
		t.Fatal(err)
	}
	got := f.get(o.ID)
	if got.Code != "BH000001" || got.Seller != "nv_ban" || !got.CreatedAt.Equal(f.now) || len(got.Lines) != 2 {
		t.Fatalf("hóa đơn = %s, người bán %s, lúc %v, %d dòng", got.Code, got.Seller, got.CreatedAt, len(got.Lines))
	}
	if l := got.Lines[0]; l.ProductCode != "SH-3X6-12" || !ratEq(l.DiscountPct, rat("5")) || l.UnitPrice != 198550 || l.Note != "hàng mới" {
		t.Errorf("dòng 1 = %+v", l)
	}
	if got.GoodsTotal != want.GoodsTotal || got.DiscountAmount != 10000 || got.ChargesTotal != 50000 || got.AmountDue != want.AmountDue ||
		got.Note != "giao chiều" {
		t.Errorf("hóa đơn = %d/%d/%d/%d %q; nháp = %+v", got.GoodsTotal, got.DiscountAmount, got.ChargesTotal, got.AmountDue, got.Note, want)
	}
	if got.PaidCash != 1000000 || got.PaidTransfer != 500000 || got.Debt != got.AmountDue-1500000 {
		t.Errorf("khoản trả = %d + %d, nợ %d", got.PaidCash, got.PaidTransfer, got.Debt)
	}
	if inDrafts(t, f, d.ID) {
		t.Error("nháp đã thanh toán vẫn trong danh sách nháp")
	}
	if g := f.draft(d.ID); g.Status != sales.DraftPaid || g.OrderID == nil || *g.OrderID != o.ID {
		t.Errorf("nháp sau thanh toán = %s, đơn %v", g.Status, g.OrderID)
	}

	again, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 1})
	if err != nil || again.ID != o.ID {
		t.Errorf("thanh toán lần hai = %v, %v; muốn đúng hóa đơn %d", again, err, o.ID)
	}
	if n := f.count(`SELECT count(*) FROM sale_orders`); n != 1 {
		t.Errorf("%d hóa đơn, muốn 1", n)
	}
	if again != nil && again.PaidCash != 1000000 {
		t.Errorf("thanh toán lần hai đổi khoản trả: %d", again.PaidCash)
	}
	// Nháp đã thanh toán không sửa được.
	wantInputErr(t, f.editLine(f.staff, d.ID, sh, sales.DraftLineEdit{Qty: rat("1")}), "sửa nháp đã thanh toán")
	wantInputErr(t, sales.DeleteDraft(f.ctx, f.tx, f.staff, f.now, d.ID), "xóa nháp đã thanh toán")

	// Nháp không có dòng: không thanh toán được.
	e := f.newDraft(f.staff)
	_, err = f.pay(f.staff, e.ID, sales.Payment{})
	wantInputErr(t, err, "nháp trống")
}

// 10.7: dòng dưới giá sàn hiện tại, nhân viên thanh toán bị từ chối, nháp giữ nguyên.
func TestUS10_AC7_DuoiGiaSanLucThanhToan(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	ln := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2")
	if err := f.editLine(f.staff, d.ID, ln, sales.DraftLineEdit{Qty: rat("2"), Price: i64(199000)}); err != nil {
		t.Fatal(err)
	}
	f.setPrice(f.product("SH-3X6-12"), "cây", i64(209000), i64(200000)) // giá sàn đặt sau khi thêm
	before := f.state()
	_, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 398000})
	wantBelowFloor(t, err, "SH-3X6-12", "199.000", "200.000")
	if f.state() != before {
		t.Error("bị từ chối mà vẫn tạo hóa đơn")
	}
	if g := f.draft(d.ID); g.Status != sales.DraftOpen || len(g.Lines) != 1 || g.Lines[0].Price == nil || *g.Lines[0].Price != 199000 {
		t.Errorf("nháp sau khi bị từ chối = %+v", g)
	}
	o, err := f.pay(f.owner, d.ID, sales.Payment{Cash: 398000})
	if err != nil {
		t.Fatalf("chủ thanh toán: %v", err)
	}
	if l := f.get(o.ID).Lines[0]; !l.BelowFloor || !i64Eq(l.FloorPrice, i64(200000)) {
		t.Errorf("hóa đơn chép giá sàn hiện tại: %+v", l)
	}
}

// 10.8: hàng ngừng kinh doanh, đã xóa sau khi thêm → không thanh toán được, lời báo nêu dòng.
func TestUS10_AC8_HangNgungHoacXoa(t *testing.T) {
	for _, tc := range []struct {
		name string
		do   func(f *fx, p *catalog.Product) error
		want string
	}{
		{"ngung", func(f *fx, p *catalog.Product) error {
			_, err := catalog.Discontinue(f.ctx, f.tx, catalog.Op{ActorID: f.owner.ID}, p.ID, true)
			return err
		}, "ngừng kinh doanh"},
		{"xoa", func(f *fx, p *catalog.Product) error {
			return catalog.DeleteProduct(f.ctx, f.tx, catalog.Op{ActorID: f.owner.ID}, p.ID)
		}, "không còn hàng"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFx(t)
			f.setPrice(f.product("TON-DASV-SLP-3D"), "mét", i64(85000), nil)
			d := f.newDraft(f.staff)
			f.addLine(f.staff, d.ID, "TON-DASV-SLP-3D", "mét", "1")
			f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
			if err := tc.do(f, f.product("SH-3X6-12")); err != nil {
				t.Fatal(err)
			}
			if l := f.draft(d.ID).Lines[1]; !strings.Contains(l.Problem, tc.want) {
				t.Errorf("dòng nháp phải báo %q: %+v", tc.want, l)
			}
			before := f.state()
			_, err := f.pay(f.owner, d.ID, sales.Payment{})
			wantInputErr(t, err, "thanh toán")
			if err == nil || !strings.Contains(err.Error(), "Dòng 2") || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("lời báo = %v; muốn nêu Dòng 2, %q", err, tc.want)
			}
			if f.state() != before || f.draft(d.ID).Status != sales.DraftOpen {
				t.Error("bị từ chối mà vẫn tạo hóa đơn hoặc đổi nháp")
			}
		})
	}
}

// 10.9: nhân viên xóa nháp mình, không xóa, không sửa nháp người khác; chủ xóa, sửa mọi nháp.
func TestUS10_AC9_XoaNhap(t *testing.T) {
	f := newFx(t)
	mine := f.newDraft(f.staff)
	f.addLine(f.staff, mine.ID, "SH-3X6-12", "cây", "1")
	if err := sales.DeleteDraft(f.ctx, f.tx, f.staff, f.now, mine.ID); err != nil {
		t.Fatalf("nhân viên xóa nháp mình: %v", err)
	}
	if _, err := sales.GetDraft(f.ctx, f.tx, mine.ID); !errors.Is(err, sales.ErrDraftNotFound) {
		t.Errorf("nháp đã xóa: %v, muốn ErrDraftNotFound", err)
	}
	if inDrafts(t, f, mine.ID) {
		t.Error("nháp đã xóa vẫn trong danh sách")
	}
	entries, err := audit.List(f.ctx, f.tx, audit.SaleDraft, mine.ID)
	if err != nil || len(entries) != 1 || entries[0].Action != audit.Delete {
		t.Errorf("nhật ký xóa nháp: %+v, %v", entries, err)
	}

	owners := f.newDraft(f.owner)
	ol := f.addLine(f.owner, owners.ID, "SH-3X6-12", "cây", "1")
	wantForbidden(t, sales.DeleteDraft(f.ctx, f.tx, f.staff, f.now, owners.ID), "nhân viên xóa nháp của chủ")
	wantForbidden(t, f.editLine(f.staff, owners.ID, ol, sales.DraftLineEdit{Qty: rat("5")}), "nhân viên sửa dòng nháp của chủ")
	_, err = sales.AddDraftLine(f.ctx, f.tx, f.staff, f.now, owners.ID, sales.DraftLineAdd{ProductID: f.product("SH-3X6-12").ID, Qty: rat("1")})
	wantForbidden(t, err, "nhân viên thêm dòng vào nháp của chủ")
	wantForbidden(t, sales.RemoveDraftLine(f.ctx, f.tx, f.staff, f.now, owners.ID, ol), "nhân viên bỏ dòng nháp của chủ")
	wantForbidden(t, sales.UpdateDraftOrder(f.ctx, f.tx, f.staff, f.now, owners.ID, sales.DraftOrderEdit{Note: "x"}), "nhân viên sửa phần đơn")
	_, err = f.pay(f.staff, owners.ID, sales.Payment{})
	wantForbidden(t, err, "nhân viên thanh toán nháp của chủ")
	if g := f.draft(owners.ID); g.Status != sales.DraftOpen || !ratEq(g.Lines[0].Qty, rat("1")) {
		t.Errorf("bị từ chối mà nháp vẫn đổi: %+v", g)
	}

	staffs := f.newDraft(f.staff)
	sl := f.addLine(f.staff, staffs.ID, "SH-3X6-12", "cây", "1")
	if err := f.editLine(f.owner, staffs.ID, sl, sales.DraftLineEdit{Qty: rat("3")}); err != nil {
		t.Errorf("chủ sửa nháp nhân viên: %v", err)
	}
	if err := sales.DeleteDraft(f.ctx, f.tx, f.owner, f.now, staffs.ID); err != nil {
		t.Errorf("chủ xóa nháp nhân viên: %v", err)
	}
	if err := sales.DeleteDraft(f.ctx, f.tx, f.owner, f.now, staffs.ID); !errors.Is(err, sales.ErrDraftNotFound) {
		t.Errorf("xóa lần hai: %v, muốn ErrDraftNotFound", err)
	}
}
