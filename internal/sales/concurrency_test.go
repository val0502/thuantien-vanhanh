package sales_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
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
	staff, err := auth.CreateUser(ctx, pool, "nv_thu", "mat-khau-dai-1", auth.RoleStaff)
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
