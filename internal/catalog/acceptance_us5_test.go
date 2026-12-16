package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"thuantien/internal/audit"
	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/testkit"
)

// Câu chuyện 5 trên danh mục mẫu thật: ngừng, kinh doanh lại, đổi mã, đổi tên, xóa, khôi phục (HH-08).
func TestUS5(t *testing.T) {
	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_us5", "mat-khau-dai-du", auth.RoleOwner)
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
	// found tìm text với bộ lọc trạng thái f, trả hit của hàng id (nil nếu không ra).
	found := func(t *testing.T, text string, f catalog.StatusFilter, id int64) *catalog.Hit {
		t.Helper()
		hits, err := catalog.Search(ctx, tx, catalog.SearchQuery{Text: text, Status: f})
		if err != nil {
			t.Fatal(err)
		}
		for i := range hits {
			if hits[i].ID == id {
				return &hits[i]
			}
		}
		return nil
	}
	actions := func(t *testing.T, id int64) []audit.Row {
		t.Helper()
		rows, err := audit.List(ctx, tx, audit.Product, id)
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	last := func(rows []audit.Row) audit.Row { return rows[len(rows)-1] }
	newInput := func(code string) catalog.ProductInput {
		return catalog.ProductInput{Code: code, Name: "Hàng thử us5", CategoryPath: "SẮT THÉP>>SẮT HỘP", BaseUnit: "cây", Active: true}
	}

	// Tiêu chí 5.1: ngừng thì không ra ở tìm mặc định, ra khi lọc "đã ngừng"; cho kinh doanh lại được.
	t.Run("TestUS5_AC1_NgungVaKinhDoanhLai", func(t *testing.T) {
		p := byCode(t, "SATD10-VAS")
		if _, err := catalog.Discontinue(ctx, tx, op, p.ID, false); err != nil {
			t.Fatal(err)
		}
		if found(t, "SATD10-VAS", catalog.FilterActive, p.ID) != nil {
			t.Fatal("hàng ngừng vẫn ra ở tìm mặc định")
		}
		if found(t, "SATD10-VAS", catalog.FilterDiscontinued, p.ID) == nil {
			t.Fatal("lọc đã ngừng không ra hàng")
		}
		if a := last(actions(t, p.ID)); a.Action != audit.Discontinue {
			t.Fatalf("nhật ký cuối %q, muốn discontinue", a.Action)
		}
		// Ngừng lần nữa: không đổi gì, không lỗi.
		if _, err := catalog.Discontinue(ctx, tx, op, p.ID, false); err != nil {
			t.Fatal(err)
		}
		if err := catalog.Reactivate(ctx, tx, op, p.ID); err != nil {
			t.Fatal(err)
		}
		if found(t, "SATD10-VAS", catalog.FilterActive, p.ID) == nil {
			t.Fatal("kinh doanh lại mà tìm mặc định không ra")
		}
		if a := last(actions(t, p.ID)); a.Action != audit.Reactivate {
			t.Fatalf("nhật ký cuối %q, muốn reactivate", a.Action)
		}
	})

	// Tiêu chí 5.2: đổi mã giữ mã cũ để tra; mã cũ không cấp cho hàng mới.
	t.Run("TestUS5_AC2_DoiMaGiuMaCu", func(t *testing.T) {
		p := byCode(t, "SATD10-VAS")
		if err := catalog.ChangeCode(ctx, tx, op, p.ID, "sat-van-vas-d10"); err != nil {
			t.Fatal(err)
		}
		got := byCode(t, "SAT-VAN-VAS-D10")
		if got.ID != p.ID {
			t.Fatal("mã mới thuộc hàng khác")
		}
		h := found(t, "satD10-vas", catalog.FilterActive, p.ID)
		if h == nil || h.Note != "mã cũ" {
			t.Fatalf("tìm mã cũ: %+v, muốn ra hàng ghi \"mã cũ\"", h)
		}
		_, err := catalog.CreateProduct(ctx, tx, op, newInput("satD10-vas"))
		fieldErr(t, err, "code", "SAT-VAN-VAS-D10")
		a := last(actions(t, p.ID))
		if a.Action != audit.ChangeCode || a.OldText() != "SATD10-VAS" || a.NewText() != "SAT-VAN-VAS-D10" {
			t.Fatalf("nhật ký đổi mã: %+v", a)
		}
		// Mã mới trùng mã đang có của hàng khác, hoặc trống: từ chối, báo hàng nào.
		fieldErr(t, catalog.ChangeCode(ctx, tx, op, p.ID, "sh-2x4-12"), "new_code", "SH-2X4-12")
		fieldErr(t, catalog.ChangeCode(ctx, tx, op, p.ID, " "), "new_code", "")
		// Đổi về mã cũ của chính nó: được, mã đang dùng thành mã cũ.
		if err := catalog.ChangeCode(ctx, tx, op, p.ID, "SATD10-VAS"); err != nil {
			t.Fatal(err)
		}
		back := byCode(t, "SATD10-VAS")
		if !contains(back.OldCodes, "SAT-VAN-VAS-D10") || contains(back.OldCodes, "SATD10-VAS") {
			t.Fatalf("mã cũ sau khi đổi về: %v", back.OldCodes)
		}
	})

	// Tiêu chí 5.3: đổi tên thì tên cũ còn trong nhật ký. Phần chứng từ giữ tên lúc lập kiểm ở đặc tả #4
	// (chưa có chứng từ).
	t.Run("TestUS5_AC3_DoiTenTenCuTrongNhatKy", func(t *testing.T) {
		id, err := catalog.CreateProduct(ctx, tx, op, newInput("THU-DOI-TEN"))
		if err != nil {
			t.Fatal(err)
		}
		p, err := catalog.GetProduct(ctx, tx, id)
		if err != nil {
			t.Fatal(err)
		}
		oldName := p.Name
		in := p.Input()
		in.Name = oldName + " (đổi tên)"
		if err := catalog.UpdateProduct(ctx, tx, op, p.ID, in); err != nil {
			t.Fatal(err)
		}
		var hit bool
		for _, a := range actions(t, p.ID) {
			if a.Field == "name" && a.OldText() == oldName && a.NewText() == in.Name {
				hit = true
			}
		}
		if !hit {
			t.Fatalf("nhật ký không có tên cũ %q", oldName)
		}
	})

	// Tiêu chí 5.4: xóa thì không thấy ở đâu cả; lọc "đã xóa" thấy ai xóa, lúc nào; khôi phục được về
	// đúng trạng thái trước khi xóa.
	t.Run("TestUS5_AC4_XoaChiQuanTriThay", func(t *testing.T) {
		id, err := catalog.CreateProduct(ctx, tx, op, newInput("THU-XOA-NHAM"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := catalog.Discontinue(ctx, tx, op, id, false); err != nil {
			t.Fatal(err)
		}
		if err := catalog.DeleteProduct(ctx, tx, op, id); err != nil {
			t.Fatal(err)
		}
		if _, err := catalog.GetProductByCode(ctx, tx, "THU-XOA-NHAM"); !errors.Is(err, catalog.ErrNotFound) {
			t.Fatalf("hàng đã xóa vẫn đọc được theo mã: %v", err)
		}
		for _, f := range []catalog.StatusFilter{catalog.FilterActive, catalog.FilterDiscontinued, catalog.FilterAll} {
			if found(t, "THU-XOA-NHAM", f, id) != nil {
				t.Fatalf("lọc %q còn ra hàng đã xóa", f)
			}
		}
		if found(t, "Hàng thử us5", catalog.FilterDeleted, id) == nil {
			t.Fatal("lọc đã xóa không ra hàng")
		}
		p, err := catalog.GetProduct(ctx, tx, id)
		if err != nil {
			t.Fatal(err)
		}
		if p.DeletedAt == nil || p.DeletedBy != "chu_us5" {
			t.Fatalf("ai xóa, lúc nào: %v %q", p.DeletedAt, p.DeletedBy)
		}
		a := last(actions(t, id))
		if a.Action != audit.Delete || a.Old == nil || snapCode(a.Old) != "THU-XOA-NHAM" {
			t.Fatalf("nhật ký xóa phải chép cả hàng: %+v", a)
		}
		// Hàng đã xóa không sửa, không ngừng, không xóa lần nữa được.
		if err := catalog.Reactivate(ctx, tx, op, id); !errors.Is(err, catalog.ErrDeleted) {
			t.Fatalf("cho bán lại hàng đã xóa: %v", err)
		}
		if err := catalog.DeleteProduct(ctx, tx, op, id); !errors.Is(err, catalog.ErrDeleted) {
			t.Fatalf("xóa lần nữa: %v", err)
		}
		if _, err := catalog.RestoreProduct(ctx, tx, op, id, ""); err != nil {
			t.Fatal(err)
		}
		p = byCode(t, "THU-XOA-NHAM")
		if p.Status != catalog.StatusDiscontinued || p.DeletedAt != nil {
			t.Fatalf("khôi phục: trạng thái %q, xóa lúc %v; muốn về đã ngừng", p.Status, p.DeletedAt)
		}
		if a := last(actions(t, id)); a.Action != audit.Restore || a.New == nil || a.New.Snapshot == nil {
			t.Fatalf("nhật ký khôi phục: %+v", a)
		}
		if _, err := catalog.RestoreProduct(ctx, tx, op, id, ""); err == nil {
			t.Fatal("khôi phục hàng chưa xóa mà không lỗi")
		}
	})

	// Tiêu chí 5.5: hàng có chứng từ không xóa được, gợi ý ngừng kinh doanh. Chưa có chứng từ thật nên
	// đăng ký một hàm kiểm giả.
	t.Run("TestUS5_AC5_CoChungTuKhongXoaDuoc", func(t *testing.T) {
		id, err := catalog.CreateProduct(ctx, tx, op, newInput("THU-CO-CHUNG-TU"))
		if err != nil {
			t.Fatal(err)
		}
		remove := catalog.RegisterUsageChecker(func(ctx context.Context, c db.Conn, pid int64) (bool, string, error) {
			return pid == id, "có trong hóa đơn HD000001", nil
		})
		t.Cleanup(remove)
		err = catalog.DeleteProduct(ctx, tx, op, id)
		var iu *catalog.InUseError
		if !errors.As(err, &iu) || !strings.Contains(err.Error(), "HD000001") || !strings.Contains(err.Error(), "ngừng kinh doanh") {
			t.Fatalf("muốn từ chối, nói lý do và gợi ý ngừng kinh doanh: %v", err)
		}
		if p, err := catalog.GetProduct(ctx, tx, id); err != nil || p.DeletedAt != nil {
			t.Fatalf("hàng có chứng từ đã bị xóa: %v", err)
		}
		// Hàm kiểm của hàng khác không chặn.
		other, err := catalog.CreateProduct(ctx, tx, op, newInput("THU-KHONG-CHUNG-TU"))
		if err != nil {
			t.Fatal(err)
		}
		if err := catalog.DeleteProduct(ctx, tx, op, other); err != nil {
			t.Fatal(err)
		}
	})

	// Tiêu chí 5.6: nguyên liệu không xóa được (liệt kê hàng chế biến); ngừng thì cảnh báo trước.
	t.Run("TestUS5_AC6_NguyenLieuKhongXoaDuocVaCanhBaoKhiNgung", func(t *testing.T) {
		mat := byCode(t, "TON-HS-PHANG-4D")
		err := catalog.DeleteProduct(ctx, tx, op, mat.ID)
		var iu *catalog.InUseError
		if !errors.As(err, &iu) || !strings.Contains(err.Error(), "TON-HS-SV-4D") {
			t.Fatalf("muốn từ chối, liệt kê TON-HS-SV-4D: %v", err)
		}
		users, err := catalog.Discontinue(ctx, tx, op, mat.ID, false)
		if !errors.Is(err, catalog.ErrConfirmNeeded) {
			t.Fatalf("ngừng nguyên liệu phải đòi xác nhận: %v", err)
		}
		var codes []string
		for _, u := range users {
			codes = append(codes, u.Code)
		}
		if !contains(codes, "TON-HS-SV-4D") {
			t.Fatalf("cảnh báo phải liệt kê TON-HS-SV-4D: %v", codes)
		}
		if byCode(t, "TON-HS-PHANG-4D").Status != catalog.StatusActive {
			t.Fatal("chưa xác nhận mà đã ngừng")
		}
		// Hàng chế biến đã ngừng không nằm trong cảnh báo.
		sv := byCode(t, "TON-HS-SV-4D")
		if _, err := catalog.Discontinue(ctx, tx, op, sv.ID, false); err != nil {
			t.Fatal(err)
		}
		users, _ = catalog.Discontinue(ctx, tx, op, mat.ID, false)
		for _, u := range users {
			if u.Code == "TON-HS-SV-4D" {
				t.Fatal("cảnh báo còn hàng chế biến đã ngừng")
			}
		}
		if _, err := catalog.Discontinue(ctx, tx, op, mat.ID, true); err != nil {
			t.Fatal(err)
		}
		if byCode(t, "TON-HS-PHANG-4D").Status != catalog.StatusDiscontinued {
			t.Fatal("xác nhận rồi mà chưa ngừng")
		}
	})

	// Tiêu chí 5.7: xóa giải phóng mọi mã (mã, mã cũ, mã vạch); khôi phục mà mã đã bị dùng thì bắt đổi mã.
	t.Run("TestUS5_AC7_XoaGiaiPhongMaKhoiPhucBatDoiMa", func(t *testing.T) {
		in := newInput("THU-GIAI-PHONG")
		in.OldCodes = []string{"THU-GIAI-PHONG-CU"}
		in.Barcode = "0089990001"
		id, err := catalog.CreateProduct(ctx, tx, op, in)
		if err != nil {
			t.Fatal(err)
		}
		if err := catalog.DeleteProduct(ctx, tx, op, id); err != nil {
			t.Fatal(err)
		}
		// Mã, mã cũ, mã vạch dùng lại được cho hàng mới.
		reuse := newInput("thu-giai-phong")
		reuse.Name = "Hàng dùng lại mã"
		reuse.OldCodes = []string{"THU-GIAI-PHONG-CU"}
		reuse.Barcode = "0089990001"
		if _, err := catalog.CreateProduct(ctx, tx, op, reuse); err != nil {
			t.Fatal(err)
		}
		// Khôi phục không mã mới: từ chối, đòi mã mới.
		_, err = catalog.RestoreProduct(ctx, tx, op, id, "")
		fieldErr(t, err, "new_code", "THU-GIAI-PHONG")
		if p, _ := catalog.GetProduct(ctx, tx, id); p.DeletedAt == nil {
			t.Fatal("từ chối mà hàng đã khôi phục")
		}
		// Mã mới cũng đã có hàng dùng: từ chối.
		_, err = catalog.RestoreProduct(ctx, tx, op, id, "SH-2X4-12")
		fieldErr(t, err, "new_code", "SH-2X4-12")
		// Mã mới chưa ai dùng: khôi phục; mã cũ, mã vạch đã thuộc hàng khác thì không lấy lại, báo ra.
		lost, err := catalog.RestoreProduct(ctx, tx, op, id, "thu-giai-phong-2")
		if err != nil {
			t.Fatal(err)
		}
		if !contains(lost, "THU-GIAI-PHONG-CU") || !contains(lost, "0089990001") {
			t.Fatalf("mã không lấy lại được: %v", lost)
		}
		p := byCode(t, "THU-GIAI-PHONG-2")
		if p.ID != id || p.Barcode != "" || contains(p.OldCodes, "THU-GIAI-PHONG-CU") {
			t.Fatalf("hàng khôi phục: %+v", p)
		}
		if byCode(t, "THU-GIAI-PHONG").Name != "Hàng dùng lại mã" {
			t.Fatal("hàng dùng lại mã bị đổi")
		}
		// Khôi phục khi mã chưa ai dùng: lấy lại đủ mã, mã cũ, mã vạch.
		in2 := newInput("THU-LAY-LAI")
		in2.OldCodes = []string{"THU-LAY-LAI-CU"}
		in2.Barcode = "0089990002"
		id2, err := catalog.CreateProduct(ctx, tx, op, in2)
		if err != nil {
			t.Fatal(err)
		}
		if err := catalog.DeleteProduct(ctx, tx, op, id2); err != nil {
			t.Fatal(err)
		}
		if lost, err := catalog.RestoreProduct(ctx, tx, op, id2, ""); err != nil || len(lost) > 0 {
			t.Fatalf("khôi phục: %v, mất %v", err, lost)
		}
		p2 := byCode(t, "THU-LAY-LAI")
		if p2.Barcode != "0089990002" || !contains(p2.OldCodes, "THU-LAY-LAI-CU") {
			t.Fatalf("khôi phục thiếu mã: %+v", p2)
		}
		h := found(t, "THU-LAY-LAI-CU", catalog.FilterActive, id2)
		if h == nil || h.Note != "mã cũ" {
			t.Fatalf("tìm mã cũ sau khôi phục: %+v", h)
		}
	})
}

// snapCode là mã trong bản chụp hàng của nhật ký (đọc từ JSON nên là map).
func snapCode(v *audit.Value) any {
	m, _ := v.Snapshot.(map[string]any)
	return m["code"]
}
