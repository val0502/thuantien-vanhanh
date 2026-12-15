package catalog_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// Câu chuyện 4 trên danh mục mẫu thật: thêm, sửa từng hàng; sửa chung nhóm cùng loại.
func TestUS4(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_us4", "mat-khau-dai-du", auth.RoleOwner)
	if err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: u.ID}
	testkit.LoadSample(t, tx, op)

	byCode := func(t *testing.T, code string) *catalog.Product {
		t.Helper()
		p, err := catalog.GetProductByCode(ctx, tx, code)
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		return p
	}
	// fieldErr đòi err là lỗi theo ô, ô field có lỗi chứa want.
	fieldErr := func(t *testing.T, err error, field, want string) {
		t.Helper()
		var fe catalog.FieldErrors
		if !errors.As(err, &fe) {
			t.Fatalf("muốn lỗi theo ô %s, được %v", field, err)
		}
		if fe[field] == "" || !strings.Contains(fe[field], want) {
			t.Fatalf("ô %s: %q, muốn chứa %q (mọi lỗi: %v)", field, fe[field], want, fe)
		}
	}
	newInput := func(code string) catalog.ProductInput {
		return catalog.ProductInput{Code: code, Name: "Hàng thử", CategoryPath: "SẮT THÉP>>SẮT HỘP", BaseUnit: "cây", Active: true}
	}

	// Tiêu chí 4.1: trùng mã đang có (gõ chữ thường) hoặc trùng mã cũ của đơn vị: từ chối, báo hàng nào.
	t.Run("TestUS4_AC1_TrungMaHoacMaCu", func(t *testing.T) {
		_, err := catalog.CreateProduct(ctx, tx, op, newInput("sh-2x4-12"))
		fieldErr(t, err, "code", "SH-2X4-12")
		_, err = catalog.CreateProduct(ctx, tx, op, newInput("SH-2X4-12-MET"))
		fieldErr(t, err, "code", "SH-2X4-12")
		// Mã cũ ghi kèm hàng mới cũng không được trùng.
		in := newInput("THU-MA-CU")
		in.OldCodes = []string{"sh-2x4-14"}
		_, err = catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "old_codes", "SH-2X4-14")
		// Mã vạch trùng.
		bc := byCode(t, "SH-2X4-12").Barcode
		if bc != "" {
			in = newInput("THU-MA-VACH")
			in.Barcode = bc
			_, err = catalog.CreateProduct(ctx, tx, op, in)
			fieldErr(t, err, "barcode", "SH-2X4-12")
		}
		// Thiếu ô bắt buộc.
		_, err = catalog.CreateProduct(ctx, tx, op, catalog.ProductInput{Code: "THU-THIEU"})
		fieldErr(t, err, "name", "")
		var fe catalog.FieldErrors
		errors.As(err, &fe)
		for _, f := range []string{"name", "category", "base_unit"} {
			if fe[f] == "" {
				t.Fatalf("thiếu lỗi ô %s: %v", f, fe)
			}
		}
		if _, err := catalog.GetProductByCode(ctx, tx, "THU-MA-CU"); err == nil {
			t.Fatal("hàng lỗi không được ghi")
		}
	})

	// Tiêu chí 4.2: thêm đơn vị mét cho SO-60-14 (cây), 1 cây = 6 mét, ghi vào cơ sở dữ liệu.
	t.Run("TestUS4_AC2_ThemDonViMChoSatOng", func(t *testing.T) {
		p := byCode(t, "SO-60-14")
		in := p.Input()
		// Mẫu đã có sẵn "1 cây = 6 mét": bỏ đi rồi thêm lại qua màn hình.
		in.Units = nil
		if err := catalog.UpdateProduct(ctx, tx, op, p.ID, in); err != nil {
			t.Fatal(err)
		}
		if n := len(byCode(t, "SO-60-14").Units); n != 0 {
			t.Fatalf("còn %d đơn vị quy đổi", n)
		}
		in.Units = []catalog.UnitInput{{Unit: "Mét", BigSide: units.BigBase, Factor: units.MustDecimal("6")}}
		if err := catalog.UpdateProduct(ctx, tx, op, p.ID, in); err != nil {
			t.Fatal(err)
		}
		s := byCode(t, "SO-60-14").UnitSet()
		cay, err := s.Convert(units.MustDecimal("12"), "mét", "cây")
		if err != nil || cay.Cmp(units.MustDecimal("2")) != 0 {
			t.Fatalf("12 mét = %v cây (%v)", cay, err)
		}
		m, err := s.Convert(units.MustDecimal("2"), "cây", "mét")
		if err != nil || m.Cmp(units.MustDecimal("12")) != 0 {
			t.Fatalf("2 cây = %v mét (%v)", m, err)
		}
		// Đơn vị quy đổi trùng đơn vị cơ bản, hoặc N không dương: từ chối.
		in = byCode(t, "SO-60-14").Input()
		in.Units = append(in.Units, catalog.UnitInput{Unit: "cây", BigSide: units.BigBase, Factor: units.MustDecimal("1")})
		fieldErr(t, catalog.UpdateProduct(ctx, tx, op, p.ID, in), "units", "cây")
		in = byCode(t, "SO-60-14").Input()
		in.Units = append(in.Units, catalog.UnitInput{Unit: "kg", BigSide: units.BigBase, Factor: units.MustDecimal("0")})
		fieldErr(t, catalog.UpdateProduct(ctx, tx, op, p.ID, in), "units", "kg")
	})

	// Tiêu chí 4.3: thêm dày 1.6mm vào nhóm cùng loại của SH-2X4-12: cùng tên, nhóm, thương hiệu.
	t.Run("TestUS4_AC3_ThemVaoNhomCungLoai", func(t *testing.T) {
		ref := byCode(t, "SH-2X4-12")
		in := catalog.ProductInput{Code: "SH-2X4-16", FamilyCode: ref.FamilyCode, BaseUnit: "cây", Active: true}
		for _, a := range ref.Attributes {
			if strings.EqualFold(a.Name, "ĐỘ DÀY") {
				a.Value = "1.6mm"
			}
			in.Attributes = append(in.Attributes, a)
		}
		id, err := catalog.CreateProduct(ctx, tx, op, in)
		if err != nil {
			t.Fatal(err)
		}
		p, err := catalog.GetProduct(ctx, tx, id)
		if err != nil {
			t.Fatal(err)
		}
		if p.Name != ref.Name || p.CategoryPath != ref.CategoryPath || p.Brand != ref.Brand || p.FamilyCode != ref.FamilyCode {
			t.Fatalf("hàng mới %q %q %q %q, muốn như %q %q %q %q", p.Name, p.CategoryPath, p.Brand, p.FamilyCode,
				ref.Name, ref.CategoryPath, ref.Brand, ref.FamilyCode)
		}
		// Gõ tên khác tên nhóm thì báo sửa ở nhóm cùng loại.
		in.Code, in.Name = "SH-2X4-17", "Sắt hộp khác tên"
		in.Attributes[0].Value += "x"
		_, err = catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "name", "nhóm cùng loại")
	})

	// Tiêu chí 4.4: trùng toàn bộ thuộc tính với SH-2X4-12 trong nhóm: từ chối, báo hàng nào.
	t.Run("TestUS4_AC4_TrungToanBoThuocTinh", func(t *testing.T) {
		ref := byCode(t, "SH-2X4-12")
		in := catalog.ProductInput{Code: "SH-2X4-12B", FamilyCode: ref.FamilyCode, BaseUnit: "cây", Active: true,
			Attributes: append([]catalog.Attr(nil), ref.Attributes...)}
		_, err := catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "attributes", "SH-2X4-12")
		// Sửa một hàng trong nhóm cho trùng thuộc tính hàng khác cũng bị từ chối.
		p := byCode(t, "SH-2X4-14")
		in = p.Input()
		in.Attributes = append([]catalog.Attr(nil), ref.Attributes...)
		fieldErr(t, catalog.UpdateProduct(ctx, tx, op, p.ID, in), "attributes", "SH-2X4-12")
	})

	// Tiêu chí 4.5: chế biến một bước.
	t.Run("TestUS4_AC5_NguyenLieuLaChinhNoHoacHangCheBien", func(t *testing.T) {
		in := newInput("THU-CHE-BIEN")
		in.MaterialCode, in.MaterialQty = "THU-CHE-BIEN", units.MustDecimal("1")
		_, err := catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "material", "chính nó")
		in.MaterialCode = "TON-DASC-DD-SLP-35D" // hàng chế biến
		_, err = catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "material", "hàng chế biến")
		in.MaterialCode = "KHONG-CO-HANG-NAY"
		_, err = catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "material", "không có")
		// Hàng đang là nguyên liệu không thành hàng chế biến được.
		p := byCode(t, "TON-DASC-DD-PHANG-35D")
		up := p.Input()
		up.MaterialCode, up.MaterialQty = "SH-2X4-12", units.MustDecimal("1")
		fieldErr(t, catalog.UpdateProduct(ctx, tx, op, p.ID, up), "material", "TON-DASC-DD-SLP-35D")
		// Nguyên liệu hợp lệ thì ghi được.
		in.MaterialCode = "TON-DASC-DD-PHANG-35D"
		if _, err := catalog.CreateProduct(ctx, tx, op, in); err != nil {
			t.Fatal(err)
		}
		if p := byCode(t, "THU-CHE-BIEN"); p.Recipe == nil || p.Recipe.MaterialCode != "TON-DASC-DD-PHANG-35D" {
			t.Fatalf("công thức: %+v", p.Recipe)
		}
	})

	// Tiêu chí 4.6: đánh dấu hàng đặt, hiện khi xem và khi tìm.
	t.Run("TestUS4_AC6_HangDat", func(t *testing.T) {
		p := byCode(t, "GACH-3060-POR")
		in := p.Input()
		in.MadeToOrder = true
		if err := catalog.UpdateProduct(ctx, tx, op, p.ID, in); err != nil {
			t.Fatal(err)
		}
		if !byCode(t, "GACH-3060-POR").MadeToOrder {
			t.Fatal("xem: chưa là hàng đặt")
		}
		hits, err := catalog.Search(ctx, tx, catalog.SearchQuery{Text: "GACH-3060-POR"})
		if err != nil || len(hits) == 0 || hits[0].Code != "GACH-3060-POR" || !hits[0].MadeToOrder {
			t.Fatalf("tìm: %+v %v", hits, err)
		}
	})

	// Tiêu chí 4.14 (FR-039): một hàng một loại; chế biến không đánh dấu hàng đặt được.
	t.Run("TestUS4_AC14_MotHangMotLoai", func(t *testing.T) {
		in := newInput("THU-CB-HANG-DAT")
		in.MaterialCode, in.MaterialQty, in.MadeToOrder = "TON-DASC-DD-PHANG-35D", units.MustDecimal("1"), true
		_, err := catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "material", "hàng đặt")
		p := byCode(t, "TON-DASC-DD-SLP-35D") // đang là hàng chế biến
		up := p.Input()
		up.MadeToOrder = true
		fieldErr(t, catalog.UpdateProduct(ctx, tx, op, p.ID, up), "material", "hàng đặt")
	})

	// Tiêu chí 4.16 (FR-040): tối đa 10 ảnh khi thêm hoặc tải lên.
	t.Run("TestUS4_AC16_ToiDa10Anh", func(t *testing.T) {
		img := func(i int) catalog.ImageRef {
			return catalog.ImageRef{Key: fmt.Sprintf("%064x", i+1), Width: 10, Height: 10}
		}
		in := newInput("THU-11-ANH")
		for i := 0; i < 11; i++ {
			in.Images = append(in.Images, img(i))
		}
		_, err := catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "images", "tối đa 10 ảnh")
		in.Images = in.Images[:10]
		id, err := catalog.CreateProduct(ctx, tx, op, in)
		if err != nil {
			t.Fatal(err)
		}
		if err := catalog.AddImage(ctx, tx, op, id, img(10)); !errors.Is(err, catalog.ErrTooManyImages) {
			t.Fatalf("ảnh thứ 11: %v", err)
		}
		if err := catalog.AddImage(ctx, tx, op, id, img(0)); err != nil { // ảnh đã có: không đổi, không lỗi
			t.Fatalf("ảnh đã có: %v", err)
		}
	})

	// Tiêu chí 4.17 (review): gợi ý nguyên liệu lọc hàng chế biến trước khi cắt số dòng, nên nhiều hàng chế
	// biến khớp trước vẫn không làm hụt gợi ý; hàng ngừng kinh doanh vẫn chọn được.
	t.Run("TestUS4_AC17_GoiYNguyenLieu", func(t *testing.T) {
		hits, err := catalog.Search(ctx, tx, catalog.SearchQuery{Text: "ton", NoProcessed: true, Status: catalog.FilterAll, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 10 {
			t.Fatalf("muốn 10 gợi ý, được %d", len(hits))
		}
		for _, h := range hits {
			if h.Processed {
				t.Fatalf("gợi ý có hàng chế biến %s", h.Code)
			}
		}
	})

	// Tiêu chí 4.7: nhật ký sửa ghi ai, lúc nào, trường, cũ, mới.
	t.Run("TestUS4_AC7_NhatKySua", func(t *testing.T) {
		p := byCode(t, "GACH-3060-TRANG")
		in := p.Input()
		in.Name = "Gạch 30x60 trắng bóng"
		in.CategoryPath = "SẮT THÉP>>SẮT HỘP"
		in.WeightKg = units.MustDecimal("1.25")
		in.Units = append(in.Units, catalog.UnitInput{Unit: "viên", BigSide: units.BigUnit, Factor: units.MustDecimal("0.18")})
		if err := catalog.UpdateProduct(ctx, tx, op, p.ID, in); err != nil {
			t.Fatal(err)
		}
		rows, err := audit.List(ctx, tx, audit.Product, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]audit.Row{}
		for _, r := range rows {
			if r.Action == audit.Update {
				got[r.Field] = r
			}
		}
		for field, want := range map[string][2]string{
			"name":      {p.Name, "Gạch 30x60 trắng bóng"},
			"category":  {p.CategoryPath, "SẮT THÉP>>SẮT HỘP"},
			"weight_kg": {catalog.DecimalText(p.WeightKg), "1.25"},
			"units":     {catalog.UnitsText(p.Input()), "1 viên = 0.18 m2"},
		} {
			r, ok := got[field]
			if !ok {
				t.Fatalf("nhật ký thiếu trường %s: %+v", field, rows)
			}
			if r.ActorName != "chu_us4" || r.At.IsZero() || r.OldText() != want[0] || !strings.Contains(r.NewText(), want[1]) {
				t.Fatalf("%s: %s %v %q → %q, muốn %q → %q", field, r.ActorName, r.At, r.OldText(), r.NewText(), want[0], want[1])
			}
		}
		// Sửa mà không đổi gì thì không ghi thêm dòng nào.
		before := len(rows)
		if err := catalog.UpdateProduct(ctx, tx, op, p.ID, byCode(t, "GACH-3060-TRANG").Input()); err != nil {
			t.Fatal(err)
		}
		if rows, _ := audit.List(ctx, tx, audit.Product, p.ID); len(rows) != before {
			t.Fatalf("không đổi mà nhật ký thêm %d dòng", len(rows)-before)
		}
	})

	// Sửa tên, nhóm, thương hiệu ở nhóm cùng loại: đổi cho mọi hàng, nhật ký từng hàng.
	t.Run("TestUS4_AC7_SuaNhomCungLoai", func(t *testing.T) {
		ref := byCode(t, "SO-60-18")
		if ref.FamilyID == nil {
			t.Fatal("SO-60-18 không thuộc nhóm cùng loại")
		}
		err := catalog.UpdateFamily(ctx, tx, op, *ref.FamilyID, catalog.FamilyInput{
			Name: "Sắt ống mạ kẽm CP", CategoryPath: ref.CategoryPath, Brand: ref.Brand})
		if err != nil {
			t.Fatal(err)
		}
		var members []string
		rows, err := tx.Query(ctx, `SELECT code FROM products WHERE family_id = $1 AND deleted_at IS NULL`, *ref.FamilyID)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var c string
			rows.Scan(&c)
			members = append(members, c)
		}
		rows.Close()
		if len(members) < 2 {
			t.Fatalf("nhóm chỉ có %v", members)
		}
		for _, code := range members {
			p := byCode(t, code)
			if p.Name != "Sắt ống mạ kẽm CP" {
				t.Fatalf("%s vẫn tên %q", code, p.Name)
			}
			log, _ := audit.List(ctx, tx, audit.Product, p.ID)
			found := false
			for _, r := range log {
				if r.Field == "name" && r.NewText() == "Sắt ống mạ kẽm CP" && r.OldText() == ref.Name {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s: nhật ký không có dòng đổi tên", code)
			}
		}
		// Tìm theo tên mới ra hàng trong nhóm (search_text tính lại).
		hits, _ := catalog.Search(ctx, tx, catalog.SearchQuery{Text: "ong ma kem CP"})
		ok := false
		for _, h := range hits {
			if h.Code == "SO-60-18" {
				ok = true
			}
		}
		if !ok {
			t.Fatal("tìm tên mới không ra SO-60-18")
		}
		// Tên trống bị từ chối.
		err = catalog.UpdateFamily(ctx, tx, op, *ref.FamilyID, catalog.FamilyInput{CategoryPath: ref.CategoryPath})
		fieldErr(t, err, "name", "")
	})
}

// Review: nhóm cùng loại chưa có thương hiệu mà gõ thương hiệu thì lời báo nói rõ.
func TestFamilyBrandMessage(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	op := newOp(t, tx)
	in := catalog.ProductInput{Code: "A-1", Name: "Hàng A", CategoryPath: "X", BaseUnit: "cây", FamilyCode: "A",
		Attributes: []catalog.Attr{{Name: "MÀU", Value: "đỏ"}}, Active: true}
	if _, err := catalog.CreateProduct(ctx, tx, op, in); err != nil {
		t.Fatal(err)
	}
	in.Code, in.Brand, in.Attributes = "A-2", "Hoa Sen", []catalog.Attr{{Name: "MÀU", Value: "xanh"}}
	_, err := catalog.CreateProduct(ctx, tx, op, in)
	var fe catalog.FieldErrors
	if !errors.As(err, &fe) || !strings.Contains(fe["brand"], "chưa có thương hiệu") {
		t.Fatalf("%v", err)
	}
}
