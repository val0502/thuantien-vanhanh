package purchasing_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/purchasing"
	"thuantien/internal/testkit"
)

// Câu chuyện 3 của specs/006-nhap-hang: phiếu chi trả NCC (T010) [NH-04].

// rawPurchaseOn như rawPurchase nhưng chọn ngày nhập.
func (f *fx) rawPurchaseOn(supplier, goods int64, day string) int64 {
	f.t.Helper()
	id := f.rawPurchase(supplier, goods)
	if _, err := f.tx.Exec(f.ctx, `UPDATE purchases SET received_on = $2 WHERE id = $1`, id, day); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) debt(purchase int64) int64 {
	f.t.Helper()
	p, err := purchasing.GetPurchase(f.ctx, f.tx, purchase)
	if err != nil {
		f.t.Fatal(err)
	}
	return p.Debt
}

// 3.3: nợ PN1 1.000.000 (cũ hơn) và PN2 2.000.000; phiếu chi 1.500.000 "Cũ nhất trước": PN1 trả hết, PN2 còn
// 1.500.000. "Cũ hơn" theo ngày nhập, không theo thứ tự lập phiếu.
func TestNH3_3_CuNhatTruoc(t *testing.T) {
	f := newFx(t)
	sup := f.supplier("Thép")
	pn2 := f.rawPurchaseOn(sup.ID, 2000000, "2026-12-24")
	pn1 := f.rawPurchaseOn(sup.ID, 1000000, "2026-12-20") // lập sau nhưng nhập trước
	po, err := purchasing.Pay(f.ctx, f.tx, f.staff, f.now, purchasing.PayInput{SupplierID: sup.ID, Amount: 1500000,
		Method: purchasing.MethodTransfer, Note: "GD 123"})
	if err != nil {
		t.Fatal(err)
	}
	if d1, d2 := f.debt(pn1), f.debt(pn2); d1 != 0 || d2 != 1500000 {
		t.Errorf("còn nợ PN1 %d, PN2 %d; muốn 0, 1.500.000", d1, d2)
	}
	if po.Code != "PC000001" || po.Amount != 1500000 || len(po.Allocations) != 2 || po.Allocations[0].PurchaseID != pn1 ||
		po.Allocations[0].Amount != 1000000 || po.Allocations[1].Amount != 500000 {
		t.Errorf("phiếu chi: %+v", po)
	}
	if n := f.count(`SELECT count(*) FROM payouts WHERE method = 'transfer' AND note = 'GD 123' AND kind = 'supplier'`); n != 1 {
		t.Errorf("phiếu chi ghi cách trả, ghi chú: %d", n)
	}
	if rows, err := audit.List(f.ctx, f.tx, audit.Payout, po.ID); err != nil || len(rows) != 1 {
		t.Errorf("nhật ký phiếu chi: %d %v", len(rows), err)
	}
	s, _ := purchasing.GetSupplier(f.ctx, f.tx, sup.ID)
	if s.Debt != 1500000 {
		t.Errorf("nợ NCC %d", s.Debt)
	}
}

// 3.4: "Trừ vào" PN2, phiếu chi 500.000: chỉ PN2 giảm nợ.
func TestNH3_4_TruVaoMotPhieu(t *testing.T) {
	f := newFx(t)
	sup := f.supplier("Thép")
	pn1 := f.rawPurchaseOn(sup.ID, 1000000, "2026-12-20")
	pn2 := f.rawPurchaseOn(sup.ID, 2000000, "2026-12-24")
	if _, err := purchasing.Pay(f.ctx, f.tx, f.staff, f.now, purchasing.PayInput{SupplierID: sup.ID, PurchaseID: pn2, Amount: 500000,
		Method: purchasing.MethodCash}); err != nil {
		t.Fatal(err)
	}
	if d1, d2 := f.debt(pn1), f.debt(pn2); d1 != 1000000 || d2 != 1500000 {
		t.Errorf("còn nợ PN1 %d, PN2 %d; muốn 1.000.000, 1.500.000", d1, d2)
	}
}

// 3.5: quá nợ NCC, quá nợ phiếu đã chọn, phiếu của NCC khác, phiếu đã hủy, số ≤ 0, thiếu cách trả: không lập.
func TestNH3_5_QuaNo(t *testing.T) {
	f := newFx(t)
	sup, other := f.supplier("Thép"), f.supplier("Gạch")
	pn1 := f.rawPurchaseOn(sup.ID, 1000000, "2026-12-20")
	f.rawPurchaseOn(sup.ID, 2000000, "2026-12-24")
	f.rawPay(sup.ID, pn1, 400000) // còn nợ 600.000 + 2.000.000
	theirs := f.rawPurchase(other.ID, 5000000)
	gone := f.rawPurchase(sup.ID, 700000)
	if _, err := f.tx.Exec(f.ctx, `UPDATE purchases SET status = 'cancelled', cancel_reason = 'nhập nhầm', cancelled_at = now(),
		cancelled_by = $2 WHERE id = $1`, gone, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	pay := func(purchase, amount int64, method string) error {
		_, err := purchasing.Pay(f.ctx, f.tx, f.staff, f.now, purchasing.PayInput{SupplierID: sup.ID, PurchaseID: purchase, Amount: amount, Method: method})
		return err
	}
	wantInputErr(t, pay(0, 2600001, purchasing.MethodCash), "quá nợ NCC (phiếu đã hủy không tính)")
	wantInputErr(t, pay(pn1, 600001, purchasing.MethodCash), "quá nợ phiếu đã chọn")
	wantInputErr(t, pay(theirs, 1000, purchasing.MethodCash), "phiếu của NCC khác")
	wantInputErr(t, pay(gone, 1000, purchasing.MethodCash), "phiếu đã hủy")
	wantInputErr(t, pay(0, 0, purchasing.MethodCash), "số tiền 0")
	wantInputErr(t, pay(0, 1000, ""), "thiếu cách trả")
	if n := f.count(`SELECT count(*) FROM payouts`); n != 1 {
		t.Errorf("lỗi mà vẫn lập phiếu chi: %d phiếu", n)
	}
	if err := pay(0, 2600000, purchasing.MethodCash); err != nil {
		t.Errorf("trả đúng hết nợ: %v", err)
	}
	wantInputErr(t, pay(0, 1, purchasing.MethodCash), "hết nợ")
}

// FR-409: hai phiếu chi cùng lúc cho một NCC không trả quá số nợ.
func TestNH3_HaiPhieuChiSongSong(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	setup, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.CreateUser(ctx, setup, "chu_chi", "mat-khau-dai-1", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 26, 9, 0, 0, 0, time.Local)
	sup, err := purchasing.CreateSupplier(ctx, setup, owner, now, purchasing.SupplierInput{Name: "Thép"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := setup.Exec(ctx, `INSERT INTO purchases (code, supplier_id, received_on, freight_mode, goods_total, created_by)
		VALUES ('PN900001', $1, '2026-12-20', 'total', 1000000, $2)`, sup.ID, owner.ID); err != nil {
		t.Fatal(err)
	}
	if err := setup.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// A lập phiếu chi trong giao dịch chưa xong; B lập cùng lúc phải chờ A, thấy phần A đã trừ rồi mới quyết.
	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer txA.Rollback(ctx)
	if _, err := purchasing.Pay(ctx, txA, owner, now, purchasing.PayInput{SupplierID: sup.ID, Amount: 700000, Method: purchasing.MethodCash}); err != nil {
		t.Fatal(err)
	}
	var errB error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, errB = purchasing.Pay(ctx, pool, owner, now, purchasing.PayInput{SupplierID: sup.ID, Amount: 700000, Method: purchasing.MethodCash})
	}()
	time.Sleep(300 * time.Millisecond) // B đang chờ khóa (hoặc đã chạy xong nếu không khóa)
	if err := txA.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	wantInputErr(t, errB, "phiếu chi thứ hai quá nợ")
	var paid int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(sum(amount), 0) FROM payout_allocations`).Scan(&paid); err != nil {
		t.Fatal(err)
	}
	if paid != 700000 {
		t.Errorf("hai phiếu chi song song: đã trả %d (nợ 1.000.000)", paid)
	}
}
