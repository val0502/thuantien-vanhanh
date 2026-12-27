package stockcount_test

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/inventory"
	"thuantien/internal/purchasing"
	"thuantien/internal/sales"
	"thuantien/internal/stockcount"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// Câu chuyện 5 của specs/006-nhap-hang: kiểm kho (T014) [KH-04].

type fx struct {
	t            *testing.T
	ctx          context.Context
	tx           pgx.Tx
	owner, staff *auth.User
	now          time.Time
	sup          int64
}

func newFx(t *testing.T) *fx {
	t.Helper()
	f := &fx{t: t, ctx: context.Background(), tx: testkit.SampleTx(t), now: time.Date(2026, 12, 26, 9, 0, 0, 0, time.Local)}
	var err error
	if f.owner, err = auth.CreateUser(f.ctx, f.tx, "chu_kiem", "mat-khau-dai-1", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	if f.staff, err = auth.CreateUser(f.ctx, f.tx, "nv_kiem", "mat-khau-dai-2", auth.RoleStorekeeper); err != nil {
		t.Fatal(err)
	}
	s, err := purchasing.CreateSupplier(f.ctx, f.tx, f.owner, f.now, purchasing.SupplierInput{Name: "Thép"})
	if err != nil {
		t.Fatal(err)
	}
	f.sup = s.ID
	return f
}

func rat(s string) *big.Rat { return units.MustDecimal(s) }

func (f *fx) prod(code string) *catalog.Product {
	f.t.Helper()
	p, err := catalog.GetProductByCode(f.ctx, f.tx, code)
	if err != nil {
		f.t.Fatalf("%s: %v", code, err)
	}
	return p
}

// buy nhập qty đơn vị cơ bản với tổng tiền amount.
func (f *fx) buy(code, qty string, amount int64) {
	f.t.Helper()
	if _, err := purchasing.CreatePurchase(f.ctx, f.tx, f.owner, f.now, purchasing.Input{SupplierID: f.sup, ReceivedOn: f.now,
		FreightMode: purchasing.FreightTotal, Lines: []purchasing.LineInput{{ProductID: f.prod(code).ID, Qty: rat(qty), Amount: amount}}}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) sell(code, qty string) {
	f.t.Helper()
	p := int64(100000)
	if _, err := sales.Create(f.ctx, f.tx, f.owner, f.now, sales.OrderInput{Cash: 1 << 40,
		Lines: []sales.LineInput{{ProductID: f.prod(code).ID, Qty: rat(qty), Price: &p}}}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fx) level(code string) inventory.Level {
	f.t.Helper()
	id := f.prod(code).ID
	m, err := inventory.Stock(f.ctx, f.tx, []int64{id})
	if err != nil {
		f.t.Fatal(err)
	}
	return m[id]
}

func (f *fx) start(codes ...string) *stockcount.Count {
	f.t.Helper()
	var ids []int64
	for _, c := range codes {
		ids = append(ids, f.prod(c).ID)
	}
	c, err := stockcount.Start(f.ctx, f.tx, f.staff, f.now, stockcount.StartInput{ProductIDs: ids})
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fx) get(id int64) *stockcount.Count {
	f.t.Helper()
	c, err := stockcount.Get(f.ctx, f.tx, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func line(c *stockcount.Count, code string) *stockcount.Line {
	for i := range c.Lines {
		if c.Lines[i].Code == code {
			return &c.Lines[i]
		}
	}
	return nil
}

func (f *fx) set(c *stockcount.Count, code string, in stockcount.LineInput) error {
	l := line(f.get(c.ID), code)
	if l == nil {
		f.t.Fatalf("phiếu không có dòng %s", code)
	}
	return stockcount.SetLine(f.ctx, f.tx, f.staff, c.ID, l.ID, in)
}

func wantInputErr(t *testing.T, err error, what string) {
	t.Helper()
	var ie *stockcount.InputError
	if !errors.As(err, &ie) {
		t.Errorf("%s: muốn lỗi dữ liệu (*stockcount.InputError), có %v", what, err)
	}
}

func ratIs(r *big.Rat, s string) bool { return r != nil && r.Cmp(rat(s)) == 0 }

func show(r *big.Rat) string {
	if r == nil {
		return "trống"
	}
	return r.FloatString(3)
}

// 5.1: bắt đầu kiểm một nhóm: phiếu KK đang kiểm, mỗi hàng của nhóm (cả nhóm con, bỏ hàng chế biến) một dòng chưa
// đếm; thêm hàng lẻ. FR-412: một hàng không ở hai phiếu chưa duyệt.
func TestNH5_1_BatDau(t *testing.T) {
	f := newFx(t)
	var cat int64
	var want int
	if err := f.tx.QueryRow(f.ctx, `SELECT c.id, (SELECT count(*) FROM products p WHERE p.category_id = c.id AND p.deleted_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM product_recipes r WHERE r.product_id = p.id))
		FROM categories c WHERE c.name = 'SẮT HỘP'`).Scan(&cat, &want); err != nil {
		t.Fatal(err)
	}
	// Nhóm con: một hàng chuyển vào nhóm con của SẮT HỘP vẫn vào phiếu.
	if _, err := f.tx.Exec(f.ctx, `WITH c AS (INSERT INTO categories (name, parent_id) VALUES ('Hộp mạ kẽm', $1) RETURNING id)
		UPDATE products SET category_id = (SELECT id FROM c) WHERE code = 'TON-DASC-DD-PHANG-3D'`, cat); err != nil {
		t.Fatal(err)
	}
	want++
	c, err := stockcount.Start(f.ctx, f.tx, f.staff, f.now, stockcount.StartInput{CategoryID: cat})
	if err != nil {
		t.Fatal(err)
	}
	if c.Code != "KK000001" || c.Status != stockcount.StatusOpen || len(c.Lines) != want || !strings.Contains(c.Scope, "SẮT HỘP") {
		t.Fatalf("phiếu: %s %s %q %d dòng, muốn %d", c.Code, c.Status, c.Scope, len(c.Lines), want)
	}
	if line(c, "TON-DASC-DD-PHANG-3D") == nil {
		t.Error("hàng ở nhóm con phải vào phiếu")
	}
	if l := line(c, "SH-2X4-12"); l == nil || l.Qty != nil || !l.Live {
		t.Errorf("dòng chưa đếm: %+v", l)
	}
	_, err = stockcount.Start(f.ctx, f.tx, f.staff, f.now, stockcount.StartInput{ProductIDs: []int64{f.prod("GACH-1580-POR").ID, f.prod("SH-2X4-12").ID}})
	wantInputErr(t, err, "hàng đang ở phiếu khác")
	if err != nil && !strings.Contains(err.Error(), "SH-2X4-12") {
		t.Errorf("lời báo phải nêu mã hàng: %v", err)
	}
	// Hàng ngừng kinh doanh vẫn kiểm được (trường hợp biên của đặc tả).
	if _, err := f.tx.Exec(f.ctx, `UPDATE products SET status = 'discontinued' WHERE code = 'GACH-1580-POR'`); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.AddLines(f.ctx, f.tx, f.staff, c.ID, []int64{f.prod("GACH-1580-POR").ID, f.prod("TON-DASC-DD-SLP-3D").ID}); err != nil {
		t.Fatal(err)
	}
	c = f.get(c.ID)
	if line(c, "GACH-1580-POR") == nil || line(c, "TON-DASC-DD-SLP-3D") != nil || len(c.Lines) != want+1 {
		t.Errorf("thêm hàng lẻ (bỏ hàng chế biến): %d dòng", len(c.Lines))
	}
	_, err = stockcount.Start(f.ctx, f.tx, f.staff, f.now, stockcount.StartInput{ProductIDs: []int64{f.prod("TON-DASC-DD-SLP-3D").ID}})
	wantInputErr(t, err, "chỉ hàng chế biến")
	if rows, _ := audit.List(f.ctx, f.tx, audit.StockCount, c.ID); len(rows) == 0 {
		t.Error("nhật ký phiếu kiểm")
	}
}

// 5.2: chưa nhập số đếm thì tồn máy chạy theo bán; nhập số đếm thì tồn máy lấy lúc đó và giữ (sửa số sau vẫn giữ).
func TestNH5_2_TonMay(t *testing.T) {
	f := newFx(t)
	f.buy("SH-2X4-12", "35", 3500000)
	c := f.start("SH-2X4-12")
	if l := line(f.get(c.ID), "SH-2X4-12"); !ratIs(l.SystemQty, "35") || !l.Live {
		t.Fatalf("tồn máy lúc đầu %s", show(l.SystemQty))
	}
	f.sell("SH-2X4-12", "2")
	if l := line(f.get(c.ID), "SH-2X4-12"); !ratIs(l.SystemQty, "33") {
		t.Errorf("chưa đếm: tồn máy chạy theo bán %s, muốn 33", show(l.SystemQty))
	}
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("30"), Reason: stockcount.ReasonLost}); err != nil {
		t.Fatal(err)
	}
	f.sell("SH-2X4-12", "1")
	l := line(f.get(c.ID), "SH-2X4-12")
	if !ratIs(l.SystemQty, "33") || l.Live || !ratIs(l.Diff, "-3") {
		t.Errorf("đã đếm: tồn máy %s (chạy %v) lệch %s; muốn 33, giữ, -3", show(l.SystemQty), l.Live, show(l.Diff))
	}
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("31"), Reason: stockcount.ReasonLost}); err != nil {
		t.Fatal(err)
	}
	if l := line(f.get(c.ID), "SH-2X4-12"); !ratIs(l.SystemQty, "33") {
		t.Errorf("sửa số đếm phải giữ tồn máy lúc đếm: %s", show(l.SystemQty))
	}
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{}); err != nil {
		t.Fatal(err)
	}
	if l := line(f.get(c.ID), "SH-2X4-12"); l.Qty != nil || !l.Live || !ratIs(l.SystemQty, "32") {
		t.Errorf("xóa số đếm: dòng về chưa đếm, tồn máy chạy %s", show(l.SystemQty))
	}
}

// 5.3: đếm theo đơn vị khác (5 bó, 1 bó = 10 cây) quy về 50 cây; hàng theo mét có trọng lượng đếm bằng kg quy ra mét.
func TestNH5_3_QuyDoi(t *testing.T) {
	f := newFx(t)
	sh := f.prod("SH-2X4-12")
	if _, err := f.tx.Exec(f.ctx, `WITH u AS (INSERT INTO units (name) VALUES ('bó') ON CONFLICT DO NOTHING RETURNING id)
		INSERT INTO product_units (product_id, unit_id, big_side, factor, position)
		SELECT $1, COALESCE((SELECT id FROM u), (SELECT id FROM units WHERE name = 'bó')), 'unit', 10, 9`, sh.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.tx.Exec(f.ctx, `UPDATE products SET weight_kg = 3.5 WHERE code = 'TON-DASC-DD-PHANG-3D'`); err != nil {
		t.Fatal(err)
	}
	var bo int64
	for _, u := range f.prod("SH-2X4-12").Units {
		if u.Unit == "bó" {
			bo = u.ID
		}
	}
	f.buy("SH-2X4-12", "50", 5000000)
	f.buy("TON-DASC-DD-PHANG-3D", "20", 2000000)
	c := f.start("SH-2X4-12", "TON-DASC-DD-PHANG-3D", "GACH-1580-POR")
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("5"), UnitID: bo}); err != nil {
		t.Fatal(err)
	}
	if err := f.set(c, "TON-DASC-DD-PHANG-3D", stockcount.LineInput{Qty: rat("70"), ByKg: true, Estimate: true}); err != nil {
		t.Fatal(err)
	}
	g := f.get(c.ID)
	if l := line(g, "SH-2X4-12"); !ratIs(l.BaseQty, "50") || l.UnitName != "bó" || !ratIs(l.Diff, "0") {
		t.Errorf("5 bó: %s cây (%s), lệch %s", show(l.BaseQty), l.UnitName, show(l.Diff))
	}
	if l := line(g, "TON-DASC-DD-PHANG-3D"); !ratIs(l.BaseQty, "20") || !l.ByKg || !l.Estimate || l.UnitName != "kg" {
		t.Errorf("70 kg tôn 3,5 kg/m: %s m, kg %v, ước tính %v", show(l.BaseQty), l.ByKg, l.Estimate)
	}
	err := f.set(c, "GACH-1580-POR", stockcount.LineInput{Qty: rat("10"), ByKg: true, Reason: stockcount.ReasonUnknown})
	wantInputErr(t, err, "đếm kg hàng chưa có trọng lượng")
	err = f.set(c, "GACH-1580-POR", stockcount.LineInput{Qty: rat("10"), UnitID: bo, Reason: stockcount.ReasonUnknown})
	wantInputErr(t, err, "đơn vị của hàng khác")
	err = f.set(c, "GACH-1580-POR", stockcount.LineInput{Qty: rat("1.0001"), Reason: stockcount.ReasonUnknown})
	wantInputErr(t, err, "số đếm lẻ 4 số")
	err = f.set(c, "GACH-1580-POR", stockcount.LineInput{Qty: rat("-1"), Reason: stockcount.ReasonUnknown})
	wantInputErr(t, err, "số đếm âm")
}

// 5.4, 5.5: lệch phải có lý do (một trong 6 lý do); khớp thì không cần; Gửi khi chưa đếm dòng nào bị chặn.
func TestNH5_4_LyDo(t *testing.T) {
	f := newFx(t)
	f.buy("SH-2X4-12", "35", 3500000)
	c := f.start("SH-2X4-12", "GACH-1580-POR")
	wantInputErr(t, stockcount.Send(f.ctx, f.tx, f.staff, f.now, c.ID), "gửi khi chưa đếm")
	wantInputErr(t, f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("30")}), "lệch thiếu lý do")
	wantInputErr(t, f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("30"), Reason: "tự nghĩ"}), "lý do lạ")
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("35")}); err != nil {
		t.Errorf("khớp không cần lý do: %v", err)
	}
	if len(stockcount.Reasons) != 6 {
		t.Errorf("6 lý do theo đặc tả 5.4: %v", stockcount.Reasons)
	}
}

// 5.6: phiếu chờ duyệt không sửa được; nhân viên không Duyệt, không Trả lại; chủ Trả lại thì sửa được.
func TestNH5_6_ChoDuyet(t *testing.T) {
	f := newFx(t)
	f.buy("SH-2X4-12", "35", 3500000)
	c := f.start("SH-2X4-12")
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("35")}); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Send(f.ctx, f.tx, f.staff, f.now, c.ID); err != nil {
		t.Fatal(err)
	}
	if g := f.get(c.ID); g.Status != stockcount.StatusWaiting || g.SentAt == nil {
		t.Errorf("sau Gửi: %s", g.Status)
	}
	wantInputErr(t, f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("34"), Reason: stockcount.ReasonLost}), "sửa phiếu chờ duyệt")
	_, err := stockcount.Start(f.ctx, f.tx, f.staff, f.now, stockcount.StartInput{ProductIDs: []int64{f.prod("SH-2X4-12").ID}})
	wantInputErr(t, err, "hàng đang ở phiếu chờ duyệt")
	wantInputErr(t, stockcount.AddLines(f.ctx, f.tx, f.staff, c.ID, []int64{f.prod("GACH-1580-POR").ID}), "thêm hàng phiếu chờ duyệt")
	wantInputErr(t, stockcount.Drop(f.ctx, f.tx, f.staff, c.ID), "bỏ phiếu chờ duyệt")
	var fe *auth.ForbiddenError
	if err := stockcount.Approve(f.ctx, f.tx, f.staff, f.now, c.ID); !errors.As(err, &fe) {
		t.Errorf("nhân viên Duyệt: %v", err)
	}
	if err := stockcount.Back(f.ctx, f.tx, f.staff, c.ID); !errors.As(err, &fe) {
		t.Errorf("nhân viên Trả lại: %v", err)
	}
	if err := stockcount.Back(f.ctx, f.tx, f.owner, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("34"), Reason: stockcount.ReasonLost}); err != nil {
		t.Errorf("trả lại rồi sửa được: %v", err)
	}
}

// 5.7: bán 2 sau lúc đếm rồi duyệt: tồn = tồn hiện tại + (đếm − tồn máy lúc đếm) = 28 (không gán tồn = số đếm); dòng
// không đếm không đổi; giá vốn bình quân giữ; kiểm lần cuối = ngày duyệt; sổ kho, nhật ký ghi.
func TestNH5_7_Duyet(t *testing.T) {
	f := newFx(t)
	f.buy("SH-2X4-12", "35", 3500000)
	f.buy("GACH-1580-POR", "10", 1000000)
	c := f.start("SH-2X4-12", "GACH-1580-POR")
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("30"), Reason: stockcount.ReasonLost}); err != nil {
		t.Fatal(err)
	}
	f.sell("SH-2X4-12", "2")
	if err := stockcount.Send(f.ctx, f.tx, f.staff, f.now, c.ID); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 27, 8, 0, 0, 0, time.Local)
	if err := stockcount.Approve(f.ctx, f.tx, f.owner, day, c.ID); err != nil {
		t.Fatal(err)
	}
	lv := f.level("SH-2X4-12")
	if !ratIs(lv.Qty, "28") || !ratIs(lv.Avg, "100000") {
		t.Errorf("sau duyệt: tồn %s vốn %s; muốn 28, 100.000", show(lv.Qty), show(lv.Avg))
	}
	if lv.CountedOn == nil || lv.CountedOn.Format("2006-01-02") != "2026-12-27" {
		t.Errorf("kiểm lần cuối: %v", lv.CountedOn)
	}
	if g := f.level("GACH-1580-POR"); !ratIs(g.Qty, "10") || g.CountedOn != nil {
		t.Errorf("dòng không đếm: tồn %s, kiểm lần cuối %v", show(g.Qty), g.CountedOn)
	}
	var n int
	if err := f.tx.QueryRow(f.ctx, `SELECT count(*) FROM stock_moves WHERE kind = 'count' AND qty = -5`).Scan(&n); err != nil || n != 1 {
		t.Errorf("sổ kho dòng kiểm: %d %v", n, err)
	}
	if g := f.get(c.ID); g.Status != stockcount.StatusApproved || g.ApprovedByName != "chu_kiem" {
		t.Errorf("phiếu sau duyệt: %s %q", g.Status, g.ApprovedByName)
	}
	rows, _ := audit.List(f.ctx, f.tx, audit.StockCount, c.ID)
	if len(rows) == 0 || rows[len(rows)-1].Action != audit.Approve {
		t.Errorf("nhật ký duyệt: %+v", rows)
	}
	wantInputErr(t, stockcount.Approve(f.ctx, f.tx, f.owner, day, c.ID), "duyệt hai lần")
	// Hàng đã duyệt kiểm thì vào được phiếu mới.
	f.start("SH-2X4-12")
}

// 5.8: Bỏ phiếu đang kiểm: phiếu xóa, tồn không đổi, hàng vào được phiếu khác.
func TestNH5_8_BoPhieu(t *testing.T) {
	f := newFx(t)
	f.buy("SH-2X4-12", "35", 3500000)
	c := f.start("SH-2X4-12")
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("30"), Reason: stockcount.ReasonLost}); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Drop(f.ctx, f.tx, f.staff, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := stockcount.Get(f.ctx, f.tx, c.ID); !errors.Is(err, stockcount.ErrNotFound) {
		t.Errorf("phiếu đã bỏ: %v", err)
	}
	if lv := f.level("SH-2X4-12"); !ratIs(lv.Qty, "35") {
		t.Errorf("bỏ phiếu đổi tồn: %s", show(lv.Qty))
	}
	f.start("SH-2X4-12")
}

// 5.4, 5.5 (màn hình): dòng lệch chưa có lý do không lưu được; Preview tính lệch để màn hình giữ số vừa gõ, hiện
// lệch và làm mờ Gửi; Preview không ghi gì.
func TestNH5_XemThuDong(t *testing.T) {
	f := newFx(t)
	f.buy("SH-2X4-12", "35", 3500000)
	c := f.start("SH-2X4-12")
	l := line(f.get(c.ID), "SH-2X4-12")
	pv, err := stockcount.Preview(f.ctx, f.tx, c.ID, l.ID, stockcount.LineInput{Qty: rat("30")})
	if err != nil {
		t.Fatal(err)
	}
	if !ratIs(pv.BaseQty, "30") || !ratIs(pv.SystemQty, "35") || !ratIs(pv.Diff, "-5") {
		t.Errorf("xem thử: %s, tồn máy %s, lệch %s", show(pv.BaseQty), show(pv.SystemQty), show(pv.Diff))
	}
	if g := line(f.get(c.ID), "SH-2X4-12"); g.Qty != nil {
		t.Error("Preview không được lưu số đếm")
	}
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("30"), Reason: stockcount.ReasonLost}); err != nil {
		t.Fatal(err)
	}
	f.sell("SH-2X4-12", "1")
	pv, err = stockcount.Preview(f.ctx, f.tx, c.ID, l.ID, stockcount.LineInput{Qty: rat("29")})
	if err != nil || !ratIs(pv.SystemQty, "35") || !ratIs(pv.Diff, "-6") {
		t.Errorf("dòng đã đếm: xem thử giữ tồn máy lúc đếm: %v %s %s", err, show(pv.SystemQty), show(pv.Diff))
	}
	_, err = stockcount.Preview(f.ctx, f.tx, c.ID, l.ID, stockcount.LineInput{Qty: rat("-1")})
	wantInputErr(t, err, "xem thử số âm")
}

// 5.1 (trang Kiểm kho): danh sách phiếu mới nhất trước; bảng nhóm hàng · số mặt hàng · đã kiểm · kiểm lần cuối.
func TestNH5_DanhSachVaNhom(t *testing.T) {
	f := newFx(t)
	f.buy("SH-2X4-12", "35", 3500000)
	a := f.start("SH-2X4-12")
	b := f.start("GACH-1580-POR")
	list, err := stockcount.List(f.ctx, f.tx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Code != b.Code || list[1].Code != a.Code || list[0].CreatedByName != "nv_kiem" || list[0].Lines != 1 {
		t.Fatalf("danh sách: %+v", list)
	}
	if err := f.set(a, "SH-2X4-12", stockcount.LineInput{Qty: rat("35")}); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Send(f.ctx, f.tx, f.staff, f.now, a.ID); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 27, 8, 0, 0, 0, time.Local)
	if err := stockcount.Approve(f.ctx, f.tx, f.owner, day, a.ID); err != nil {
		t.Fatal(err)
	}
	groups, err := stockcount.Groups(f.ctx, f.tx)
	if err != nil {
		t.Fatal(err)
	}
	var sh *stockcount.Group
	for i := range groups {
		if strings.HasSuffix(groups[i].Path, "SẮT HỘP") {
			sh = &groups[i]
		}
	}
	if sh == nil || sh.Products < 2 || sh.Counted != 1 || sh.LastCounted == nil || sh.LastCounted.Format("02/01/2006") != "27/12/2026" {
		t.Errorf("nhóm SẮT HỘP: %+v", sh)
	}
	for _, g := range groups {
		if g.ID == 0 || g.Path == "" {
			t.Errorf("nhóm thiếu mã, tên: %+v", g)
		}
	}
}

// Kiểm lần cuối là ngày duyệt theo giờ Việt Nam, kể cả khi máy chủ chạy giờ UTC: duyệt 0 giờ 30 sáng 27/12 (giờ Việt
// Nam) là 17 giờ 30 ngày 26/12 giờ UTC, vẫn ghi 27/12.
func TestNH5_7_NgayKiemTheoGioVietNam(t *testing.T) {
	f := newFx(t)
	c := f.start("SH-2X4-12")
	if err := f.set(c, "SH-2X4-12", stockcount.LineInput{Qty: rat("0")}); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Send(f.ctx, f.tx, f.staff, f.now, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := stockcount.Approve(f.ctx, f.tx, f.owner, time.Date(2026, 12, 26, 17, 30, 0, 0, time.UTC), c.ID); err != nil {
		t.Fatal(err)
	}
	if lv := f.level("SH-2X4-12"); lv.CountedOn == nil || lv.CountedOn.Format("2006-01-02") != "2026-12-27" {
		t.Errorf("kiểm lần cuối %v, muốn 27/12/2026", lv.CountedOn)
	}
}
