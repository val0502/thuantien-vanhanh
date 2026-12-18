package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/testkit"
)

// Mỗi ca chạy trong savepoint riêng để một lỗi không hỏng cả giao dịch test.
func expectFail(t *testing.T, tx pgx.Tx, why, sql string, args ...any) {
	t.Helper()
	ctx := context.Background()
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer sp.Rollback(ctx)
	if _, err := sp.Exec(ctx, sql, args...); err == nil {
		t.Errorf("%s: muốn bị từ chối nhưng được ghi", why)
	}
}

func mustExec(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func mustID(t *testing.T, tx pgx.Tx, sql string, args ...any) int64 {
	t.Helper()
	var id int64
	if err := tx.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return id
}

type fixture struct {
	cat, unit, user int64
}

func setup(t *testing.T, tx pgx.Tx) fixture {
	return fixture{
		cat:  mustID(t, tx, `INSERT INTO categories (name) VALUES ('SẮT THÉP') RETURNING id`),
		unit: mustID(t, tx, `INSERT INTO units (name) VALUES ('cây') RETURNING id`),
		user: mustID(t, tx, `INSERT INTO users (username, password_hash, role) VALUES ('chu_test', 'x', 'owner') RETURNING id`),
	}
}

func product(t *testing.T, tx pgx.Tx, f fixture, code string) int64 {
	return mustID(t, tx, `INSERT INTO products (code, name, category_id, base_unit_id) VALUES ($1, 'Sắt hộp', $2, $3) RETURNING id`, code, f.cat, f.unit)
}

// data-model.md products.code, product_families.code, product_codes.code: in hoa.
func TestMigrations_MaPhaiInHoa(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	expectFail(t, tx, "products.code chữ thường", `INSERT INTO products (code, name, category_id, base_unit_id) VALUES ('satD10-vas', 'x', $1, $2)`, f.cat, f.unit)
	expectFail(t, tx, "product_families.code chữ thường", `INSERT INTO product_families (code, name, category_id) VALUES ('sh-13x26-9', 'x', $1)`, f.cat)
	p := product(t, tx, f, "SATD10-VAS")
	expectFail(t, tx, "product_codes.code chữ thường", `INSERT INTO product_codes (code, product_id, kind) VALUES ('satD10-vas', $1, 'current')`, p)
}

// data-model.md units.name: viết thường, duy nhất.
func TestMigrations_DonViVietThuong(t *testing.T) {
	tx := testkit.Tx(t)
	expectFail(t, tx, "đơn vị chữ hoa", `INSERT INTO units (name) VALUES ('Cây')`)
	mustExec(t, tx, `INSERT INTO units (name) VALUES ('m2')`)
	expectFail(t, tx, "đơn vị trùng", `INSERT INTO units (name) VALUES ('m2')`)
}

// Tên nhóm (cùng cha), thương hiệu, thuộc tính duy nhất không phân biệt hoa thường.
func TestMigrations_TenDanhSachDuyNhat(t *testing.T) {
	tx := testkit.Tx(t)
	parent := mustID(t, tx, `INSERT INTO categories (name) VALUES ('SẮT THÉP') RETURNING id`)
	mustExec(t, tx, `INSERT INTO categories (parent_id, name) VALUES ($1, 'SẮT HỘP')`, parent)
	expectFail(t, tx, "nhóm con trùng", `INSERT INTO categories (parent_id, name) VALUES ($1, 'sắt hộp')`, parent)
	expectFail(t, tx, "nhóm cấp 1 trùng", `INSERT INTO categories (name) VALUES ('sắt thép')`)
	mustExec(t, tx, `INSERT INTO brands (name) VALUES ('Hoa Sen')`)
	expectFail(t, tx, "thương hiệu trùng", `INSERT INTO brands (name) VALUES ('hoa sen')`)
	mustExec(t, tx, `INSERT INTO attributes (name) VALUES ('ĐỘ DÀY')`)
	expectFail(t, tx, "thuộc tính trùng", `INSERT INTO attributes (name) VALUES ('độ dày')`)
}

// data-model.md product_codes.released_at, barcodes.released_at: trùng mã chưa giải phóng bị từ
// chối; mã đã giải phóng dùng lại được.
func TestMigrations_MaDuyNhatKhiChuaGiaiPhong(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	a := product(t, tx, f, "SH-2X4-12")
	b := product(t, tx, f, "SH-2X4-14")
	mustExec(t, tx, `INSERT INTO product_codes (code, product_id, kind) VALUES ('SH-2X4-12', $1, 'current')`, a)
	expectFail(t, tx, "mã trùng", `INSERT INTO product_codes (code, product_id, kind) VALUES ('SH-2X4-12', $1, 'former')`, b)
	mustExec(t, tx, `UPDATE product_codes SET released_at = now() WHERE product_id = $1`, a)
	mustExec(t, tx, `INSERT INTO product_codes (code, product_id, kind) VALUES ('SH-2X4-12', $1, 'former')`, b)

	mustExec(t, tx, `INSERT INTO barcodes (barcode, product_id) VALUES ('0893456789012', $1)`, a)
	expectFail(t, tx, "mã vạch trùng", `INSERT INTO barcodes (barcode, product_id) VALUES ('0893456789012', $1)`, b)
	mustExec(t, tx, `UPDATE barcodes SET released_at = now() WHERE product_id = $1`, a)
	mustExec(t, tx, `INSERT INTO barcodes (barcode, product_id) VALUES ('0893456789012', $1)`, b)
}

// data-model.md product_recipes (sửa 15/12/2026, FR-012): không là chính nó; nguyên liệu được là hàng
// chế biến, nhiều nguyên liệu; không ghi một nguyên liệu hai lần; không thành vòng.
func TestMigrations_CongThucKhongVong(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	phang := product(t, tx, f, "TON-HS-PHANG-4D")
	song := product(t, tx, f, "TON-HS-SV-4D")
	ngoi := product(t, tx, f, "TON-HS-SN-4D")
	expectFail(t, tx, "nguyên liệu là chính nó", `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $1, 1)`, phang)
	expectFail(t, tx, "số lượng 0", `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 0)`, song, phang)
	mustExec(t, tx, `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 1)`, song, phang)
	mustExec(t, tx, `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 1)`, ngoi, song)
	mustExec(t, tx, `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 0.5)`, ngoi, phang)
	expectFail(t, tx, "một nguyên liệu hai lần", `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 2)`, ngoi, phang)
	expectFail(t, tx, "vòng 2 hàng", `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 1)`, phang, song)
	expectFail(t, tx, "vòng 3 hàng", `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 1)`, phang, ngoi)
}

// data-model.md products.attr_signature: trùng toàn bộ thuộc tính trong nhóm cùng loại bị chặn,
// trừ hàng đã xóa.
func TestMigrations_TrungThuocTinhTrongNhom(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	fam := mustID(t, tx, `INSERT INTO product_families (code, name, category_id) VALUES ('SH-13X26-9', 'Sắt hộp', $1) RETURNING id`, f.cat)
	ins := `INSERT INTO products (code, name, category_id, base_unit_id, family_id, attr_signature) VALUES ($1, 'Sắt hộp', $2, $3, $4, 'do day=1.2mm')`
	mustExec(t, tx, ins, "SH-2X4-12", f.cat, f.unit, fam)
	expectFail(t, tx, "trùng thuộc tính", ins, "SH-2X4-12B", f.cat, f.unit, fam)
	mustExec(t, tx, `UPDATE products SET deleted_at = now() WHERE code = 'SH-2X4-12'`)
	mustExec(t, tx, ins, "SH-2X4-12C", f.cat, f.unit, fam)
}

// data-model.md products.status, products.weight_kg, product_units.big_side, product_units.factor.
func TestMigrations_GiaTriHopLe(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	expectFail(t, tx, "trạng thái lạ", `INSERT INTO products (code, name, category_id, base_unit_id, status) VALUES ('A', 'x', $1, $2, 'deleted')`, f.cat, f.unit)
	expectFail(t, tx, "trọng lượng 0", `INSERT INTO products (code, name, category_id, base_unit_id, weight_kg) VALUES ('A', 'x', $1, $2, 0)`, f.cat, f.unit)
	p := product(t, tx, f, "SH-2X4-12")
	m := mustID(t, tx, `INSERT INTO units (name) VALUES ('m') RETURNING id`)
	expectFail(t, tx, "big_side lạ", `INSERT INTO product_units (product_id, unit_id, big_side, factor) VALUES ($1, $2, 'small', 6)`, p, m)
	expectFail(t, tx, "N âm", `INSERT INTO product_units (product_id, unit_id, big_side, factor) VALUES ($1, $2, 'base', -6)`, p, m)
	mustExec(t, tx, `INSERT INTO product_units (product_id, unit_id, big_side, factor) VALUES ($1, $2, 'base', 6)`, p, m)
	expectFail(t, tx, "đơn vị trùng trong một hàng", `INSERT INTO product_units (product_id, unit_id, big_side, factor) VALUES ($1, $2, 'base', 3)`, p, m)
	expectFail(t, tx, "đơn vị quy đổi trùng đơn vị cơ bản", `INSERT INTO product_units (product_id, unit_id, big_side, factor) VALUES ($1, $2, 'base', 3)`, p, f.unit)
}

// data-model.md audit_log: chỉ thêm, không sửa, không xóa.
func TestMigrations_NhatKyKhongSuaXoa(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'create', 'product', 1)`, f.user)
	expectFail(t, tx, "sửa nhật ký", `UPDATE audit_log SET action = 'update'`)
	expectFail(t, tx, "xóa nhật ký", `DELETE FROM audit_log`)
	expectFail(t, tx, "truncate nhật ký", `TRUNCATE audit_log`)
	expectFail(t, tx, "hành động lạ", `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'hack', 'product', 1)`, f.user)
}

// data-model.md users.role, import_batches.status.
func TestMigrations_VaiTroVaTrangThaiNhap(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	expectFail(t, tx, "vai trò lạ", `INSERT INTO users (username, password_hash, role) VALUES ('x', 'x', 'admin')`)
	expectFail(t, tx, "tên đăng nhập trùng", `INSERT INTO users (username, password_hash, role) VALUES ('CHU_TEST', 'x', 'staff')`)
	expectFail(t, tx, "trạng thái nhập lạ", `INSERT INTO import_batches (created_by, file_name, file_content, status) VALUES ($1, 'a.xlsx', '\x00', 'done')`, f.user)
	mustExec(t, tx, `INSERT INTO import_batches (created_by, file_name, file_content) VALUES ($1, 'a.xlsx', '\x00')`, f.user)
}

// data-model.md login_events (FR-031, FR-035), sessions.last_seen_at.
func TestMigrations_NhatKyDangNhap(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	mustExec(t, tx, `INSERT INTO login_events (username, user_id, ip, result) VALUES ('chu_test', $1, '10.0.0.1', 'ok')`, f.user)
	mustExec(t, tx, `INSERT INTO login_events (username, ip, result) VALUES ('khong_co', '10.0.0.1', 'bad_password')`)
	expectFail(t, tx, "kết quả lạ", `INSERT INTO login_events (username, ip, result) VALUES ('a', '1', 'hack')`)
	expectFail(t, tx, "sửa nhật ký đăng nhập", `UPDATE login_events SET result = 'ok'`)
	expectFail(t, tx, "xóa nhật ký đăng nhập", `DELETE FROM login_events`)
	expectFail(t, tx, "truncate nhật ký đăng nhập", `TRUNCATE login_events`)
	mustExec(t, tx, `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ('\x01', $1, now() + interval '7 days')`, f.user)
	var seen bool
	if err := tx.QueryRow(context.Background(), `SELECT last_seen_at IS NOT NULL FROM sessions WHERE token_hash = '\x01'`).Scan(&seen); err != nil || !seen {
		t.Fatalf("last_seen_at phải có mặc định: %v", err)
	}
}

// data-model.md trusted_devices, login_events.result (locked_account).
func TestMigrations_MayQuen(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	u2 := mustID(t, tx, `INSERT INTO users (username, password_hash, role) VALUES ('thungan_test', 'x', 'staff') RETURNING id`)
	mustExec(t, tx, `INSERT INTO trusted_devices (device_hash, user_id, expires_at) VALUES ('\x01', $1, now() + interval '1 year')`, f.user)
	mustExec(t, tx, `INSERT INTO trusted_devices (device_hash, user_id, expires_at) VALUES ('\x01', $1, now() + interval '1 year')`, u2)
	expectFail(t, tx, "trùng máy + tài khoản", `INSERT INTO trusted_devices (device_hash, user_id, expires_at) VALUES ('\x01', $1, now())`, f.user)
	mustExec(t, tx, `INSERT INTO login_events (username, ip, result) VALUES ('chu_test', '1.1.1.1', 'locked_account')`)
}

// data-model.md images.key, product_images (FR-038, migration 00008): khóa ảnh 64 ký tự hex thường; ảnh
// của hàng có thứ tự từ 1, không trùng thứ tự, không hai lần cùng một ảnh; bỏ cột products.image_urls.
func TestMigrations_AnhHang(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	p := product(t, tx, f, "SH-2X4-12")
	key := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	key2 := "f123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	expectFail(t, tx, "khóa ảnh chữ hoa", `INSERT INTO images (key, width, height) VALUES ($1, 10, 10)`, "0123456789ABCDEF0123456789abcdef0123456789abcdef0123456789abcdef")
	expectFail(t, tx, "khóa ảnh ngắn", `INSERT INTO images (key, width, height) VALUES ('abc', 10, 10)`)
	mustExec(t, tx, `INSERT INTO images (key, width, height) VALUES ($1, 10, 10), ($2, 20, 20)`, key, key2)
	mustExec(t, tx, `INSERT INTO product_images (product_id, position, image_key, source_url, created_by)
		VALUES ($1, 1, $2, 'https://cdn.example/a.jpg', $3)`, p, key, f.user)
	expectFail(t, tx, "thứ tự 0", `INSERT INTO product_images (product_id, position, image_key, created_by) VALUES ($1, 0, $2, $3)`, p, key2, f.user)
	expectFail(t, tx, "trùng thứ tự", `INSERT INTO product_images (product_id, position, image_key, created_by) VALUES ($1, 1, $2, $3)`, p, key2, f.user)
	expectFail(t, tx, "cùng ảnh hai lần", `INSERT INTO product_images (product_id, position, image_key, created_by) VALUES ($1, 2, $2, $3)`, p, key, f.user)
	expectFail(t, tx, "ảnh không có trong kho", `INSERT INTO product_images (product_id, position, image_key, created_by) VALUES ($1, 2, $2, $3)`, p, "e"+key[1:], f.user)
	mustExec(t, tx, `INSERT INTO product_images (product_id, position, image_key, created_by) VALUES ($1, 2, $2, $3)`, p, key2, f.user)
	var n int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'products' AND column_name = 'image_urls' AND table_schema = current_schema()`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("products.image_urls phải bỏ: %d %v", n, err)
	}
}
