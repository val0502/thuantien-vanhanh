package sales_test

import (
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/sales"
	"thuantien/internal/textnorm"
)

// Trang Đơn hàng (tiêu chí 9.3–9.12, bản vẽ 7; T100): tìm, lọc hóa đơn, nháp, phiếu đổi trả; dòng tổng.
// Hôm nay là thứ Ba 22/12/2026 (giờ Việt Nam): tuần này bắt đầu 00:00 thứ Hai 21/12.

type docFx struct {
	*fx
	now                       time.Time
	a, b, c, d, e, cx, g      *sales.Order
	ret                       *sales.Return
	draftID                   int64
	tonName, shName, tonWords string
}

func vn(m time.Month, d, h, mi, s int) time.Time {
	return time.Date(2026, m, d, h, mi, s, 0, time.FixedZone("ICT", 7*3600))
}

func newDocFx(t *testing.T) *docFx {
	f := &docFx{fx: newFx(t), now: vn(12, 22, 10, 0, 0)}
	ton := f.product("TON-DASV-SLP-3D")
	f.setPrice(ton, "mét", i64(85000), nil)
	f.tonName, f.shName = ton.Name, f.product("SH-3X6-12").Name
	sh := func() sales.LineInput { return f.line("SH-3X6-12", "cây", "1") }
	tn := func() sales.LineInput { return f.line("TON-DASV-SLP-3D", "mét", "2") }
	at := func(t time.Time) { f.fx.now = t }

	at(vn(11, 28, 15, 0, 0)) // tháng trước
	f.a = f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{sh()}, Cash: 10_000_000})
	at(vn(12, 1, 0, 0, 0)) // đầu tháng này
	f.b = f.paid(f.owner, sales.OrderInput{Lines: []sales.LineInput{tn()}, Note: "Giao trước 9 giờ"}, func(due int64) (int64, int64) { return 0, due })
	at(vn(12, 15, 9, 0, 0)) // bán nợ cả
	f.c = f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{sh(), tn()}})
	at(vn(12, 20, 23, 59, 59)) // Chủ nhật, tuần trước; trả hỗn hợp đủ
	f.d = f.paid(f.owner, sales.OrderInput{Lines: []sales.LineInput{sh()}}, func(due int64) (int64, int64) { return due / 2, due - due/2 })
	at(vn(12, 21, 0, 0, 0)) // thứ Hai, tuần này; trả một phần tiền mặt
	f.e = f.paid(f.staff, sales.OrderInput{Lines: []sales.LineInput{tn()}}, func(due int64) (int64, int64) { return due / 3, 0 })
	at(vn(12, 22, 8, 0, 0)) // hôm nay, rồi hủy
	f.cx = f.mustCreate(f.staff, sales.OrderInput{Lines: []sales.LineInput{sh()}, Cash: 10_000_000})
	f.cancelBySQL(f.cx.ID)
	at(vn(12, 22, 9, 0, 0)) // hôm nay, bán nợ, có phiếu đổi trả trừ nợ
	f.g = sh22(f.fx, 0, nil)
	at(vn(12, 22, 9, 30, 0))
	f.ret = f.mustRet(f.owner, f.g, "1", sales.ReturnInput{})
	at(vn(12, 22, 9, 45, 0))
	d, err := sales.NewDraft(f.ctx, f.tx, f.staff, f.fx.now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sales.AddDraftLine(f.ctx, f.tx, f.staff, f.fx.now, d.ID, sales.DraftLineAdd{ProductID: ton.ID, UnitID: f.unit(ton, "mét"), Qty: rat("3")}); err != nil {
		t.Fatal(err)
	}
	f.draftID = d.ID
	return f
}

// paid lập đơn in với tiền mặt, chuyển khoản tính từ khách cần trả (pay): lập thử trong savepoint để biết số
// tiền, bỏ savepoint (mã đơn quay lại), rồi lập thật.
func (f *docFx) paid(actor *auth.User, in sales.OrderInput, pay func(due int64) (cash, transfer int64)) *sales.Order {
	f.t.Helper()
	sp, err := f.tx.Begin(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	o, err := sales.Create(f.ctx, sp, actor, f.fx.now, in)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := sp.Rollback(f.ctx); err != nil {
		f.t.Fatal(err)
	}
	in.Cash, in.Transfer = pay(o.AmountDue)
	return f.mustCreate(actor, in)
}

func (f *docFx) search(q sales.DocQuery) *sales.DocList {
	f.t.Helper()
	if q.PageSize == 0 {
		q.PageSize = 100
	}
	l, err := sales.SearchDocs(f.ctx, f.tx, q, f.now)
	if err != nil {
		f.t.Fatalf("%+v: %v", q, err)
	}
	return l
}

func docCodes(l *sales.DocList) string {
	var out []string
	for _, r := range l.Rows {
		if r.Kind == sales.KindDraft {
			out = append(out, "nháp")
		} else {
			out = append(out, r.Code)
		}
	}
	return strings.Join(out, " ")
}

func (f *docFx) want(what string, q sales.DocQuery, want ...*sales.Order) {
	f.t.Helper()
	var w []string
	for _, o := range want {
		w = append(w, o.Code)
	}
	if got := docCodes(f.search(q)); got != strings.Join(w, " ") {
		f.t.Errorf("%s: %q, muốn %q", what, got, strings.Join(w, " "))
	}
}

// 9.3, 9.5: mặc định chỉ hóa đơn chưa hủy trong tháng này, mới nhất trước (đơn tháng trước, đơn hủy, nháp,
// phiếu đổi trả không có).
func TestUS9_AC3_MacDinh(t *testing.T) {
	f := newDocFx(t)
	q := sales.DefaultDocQuery()
	if q.Kind != sales.KindSale || q.Time != sales.TimeMonth || strings.Join(q.Status, ",") != sales.StatusCompleted {
		t.Fatalf("mặc định: %+v", q)
	}
	f.want("mặc định", q, f.g, f.e, f.d, f.c, f.b)
}

// 9.4: mã đơn 1 / bh1 / 000001 / " BH000001 " ra đơn tháng trước dù lọc tháng này; mã là số đúng, không phải
// "có chứa" (0 không ra gì, 11 không ra BH000001); mục lọc khác vẫn áp dụng; mã sai dạng báo lỗi.
func TestUS9_AC4_MaDon(t *testing.T) {
	f := newDocFx(t)
	for _, code := range []string{"1", "bh1", "000001", " BH000001 ", "Bh0001"} {
		q := sales.DefaultDocQuery()
		q.Code = code
		f.want("mã "+code, q, f.a)
	}
	for _, code := range []string{"0", "11", "bh9"} {
		q := sales.DefaultDocQuery()
		q.Code = code
		f.want("mã "+code, q)
	}
	q := sales.DefaultDocQuery()
	q.Code, q.Seller = "1", f.owner.Username
	f.want("mã 1 + người bán chủ (đơn của nhân viên)", q)
	// Có mã thì bỏ qua Trạng thái, Loại (sửa 22/12/2026): mã là duy nhất, tiền tố chọn loại.
	q = sales.DefaultDocQuery()
	q.Code = f.cx.Code
	f.want("mã đơn đã hủy, trạng thái mặc định", q, f.cx)
	q.Status = []string{sales.StatusReturned}
	f.want("mã đơn đã hủy, tick Có đổi trả", q, f.cx)
	q.Status = nil
	f.want("mã đơn đã hủy, không tick trạng thái", q, f.cx)
	for _, kind := range []string{sales.KindSale, sales.KindReturn, sales.KindDraft, sales.KindAll} {
		q = sales.DefaultDocQuery()
		q.Kind, q.Code = kind, "tr1"
		if got := docCodes(f.search(q)); got != f.ret.Code {
			t.Errorf("phiếu đổi trả tr1, Loại %s: %q, muốn %q", kind, got, f.ret.Code)
		}
		q.Code = "1"
		f.want("mã 1, Loại "+kind, q, f.a)
	}
	q = sales.DefaultDocQuery()
	q.Code, q.Pay = f.a.Code, []string{sales.PayDebt}
	f.want("mã đơn trả đủ + Còn nợ: các mục lọc khác vẫn áp dụng", q)
	for _, bad := range []string{"abc", "bh", "12a", "bh-12"} {
		q := sales.DefaultDocQuery()
		q.Code = bad
		_, err := sales.SearchDocs(f.ctx, f.tx, q, f.now)
		wantInputErr(t, err, "mã "+bad)
	}
}

// 9.7: nhiều chữ trong ô Hàng là AND, không dấu, trên cùng một hàng; hai chữ nằm ở hai hàng khác nhau của
// cùng đơn thì không khớp.
func TestUS9_AC7_TimHang(t *testing.T) {
	f := newDocFx(t)
	tw := strings.Fields(textnorm.Fold(f.tonName))
	sw := strings.Fields(textnorm.Fold(f.shName))
	onlyTon, onlySh := uniqueWord(tw, sw), uniqueWord(sw, tw)
	if onlyTon == "" || onlySh == "" || len(tw) < 2 {
		t.Fatalf("dữ liệu mẫu: cần tên hàng có chữ riêng: %q / %q", f.tonName, f.shName)
	}
	q := sales.DefaultDocQuery()
	q.Time = sales.TimeAny
	q.Item = strings.ToUpper(tw[0] + "  " + tw[len(tw)-1]) // hoa, hai khoảng trắng: vẫn khớp
	f.want("hai chữ của tên tôn", q, f.e, f.c, f.b)
	q.Item = f.tonName // gõ có dấu đủ tên
	f.want("tên tôn có dấu", q, f.e, f.c, f.b)
	q.Item = onlyTon + " " + onlySh // đơn c có cả hai hàng nhưng không hàng nào đủ hai chữ
	f.want("chữ của hai hàng khác nhau", q)
	q.Item = "TON-DASV-SLP-3D"
	f.want("mã hàng", q, f.e, f.c, f.b)
	for _, wild := range []string{"%", "_", "\\"} { // ký tự đặc biệt của LIKE: tìm đúng chữ, không ra mọi đơn
		q.Item = wild
		f.want("ô Hàng "+wild, q)
	}
}

// uniqueWord là chữ của a không có trong b.
func uniqueWord(a, b []string) string {
	for _, w := range a {
		found := false
		for _, x := range b {
			if strings.Contains(x, w) || strings.Contains(w, x) {
				found = true
			}
		}
		if !found && len(w) > 1 {
			return w
		}
	}
	return ""
}

// 9.6, 9.12: ô Ghi chú tìm trong ghi chú đơn, không dấu, AND.
func TestUS9_AC6_GhiChu(t *testing.T) {
	f := newDocFx(t)
	q := sales.DefaultDocQuery()
	q.Note = "giao truoc"
	f.want("ghi chú", q, f.b)
	q.Note = "giao sau"
	f.want("ghi chú không đủ chữ", q)
}

// 9.8: từng mục lọc, và kết hợp AND.
func TestUS9_AC8_BoLoc(t *testing.T) {
	f := newDocFx(t)
	base := func() sales.DocQuery { q := sales.DefaultDocQuery(); q.Time = sales.TimeAny; return q }
	cases := []struct {
		name string
		mod  func(*sales.DocQuery)
		want []*sales.Order
	}{
		{"toàn thời gian", func(q *sales.DocQuery) {}, []*sales.Order{f.g, f.e, f.d, f.c, f.b, f.a}},
		{"hôm nay", func(q *sales.DocQuery) { q.Time = sales.TimeToday }, []*sales.Order{f.g}},
		{"hôm qua (thứ Hai 00:00)", func(q *sales.DocQuery) { q.Time = sales.TimeYesterday }, []*sales.Order{f.e}},
		{"tuần này từ 00:00 thứ Hai", func(q *sales.DocQuery) { q.Time = sales.TimeWeek }, []*sales.Order{f.g, f.e}},
		{"tuần trước 14/12 tới 23:59:59 Chủ nhật 20/12", func(q *sales.DocQuery) { q.Time = sales.TimeLastWeek }, []*sales.Order{f.d, f.c}},
		{"7 ngày qua (16–22/12)", func(q *sales.DocQuery) { q.Time = sales.Time7Days }, []*sales.Order{f.g, f.e, f.d}},
		{"tháng trước", func(q *sales.DocQuery) { q.Time = sales.TimeLastMonth }, []*sales.Order{f.a}},
		{"30 ngày qua (23/11–22/12)", func(q *sales.DocQuery) { q.Time = sales.Time30Days }, []*sales.Order{f.g, f.e, f.d, f.c, f.b, f.a}},
		{"năm nay", func(q *sales.DocQuery) { q.Time = sales.TimeYear }, []*sales.Order{f.g, f.e, f.d, f.c, f.b, f.a}},
		{"khoảng 1/12–20/12 (gồm cả hai ngày)", func(q *sales.DocQuery) {
			q.Time, q.From, q.To = sales.TimeRange, vn(12, 1, 12, 0, 0), vn(12, 20, 0, 0, 0)
		}, []*sales.Order{f.d, f.c, f.b}},
		{"còn nợ", func(q *sales.DocQuery) { q.Pay = []string{sales.PayDebt} }, []*sales.Order{f.g, f.e, f.c}},
		{"đã trả đủ", func(q *sales.DocQuery) { q.Pay = []string{sales.PayPaid} }, []*sales.Order{f.d, f.b, f.a}},
		{"còn nợ + đã trả đủ", func(q *sales.DocQuery) { q.Pay = []string{sales.PayDebt, sales.PayPaid} }, []*sales.Order{f.g, f.e, f.d, f.c, f.b, f.a}},
		{"tiền mặt", func(q *sales.DocQuery) { q.Method = []string{sales.MethodCash} }, []*sales.Order{f.e, f.a}},
		{"chuyển khoản", func(q *sales.DocQuery) { q.Method = []string{sales.MethodTransfer} }, []*sales.Order{f.b}},
		{"hỗn hợp", func(q *sales.DocQuery) { q.Method = []string{sales.MethodMixed} }, []*sales.Order{f.d}},
		{"tiền mặt + hỗn hợp", func(q *sales.DocQuery) { q.Method = []string{sales.MethodCash, sales.MethodMixed} }, []*sales.Order{f.e, f.d, f.a}},
		{"đã hủy", func(q *sales.DocQuery) { q.Status = []string{sales.StatusCancelled} }, []*sales.Order{f.cx}},
		{"có đổi trả", func(q *sales.DocQuery) { q.Status = []string{sales.StatusReturned} }, []*sales.Order{f.g}},
		{"hoàn thành + đã hủy", func(q *sales.DocQuery) { q.Status = []string{sales.StatusCompleted, sales.StatusCancelled} }, []*sales.Order{f.g, f.cx, f.e, f.d, f.c, f.b, f.a}},
		{"không tick trạng thái nào = không lọc", func(q *sales.DocQuery) { q.Status = nil }, []*sales.Order{f.g, f.cx, f.e, f.d, f.c, f.b, f.a}},
		{"người bán chủ", func(q *sales.DocQuery) { q.Seller = f.owner.Username }, []*sales.Order{f.d, f.b}},
		{"AND: nhân viên + còn nợ + tuần này", func(q *sales.DocQuery) {
			q.Seller, q.Pay, q.Time = f.staff.Username, []string{sales.PayDebt}, sales.TimeWeek
		}, []*sales.Order{f.g, f.e}},
		{"AND: còn nợ + tiền mặt", func(q *sales.DocQuery) {
			q.Pay, q.Method = []string{sales.PayDebt}, []string{sales.MethodCash}
		}, []*sales.Order{f.e}},
	}
	for _, c := range cases {
		q := base()
		c.mod(&q)
		f.want(c.name, q, c.want...)
	}
	q := base()
	q.Time = "tuan-sau"
	_, err := sales.SearchDocs(f.ctx, f.tx, q, f.now)
	wantInputErr(t, err, "mốc thời gian lạ")
	q = base()
	q.Pay = []string{"no"}
	_, err = sales.SearchDocs(f.ctx, f.tx, q, f.now)
	wantInputErr(t, err, "thanh toán lạ")
	q = base()
	q.Time, q.From, q.To = sales.TimeRange, vn(12, 20, 0, 0, 0), vn(12, 1, 0, 0, 0)
	_, err = sales.SearchDocs(f.ctx, f.tx, q, f.now)
	wantInputErr(t, err, "từ ngày sau đến ngày")
}

// 9.8, 9.10: Loại nháp, phiếu đổi trả, tất cả; nháp không có mã, xếp theo lúc sửa cuối.
func TestUS9_AC10_Loai(t *testing.T) {
	f := newDocFx(t)
	q := sales.DefaultDocQuery()
	q.Kind = sales.KindDraft
	l := f.search(q)
	if docCodes(l) != "nháp" || l.Rows[0].ID != f.draftID || l.Rows[0].Code != "" || l.Rows[0].AmountDue <= 0 {
		t.Errorf("nháp: %+v", l.Rows)
	}
	q.Kind = sales.KindReturn
	if got := docCodes(f.search(q)); got != f.ret.Code {
		t.Errorf("phiếu đổi trả: %q", got)
	}
	q.Kind = sales.KindAll
	q.Time = sales.TimeToday
	if got, want := docCodes(f.search(q)), "nháp "+f.ret.Code+" "+f.g.Code; got != want {
		t.Errorf("tất cả hôm nay: %q, muốn %q (đơn hủy ẩn theo trạng thái mặc định)", got, want)
	}
	q.Kind = sales.KindAll
	q.Item = f.tonName
	if got, want := docCodes(f.search(q)), "nháp"; got != want {
		t.Errorf("tất cả hôm nay, hàng tôn: %q, muốn %q", got, want)
	}
	// 9.5 (sửa 22/12/2026): có tick Trạng thái mà không tick Hoàn thành thì không có nháp.
	q = sales.DefaultDocQuery()
	q.Kind, q.Time = sales.KindAll, sales.TimeToday
	for _, c := range []struct {
		st    []string
		draft bool
	}{
		{nil, true},
		{[]string{sales.StatusCompleted}, true},
		{[]string{sales.StatusCancelled, sales.StatusCompleted}, true},
		{[]string{sales.StatusCancelled}, false},
		{[]string{sales.StatusReturned}, false},
		{[]string{sales.StatusCancelled, sales.StatusReturned}, false},
	} {
		q.Status = c.st
		if got := strings.Contains(docCodes(f.search(q)), "nháp"); got != c.draft {
			t.Errorf("Tất cả, Trạng thái %v: có nháp %v, muốn %v", c.st, got, c.draft)
		}
	}
	q = sales.DefaultDocQuery()
	q.Kind = "don-dat"
	_, err := sales.SearchDocs(f.ctx, f.tx, q, f.now)
	wantInputErr(t, err, "loại lạ")
}

// 9.9: dòng tổng tính trên mọi đơn khớp, không chỉ trang đang xem; đơn hủy, nháp không cộng tiền; còn nợ
// đúng SC-005 (phiếu đổi trả trừ nợ). Mỗi dòng: hàng, người bán, có đổi trả, đã trả = cần trả − còn nợ.
func TestUS9_AC9_DongTong(t *testing.T) {
	f := newDocFx(t)
	q := sales.DefaultDocQuery()
	q.Time, q.Status, q.PageSize = sales.TimeAny, nil, 2
	l, err := sales.SearchDocs(f.ctx, f.tx, q, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Rows) != 2 || l.Count != 7 {
		t.Fatalf("trang 1 cỡ 2: %d dòng, tổng %d đơn, muốn 2 và 7", len(l.Rows), l.Count)
	}
	var due, debt int64
	for _, o := range []*sales.Order{f.a, f.b, f.c, f.d, f.e, f.g} {
		due += o.AmountDue
		debt += f.balanceDebt(o.ID)
	}
	if l.AmountDue != due || l.Debt != debt || l.Paid != due-debt {
		t.Errorf("dòng tổng: cần trả %d đã trả %d còn nợ %d; muốn %d %d %d", l.AmountDue, l.Paid, l.Debt, due, due-debt, debt)
	}
	q.Page = 4
	if l := f.search(q); len(l.Rows) != 1 || l.Count != 7 || l.AmountDue != due {
		t.Errorf("trang 4: %d dòng, tổng %d, cần trả %d", len(l.Rows), l.Count, l.AmountDue)
	}
	q = sales.DefaultDocQuery()
	q.Code = f.g.Code
	r := f.search(q).Rows[0]
	if !r.HasReturn || r.Seller != f.staff.Username || r.Debt != f.balanceDebt(f.g.ID) || r.Paid != r.AmountDue-r.Debt ||
		len(r.Items) != 1 || r.Items[0] != f.shName {
		t.Errorf("dòng đơn có đổi trả: %+v", r)
	}
	q.Code = f.c.Code
	if r := f.search(q).Rows[0]; r.HasReturn || len(r.Items) != 2 {
		t.Errorf("dòng đơn hai hàng: %+v", r)
	}
}

func (f *docFx) balanceDebt(id int64) int64 {
	f.t.Helper()
	var d int64
	if err := f.tx.QueryRow(f.ctx, `SELECT debt FROM sale_order_balances WHERE order_id = $1`, id).Scan(&d); err != nil {
		f.t.Fatal(err)
	}
	return d
}

// vn_fold (migration 00023) phải cho đúng như textnorm.Fold trên mọi tên hàng của danh mục mẫu thật và các
// chữ khó (hoa có dấu, đ/Đ, khoảng trắng thừa), để tìm trong câu truy vấn khớp với tìm ở chỗ khác.
func TestVnFold_GiongTextnorm(t *testing.T) {
	f := newFx(t)
	rows, err := f.tx.Query(f.ctx, `SELECT s, vn_fold(s) FROM (SELECT name AS s FROM products
		UNION ALL SELECT unnest($1::text[])) x`, []string{"  ĐƯỜNG  Ống  ", "Tôn Hoa Sen 4 DEM 5", "ỨNG ỬNG ỰNG Ỳ Ỷ Ỹ Ỵ", "Gạch Đồng Tâm", "Xi\tmăng"})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		var s, got string
		if err := rows.Scan(&s, &got); err != nil {
			t.Fatal(err)
		}
		if want := textnorm.Fold(s); got != want {
			t.Errorf("vn_fold(%q) = %q, muốn %q", s, got, want)
		}
		n++
	}
	if rows.Err() != nil || n < 100 {
		t.Fatalf("chỉ kiểm %d tên (%v)", n, rows.Err())
	}
}
