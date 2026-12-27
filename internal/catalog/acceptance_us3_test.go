package catalog_test

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
)

// Câu chuyện 3 trên danh mục mẫu thật (2.356 hàng). Nạp mẫu mất khoảng 12 giây nên nạp một lần,
// mỗi tiêu chí là một test con.
func TestUS3(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_us3", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	testkit.LoadSample(t, tx, catalog.Op{ActorID: u.ID})

	search := func(t *testing.T, q catalog.SearchQuery) []catalog.Hit {
		t.Helper()
		hits, err := catalog.Search(ctx, tx, q)
		if err != nil {
			t.Fatal(err)
		}
		return hits
	}
	codes := func(hits []catalog.Hit) []string {
		var out []string
		for _, h := range hits {
			out = append(out, h.Code)
		}
		sort.Strings(out)
		return out
	}
	byCode := func(t *testing.T, code string) *catalog.Product {
		t.Helper()
		p, err := catalog.GetProductByCode(ctx, tx, code)
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		return p
	}

	// Tiêu chí 3.1: mỗi từ gõ vào phải có trong tên hoặc thuộc tính, gõ không dấu.
	t.Run("TestUS3_AC1_TimSatHop20x40", func(t *testing.T) {
		got := codes(search(t, catalog.SearchQuery{Text: "sat hop 20x40"}))
		want := []string{"BIT-20X40", "SH-2X4-12", "SH-2X4-14", "SH-DA-2X4-12", "SH-DA-2X4-14", "SH-HP-2X4-12", "SH-HP-2X4-14"}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("got %v, muốn %v", got, want)
		}
		// Gõ có dấu, hoa thường lẫn lộn cũng như nhau.
		if got2 := codes(search(t, catalog.SearchQuery{Text: "  SẮT   Hộp 20X40 "})); strings.Join(got2, " ") != strings.Join(want, " ") {
			t.Fatalf("gõ có dấu: %v", got2)
		}
	})

	// Tiêu chí 3.2.
	t.Run("TestUS3_AC2_TimMaCuDonVi", func(t *testing.T) {
		hits := search(t, catalog.SearchQuery{Text: "SH-2X4-12-MET"})
		if len(hits) == 0 || hits[0].Code != "SH-2X4-12" || hits[0].Note != "mã cũ của đơn vị mét" {
			t.Fatalf("%+v", hits)
		}
	})

	// Gõ mã chữ thường vẫn ra; khớp mã xếp trước khớp chữ.
	t.Run("MaChuThuong", func(t *testing.T) {
		hits := search(t, catalog.SearchQuery{Text: "sh-2x4-12"})
		if len(hits) == 0 || hits[0].Code != "SH-2X4-12" {
			t.Fatalf("%+v", hits)
		}
		if hits := search(t, catalog.SearchQuery{Text: "ton-hs-phang-4d"}); len(hits) == 0 || hits[0].Code != "TON-HS-PHANG-4D" {
			t.Fatalf("%+v", hits)
		}
	})

	// Tìm theo mã vạch.
	t.Run("MaVach", func(t *testing.T) {
		var code, barcode string
		if err := tx.QueryRow(ctx, `SELECT p.code, b.barcode FROM barcodes b JOIN products p ON p.id = b.product_id
			WHERE b.product_unit_id IS NULL ORDER BY b.id LIMIT 1`).Scan(&code, &barcode); err != nil {
			t.Fatal(err)
		}
		hits := search(t, catalog.SearchQuery{Text: barcode})
		if len(hits) == 0 || hits[0].Code != code || hits[0].Note != "mã vạch" {
			t.Fatalf("mã vạch %s của %s: %+v", barcode, code, hits)
		}
	})

	// Tiêu chí 3.3: lọc nhóm gồm mọi nhóm con.
	t.Run("TestUS3_AC3_LocNhomGomNhomCon", func(t *testing.T) {
		var cat int64
		if err := tx.QueryRow(ctx, `SELECT id FROM categories WHERE name = 'SẮT THÉP' AND parent_id IS NULL`).Scan(&cat); err != nil {
			t.Fatal(err)
		}
		hits := search(t, catalog.SearchQuery{CategoryIDs: []int64{cat}})
		paths := map[string]int{}
		for _, h := range hits {
			if !strings.HasPrefix(h.CategoryPath, "SẮT THÉP>>") {
				t.Fatalf("hàng ngoài nhóm: %+v", h)
			}
			paths[h.CategoryPath]++
		}
		if len(hits) != 275 || paths["SẮT THÉP>>SẮT HỘP"] != 135 || paths["SẮT THÉP>>SẮT ỐNG"] != 66 || paths["SẮT THÉP>>SẮT VẰN"] != 35 {
			t.Fatalf("%d hàng: %v", len(hits), paths)
		}
		// Lọc nhóm hợp với chữ gõ.
		for _, h := range search(t, catalog.SearchQuery{Text: "20x40", CategoryIDs: []int64{cat}}) {
			if !strings.HasPrefix(h.CategoryPath, "SẮT THÉP>>") {
				t.Fatalf("lọc nhóm + chữ: %+v", h)
			}
		}
		if got := codes(search(t, catalog.SearchQuery{Text: "20x40", CategoryIDs: []int64{cat}})); !contains(got, "SH-2X4-12") {
			t.Fatalf("lọc nhóm + chữ: %v", got)
		}
	})

	// Thanh lọc tiêu chí 2, 3 (17/12/2026): chọn nhiều nhóm là "hoặc", mỗi nhóm gồm nhóm con.
	t.Run("TestThanhLoc_NhieuNhom", func(t *testing.T) {
		id := func(path string) int64 {
			var parent, child string
			parent, child, _ = strings.Cut(path, ">>")
			var v int64
			if err := tx.QueryRow(ctx, `SELECT c.id FROM categories c JOIN categories p ON p.id = c.parent_id
				WHERE p.name = $1 AND c.name = $2 AND p.parent_id IS NULL`, parent, child).Scan(&v); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			return v
		}
		var sat int64
		if err := tx.QueryRow(ctx, `SELECT id FROM categories WHERE name = 'SẮT THÉP' AND parent_id IS NULL`).Scan(&sat); err != nil {
			t.Fatal(err)
		}
		hop, ong := id("SẮT THÉP>>SẮT HỘP"), id("SẮT THÉP>>SẮT ỐNG")

		paths := map[string]int{}
		hits := search(t, catalog.SearchQuery{CategoryIDs: []int64{hop, ong}})
		for _, h := range hits {
			paths[h.CategoryPath]++
		}
		if len(hits) != 135+66 || len(paths) != 2 || paths["SẮT THÉP>>SẮT HỘP"] != 135 || paths["SẮT THÉP>>SẮT ỐNG"] != 66 {
			t.Fatalf("SẮT HỘP + SẮT ỐNG: %d hàng: %v", len(hits), paths)
		}
		// Nhóm lớn + nhóm con của nó = nhóm lớn (không lặp hàng).
		if got := len(search(t, catalog.SearchQuery{CategoryIDs: []int64{sat, hop}})); got != 275 {
			t.Fatalf("SẮT THÉP + SẮT HỘP: %d hàng, muốn 275", got)
		}
	})

	// Hàng đã ngừng không có trong tìm mặc định, có khi lọc "đã ngừng" hoặc "tất cả" (FR-015).
	t.Run("HangNgungAnMacDinh", func(t *testing.T) {
		if _, err := tx.Exec(ctx, `UPDATE products SET status = 'discontinued' WHERE code = 'SH-2X4-14'`); err != nil {
			t.Fatal(err)
		}
		defer tx.Exec(ctx, `UPDATE products SET status = 'active' WHERE code = 'SH-2X4-14'`)
		if got := codes(search(t, catalog.SearchQuery{Text: "sat hop 20x40"})); len(got) != 6 {
			t.Fatalf("mặc định: %v", got)
		}
		if got := codes(search(t, catalog.SearchQuery{Text: "sat hop 20x40", Status: catalog.FilterDiscontinued})); strings.Join(got, " ") != "SH-2X4-14" {
			t.Fatalf("đã ngừng: %v", got)
		}
		if got := codes(search(t, catalog.SearchQuery{Text: "sat hop 20x40", Status: catalog.FilterAll})); len(got) != 7 {
			t.Fatalf("tất cả: %v", got)
		}
	})

	// Lọc hàng chế biến; hàng đã xóa không bao giờ ra.
	t.Run("LocCheBienVaDaXoa", func(t *testing.T) {
		got := codes(search(t, catalog.SearchQuery{Text: "ton lanh hoa sen", Status: catalog.FilterProcessed}))
		for _, c := range []string{"TON-HS-SLP-4D", "TON-HS-SN-4D", "TON-HS-SV-4D"} {
			if !contains(got, c) {
				t.Fatalf("thiếu hàng chế biến %s: %v", c, got)
			}
		}
		if contains(got, "TON-HS-PHANG-4D") {
			t.Fatalf("nguyên liệu không phải hàng chế biến: %v", got)
		}
		if _, err := tx.Exec(ctx, `UPDATE products SET deleted_at = now(), deleted_by = $1 WHERE code = 'BIT-20X40'`, u.ID); err != nil {
			t.Fatal(err)
		}
		for _, f := range []catalog.StatusFilter{catalog.FilterActive, catalog.FilterAll} {
			if got := codes(search(t, catalog.SearchQuery{Text: "bit-20x40", Status: f})); contains(got, "BIT-20X40") {
				t.Fatalf("hàng đã xóa vẫn ra (%s): %v", f, got)
			}
		}
	})

	// Review phase 5: ký tự % _ gõ vào là chữ thường, không phải ký tự đại diện.
	t.Run("KyTuDaiDien", func(t *testing.T) {
		for _, q := range []string{"%", "_", "sh-2x4-1_"} {
			if hits := search(t, catalog.SearchQuery{Text: q}); len(hits) != 0 {
				t.Fatalf("%q ra %d hàng", q, len(hits))
			}
		}
	})

	// Lọc thương hiệu, hàng đặt; giới hạn số hàng; mã cũ không gắn đơn vị; khớp mã xếp trước khớp chữ.
	t.Run("LocThuongHieuHangDatGioiHan", func(t *testing.T) {
		var brand int64
		if err := tx.QueryRow(ctx, `SELECT brand_id FROM products WHERE code = 'SH-2X4-12'`).Scan(&brand); err != nil {
			t.Fatal(err)
		}
		for _, h := range search(t, catalog.SearchQuery{Text: "sat hop 20x40", BrandID: brand}) {
			if h.Brand != "DST Cường Phát Sài Gòn" {
				t.Fatalf("lọc thương hiệu: %+v", h)
			}
		}
		if got := codes(search(t, catalog.SearchQuery{Text: "sat hop 20x40", BrandID: brand})); !contains(got, "SH-2X4-12") || contains(got, "BIT-20X40") && len(got) == 7 {
			t.Fatalf("lọc thương hiệu: %v", got)
		}
		if _, err := tx.Exec(ctx, `UPDATE products SET is_made_to_order = true WHERE code = 'SH-2X4-14'`); err != nil {
			t.Fatal(err)
		}
		if got := codes(search(t, catalog.SearchQuery{Text: "sat hop 20x40", Status: catalog.FilterMadeToOrder})); strings.Join(got, " ") != "SH-2X4-14" {
			t.Fatalf("hàng đặt: %v", got)
		}
		if hits := search(t, catalog.SearchQuery{Limit: 25}); len(hits) != 25 {
			t.Fatalf("giới hạn: %d", len(hits))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO product_codes (product_id, code, kind)
			SELECT id, 'SATD10-VAS-CU', 'former' FROM products WHERE code = 'SH-2X4-12'`); err != nil {
			t.Fatal(err)
		}
		if hits := search(t, catalog.SearchQuery{Text: "satd10-vas-cu"}); len(hits) != 1 || hits[0].Code != "SH-2X4-12" || hits[0].Note != "mã cũ" {
			t.Fatalf("mã cũ: %+v", hits)
		}
		// Khớp đầu mã: "sh-2x4-1" ra đúng hai mã bắt đầu bằng nó, theo thứ tự mã.
		if hits := search(t, catalog.SearchQuery{Text: "sh-2x4-1"}); len(hits) != 2 || hits[0].Code != "SH-2X4-12" || hits[1].Code != "SH-2X4-14" {
			t.Fatalf("đầu mã: %+v", hits)
		}
	})

	// SC-003: tìm trên 2.356 hàng dưới 1 giây (T052; nằm đây để khỏi nạp mẫu lần nữa).
	t.Run("TestSC003_TimDuoi1Giay", func(t *testing.T) {
		start := time.Now()
		search(t, catalog.SearchQuery{Text: "sat hop 20x40"})
		if d := time.Since(start); d > time.Second {
			t.Fatalf("tìm mất %v", d)
		}
	})

	// Tiêu chí 3.4.
	t.Run("TestUS3_AC4_ChiTietVaHangCungLoai", func(t *testing.T) {
		d, err := catalog.GetDetail(ctx, tx, byCode(t, "SH-2X4-12").ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(d.Units) != 1 || d.Units[0].Unit != "mét" || d.Units[0].Sentence != "1 cây = 6 mét" {
			t.Fatalf("đơn vị: %+v", d.Units)
		}
		if !contains(d.Units[0].OldCodes, "SH-2X4-12-MET") {
			t.Fatalf("mã cũ của đơn vị: %+v", d.Units[0])
		}
		attrs := map[string]string{}
		for _, a := range d.Product.Attributes {
			attrs[a.Name] = a.Value
		}
		if attrs["KÍCH THƯỚC"] != "20x40mm" || attrs["ĐỘ DÀY"] != "1.2mm" {
			t.Fatalf("thuộc tính: %v", attrs)
		}
		if len(d.Family) != 18 {
			t.Fatalf("hàng cùng loại: %d", len(d.Family))
		}
		self, seen := false, map[string]bool{}
		for _, m := range d.Family {
			if m.Name != "Sắt hộp chữ nhật mạ kẽm Cường Phát" {
				t.Fatalf("hàng cùng loại khác tên: %+v", m)
			}
			self = self || m.Code == "SH-2X4-12"
			if seen[m.Attrs] || m.Attrs == "" {
				t.Fatalf("hàng cùng loại phải phân biệt được bằng thuộc tính: %+v", m)
			}
			seen[m.Attrs] = true
		}
		if !self {
			t.Fatal("hàng cùng loại phải gồm chính nó")
		}
	})

	// Tiêu chí 3.5.
	t.Run("TestUS3_AC5_NguyenLieuCo3HangCheBien", func(t *testing.T) {
		d, err := catalog.GetDetail(ctx, tx, byCode(t, "TON-HS-PHANG-4D").ID)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range d.UsedBy {
			got = append(got, r.Code)
		}
		sort.Strings(got)
		if strings.Join(got, " ") != "TON-HS-SLP-4D TON-HS-SN-4D TON-HS-SV-4D" {
			t.Fatalf("hàng chế biến dùng nó: %v", got)
		}
		// Chiều ngược lại: hàng chế biến thấy nguyên liệu của nó.
		d2, err := catalog.GetDetail(ctx, tx, byCode(t, "TON-HS-SV-4D").ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(d2.Product.Recipes) == 0 || d2.Product.Recipes[0].MaterialCode != "TON-HS-PHANG-4D" || len(d2.UsedBy) != 0 {
			t.Fatalf("nguyên liệu: %+v", d2.Product.Recipes)
		}
	})

	// Tiêu chí 3.6 (sửa 14/12/2026): gõ "tôn" hay "ton" cùng ra một số hàng như trước (446 hàng đang
	// kinh doanh có chữ chứa "ton"), xếp: mã đầu TON, tên đầu "tôn", có chữ "tôn" trong tên, còn lại.
	t.Run("TestUS3_AC6_TonXepTruocTong", func(t *testing.T) {
		group := func(h catalog.Hit) int {
			words := strings.FieldsFunc(strings.ToLower(h.Name), func(r rune) bool {
				return r == ' ' || r == '(' || r == ')'
			})
			switch {
			case strings.HasPrefix(h.Code, "TON"):
				return 1
			case len(words) > 0 && words[0] == "tôn":
				return 2
			case contains(words, "tôn"):
				return 3
			}
			return 4
		}
		for _, q := range []string{"tôn", "ton", "TÔN"} {
			hits := search(t, catalog.SearchQuery{Text: q})
			if len(hits) != 446 {
				t.Fatalf("%q: %d hàng, muốn 446", q, len(hits))
			}
			pos := map[string]int{}
			last := 0
			for i, h := range hits {
				pos[h.Code] = i
				g := group(h)
				if g < last {
					t.Fatalf("%q: hàng %d %s %q (nhóm %d) đứng sau nhóm %d", q, i, h.Code, h.Name, g, last)
				}
				last = g
			}
			if group(hits[0]) != 1 || pos["DINH-MU-5P"] >= pos["CHEN-MAI-BT-1T"] {
				t.Fatalf("%q: đầu %s, DINH-MU-5P ở %d, CHEN-MAI-BT-1T ở %d", q, hits[0].Code, pos["DINH-MU-5P"], pos["CHEN-MAI-BT-1T"])
			}
		}
		// Có giới hạn số dòng thì cắt sau khi xếp: 25 dòng đầu không có đá mài bê tông.
		for _, h := range search(t, catalog.SearchQuery{Text: "tôn", Limit: 25}) {
			if group(h) > 2 {
				t.Fatalf("25 dòng đầu có %s %q", h.Code, h.Name)
			}
		}
	})

	// Tiêu chí 3.7: gõ có dấu thì chữ đúng dấu xếp trước chữ chỉ khớp khi bỏ dấu.
	t.Run("TestUS3_AC7_GoCoDauDungDauXepTruoc", func(t *testing.T) {
		at := func(q string) map[string]int {
			pos := map[string]int{}
			for i, h := range search(t, catalog.SearchQuery{Text: q}) {
				pos[h.Code] = i
			}
			return pos
		}
		p := at("đá")
		da, gach := p["CHEN-MAI-BT-1T"], p["GACHONG-DALU"]
		if _, ok := p["GACHONG-DALU"]; !ok || da >= gach {
			t.Fatalf("gõ đá: CHEN-MAI-BT-1T ở %d, GACHONG-DALU ở %d", da, gach)
		}
		p = at("da")
		if _, ok := p["GACHONG-DALU"]; !ok {
			t.Fatal("gõ da phải ra gạch ống da lu")
		}
		if _, ok := p["CHEN-MAI-BT-1T"]; !ok {
			t.Fatal("gõ da phải ra đá mài")
		}
	})

	list := func(t *testing.T, text string) *catalog.ListResult {
		t.Helper()
		res, err := catalog.List(ctx, tx, catalog.SearchQuery{Text: text}, catalog.Page{})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	// Tiêu chí 3.8: không tìm thì mỗi nhóm cùng loại là một dòng nhóm gập.
	t.Run("TestUS3_AC8_NhomCungLoaiGap", func(t *testing.T) {
		res := list(t, "")
		var g *catalog.FamilyGroup
		for _, r := range res.Rows {
			if r.Group != nil && r.Group.Code == "SH-13X26-9" {
				g = r.Group
			}
			if r.Hit != nil && r.Hit.FamilyCode == "SH-13X26-9" {
				t.Fatalf("nhóm gập mà vẫn có dòng hàng %s", r.Hit.Code)
			}
		}
		if g == nil || g.Size != 18 || g.Open || g.Name != "Sắt hộp chữ nhật mạ kẽm Cường Phát" {
			t.Fatalf("dòng nhóm: %+v", g)
		}
		// Xổ nhóm: đủ 18 hàng.
		members, err := catalog.Search(ctx, tx, catalog.SearchQuery{FamilyID: g.ID})
		if err != nil || len(members) != 18 {
			t.Fatalf("xổ nhóm: %d hàng, %v", len(members), err)
		}
	})

	// Tiêu chí 3.9: có tìm thì hàng khớp nằm dưới dòng nhóm đang mở, ghi khớp k/n.
	t.Run("TestUS3_AC9_TimGomTheoNhom", func(t *testing.T) {
		// Test con phía trên xóa thử BIT-20X40; trả lại để có đủ 7 hàng như tiêu chí 3.1.
		if _, err := tx.Exec(ctx, `UPDATE products SET deleted_at = NULL, deleted_by = NULL WHERE code = 'BIT-20X40'`); err != nil {
			t.Fatal(err)
		}
		res := list(t, "sat hop 20x40")
		if res.Hits != 7 {
			t.Fatalf("số hàng %d, muốn 7", res.Hits)
		}
		got := map[string]string{}
		var cur *catalog.FamilyGroup
		bestPos := map[string]int{} // vị trí hàng khớp tốt nhất của nhóm trong kết quả tìm
		hits := search(t, catalog.SearchQuery{Text: "sat hop 20x40"})
		for i, h := range hits {
			if _, ok := bestPos[h.FamilyCode]; !ok {
				bestPos[h.FamilyCode] = i
			}
		}
		var order []string
		for _, r := range res.Rows {
			if r.Group != nil {
				cur = r.Group
				if !cur.Open {
					t.Fatalf("nhóm %s đang gập", cur.Code)
				}
				got[cur.Code] = fmt.Sprintf("%d/%d", cur.Matched, cur.Size)
				order = append(order, cur.Code)
				continue
			}
			if cur == nil || r.MemberOf != cur.ID || r.Hit.FamilyCode != cur.Code {
				t.Fatalf("hàng %s không nằm dưới dòng nhóm của nó", r.Hit.Code)
			}
		}
		want := map[string]string{"SH-13X26-9": "2/18", "SH-DA-13X26-9": "2/18", "SH-HP-13X26-9": "2/18", "BIT-14X14": "1/17"}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("got %v, muốn %v", got, want)
		}
		for i := 1; i < len(order); i++ {
			if bestPos[order[i-1]] > bestPos[order[i]] {
				t.Fatalf("thứ tự nhóm %v không theo hàng khớp tốt nhất %v", order, bestPos)
			}
		}
	})

	// Bảng danh sách hàng, tiêu chí 3 (17/12/2026): SẮT THÉP 275 hàng là 26 dòng (dòng nhóm tính 1),
	// trang 20 dòng: trang 1 có 20 dòng, trang 2 có 6; nhóm 18 cây sắt hộp là 1 dòng.
	t.Run("BangDanhSach_AC3_ChiaTrangSatThep", func(t *testing.T) {
		var sat int64
		if err := tx.QueryRow(ctx, `SELECT id FROM categories WHERE name = 'SẮT THÉP' AND parent_id IS NULL`).Scan(&sat); err != nil {
			t.Fatal(err)
		}
		q := catalog.SearchQuery{CategoryIDs: []int64{sat}}
		groups := 0
		for page, want := range map[int]int{1: 20, 2: 6} {
			res, err := catalog.List(ctx, tx, q, catalog.Page{Num: page, Size: 20})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Rows) != want || res.Lines != 26 || res.Hits != 275 || res.Page != page || res.Pages != 2 {
				t.Fatalf("trang %d: %d dòng, cả %d dòng, %d hàng, trang %d/%d", page, len(res.Rows), res.Lines, res.Hits, res.Page, res.Pages)
			}
			for _, r := range res.Rows {
				if r.Group != nil && r.Group.Code == "SH-13X26-9" {
					groups++
					if r.Group.Size != 18 {
						t.Fatalf("nhóm sắt hộp %d hàng", r.Group.Size)
					}
				}
			}
		}
		if groups != 1 {
			t.Fatalf("nhóm 18 cây sắt hộp hiện %d lần, muốn 1", groups)
		}
	})

	// Tiêu chí 3.10: gõ mã nhóm cùng loại thì ra cả nhóm, mở sẵn.
	t.Run("TestUS3_AC10_GoMaNhom", func(t *testing.T) {
		for _, q := range []string{"SH-13X26-9", "sh-13x26-9"} {
			res := list(t, q)
			if res.Hits != 18 || len(res.Rows) != 19 || res.Rows[0].Group == nil || !res.Rows[0].Group.Open ||
				res.Rows[0].Group.Matched != 18 {
				t.Fatalf("%q: %d hàng, %d dòng, %+v", q, res.Hits, len(res.Rows), res.Rows[0].Group)
			}
		}
	})

	op := catalog.Op{ActorID: u.ID}
	dst, err := catalog.EnsureBrand(ctx, tx, op, "DST Cường Phát Sài Gòn")
	if err != nil {
		t.Fatal(err)
	}
	dongA, _ := catalog.EnsureBrand(ctx, tx, op, "Đông Á")
	doDay, _ := catalog.EnsureAttribute(ctx, tx, op, "ĐỘ DÀY")

	// Tiêu chí 3.13: tick nhiều trong một mục là "hoặc", giữa các mục là "và".
	t.Run("TestUS3_AC13_LocThuongHieuVaThuocTinh", func(t *testing.T) {
		got := search(t, catalog.SearchQuery{BrandIDs: []int64{dst}, Attrs: map[int64][]string{doDay: {"1.2mm"}}})
		if len(got) != 17 || !contains(codes(got), "SH-2X4-12") {
			t.Fatalf("DST + 1.2mm: %d hàng %v", len(got), codes(got))
		}
		for _, h := range got {
			if h.Brand != "DST Cường Phát Sài Gòn" || !strings.Contains(h.Attrs, "1.2mm") {
				t.Fatalf("%s: %s %s", h.Code, h.Brand, h.Attrs)
			}
		}
		if n := len(search(t, catalog.SearchQuery{BrandIDs: []int64{dst}, Attrs: map[int64][]string{doDay: {"1.2mm", "1.4mm"}}})); n != 17+24 {
			t.Fatalf("1.2mm hoặc 1.4mm: %d", n)
		}
		if n := len(search(t, catalog.SearchQuery{BrandIDs: []int64{dst, dongA}})); n != 67+308 {
			t.Fatalf("DST hoặc Đông Á: %d", n)
		}
		// Dùng chung với ô tìm.
		if got := codes(search(t, catalog.SearchQuery{Text: "sat hop 20x40", Attrs: map[int64][]string{doDay: {"1.2mm"}}})); strings.Join(got, " ") != "SH-2X4-12 SH-DA-2X4-12 SH-HP-2X4-12" {
			t.Fatalf("tìm + lọc: %v", got)
		}
		// Có lọc thuộc tính thì dòng nhóm ghi "khớp k/n" như khi tìm.
		res, err := catalog.List(ctx, tx, catalog.SearchQuery{BrandIDs: []int64{dst}, Attrs: map[int64][]string{doDay: {"1.2mm"}}}, catalog.Page{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Hits != 17 || res.Rows[0].Group == nil || !res.Rows[0].Group.Open || res.Rows[0].Group.Matched >= res.Rows[0].Group.Size {
			t.Fatalf("dòng nhóm khi lọc: %d hàng, %+v", res.Hits, res.Rows[0].Group)
		}
	})

	// Tiêu chí 3.12: loại hàng (hàng đặt, chế biến; tick cả hai là hoặc), ngày thêm hàng.
	t.Run("TestUS3_AC12_LoaiHangVaNgayThem", func(t *testing.T) {
		processed := search(t, catalog.SearchQuery{Kinds: []catalog.ProductKind{catalog.ProductProcessed}})
		mto := search(t, catalog.SearchQuery{Kinds: []catalog.ProductKind{catalog.ProductMadeToOrder}})
		both := search(t, catalog.SearchQuery{Kinds: []catalog.ProductKind{catalog.ProductProcessed, catalog.ProductMadeToOrder}})
		if len(processed) == 0 || len(mto) == 0 || len(both) < len(processed) || len(both) < len(mto) {
			t.Fatalf("chế biến %d, đặt %d, cả hai %d", len(processed), len(mto), len(both))
		}
		for _, h := range processed {
			if !h.Processed {
				t.Fatalf("%s không phải hàng chế biến", h.Code)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE products SET created_at = '2026-01-15 10:00+07' WHERE code = 'SH-2X4-12'`); err != nil {
			t.Fatal(err)
		}
		vn := time.FixedZone("ICT", 7*3600)
		got := codes(search(t, catalog.SearchQuery{
			AddedFrom: time.Date(2026, 1, 15, 0, 0, 0, 0, vn), AddedTo: time.Date(2026, 1, 16, 0, 0, 0, 0, vn)}))
		if strings.Join(got, " ") != "SH-2X4-12" {
			t.Fatalf("thêm ngày 15/1: %v", got)
		}
		if n := len(search(t, catalog.SearchQuery{AddedTo: time.Date(2026, 1, 15, 0, 0, 0, 0, vn)})); n != 0 {
			t.Fatalf("trước 15/1: %d", n)
		}
	})

	// Tiêu chí 3.14: trạng thái "Đã xóa" chỉ ra hàng đã xóa; các trạng thái khác không ra hàng đã xóa.
	t.Run("TestUS3_AC14_LocDaXoa", func(t *testing.T) {
		if _, err := tx.Exec(ctx, `UPDATE products SET deleted_at = now(), deleted_by = $1 WHERE code = 'SH-2X4-14'`, u.ID); err != nil {
			t.Fatal(err)
		}
		got := search(t, catalog.SearchQuery{Status: catalog.FilterDeleted})
		if strings.Join(codes(got), " ") != "SH-2X4-14" {
			t.Fatalf("đã xóa: %v", codes(got))
		}
		if contains(codes(search(t, catalog.SearchQuery{Status: catalog.FilterAll})), "SH-2X4-14") {
			t.Fatal("Tất cả không được gồm hàng đã xóa")
		}
	})

	// Thanh lọc: các thuộc tính và giá trị đang dùng (hàng chưa xóa), để tick.
	t.Run("TestUS3_AC12_LuaChonThuocTinh", func(t *testing.T) {
		opts, err := catalog.AttributeOptions(ctx, tx)
		if err != nil {
			t.Fatal(err)
		}
		var found *catalog.AttributeOption
		for i := range opts {
			if opts[i].ID == doDay {
				found = &opts[i]
			}
		}
		if found == nil || found.Name != "ĐỘ DÀY" || !contains(found.Values, "1.2mm") || !contains(found.Values, "1.4mm") {
			t.Fatalf("ĐỘ DÀY: %+v", found)
		}
		// Số hàng có thuộc tính này (hiện 4 thuộc tính nhiều hàng nhất, thanh lọc tiêu chí 7).
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(DISTINCT pa.product_id) FROM product_attributes pa
			JOIN products p ON p.id = pa.product_id AND p.deleted_at IS NULL WHERE pa.attribute_id = $1`, doDay).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 0 || found.Products != n {
			t.Fatalf("ĐỘ DÀY có %d hàng, AttributeOptions ghi %d", n, found.Products)
		}
		// Xếp theo số (review: "1.2mm" trước "10mm", không xếp kiểu chữ), không lặp.
		for i := 1; i < len(found.Values); i++ {
			if found.Values[i-1] == found.Values[i] || catalog.NaturalLess(found.Values[i], found.Values[i-1]) {
				t.Fatalf("giá trị phải xếp theo số, không lặp: %v", found.Values)
			}
		}
		for _, c := range [][2]string{{"1.2mm", "10mm"}, {"0.45", "2"}, {"2", "10"}, {"20x40mm", "25x50mm"}, {"a", "b"}} {
			if !catalog.NaturalLess(c[0], c[1]) || catalog.NaturalLess(c[1], c[0]) {
				t.Errorf("%q phải đứng trước %q", c[0], c[1])
			}
		}
	})
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
