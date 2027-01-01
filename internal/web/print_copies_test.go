package web

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"thuantien/internal/customers"
	"thuantien/internal/sales"
	"thuantien/internal/settings"
	"thuantien/internal/units"
)

// In nhiều liên, câu xác nhận, ô ký, chỉ đen trắng (spec.md tiêu chí 5.5, 5.6, 5.8, 6.16; FR-053, FR-054;
// contracts/phieu-in.md; tasks.md T075, T076). Mỗi test ghi lỗi nó bắt. Phần sang trang (5.7) kiểm trên PDF
// ở browser_print_test.go.

const (
	confirmSale = "Khách hàng xác nhận đã nhận đủ hàng, đúng số lượng, quy cách và chất lượng như trên"
	signBuyer   = "Người mua hàng"
	signSeller  = "Người bán hàng"
	signHint    = "(ký, ghi rõ họ tên)"
)

// copyLabels trả tên liên theo thứ tự xuất hiện trong trang in (mỗi khối liên có data-lien).
func copyLabels(body string) []string {
	var out []string
	for _, m := range regexp.MustCompile(`data-lien="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		out = append(out, m[1])
	}
	return out
}

// Bắt: số liên viết cứng; sai thứ tự hoặc sai tên liên; liên 2 thiếu dòng hàng (chỉ in đầu phiếu);
// thiết lập đọc một lần lúc khởi động (đổi không ăn).
func TestUS5_AC5_SoLien(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	o := debtOrder(t, s, time.Date(2026, 12, 18, 9, 0, 0, 0, vnZone), 1284567, 500000)
	path := fmt.Sprintf("/sales/%d/print", o.ID)
	for _, c := range []struct {
		copies string
		want   []string
	}{
		{"", []string{"Liên 1: Lưu", "Liên 2: Giao khách"}}, // mặc định 2
		{"1", []string{"Liên 1: Lưu"}},
		{"3", []string{"Liên 1: Lưu", "Liên 2: Giao khách", "Liên 3: Liên 3"}},
		{"2", []string{"Liên 1: Lưu", "Liên 2: Giao khách"}},
	} {
		if c.copies != "" {
			setSetting(t, s, settings.KeyPrintCopies, c.copies)
		}
		_, body := get(staff, path, nil)
		if got := copyLabels(body); strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("số liên %q: các liên %v, muốn %v", c.copies, got, c.want)
		}
		n := len(c.want)
		for _, w := range []string{"SH-2X4-12", "HÓA ĐƠN BÁN HÀNG", "Khách cần trả", confirmSale} {
			if got := strings.Count(body, w); got != n {
				t.Errorf("số liên %q: %q có %d lần, muốn %d (mỗi liên đủ nội dung)", c.copies, w, got, n)
			}
		}
	}
}

// Bắt: câu nợ in cả khi hết nợ; số nợ lấy lúc lập đơn thay vì lúc in (FR-052); thiếu ô ký; tên người bán
// không in dưới ô người bán.
func TestUS5_AC6_KyNhan(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	setSetting(t, s, settings.KeyPrintCopies, "1")
	o := debtOrder(t, s, time.Date(2026, 12, 18, 9, 0, 0, 0, vnZone), 1284567, 500000)
	path := fmt.Sprintf("/sales/%d/print", o.ID)
	_, body := get(staff, path, nil)
	for _, w := range []string{confirmSale + "; xác nhận còn nợ 784.567 đ.", signBuyer, signSeller} {
		if !strings.Contains(body, w) {
			t.Errorf("đơn nợ: thiếu %q", w)
		}
	}
	if n := strings.Count(body, signHint); n != 2 {
		t.Errorf("\"%s\" có %d lần, muốn 2 (hai ô ký)", signHint, n)
	}
	if !regexp.MustCompile(`(?s)` + signSeller + `.*?data-seller>chu<`).MatchString(body) {
		t.Error("dưới ô người bán thiếu tên tài khoản người bán (chu)")
	}
	// Thu hết nợ rồi in lại: không còn câu nợ, số nợ theo lúc in.
	if _, err := sales.AddReceipt(context.Background(), s.DB, chuUser(t, s), time.Now(), o.ID,
		sales.ReceiptInput{Method: sales.MethodCash, Amount: 784567}); err != nil {
		t.Fatal(err)
	}
	_, body = get(staff, path+"?reprint=1", nil)
	if !strings.Contains(body, confirmSale+".") || strings.Contains(body, "xác nhận còn nợ") {
		t.Error("hết nợ: câu xác nhận phải không có phần nợ")
	}
	// Đơn trả đủ ngay: câu không nợ, vẫn có ô ký.
	paid := debtOrder(t, s, time.Date(2026, 12, 18, 10, 0, 0, 0, vnZone), 200000, 200000)
	_, body = get(staff, fmt.Sprintf("/sales/%d/print", paid.ID), nil)
	if !strings.Contains(body, confirmSale+".") || strings.Contains(body, "còn nợ") || !strings.Contains(body, signBuyer) {
		t.Error("đơn trả đủ: cần câu xác nhận không nợ và ô ký")
	}
}

// Bắt: tạm tính bị in theo số liên (kể cả khi đặt 3 liên), có câu xác nhận hoặc ô ký (chưa phải chứng từ).
func TestUS5_AC8_TamTinhMotBan(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	setSetting(t, s, settings.KeyPrintCopies, "3")
	path := newDraftWeb(t, staff)
	staff.do("POST", path+"/lines", url.Values{"product": {fmt.Sprint(pid)}, "unit": {"0"}, "qty": {"2"}})
	_, body := get(staff, path+"/print", nil)
	if n := strings.Count(body, "SH-2X4-12"); n != 1 {
		t.Errorf("tạm tính có %d lần mã hàng, muốn 1 bản", n)
	}
	for _, bad := range []string{"Liên 1", "data-lien", "xác nhận", signBuyer, signSeller, signHint} {
		if strings.Contains(body, bad) {
			t.Errorf("tạm tính không được có %q", bad)
		}
	}
}

// Chỉ chữ, kẻ đen trên nền trắng (FR-054): CSS của trang in không tô nền, không chữ màu. Bắt: nền xám
// cho dòng tên cột, chữ xám cho phần phụ (in kim ra mờ, nhòe).
func TestUS5_ChiDenTrang(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	o := debtOrder(t, s, time.Date(2026, 12, 18, 9, 0, 0, 0, vnZone), 100000, 0)
	path := newDraftWeb(t, staff)
	for _, p := range []string{fmt.Sprintf("/sales/%d/print", o.ID), path + "/print"} {
		_, body := get(staff, p, nil)
		css := strings.Join(regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindAllString(body, -1), "\n")
		for _, m := range regexp.MustCompile(`(?i)(background(?:-color)?|(?:^|[;{\s])color|border(?:-[a-z]+)?)\s*:\s*([^;}]+)`).FindAllStringSubmatch(css, -1) {
			for _, col := range regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|rgba?\([^)]*\)|\b(?:gray|grey|silver|red|blue|green|yellow)\b`).FindAllString(m[2], -1) {
				switch strings.ToLower(col) {
				case "#000", "#000000", "#fff", "#ffffff":
				default:
					t.Errorf("%s: %s dùng màu %s (chỉ được đen, trắng)", p, strings.TrimSpace(m[1]), col)
				}
			}
		}
	}
}

// Phiếu đổi trả (tiêu chí 6.16): theo số liên, câu xác nhận theo trường hợp, ô ký. Bắt: dùng câu của hóa
// đơn bán; thiếu phần hàng mới hoặc tiền hoàn; câu nợ khi không còn nợ.
func TestUS6_AC16_PhieuDoiTraKyNhan(t *testing.T) {
	s, _, staff, pid := draftWithPrice(t)
	ctx := context.Background()
	owner := chuUser(t, s)
	order10Clock(s)
	// 10 cây × 100.000, trả đủ; có khách để phiếu đổi được để nợ (đặc tả 003 câu chuyện 10; anh Dũng đồng ý
	// sửa test 24/12/2026).
	o := order10For(t, s, 1000000, newCustomer(t, s, customers.Input{Name: "Khách đổi hàng", Phone: "0915 000 036"}).ID)
	// Chỉ trả 2 cây, hoàn tiền mặt.
	r1, err := sales.CreateReturn(ctx, s.DB, owner, s.Now(), o.ID, sales.ReturnInput{
		Lines: []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("2")}}, RefundCash: 200000})
	if err != nil {
		t.Fatal(err)
	}
	_, body := get(staff, fmt.Sprintf("/returns/%d/print", r1.ID), nil)
	if got := copyLabels(body); len(got) != 2 {
		t.Errorf("phiếu đổi trả: %d liên, muốn 2 (mặc định)", len(got))
	}
	want1 := "Khách hàng xác nhận đã trả lại hàng như trên, đã nhận lại 200.000 đ."
	if n := strings.Count(body, want1); n != 2 {
		t.Errorf("chỉ trả, hoàn tiền: %q có %d lần, muốn 2", want1, n)
	}
	if strings.Contains(body, confirmSale) || strings.Count(body, signBuyer) != 2 || !strings.Contains(body, "data-seller>chu<") {
		t.Error("phiếu trả: không dùng câu hóa đơn bán; cần ô ký mỗi liên và tên người lập dưới ô người bán")
	}
	// Đổi 1 cây lấy 5 cây hàng mới, khách trả thêm chưa trả: nợ đơn gốc.
	price := int64(100000)
	r2, err := sales.CreateReturn(ctx, s.DB, owner, s.Now(), o.ID, sales.ReturnInput{
		Lines:    []sales.ReturnLineInput{{SaleLineID: o.Lines[0].ID, Qty: units.MustDecimal("1")}},
		NewLines: []sales.LineInput{{ProductID: pid, Qty: units.MustDecimal("5"), Price: &price}}})
	if err != nil {
		t.Fatal(err)
	}
	setSetting(t, s, settings.KeyPrintCopies, "1")
	_, body = get(staff, fmt.Sprintf("/returns/%d/print", r2.ID), nil)
	want2 := "Khách hàng xác nhận đã trả lại hàng như trên, đã nhận đủ hàng mới, đúng số lượng, quy cách và chất lượng; xác nhận còn nợ 400.000 đ."
	if !strings.Contains(body, want2) {
		t.Errorf("đổi hàng còn nợ: thiếu %q", want2)
	}
	if strings.Contains(body, "đã nhận lại") {
		t.Error("đổi hàng không hoàn tiền: không được có \"đã nhận lại\"")
	}
}

// Số liên ngoài khoảng (dữ liệu hỏng, đổi tay trong cơ sở dữ liệu) kẹp về 1–3, không vỡ trang in.
func TestPrintCopies_KepKhoang(t *testing.T) {
	for n, want := range map[int]int{-1: 1, 0: 1, 1: 1, 2: 2, 3: 3, 4: 3, 99: 3} {
		if got := len(printCopies(n)); got != want {
			t.Errorf("printCopies(%d) = %d liên, muốn %d", n, got, want)
		}
	}
}

// Câu xác nhận ở biên nợ 0 / 1 đồng và các trường hợp phiếu đổi trả. Bắt: so sánh nợ ">= 0" thay vì "> 0";
// bỏ sót phần hoàn tiền khi chỉ hoàn 1 đồng.
func TestCauXacNhan_Bien(t *testing.T) {
	base := "Khách hàng xác nhận đã nhận đủ hàng, đúng số lượng, quy cách và chất lượng như trên"
	for debt, want := range map[int64]string{0: base + ".", 1: base + "; xác nhận còn nợ 1 đ.", 1284567: base + "; xác nhận còn nợ 1.284.567 đ."} {
		if got := saleConfirm(debt); got != want {
			t.Errorf("saleConfirm(%d) = %q, muốn %q", debt, got, want)
		}
	}
	r := "Khách hàng xác nhận đã trả lại hàng như trên"
	for _, c := range []struct {
		refund int64
		fresh  bool
		debt   int64
		want   string
	}{
		{0, false, 0, r + "."},
		{1, false, 0, r + ", đã nhận lại 1 đ."},
		{200000, false, 0, r + ", đã nhận lại 200.000 đ."},
		{0, true, 0, r + ", đã nhận đủ hàng mới, đúng số lượng, quy cách và chất lượng."},
		{0, true, 1, r + ", đã nhận đủ hàng mới, đúng số lượng, quy cách và chất lượng; xác nhận còn nợ 1 đ."},
		{50000, true, 0, r + ", đã nhận lại 50.000 đ, đã nhận đủ hàng mới, đúng số lượng, quy cách và chất lượng."},
		{0, false, 300000, r + "; xác nhận còn nợ 300.000 đ."},
	} {
		if got := returnConfirm(c.refund, c.fresh, c.debt); got != c.want {
			t.Errorf("returnConfirm(%d, %v, %d) = %q, muốn %q", c.refund, c.fresh, c.debt, got, c.want)
		}
	}
}

// Hóa đơn đã hủy in lại (tiêu chí 5.6, chốt 21/12/2026): đủ số liên, "ĐÃ HỦY" và lý do mỗi liên, không câu
// xác nhận, không ô ký. Bắt: in câu "đã nhận đủ hàng" cho đơn đã hủy.
func TestUS5_DonHuyKhongKyNhan(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	o := debtOrder(t, s, time.Date(2026, 12, 18, 9, 0, 0, 0, vnZone), 300000, 0)
	if _, err := sales.Cancel(context.Background(), s.DB, chuUser(t, s), time.Now(), o.ID, sales.CancelInput{Reason: "khách đổi ý"}); err != nil {
		t.Fatal(err)
	}
	_, body := get(staff, fmt.Sprintf("/sales/%d/print?reprint=1", o.ID), nil)
	if got := copyLabels(body); len(got) != 2 {
		t.Errorf("đơn hủy: %d liên, muốn 2", len(got))
	}
	if strings.Count(body, "ĐÃ HỦY") != 2 || strings.Count(body, "khách đổi ý") != 2 {
		t.Error("đơn hủy: mỗi liên phải có \"ĐÃ HỦY\" và lý do")
	}
	for _, bad := range []string{"xác nhận", signBuyer, signSeller, signHint} {
		if strings.Contains(body, bad) {
			t.Errorf("đơn hủy không được có %q", bad)
		}
	}
}
