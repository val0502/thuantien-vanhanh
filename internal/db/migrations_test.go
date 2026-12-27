package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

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
		user: mustID(t, tx, `INSERT INTO users (username, password_hash, role_id) VALUES ('chu_test', 'x', (SELECT id FROM roles WHERE is_director)) RETURNING id`),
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

// data-model.md users.role_id (007; trước là users.role), import_batches.status.
func TestMigrations_VaiTroVaTrangThaiNhap(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	expectFail(t, tx, "vai trò không có", `INSERT INTO users (username, password_hash, role_id) VALUES ('x', 'x', -1)`)
	expectFail(t, tx, "tên đăng nhập trùng", `INSERT INTO users (username, password_hash, role_id) VALUES ('CHU_TEST', 'x', (SELECT id FROM roles WHERE name = 'Thu ngân'))`)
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
	u2 := mustID(t, tx, `INSERT INTO users (username, password_hash, role_id) VALUES ('thungan_test', 'x', (SELECT id FROM roles WHERE name = 'Thu ngân')) RETURNING id`)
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

// Migration 00012–00018 (specs/002-ban-hang-tai-quay/data-model.md) xuống về 00011 rồi lên lại không
// lỗi; dòng có sẵn (bảng giá retail, bộ đếm BH, TN, TR) có mặt sau khi lên lại.
func TestMigrations_BanHangXuongLen(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	latest, err := p.GetDBVersion(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if latest < 18 {
		t.Fatalf("migration mới nhất là %d, muốn ít nhất 18", latest)
	}
	if _, err := p.DownTo(ctx, 11); err != nil {
		t.Fatalf("xuống về 00011: %v", err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("lên lại: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM price_lists WHERE code = 'retail' AND name = 'Giá lẻ'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("bảng giá retail: %d dòng, %v", n, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM doc_counters WHERE prefix IN ('BH', 'TN', 'TR') AND last = 0`).Scan(&n); err != nil || n != 3 {
		t.Errorf("bộ đếm BH, TN, TR: %d dòng, %v", n, err)
	}
}

// saleFixture: hàng SH-3X6-12 có đơn vị cơ bản cây, một đơn bán BH000001 đã trả đủ 4.400.000.
type saleFixture struct {
	fixture
	product, order, line int64
}

func saleSetup(t *testing.T, tx pgx.Tx) saleFixture {
	f := setup(t, tx)
	s := saleFixture{fixture: f, product: product(t, tx, f, "SH-3X6-12")}
	s.order = mustID(t, tx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, discount_amount,
		charges_total, rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash, cash_given)
		VALUES ('BH000001', $1, (SELECT id FROM price_lists WHERE code = 'retail'), 4400000, 0, 0, 100, 'down', 0,
		4400000, 4400000, 4400000) RETURNING id`, f.user)
	s.line = mustID(t, tx, `INSERT INTO sale_lines (order_id, position, product_id, product_code, product_name,
		unit_name, qty, list_price, unit_price, discount_per_unit, amount)
		VALUES ($1, 1, $2, 'SH-3X6-12', 'Sắt hộp', 'cây', 22, 209000, 200000, 9000, 4400000) RETURNING id`, s.order, s.product)
	return s
}

// data-model.md price_list_items: giá, giá sàn ≥ 0, giá sàn ≤ giá lẻ, một dòng cho mỗi hàng + đơn vị +
// bảng giá (đơn vị cơ bản là NULL); products.allow_below_floor mặc định tắt.
func TestMigrations_Gia(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	p := product(t, tx, f, "SH-3X6-12")
	retail := mustID(t, tx, `SELECT id FROM price_lists WHERE code = 'retail'`)
	mustExec(t, tx, `INSERT INTO price_list_items (price_list_id, product_id, price, floor_price) VALUES ($1, $2, 209000, 200000)`, retail, p)
	expectFail(t, tx, "hai giá cho đơn vị cơ bản", `INSERT INTO price_list_items (price_list_id, product_id, price) VALUES ($1, $2, 1)`, retail, p)
	expectFail(t, tx, "giá sàn lớn hơn giá lẻ", `UPDATE price_list_items SET floor_price = 210000 WHERE product_id = $1`, p)
	expectFail(t, tx, "giá âm", `UPDATE price_list_items SET price = -1, floor_price = NULL WHERE product_id = $1`, p)
	mustExec(t, tx, `UPDATE price_list_items SET price = NULL WHERE product_id = $1`, p) // chưa có giá, vẫn có giá sàn
	var allow bool
	if err := tx.QueryRow(context.Background(), `SELECT allow_below_floor FROM products WHERE id = $1`, p).Scan(&allow); err != nil || allow {
		t.Errorf("allow_below_floor mặc định phải false: %v, %v", allow, err)
	}
}

// data-model.md settings, doc_counters.
func TestMigrations_ThietLap(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	mustExec(t, tx, `INSERT INTO settings (key, value, updated_by) VALUES ('sales.rounding_step', '100', $1)`, f.user)
	expectFail(t, tx, "thiết lập trùng khóa", `INSERT INTO settings (key, value, updated_by) VALUES ('sales.rounding_step', '500', $1)`, f.user)
	var last int64
	if err := tx.QueryRow(context.Background(), `UPDATE doc_counters SET last = last + 1 WHERE prefix = 'BH' RETURNING last`).Scan(&last); err != nil || last != 1 {
		t.Errorf("lấy số BH đầu tiên: %d, %v", last, err)
	}
}

// data-model.md sale_orders, sale_lines: khoản trả không vượt khách cần trả; số lượng > 0, tối đa 3 chữ
// số lẻ; mã đơn duy nhất.
func TestMigrations_DonBanRangBuoc(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	ins := `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, discount_amount, charges_total,
		rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash, paid_transfer, cash_given)
		VALUES ($1, $2, (SELECT id FROM price_lists WHERE code = 'retail'), 1000, 0, 0, 100, 'down', 0, 1000, $3, $4, $3)`
	expectFail(t, tx, "mã đơn trùng", ins, "BH000001", s.user, 0, 0)
	expectFail(t, tx, "trả vượt khách cần trả", ins, "BH000002", s.user, 600, 500)
	expectFail(t, tx, "chuyển khoản vượt khách cần trả", ins, "BH000003", s.user, 0, 1100)
	mustExec(t, tx, ins, "BH000004", s.user, 0, 0) // bán nợ toàn bộ
	line := `INSERT INTO sale_lines (order_id, position, product_id, product_code, product_name, unit_name,
		qty, unit_price, discount_per_unit, amount) VALUES ($1, 2, $2, 'SH-3X6-12', 'Sắt hộp', 'cây', $3, 1000, 0, 1000)`
	expectFail(t, tx, "số lượng 0", line, s.order, s.product, "0")
	expectFail(t, tx, "số lượng 4 chữ số lẻ", line, s.order, s.product, "1.0005")
	mustExec(t, tx, line, s.order, s.product, "1.824")

	// 00017: dòng chép câu quy đổi của đơn vị bán; đơn vị cơ bản thì không có câu.
	met := mustID(t, tx, `INSERT INTO units (name) VALUES ('mét') RETURNING id`)
	unit := mustID(t, tx, `INSERT INTO product_units (product_id, unit_id, big_side, factor)
		VALUES ($1, $2, 'base', 6) RETURNING id`, s.product, met)
	conv := `INSERT INTO sale_lines (order_id, position, product_id, product_unit_id, product_code, product_name, unit_name,
		unit_big_side, unit_factor, qty, unit_price, discount_per_unit, amount)
		VALUES ($1, $2, $3, $4, 'SH-3X6-12', 'Sắt hộp', 'mét', $5, $6, 1, 1000, 0, 1000)`
	expectFail(t, tx, "đơn vị quy đổi thiếu câu quy đổi", conv, s.order, 3, s.product, unit, nil, nil)
	expectFail(t, tx, "thiếu N", conv, s.order, 3, s.product, unit, "base", nil)
	expectFail(t, tx, "N bằng 0", conv, s.order, 3, s.product, unit, "base", "0")
	expectFail(t, tx, "bên lớn lạ", conv, s.order, 3, s.product, unit, "x", "6")
	expectFail(t, tx, "đơn vị cơ bản có câu quy đổi", conv, s.order, 3, s.product, nil, "base", "6")
	mustExec(t, tx, conv, s.order, 3, s.product, unit, "base", "6")
}

// Chứng từ bán hàng không sửa, không xóa (FR-016, SC-004, constitution IV); đơn chỉ được chuyển sang
// "đã hủy" một lần, đủ lý do.
func TestMigrations_ChungTuKhongSuaXoa(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	r := mustID(t, tx, `INSERT INTO receipts (code, order_id, method, amount, created_by) VALUES ('TN000001', $1, 'cash', 1000, $2) RETURNING id`, s.order, s.user)
	expectFail(t, tx, "sửa phiếu thu", `UPDATE receipts SET amount = 1 WHERE id = $1`, r)
	expectFail(t, tx, "xóa phiếu thu", `DELETE FROM receipts WHERE id = $1`, r)
	expectFail(t, tx, "phiếu thu 0 đồng", `INSERT INTO receipts (code, order_id, method, amount, created_by) VALUES ('TN000002', $1, 'cash', 0, $2)`, s.order, s.user)
	expectFail(t, tx, "hình thức lạ", `INSERT INTO receipts (code, order_id, method, amount, created_by) VALUES ('TN000003', $1, 'card', 10, $2)`, s.order, s.user)
	expectFail(t, tx, "sửa tổng đơn", `UPDATE sale_orders SET amount_due = 1 WHERE id = $1`, s.order)
	expectFail(t, tx, "sửa dòng đơn", `UPDATE sale_lines SET qty = 1 WHERE id = $1`, s.line)
	expectFail(t, tx, "xóa dòng đơn", `DELETE FROM sale_lines WHERE id = $1`, s.line)
	expectFail(t, tx, "xóa đơn", `DELETE FROM sale_orders WHERE id = $1`, s.order)
	expectFail(t, tx, "truncate đơn", `TRUNCATE sale_orders CASCADE`)
	expectFail(t, tx, "hủy không lý do", `UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = '' WHERE id = $1`, s.order, s.user)
	expectFail(t, tx, "hủy kèm sửa tiền", `UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = 'sai', amount_due = 0 WHERE id = $1`, s.order, s.user)
	mustExec(t, tx, `UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = 'lập sai hàng',
		cancel_refund = 4400000, cancel_refund_method = 'cash' WHERE id = $1`, s.order, s.user)
	expectFail(t, tx, "hủy lần hai", `UPDATE sale_orders SET cancel_reason = 'khác' WHERE id = $1`, s.order)
}

// data-model.md sale_returns: tổng cách hoàn bằng tiền trả; return_lines không sửa, không xóa.
func TestMigrations_PhieuTra(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	ins := `INSERT INTO sale_returns (code, order_id, created_by, goods_amount, rounding_adj, fee_pct, fee_amount, refund_total,
		applied_to_debt, refund_cash, refund_transfer, late, reason)
		VALUES ($1, $2, $3, 1000000, 0, 0, 0, 1000000, 0, $4, 0, false, '') RETURNING id`
	expectFail(t, tx, "cách hoàn không đủ tiền trả", ins, "TR000001", s.order, s.user, 900000)
	ret := mustID(t, tx, ins, "TR000002", s.order, s.user, 1000000)
	rl := mustID(t, tx, `INSERT INTO return_lines (return_id, sale_line_id, qty, amount) VALUES ($1, $2, 5, 1000000) RETURNING id`, ret, s.line)
	expectFail(t, tx, "sửa dòng trả", `UPDATE return_lines SET qty = 1 WHERE id = $1`, rl)
	expectFail(t, tx, "xóa phiếu trả", `DELETE FROM sale_returns WHERE id = $1`, ret)
	expectFail(t, tx, "trả quá hạn không lý do", `INSERT INTO sale_returns (code, order_id, created_by, goods_amount, rounding_adj, fee_pct,
		fee_amount, refund_total, applied_to_debt, refund_cash, refund_transfer, late, reason)
		VALUES ('TR000003', $1, $2, 0, 0, 0, 0, 0, 0, 0, 0, true, '')`, s.order, s.user)
}

// data-model.md sale_drafts: trạng thái paid khi và chỉ khi có order_id; một đơn chỉ từ một nháp.
func TestMigrations_DonNhap(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	d := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	mustExec(t, tx, `INSERT INTO sale_draft_lines (draft_id, position, product_id, qty, list_price) VALUES ($1, 1, $2, 22, 209000)`, d, s.product)
	mustExec(t, tx, `INSERT INTO sale_draft_charges (draft_id, name, amount) VALUES ($1, 'Phí giao', 50000)`, d)
	mustExec(t, tx, `UPDATE sale_draft_lines SET qty = 10 WHERE draft_id = $1`, d) // nháp sửa tự do
	expectFail(t, tx, "paid không có đơn", `UPDATE sale_drafts SET status = 'paid' WHERE id = $1`, d)
	expectFail(t, tx, "dòng nháp 4 chữ số lẻ", `INSERT INTO sale_draft_lines (draft_id, position, product_id, qty) VALUES ($1, 2, $2, 1.0001)`, d, s.product)
	mustExec(t, tx, `UPDATE sale_drafts SET status = 'paid', order_id = $2 WHERE id = $1`, d, s.order)
	d2 := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	expectFail(t, tx, "hai nháp cùng một đơn", `UPDATE sale_drafts SET status = 'paid', order_id = $2 WHERE id = $1`, d2, s.order)
	mustExec(t, tx, `DELETE FROM sale_draft_lines WHERE draft_id = $1`, d2)
}

// data-model.md "Nhật ký": các loại mới của bán hàng ghi được.
func TestMigrations_NhatKyBanHang(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	for _, et := range []string{"product_unit_price", "setting", "sale_order", "receipt", "sale_return", "sale_draft"} {
		mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'create', $2, 1)`, f.user, et)
	}
	mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'cancel', 'sale_order', 1)`, f.user)
}

// View sale_order_balances (data-model.md, FR-026): còn nợ = khách cần trả − đã trả lúc bán − phiếu thu −
// trả hàng trừ nợ; đơn hủy không còn nợ.
func TestMigrations_ConNo(t *testing.T) {
	tx := testkit.Tx(t)
	f := setup(t, tx)
	o := mustID(t, tx, `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, discount_amount, charges_total,
		rounding_step, rounding_mode, rounding_adj, amount_due, paid_cash, cash_given)
		VALUES ('BH000009', $1, (SELECT id FROM price_lists WHERE code = 'retail'), 1284567, 0, 0, 100, 'down', -67, 1284500, 500000, 500000) RETURNING id`, f.user)
	mustExec(t, tx, `INSERT INTO receipts (code, order_id, method, amount, created_by) VALUES ('TN000009', $1, 'transfer', 300000, $2)`, o, f.user)
	mustExec(t, tx, `INSERT INTO sale_returns (code, order_id, created_by, goods_amount, rounding_adj, fee_pct, fee_amount, refund_total,
		applied_to_debt, refund_cash, refund_transfer, late, reason)
		VALUES ('TR000009', $1, $2, 100000, 0, 0, 0, 100000, 100000, 0, 0, false, '')`, o, f.user)
	var debt int64
	if err := tx.QueryRow(context.Background(), `SELECT debt FROM sale_order_balances WHERE order_id = $1`, o).Scan(&debt); err != nil || debt != 384500 {
		t.Fatalf("còn nợ = %d, %v; muốn 384.500", debt, err)
	}
	mustExec(t, tx, `UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = 'sai',
		cancel_refund = 800000, cancel_refund_method = 'cash' WHERE id = $1`, o, f.user)
	if err := tx.QueryRow(context.Background(), `SELECT debt FROM sale_order_balances WHERE order_id = $1`, o).Scan(&debt); err != nil || debt != 0 {
		t.Fatalf("đơn hủy còn nợ = %d, %v; muốn 0", debt, err)
	}
}

// Review Phase 2: nháp đã thanh toán hoặc đã xóa không sửa được (cả dòng, thu khác, trạng thái).
func TestMigrations_NhapDaXongKhongSua(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	d := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	l := mustID(t, tx, `INSERT INTO sale_draft_lines (draft_id, position, product_id, qty) VALUES ($1, 1, $2, 22) RETURNING id`, d, s.product)
	mustExec(t, tx, `UPDATE sale_drafts SET status = 'paid', order_id = $2 WHERE id = $1`, d, s.order)
	expectFail(t, tx, "sửa dòng nháp đã thanh toán", `UPDATE sale_draft_lines SET qty = 1 WHERE id = $1`, l)
	expectFail(t, tx, "thêm dòng nháp đã thanh toán", `INSERT INTO sale_draft_lines (draft_id, position, product_id, qty) VALUES ($1, 2, $2, 1)`, d, s.product)
	expectFail(t, tx, "xóa dòng nháp đã thanh toán", `DELETE FROM sale_draft_lines WHERE id = $1`, l)
	expectFail(t, tx, "thêm thu khác nháp đã thanh toán", `INSERT INTO sale_draft_charges (draft_id, name, amount) VALUES ($1, 'Phí giao', 1)`, d)
	expectFail(t, tx, "mở lại nháp đã thanh toán", `UPDATE sale_drafts SET status = 'open', order_id = NULL WHERE id = $1`, d)
	expectFail(t, tx, "sửa ghi chú nháp đã thanh toán", `UPDATE sale_drafts SET note = 'x' WHERE id = $1`, d)
	d2 := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	mustExec(t, tx, `UPDATE sale_drafts SET status = 'deleted', deleted_at = now(), deleted_by = $2 WHERE id = $1`, d2, s.user)
	expectFail(t, tx, "mở lại nháp đã xóa", `UPDATE sale_drafts SET status = 'open', deleted_at = NULL, deleted_by = NULL WHERE id = $1`, d2)
	expectFail(t, tx, "thêm dòng nháp đã xóa", `INSERT INTO sale_draft_lines (draft_id, position, product_id, qty) VALUES ($1, 1, $2, 1)`, d2, s.product)
}

// Review Phase 2: không thu tiền, không trả hàng trên đơn đã hủy; view tính nợ trả số nguyên.
func TestMigrations_DonHuyKhongThuKhongTra(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	mustExec(t, tx, `UPDATE sale_orders SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = 'sai',
		cancel_refund = 4400000, cancel_refund_method = 'cash' WHERE id = $1`, s.order, s.user)
	expectFail(t, tx, "phiếu thu đơn hủy", `INSERT INTO receipts (code, order_id, method, amount, created_by) VALUES ('TN000001', $1, 'cash', 1, $2)`, s.order, s.user)
	expectFail(t, tx, "phiếu trả đơn hủy", `INSERT INTO sale_returns (code, order_id, created_by, goods_amount, rounding_adj, fee_pct, fee_amount,
		refund_total, applied_to_debt, refund_cash, refund_transfer, late, reason)
		VALUES ('TR000001', $1, $2, 0, 0, 0, 0, 0, 0, 0, 0, false, '')`, s.order, s.user)
	var typ string
	if err := tx.QueryRow(context.Background(), `SELECT pg_typeof(debt)::text || ',' || pg_typeof(receipts_total)::text || ',' ||
		pg_typeof(returns_to_debt)::text || ',' || pg_typeof(paid_at_sale)::text FROM sale_order_balances LIMIT 1`).Scan(&typ); err != nil {
		t.Fatal(err)
	}
	if typ != "bigint,bigint,bigint,bigint" {
		t.Errorf("kiểu cột view nợ = %s, muốn bigint", typ)
	}
}

// 00020, phiếu đổi trả gắn đơn cũ (data-model.md sale_returns, sale_lines.return_id; FR-026, FR-040–FR-042):
// chênh dương thì khách trả thêm (làm tròn), không hoàn; chênh âm thì hoàn đúng số chênh; hàng mới là dòng
// của đơn gốc có return_id; phần khách trả thêm chưa trả cộng vào nợ đơn gốc.
func TestMigrations_PhieuDoiTra(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	var n int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'sale_orders' AND column_name IN ('paid_return_credit', 'return_credit_id')`).Scan(&n); err != nil || n != 0 {
		t.Errorf("sale_orders còn %d cột giữ tiền phiếu trả, %v", n, err)
	}
	ins := `INSERT INTO sale_returns (code, order_id, created_by, goods_amount, rounding_adj, fee_pct, fee_amount, refund_total,
		new_goods_total, extra_due, extra_rounding_step, extra_rounding_mode, extra_rounding_adj, paid_cash, paid_transfer,
		cash_given, change_given, applied_to_debt, refund_cash, refund_transfer, late, reason)
		VALUES ($1, $2, $3, 1000000, 0, 0, 0, 1000000, $4, $5, 100, 'down', $6, $7, 0, $7, 0, 0, $8, 0, false, '') RETURNING id`
	// Đắt hơn: 1.284.567 − 1.000.000 = 284.567, làm tròn xuống 284.500; trả 200.000, nợ đơn gốc thêm 84.500.
	expectFail(t, tx, "khách trả thêm sai số", ins, "TR000001", s.order, s.user, 1284567, 284567, -67, 0, 0)
	expectFail(t, tx, "chênh dương mà có hoàn", ins, "TR000002", s.order, s.user, 1284567, 284500, -67, 0, 1000)
	expectFail(t, tx, "trả vượt khách trả thêm", ins, "TR000003", s.order, s.user, 1284567, 284500, -67, 284501, 0)
	ret := mustID(t, tx, ins, "TR000004", s.order, s.user, 1284567, 284500, -67, 200000, 0)
	var debt int64
	if err := tx.QueryRow(context.Background(), `SELECT debt FROM sale_order_balances WHERE order_id = $1`, s.order).Scan(&debt); err != nil || debt != 84500 {
		t.Errorf("nợ đơn gốc sau phiếu đổi đắt hơn = %d, %v; muốn 84.500", debt, err)
	}
	// Rẻ hơn: 800.000 − 1.000.000 = −200.000: hoàn đúng 200.000, không có khách trả thêm.
	expectFail(t, tx, "hoàn sai số chênh", ins, "TR000005", s.order, s.user, 800000, 0, 0, 0, 1000000)
	expectFail(t, tx, "chênh âm mà có làm tròn", ins, "TR000006", s.order, s.user, 800000, 0, -67, 0, 200000)
	expectFail(t, tx, "chênh âm mà khách trả thêm", ins, "TR000007", s.order, s.user, 800000, 0, 0, 1000, 200000)
	mustID(t, tx, ins, "TR000008", s.order, s.user, 800000, 0, 0, 0, 200000)

	// Hàng mới: dòng của đơn gốc có return_id, đánh số riêng trong phiếu; không sửa, không xóa.
	line := `INSERT INTO sale_lines (order_id, return_id, position, product_id, product_code, product_name, unit_name,
		qty, unit_price, discount_per_unit, amount) VALUES ($1, $2, $3, $4, 'SH-3X6-12', 'Sắt hộp', 'cây', 1, 1284567, 0, 1284567) RETURNING id`
	nl := mustID(t, tx, line, s.order, ret, 1, s.product)
	expectFail(t, tx, "trùng thứ tự trong phiếu", line, s.order, ret, 1, s.product)
	expectFail(t, tx, "trùng thứ tự dòng đơn", `INSERT INTO sale_lines (order_id, position, product_id, product_code, product_name,
		unit_name, qty, unit_price, discount_per_unit, amount) VALUES ($1, 1, $2, 'SH-3X6-12', 'Sắt hộp', 'cây', 1, 1, 0, 1)`, s.order, s.product)
	expectFail(t, tx, "sửa dòng hàng mới", `UPDATE sale_lines SET qty = 2 WHERE id = $1`, nl)
	expectFail(t, tx, "sửa phiếu đổi trả", `UPDATE sale_returns SET paid_cash = 0 WHERE id = $1`, ret)
}

// 00022, quy cách (data-model.md line_pieces, FR-083): đoạn thuộc đúng một dòng (nháp hoặc hóa đơn); kích
// thước, số > 0, tối đa 3 chữ số lẻ; kiểu đúng bốn loại và có đủ cột của kiểu; đoạn của dòng nháp sửa, xóa
// tự do (theo dòng nháp); đoạn của dòng hóa đơn không sửa, không xóa. Bắt: thiếu CHECK một-trong-hai; kiểu
// len thiếu dài vẫn lưu; trigger khóa nhầm cả đoạn nháp.
func TestMigrations_QuyCach(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	d := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	dl := mustID(t, tx, `INSERT INTO sale_draft_lines (draft_id, position, product_id, qty) VALUES ($1, 1, $2, 32.4) RETURNING id`, d, s.product)
	ins := `INSERT INTO line_pieces (draft_line_id, sale_line_id, position, kind, length_m, width_m, height_m, count, label)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`
	p1 := mustID(t, tx, ins, dl, nil, 1, "len", 3.3, nil, nil, 8, nil)
	mustID(t, tx, ins, dl, nil, 2, "area", 2, 1.2, nil, 5, nil)
	mustID(t, tx, ins, dl, nil, 3, "vol", 2, 1, 0.5, 1, nil)
	mustID(t, tx, ins, dl, nil, 4, "text", nil, nil, nil, 2.5, "cắt 2m")
	expectFail(t, tx, "không thuộc dòng nào", ins, nil, nil, 5, "len", 1, nil, nil, 1, nil)
	expectFail(t, tx, "thuộc cả hai", ins, dl, s.line, 5, "len", 1, nil, nil, 1, nil)
	expectFail(t, tx, "kiểu lạ", ins, dl, nil, 5, "weight", 1, nil, nil, 1, nil)
	expectFail(t, tx, "len thiếu dài", ins, dl, nil, 5, "len", nil, nil, nil, 1, nil)
	expectFail(t, tx, "area thiếu rộng", ins, dl, nil, 5, "area", 2, nil, nil, 1, nil)
	expectFail(t, tx, "vol thiếu cao", ins, dl, nil, 5, "vol", 2, 1, nil, 1, nil)
	expectFail(t, tx, "text thiếu chữ", ins, dl, nil, 5, "text", nil, nil, nil, 1, nil)
	expectFail(t, tx, "dài 0", ins, dl, nil, 5, "len", 0, nil, nil, 1, nil)
	expectFail(t, tx, "dài 4 chữ số lẻ", ins, dl, nil, 5, "len", 1.0001, nil, nil, 1, nil)
	expectFail(t, tx, "số âm", ins, dl, nil, 5, "len", 1, nil, nil, -1, nil)
	expectFail(t, tx, "trùng thứ tự", ins, dl, nil, 1, "len", 1, nil, nil, 1, nil)
	mustExec(t, tx, `UPDATE line_pieces SET count = 9 WHERE id = $1`, p1) // nháp sửa tự do
	mustExec(t, tx, `DELETE FROM sale_draft_lines WHERE id = $1`, dl)     // xóa dòng nháp kéo theo đoạn
	var n int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM line_pieces WHERE draft_line_id = $1`, dl).Scan(&n); err != nil || n != 0 {
		t.Errorf("xóa dòng nháp còn %d đoạn, %v", n, err)
	}
	dp := mustID(t, tx, ins, mustID(t, tx, `INSERT INTO sale_draft_lines (draft_id, position, product_id, qty) VALUES ($1, 9, $2, 1) RETURNING id`, d, s.product), nil, 1, "len", 1, nil, nil, 1, nil)
	expectFail(t, tx, "chuyển đoạn nháp sang dòng hóa đơn", `UPDATE line_pieces SET draft_line_id = NULL, sale_line_id = $2 WHERE id = $1`, dp, s.line)
	sp := mustID(t, tx, ins, nil, s.line, 1, "len", 3.3, nil, nil, 8, nil)
	expectFail(t, tx, "sửa đoạn của hóa đơn", `UPDATE line_pieces SET count = 9 WHERE id = $1`, sp)
	expectFail(t, tx, "xóa đoạn của hóa đơn", `DELETE FROM line_pieces WHERE id = $1`, sp)
}

// specs/003-khach-hang/data-model.md: customers, cột khách trên đơn, nháp; bộ đếm KH; nhật ký khách.
func TestMigrations_Khach(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	ctx := context.Background()
	cust := mustID(t, tx, `INSERT INTO customers (code, name, phone, created_at, created_by)
		VALUES ('KH000019', 'Chủ nhà A', '0900 000 019', now(), $1) RETURNING id`, s.user)
	thau := mustID(t, tx, `INSERT INTO customers (code, name, is_contractor, created_at, created_by)
		VALUES ('KH000003', 'Thầu B', true, now(), $1) RETURNING id`, s.user)
	// Mã cũ dạng số điện thoại vẫn nhập được (tiêu chí 6.4).
	mustExec(t, tx, `INSERT INTO customers (code, name, created_at, created_by) VALUES ('0900000001', 'Khách mã cũ', now(), $1)`, s.user)
	expectFail(t, tx, "mã trùng", `INSERT INTO customers (code, name, created_at, created_by) VALUES ('KH000019', 'X', now(), $1)`, s.user)
	expectFail(t, tx, "mã có khoảng trắng", `INSERT INTO customers (code, name, created_at, created_by) VALUES ('KH 1', 'X', now(), $1)`, s.user)
	expectFail(t, tx, "mã trống", `INSERT INTO customers (code, name, created_at, created_by) VALUES ('', 'X', now(), $1)`, s.user)
	expectFail(t, tx, "tên toàn khoảng trắng", `INSERT INTO customers (code, name, created_at, created_by) VALUES ('KH000900', '  ', now(), $1)`, s.user)
	expectFail(t, tx, "tên 121 ký tự", `INSERT INTO customers (code, name, created_at, created_by) VALUES ('KH000901', repeat('a', 121), now(), $1)`, s.user)
	var digits string
	if err := tx.QueryRow(ctx, `SELECT phone_digits FROM customers WHERE id = $1`, cust).Scan(&digits); err != nil || digits != "0900000019" {
		t.Errorf("phone_digits = %q, %v; muốn 0900000019", digits, err)
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM doc_counters WHERE prefix = 'KH' AND last = 0`).Scan(&n); err != nil || n != 1 {
		t.Errorf("bộ đếm KH: %d dòng, %v", n, err)
	}

	// Đơn cũ (khách lẻ) vẫn hợp lệ; đơn có khách phải có bản chép; thầu khác khách.
	order := func(code string) string {
		return `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step, rounding_mode,
			rounding_adj, amount_due, customer_id, contractor_id, customer_code, customer_name, customer_phone, customer_address)
			VALUES ('` + code + `', ` + "$1" + `, (SELECT id FROM price_lists WHERE code = 'retail'), 100, 100, 'down', 0, 100,
			$2, $3, $4, $4, '', '')`
	}
	expectFail(t, tx, "đơn có khách thiếu bản chép", order("BH000002"), s.user, cust, nil, nil)
	expectFail(t, tx, "khách lẻ mà có bản chép", order("BH000003"), s.user, nil, nil, "KH000019")
	expectFail(t, tx, "thầu trùng khách", order("BH000004"), s.user, cust, cust, "KH000019")
	expectFail(t, tx, "khách không tồn tại", order("BH000005"), s.user, int64(999999), nil, "KH999999")
	mustExec(t, tx, order("BH000006"), s.user, cust, thau, "KH000019")

	d := mustID(t, tx, `INSERT INTO sale_drafts (created_by, customer_id, contractor_id) VALUES ($1, $2, $3) RETURNING id`, s.user, thau, nil)
	expectFail(t, tx, "nháp thầu trùng khách", `UPDATE sale_drafts SET contractor_id = customer_id WHERE id = $1`, d)
	mustExec(t, tx, `UPDATE sale_drafts SET reserved_code = 'BH000007', revision = revision + 1 WHERE id = $1`, d)
	d2 := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	expectFail(t, tx, "hai nháp giữ cùng mã", `UPDATE sale_drafts SET reserved_code = 'BH000007' WHERE id = $1`, d2)

	// Xóa khách: có hóa đơn (làm khách hoặc làm thầu) thì bị chặn; chỉ có nháp đã xóa thì được, nháp mất khách.
	expectFail(t, tx, "xóa khách có hóa đơn", `DELETE FROM customers WHERE id = $1`, cust)
	expectFail(t, tx, "xóa thầu có trên hóa đơn", `DELETE FROM customers WHERE id = $1`, thau)
	k := mustID(t, tx, `INSERT INTO customers (code, name, created_at, created_by) VALUES ('KH000020', 'Tạo nhầm', now(), $1) RETURNING id`, s.user)
	d3 := mustID(t, tx, `INSERT INTO sale_drafts (created_by, customer_id) VALUES ($1, $2) RETURNING id`, s.user, k)
	expectFail(t, tx, "xóa khách có nháp đang mở", `DELETE FROM customers WHERE id = $1`, k)
	k2 := mustID(t, tx, `INSERT INTO customers (code, name, is_contractor, created_at, created_by) VALUES ('KH000021', 'Thầu nhầm', true, now(), $1) RETURNING id`, s.user)
	mustExec(t, tx, `INSERT INTO sale_drafts (created_by, contractor_id) VALUES ($1, $2)`, s.user, k2)
	expectFail(t, tx, "xóa thầu có trên nháp đang mở", `DELETE FROM customers WHERE id = $1`, k2)
	mustExec(t, tx, `UPDATE sale_drafts SET status = 'deleted', deleted_at = now(), deleted_by = $2 WHERE id = $1`, d3, s.user)
	mustExec(t, tx, `DELETE FROM customers WHERE id = $1`, k)
	expectFail(t, tx, "nháp đã xóa vẫn không sửa được", `UPDATE sale_drafts SET note = 'x' WHERE id = $1`, d3)
	mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'update', 'customer', $2)`, s.user, cust)
}

// specs/004-giao-hang/data-model.md (T001): xe, người đi giao, thông tin giao, chuyến, phụ, phiếu thu theo chuyến.
func TestMigrations_GiaoHang(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	ctx := context.Background()

	// Nháp cũ mặc định Khách lấy; cách giao lạ bị chặn; Xe thu âm bị chặn.
	d := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	var method string
	if err := tx.QueryRow(ctx, `SELECT ship_method FROM sale_drafts WHERE id = $1`, d).Scan(&method); err != nil || method != "pickup" {
		t.Errorf("ship_method mặc định %q, %v; muốn pickup", method, err)
	}
	expectFail(t, tx, "cách giao lạ", `UPDATE sale_drafts SET ship_method = 'bike' WHERE id = $1`, d)
	expectFail(t, tx, "nháp Xe thu âm", `UPDATE sale_drafts SET ship_carrier_fee = -1 WHERE id = $1`, d)
	mustExec(t, tx, `UPDATE sale_drafts SET ship_method = 'outside', ship_address = 'Ấp 3', ship_phone = '0900', ship_date = '2026-12-25', ship_carrier = 'Anh Tám', ship_carrier_fee = 60000 WHERE id = $1`, d)

	// Xe: biển số trùng (hoa thường, khoảng trắng) bị chặn; khác dấu gạch thì khác xe.
	car := mustID(t, tx, `INSERT INTO vehicles (plate, name) VALUES ('67C-123.45', 'Xe tải nhỏ') RETURNING id`)
	expectFail(t, tx, "biển số trùng hoa thường, khoảng trắng", `INSERT INTO vehicles (plate) VALUES (' 67c-123.45 ')`)
	expectFail(t, tx, "biển số trống", `INSERT INTO vehicles (plate) VALUES ('  ')`)
	mustExec(t, tx, `INSERT INTO vehicles (plate) VALUES ('67C-12345')`)
	spare := mustID(t, tx, `INSERT INTO vehicles (plate) VALUES ('67H-111.22') RETURNING id`)
	drv := mustID(t, tx, `INSERT INTO employees (name, phone, job_id) VALUES ('Tài', '0900 100 001', (SELECT id FROM jobs WHERE name = 'Tài xế')) RETURNING id`)
	helper := mustID(t, tx, `INSERT INTO employees (name, job_id) VALUES ('Hậu', (SELECT id FROM jobs WHERE name = 'Phụ xe')) RETURNING id`)
	expectFail(t, tx, "tên người trống", `INSERT INTO employees (name, job_id) VALUES (' ', (SELECT id FROM jobs WHERE name = 'Phụ xe'))`)

	// Thông tin giao: thiếu địa chỉ, SĐT, cách giao Khách lấy bị chặn.
	ins := `INSERT INTO deliveries (order_id, method, address, receiver, phone, ship_date) VALUES ($1, $2, $3, '', $4, '2026-12-25')`
	expectFail(t, tx, "thiếu địa chỉ", ins, s.order, "own", " ", "0900")
	expectFail(t, tx, "thiếu SĐT", ins, s.order, "own", "Ấp 3", "")
	// 00027 (quyết định 36): 'pickup' là chuyến hẹn lấy, hợp lệ; xem TestMigrations_GiaoHang2.
	expectFail(t, tx, "cách giao lạ", ins, s.order, "bike", "Ấp 3", "0900")
	mustExec(t, tx, ins, s.order, "own", "Ấp 3", "0900")

	// Chuyến: bước phải có lúc, ai của bước đó và các bước trước; một đơn một chuyến (GĐ1).
	trip := mustID(t, tx, `INSERT INTO delivery_trips (order_id) VALUES ($1) RETURNING id`, s.order)
	expectFail(t, tx, "hai chuyến một đơn", `INSERT INTO delivery_trips (order_id) VALUES ($1)`, s.order)
	expectFail(t, tx, "Đang giao thiếu lúc xe đi", `UPDATE delivery_trips SET step = 'on_road', prepared_at = now(), prepared_by = $2 WHERE id = $1`, trip, s.user)
	expectFail(t, tx, "Chờ soạn mà có lúc giao xong", `UPDATE delivery_trips SET delivered_at = now(), delivered_by = $2 WHERE id = $1`, trip, s.user)
	expectFail(t, tx, "Đã giao bỏ qua soạn, đi", `UPDATE delivery_trips SET step = 'delivered', delivered_at = now(), delivered_by = $2 WHERE id = $1`, trip, s.user)
	expectFail(t, tx, "liên ký khi chưa giao", `UPDATE delivery_trips SET signed_at = now(), signed_by = $2 WHERE id = $1`, trip, s.user)
	expectFail(t, tx, "Xe thu âm", `UPDATE delivery_trips SET carrier_fee = -5 WHERE id = $1`, trip)
	mustExec(t, tx, `UPDATE delivery_trips SET step = 'delivered', vehicle_id = $3, driver_id = $4,
		prepared_at = now(), prepared_by = $2, departed_at = now(), departed_by = $2, delivered_at = now(), delivered_by = $2,
		signed_at = now(), signed_by = $2 WHERE id = $1`, trip, s.user, car, drv)
	mustExec(t, tx, `INSERT INTO trip_helpers (trip_id, courier_id) VALUES ($1, $2)`, trip, helper)
	expectFail(t, tx, "phụ trùng hai lần", `INSERT INTO trip_helpers (trip_id, courier_id) VALUES ($1, $2)`, trip, helper)

	// Xóa xe, người đã đi chuyến bị chặn; chưa đi thì xóa được.
	expectFail(t, tx, "xóa xe đã đi chuyến", `DELETE FROM vehicles WHERE id = $1`, car)
	expectFail(t, tx, "xóa tài xế đã đi chuyến", `DELETE FROM employees WHERE id = $1`, drv)
	expectFail(t, tx, "xóa phụ đã đi chuyến", `DELETE FROM employees WHERE id = $1`, helper)
	mustExec(t, tx, `DELETE FROM vehicles WHERE id = $1`, spare)

	// Phiếu thu ghi chuyến; nhật ký nhận các loại mới.
	mustExec(t, tx, `INSERT INTO receipts (code, order_id, method, amount, created_by, trip_id) VALUES ('TN000001', $1, 'cash', 1, $2, $3)`, s.order, s.user, trip)
	for _, e := range []string{"delivery", "trip", "vehicle", "courier"} {
		mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'update', $2, 1)`, s.user, e)
	}
}

// 00027, specs/004-giao-hang phần thêm 2 (câu chuyện 7, 9): người đi giao trên nháp, Hẹn lấy.
func TestMigrations_GiaoHang2(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	ctx := context.Background()
	car := mustID(t, tx, `INSERT INTO vehicles (plate) VALUES ('67C-123.45') RETURNING id`)
	drv := mustID(t, tx, `INSERT INTO employees (name, job_id) VALUES ('Tài', (SELECT id FROM jobs WHERE name = 'Tài xế')) RETURNING id`)
	d := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	var helpers []int64
	if err := tx.QueryRow(ctx, `SELECT ship_helpers FROM sale_drafts WHERE id = $1`, d).Scan(&helpers); err != nil || len(helpers) != 0 {
		t.Errorf("ship_helpers mặc định %v, %v; muốn rỗng", helpers, err)
	}
	mustExec(t, tx, `UPDATE sale_drafts SET ship_method = 'later' WHERE id = $1`, d)
	mustExec(t, tx, `UPDATE sale_drafts SET ship_method = 'own', ship_vehicle_id = $2, ship_driver_id = $3, ship_helpers = ARRAY[$3]::bigint[] WHERE id = $1`, d, car, drv)
	expectFail(t, tx, "nháp chọn xe không có", `UPDATE sale_drafts SET ship_vehicle_id = 999999 WHERE id = $1`, d)
	expectFail(t, tx, "nháp chọn tài xế không có", `UPDATE sale_drafts SET ship_driver_id = 999999 WHERE id = $1`, d)
	expectFail(t, tx, "cách giao nháp lạ", `UPDATE sale_drafts SET ship_method = 'bike' WHERE id = $1`, d)

	ins := `INSERT INTO deliveries (order_id, method, address, phone, ship_date) VALUES ($1, $2, $3, $4, '2026-12-25')`
	mustExec(t, tx, `SAVEPOINT a`)
	mustExec(t, tx, ins, s.order, "pickup", "", "") // hẹn lấy: không cần địa chỉ, số
	mustExec(t, tx, `ROLLBACK TO SAVEPOINT a`)
	expectFail(t, tx, "Xe nhà thiếu địa chỉ", ins, s.order, "own", " ", "0900")
	expectFail(t, tx, "Xe ngoài thiếu SĐT", ins, s.order, "outside", "Ấp 3", " ")
	expectFail(t, tx, "hẹn lấy địa chỉ quá dài", ins, s.order, "pickup", strings.Repeat("a", 301), "")
	mustExec(t, tx, ins, s.order, "own", "Ấp 3", "0900")
	expectFail(t, tx, "đổi sang Xe nhà mà xóa địa chỉ", `UPDATE deliveries SET address = '' WHERE order_id = $1`, s.order)
	mustExec(t, tx, `UPDATE deliveries SET method = 'pickup', address = '', phone = '' WHERE order_id = $1`, s.order)
}

// 00028, specs/005-don-dat/data-model.md (T001): đơn đặt, dòng, bớt hàng, tiền đơn đặt, phần giao, chuyến xe,
// hóa đơn phần trên sale_orders.
func TestMigrations_DonDat(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	retail := `(SELECT id FROM price_lists WHERE code = 'retail')`
	insB := `INSERT INTO bookings (code, created_by, price_list_id, ship_method, ship_address, ship_phone, ship_date,
		goods_total, charges_total, rounding_step, rounding_mode, rounding_adj, amount_due)
		VALUES ($1, $2, ` + retail + `, $3, $4, $5, '2026-12-25', 4400000, 0, 100, 'down', 0, 4400000) RETURNING id`

	// bookings.code: BH……, không đuôi; giao Xe nhà phải có địa chỉ, số; hẹn lấy thì không cần.
	expectFail(t, tx, "mã đơn đặt có đuôi", insB, "BH000012-1", s.user, "own", "Ấp 3", "0900")
	expectFail(t, tx, "mã đơn đặt sai", insB, "DD000012", s.user, "own", "Ấp 3", "0900")
	expectFail(t, tx, "Xe nhà thiếu địa chỉ", insB, "BH000012", s.user, "own", " ", "0900")
	expectFail(t, tx, "Xe ngoài thiếu số", insB, "BH000012", s.user, "outside", "Ấp 3", "")
	expectFail(t, tx, "Lấy ngay không là đơn đặt", insB, "BH000012", s.user, "now", "", "")
	b := mustID(t, tx, insB, "BH000012", s.user, "own", "Ấp 3", "0900")
	expectFail(t, tx, "mã đơn đặt trùng", insB, "BH000012", s.user, "pickup", "", "")
	pk := mustID(t, tx, insB, "BH000013", s.user, "pickup", "", "")

	// bookings.status: đóng phải có lúc, ai; Khách không lấy phải có lý do.
	expectFail(t, tx, "trạng thái lạ", `UPDATE bookings SET status = 'x' WHERE id = $1`, b)
	expectFail(t, tx, "xong mà không có lúc đóng", `UPDATE bookings SET status = 'done' WHERE id = $1`, b)
	expectFail(t, tx, "khách không lấy thiếu lý do", `UPDATE bookings SET status = 'no_take', closed_at = now(), closed_by = $2, close_reason = ' ' WHERE id = $1`, pk, s.user)
	mustExec(t, tx, `SAVEPOINT a`)
	mustExec(t, tx, `UPDATE bookings SET status = 'no_take', closed_at = now(), closed_by = $2, close_reason = 'đổi ý' WHERE id = $1`, pk, s.user)
	mustExec(t, tx, `ROLLBACK TO SAVEPOINT a`)

	// booking_lines: số đặt > 0, đã bớt không quá số đặt.
	insL := `INSERT INTO booking_lines (booking_id, position, product_id, product_code, product_name, unit_name,
		qty, unit_price, amount) VALUES ($1, $2, $3, 'SH-3X6-12', 'Sắt hộp', 'cây', $4, 200000, 4400000) RETURNING id`
	expectFail(t, tx, "số đặt 0", insL, b, 1, s.product, "0")
	line := mustID(t, tx, insL, b, 1, s.product, "22")
	expectFail(t, tx, "hai dòng cùng vị trí", insL, b, 1, s.product, "1")
	expectFail(t, tx, "bớt quá số đặt", `UPDATE booking_lines SET reduced_qty = 23 WHERE id = $1`, line)
	expectFail(t, tx, "bớt âm", `UPDATE booking_lines SET reduced_qty = -1 WHERE id = $1`, line)
	mustExec(t, tx, `UPDATE booking_lines SET reduced_qty = 2 WHERE id = $1`, line)

	// booking_reductions: lý do bắt buộc.
	expectFail(t, tx, "bớt thiếu lý do", `INSERT INTO booking_reductions (booking_id, created_by, reason, kind) VALUES ($1, $2, ' ', 'reduce')`, b, s.user)
	red := mustID(t, tx, `INSERT INTO booking_reductions (booking_id, created_by, reason, kind) VALUES ($1, $2, 'khách đổi ý', 'reduce') RETURNING id`, b, s.user)
	expectFail(t, tx, "dòng bớt số 0", `INSERT INTO booking_reduction_lines (reduction_id, booking_line_id, qty, amount) VALUES ($1, $2, 0, 0)`, red, line)
	mustExec(t, tx, `INSERT INTO booking_reduction_lines (reduction_id, booking_line_id, qty, amount) VALUES ($1, $2, 2, 400000)`, red, line)

	// booking_payments: mã TN, loại, cách trả, số dương.
	insP := `INSERT INTO booking_payments (code, booking_id, kind, method, amount, created_by) VALUES ($1, $2, $3, $4, $5, $6)`
	expectFail(t, tx, "mã phiếu sai", insP, "PT000001", b, "in", "cash", 1, s.user)
	expectFail(t, tx, "loại lạ", insP, "TN000101", b, "out", "cash", 1, s.user)
	expectFail(t, tx, "cách trả lạ", insP, "TN000101", b, "in", "card", 1, s.user)
	expectFail(t, tx, "số 0", insP, "TN000101", b, "in", "cash", 0, s.user)
	mustExec(t, tx, insP, "TN000101", b, "in", "cash", 2000000, s.user)
	mustExec(t, tx, insP, "TN000102", b, "refund", "transfer", 100000, s.user)

	// sale_orders: hóa đơn phần BH000012-1; mã đuôi sai bị chặn; một số phần một lần.
	insO := `INSERT INTO sale_orders (code, seller_id, price_list_id, goods_total, rounding_step, rounding_mode,
		rounding_adj, amount_due, booking_id, part_no) VALUES ($1, $2, ` + retail + `, 0, 100, 'down', 0, 0, $3, $4) RETURNING id`
	expectFail(t, tx, "đuôi trống", insO, "BH000012-", s.user, b, 1)
	expectFail(t, tx, "số ngắn", insO, "BH12-1", s.user, b, 1)
	expectFail(t, tx, "có đơn đặt mà thiếu số phần", insO, "BH000012-1", s.user, b, nil)
	inv := mustID(t, tx, insO, "BH000012-1", s.user, b, 1)
	expectFail(t, tx, "trùng số phần", insO, "BH000012-9", s.user, b, 1)

	// runs: bước phải có lúc, ai; màu 1..5.
	run := mustID(t, tx, `INSERT INTO runs (no, run_date, color, method, created_by) VALUES (1, '2026-12-25', 1, 'own', $1) RETURNING id`, s.user)
	expectFail(t, tx, "màu 6", `INSERT INTO runs (no, run_date, color, method, created_by) VALUES (2, '2026-12-25', 6, 'own', $1)`, s.user)
	expectFail(t, tx, "cách lạ", `INSERT INTO runs (no, run_date, color, method, created_by) VALUES (2, '2026-12-25', 2, 'pickup', $1)`, s.user)
	expectFail(t, tx, "Xe thu âm", `UPDATE runs SET carrier_fee = -1 WHERE id = $1`, run)
	expectFail(t, tx, "đi mà thiếu lúc đi", `UPDATE runs SET step = 'road' WHERE id = $1`, run)
	expectFail(t, tx, "xong mà chưa đi", `UPDATE runs SET step = 'done', done_at = now(), done_by = $2 WHERE id = $1`, run, s.user)
	drv := mustID(t, tx, `INSERT INTO employees (name, job_id) VALUES ('Tài', (SELECT id FROM jobs WHERE name = 'Tài xế')) RETURNING id`)
	mustExec(t, tx, `INSERT INTO run_helpers (run_id, courier_id) VALUES ($1, $2)`, run, drv)
	expectFail(t, tx, "phụ hai lần", `INSERT INTO run_helpers (run_id, courier_id) VALUES ($1, $2)`, run, drv)

	// parts: cột, hóa đơn có từ Đang giao, Đang giao phải trên chuyến, Đơn đặt không trên chuyến.
	insPart := `INSERT INTO parts (booking_id, col, run_id, sale_order_id) VALUES ($1, $2, $3, $4) RETURNING id`
	expectFail(t, tx, "cột lạ", insPart, b, "wait", nil, nil)
	expectFail(t, tx, "Đơn đặt trên chuyến", insPart, b, "order", run, nil)
	expectFail(t, tx, "Soạn hàng có hóa đơn", insPart, b, "prep", nil, inv)
	expectFail(t, tx, "Đang giao thiếu hóa đơn", insPart, b, "road", run, nil)
	expectFail(t, tx, "Đang giao thiếu chuyến", insPart, b, "road", nil, inv)
	part := mustID(t, tx, insPart, b, "prep", run, nil)
	expectFail(t, tx, "soạn xong thiếu người", `UPDATE parts SET ready_at = now() WHERE id = $1`, part)
	expectFail(t, tx, "giao xong mà còn Soạn hàng", `UPDATE parts SET delivered_at = now(), delivered_by = $2 WHERE id = $1`, part, s.user)
	expectFail(t, tx, "liên ký khi chưa giao", `UPDATE parts SET signed_at = now(), signed_by = $2 WHERE id = $1`, part, s.user)
	mustExec(t, tx, `UPDATE parts SET col = 'road', sale_order_id = $2, ready_at = now(), ready_by = $3 WHERE id = $1`, part, inv, s.user)
	expectFail(t, tx, "hai phần một hóa đơn", insPart, b, "road", run, inv)
	mustExec(t, tx, `UPDATE parts SET col = 'done', delivered_at = now(), delivered_by = $2, signed_at = now(), signed_by = $2 WHERE id = $1`, part, s.user)
	// hẹn lấy: Khách đã lấy, không chuyến
	mustExec(t, tx, `INSERT INTO parts (booking_id, col, sale_order_id, delivered_at, delivered_by) VALUES ($1, 'done', $2, now(), $3)`,
		pk, mustID(t, tx, insO, "BH000013-1", s.user, pk, 1), s.user)
	expectFail(t, tx, "dòng phần số 0", `INSERT INTO part_lines (part_id, booking_line_id, qty) VALUES ($1, $2, 0)`, part, line)
	mustExec(t, tx, `INSERT INTO part_lines (part_id, booking_line_id, qty) VALUES ($1, $2, 20)`, part, line)
	expectFail(t, tx, "một dòng hai lần trong phần", `INSERT INTO part_lines (part_id, booking_line_id, qty) VALUES ($1, $2, 1)`, part, line)

	// Nháp nối đơn đặt; nhật ký nhận loại mới; hóa đơn cũ không đơn đặt vẫn hợp lệ.
	d := mustID(t, tx, `INSERT INTO sale_drafts (created_by) VALUES ($1) RETURNING id`, s.user)
	expectFail(t, tx, "nháp đang mở mà nối đơn đặt", `UPDATE sale_drafts SET booking_id = $2 WHERE id = $1`, d, b)
	expectFail(t, tx, "nháp đã thanh toán mà không nối gì", `UPDATE sale_drafts SET status = 'paid' WHERE id = $1`, d)
	expectFail(t, tx, "nháp nối cả hóa đơn lẫn đơn đặt", `UPDATE sale_drafts SET status = 'paid', booking_id = $2, order_id = $3 WHERE id = $1`, d, b, inv)
	mustExec(t, tx, `UPDATE sale_drafts SET status = 'paid', booking_id = $2 WHERE id = $1`, d, b)
	for _, e := range []string{"booking", "part", "run", "booking_payment"} {
		mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'update', $2, 1)`, s.user, e)
	}
	var debt, applied int64
	if err := tx.QueryRow(context.Background(), `SELECT debt, booking_applied FROM sale_order_balances WHERE order_id = $1`, s.order).Scan(&debt, &applied); err != nil || debt != 0 || applied != 0 {
		t.Errorf("hóa đơn cũ: nợ %d, trừ trả trước %d, %v; muốn 0, 0", debt, applied, err)
	}
}

// specs/006-nhap-hang/data-model.md (migration 00029): NCC, tồn, sổ kho chỉ thêm, phiếu nhập, phiếu chi, kiểm kho,
// giá vốn trên dòng hóa đơn; bộ đếm PN, PC, KK, NCC; nhật ký nhận loại mới.
func TestMigrations_NhapHang(t *testing.T) {
	tx := testkit.Tx(t)
	s := saleSetup(t, tx)
	ctx := context.Background()

	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM doc_counters WHERE prefix IN ('PN', 'PC', 'KK', 'NCC') AND last = 0`).Scan(&n); err != nil || n != 4 {
		t.Errorf("bộ đếm PN, PC, KK, NCC: %d dòng, %v", n, err)
	}

	// suppliers: mã NCC……, tên không trống.
	insS := `INSERT INTO suppliers (code, name, created_by) VALUES ($1, $2, $3) RETURNING id`
	expectFail(t, tx, "tên NCC trống", insS, "NCC000001", " ", s.user)
	expectFail(t, tx, "mã NCC sai", insS, "KH000001", "Thép Hòa Phát", s.user)
	sup := mustID(t, tx, insS, "NCC000001", "Thép Hòa Phát", s.user)
	expectFail(t, tx, "mã NCC trùng", insS, "NCC000001", "Khác", s.user)

	// product_stock: tồn âm được, giá vốn không âm, một dòng một hàng.
	mustExec(t, tx, `INSERT INTO product_stock (product_id, qty) VALUES ($1, -5)`, s.product)
	expectFail(t, tx, "hai dòng tồn một hàng", `INSERT INTO product_stock (product_id) VALUES ($1)`, s.product)
	expectFail(t, tx, "giá vốn âm", `UPDATE product_stock SET avg_cost = -1 WHERE product_id = $1`, s.product)
	mustExec(t, tx, `UPDATE product_stock SET avg_cost = 118748.1234 WHERE product_id = $1`, s.product)

	// purchases: mã PN, cách tính tiền xe, tiền không âm, trạng thái, hủy phải có lý do.
	insP := `INSERT INTO purchases (code, supplier_id, received_on, freight_mode, freight_per_kg, freight_total, goods_total, created_by)
		VALUES ($1, $2, '2026-12-26', $3, $4, $5, $6, $7) RETURNING id`
	expectFail(t, tx, "mã phiếu nhập sai", insP, "NH000001", sup, "kg", 150, 173610, 23576000, s.user)
	expectFail(t, tx, "cách tính tiền xe lạ", insP, "PN000001", sup, "line", 0, 0, 0, s.user)
	expectFail(t, tx, "tiền xe âm", insP, "PN000001", sup, "total", 0, -1, 0, s.user)
	expectFail(t, tx, "tiền hàng âm", insP, "PN000001", sup, "kg", 0, 0, -1, s.user)
	pur := mustID(t, tx, insP, "PN000001", sup, "kg", 150, 173610, 23576000, s.user)
	expectFail(t, tx, "trạng thái lạ", `UPDATE purchases SET status = 'x' WHERE id = $1`, pur)
	expectFail(t, tx, "hủy thiếu lý do", `UPDATE purchases SET status = 'cancelled', cancelled_at = now(), cancelled_by = $2, cancel_reason = ' ' WHERE id = $1`, pur, s.user)
	expectFail(t, tx, "hủy thiếu lúc, ai", `UPDATE purchases SET status = 'cancelled', cancel_reason = 'nhập nhầm' WHERE id = $1`, pur)

	// purchase_lines: số > 0 bội 0,001, kg, tiền, tiền xe không âm; vị trí không trùng.
	insL := `INSERT INTO purchase_lines (purchase_id, position, product_id, product_code, product_name, unit_name,
		qty, base_qty, kg, kg_edited, amount, freight_share, unit_cost)
		VALUES ($1, $2, $3, 'SH-2X4-12', 'Sắt hộp 20x40', 'cây', $4, $4, $5, false, $6, $7, 118748) RETURNING id`
	expectFail(t, tx, "số nhập 0", insL, pur, 1, s.product, "0", "1157.4", 23576000, 173610)
	expectFail(t, tx, "số nhập lẻ quá 3 chữ số", insL, pur, 1, s.product, "1.0001", "1157.4", 23576000, 173610)
	expectFail(t, tx, "kg âm", insL, pur, 1, s.product, "200", "-1", 23576000, 173610)
	expectFail(t, tx, "thành tiền âm", insL, pur, 1, s.product, "200", "1157.4", -1, 173610)
	expectFail(t, tx, "tiền xe dòng âm", insL, pur, 1, s.product, "200", "1157.4", 23576000, -1)
	pl := mustID(t, tx, insL, pur, 1, s.product, "200", "1157.4", 23576000, 173610)
	expectFail(t, tx, "hai dòng cùng vị trí", insL, pur, 1, s.product, "1", nil, 0, 0)
	mustExec(t, tx, insL, pur, 2, s.product, "1", nil, 0, 0) // tiền xe 0: không cần kg

	// stock_moves: loại, số khác 0, đúng một chứng từ khớp loại; không sửa, không xóa.
	insM := `INSERT INTO stock_moves (product_id, kind, qty, qty_after, unit_cost, purchase_line_id, sale_line_id, actor_id)
		VALUES ($1, $2, $3, $3, 118748, $4, $5, $6) RETURNING id`
	expectFail(t, tx, "loại lạ", insM, s.product, "adjust", "200", pl, nil, s.user)
	expectFail(t, tx, "số 0", insM, s.product, "purchase", "0", pl, nil, s.user)
	expectFail(t, tx, "hai chứng từ", insM, s.product, "purchase", "200", pl, s.line, s.user)
	expectFail(t, tx, "không chứng từ", insM, s.product, "purchase", "200", nil, nil, s.user)
	expectFail(t, tx, "nhập mà trỏ dòng hóa đơn", insM, s.product, "purchase", "200", nil, s.line, s.user)
	expectFail(t, tx, "bán mà trỏ dòng nhập", insM, s.product, "sale", "-3", pl, nil, s.user)
	mv := mustID(t, tx, insM, s.product, "purchase", "200", pl, nil, s.user)
	mustExec(t, tx, insM, s.product, "sale", "-3", nil, s.line, s.user)
	expectFail(t, tx, "sửa sổ kho", `UPDATE stock_moves SET qty = 1 WHERE id = $1`, mv)
	expectFail(t, tx, "xóa sổ kho", `DELETE FROM stock_moves WHERE id = $1`, mv)

	// payouts: mã PC, loại, NCC hoặc phiếu nhập theo loại, số dương, cách trả.
	insO := `INSERT INTO payouts (code, kind, supplier_id, purchase_id, amount, method, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`
	expectFail(t, tx, "mã phiếu chi sai", insO, "PT000001", "supplier", sup, nil, 1000, "cash", s.user)
	expectFail(t, tx, "loại lạ", insO, "PC000001", "salary", sup, nil, 1000, "cash", s.user)
	expectFail(t, tx, "trả NCC thiếu NCC", insO, "PC000001", "supplier", nil, nil, 1000, "cash", s.user)
	expectFail(t, tx, "tiền xe thiếu phiếu nhập", insO, "PC000001", "freight", nil, nil, 1000, "cash", s.user)
	expectFail(t, tx, "số 0", insO, "PC000001", "supplier", sup, nil, 0, "cash", s.user)
	expectFail(t, tx, "cách trả lạ", insO, "PC000001", "supplier", sup, nil, 1000, "card", s.user)
	po := mustID(t, tx, insO, "PC000001", "supplier", sup, nil, 1000, "cash", s.user)
	mustExec(t, tx, insO, "PC000002", "freight", nil, pur, 173610, "transfer", s.user)
	expectFail(t, tx, "chia 0", `INSERT INTO payout_allocations (payout_id, purchase_id, amount) VALUES ($1, $2, 0)`, po, pur)
	mustExec(t, tx, `INSERT INTO payout_allocations (payout_id, purchase_id, amount) VALUES ($1, $2, 1000)`, po, pur)

	// stock_counts: mã KK, trạng thái; một hàng một dòng trong phiếu; lệch phải có lý do.
	insC := `INSERT INTO stock_counts (code, scope, created_by) VALUES ($1, 'Nhóm Sắt', $2) RETURNING id`
	expectFail(t, tx, "mã kiểm sai", insC, "KH000001", s.user)
	sc := mustID(t, tx, insC, "KK000001", s.user)
	expectFail(t, tx, "trạng thái lạ", `UPDATE stock_counts SET status = 'x' WHERE id = $1`, sc)
	expectFail(t, tx, "gửi duyệt thiếu lúc gửi", `UPDATE stock_counts SET status = 'waiting' WHERE id = $1`, sc)
	insCL := `INSERT INTO stock_count_lines (count_id, product_id, qty, base_qty, system_qty, reason) VALUES ($1, $2, $3, $3, $4, $5)`
	expectFail(t, tx, "lệch thiếu lý do", insCL, sc, s.product, "195", "197", "")
	expectFail(t, tx, "số đếm âm", insCL, sc, s.product, "-1", "197", "mất")
	mustExec(t, tx, insCL, sc, s.product, "195", "197", "Hao hụt khi cắt")
	expectFail(t, tx, "một hàng hai dòng", insCL, sc, s.product, "197", "197", "")

	// sale_lines.cost: giá vốn cả dòng, trống được.
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM sale_lines WHERE id = $1 AND cost IS NULL`, s.line).Scan(&n); err != nil || n != 1 {
		t.Errorf("sale_lines.cost: %d %v", n, err)
	}

	// Nhật ký nhận loại mới.
	for _, e := range []string{"supplier", "purchase", "payout", "stock_count"} {
		mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'create', $2, 1)`, s.user, e)
	}
	mustExec(t, tx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'approve', 'stock_count', 1)`, s.user)
}

// Migration 00029 xuống về 00028 rồi lên lại không lỗi.
func TestMigrations_NhapHangXuongLen(t *testing.T) {
	ctx := context.Background()
	pool := testkit.IsolatedPool(t)
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 28); err != nil {
		t.Fatalf("xuống về 00028: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_name = 'stock_moves' AND table_schema = current_schema()`).Scan(&n); err != nil || n != 0 {
		t.Errorf("stock_moves phải bỏ khi xuống: %d %v", n, err)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("lên lại: %v", err)
	}
}
