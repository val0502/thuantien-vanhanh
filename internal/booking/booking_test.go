package booking_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/booking"
	"thuantien/internal/sales"
	"thuantien/internal/testkit"
)

// fx: danh mục mẫu thật, một chủ; đơn đặt BH… dựng bằng SQL tới khi có booking.Book (T005).
type fx struct {
	t     *testing.T
	ctx   context.Context
	tx    pgx.Tx
	owner *auth.User
	now   time.Time
	nCust int // số khách đã tạo (mỗi khách một số giả)
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.SampleTx(t), now: time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_dat", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fx) id(sql string, args ...any) int64 {
	f.t.Helper()
	var id int64
	if err := f.tx.QueryRow(f.ctx, sql, args...).Scan(&id); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
	return id
}

// rawBooking: đơn đặt một dòng 60 mét tôn NANO9-394 giá 100.000, một phần giao ở cột Đơn đặt chứa cả 60.
func (f *fx) rawBooking(code string) (booking, line, part int64) {
	f.t.Helper()
	booking = f.id(`INSERT INTO bookings (code, created_by, price_list_id, ship_method, ship_address, ship_phone,
		ship_date, goods_total, rounding_step, rounding_mode, rounding_adj, amount_due) VALUES ($1, $2,
		(SELECT id FROM price_lists WHERE code = 'retail'), 'own', 'Ấp 3', '0900', '2026-12-25', 6000000, 1, 'down', 0,
		6000000) RETURNING id`, code, f.owner.ID)
	line = f.id(`INSERT INTO booking_lines (booking_id, position, product_id, product_code, product_name, unit_name, qty,
		unit_price, amount) SELECT $1, 1, id, code, name, 'mét', 60, 100000, 6000000 FROM products WHERE code = 'NANO9-394'
		RETURNING id`, booking)
	part = f.id(`INSERT INTO parts (booking_id) VALUES ($1) RETURNING id`, booking)
	f.id(`INSERT INTO part_lines (part_id, booking_line_id, qty) VALUES ($1, $2, 60) RETURNING part_id`, part, line)
	return
}

// Mã đơn đặt, hóa đơn lấy chung bộ đếm BH; phiếu thu đơn đặt chung bộ đếm TN (research R1, data-model.md
// bookings.code, booking_payments.code).
func TestDD_T003_MaChungBoDem(t *testing.T) {
	f := newFx(t)
	var got []string
	for _, p := range []string{"BH", "BH", "TN", "BH"} {
		c, err := sales.NextCode(f.ctx, f.tx, p)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, c)
	}
	want := []string{"BH000001", "BH000002", "TN000001", "BH000003"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("mã %v; muốn %v", got, want)
		}
	}
}

func TestDD_T003_DocDonDat(t *testing.T) {
	f := newFx(t)
	b, line, part := f.rawBooking("BH000012")
	bk, err := booking.Get(f.ctx, f.tx, b)
	if err != nil {
		t.Fatal(err)
	}
	if bk.Code != "BH000012" || bk.Status != "open" || bk.Method != "own" || len(bk.Lines) != 1 ||
		bk.Lines[0].ID != line || bk.Lines[0].Qty.RatString() != "60" || bk.Lines[0].Unit != "mét" {
		t.Fatalf("đọc sai: %+v", bk)
	}
	ps, err := booking.Parts(f.ctx, f.tx, b)
	if err != nil || len(ps) != 1 || ps[0].ID != part || ps[0].Col != "order" || ps[0].Qty[line].RatString() != "60" {
		t.Fatalf("phần: %+v, %v", ps, err)
	}
	if _, err := booking.Get(f.ctx, f.tx, 999999); !errors.Is(err, booking.ErrNotFound) {
		t.Errorf("đơn không có: %v; muốn ErrNotFound", err)
	}
}

// CheckBalance (FR-305): tổng số mỗi dòng qua các phần chưa gone = số đặt − đã bớt.
func TestDD_T003_KiemTongSo(t *testing.T) {
	f := newFx(t)
	b, line, part := f.rawBooking("BH000012")
	if err := booking.CheckBalance(f.ctx, f.tx, b); err != nil {
		t.Fatalf("đơn đúng mà báo lệch: %v", err)
	}
	f.tx.Exec(f.ctx, `UPDATE part_lines SET qty = 59 WHERE part_id = $1`, part)
	if err := booking.CheckBalance(f.ctx, f.tx, b); err == nil {
		t.Error("thiếu 1 mét mà không báo lệch")
	}
	f.tx.Exec(f.ctx, `UPDATE booking_lines SET reduced_qty = 1 WHERE id = $1`, line)
	if err := booking.CheckBalance(f.ctx, f.tx, b); err != nil {
		t.Errorf("bớt 1, phần 59: %v", err)
	}
	p2 := f.id(`INSERT INTO parts (booking_id, col) VALUES ($1, 'gone') RETURNING id`, b)
	f.tx.Exec(f.ctx, `INSERT INTO part_lines (part_id, booking_line_id, qty) VALUES ($1, $2, 5)`, p2, line)
	if err := booking.CheckBalance(f.ctx, f.tx, b); err != nil {
		t.Errorf("phần đã gộp không tính: %v", err)
	}
}

// Version: thẻ gửi version cũ thì ErrStale (FR-314); khóa tăng version.
func TestDD_T003_PhienBan(t *testing.T) {
	f := newFx(t)
	b, _, part := f.rawBooking("BH000012")
	err := booking.WithBooking(f.ctx, f.tx, b, func(tx pgx.Tx, bk *booking.Booking) error {
		return booking.CheckPart(f.ctx, tx, part, 0)
	})
	if err != nil {
		t.Fatalf("version đúng: %v", err)
	}
	if err := booking.WithBooking(f.ctx, f.tx, b, func(tx pgx.Tx, bk *booking.Booking) error {
		return booking.CheckPart(f.ctx, tx, part, 3)
	}); !errors.Is(err, booking.ErrStale) {
		t.Errorf("version cũ: %v; muốn ErrStale", err)
	}
}
