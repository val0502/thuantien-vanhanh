package purchasing_test

import (
	"strings"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/purchasing"
)

// Câu chuyện 4 của specs/006-nhap-hang: danh sách, xem, hủy phiếu nhập (T012) [NH-01].

func (f *fx) buy(sup int64, lines ...purchasing.LineInput) *purchasing.Purchase {
	f.t.Helper()
	p, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, f.input(sup, lines...))
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *fx) cancel(id int64, reason string) error {
	_, err := purchasing.CancelPurchase(f.ctx, f.tx, f.staff, f.now, id, reason)
	return err
}

// 4.3: hủy phiếu chưa có phiếu chi: tồn trừ lại; chưa nhập thêm sau đó thì giá vốn về như trước lần nhập; phiếu đã hủy
// ghi lý do, người hủy; sổ kho có dòng hủy nhập; nhật ký ghi.
func TestNH4_3_HuyTraGiaVon(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	f.buy(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000))
	pn2 := f.buy(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1300000))
	pid := pn2.Lines[0].ProductID
	if lv := f.level(pid); !ratIs(lv.Avg, "115000") {
		t.Fatalf("chuẩn bị: vốn %s", show(lv.Avg))
	}
	if err := f.cancel(pn2.ID, "  "); err == nil {
		t.Error("hủy không lý do phải bị chặn")
	}
	if err := f.cancel(pn2.ID, "nhập nhầm số lượng"); err != nil {
		t.Fatal(err)
	}
	if lv := f.level(pid); !ratIs(lv.Qty, "10") || !ratIs(lv.Avg, "100000") {
		t.Errorf("sau hủy: tồn %s vốn %s; muốn 10, 100.000", show(lv.Qty), show(lv.Avg))
	}
	p, _ := purchasing.GetPurchase(f.ctx, f.tx, pn2.ID)
	if p.Status != "cancelled" || p.CancelReason != "nhập nhầm số lượng" || p.CancelledByName != "kho_nhap" || p.CancelledAt == nil {
		t.Errorf("phiếu sau hủy: %+v", p)
	}
	if n := f.count(`SELECT count(*) FROM stock_moves WHERE kind = 'purchase_cancel' AND qty = -10`); n != 1 {
		t.Errorf("sổ kho dòng hủy nhập: %d", n)
	}
	rows, _ := audit.List(f.ctx, f.tx, audit.Purchase, pn2.ID)
	if len(rows) != 2 || rows[1].Action != audit.Cancel {
		t.Errorf("nhật ký hủy: %+v", rows)
	}
	if err := f.cancel(pn2.ID, "lần hai"); err == nil {
		t.Error("hủy hai lần phải bị chặn")
	} else {
		wantInputErr(t, err, "hủy hai lần")
	}
	if s, _ := purchasing.GetSupplier(f.ctx, f.tx, sup.ID); s.Debt != 1000000 || s.Purchases != 1 {
		t.Errorf("phiếu đã hủy không vào nợ, không đếm: nợ %d, %d phiếu", s.Debt, s.Purchases)
	}
}

// 4.3: đã nhập thêm sau đó thì giữ giá vốn, nhật ký ghi rõ.
func TestNH4_3_DaNhapSauGiuGiaVon(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	f.buy(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000))
	pn2 := f.buy(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1300000))
	f.buy(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1600000))
	pid := pn2.Lines[0].ProductID
	if err := f.cancel(pn2.ID, "nhập nhầm"); err != nil {
		t.Fatal(err)
	}
	if lv := f.level(pid); !ratIs(lv.Qty, "20") || !ratIs(lv.Avg, "130000") {
		t.Errorf("giữ giá vốn: tồn %s vốn %s; muốn 20, 130.000", show(lv.Qty), show(lv.Avg))
	}
	rows, _ := audit.List(f.ctx, f.tx, audit.Purchase, pn2.ID)
	if len(rows) != 2 || !strings.Contains(rows[1].NewText(), "giữ giá vốn") {
		t.Errorf("nhật ký phải ghi giữ giá vốn: %+v", rows)
	}
}

// Một phiếu hai dòng cùng hàng: hủy thì giá vốn về trước cả phiếu. Hàng chưa có giá vốn trước phiếu: về "chưa có".
func TestNH4_3_HaiDongCungHang(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	f.buy(sup.ID, f.pl("SH-2X4-12", "cây", "10", 800000))
	pn := f.buy(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000), f.pl("SH-2X4-12", "cây", "10", 1400000),
		f.pl("SH-25X50-12", "cây", "5", 500000))
	if err := f.cancel(pn.ID, "nhập nhầm"); err != nil {
		t.Fatal(err)
	}
	if lv := f.level(pn.Lines[0].ProductID); !ratIs(lv.Qty, "10") || !ratIs(lv.Avg, "80000") {
		t.Errorf("hai dòng cùng hàng: tồn %s vốn %s; muốn 10, 80.000", show(lv.Qty), show(lv.Avg))
	}
	if lv := f.level(pn.Lines[2].ProductID); lv.Qty.Sign() != 0 || lv.Avg != nil {
		t.Errorf("hàng nhập lần đầu: tồn %s vốn %s; muốn 0, chưa có", show(lv.Qty), show(lv.Avg))
	}
}

// 4.4: phiếu đã có phiếu chi (trả NCC hoặc tiền xe) thì không hủy được, lời báo nêu mã phiếu chi.
func TestNH4_4_DaTraKhongHuy(t *testing.T) {
	f := sampleFx(t)
	sup := f.supplier("Thép")
	paid := f.input(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000))
	paid.PayNow, paid.PayMethod = 100000, purchasing.MethodCash
	p1, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, paid)
	if err != nil {
		t.Fatal(err)
	}
	err = f.cancel(p1.ID, "nhập nhầm")
	wantInputErr(t, err, "đã trả NCC")
	if err == nil || !strings.Contains(err.Error(), "đã trả tiền: PC000001") {
		t.Errorf("lời báo: %v", err)
	}
	fr := f.input(sup.ID, f.pl("SH-2X4-12", "cây", "10", 1000000))
	fr.FreightTotal, fr.FreightPaid, fr.FreightMethod = 50000, true, purchasing.MethodCash
	fr.Lines[0].Kg = rat("60")
	p2, err := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, fr)
	if err != nil {
		t.Fatal(err)
	}
	wantInputErr(t, f.cancel(p2.ID, "nhập nhầm"), "đã trả tiền xe")
	if n := f.count(`SELECT count(*) FROM purchases WHERE status = 'cancelled'`); n != 0 {
		t.Errorf("đã trả mà vẫn hủy: %d", n)
	}
}

// 4.1: danh sách mới nhất trước; lọc NCC, còn nợ / đã trả hết; tìm mã phiếu, số hóa đơn NCC, tên hàng.
func TestNH4_1_DanhSach(t *testing.T) {
	f := sampleFx(t)
	thep, gach := f.supplier("Thép"), f.supplier("Gạch")
	a := f.input(thep.ID, f.pl("SH-2X4-12", "cây", "10", 1000000))
	a.SupplierInvoice = "HD 0004521"
	pa, _ := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, a)
	b := f.input(gach.ID, f.pl("GACH-1580-POR", "thùng", "10", 2000000))
	b.PayNow, b.PayMethod = 2000000, purchasing.MethodCash
	pb, _ := purchasing.CreatePurchase(f.ctx, f.tx, f.staff, f.now, b)
	pc := f.buy(thep.ID, f.pl("SH-25X50-12", "cây", "1", 100000))
	codes := func(q purchasing.PurchaseQuery) string {
		rows, err := purchasing.ListPurchases(f.ctx, f.tx, q)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.Code)
		}
		return strings.Join(out, ",")
	}
	cases := []struct {
		q    purchasing.PurchaseQuery
		want string
	}{
		{purchasing.PurchaseQuery{}, pc.Code + "," + pb.Code + "," + pa.Code},
		{purchasing.PurchaseQuery{SupplierID: thep.ID}, pc.Code + "," + pa.Code},
		{purchasing.PurchaseQuery{Status: "owe"}, pc.Code + "," + pa.Code},
		{purchasing.PurchaseQuery{Status: "paid"}, pb.Code},
		{purchasing.PurchaseQuery{Q: "4521"}, pa.Code},
		{purchasing.PurchaseQuery{Q: strings.ToLower(pb.Code)}, pb.Code},
		{purchasing.PurchaseQuery{Q: "gach porcelain"}, pb.Code}, // tên hàng, gõ không dấu
	}
	for _, c := range cases {
		if got := codes(c.q); got != c.want {
			t.Errorf("%+v: %s, muốn %s", c.q, got, c.want)
		}
	}
	rows, _ := purchasing.ListPurchases(f.ctx, f.tx, purchasing.PurchaseQuery{SupplierID: gach.ID})
	if len(rows) != 1 || rows[0].SupplierName != "Gạch" || rows[0].Paid != 2000000 || rows[0].Debt != 0 {
		t.Errorf("dòng danh sách: %+v", rows)
	}
}
