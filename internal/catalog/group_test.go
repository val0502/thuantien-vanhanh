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

// Chia trang (spec "Bảng danh sách hàng" tiêu chí 3): dòng nhóm cùng các hàng con dưới nó tính là 1
// dòng; quá trang cuối thì ra trang cuối; cỡ 0 là tất cả.
func TestPageRows(t *testing.T) {
	sizes := map[int64]int{1: 3, 2: 2, 3: 1}
	hits := []Hit{h("A1", 1, "A"), h("A2", 1, "A"), h("B", 0, ""), h("C1", 2, "C"), h("D", 3, "D"), h("A3", 1, "A"), h("C2", 2, "C")}
	all, _ := GroupRows(hits, sizes, false, 0) // [A 3/3 gập] B [C 2/2 gập] D
	check := func(name string, rows []ListRow, p Page, want string, lines, page, pages int) {
		t.Helper()
		got, gl, gp, gps := PageRows(rows, p)
		if show(got) != want || gl != lines || gp != page || gps != pages {
			t.Fatalf("%s: %q dòng %d trang %d/%d; muốn %q dòng %d trang %d/%d", name, show(got), gl, gp, gps, want, lines, page, pages)
		}
	}
	check("trang 1", all, Page{Num: 1, Size: 2}, "[A 3/3 gập] B", 4, 1, 2)
	check("trang 2", all, Page{Num: 2, Size: 2}, "[C 2/2 gập] D", 4, 2, 2)
	check("quá trang cuối", all, Page{Num: 9, Size: 3}, "D", 4, 2, 2)
	check("trang 0 là trang 1", all, Page{Num: 0, Size: 3}, "[A 3/3 gập] B [C 2/2 gập]", 4, 1, 2)
	check("tất cả", all, Page{Num: 2, Size: 0}, "[A 3/3 gập] B [C 2/2 gập] D", 4, 1, 1)
	check("rỗng", nil, Page{Num: 3, Size: 20}, "", 0, 1, 1)

	// Có tìm: nhóm mở cùng hàng con là 1 dòng, không bị cắt ngang trang.
	hits = []Hit{h("C2", 2, "C"), h("B", 0, ""), h("A3", 1, "A"), h("C1", 2, "C"), h("D", 3, "D")}
	open, _ := GroupRows(hits, sizes, true, 0) // [C 2/2 mở] >C2 >C1 B [A 1/3 mở] >A3 D
	check("có tìm trang 1", open, Page{Num: 1, Size: 1}, "[C 2/2 mở] >C2 >C1", 4, 1, 4)
	check("có tìm trang 3", open, Page{Num: 3, Size: 1}, "[A 1/3 mở] >A3", 4, 3, 4)
	check("có tìm cỡ 3", open, Page{Num: 2, Size: 3}, "D", 4, 2, 2)
}
