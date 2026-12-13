package catalog

import "testing"

// Mã không phân biệt hoa thường, lưu in hoa (data-model.md product_codes.code; quyết định 13/12/2026).
func TestNormalizeCode(t *testing.T) {
	cases := map[string]string{
		"satD10-vas":     "SATD10-VAS",
		"  SH-2X4-12 ":   "SH-2X4-12",
		"sh-2x4-12-met":  "SH-2X4-12-MET",
		"satD6-cuon-vas": "SATD6-CUON-VAS",
		"":               "",
	}
	for in, want := range cases {
		if got := NormalizeCode(in); got != want {
			t.Errorf("NormalizeCode(%q) = %q, want %q", in, got, want)
		}
	}
}

// Đơn vị lưu viết thường (data-model.md units.name; quyết định 13/12/2026).
func TestNormalizeUnitName(t *testing.T) {
	cases := map[string]string{
		"Cây":    "cây",
		"M2":     "m2",
		" Hộp  ": "hộp",
		"THÙNG":  "thùng",
		"mét":    "mét",
	}
	for in, want := range cases {
		if got := NormalizeUnitName(in); got != want {
			t.Errorf("NormalizeUnitName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Tên nhóm, thương hiệu, thuộc tính: bỏ khoảng trắng đầu cuối, gộp khoảng trắng giữa; giữ hoa thường.
func TestNormalizeName(t *testing.T) {
	cases := map[string]string{
		"  TÔN - MÁI ":    "TÔN - MÁI",
		"DST  Cường Phát": "DST Cường Phát",
		"Hoa Sen":         "Hoa Sen",
	}
	for in, want := range cases {
		if got := NormalizeName(in); got != want {
			t.Errorf("NormalizeName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Nhóm hàng viết dạng đường dẫn "SẮT THÉP>>SẮT HỘP"; bỏ khoảng trắng quanh ">>".
func TestSplitCategoryPath(t *testing.T) {
	got, err := SplitCategoryPath("TÔN - MÁI >>TÔN LẠNH")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "TÔN - MÁI" || got[1] != "TÔN LẠNH" {
		t.Fatalf("got %q", got)
	}
	for _, bad := range []string{"", "  ", "A>>>>B", ">>A", "A>>"} {
		if _, err := SplitCategoryPath(bad); err == nil {
			t.Errorf("SplitCategoryPath(%q) muốn lỗi", bad)
		}
	}
}
