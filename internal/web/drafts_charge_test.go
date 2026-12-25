package web

import (
	"context"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"thuantien/internal/sales"
)

// Thu khác mặc định "Phụ xe", không dùng chữ "phí giao", "phí vận chuyển" (docs/tai-lieu-chot/mau-in.md;
// spec.md FR-013, tiêu chí 11.27; tasks.md T078).

// Bắt: ô thu khác mới không điền sẵn "Phụ xe"; số tiền không tên bị từ chối thay vì lấy tên mặc định;
// ô "Phụ xe" điền sẵn chưa có tiền làm hỏng việc lưu nháp; tên khác không có tiền bị bỏ qua lặng lẽ.
func TestUS10_ThuKhacMacDinhPhuXe(t *testing.T) {
	s, _, staff, _ := draftWithPrice(t)
	path := newDraftWeb(t, staff)
	id := draftIDOf(t, path)

	_, page := get(staff, sellDraftPath(path), nil)
	if !strings.Contains(page, `name="charge_name" value="Phụ xe"`) {
		t.Error("ô thu khác mới phải điền sẵn \"Phụ xe\"")
	}

	// Ô điền sẵn để nguyên, chưa nhập tiền: lưu được, không có khoản nào.
	if rec := staff.do("POST", path, url.Values{"charge_name": {"Phụ xe"}, "charge_amount": {""}, "note": {"x"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("lưu với ô Phụ xe trống tiền: %d, muốn 303", rec.Code)
	}
	if d := mustDraft(t, s, id); len(d.Charges) != 0 || d.Note != "x" {
		t.Errorf("ô Phụ xe trống tiền: %+v, ghi chú %q; muốn không có khoản, ghi chú x", d.Charges, d.Note)
	}

	// Có tiền, để trống tên: tên là "Phụ xe".
	if rec := staff.do("POST", path, url.Values{"charge_name": {"  "}, "charge_amount": {"50.000"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("thu khác không tên: %d, muốn 303", rec.Code)
	}
	if d := mustDraft(t, s, id); len(d.Charges) != 1 || d.Charges[0].Name != "Phụ xe" || d.Charges[0].Amount != 50000 {
		t.Errorf("thu khác không tên: %+v, muốn Phụ xe 50.000", d.Charges)
	}

	// Nháp đã có khoản Phụ xe: trang hiện khoản đó và một ô Phụ xe mới; gửi lại cả hai (ô mới chưa có tiền)
	// không sinh khoản trùng.
	_, page = get(staff, sellDraftPath(path), nil)
	if n := strings.Count(page, `value="Phụ xe"`); n != 2 {
		t.Errorf("nháp có Phụ xe: %d ô Phụ xe, muốn 2 (khoản đã có + ô mới)", n)
	}
	if rec := staff.do("POST", path, url.Values{"charge_name": {"Phụ xe", "Phụ xe"}, "charge_amount": {"50.000", ""}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("gửi lại khoản Phụ xe: %d", rec.Code)
	}
	if d := mustDraft(t, s, id); len(d.Charges) != 1 {
		t.Errorf("gửi lại khoản Phụ xe: %d khoản, muốn 1", len(d.Charges))
	}

	// Tên khác mà không có tiền: báo lỗi, nháp giữ nguyên.
	if rec := staff.do("POST", path, url.Values{"charge_name": {"Bốc xếp"}, "charge_amount": {""}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("Bốc xếp không có tiền: %d, muốn 422", rec.Code)
	}
	if d := mustDraft(t, s, id); len(d.Charges) != 1 {
		t.Errorf("bị từ chối mà nháp đổi: %+v", d.Charges)
	}
}

// Không chữ "phí giao", "phí vận chuyển" trong mẫu trang, mẫu in, JS, code Go (trừ test, vì test dùng chữ
// đó làm dữ liệu người dùng gõ). Bắt: gợi ý "vd Phí giao" trong ô, nhãn "Phí giao" in sẵn trên phiếu.
func TestKhongChuPhiGiao(t *testing.T) {
	bad := regexp.MustCompile(`(?i)phí\s+giao|phí\s+vận\s+chuyển`)
	root := filepath.Join("..", "..")
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			ext := filepath.Ext(p)
			if strings.HasSuffix(p, "_test.go") || (ext != ".go" && ext != ".html" && ext != ".js" && ext != ".css") {
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if m := bad.Find(b); m != nil {
				t.Errorf("%s có chữ %q", p, m)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func draftIDOf(t *testing.T, path string) int64 {
	t.Helper()
	var id int64
	for _, c := range strings.TrimPrefix(path, "/drafts/") {
		id = id*10 + int64(c-'0')
	}
	return id
}

func mustDraft(t *testing.T, s *Server, id int64) *sales.Draft {
	t.Helper()
	d, err := sales.GetDraft(context.Background(), s.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Ô ghi chú không cho gõ quá giới hạn (FR-011, FR-013: dòng 250, đơn 500 ký tự).
func TestUS10_GhiChuMaxlength(t *testing.T) {
	_, _, staff, pid := draftWithPrice(t)
	path := newDraftWeb(t, staff)
	staff.do("POST", path+"/lines", url.Values{"product": {itoa(pid)}, "unit": {"0"}, "qty": {"1"}})
	_, page := get(staff, sellDraftPath(path), nil)
	// Ô ghi chú đơn trong mảnh nháp (11.33). Ô ghi chú dòng do sell.js tạo khi bấm ✎: kiểm ở
	// TestTrinhDuyet_BanHang_GhiChu (FR-087: trang tạm có cả hai ô đã bỏ).
	if !regexp.MustCompile(`<input[^>]*name="note"[^>]*maxlength="500"|<input[^>]*maxlength="500"[^>]*name="note"`).MatchString(page) {
		t.Error("mảnh nháp thiếu ô ghi chú đơn giới hạn 500 ký tự")
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
