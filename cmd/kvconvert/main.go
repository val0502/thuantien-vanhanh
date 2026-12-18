// Lệnh kvconvert đổi file "Danh sách sản phẩm" xuất từ KiotViet sang mẫu nhập của hệ thống và ghi
// báo cáo các chỗ cần xem (contracts/cong-cu-chuyen-doi.md; HH-09).
//
//	kvconvert -in DanhSachSanPham_KV….xlsx -fixes data/kiotviet/bang-sua-tay.csv \
//	          -out MauNhap.xlsx -report BaoCao.xlsx
//
// Mã thoát: 0 xong (kể cả có dòng lỗi, xem trang Loi), 1 không chạy được, 2 sai tham số.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"thuantien/internal/catalogfile"
	"thuantien/internal/kiotviet"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("kvconvert", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", "", "file Danh sách sản phẩm xuất từ KiotViet (.xlsx)")
	fixes := fs.String("fixes", "", "bảng sửa tay (.csv), không bắt buộc")
	out := fs.String("out", "", "file mẫu nhập sẽ tạo (.xlsx)")
	report := fs.String("report", "", "file báo cáo sẽ tạo (.xlsx)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" || *out == "" || *report == "" || fs.NArg() > 0 {
		fmt.Fprintln(stderr, "Cần -in, -out, -report (-fixes không bắt buộc).")
		fs.Usage()
		return 2
	}
	same := func(a, b string) bool {
		pa, err1 := filepath.Abs(a)
		pb, err2 := filepath.Abs(b)
		return err1 == nil && err2 == nil && strings.EqualFold(pa, pb)
	}
	if same(*in, *out) || same(*in, *report) || same(*out, *report) {
		fmt.Fprintln(stderr, "-in, -out, -report phải là ba file khác nhau (không ghi đè file gốc).")
		return 2
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, format+"\n", a...)
		return 1
	}

	f, err := os.Open(*in)
	if err != nil {
		return fail("Không mở được file vào: %v", err)
	}
	rows, err := kiotviet.Read(f)
	f.Close()
	if err != nil {
		return fail("%v", err)
	}
	var fx []kiotviet.Fix
	if *fixes != "" {
		ff, err := os.Open(*fixes)
		if err != nil {
			return fail("Không mở được bảng sửa tay: %v", err)
		}
		fx, err = kiotviet.ReadFixes(ff)
		ff.Close()
		if err != nil {
			return fail("%v", err)
		}
	}

	file, rep := kiotviet.Convert(rows, fx)
	// Dựng xong cả hai file trong bộ nhớ rồi mới ghi, để lỗi giữa chừng không để lại file dở.
	var ob, rb bytes.Buffer
	if err := catalogfile.Write(&ob, file); err != nil {
		return fail("Ghi file mẫu nhập: %v", err)
	}
	if err := kiotviet.WriteReport(&rb, rep); err != nil {
		return fail("%v", err)
	}
	if err := os.WriteFile(*out, ob.Bytes(), 0o644); err != nil {
		return fail("Ghi %s: %v", *out, err)
	}
	if err := os.WriteFile(*report, rb.Bytes(), 0o644); err != nil {
		return fail("Ghi %s: %v", *report, err)
	}

	s := rep.Summary
	fmt.Fprintf(stdout, "Đã đọc %d dòng: %d hàng (%d chế biến), %d đơn vị quy đổi, %d nhóm, %d thương hiệu.\n",
		s.Lines, s.Products, s.Processed, s.UnitRows, s.Categories, s.Brands)
	notApplied := 0
	for _, r := range rep.Fixes {
		if !r.Applied {
			notApplied++
		}
	}
	fmt.Fprintf(stdout, "Sửa tay: %d dòng, %d không áp được. Dòng lỗi: %d. Xem báo cáo %s.\n",
		len(rep.Fixes), notApplied, len(rep.Errors), *report)
	return 0
}
