package sales_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/sales"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// Hai người cùng thu hết nợ một đơn (mỗi người một giao dịch, chồng lên nhau): một phiếu lưu được, phiếu kia
// bị từ chối; tổng thu không vượt nợ (FR-027 "kể cả khi nhiều người thu cùng lúc"; research R7; BH-02).
func TestUS4_HaiNguoiCungThuHetNo(t *testing.T) {
	pool, staff, pid := isolatedSale(t)
	ctx := context.Background()
	price := int64(1000000)
	o, err := sales.Create(ctx, pool, staff, time.Now(), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("1"), Price: &price}}, Cash: 200000})
	if err != nil {
		t.Fatal(err)
	}
	if o.Debt != 800000 {
		t.Fatalf("nợ = %d, muốn 800.000", o.Debt)
	}

	// Người thứ nhất thu xong nhưng giao dịch chưa kết thúc; người thứ hai thu cùng lúc.
	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx1.Rollback(ctx)
	if _, err := sales.AddReceipt(ctx, tx1, staff, time.Now(), o.ID, sales.ReceiptInput{Method: sales.MethodCash, Amount: 800000}); err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() {
		_, err := sales.AddReceipt(ctx, pool, staff, time.Now(), o.ID, sales.ReceiptInput{Method: sales.MethodTransfer, Amount: 800000})
		second <- err
	}()
	time.Sleep(300 * time.Millisecond) // để người thứ hai kịp đọc còn nợ trước khi người thứ nhất xong
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var ie *sales.InputError
	if err := <-second; !errors.As(err, &ie) {
		t.Errorf("người thứ hai: %v, muốn bị từ chối (đơn không còn nợ)", err)
	}
	got, err := sales.Get(ctx, pool, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Debt != 0 || len(got.Receipts) != 1 {
		t.Errorf("sau khi thu: nợ %d, %d phiếu; muốn 0, 1", got.Debt, len(got.Receipts))
	}
}

// isolatedSale: cơ sở dữ liệu riêng (ghi thật, nhiều kết nối thấy nhau), một nhân viên, một hàng
// SH-3X6-12 cây chưa có giá lẻ.
func isolatedSale(t *testing.T) (*pgxpool.Pool, *auth.User, int64) {
	t.Helper()
	pool := testkit.IsolatedPool(t)
	ctx := context.Background()
	staff, err := auth.CreateUser(ctx, pool, "nv_thu", "mat-khau-dai-1", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := catalog.CreateProduct(ctx, pool, catalog.Op{ActorID: staff.ID}, catalog.ProductInput{
		Code: "SH-3X6-12", Name: "Sắt hộp 30x60 dày 1.2 ly", CategoryPath: "SẮT THÉP>>SẮT HỘP", BaseUnit: "cây", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	return pool, staff, pid
}

// Hai người trả hàng cùng lúc trên một dòng (FR-040; khóa đơn trước khi đọc số đã trả, R7): không vượt số
// đã bán.
func TestUS6_HaiNguoiCungTraHang(t *testing.T) {
	pool, staff, pid := isolatedSale(t)
	ctx := context.Background()
	owner, err := auth.CreateUser(ctx, pool, "chu_tra", "mat-khau-dai-2", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	price := int64(200000)
	o, err := sales.Create(ctx, pool, staff, time.Now(), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("22"), Price: &price}}, Cash: 4400000})
	if err != nil {
		t.Fatal(err)
	}
	ret := func(c db.Conn, q string) error {
		_, err := sales.CreateReturn(ctx, c, owner, time.Now(), o.ID, sales.ReturnInput{
			Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal(q)}}})
		return err
	}
	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx1.Rollback(ctx)
	if err := ret(tx1, "15"); err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() { second <- ret(pool, "10") }()
	time.Sleep(300 * time.Millisecond) // để người thứ hai kịp đọc số đã trả trước khi người thứ nhất xong
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var ie *sales.InputError
	if err := <-second; !errors.As(err, &ie) {
		t.Errorf("người thứ hai: %v, muốn bị từ chối (chỉ còn 7 cây)", err)
	}
	got, err := sales.Get(ctx, pool, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Lines[0].Returnable().Cmp(units.MustDecimal("7")) != 0 || len(got.Returns) != 1 {
		t.Errorf("sau khi trả: còn %v, %d phiếu; muốn 7, 1", got.Lines[0].Returnable(), len(got.Returns))
	}
}

// Hai người cùng lập phiếu đổi trả một đơn còn nợ 300.000 (FR-042, khóa đơn): số hoàn trừ nợ tổng cộng
// đúng 300.000, không trừ nợ hai lần.
func TestUS6_HaiNguoiCungDoiTraDonNo(t *testing.T) {
	pool, staff, pid := isolatedSale(t)
	ctx := context.Background()
	owner, err := auth.CreateUser(ctx, pool, "chu_tra", "mat-khau-dai-2", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	price := int64(200000)
	o, err := sales.Create(ctx, pool, staff, time.Now(), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("5"), Price: &price}}, Cash: 700000}) // nợ 300.000
	if err != nil {
		t.Fatal(err)
	}
	ret := func(c db.Conn) (*sales.Return, error) {
		return sales.CreateReturn(ctx, c, owner, time.Now(), o.ID, sales.ReturnInput{
			Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("2")}}})
	}
	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx1.Rollback(ctx)
	r1, err := ret(tx1)
	if err != nil {
		t.Fatal(err)
	}
	type res struct {
		r   *sales.Return
		err error
	}
	second := make(chan res, 1)
	go func() { r, err := ret(pool); second <- res{r, err} }()
	time.Sleep(300 * time.Millisecond)
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r2 := <-second
	if r2.err != nil {
		t.Fatalf("người thứ hai: %v", r2.err)
	}
	if r1.AppliedToDebt+r2.r.AppliedToDebt != 300000 || r2.r.RefundCash != 400000 {
		t.Errorf("trừ nợ %d + %d, người thứ hai hoàn %d; muốn tổng 300.000, hoàn 400.000",
			r1.AppliedToDebt, r2.r.AppliedToDebt, r2.r.RefundCash)
	}
	got, err := sales.Get(ctx, pool, o.ID)
	if err != nil || got.Debt != 0 {
		t.Errorf("còn nợ %d, %v; muốn 0", got.Debt, err)
	}
}

// Trả hàng và hủy đơn cùng lúc (review T055): hủy xong trước thì phiếu trả bị từ chối; đơn không vừa hủy
// vừa có phiếu trả.
func TestUS6_TraHangKhiDangHuy(t *testing.T) {
	pool, staff, pid := isolatedSale(t)
	ctx := context.Background()
	owner, err := auth.CreateUser(ctx, pool, "chu_tra", "mat-khau-dai-2", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	price := int64(200000)
	o, err := sales.Create(ctx, pool, staff, time.Now(), sales.OrderInput{
		Lines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("5"), Price: &price}}})
	if err != nil {
		t.Fatal(err)
	}
	tx1, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx1.Rollback(ctx)
	if _, err := sales.Cancel(ctx, tx1, owner, time.Now(), o.ID, sales.CancelInput{Reason: "lập sai"}); err != nil {
		t.Fatal(err)
	}
	second := make(chan error, 1)
	go func() {
		_, err := sales.CreateReturn(ctx, pool, owner, time.Now(), o.ID, sales.ReturnInput{
			Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}}})
		second <- err
	}()
	time.Sleep(300 * time.Millisecond)
	if err := tx1.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var ie *sales.InputError
	if err := <-second; !errors.As(err, &ie) {
		t.Errorf("trả hàng khi đang hủy: %v, muốn bị từ chối (đơn đã hủy)", err)
	}
	got, err := sales.Get(ctx, pool, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != sales.StatusCancelled || len(got.Returns) != 0 {
		t.Errorf("đơn %s có %d phiếu trả; muốn đã hủy, 0 phiếu", got.Status, len(got.Returns))
	}
}
