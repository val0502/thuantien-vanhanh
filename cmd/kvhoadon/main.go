// Lệnh kvhoadon đổi file hóa đơn KiotViet (+ sổ quỹ, trả hàng, file làm sạch) sang mẫu nhập hóa đơn cũ của hệ
// thống và ghi báo cáo (specs/011-chuyen-du-lieu câu chuyện 5; contracts/file-lam-sach.md, mau-nhap-hoa-don-cu.md).
//
//	kvhoadon -in DanhSachChiTietHoaDon_KV….xlsx -cash SoQuy_KV….xlsx [-cash SoQuy_KV….xlsx] \
//	         -returns DanhSachChiTietTraHang_KV….xlsx -clean lam-sach.xlsx -catalog DanhMuc.xlsx \
//	         -out MauNhapHoaDonCu.xlsx -report BaoCao.xlsx [-deleted MauNhapMaDaXoa.xlsx] \
//	         [-customers DanhSachKhachHang_KV….xlsx -customers-out KhachDeNhap.xlsx]
//
// Mã thoát: 0 xong; 1 không chạy được; 2 sai tham số; 3 còn chỗ chưa xử (chỉ ghi báo cáo, trang Can xu).
// Màn hình và báo cáo chỉ ghi mã, không ghi tên, số điện thoại khách.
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
	"thuantien/internal/legacy"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// files là cờ lặp được (-cash a -cash b).
type files []string

func (f *files) String() string     { return strings.Join(*f, ",") }
func (f *files) Set(v string) error { *f = append(*f, v); return nil }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("kvhoadon", flag.ContinueOnError)
	fs.SetOutput(stderr)
	in := fs.String("in", "", "file Danh sách chi tiết hóa đơn xuất từ KiotViet (.xlsx)")
	var cash files
	fs.Var(&cash, "cash", "file sổ quỹ KiotViet (.xlsx), lặp được; lấy phiếu chi")
	returns := fs.String("returns", "", "file Danh sách chi tiết trả hàng KiotViet (.xlsx), không bắt buộc")
	clean := fs.String("clean", "", "file làm sạch lam-sach.xlsx, không bắt buộc")
	catalog := fs.String("catalog", "", "file xuất danh mục của hệ thống (.xlsx), để kiểm mã hàng, đơn vị")
	out := fs.String("out", "", "file mẫu nhập hóa đơn cũ sẽ tạo (.xlsx)")
	report := fs.String("report", "", "file báo cáo sẽ tạo (.xlsx)")
	deleted := fs.String("deleted", "", "file mẫu nhập danh mục cho mã đã xóa (cần -clean), không bắt buộc")
	custIn := fs.String("customers", "", "file danh sách khách KiotViet (.xlsx), không bắt buộc")
	custOut := fs.String("customers-out", "", "file khách để nhập: bỏ khách gộp, cộng nợ vào khách được gộp vào, bỏ số sai dạng (cần -customers)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *in == "" || *out == "" || *report == "" || fs.NArg() > 0 {
		fmt.Fprintln(stderr, "Cần -in, -out, -report (-cash, -returns, -clean, -catalog, -deleted không bắt buộc).")
		fs.Usage()
		return 2
	}
	if *deleted != "" && *clean == "" {
		fmt.Fprintln(stderr, "-deleted cần -clean (mã đã xóa lấy ở trang Ma da xoa).")
		return 2
	}
	if (*custIn == "") != (*custOut == "") {
		fmt.Fprintln(stderr, "-customers và -customers-out đi cùng nhau.")
		return 2
	}
	inputs := append([]string{*in, *returns, *clean, *catalog, *custIn}, cash...)
	outputs := []string{*out, *report, *deleted, *custOut}
	abs := func(p string) string {
		a, err := filepath.Abs(p)
		if err != nil {
			return p
		}
		return strings.ToLower(a)
	}
	seen := map[string]bool{}
	for _, p := range append(inputs, outputs...) {
		if p == "" {
			continue
		}
		if seen[abs(p)] {
			fmt.Fprintf(stderr, "%s có hai lần: các file vào, ra phải khác nhau (không ghi đè file gốc).\n", p)
			return 2
		}
		seen[abs(p)] = true
	}
	fail := func(format string, a ...any) int {
		fmt.Fprintf(stderr, format+"\n", a...)
		return 1
	}
	read := func(path string, fn func(io.Reader) error) error {
		f, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("không mở được %s: %v", path, err)
		}
		defer f.Close()
		if err := fn(f); err != nil {
			return fmt.Errorf("%s: %v", filepath.Base(path), err)
		}
		return nil
	}

	var input kiotviet.InvoiceInput
	if err := read(*in, func(r io.Reader) (err error) { input.Invoices, err = kiotviet.ReadInvoices(r); return }); err != nil {
		return fail("%v", err)
	}
	for _, c := range cash {
		if err := read(c, func(r io.Reader) error {
			rows, err := kiotviet.ReadCashBook(r)
			input.Cash = append(input.Cash, rows...)
			return err
		}); err != nil {
			return fail("%v", err)
		}
	}
	if *returns != "" {
		if err := read(*returns, func(r io.Reader) (err error) { input.Returns, err = kiotviet.ReadReturns(r); return }); err != nil {
			return fail("%v", err)
		}
	}
	if *clean != "" {
		if err := read(*clean, func(r io.Reader) (err error) { input.Clean, err = kiotviet.ReadClean(r); return }); err != nil {
			return fail("%v", err)
		}
	}
	if *catalog != "" {
		if err := read(*catalog, func(r io.Reader) error {
			f, err := catalogfile.Read(r)
			if err == nil {
				input.Catalog = kiotviet.CatalogOf(f)
			}
			return err
		}); err != nil {
			return fail("%v", err)
		}
	}

	file, rep := kiotviet.ConvertInvoices(input)
	// Dựng xong trong bộ nhớ rồi mới ghi, để lỗi giữa chừng không để lại file dở.
	var rb, ob, db, cb bytes.Buffer
	dropped := 0
	var noPhone []string
	if err := kiotviet.WriteInvoiceReport(&rb, rep); err != nil {
		return fail("Ghi báo cáo: %v", err)
	}
	if file != nil {
		if err := legacy.Write(&ob, file); err != nil {
			return fail("Ghi mẫu nhập: %v", err)
		}
		if *deleted != "" {
			if err := catalogfile.Write(&db, kiotviet.DeletedCatalog(input.Clean)); err != nil {
				return fail("Ghi mẫu danh mục mã đã xóa: %v", err)
			}
		}
		if *custIn != "" {
			var merge map[string]string
			if input.Clean != nil {
				merge = input.Clean.Merge
			}
			var merged bytes.Buffer
			if err := read(*custIn, func(r io.Reader) (err error) { dropped, err = kiotviet.MergeCustomerFile(r, &merged, merge); return }); err != nil {
				return fail("%v", err)
			}
			// Số sai dạng: bỏ số, giữ khách (đặc tả 011 quyết định 11).
			var err error
			if noPhone, err = kiotviet.ClearBadPhones(&merged, &cb); err != nil {
				return fail("%v", err)
			}
		}
	}
	if err := os.WriteFile(*report, rb.Bytes(), 0o644); err != nil {
		return fail("Ghi %s: %v", *report, err)
	}
	fmt.Fprintf(stdout, "Đã đọc %d hóa đơn: %d hoàn thành, %d đã hủy, %d hóa đơn sửa, %d HDO. Khách gộp: %d hóa đơn. "+
		"Đổi mã: %d dòng; mã đã xóa tạo lại: %d. Đơn đặc biệt đã xử: %d.\n",
		len(input.Invoices), rep.Done, rep.Cancelled, rep.Edited, rep.Offline, rep.Merged, rep.CodesChanged, rep.Recreated, rep.Special)
	if file == nil {
		fmt.Fprintf(stdout, "Còn %d chỗ chưa xử (trang Can xu của %s): chưa ra mẫu nhập.\n", len(rep.Problems), *report)
		return 3
	}
	if err := os.WriteFile(*out, ob.Bytes(), 0o644); err != nil {
		return fail("Ghi %s: %v", *out, err)
	}
	if *deleted != "" {
		if err := os.WriteFile(*deleted, db.Bytes(), 0o644); err != nil {
			return fail("Ghi %s: %v", *deleted, err)
		}
	}
	if *custOut != "" {
		if err := os.WriteFile(*custOut, cb.Bytes(), 0o644); err != nil {
			return fail("Ghi %s: %v", *custOut, err)
		}
		fmt.Fprintf(stdout, "File khách để nhập %s: bỏ %d khách gộp (nợ cộng vào khách được gộp vào).\n", *custOut, dropped)
		if len(noPhone) > 0 {
			fmt.Fprintf(stdout, "File khách để nhập: bỏ số sai dạng của %d khách (giữ khách): %s.\n", len(noPhone), strings.Join(noPhone, ", "))
		}
	}
	fmt.Fprintf(stdout, "Ra mẫu nhập %s: %d hóa đơn, %d phiếu chi, %d phiếu trả hàng, %d giá vốn đầu kỳ. Lưu ý: %d (xem %s).\n",
		*out, len(file.Orders), rep.Expenses, rep.Returns, rep.Costs, len(rep.Warnings), *report)
	return 0
}
