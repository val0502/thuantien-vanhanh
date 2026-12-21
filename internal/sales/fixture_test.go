package sales_test

import (
	"context"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/pricing"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// fx: danh mục mẫu thật (testkit.SampleTx), một chủ, một nhân viên.
type fx struct {
	t            *testing.T
	ctx          context.Context
	tx           pgx.Tx
	owner, staff *auth.User
	now          time.Time
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.SampleTx(t),
		now: time.Date(2026, 12, 18, 9, 30, 0, 0, time.Local)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_ban", "mat-khau-dai-1", auth.RoleOwner); err != nil {
		t.Fatal(err)
	}
	if f.staff, err = auth.CreateUser(f.ctx, f.tx, "nv_ban", "mat-khau-dai-2", auth.RoleStaff); err != nil {
		t.Fatal(err)
	}
	return f
}

// round100 bật làm tròn khách cần trả xuống 100 đ: các ví dụ tiền của câu chuyện 2, 4, 6, 8 viết với thiết
// lập này (mặc định là 1 đ từ 21/12/2026; anh Dũng đồng ý sửa phần chuẩn bị của các test đó).
func (f *fx) round100() {
	f.t.Helper()
	if err := settings.Set(f.ctx, f.tx, f.owner, settings.KeyRoundingStep, "100"); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) product(code string) *catalog.Product {
	f.t.Helper()
	p, err := catalog.GetProductByCode(f.ctx, f.tx, code)
	if err != nil {
		f.t.Fatalf("hàng %s: %v", code, err)
	}
	return p
}

// unit trả product_units.id của đơn vị name (0 = đơn vị cơ bản).
func (f *fx) unit(p *catalog.Product, name string) int64 {
	f.t.Helper()
	if name == p.BaseUnit {
		return 0
	}
	for _, u := range p.Units {
		if u.Unit == name {
			return u.ID
		}
	}
	f.t.Fatalf("%s không có đơn vị %q", p.Code, name)
	return 0
}

// setPrice đặt giá lẻ, giá sàn một đơn vị (chủ sửa).
func (f *fx) setPrice(p *catalog.Product, unit string, price, floor *int64) {
	f.t.Helper()
	err := pricing.Set(f.ctx, f.tx, pricing.Op{User: f.owner}, p.ID,
		[]pricing.UnitPriceInput{{UnitID: f.unit(p, unit), Price: price, Floor: floor}}, nil)
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) create(actor *auth.User, in sales.OrderInput) (*sales.Order, error) {
	return sales.Create(f.ctx, f.tx, actor, f.now, in)
}

func (f *fx) mustCreate(actor *auth.User, in sales.OrderInput) *sales.Order {
	f.t.Helper()
	o, err := f.create(actor, in)
	if err != nil {
		f.t.Fatalf("lưu đơn: %v", err)
	}
	return o
}

func (f *fx) get(id int64) *sales.Order {
	f.t.Helper()
	o, err := sales.Get(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatalf("đọc đơn %d: %v", id, err)
	}
	return o
}

// state là số đơn đã lưu và số mã BH đã dùng, để kiểm lỗi không ghi gì.
func (f *fx) state() [2]int64 {
	f.t.Helper()
	var s [2]int64
	if err := f.tx.QueryRow(f.ctx, `SELECT (SELECT count(*) FROM sale_orders), (SELECT last FROM doc_counters WHERE prefix = 'BH')`).Scan(&s[0], &s[1]); err != nil {
		f.t.Fatal(err)
	}
	return s
}

// line là một dòng bán hàng code, đơn vị unit, số lượng q (chữ dấu chấm).
func (f *fx) line(code, unit, q string) sales.LineInput {
	f.t.Helper()
	p := f.product(code)
	return sales.LineInput{ProductID: p.ID, UnitID: f.unit(p, unit), Qty: units.MustDecimal(q)}
}

func i64(v int64) *int64 { return &v }

func rat(s string) *big.Rat { return units.MustDecimal(s) }

func ratEq(a, b *big.Rat) bool { return a == nil && b == nil || a != nil && b != nil && a.Cmp(b) == 0 }

func i64Eq(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

// wantInputErr: err phải là lỗi dữ liệu người nhập (sales.InputError), không phải lỗi máy chủ.
func wantInputErr(t *testing.T, err error, what string) {
	t.Helper()
	var ie *sales.InputError
	if !errors.As(err, &ie) {
		t.Errorf("%s: muốn lỗi dữ liệu (*sales.InputError), có %v", what, err)
	}
}
