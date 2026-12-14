package catalog

import (
	"testing"

	"golang.org/x/text/unicode/norm"
)

// Mức khớp chữ theo FR-004 sửa 14/12/2026 (tiêu chí 3.6, 3.7).
func TestTextRank(t *testing.T) {
	cases := []struct {
		typed, name, attrs string
		want               int
	}{
		// Tên bắt đầu bằng từ gõ đầu tiên, gõ có dấu hay không.
		{"tôn", "Tôn lạnh phẳng", "", rankNameStart},
		{"ton", "Tôn lạnh phẳng", "", rankNameStart},
		{"TÔN lạnh", "Tôn lạnh phẳng", "", rankNameStart},
		{"lanh ton", "Tôn lạnh phẳng", "", rankNameWords},
		// Có trọn chữ trong tên nhưng không đứng đầu; dấu ngoặc không tính là chữ.
		{"tôn", "Đinh mũ lợp tôn (đinh dù) 5 phân", "", rankNameWords},
		{"dinh", "Đinh mũ lợp tôn (đinh dù) 5 phân", "", rankNameStart},
		{"bê tông", "Đinh thép (bê tông) 10 phân", "", rankNameWords},
		// Từ chỉ nằm trong chữ khác.
		{"tôn", "Đá mài bê tông 1 tấc", "", rankText},
		{"ton", "Davis Boston trong nhà", "", rankText},
		// Gõ có dấu phải đúng dấu; gõ không dấu khớp cả chữ có dấu.
		{"đá", "Đá mài bê tông 1 tấc", "", rankNameStart},
		{"đá", "gạch ống da lu", "", rankWords},
		{"da", "gạch ống da lu", "", rankNameWords},
		{"da", "Đá mài bê tông 1 tấc", "", rankNameStart},
		// Chữ chỉ có ở thuộc tính.
		{"20x40", "Sắt hộp chữ nhật mạ kẽm", "20x40mm 1.2mm", rankText},
		{"1.2mm", "Sắt hộp chữ nhật mạ kẽm", "20x40mm 1.2mm", rankWords},
		{"sat hop 1.2mm", "Sắt hộp chữ nhật mạ kẽm", "20x40mm 1.2mm", rankWords},
		// Chữ dựng sẵn và chữ tổ hợp (bộ gõ khác nhau) như nhau.
		{norm.NFD.String("tôn"), "Tôn lạnh", "", rankNameStart},
		{"tôn", norm.NFD.String("Tôn lạnh"), "", rankNameStart},
	}
	for _, c := range cases {
		if got := textRank(c.typed, c.name, SearchText(c.name, []Attr{{Value: c.attrs}})); got != c.want {
			t.Errorf("textRank(%q, %q, %q) = %d, muốn %d", c.typed, c.name, c.attrs, got, c.want)
		}
	}
}
