package sales_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// Tiêu chí nghiệm thu câu chuyện 3 phía máy chủ: thanh toán có bước xem trước (specs/003-khach-hang; FR-104,
// FR-105; research R5, R6). SH-3X6-12 giá lẻ 209.000 đ/cây.

const khachLeNo = "Khách lẻ không được nợ: chọn khách, hoặc thu đủ tiền"

func (f *fx) preview(actor *auth.User, draftID int64, p sales.Payment) *sales.PayPreview {
	f.t.Helper()
	pv, err := sales.PreviewPay(f.ctx, f.tx, actor, f.now, draftID, p)
	if err != nil {
		f.t.Fatalf("xem trước nháp %d: %v", draftID, err)
	}
	return pv
}

func TestKH3_1_XemTruocDungSoVaKhongLuu(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", false)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2") // 418.000
	f.setCust(d.ID, a.ID)
	orders := f.count(`SELECT count(*) FROM sale_orders`)
	pv := f.preview(f.staff, d.ID, sales.Payment{Cash: 500000})
	o := pv.Order
	if o.AmountDue != 418000 || o.PaidCash != 418000 || o.ChangeGiven != 82000 || o.Debt != 0 || o.CashGiven != 500000 {
		t.Errorf("xem trước tiền mặt: cần trả %d, tiền mặt %d, thối %d, nợ %d", o.AmountDue, o.PaidCash, o.ChangeGiven, o.Debt)
	}
	if len(o.Lines) != 1 || o.Lines[0].Amount != 418000 || o.Customer == nil || o.Customer.Code != a.Code {
		t.Errorf("xem trước dòng, khách: %+v / %+v", o.Lines, o.Customer)
	}
	if pv.Blocked != "" || pv.Revision != f.draft(d.ID).Revision {
		t.Errorf("chặn %q, revision %d", pv.Blocked, pv.Revision)
	}
	// Không ghi hóa đơn, phiếu, nhật ký đơn nào; nháp vẫn đang soạn.
	if n := f.count(`SELECT count(*) FROM sale_orders`); n != orders {
		t.Errorf("xem trước ghi %d hóa đơn", n-orders)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'sale_order'`); n != 0 {
		t.Errorf("xem trước ghi %d dòng nhật ký đơn", n)
	}
	if got := f.draft(d.ID); got.Status != sales.DraftOpen || got.OrderID != nil {
		t.Errorf("nháp sau xem trước: %s, %v", got.Status, got.OrderID)
	}
	// Bán nợ có khách: xem được, còn nợ đúng.
	pv = f.preview(f.staff, d.ID, sales.Payment{Cash: 100000, Transfer: 18000})
	if pv.Order.Debt != 300000 || pv.Blocked != "" {
		t.Errorf("nợ %d, chặn %q; muốn 300000, không chặn", pv.Order.Debt, pv.Blocked)
	}
	// Lỗi dữ liệu (chuyển khoản quá số cần trả) báo như lúc thanh toán.
	_, err := sales.PreviewPay(f.ctx, f.tx, f.staff, f.now, d.ID, sales.Payment{Transfer: 500000})
	wantInputErr(t, err, "chuyển khoản quá")
}

func TestKH3_2_SoTienQR(t *testing.T) {
	f := newFx(t)
	a := f.cust("Chủ nhà A", false)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "2")
	f.setCust(d.ID, a.ID)
	for _, tc := range []struct {
		p    sales.Payment
		want int64
	}{
		{sales.Payment{Transfer: 418000}, 418000},               // chuyển khoản đủ
		{sales.Payment{Cash: 200000, Transfer: 100000}, 100000}, // có chuyển khoản: QR theo số chuyển khoản
		{sales.Payment{Cash: 18000}, 400000},                    // không chuyển khoản, còn nợ: QR theo số nợ
		{sales.Payment{}, 418000},                               // bán nợ cả đơn
		{sales.Payment{Cash: 500000}, 0},                        // trả đủ tiền mặt: không QR
	} {
		if pv := f.preview(f.staff, d.ID, tc.p); pv.QRAmount != tc.want {
			t.Errorf("%+v: QR %d, muốn %d", tc.p, pv.QRAmount, tc.want)
		}
	}
}

func TestKH3_3_GiuMaHoaDon(t *testing.T) {
	f := newFx(t)
	a := f.newDraft(f.staff)
	f.addLine(f.staff, a.ID, "SH-3X6-12", "cây", "1")
	b := f.newDraft(f.staff)
	f.addLine(f.staff, b.ID, "SH-3X6-12", "cây", "1")
	before := f.state()[1]
	pa := f.preview(f.staff, a.ID, sales.Payment{Cash: 209000})
	want := bh(before + 1)
	if pa.Order.Code != want || f.draft(a.ID).ReservedCode != want {
		t.Errorf("lần đầu: mã %s, nháp giữ %q; muốn %s", pa.Order.Code, f.draft(a.ID).ReservedCode, want)
	}
	// Xem lại (Hủy rồi F9): cùng mã, không lấy thêm số.
	if again := f.preview(f.staff, a.ID, sales.Payment{Cash: 300000}); again.Order.Code != want {
		t.Errorf("xem lại: %s, muốn %s", again.Order.Code, want)
	}
	// Nháp khác xem sau: số kế tiếp.
	if pb := f.preview(f.staff, b.ID, sales.Payment{Cash: 209000}); pb.Order.Code != bh(before+2) {
		t.Errorf("nháp thứ hai: %s", pb.Order.Code)
	}
	// Thanh toán: hóa đơn mang đúng mã đã giữ, kể cả khi nháp B thanh toán trước.
	ob, err := f.pay(f.staff, b.ID, sales.Payment{Cash: 209000})
	if err != nil || ob.Code != bh(before+2) {
		t.Errorf("B: %v, %v", ob, err)
	}
	oa, err := f.pay(f.staff, a.ID, sales.Payment{Cash: 209000})
	if err != nil || oa.Code != want {
		t.Errorf("A: %v, %v; muốn mã %s", oa, err, want)
	}
	// Nháp chưa xem trước (gọi Pay thẳng): mã mới như 0.2.0.
	c := f.newDraft(f.staff)
	f.addLine(f.staff, c.ID, "SH-3X6-12", "cây", "1")
	if oc, err := f.pay(f.staff, c.ID, sales.Payment{Cash: 209000}); err != nil || oc.Code != bh(before+3) {
		t.Errorf("không xem trước: %v, %v", oc, err)
	}
}

func TestKH3_6_KhachLeKhongDuocNo(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	for _, p := range []sales.Payment{{}, {Cash: 208999}, {Cash: 100000, Transfer: 100000}} {
		pv := f.preview(f.staff, d.ID, p)
		if pv.Blocked != khachLeNo || pv.Order.Debt == 0 {
			t.Errorf("%+v: chặn %q, nợ %d", p, pv.Blocked, pv.Order.Debt)
		}
		before := f.state()
		_, err := f.pay(f.staff, d.ID, p)
		wantInputErr(t, err, "khách lẻ nợ")
		if err == nil || err.Error() != khachLeNo {
			t.Errorf("%+v: thanh toán: %v", p, err)
		}
		if f.state() != before {
			t.Errorf("%+v: bị từ chối mà vẫn ghi", p)
		}
	}
	// Trả đủ: được; nháp khác chọn khách: bán nợ được.
	if pv := f.preview(f.staff, d.ID, sales.Payment{Cash: 209000}); pv.Blocked != "" {
		t.Errorf("trả đủ vẫn chặn: %q", pv.Blocked)
	}
	a := f.cust("Chủ nhà A", false)
	d2 := f.newDraft(f.staff)
	f.addLine(f.staff, d2.ID, "SH-3X6-12", "cây", "1")
	f.setCust(d2.ID, a.ID)
	if o, err := f.pay(f.staff, d2.ID, sales.Payment{}); err != nil || o.Debt != 209000 {
		t.Errorf("có khách bán nợ: %v, %v", o, err)
	}
	// Có khách rồi bỏ khách: lại bị chặn.
	d3 := f.newDraft(f.staff)
	f.addLine(f.staff, d3.ID, "SH-3X6-12", "cây", "1")
	f.setCust(d3.ID, a.ID)
	f.setCust(d3.ID, 0)
	if _, err := f.pay(f.staff, d3.ID, sales.Payment{}); err == nil || err.Error() != khachLeNo {
		t.Errorf("bỏ khách rồi bán nợ: %v", err)
	}
}

func TestKH3_7_MaCuaNhapDaXoaKhongDungLai(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	kept := f.preview(f.staff, d.ID, sales.Payment{Cash: 209000}).Order.Code
	if err := sales.DeleteDraft(f.ctx, f.tx, f.staff, f.now, d.ID); err != nil {
		t.Fatal(err)
	}
	d2 := f.newDraft(f.staff)
	f.addLine(f.staff, d2.ID, "SH-3X6-12", "cây", "1")
	o, err := f.pay(f.staff, d2.ID, sales.Payment{Cash: 209000})
	if err != nil {
		t.Fatal(err)
	}
	if o.Code == kept {
		t.Errorf("mã %s của nháp đã xóa bị dùng lại", kept)
	}
}

func TestKH3_8_NhapDoiGiuaChung(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	ln := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	pv := f.preview(f.staff, d.ID, sales.Payment{Cash: 209000})
	// Người khác (chủ) sửa nháp trong lúc khung xem trước đang mở.
	if err := f.editLine(f.owner, d.ID, ln, sales.DraftLineEdit{Qty: rat("2")}); err != nil {
		t.Fatal(err)
	}
	before := f.state()
	rev := pv.Revision
	_, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 209000, Revision: &rev})
	if !errors.Is(err, sales.ErrDraftChanged) || err.Error() != "Nháp vừa đổi, xem lại" {
		t.Errorf("revision cũ: %v, muốn ErrDraftChanged", err)
	}
	if f.state() != before {
		t.Error("nháp đổi mà vẫn lưu")
	}
	// Xem lại theo số mới rồi Hoàn thành: được, hóa đơn theo số mới.
	pv2 := f.preview(f.staff, d.ID, sales.Payment{Cash: 418000})
	if pv2.Order.AmountDue != 418000 || pv2.Order.Code != pv.Order.Code {
		t.Errorf("xem lại: cần trả %d, mã %s", pv2.Order.AmountDue, pv2.Order.Code)
	}
	rev2 := pv2.Revision
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 418000, Revision: &rev2})
	if err != nil || o.AmountDue != 418000 || o.Code != pv.Order.Code {
		t.Errorf("Hoàn thành sau xem lại: %v, %v", o, err)
	}
	// Bấm Hoàn thành lần nữa (revision cũ) trên nháp đã thanh toán: trả hóa đơn đã có, không báo đổi.
	again, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 418000, Revision: &rev})
	if err != nil || again.ID != o.ID {
		t.Errorf("bấm lại: %v, %v", again, err)
	}
	// Xem trước nháp đã thanh toán: trả hóa đơn đã có.
	if pv3 := f.preview(f.staff, d.ID, sales.Payment{}); pv3.PaidOrderID != o.ID {
		t.Errorf("xem trước nháp đã thanh toán: %+v", pv3)
	}
}

// Trường hợp biên: lỗi giá sàn hiện ở xem trước như lúc thanh toán, mã vẫn giữ; xem trước cần quyền như sửa nháp.
func TestKH3_XemTruocLoiVaQuyen(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	ln := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	f.setPrice(f.product("SH-3X6-12"), "cây", i64(209000), i64(200000))
	if err := f.editLine(f.staff, d.ID, ln, sales.DraftLineEdit{Qty: rat("1"), Price: i64(150000)}); err != nil {
		t.Fatal(err)
	}
	_, err := sales.PreviewPay(f.ctx, f.tx, f.staff, f.now, d.ID, sales.Payment{Cash: 150000})
	var bf *sales.BelowFloorError
	if !errors.As(err, &bf) {
		t.Errorf("dưới giá sàn: %v, muốn BelowFloorError", err)
	}
	if f.draft(d.ID).ReservedCode == "" {
		t.Error("lỗi giá sàn làm mất mã đã giữ")
	}
	other, err := auth.CreateUser(f.ctx, f.tx, "nv_khac", "mat-khau-dai-3", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	_, err = sales.PreviewPay(f.ctx, f.tx, other, f.now, d.ID, sales.Payment{Cash: 150000})
	wantForbidden(t, err, "nhân viên khác xem trước nháp")
}

// Trường hợp biên: hai máy xem trước cùng nháp cùng lúc chỉ giữ một mã (schema riêng, giao dịch thật).
func TestKH3_XemTruocCungLucMotMa(t *testing.T) {
	pool, staff, pid := isolatedSale(t)
	ctx := context.Background()
	now := time.Now()
	d, err := sales.NewDraft(ctx, pool, staff, now)
	if err != nil {
		t.Fatal(err)
	}
	line, err := sales.AddDraftLine(ctx, pool, staff, now, d.ID, sales.DraftLineAdd{ProductID: pid, Qty: units.MustDecimal("1")})
	if err != nil {
		t.Fatal(err)
	}
	price := int64(500000)
	if err := sales.UpdateDraftLine(ctx, pool, staff, now, d.ID, line, sales.DraftLineEdit{Qty: units.MustDecimal("1"), Price: &price}); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	got := make([]string, 4)
	start := make(chan struct{})
	for i := range got {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			pv, err := sales.PreviewPay(ctx, pool, staff, now, d.ID, sales.Payment{Cash: 500000})
			if err != nil {
				t.Errorf("lần %d: %v", i, err)
				return
			}
			got[i] = pv.Order.Code
		}(i)
	}
	close(start)
	wg.Wait()
	var last int64
	if err := pool.QueryRow(ctx, `SELECT last FROM doc_counters WHERE prefix = 'BH'`).Scan(&last); err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if got[i] != got[0] {
			t.Fatalf("xem trước cùng lúc ra mã khác nhau: %v", got)
		}
	}
	if last != 1 || got[0] != "BH000001" {
		t.Errorf("bộ đếm BH = %d, mã %s; muốn chỉ dùng một số (BH000001)", last, got[0])
	}
}

func bh(n int64) string { return fmt.Sprintf("BH%06d", n) }

// 3.10 (quyết định 21): Hoàn thành gửi kèm ngày bán và số khách cần trả đã hiện; khác lúc lưu thì nháp vừa đổi.
func TestKH3_10_NgayBanVaSoCanTraKhacKhung(t *testing.T) {
	f := newFx(t)
	ict := time.FixedZone("ICT", 7*3600)
	f.now = time.Date(2026, 12, 18, 23, 59, 50, 0, ict)
	d := f.newDraft(f.staff)
	ln := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	if err := f.editLine(f.staff, d.ID, ln, sales.DraftLineEdit{Qty: rat("1"), Price: i64(209450)}); err != nil {
		t.Fatal(err)
	}
	pv := f.preview(f.staff, d.ID, sales.Payment{Cash: 210000})
	if pv.Day != "2026-12-18" {
		t.Fatalf("PayPreview.Day %q, muốn 2026-12-18", pv.Day)
	}
	shown := func(pv *sales.PayPreview) sales.Payment {
		rev, due := pv.Revision, pv.Order.AmountDue
		return sales.Payment{Cash: 210000, Revision: &rev, Day: pv.Day, AmountDue: &due}
	}
	// Qua nửa đêm: khung ghi 18/12, lưu sẽ là 19/12.
	f.now = time.Date(2026, 12, 19, 0, 0, 5, 0, ict)
	before := f.state()
	if _, err := f.pay(f.staff, d.ID, shown(pv)); !errors.Is(err, sales.ErrDraftChanged) {
		t.Errorf("qua nửa đêm: %v, muốn ErrDraftChanged", err)
	}
	// Chủ đổi làm tròn trong lúc khung mở: số cần trả khác.
	pv = f.preview(f.staff, d.ID, sales.Payment{Cash: 210000})
	if err := settings.Set(f.ctx, f.tx, f.owner, settings.KeyRoundingStep, "1000"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pay(f.staff, d.ID, shown(pv)); !errors.Is(err, sales.ErrDraftChanged) {
		t.Errorf("đổi làm tròn: %v, muốn ErrDraftChanged", err)
	}
	if f.state() != before {
		t.Error("khác khung mà vẫn lưu")
	}
	// Xem lại rồi Hoàn thành: được, hóa đơn đúng ngày và số khung ghi.
	pv = f.preview(f.staff, d.ID, sales.Payment{Cash: 210000})
	o, err := f.pay(f.staff, d.ID, shown(pv))
	if err != nil || o.AmountDue != pv.Order.AmountDue || o.CreatedAt.In(ict).Format(time.DateOnly) != "2026-12-19" {
		t.Errorf("Hoàn thành sau xem lại: %+v, %v", o, err)
	}
}
