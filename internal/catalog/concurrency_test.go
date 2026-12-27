package catalog_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
)

// committedProduct mở schema riêng (testkit.IsolatedPool: dữ liệu commit ở đây không lọt sang test khác)
// và tạo, commit một hàng cho test cùng lúc.
func committedProduct(t *testing.T) (*pgxpool.Pool, catalog.Op, int64) {
	t.Helper()
	pool := testkit.IsolatedPool(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, pool, "cung_luc", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: u.ID}
	var id int64
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		id, err = catalog.CreateProduct(ctx, tx, op, catalog.ProductInput{
			Code: "CL-1", Name: "Hàng thử cùng lúc", CategoryPath: "THỬ", BaseUnit: "cây", Active: true,
			Barcode: "8930001",
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool, op, id
}

// waitBlocked chờ tới khi phiên pid đứng đợi khóa (để thứ tự hai giao dịch là chắc chắn, không dựa vào ngủ).
func waitBlocked(t *testing.T, pool *pgxpool.Pool, pid uint32, done <-chan error) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("bản sửa chạy xong mà không đợi khóa hàng (err=%v)", err)
		default:
		}
		var waiting bool
		if err := pool.QueryRow(ctx, `SELECT coalesce(wait_event_type = 'Lock', false) FROM pg_stat_activity WHERE pid = $1`, pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("bản sửa không đứng đợi khóa hàng sau 5 giây")
}

// updateWhile sửa tên hàng id (form mở từ trước) trong lúc giao dịch B đang giữ hàng sau other.
func updateWhile(t *testing.T, pool *pgxpool.Pool, op catalog.Op, id int64, other func(pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	p, err := catalog.GetProduct(ctx, pool, id)
	if err != nil {
		t.Fatal(err)
	}
	in := catalog.ProductInput{Code: p.Code, Name: "Tên sửa cùng lúc", CategoryPath: p.CategoryPath,
		BaseUnit: p.BaseUnit, Barcode: p.Barcode}
	return whileHeld(t, pool, other, func(tx pgx.Tx) error { return catalog.UpdateProduct(ctx, tx, op, id, in) })
}

// Review T075 #1: người khác ngừng kinh doanh hàng trong lúc mình lưu bản sửa thì hàng vẫn ngừng
// (bản sửa không đổi trạng thái, FR-015), không bị bật lại thành đang kinh doanh.
func TestUpdateProduct_CungLucNgungKinhDoanh(t *testing.T) {
	pool, op, id := committedProduct(t)
	ctx := context.Background()
	err := updateWhile(t, pool, op, id, func(tx pgx.Tx) error {
		_, err := catalog.Discontinue(ctx, tx, op, id, true)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := catalog.GetProduct(ctx, pool, id)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != catalog.StatusDiscontinued {
		t.Fatalf("trạng thái %q, muốn vẫn ngừng kinh doanh", p.Status)
	}
	if p.Name != "Tên sửa cùng lúc" {
		t.Fatalf("tên %q: bản sửa phải được ghi", p.Name)
	}
}

// Review T075 #1: người khác xóa hàng trong lúc mình lưu bản sửa thì bản sửa bị từ chối; mã, mã vạch
// đã nhả không bị giữ lại (FR-016).
func TestUpdateProduct_CungLucXoa(t *testing.T) {
	pool, op, id := committedProduct(t)
	ctx := context.Background()
	before, err := catalog.GetProduct(ctx, pool, id)
	if err != nil {
		t.Fatal(err)
	}
	err = updateWhile(t, pool, op, id, func(tx pgx.Tx) error {
		return catalog.DeleteProduct(ctx, tx, op, id)
	})
	if !errors.Is(err, catalog.ErrDeleted) {
		t.Fatalf("muốn ErrDeleted, được %v", err)
	}
	var live int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM barcodes WHERE product_id = $1 AND barcode = $2 AND released_at IS NULL`,
		id, before.Barcode).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if live != 0 {
		t.Fatalf("mã vạch %s của hàng đã xóa còn %d dòng đang dùng", before.Barcode, live)
	}
}

// whileHeld chạy mine trong giao dịch A, trong lúc giao dịch B đang giữ hàng (đã gọi other nhưng chưa
// commit). A phải đứng đợi B; B commit rồi A chạy tiếp và commit; trả lỗi của mine.
func whileHeld(t *testing.T, pool *pgxpool.Pool, other, mine func(pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	txB, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer txB.Rollback(ctx)
	if err := other(txB); err != nil {
		t.Fatal(err)
	}
	txA, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer txA.Rollback(ctx)
	var pid uint32
	if err := txA.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- mine(txA) }()
	waitBlocked(t, pool, pid, done)
	if err := txB.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		return err
	}
	return txA.Commit(ctx)
}

// Review T075 #1: người khác xóa hàng trong lúc xác nhận nhập file có sửa hàng đó: lần nhập lập lại
// theo danh mục mới (mã đã nhả nên thành hàng thêm), không ghi vào hàng đã xóa (FR-016).
func TestApplyImport_CungLucXoa(t *testing.T) {
	pool, op, id := committedProduct(t)
	ctx := context.Background()
	p, err := catalog.GetProduct(ctx, pool, id)
	if err != nil {
		t.Fatal(err)
	}
	in := p.Input()
	in.Name = "Tên từ file nhập"
	batch, err := catalog.CreateBatch(ctx, pool, op, "cung-luc.xlsx", []byte("x"), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = whileHeld(t, pool,
		func(tx pgx.Tx) error { return catalog.DeleteProduct(ctx, tx, op, id) },
		func(tx pgx.Tx) error {
			_, err := catalog.ApplyImport(ctx, tx, op, batch, []catalog.ProductInput{in}, 0, catalog.ImportOptions{})
			return err
		})
	if err != nil {
		t.Fatal(err)
	}
	var liveCodes, liveBarcodes int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM product_codes WHERE product_id = $1 AND released_at IS NULL),
		(SELECT count(*) FROM barcodes WHERE product_id = $1 AND released_at IS NULL)`, id).Scan(&liveCodes, &liveBarcodes); err != nil {
		t.Fatal(err)
	}
	if liveCodes+liveBarcodes != 0 {
		t.Fatalf("hàng đã xóa còn %d mã, %d mã vạch đang dùng", liveCodes, liveBarcodes)
	}
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM products WHERE id = $1`, id).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name == in.Name {
		t.Fatal("lần nhập đã ghi vào hàng đã xóa")
	}
	added, err := catalog.GetProductByCode(ctx, pool, p.Code)
	if err != nil || added.ID == id {
		t.Fatalf("muốn một hàng mới mã %s, được %v %v", p.Code, added, err)
	}
}
