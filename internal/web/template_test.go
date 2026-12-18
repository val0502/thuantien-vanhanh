package web

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Tiêu chí 2.10 qua web: trang Nhập file có nút "Tải file mẫu"; tải về được file xlsx 1 trang;
// nhân viên không có quyền sửa danh mục thì 403.
func TestUS2_AC10_TaiFileMau(t *testing.T) {
	_, owner, staff := newTestServer(t)
	code, body := get(owner, "/catalog/import", nil)
	if code != http.StatusOK || !strings.Contains(body, `href="/catalog/template"`) || !strings.Contains(body, "Tải file mẫu") {
		t.Fatalf("trang nhập: %d %s", code, body)
	}
	rec := owner.do("GET", "/catalog/template", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Disposition"), `filename="MauNhapDanhMuc.xlsx"`) {
		t.Fatalf("tải mẫu: %d %v", rec.Code, rec.Header())
	}
	x, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil || len(x.GetSheetList()) != 1 {
		t.Fatalf("file mẫu: %v", err)
	}
	if rec := staff.do("GET", "/catalog/template", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("nhân viên: %d", rec.Code)
	}
}
