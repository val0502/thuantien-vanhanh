package web

import (
	"bytes"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// readXLSX đọc file Excel trả về ở path: tên file, các dòng (giá trị thô: tiền là 150000) của trang tính đầu.
func readXLSX(t *testing.T, c *client, path string) (string, [][]string, *excelize.File) {
	t.Helper()
	rec := c.do("GET", path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Errorf("%s: Content-Type %q", path, ct)
	}
	cd := rec.Header().Get("Content-Disposition")
	name := ""
	if i := strings.Index(cd, `filename="`); i >= 0 {
		name = strings.TrimSuffix(cd[i+len(`filename="`):], `"`)
	}
	x, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("%s: không mở được file: %v", path, err)
	}
	t.Cleanup(func() { x.Close() })
	rows, err := x.GetRows(x.GetSheetName(0), excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	return name, rows, x
}

// headerAt là chỉ số dòng tiêu đề (dòng đầu có ô đầu là first).
func headerAt(rows [][]string, first string) int {
	for i, r := range rows {
		if len(r) > 0 && r[0] == first {
			return i
		}
	}
	return -1
}

// specs/010-bao-cao câu chuyện 6.3, T12 [QT-05]: báo cáo đang lọc xuất bảng đang hiện kèm dòng ghi khoảng ngày, các
// ô lọc; tên file <trang>-<ngày>.xlsx; tiền là số cộng được; trang báo cáo có nút "Xuất Excel" giữ lọc.
func TestQT10_Web_XuatExcel_BaoCao(t *testing.T) {
	f := newReportFx(t)
	q := url.Values{"from": {"2026-12-01"}, "to": {"2026-12-20"}, "by": {"day"}}
	_, body := get(f.owner, "/reports/profit", q)
	mustHave(t, "nút xuất", body, "Xuất Excel", `href="/reports/profit?by=day&amp;format=xlsx&amp;from=2026-12-01&amp;to=2026-12-20"`)

	name, rows, x := readXLSX(t, f.owner, "/reports/profit?"+q.Encode()+"&format=xlsx")
	if name != "loi-nhuan-2026-12-20.xlsx" {
		t.Errorf("tên file %q", name)
	}
	if len(rows) == 0 || !strings.Contains(rows[0][0], "01/12/2026") || !strings.Contains(rows[0][0], "20/12/2026") {
		t.Errorf("dòng ghi khoảng ngày: %q", rows)
	}
	h := headerAt(rows, "Kỳ")
	if h < 0 || !strings.Contains(strings.Join(rows[h], "|"), "Doanh thu") {
		t.Fatalf("thiếu tiêu đề: %q", rows)
	}
	// 20 ngày + dòng Cộng; ngày 10/12 doanh thu 1.000.000 là số.
	if got := len(rows) - h - 1; got != 21 {
		t.Errorf("số dòng %d, muốn 20 ngày + Cộng", got)
	}
	sheet := x.GetSheetName(0)
	cell, _ := excelize.CoordinatesToCellName(2, h+1+10)
	if typ, _ := x.GetCellType(sheet, cell); typ == excelize.CellTypeSharedString || typ == excelize.CellTypeInlineString {
		t.Errorf("ô doanh thu %s là chữ, phải là số", cell)
	}
	if v, _ := x.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true}); v != "1000000" {
		t.Errorf("doanh thu 10/12 = %q", v)
	}

	// Lọc khách lẻ: dòng ghi lọc có "Khách: Khách lẻ".
	_, rows, _ = readXLSX(t, f.owner, "/reports/profit?"+q.Encode()+"&kh=le&format=xlsx")
	if !strings.Contains(strings.Join(rows[0], "")+strings.Join(rows[1], ""), "Khách: Khách lẻ") {
		t.Errorf("dòng ghi ô lọc: %q", rows[:2])
	}

	for path, want := range map[string]string{
		"/reports/by?theo=product&format=xlsx": "ban-hang-theo-2026-12-20.xlsx",
		"/reports/expenses?format=xlsx":        "chi-phi-2026-12-20.xlsx",
		"/reports/cash?format=xlsx":            "so-quy-2026-12-20.xlsx",
		"/reports/debts?format=xlsx":           "cong-no-theo-tuoi-2026-12-20.xlsx",
	} {
		if name, rows, _ := readXLSX(t, f.owner, path); name != want || len(rows) < 2 {
			t.Errorf("%s: tên %q, %d dòng", path, name, len(rows))
		}
	}
	// Chi phí: dòng Xăng 150.000.
	_, rows, _ = readXLSX(t, f.owner, "/reports/expenses?from=2026-12-01&to=2026-12-20&format=xlsx")
	if !strings.Contains(strings.Join(flat(rows), "|"), "Xăng|1|150000") {
		t.Errorf("chi phí: %q", rows)
	}
}

func flat(rows [][]string) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r...)
	}
	return out
}
