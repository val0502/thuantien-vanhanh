// Lệnh chính của hệ thống Thuận Tiến.
//
//	thuantien serve [-addr :8080]     chạy web (Cloud Run đặt biến PORT)
//	thuantien migrate                 chạy migration cơ sở dữ liệu
//	thuantien user add -username U [-role "Giám đốc"]   tạo tài khoản (mật khẩu hỏi khi chạy)
//	thuantien user passwd -username U                 đổi mật khẩu (đăng xuất mọi máy của U)
//	thuantien user disable|enable -username U         khóa / mở khóa tài khoản (đăng xuất mọi máy)
//
// Cấu hình đọc từ biến môi trường hoặc file .env (DATABASE_URL, COOKIE_SECURE=1 khi chạy HTTPS,
// TRUST_PROXY=1 khi chạy sau proxy như Cloud Run).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"thuantien/internal/applog"
	"thuantien/internal/auth"
	"thuantien/internal/config"
	"thuantien/internal/bankacct"
	"thuantien/internal/db"
	"thuantien/internal/images"
	"thuantien/internal/web"
)

func usage() {
	fmt.Fprintln(os.Stderr, `Cách dùng:
  thuantien serve [-addr :8080]
  thuantien migrate
  thuantien user add -username <tên> [-role "<tên vai trò>"]   (mặc định Giám đốc)
  thuantien user passwd -username <tên>
  thuantien user disable|enable -username <tên>
  thuantien reports rebuild [-check]   (tính lại số liệu báo cáo từ chứng từ; -check: chỉ báo chỗ lệch)`)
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
		if len(os.Args) < 3 {
			usage()
		}
		switch os.Args[2] {
		case "add":
			userAdd(ctx, url, os.Args[3:])
		case "passwd", "disable", "enable":
			userChange(ctx, url, os.Args[2], os.Args[3:])
		default:
			usage()
		}
	case "reports":
		if len(os.Args) < 3 || os.Args[2] != "rebuild" {
			usage()
		}
		os.Exit(reportsRebuild(ctx, url, os.Args[3:], os.Stdout))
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
	logger, closeLog, err := applog.New(applog.Options{Dir: logDir()})
	if err != nil {
		log.Fatal(err)
	}
	defer closeLog.Close()
	slog.SetDefault(logger) // log.Printf của các gói khác cũng vào log vận hành
	if err := db.Migrate(ctx, url); err != nil {
		log.Fatal(err)
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	// Thiết lập tài khoản ngân hàng cũ (bank.*) thành tài khoản đầu tiên, một lần (specs/009-so-quy T11).
	if added, err := bankacct.ImportLegacy(ctx, pool); err != nil {
		log.Fatal(err)
	} else if added {
		log.Print("Đã chuyển tài khoản ngân hàng trong thiết lập cũ thành tài khoản mặc định")
	}
	s, err := web.New(pool)
	if err != nil {
		log.Fatal(err)
	}
	s.SecureCookie = os.Getenv("COOKIE_SECURE") == "1"
	s.TrustProxy = os.Getenv("TRUST_PROXY") == "1"
	s.Log = logger
	s.Images = &images.Store{Dir: imageDir()}
	s.Fetcher = &images.HTTPFetcher{}
	demo, err := demoMenu(os.Getenv("UI_DEMO_MENU"), os.Getenv("COOKIE_SECURE"))
	if err != nil {
		log.Fatal(err)
	}
	if demo {
		s.EnableDemoMenu()
		log.Print("Chế độ thử menu: menu có trang ảo /demo/…")
	}
	go runEvery(ctx, time.Hour, purgeDrafts(pool, logger)) // nháp hết hạn (FR-075)
	srv := &http.Server{Addr: *addr, Handler: s, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Đang chạy ở %s", listenURL(*addr))
	log.Fatal(srv.ListenAndServe())
}

func userAdd(ctx context.Context, url string, args []string) {
	fs := flag.NewFlagSet("user add", flag.ExitOnError)
	username := fs.String("username", "", "tên đăng nhập")
	role := fs.String("role", string(auth.RoleDirector), "tên vai trò (Giám đốc, Quản lý, Thu ngân, Thủ kho, Quản trị hệ thống…)")
	_ = fs.Parse(args)
	if *username == "" {
		usage()
	}
	password := readPassword(*username)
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

// readPassword hỏi mật khẩu (chữ hiện trên màn hình) và kiểm luật FR-032 trước khi nối cơ sở dữ liệu.
func readPassword(username string) string {
	fmt.Printf("Mật khẩu cho %s (ít nhất %d ký tự, không trùng tên, không dễ đoán; chữ hiện trên màn hình, gõ xong nhấn Enter): ",
		username, auth.MinPasswordLen)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		log.Fatal("không đọc được mật khẩu")
	}
	password := strings.TrimRight(line, "\r\n")
	if err := auth.CheckPassword(username, password); err != nil {
		log.Fatal(err)
	}
	return password
}

// userChange đổi mật khẩu, khóa hoặc mở khóa một tài khoản (FR-034); cả ba đều hủy mọi phiên của nó.
func userChange(ctx context.Context, url, cmd string, args []string) {
	fs := flag.NewFlagSet("user "+cmd, flag.ExitOnError)
	username := fs.String("username", "", "tên đăng nhập")
	_ = fs.Parse(args)
	if *username == "" {
		usage()
	}
	var password string
	if cmd == "passwd" {
		password = readPassword(*username)
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	switch cmd {
	case "passwd":
		err = auth.SetPassword(ctx, pool, *username, password)
	case "disable":
		err = auth.SetActive(ctx, pool, *username, false)
	case "enable":
		err = auth.SetActive(ctx, pool, *username, true)
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Xong: %s %s. Mọi máy đang đăng nhập bằng tài khoản này đã bị đăng xuất.\n", cmd, *username)
}

// listenURL là địa chỉ mở trình duyệt cho địa chỉ nghe addr (":8080", "127.0.0.1:8080").
func listenURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// imageDir là thư mục kho ảnh hàng từ IMAGE_DIR (FR-038), trống thì "images".
func imageDir() string {
	if d := os.Getenv("IMAGE_DIR"); d != "" {
		return d
	}
	return "images"
}

// logDir là thư mục log vận hành từ LOG_DIR (FR-037): trống thì "logs", "-" thì chỉ ra màn hình.
func logDir() string {
	switch d := os.Getenv("LOG_DIR"); d {
	case "":
		return "logs"
	case "-":
		return ""
	default:
		return d
	}
}

// demoMenu cho biết có bật chế độ thử menu không (UI_DEMO_MENU=1, docs/tai-lieu-chot/giao-dien.md). Chỉ
// máy phát triển: chạy qua HTTPS (COOKIE_SECURE=1: staging, chạy thật) mà bật thì báo lỗi.
func demoMenu(demo, secure string) (bool, error) {
	if demo != "1" {
		return false, nil
	}
	if secure == "1" {
		return false, errors.New("UI_DEMO_MENU chỉ dùng trên máy phát triển: bỏ UI_DEMO_MENU khi COOKIE_SECURE=1")
	}
	return true, nil
}
