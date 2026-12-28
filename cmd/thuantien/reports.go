package main

import (
	"context"
	"flag"
	"fmt"
	"io"

	"thuantien/internal/db"
	"thuantien/internal/reports"
)

// reportsRebuild: thuantien reports rebuild [-check] (specs/010-bao-cao T13, T015) [QT-03]. -check chỉ báo chỗ lệch
// giữa số đang giữ và số tính lại từ chứng từ (mã thoát 1 khi có lệch); không có -check thì tính lại toàn bộ.
func reportsRebuild(ctx context.Context, url string, args []string, out io.Writer) int {
	fs := flag.NewFlagSet("reports rebuild", flag.ContinueOnError)
	check := fs.Bool("check", false, "chỉ báo chỗ lệch, không sửa")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		fmt.Fprintln(out, "mở cơ sở dữ liệu:", err)
		return 1
	}
	defer pool.Close()
	diff, err := reports.Check(ctx, pool)
	if err != nil {
		fmt.Fprintln(out, "so số liệu báo cáo:", err)
		return 1
	}
	if *check {
		if len(diff) == 0 {
			fmt.Fprintln(out, "Số liệu báo cáo khớp chứng từ.")
			return 0
		}
		fmt.Fprintf(out, "Lệch %d chỗ:\n", len(diff))
		for _, d := range diff {
			fmt.Fprintln(out, " ", d)
		}
		return 1
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	defer tx.Rollback(ctx)
	if err := reports.Rebuild(ctx, tx); err != nil {
		fmt.Fprintln(out, "tính lại:", err)
		return 1
	}
	if err := tx.Commit(ctx); err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	fmt.Fprintf(out, "Đã tính lại số liệu báo cáo (%d chỗ lệch đã sửa).\n", len(diff))
	return 0
}
