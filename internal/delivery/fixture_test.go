package delivery_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

type fx struct {
	t            *testing.T
	ctx          context.Context
	tx           pgx.Tx
	owner, staff *auth.User
	now          time.Time
	n            int
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.Tx(t), now: time.Date(2026, 12, 25, 9, 0, 0, 0, time.Local)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_gh", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if f.staff, err = auth.CreateUser(f.ctx, f.tx, "nv_gh", "mat-khau-dai-2", auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	return f
}

// rawTrip ghi thẳng một hóa đơn có giao và một chuyến Chờ soạn (không qua thanh toán) để kiểm luật xe, người.
func (f *fx) rawTrip() int64 { return f.rawTripOn(false) }

// rawTripBack: như rawTrip, đơn lùi ngày (bán hôm kia, nhập hôm nay).
func (f *fx) rawTripBack() int64 { return f.rawTripOn(true) }

func (f *fx) rawTripOn(back bool) int64 {
	f.t.Helper()
	f.n++
	var order, trip int64
	created, entered := any(f.now), any(nil)
	if back {
		created, entered = f.now.AddDate(0, 0, -2), f.now
	}
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due, created_at, entered_at) VALUES ($2, $1, (SELECT id FROM price_lists WHERE code = 'retail'),
		100000, 100, 'down', 0, 100000, $3, $4) RETURNING id`, f.owner.ID, fmt.Sprintf("BH9%05d", f.n), created, entered).Scan(&order); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO deliveries (order_id, method, address, phone, ship_date) VALUES ($1, 'own', 'Ấp 3', '0900', '2026-12-25')`, order); err != nil {
		f.t.Fatal(err)
	}
	if err := f.tx.QueryRow(f.ctx, `INSERT INTO delivery_trips (order_id) VALUES ($1) RETURNING id`, order).Scan(&trip); err != nil {
		f.t.Fatal(err)
	}
	return trip
}

func (f *fx) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.tx.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func itoa(n int) string { return fmt.Sprint(n) }
