package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"thuantien/internal/catalog"
	"thuantien/internal/sales"
	"thuantien/internal/units"
)

// 11.23, 11.24: hàng nút giá trị thuộc tính của cả họ; bấm giá trị khác thì đổi sang mẫu có giá trị đó, giống
// nhiều thuộc tính còn lại nhất (bằng nhau: mã đứng trước); không mẫu nào khớp đủ thì nút viền đứt (Near).
// Mẫu ngừng bán không là đích, giá trị chỉ có ở mẫu ngừng bán không hiện.
func TestUS11_ChiTiet_MauGanNhat(t *testing.T) {
	const A, B = 10, 20
	mem := func(id int64, code string, st catalog.Status, a, b string) catalog.FamilyMember {
		m := catalog.FamilyMember{ID: id, Code: code, Status: st}
		if a != "" {
			m.Attributes = append(m.Attributes, catalog.Attr{AttributeID: A, Name: "MÔ ĐUN", Value: a})
		}
		if b != "" {
			m.Attributes = append(m.Attributes, catalog.Attr{AttributeID: B, Name: "LOẠI", Value: b})
		}
		return m
	}
	on, off := catalog.StatusActive, catalog.StatusDiscontinued
	fam := []catalog.FamilyMember{
		mem(1, "C14L1", on, "1.4", "L1"), mem(2, "C14L2", on, "1.4", "L2"), mem(3, "C16L1", on, "1.6", "L1"),
		mem(4, "C16L2", off, "1.6", "L2"), mem(5, "C18L2", on, "1.8", "L2"), mem(6, "C20L1", off, "2.0", "L1"),
	}
	cur := func(i int) *catalog.Product {
		m := fam[i]
		return &catalog.Product{ID: m.ID, Code: m.Code, Status: m.Status, Attributes: m.Attributes}
	}
	// show viết các hàng: "TÊN: giá trị>đích[*=đang dùng][~=viền đứt] …".
	show := func(rows []sellAttrRow) string {
		var out []string
		for _, r := range rows {
			var opts []string
			for _, o := range r.Opts {
				s := fmt.Sprintf("%s>%d", o.Value, o.Target)
				if o.On {
					s += "*"
				}
				if o.Near {
					s += "~"
				}
				opts = append(opts, s)
			}
			out = append(out, r.Name+": "+strings.Join(opts, " "))
		}
		return strings.Join(out, " | ")
	}
	for _, c := range []struct {
		name string
		cur  int
		want string
	}{
		// 1.6 có C16L1 khớp đủ; 1.8 chỉ có C18L2 (khác loại) nên viền đứt; 2.0 chỉ ở mẫu ngừng bán: không hiện.
		// L2: C14L2 khớp đủ (C16L2 ngừng bán, C18L2 khác mô đun).
		{"đang C14L1", 0, "MÔ ĐUN: 1.4>1* 1.6>3 1.8>5~ | LOẠI: L1>1* L2>2"},
		// L2 với mô đun 1.6: C16L2 ngừng bán; C14L2 và C18L2 cùng khớp 0: lấy mã đứng trước (C14L2), viền đứt.
		{"đang C16L1", 2, "MÔ ĐUN: 1.4>1 1.6>3* 1.8>5~ | LOẠI: L1>3* L2>2~"},
		// Mẫu đang bán đã ngừng bán: giá trị của nó vẫn hiện, tô đậm.
		{"đang mẫu ngừng bán C16L2", 3, "MÔ ĐUN: 1.4>2 1.6>4* 1.8>5 | LOẠI: L1>3 L2>4*"},
	} {
		if got := show(variantRows(cur(c.cur), fam)); got != c.want {
			t.Errorf("%s:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
	// Không cùng họ: không có hàng nút.
	if rows := variantRows(cur(0), nil); len(rows) != 0 {
		t.Errorf("không có họ mà có %d hàng nút", len(rows))
	}
}

// GET /sell/product/{id}?draft=&line=: dòng phải thuộc nháp và đang là hàng id (không thì 404); tham số sai
// 422; người không sửa được nháp thấy chỉ xem (không −/+, nút mẫu khóa); không có nháp: không có giá, số lượng.
func TestUS11_Sell_ChiTietThamSo(t *testing.T) {
	s, owner, staff := sellServer(t)
	ctx := context.Background()
	chu := chuUser(t, s)
	mk := func() (int64, int64) {
		d, err := sales.NewDraft(ctx, s.DB, chu, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		l, err := sales.AddDraftLine(ctx, s.DB, chu, time.Now(), d.ID, sales.DraftLineAdd{ProductID: productID(t, s, "NANO9-394"), Qty: units.MustDecimal("2")})
		if err != nil {
			t.Fatal(err)
		}
		return d.ID, l
	}
	d1, l1 := mk()
	d2, l2 := mk()
	nano, other := productID(t, s, "NANO9-394"), productID(t, s, "NANO9-A803")
	at := func(pid, d, l any) string { return fmt.Sprintf("/sell/product/%v?draft=%v&line=%v", pid, d, l) }

	code, body := get(owner, at(nano, d1, l1), nil, hxSell...)
	if code != http.StatusOK || !strings.Contains(body, "37.000 / mét") || !strings.Contains(body, "data-dt-plus") || !strings.Contains(body, `data-variant="`+fmt.Sprint(other)+`"`) {
		t.Errorf("người lập nháp: %d, phải có giá bán, −/+, nút mẫu A803", code)
	}
	if strings.Contains(body, `data-variant="`+fmt.Sprint(other)+`" disabled`) {
		t.Error("người lập nháp mà nút mẫu bị khóa")
	}
	for _, c := range []struct {
		name string
		path string
		want int
	}{
		{"dòng không phải hàng này", at(other, d1, l1), http.StatusNotFound},
		{"dòng của nháp khác", at(nano, d1, l2), http.StatusNotFound},
		{"nháp không có", at(nano, d2+1000, l2), http.StatusNotFound},
		{"nháp sai", at(nano, "abc", l1), http.StatusUnprocessableEntity},
		{"dòng sai", at(nano, d1, ""), http.StatusUnprocessableEntity},
	} {
		if code, _ := get(owner, c.path, nil, hxSell...); code != c.want {
			t.Errorf("%s: %d, muốn %d", c.name, code, c.want)
		}
	}
	code, body = get(staff, at(nano, d1, l1), nil, hxSell...)
	if code != http.StatusOK || strings.Contains(body, "data-dt-plus") || !strings.Contains(body, `data-variant="`+fmt.Sprint(other)+`" disabled`) {
		t.Errorf("người khác xem nháp: %d, phải chỉ xem (không −/+, nút mẫu khóa)", code)
	}
	_, body = get(owner, fmt.Sprintf("/sell/product/%d", nano), nil, hxSell...)
	if strings.Contains(body, "Giá bán") || strings.Contains(body, "Số lượng") {
		t.Error("không có nháp mà khung có giá bán, số lượng")
	}
}
