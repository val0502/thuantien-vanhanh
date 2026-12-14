package catalog

import (
	"fmt"
	"strings"
	"testing"
)

// show viết danh sách dòng gọn để so: [nhóm mã k/n mở|gập], hàng mã (con của nhóm thì có dấu >).
func show(rows []ListRow) string {
	var out []string
	for _, r := range rows {
		switch {
		case r.Group != nil:
			st := "gập"
			if r.Group.Open {
				st = "mở"
			}
			out = append(out, fmt.Sprintf("[%s %d/%d %s]", r.Group.Code, r.Group.Matched, r.Group.Size, st))
		case r.MemberOf != 0:
			out = append(out, ">"+r.Hit.Code)
		default:
			out = append(out, r.Hit.Code)
		}
	}
	return strings.Join(out, " ")
}

func h(code string, fam int64, famCode string) Hit {
	return Hit{Code: code, Name: "tên " + famCode, FamilyID: fam, FamilyCode: famCode}
}

func TestGroupRows(t *testing.T) {
	sizes := map[int64]int{1: 3, 2: 2, 3: 1}
	// Không tìm: hits theo mã; nhóm gập đứng ở chỗ hàng đầu của nhóm; nhóm 1 hàng hiện như hàng lẻ.
	hits := []Hit{h("A1", 1, "A"), h("A2", 1, "A"), h("B", 0, ""), h("C1", 2, "C"), h("D", 3, "D"), h("A3", 1, "A"), h("C2", 2, "C")}
	rows, more := GroupRows(hits, sizes, false, 0)
	if got := show(rows); got != "[A 3/3 gập] B [C 2/2 gập] D" || more {
		t.Fatalf("không tìm: %s %v", got, more)
	}
	// Không tìm, giới hạn 2 dòng: dòng nhóm gập đếm là 1.
	if rows, more := GroupRows(hits, sizes, false, 2); show(rows) != "[A 3/3 gập] B" || !more {
		t.Fatalf("giới hạn: %s %v", show(rows), more)
	}
	// Có tìm: hits theo mức khớp; nhóm mở ở chỗ hàng khớp tốt nhất, con giữ thứ tự xếp.
	hits = []Hit{h("C2", 2, "C"), h("B", 0, ""), h("A3", 1, "A"), h("C1", 2, "C"), h("D", 3, "D")}
	rows, _ = GroupRows(hits, sizes, true, 0)
	if got := show(rows); got != "[C 2/2 mở] >C2 >C1 B [A 1/3 mở] >A3 D" {
		t.Fatalf("có tìm: %s", got)
	}
	// Có tìm, giới hạn 3 hàng: cắt theo hàng (không đếm dòng nhóm) trước khi gom.
	rows, more = GroupRows(hits, sizes, true, 3)
	if got := show(rows); got != "[C 1/2 mở] >C2 B [A 1/3 mở] >A3" || !more {
		t.Fatalf("có tìm, giới hạn: %s %v", got, more)
	}
}
