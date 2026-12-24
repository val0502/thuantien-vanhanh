package sales_test

import (
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// Câu chuyện 11, phần máy chủ: quy cách (11.20–11.22, FR-083), đổi đơn vị (11.18), đổi mẫu (11.24, FR-084).
// Hàng mẫu: NANO9-394, NANO9-A803 cùng họ NANO9-FX35, đơn vị cơ bản mét, đơn vị tấm (1 tấm = 3 mét), giá lẻ
// mét 37.000 (dữ liệu mẫu).

func quick(t *testing.T, kind units.PieceKind, s string) []units.Piece {
	t.Helper()
	ps, bad := units.ParseQuick(kind, s)
	if len(bad) > 0 {
		t.Fatalf("gõ nhanh %q sai: %v", s, bad)
	}
	return ps
}

func (f *fx) setPieces(draftID, lineID int64, ps []units.Piece) error {
	return sales.SetDraftPieces(f.ctx, f.tx, f.staff, f.now, draftID, lineID, ps)
}

func pieceTexts(ps []units.Piece) string {
	var s []string
	for _, p := range ps {
		s = append(s, p.Text())
	}
	return strings.Join(s, " | ")
}

// 11.20, 11.21: đặt quy cách thì số lượng dòng = tổng các đoạn; thay cả danh sách; đoạn sai hoặc khác kiểu
// đơn vị bị từ chối, dòng giữ nguyên; sửa số lượng tay khi có quy cách bị từ chối; bỏ quy cách giữ số lượng,
// sau đó sửa tay được. Bắt: cộng dồn đoạn thay vì thay; lưu một phần khi có đoạn sai; bỏ quy cách mà đặt
// lại số lượng về 1.
func TestUS11_AC20_QuyCachNhap(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	l := f.addLine(f.staff, d.ID, "NANO9-394", "mét", "1")
	if err := f.setPieces(d.ID, l, quick(t, units.PieceLen, "3.3x8 1.5x4")); err != nil {
		t.Fatalf("đặt quy cách: %v", err)
	}
	got := f.draft(d.ID).Lines[0]
	if !ratEq(got.Qty, rat("32.4")) || pieceTexts(got.Pieces) != "3,3m × 8 | 1,5m × 4" {
		t.Fatalf("sau quy cách: số lượng %v, đoạn %q; muốn 32,4 và hai đoạn theo thứ tự", got.Qty, pieceTexts(got.Pieces))
	}
	if err := f.setPieces(d.ID, l, quick(t, units.PieceLen, "2x1")); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID).Lines[0]; !ratEq(got.Qty, rat("2")) || len(got.Pieces) != 1 {
		t.Errorf("thay quy cách: số lượng %v, %d đoạn; muốn 2 và 1 đoạn (thay, không cộng dồn)", got.Qty, len(got.Pieces))
	}
	// Đoạn sai (khác kiểu đơn vị, số 0): từ chối, giữ quy cách cũ.
	for name, ps := range map[string][]units.Piece{
		"khác kiểu đơn vị": quick(t, units.PieceArea, "2x1.2x5"),
		"có đoạn sai":      {quick(t, units.PieceLen, "1x1")[0], {Kind: units.PieceLen, Length: rat("0"), Count: rat("1")}},
	} {
		wantInputErr(t, f.setPieces(d.ID, l, ps), name)
		if got := f.draft(d.ID).Lines[0]; !ratEq(got.Qty, rat("2")) || len(got.Pieces) != 1 {
			t.Errorf("%s: dòng đổi (%v, %d đoạn)", name, got.Qty, len(got.Pieces))
		}
	}
	wantInputErr(t, f.editLine(f.staff, d.ID, l, sales.DraftLineEdit{Qty: rat("5")}), "sửa số lượng khi có quy cách")
	if err := f.editLine(f.staff, d.ID, l, sales.DraftLineEdit{Qty: rat("2"), Note: "giao sáng"}); err != nil {
		t.Errorf("sửa ghi chú, số lượng đúng tổng quy cách: %v", err)
	}
	// 11.21: bỏ quy cách.
	if err := f.setPieces(d.ID, l, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID).Lines[0]; !ratEq(got.Qty, rat("2")) || len(got.Pieces) != 0 {
		t.Errorf("bỏ quy cách: %v, %d đoạn; muốn giữ số lượng 2, không đoạn", got.Qty, len(got.Pieces))
	}
	if err := f.editLine(f.staff, d.ID, l, sales.DraftLineEdit{Qty: rat("7.25")}); err != nil {
		t.Errorf("sau khi bỏ quy cách phải sửa tay được: %v", err)
	}
	// Đơn vị khác (cây): quy cách chữ × số lượng; tổng 3 chữ số lẻ.
	l2 := f.addLine(f.staff, d.ID, "SH-3X6-12", "cây", "1")
	ps := []units.Piece{{Kind: units.PieceText, Label: "cắt đôi", Count: rat("2.5")}, {Kind: units.PieceText, Label: "nguyên cây", Count: rat("3")}}
	if err := f.setPieces(d.ID, l2, ps); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID).Lines[1]; !ratEq(got.Qty, rat("5.5")) || pieceTexts(got.Pieces) != "cắt đôi × 2,5 | nguyên cây × 3" {
		t.Errorf("quy cách chữ: %v %q", got.Qty, pieceTexts(got.Pieces))
	}
	// Danh sách lẫn kiểu: từ chối, giữ quy cách chữ cũ.
	mixed := []units.Piece{{Kind: units.PieceText, Label: "a", Count: rat("1")}, {Kind: units.PieceLen, Length: rat("1"), Count: rat("1")}}
	wantInputErr(t, f.setPieces(d.ID, l2, mixed), "lẫn kiểu")
	if got := f.draft(d.ID).Lines[1]; !ratEq(got.Qty, rat("5.5")) || len(got.Pieces) != 2 {
		t.Errorf("bị từ chối mà dòng đổi: %v, %d đoạn", got.Qty, len(got.Pieces))
	}
	// Nháp người khác, dòng không thuộc nháp: như sửa nháp.
	d2 := f.newDraft(f.owner)
	if err := f.setPieces(d2.ID, l, nil); err == nil {
		t.Error("dòng không thuộc nháp mà đặt được quy cách")
	}
}

// 11.22: thanh toán chép đúng các đoạn sang hóa đơn; Get trả đoạn; hàng mới của phiếu đổi trả có đoạn;
// đơn lập thẳng có đoạn mà số lượng khác tổng, hoặc khác kiểu đơn vị, bị từ chối. Bắt: quên chép đoạn khi
// thanh toán; chép đoạn của dòng khác; Get không đọc đoạn của hàng mới.
func TestUS11_AC22_QuyCachHoaDon(t *testing.T) {
	f := newFx(t)
	d := f.newDraft(f.staff)
	a := f.addLine(f.staff, d.ID, "NANO9-394", "mét", "1")
	f.addLine(f.staff, d.ID, "NANO9-A803", "mét", "4") // không quy cách
	c := f.addLine(f.staff, d.ID, "NANO9-A806", "mét", "1")
	if err := f.setPieces(d.ID, a, quick(t, units.PieceLen, "3.3x8 1.5x4")); err != nil {
		t.Fatal(err)
	}
	if err := f.setPieces(d.ID, c, quick(t, units.PieceLen, "2,5x2")); err != nil {
		t.Fatal(err)
	}
	o, err := f.pay(f.staff, d.ID, sales.Payment{Cash: 100000000})
	if err != nil {
		t.Fatal(err)
	}
	o = f.get(o.ID)
	want := []string{"3,3m × 8 | 1,5m × 4", "", "2,5m × 2"}
	for i, w := range want {
		if got := pieceTexts(o.Lines[i].Pieces); got != w {
			t.Errorf("hóa đơn dòng %d: quy cách %q, muốn %q", i+1, got, w)
		}
	}
	if !ratEq(o.Lines[0].Qty, rat("32.4")) {
		t.Errorf("hóa đơn dòng 1: số lượng %v, muốn 32,4", o.Lines[0].Qty)
	}

	// Đơn lập thẳng: đoạn phải khớp số lượng và kiểu.
	ln := f.line("NANO9-394", "mét", "32.4")
	ln.Pieces = quick(t, units.PieceLen, "3.3x8 1.5x4")
	f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{ln}, Cash: 100000000})
	before := f.state()
	bad := f.line("NANO9-394", "mét", "30")
	bad.Pieces = ln.Pieces
	_, err = f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{bad}, Cash: 100000000})
	wantInputError(t, "số lượng khác tổng quy cách", err, "quy cách")
	wrong := f.line("NANO9-394", "tấm", "32.4")
	wrong.Pieces = ln.Pieces
	_, err = f.create(f.staff, sales.OrderInput{Lines: []sales.LineInput{wrong}, Cash: 100000000})
	wantInputError(t, "quy cách mét cho đơn vị tấm", err, "quy cách")
	if f.state() != before {
		t.Error("đơn bị từ chối mà vẫn lưu")
	}

	// Hàng mới của phiếu đổi trả có quy cách.
	nl := f.line("NANO9-A815", "mét", "6.6")
	nl.Price = i64(37000)
	nl.Pieces = quick(t, units.PieceLen, "3.3x2")
	r, err := sales.CreateReturn(f.ctx, f.tx, f.owner, f.now, o.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[1].ID, Qty: rat("4")}}, NewLines: []sales.LineInput{nl},
		Cash: 100000000}) // khách lẻ trả đủ phần trả thêm (đặc tả 003 câu chuyện 10; anh Dũng đồng ý sửa test 24/12/2026)
	if err != nil {
		t.Fatal(err)
	}
	r, err = sales.GetReturn(f.ctx, f.tx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := pieceTexts(r.NewLines[0].Pieces); got != "3,3m × 2" {
		t.Errorf("hàng mới của phiếu đổi trả: quy cách %q, muốn \"3,3m × 2\"", got)
	}
	if got := pieceTexts(f.get(o.ID).Lines[0].Pieces); got != "3,3m × 8 | 1,5m × 4" {
		t.Errorf("sau phiếu đổi trả, dòng 1 hóa đơn: quy cách %q", got)
	}
}

// 11.18: đổi đơn vị → giá lẻ theo đơn vị mới, giá bán / giảm về mặc định; khác kiểu thì bỏ quy cách, giữ số
// lượng, báo (dropped); cùng kiểu giữ quy cách. Đơn vị không thuộc hàng bị từ chối. Bắt: giữ giá lẻ cũ; giữ
// giảm cũ; bỏ quy cách khi không cần.
func TestUS11_AC18_DoiDonVi(t *testing.T) {
	f := newFx(t)
	p := f.product("NANO9-394")
	tam := f.unit(p, "tấm")
	f.setPrice(p, "tấm", i64(105000), nil)
	d := f.newDraft(f.staff)
	l := f.addLine(f.staff, d.ID, "NANO9-394", "mét", "1")
	if err := f.setPieces(d.ID, l, quick(t, units.PieceLen, "3x2")); err != nil {
		t.Fatal(err)
	}
	if err := f.editLine(f.staff, d.ID, l, sales.DraftLineEdit{Qty: rat("6"), Disc: i64(2000), Note: "ghi chú"}); err != nil {
		t.Fatal(err)
	}
	// Chọn lại đúng đơn vị đang dùng: không đổi gì (giữ giảm đã nhập).
	if ch, err := sales.ChangeDraftUnit(f.ctx, f.tx, f.staff, f.now, d.ID, l, 0); err != nil || ch.Dropped || ch.UnitReset {
		t.Errorf("chọn lại mét: %+v %v", ch, err)
	}
	if got := f.draft(d.ID).Lines[0]; !i64Eq(got.Disc, i64(2000)) || len(got.Pieces) != 1 {
		t.Errorf("chọn lại đơn vị đang dùng mà mất giảm hoặc quy cách: %+v", got)
	}
	ch, err := sales.ChangeDraftUnit(f.ctx, f.tx, f.staff, f.now, d.ID, l, tam)
	if err != nil {
		t.Fatal(err)
	}
	dropped := ch.Dropped
	got := f.draft(d.ID).Lines[0]
	if !dropped || len(got.Pieces) != 0 {
		t.Errorf("mét → tấm: dropped=%v, %d đoạn; muốn bỏ quy cách và báo", dropped, len(got.Pieces))
	}
	if got.UnitID != tam || got.UnitName != "tấm" || !ratEq(got.Qty, rat("6")) || !i64Eq(got.ListPrice, i64(105000)) ||
		got.Disc != nil || got.Price != nil || got.DiscPct != nil || got.UnitPrice != 105000 || got.Note != "ghi chú" {
		t.Errorf("sau đổi đơn vị: %+v; muốn tấm, số lượng 6, giá lẻ 105.000, không giảm, giữ ghi chú", got)
	}
	// Về đơn vị cơ bản (cùng kiểu với chính nó): không có quy cách thì dropped = false.
	if ch, err := sales.ChangeDraftUnit(f.ctx, f.tx, f.staff, f.now, d.ID, l, 0); err != nil || ch.Dropped {
		t.Errorf("tấm → mét: %+v, %v", ch, err)
	}
	if got := f.draft(d.ID).Lines[0]; got.UnitID != 0 || !i64Eq(got.ListPrice, i64(37000)) {
		t.Errorf("về mét: %+v", got)
	}
	// Cùng kiểu giữ quy cách: mét → mét.
	if err := f.setPieces(d.ID, l, quick(t, units.PieceLen, "3x2")); err != nil {
		t.Fatal(err)
	}
	if _, err := sales.ChangeDraftUnit(f.ctx, f.tx, f.staff, f.now, d.ID, l, tam); err != nil {
		t.Fatal(err)
	}
	if err := f.setPieces(d.ID, l, []units.Piece{{Kind: units.PieceText, Label: "  nguyên tấm  ", Count: rat("2")}}); err != nil {
		t.Fatal(err)
	}
	if got := f.draft(d.ID).Lines[0]; len(got.Pieces) != 1 || got.Pieces[0].Label != "nguyên tấm" {
		t.Errorf("chữ quy cách phải bỏ khoảng trắng đầu cuối: %+v", got.Pieces)
	}
	// Đơn vị của hàng khác.
	other := f.unit(f.product("NANO9-A803"), "tấm")
	_, err = sales.ChangeDraftUnit(f.ctx, f.tx, f.staff, f.now, d.ID, l, other)
	wantInputErr(t, err, "đơn vị của hàng khác")
}

// 11.24, FR-084: đổi mẫu cùng họ, còn kinh doanh; giữ số lượng, quy cách, ghi chú; giá lẻ mẫu mới, giảm về 0;
// mẫu mới có đơn vị cùng tên thì dùng đơn vị đó (của mẫu mới), không có thì về đơn vị cơ bản (khác kiểu thì
// bỏ quy cách, báo). Từ chối: khác họ, mẫu ngừng kinh doanh, hàng không có họ. Bắt: giữ product_unit_id của
// mẫu cũ; giữ giá lẻ cũ; mất ghi chú; cho đổi sang hàng khác họ.
func TestUS11_AC24_DoiMau(t *testing.T) {
	f := newFx(t)
	a803 := f.product("NANO9-A803")
	f.setPrice(a803, "mét", i64(41000), nil)
	f.setPrice(a803, "tấm", i64(120000), nil)
	d := f.newDraft(f.staff)
	l := f.addLine(f.staff, d.ID, "NANO9-394", "mét", "1")
	if err := f.setPieces(d.ID, l, quick(t, units.PieceLen, "3.3x8 1.5x4")); err != nil {
		t.Fatal(err)
	}
	if err := f.editLine(f.staff, d.ID, l, sales.DraftLineEdit{Qty: rat("32.4"), Disc: i64(2000), Note: "giao sáng"}); err != nil {
		t.Fatal(err)
	}
	// Chọn lại đúng mẫu đang dùng: không đổi gì.
	if ch, err := sales.ChangeDraftProduct(f.ctx, f.tx, f.staff, f.now, d.ID, l, f.product("NANO9-394").ID); err != nil || ch.Dropped || ch.UnitReset {
		t.Errorf("chọn lại mẫu đang dùng: %+v %v", ch, err)
	}
	if got := f.draft(d.ID).Lines[0]; !i64Eq(got.Disc, i64(2000)) {
		t.Errorf("chọn lại mẫu đang dùng mà mất giảm: %+v", got)
	}
	ch, err := sales.ChangeDraftProduct(f.ctx, f.tx, f.staff, f.now, d.ID, l, a803.ID)
	if err != nil {
		t.Fatal(err)
	}
	dropped := ch.Dropped || ch.UnitReset
	got := f.draft(d.ID).Lines[0]
	if dropped || got.ProductCode != "NANO9-A803" || got.UnitID != 0 || !ratEq(got.Qty, rat("32.4")) ||
		pieceTexts(got.Pieces) != "3,3m × 8 | 1,5m × 4" || got.Note != "giao sáng" || !i64Eq(got.ListPrice, i64(41000)) ||
		got.Disc != nil || got.UnitPrice != 41000 {
		t.Errorf("đổi mẫu (mét): dropped=%v %+v", dropped, got)
	}
	// Đơn vị tấm: dùng tấm của mẫu mới.
	l2 := f.addLine(f.staff, d.ID, "NANO9-394", "tấm", "3")
	if ch, err := sales.ChangeDraftProduct(f.ctx, f.tx, f.staff, f.now, d.ID, l2, a803.ID); err != nil || ch.UnitReset {
		t.Fatalf("đổi mẫu (tấm): %+v %v; muốn giữ tấm, không báo đổi đơn vị", ch, err)
	}
	if got := f.draft(d.ID).Lines[1]; got.UnitID != f.unit(a803, "tấm") || got.UnitName != "tấm" || !i64Eq(got.ListPrice, i64(120000)) {
		t.Errorf("đổi mẫu (tấm): đơn vị %d %q, giá lẻ %v; muốn tấm của NANO9-A803, 120.000", got.UnitID, got.UnitName, got.ListPrice)
	}
	// Mẫu cũ có đơn vị cuộn mà mẫu mới không có: về mét, quy cách chữ bỏ, báo.
	p394 := f.product("NANO9-394")
	if _, err := f.tx.Exec(f.ctx, `INSERT INTO product_units (product_id, unit_id, big_side, factor, position)
		VALUES ($1, (SELECT id FROM units WHERE name = 'cuộn'), 'unit', 30, 9)`, p394.ID); err != nil {
		t.Fatal(err)
	}
	l3 := f.addLine(f.staff, d.ID, "NANO9-394", "cuộn", "1")
	if err := f.setPieces(d.ID, l3, []units.Piece{{Kind: units.PieceText, Label: "nguyên cuộn", Count: rat("2")}}); err != nil {
		t.Fatal(err)
	}
	ch, err = sales.ChangeDraftProduct(f.ctx, f.tx, f.staff, f.now, d.ID, l3, a803.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !ch.UnitReset {
		t.Error("mẫu mới không có cuộn: về mét mà không báo (1 cuộn thành 1 mét, thu ngân phải biết)")
	}
	if got := f.draft(d.ID).Lines[2]; !ch.Dropped || got.UnitID != 0 || got.UnitName != "mét" || !ratEq(got.Qty, rat("2")) || len(got.Pieces) != 0 {
		t.Errorf("đổi mẫu không có cuộn: dropped=%v, %+v; muốn về mét, số lượng 2, bỏ quy cách", dropped, got)
	}
	// Từ chối, dòng giữ nguyên.
	if _, err := catalog.Discontinue(f.ctx, f.tx, catalog.Op{ActorID: f.owner.ID}, f.product("NANO9-A806").ID, true); err != nil {
		t.Fatal(err)
	}
	for name, code := range map[string]string{"khác họ": "TON-DASV-SLP-3D", "ngừng kinh doanh": "NANO9-A806"} {
		_, err := sales.ChangeDraftProduct(f.ctx, f.tx, f.staff, f.now, d.ID, l, f.product(code).ID)
		wantInputErr(t, err, name)
		if got := f.draft(d.ID).Lines[0]; got.ProductCode != "NANO9-A803" {
			t.Errorf("%s: dòng đổi thành %s", name, got.ProductCode)
		}
	}
	ls := f.addLine(f.staff, d.ID, "CAT-NEN", "khối", "1") // không có họ
	_, err = sales.ChangeDraftProduct(f.ctx, f.tx, f.staff, f.now, d.ID, ls, f.product("GACH-5050-01").ID)
	wantInputErr(t, err, "hàng không có họ")
}
