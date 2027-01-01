package legacy_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/legacy"
	"thuantien/internal/testkit"
)

func users(t *testing.T, tx pgx.Tx) (owner, staff *auth.User) {
	t.Helper()
	ctx := context.Background()
	owner, err := auth.CreateUser(ctx, tx, "chu_cd", "mat-khau-dai-1", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	staff, err = auth.CreateUser(ctx, tx, "thungan_cd", "mat-khau-dai-2", auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	return owner, staff
}

// appOrder thêm một đơn app lúc at (giờ Việt Nam).
func appOrder(t *testing.T, tx pgx.Tx, code string, seller int64, at time.Time) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due, created_at) VALUES ($1, $2, (SELECT id FROM price_lists WHERE code = 'retail'),
		0, 1, 'down', 0, 0, $3)`, code, seller, at); err != nil {
		t.Fatal(err)
	}
}

// specs/011-chuyen-du-lieu câu chuyện 4.1, FR-1112: chủ đặt ngày chốt chuyển; sửa được khi chưa có đơn app từ
// ngày đó; không đặt trước ngày của hóa đơn cũ đã nhập.
func TestQT11_4_1_NgayChotChuyen(t *testing.T) {
	ctx := context.Background()
	tx := testkit.Tx(t)
	owner, staff := users(t, tx)
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, legacy.VN)

	if d, err := legacy.Cutover(ctx, tx); err != nil || !d.IsZero() {
		t.Fatalf("chưa đặt: %v %v", d, err)
	}
	if err := legacy.SetCutover(ctx, tx, staff, now, "2027-01-05"); !errors.As(err, new(*auth.ForbiddenError)) {
		t.Errorf("thu ngân đặt ngày chốt: %v, muốn bị chặn", err)
	}
	for _, bad := range []string{"", "5/1", "2027-02-30", "abc"} {
		var ie *legacy.InputError
		if err := legacy.SetCutover(ctx, tx, owner, now, bad); !errors.As(err, &ie) {
			t.Errorf("ngày %q: %v, muốn báo ngày sai", bad, err)
		}
	}
	if err := legacy.SetCutover(ctx, tx, owner, now, "05/01/2027"); err != nil {
		t.Fatal(err)
	}
	if d, err := legacy.Cutover(ctx, tx); err != nil || d.Format("2006-01-02") != "2027-01-05" || d.Location() != legacy.VN {
		t.Errorf("ngày chốt: %v %v", d, err)
	}
	// Có đơn app trước ngày chốt (thử): vẫn sửa được.
	appOrder(t, tx, "BH990201", owner.ID, time.Date(2027, 1, 4, 23, 59, 0, 0, legacy.VN))
	if err := legacy.SetCutover(ctx, tx, owner, now, "2027-01-06"); err != nil {
		t.Errorf("sửa khi chưa có đơn từ ngày chốt: %v", err)
	}
	// Có đơn app từ ngày chốt: khóa.
	appOrder(t, tx, "BH990202", owner.ID, time.Date(2027, 1, 6, 0, 0, 0, 0, legacy.VN))
	var ie *legacy.InputError
	if err := legacy.SetCutover(ctx, tx, owner, now, "2027-01-08"); !errors.As(err, &ie) {
		t.Errorf("sửa khi đã bán từ ngày chốt: %v, muốn bị chặn", err)
	}
	if d, _ := legacy.Cutover(ctx, tx); d.Format("2006-01-02") != "2027-01-06" {
		t.Errorf("ngày chốt bị đổi: %v", d)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE entity_type = 'setting' AND field = $1`, legacy.KeyCutover).Scan(&n); err != nil || n != 2 {
		t.Errorf("nhật ký: %d dòng (%v), muốn 2", n, err)
	}
}

// Không đặt ngày chốt sớm hơn hóa đơn cũ đã nhập (hóa đơn cũ phải trước ngày chốt).
func TestQT11_4_1_NgayChotSauHoaDonCu(t *testing.T) {
	ctx := context.Background()
	tx := testkit.Tx(t)
	owner, _ := users(t, tx)
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, legacy.VN)
	if _, err := tx.Exec(ctx, `INSERT INTO sale_orders (code, source, seller_name, price_list_name, goods_total, rounding_step,
		rounding_mode, rounding_adj, amount_due, created_at) VALUES ('HD000001', 'kiotviet', '', '', 0, 1, 'nearest', 0, 0, $1)`,
		time.Date(2027, 1, 3, 17, 0, 0, 0, legacy.VN)); err != nil {
		t.Fatal(err)
	}
	var ie *legacy.InputError
	if err := legacy.SetCutover(ctx, tx, owner, now, "2027-01-03"); !errors.As(err, &ie) {
		t.Errorf("ngày chốt bằng ngày hóa đơn cũ: %v, muốn bị chặn", err)
	}
	if err := legacy.SetCutover(ctx, tx, owner, now, "2027-01-04"); err != nil {
		t.Errorf("ngày sau hóa đơn cũ: %v", err)
	}
}
