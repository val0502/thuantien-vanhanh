package purchasing_test

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/purchasing"
	"thuantien/internal/testkit"
)

// fx: một chủ, một nhân viên, trong giao dịch test.
type fx struct {
	t            *testing.T
	ctx          context.Context
	tx           pgx.Tx
	owner, staff *auth.User
	now          time.Time
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.Tx(t), now: time.Date(2026, 12, 26, 9, 0, 0, 0, time.Local)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_nhap", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if f.staff, err = auth.CreateUser(f.ctx, f.tx, "kho_nhap", "mat-khau-dai-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fx) supplier(name string) *purchasing.Supplier {
	f.t.Helper()
	s, err := purchasing.CreateSupplier(f.ctx, f.tx, f.staff, f.now, purchasing.SupplierInput{Name: name, Phone: "0900 000 001"})
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

func wantInputErr(t *testing.T, err error, what string) {
	t.Helper()
	var ie *purchasing.InputError
	if !errors.As(err, &ie) {
		t.Errorf("%s: muốn lỗi dữ liệu (*purchasing.InputError), có %v", what, err)
	}
}

// 1.11, 3.7: nhân viên bán hàng tạo được NCC, mã NCC + 6 số; tên trống bị chặn.
func TestNH3_TaoNCC(t *testing.T) {
	f := newFx(t)
	_, err := purchasing.CreateSupplier(f.ctx, f.tx, f.staff, f.now, purchasing.SupplierInput{Name: "   "})
	wantInputErr(t, err, "tên trống")
	s := f.supplier("  Thép Miền Tây ")
	if !regexp.MustCompile(`^NCC\d{6}$`).MatchString(s.Code) || s.Name != "Thép Miền Tây" || s.Phone != "0900 000 001" {
		t.Errorf("NCC tạo ra: %+v", s)
	}
	s2 := f.supplier("Tôn Hoa Sen")
	if s2.Code <= s.Code {
		t.Errorf("mã NCC không tăng: %s rồi %s", s.Code, s2.Code)
	}
	if _, err := purchasing.CreateSupplier(f.ctx, f.tx, nil, f.now, purchasing.SupplierInput{Name: "X"}); err == nil {
		t.Error("chưa đăng nhập mà tạo được NCC")
	}
}

// 3.7: sửa NCC lưu có nhật ký từng ô đổi; mã không đổi.
func TestNH3_7_SuaNCC(t *testing.T) {
	f := newFx(t)
	s := f.supplier("Thép Miền Tây")
	got, err := purchasing.UpdateSupplier(f.ctx, f.tx, f.staff, f.now, s.ID, purchasing.SupplierInput{Name: "Thép MT", Phone: "0900 000 001",
		Address: "Long Xuyên", Note: "giao thứ 3"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Code != s.Code || got.Name != "Thép MT" || got.Address != "Long Xuyên" || got.Note != "giao thứ 3" {
		t.Errorf("sau sửa: %+v", got)
	}
	rows, err := audit.List(f.ctx, f.tx, audit.Supplier, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]bool{}
	for _, r := range rows {
		fields[r.Field] = true
	}
	if !fields["name"] || !fields["address"] || !fields["note"] || fields["phone"] {
		t.Errorf("nhật ký sửa NCC: %v (muốn name, address, note; không phone)", fields)
	}
	_, err = purchasing.UpdateSupplier(f.ctx, f.tx, f.staff, f.now, s.ID, purchasing.SupplierInput{Name: ""})
	wantInputErr(t, err, "sửa tên trống")
}

// 3.1: danh sách NCC: số phiếu nhập, số phiếu chưa trả hết, đang nợ (phiếu đã hủy không tính); tổng đang nợ.
func TestNH3_1_DanhSachNCC(t *testing.T) {
	f := newFx(t)
	a := f.supplier("Thép Miền Tây")
	b := f.supplier("Tôn Hoa Sen")
	f.supplier("Gạch Đồng Tâm")
	p1 := f.rawPurchase(a.ID, 1000000)
	f.rawPurchase(a.ID, 2000000)
	f.rawPay(a.ID, p1, 1000000) // PN1 trả hết
	c := f.rawPurchase(a.ID, 500000)
	if _, err := f.tx.Exec(f.ctx, `UPDATE purchases SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2,
		cancel_reason = 'nhầm' WHERE id = $1`, c, f.owner.ID); err != nil {
		t.Fatal(err)
	}
	pb := f.rawPurchase(b.ID, 300000)
	f.rawPay(b.ID, pb, 100000)
	list, err := purchasing.ListSuppliers(f.ctx, f.tx)
	if err != nil {
		t.Fatal(err)
	}
	by := map[int64]purchasing.Supplier{}
	for _, s := range list.Suppliers {
		by[s.ID] = s
	}
	if s := by[a.ID]; s.Purchases != 2 || s.Unpaid != 1 || s.Debt != 2000000 {
		t.Errorf("Thép Miền Tây: %d phiếu, %d chưa trả hết, nợ %d; muốn 2, 1, 2.000.000", s.Purchases, s.Unpaid, s.Debt)
	}
	if s := by[b.ID]; s.Purchases != 1 || s.Unpaid != 1 || s.Debt != 200000 {
		t.Errorf("Tôn Hoa Sen: %+v", s)
	}
	if len(list.Suppliers) != 3 || list.TotalDebt != 2200000 {
		t.Errorf("%d NCC, tổng nợ %d; muốn 3, 2.200.000", len(list.Suppliers), list.TotalDebt)
	}
	got, err := purchasing.GetSupplier(f.ctx, f.tx, a.ID)
	if err != nil || got.Debt != 2000000 || got.Name != "Thép Miền Tây" {
		t.Errorf("GetSupplier: %+v %v", got, err)
	}
	if _, err := purchasing.GetSupplier(f.ctx, f.tx, 0); !errors.Is(err, purchasing.ErrNotFound) {
		t.Errorf("NCC không có: %v", err)
	}
}

// rawPurchase dựng phiếu nhập bằng SQL (tới khi có CreatePurchase, T007) với tiền hàng goods.
func (f *fx) rawPurchase(supplier, goods int64) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO purchases (code, supplier_id, received_on, freight_mode, goods_total, created_by)
		VALUES ('PN' || lpad((SELECT count(*) + 800001 FROM purchases)::text, 6, '0'), $1, '2026-12-26', 'total', $2, $3)
		RETURNING id`, supplier, goods, f.owner.ID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) rawPay(supplier, purchase, amount int64) {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO payouts (code, kind, supplier_id, amount, method, created_by)
		VALUES ('PC' || lpad((SELECT count(*) + 800001 FROM payouts)::text, 6, '0'), 'supplier', $1, $2, 'cash', $3)
		RETURNING id`, supplier, amount, f.owner.ID).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO payout_allocations (payout_id, purchase_id, amount) VALUES ($1, $2, $3)`, id, purchase, amount); err != nil {
		f.t.Fatal(err)
	}
}
