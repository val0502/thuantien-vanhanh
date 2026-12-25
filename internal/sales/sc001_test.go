package sales_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// SC-001 (research R12): lập lại mọi hóa đơn "Hoàn thành" trong file chi tiết hóa đơn KiotViet (đã ẩn danh)
// bằng chính sales.Create, tài khoản chủ, làm tròn tới 1 đồng như KiotViet (anh Dũng chốt 20/12/2026). Tổng
// tiền hàng, thu khác, khách cần trả, còn nợ khớp 100%. Hóa đơn không lập được (thiếu mã hàng, đơn vị, giá
// lẻ đồng) đếm và in ra. Lệch thì báo anh Dũng, không sửa test cho qua.
//
// Giá bán dòng = cột "Giá bán" của KiotViet (= "Đơn giá" − "Giảm giá"): hàm lập đơn nhận giá bán hoặc giảm
// trên giá lẻ, không nhận cả hai; giá lẻ hiện tại của danh mục có thể khác lúc bán.

type kvInvoice struct {
	code                                 string
	at                                   time.Time
	goods, orderDisc, charges, due, paid int64
	cash, transfer                       int64
	lines                                []kvLine
}

type kvLine struct {
	code, unit string
	qty        string
	price      int64
	priceText  string // "Giá bán" như trong file (KiotViet cho số lẻ đồng)
}

func readKVInvoices(t *testing.T) (invs []*kvInvoice, skipped map[string]int) {
	t.Helper()
	files, _ := filepath.Glob("../../docs/du-lieu-mau/DanhSachChiTietHoaDon_*.xlsx")
	if len(files) != 1 {
		t.Fatalf("cần đúng một file chi tiết hóa đơn mẫu, có %v", files)
	}
	x, err := excelize.OpenFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	rows, err := x.GetRows(x.GetSheetList()[0])
	if err != nil {
		t.Fatal(err)
	}
	col := map[string]int{}
	for i, h := range rows[0] {
		col[h] = i
	}
	cell := func(r []string, name string) string {
		i, ok := col[name]
		if !ok {
			t.Fatalf("file thiếu cột %q", name)
		}
		if i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}
	num := func(r []string, name string) int64 {
		s := cell(r, name)
		if s == "" {
			return 0
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatalf("cột %q: %q", name, s)
		}
		return int64(v + 0.5*sign(v))
	}
	zone := time.FixedZone("ICT", 7*3600)
	byCode := map[string]*kvInvoice{}
	skipped = map[string]int{}
	for _, r := range rows[1:] {
		code := cell(r, "Mã hóa đơn")
		if st := cell(r, "Trạng thái"); st != "Hoàn thành" {
			if byCode[code] == nil {
				skipped[st]++
				byCode[code] = &kvInvoice{} // đánh dấu đã đếm
			}
			continue
		}
		inv := byCode[code]
		if inv == nil {
			at, err := time.ParseInLocation("2006-01-02 15:04:05", cell(r, "Thời gian"), zone)
			if err != nil {
				t.Fatalf("%s: thời gian %q", code, cell(r, "Thời gian"))
			}
			inv = &kvInvoice{code: code, at: at, goods: num(r, "Tổng tiền hàng"), orderDisc: num(r, "Giảm giá hóa đơn"),
				charges: num(r, "Thu khác"), due: num(r, "Khách cần trả"), paid: num(r, "Khách đã trả"),
				cash: num(r, "Tiền mặt"), transfer: num(r, "Chuyển khoản") + num(r, "Thẻ") + num(r, "Ví")}
			byCode[code] = inv
			invs = append(invs, inv)
		}
		inv.lines = append(inv.lines, kvLine{code: cell(r, "Mã hàng"), unit: cell(r, "ĐVT"), qty: cell(r, "Số lượng"),
			price: num(r, "Giá bán"), priceText: cell(r, "Giá bán")})
	}
	sort.Slice(invs, func(i, j int) bool { return invs[i].at.Before(invs[j].at) })
	return invs, skipped
}

func sign(v float64) float64 {
	if v < 0 {
		return -1
	}
	return 1
}

func TestSC001_LapLaiHoaDonKiotViet(t *testing.T) {
	if testing.Short() {
		t.Skip("bỏ SC-001 khi chạy -short")
	}
	f := newFx(t)
	f.set(settings.KeyRoundingStep, "1")
	invs, skipped := readKVInvoices(t)
	products := map[string]*catalog.Product{}
	product := func(code string) *catalog.Product {
		if p, ok := products[code]; ok {
			return p
		}
		p, err := catalog.GetProductByCode(f.ctx, f.tx, code)
		if err != nil {
			p = nil
		}
		products[code] = p
		return p
	}

	notMade := map[string][]string{} // lý do -> mã hóa đơn
	var made int
	var mismatch []string
	for _, inv := range invs {
		in := sales.OrderInput{Cash: inv.cash, Transfer: inv.transfer}
		if inv.orderDisc > 0 {
			in.OrderDisc = i64(inv.orderDisc)
		}
		if inv.charges > 0 {
			in.Charges = []sales.ChargeInput{{Name: "Thu khác", Amount: inv.charges}}
		}
		reason := ""
		for _, l := range inv.lines {
			p := product(l.code)
			if p == nil {
				reason = "thiếu mã hàng " + l.code
				break
			}
			kvUnit := l.unit
			if kvUnit == "m" { // đặc tả 001: "m" gộp vào "mét" khi chuyển danh mục KiotViet
				kvUnit = "mét"
			}
			unit, ok := int64(-1), false
			if strings.EqualFold(kvUnit, p.BaseUnit) {
				unit, ok = 0, true
			}
			for _, u := range p.Units {
				if !ok && strings.EqualFold(kvUnit, u.Unit) {
					unit, ok = u.ID, true
				}
			}
			if !ok {
				reason = "thiếu đơn vị " + l.code + " " + l.unit
				break
			}
			if _, err := strconv.ParseInt(l.priceText, 10, 64); err != nil && l.priceText != "" {
				reason = "giá bán có số lẻ đồng (" + l.code + " " + l.priceText + " đ), phần mềm chỉ nhận đồng nguyên"
				break
			}
			q, err := units.ParseDecimal(l.qty)
			if err != nil {
				t.Fatalf("%s: số lượng %q", inv.code, l.qty)
			}
			in.Lines = append(in.Lines, sales.LineInput{ProductID: p.ID, UnitID: unit, Qty: q, Price: i64(l.price)})
		}
		if reason != "" {
			notMade[reason] = append(notMade[reason], inv.code)
			continue
		}
		f.now = inv.at
		o, err := f.create(f.owner, in)
		var ie *sales.InputError
		if errors.As(err, &ie) {
			notMade["từ chối: "+ie.Msg] = append(notMade["từ chối: "+ie.Msg], inv.code)
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", inv.code, err)
		}
		made++
		kvDebt := inv.due - inv.paid
		if kvDebt < 0 {
			kvDebt = 0
		}
		if o.GoodsTotal != inv.goods || o.ChargesTotal != inv.charges || o.AmountDue != inv.due || o.Debt != kvDebt {
			mismatch = append(mismatch, fmt.Sprintf("%s: tiền hàng %d/%d, thu khác %d/%d, khách cần trả %d/%d, còn nợ %d/%d",
				inv.code, o.GoodsTotal, inv.goods, o.ChargesTotal, inv.charges, o.AmountDue, inv.due, o.Debt, kvDebt))
		}
	}

	t.Logf("SC-001: %d hóa đơn Hoàn thành, lập lại %d; bỏ qua theo trạng thái %v", len(invs), made, skipped)
	reasons := make([]string, 0, len(notMade))
	for r := range notMade {
		reasons = append(reasons, r)
	}
	sort.Strings(reasons)
	for _, r := range reasons {
		t.Logf("không lập được (%d): %s — %s", len(notMade[r]), r, strings.Join(first(notMade[r], 5), ", "))
	}
	// Chỉ được không lập vì thiếu mã hàng, đơn vị, giá lẻ đồng; hàm lập đơn từ chối hóa đơn nào là lỗi.
	for _, r := range reasons {
		if strings.HasPrefix(r, "từ chối: ") {
			t.Errorf("hàm lập đơn từ chối %d hóa đơn: %s", len(notMade[r]), r)
		}
	}
	// Lần chạy 20/12/2026 lập lại 1.738 hóa đơn; ít hơn nhiều là danh mục mẫu hoặc cách đọc file đã hỏng.
	if made < 1700 {
		t.Errorf("chỉ lập lại %d hóa đơn, muốn ít nhất 1.700", made)
	}
	for _, m := range first(mismatch, 30) {
		t.Errorf("lệch KiotViet: %s", m)
	}
	if len(mismatch) > 30 {
		t.Errorf("... và %d hóa đơn lệch nữa", len(mismatch)-30)
	}
}

func first(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
