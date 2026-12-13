package testkit

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/config"
	"thuantien/internal/db"
	"thuantien/internal/kiotviet"
)

// SampleFile chạy công cụ chuyển đổi trên file KiotViet mẫu thật với bảng sửa tay trong repo, trả
// nội dung file mẫu nhập (constitution III).
func SampleFile(t testing.TB) []byte {
	t.Helper()
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(filepath.Join(root, "docs", "du-lieu-mau", "DanhSachSanPham_KV12122026-154332-781.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	rows, err := kiotviet.Read(in)
	if err != nil {
		t.Fatal(err)
	}
	ff, err := os.Open(filepath.Join(root, "data", "kiotviet", "bang-sua-tay.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer ff.Close()
	fixes, err := kiotviet.ReadFixes(ff)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := kiotviet.Convert(rows, fixes)
	var buf bytes.Buffer
	if err := catalogfile.Write(&buf, f); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// LoadSample nhập danh mục mẫu thật (2.356 hàng) vào c qua đúng đường nhập file, với tài khoản op.
func LoadSample(t testing.TB, c db.Conn, op catalog.Op) {
	t.Helper()
	ctx := context.Background()
	id, pv, err := catalogfile.Upload(ctx, c, op, "MauNhap.xlsx", SampleFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Errors) != 0 {
		t.Fatalf("file mẫu có %d dòng lỗi, vd %+v", len(pv.Errors), pv.Errors[0])
	}
	if _, err := catalogfile.Confirm(ctx, c, op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
}
