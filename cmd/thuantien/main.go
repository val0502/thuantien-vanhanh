// Lệnh chính của hệ thống Thuận Tiến.
//
//	thuantien serve [-addr :8080]     chạy web (Cloud Run đặt biến PORT)
//	thuantien migrate                 chạy migration cơ sở dữ liệu
//	thuantien user add -username U -role owner|staff   tạo tài khoản (mật khẩu hỏi khi chạy)
//
// Cấu hình đọc từ biến môi trường hoặc file .env (DATABASE_URL, COOKIE_SECURE=1 khi chạy HTTPS).
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"thuantien/internal/auth"
	"thuantien/internal/config"
	"thuantien/internal/db"
	"thuantien/internal/web"
)

func usage() {
	fmt.Fprintln(os.Stderr, `Cách dùng:
  thuantien serve [-addr :8080]
  thuantien migrate
  thuantien user add -username <tên> -role owner|staff`)
	os.Exit(2)
}

func main() {
	if err := config.LoadDotEnv(".env"); err != nil {
		log.Fatalf("đọc .env: %v", err)
	}
	if len(os.Args) < 2 {
		usage()
	}
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		log.Fatal("thiếu DATABASE_URL (đặt trong .env, xem .env.example)")
	}
	switch os.Args[1] {
	case "migrate":
		if err := db.Migrate(ctx, url); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Đã chạy migration.")
	case "serve":
		serve(ctx, url, os.Args[2:])
	case "user":
		if len(os.Args) < 3 || os.Args[2] != "add" {
			usage()
		}
		userAdd(ctx, url, os.Args[3:])
	default:
		usage()
	}
}

func serve(ctx context.Context, url string, args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", "", "địa chỉ nghe, mặc định :$PORT hoặc :8080")
	_ = fs.Parse(args)
	if *addr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		*addr = ":" + port
	}
	if err := db.Migrate(ctx, url); err != nil {
		log.Fatal(err)
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	s, err := web.New(pool)
	if err != nil {
		log.Fatal(err)
	}
	s.SecureCookie = os.Getenv("COOKIE_SECURE") == "1"
	srv := &http.Server{Addr: *addr, Handler: s, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Đang chạy ở http://localhost%s", *addr)
	log.Fatal(srv.ListenAndServe())
}

func userAdd(ctx context.Context, url string, args []string) {
	fs := flag.NewFlagSet("user add", flag.ExitOnError)
	username := fs.String("username", "", "tên đăng nhập")
	role := fs.String("role", "staff", "owner (chủ) hoặc staff (nhân viên)")
	_ = fs.Parse(args)
	if *username == "" {
		usage()
	}
	fmt.Printf("Mật khẩu cho %s (ít nhất %d ký tự; chữ hiện trên màn hình, gõ xong nhấn Enter): ", *username, auth.MinPasswordLen)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		log.Fatal("không đọc được mật khẩu")
	}
	password := strings.TrimRight(line, "\r\n")
	pool, err := db.Open(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	u, err := auth.CreateUser(ctx, pool, *username, password, auth.Role(*role))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Đã tạo tài khoản %s (%s).\n", u.Username, u.Role)
}
