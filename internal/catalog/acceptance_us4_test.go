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
	u, err := auth.CreateUser(ctx, tx, "chu_us4", "mat-khau-dai-du", auth.RoleDirector)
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

	// Tiêu chí 4.5 (sửa 15/12/2026, anh Dũng): nguyên liệu được là hàng chế biến; chính nó hoặc vòng thì
	// từ chối, báo các mã trong vòng.
	mat := func(code, qty string) catalog.MaterialLine {
		return catalog.MaterialLine{Code: code, Qty: units.MustDecimal(qty)}
	}
	t.Run("TestUS4_AC5_NguyenLieuNhieuBuocKhongVong", func(t *testing.T) {
		in := newInput("THU-CHE-BIEN")
		in.Materials = []catalog.MaterialLine{mat("THU-CHE-BIEN", "1")}
		_, err := catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "material", "chính nó")
		in.Materials = []catalog.MaterialLine{mat("KHONG-CO-HANG-NAY", "1")}
		_, err = catalog.CreateProduct(ctx, tx, op, in)
		fieldErr(t, err, "material", "không có")
		// Nguyên liệu là hàng chế biến: được (máng xối làm từ tôn sóng).
		in.Materials = []catalog.MaterialLine{mat("TON-DASC-DD-SLP-35D", "0.5")}
		if _, err := catalog.CreateProduct(ctx, tx, op, in); err != nil {
			t.Fatal(err)
		}
		// Vòng 2 hàng: SLP làm từ PHANG; cho PHANG làm từ SLP thì thành vòng.
		p := byCode(t, "TON-DASC-DD-PHANG-35D")
		up := p.Input()
		up.Materials = []catalog.MaterialLine{mat("TON-DASC-DD-SLP-35D", "1")}
		fieldErr(t, catalog.UpdateProduct(ctx, tx, op, p.ID, up), "material", "TON-DASC-DD-PHANG-35D → TON-DASC-DD-SLP-35D → TON-DASC-DD-PHANG-35D")
		// Vòng 3 hàng: THU-CHE-BIEN → SLP → PHANG; cho PHANG làm từ THU-CHE-BIEN.
		up.Materials = []catalog.MaterialLine{mat("THU-CHE-BIEN", "1")}
		fieldErr(t, catalog.UpdateProduct(ctx, tx, op, p.ID, up), "material", "TON-DASC-DD-PHANG-35D → THU-CHE-BIEN → TON-DASC-DD-SLP-35D → TON-DASC-DD-PHANG-35D")
		// Hàng đang là nguyên liệu nay được thành hàng chế biến (không vòng).
		up.Materials = []catalog.MaterialLine{mat("SH-2X4-12", "1")}
		if err := catalog.UpdateProduct(ctx, tx, op, p.ID, up); err != nil {
			t.Fatal(err)
		}
		// Ghi SQL tay thành vòng cũng bị trigger chặn.
		thu := byCode(t, "THU-CHE-BIEN")
		sh := byCode(t, "SH-2X4-12")
		if _, err := tx.Exec(ctx, `SAVEPOINT vong`); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO product_recipes (product_id, material_id, material_qty) VALUES ($1, $2, 1)`, sh.ID, thu.ID)
		if err == nil || !strings.Contains(err.Error(), "vòng") {
			t.Fatalf("trigger: %v", err)
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT vong`); err != nil {
			t.Fatal(err)
		}
	})

	// Tiêu chí 4.18: nhiều nguyên liệu; trùng nguyên liệu thì lỗi; nhật ký ghi cũ, mới.
	t.Run("TestUS4_AC18_NhieuNguyenLieu", func(t *testing.T) {
		in := newInput("THU-MANG-XOI")
		in.Materials = []catalog.MaterialLine{mat("SH-2X4-14", "0.2"), mat("SH-2X4-12", "0.5")}
		id, err := catalog.CreateProduct(ctx, tx, op, in)
		if err != nil {
			t.Fatal(err)
		}
		p := byCode(t, "THU-MANG-XOI")
		if len(p.Recipes) != 2 || p.Recipes[0].MaterialCode != "SH-2X4-12" || p.Recipes[0].Qty.RatString() != "1/2" ||
			p.Recipes[1].MaterialCode != "SH-2X4-14" || p.Recipes[1].MaterialName == "" || !p.IsProcessed() {
			t.Fatalf("công thức: %+v", p.Recipes)
		}
		up := p.Input()
		up.Materials = []catalog.MaterialLine{mat("sh-2x4-12", "1"), mat("SH-2X4-12", "2")}
		fieldErr(t, catalog.UpdateProduct(ctx, tx, op, id, up), "material", "SH-2X4-12 ghi hai lần")
		up.Materials = []catalog.MaterialLine{mat("SH-2X4-12", "0.5")}
		if err := catalog.UpdateProduct(ctx, tx, op, id, up); err != nil {
			t.Fatal(err)
		}
		if p := byCode(t, "THU-MANG-XOI"); len(p.Recipes) != 1 {
			t.Fatalf("còn %d nguyên liệu", len(p.Recipes))
		}
		var oldV, newV string
		err = tx.QueryRow(ctx, `SELECT old_value::text, new_value::text FROM audit_log
			WHERE entity_id = $1 AND field = 'recipe' ORDER BY id DESC LIMIT 1`, id).Scan(&oldV, &newV)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(oldV, "SH-2X4-12 × 0.5; SH-2X4-14 × 0.2") || !strings.Contains(newV, "SH-2X4-12 × 0.5") || strings.Contains(newV, "SH-2X4-14") {
			t.Fatalf("nhật ký: %s → %s", oldV, newV)
		}
	})

	// Review: thứ tự nguyên liệu đọc từ DB khớp thứ tự sắp trong Go (so từng byte), để sửa hàng không
	// đụng nguyên liệu không thành "đã đổi nguyên liệu" (tiêu chí 2.3).
	t.Run("TestThuTuNguyenLieuOnDinh", func(t *testing.T) {
		for _, code := range []string{"NL1", "NL-B"} {
			if _, err := catalog.CreateProduct(ctx, tx, op, newInput(code)); err != nil {
				t.Fatal(err)
			}
		}
		in := newInput("THU-THU-TU")
		in.Materials = []catalog.MaterialLine{mat("NL1", "1"), mat("NL-B", "2")}
		if _, err := catalog.CreateProduct(ctx, tx, op, in); err != nil {
			t.Fatal(err)
		}
		p := byCode(t, "THU-THU-TU")
		if len(p.Recipes) != 2 || p.Recipes[0].MaterialCode != "NL-B" || p.Recipes[1].MaterialCode != "NL1" {
			t.Fatalf("thứ tự: %+v", p.Recipes)
		}
		a, b := p.Input(), p.Input()
		b.Normalize()
		if d := catalog.Diff(a, b); len(d) != 0 {
			t.Fatalf("không đổi gì mà có khác: %+v", d)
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
		in.Materials, in.MadeToOrder = []catalog.MaterialLine{mat("TON-DASC-DD-PHANG-35D", "1")}, true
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

	// Tiêu chí 4.17 (sửa 15/12/2026): gợi ý nguyên liệu có hàng chế biến, bỏ chính hàng và các hàng đang
	// dùng nó (chọn sẽ thành vòng); lọc trước khi cắt số dòng; hàng ngừng kinh doanh vẫn chọn được.
	t.Run("TestUS4_AC17_GoiYNguyenLieu", func(t *testing.T) {
		phang := byCode(t, "TON-HS-PHANG-4D")
		codes := func(q catalog.SearchQuery) map[string]bool {
			t.Helper()
			hits, err := catalog.Search(ctx, tx, q)
			if err != nil {
				t.Fatal(err)
			}
			out := map[string]bool{}
			for _, h := range hits {
				out[h.Code] = true
			}
			return out
		}
		all := codes(catalog.SearchQuery{Text: "TON-HS", Status: catalog.FilterAll, Limit: 1000})
		if !all["TON-HS-PHANG-4D"] || !all["TON-HS-SV-4D"] {
			t.Fatalf("thiếu hàng để thử: %v", all)
		}
		some := codes(catalog.SearchQuery{Text: "TON-HS", ExcludeUsersOf: phang.ID, Status: catalog.FilterAll, Limit: 1000})
		if some["TON-HS-PHANG-4D"] || some["TON-HS-SV-4D"] || len(some) != len(all)-4 { // PHANG-4D và 3 hàng làm từ nó (SV, SLP, SN)
			t.Fatalf("gợi ý: %d/%d %v", len(some), len(all), some)
		}
		if n := len(codes(catalog.SearchQuery{Text: "TON-HS", ExcludeUsersOf: phang.ID, Status: catalog.FilterAll, Limit: len(some)})); n != len(some) {
			t.Fatalf("lọc sau khi cắt: %d/%d", n, len(some))
		}
		hits, err := catalog.Search(ctx, tx, catalog.SearchQuery{Text: "TON-HS-SV-4D", ExcludeUsersOf: byCode(t, "SH-2X4-12").ID, Limit: 10})
		if err != nil || len(hits) == 0 || hits[0].Code != "TON-HS-SV-4D" {
			t.Fatalf("gợi ý thiếu hàng chế biến: %+v %v", hits, err)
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
