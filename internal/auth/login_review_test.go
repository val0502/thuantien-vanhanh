package auth_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

// Tên đăng nhập, địa chỉ gõ vào dài bao nhiêu thì nhật ký cũng chỉ giữ tối đa 64 ký tự.
func TestLogin_TenDaiBiCat(t *testing.T) {
	tx, _ := loginEnv(t)
	long := strings.Repeat("ă", 5000)
	login(tx, long, "sai", strings.Repeat("9", 5000), t0)
	evs, err := auth.LoginEvents(context.Background(), tx, 1)
	if err != nil || len(evs) != 1 {
		t.Fatal(err)
	}
	if utf8.RuneCountInString(evs[0].Username) > 64 || len(evs[0].IP) > 64 {
		t.Fatalf("tên %d ký tự, địa chỉ %d", utf8.RuneCountInString(evs[0].Username), len(evs[0].IP))
	}
}

// Tiêu chí 6.1 khi nhiều yêu cầu cùng lúc: không quá 5 lần thử mật khẩu lọt qua.
func TestLogin_CungLucKhongVuotGioiHan(t *testing.T) {
	pool := testkit.Pool(t)
	ctx := context.Background()
	b := make([]byte, 6)
	rand.Read(b)
	name := "dong_thoi_" + hex.EncodeToString(b)
	if _, err := auth.CreateUser(ctx, pool, name, pass, auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			auth.Login(ctx, pool, auth.Attempt{Username: name, Password: "sai-mat-khau", IP: "10.1.1." + hex.EncodeToString(b[:1]), At: t0})
		}()
	}
	wg.Wait()
	var bad int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM login_events WHERE username = $1 AND result = 'bad_password'`, name).Scan(&bad); err != nil {
		t.Fatal(err)
	}
	if bad != auth.UserMaxFails {
		t.Fatalf("muốn đúng %d lần thử mật khẩu, got %d", auth.UserMaxFails, bad)
	}
}

// Review lần 2: lần sai của máy quen trong lúc tài khoản bị chặn không kéo dài chặn.
func TestLogin_MayQuenSaiKhongKeoDaiChan(t *testing.T) {
	tx, _ := loginEnv(t)
	loginDev(tx, "thungan", pass, "10.0.0.1", "may-quay", t0.Add(-time.Hour))
	for i := 0; i < 10; i++ {
		login(tx, "thungan", "sai", fmt.Sprintf("198.51.100.%d", i), t0)
	}
	for i := 0; i < 4; i++ { // máy quen gõ sai trong lúc chặn (dưới 5 lần để khỏi khóa cặp)
		loginDev(tx, "thungan", "sai", "10.0.0.1", "may-quay", t0.Add(50*time.Minute))
	}
	if err := login(tx, "thungan", pass, "192.0.2.50", t0.Add(time.Hour)); err != nil {
		t.Fatalf("hết 1 giờ từ lần sai thứ 10 phải vào được: %v", err)
	}
}

// 10 lần sai rải quá 1 giờ thì không chặn máy lạ.
func TestLogin_MuoiLanQua1GioKhongChan(t *testing.T) {
	tx, _ := loginEnv(t)
	for i := 0; i < 10; i++ {
		login(tx, "thungan", "sai", fmt.Sprintf("198.51.100.%d", i), t0.Add(time.Duration(i)*7*time.Minute))
	}
	if err := login(tx, "thungan", pass, "192.0.2.50", t0.Add(64*time.Minute)); err != nil {
		t.Fatalf("lần 1 và lần 10 cách nhau 63 phút: %v", err)
	}
}

// Lớp 2 với tên không có và tên gõ khác hoa thường, khoảng trắng: cùng một bộ đếm, cùng lời báo.
func TestLogin_ChanMayLaTenKhongCoVaBienThe(t *testing.T) {
	tx, _ := loginEnv(t)
	for i := 0; i < 10; i++ {
		name := []string{"thungan", " THUNGAN ", "ThuNgan"}[i%3]
		login(tx, name, "sai", fmt.Sprintf("198.51.100.%d", i), t0)
		login(tx, "khong-co-ai", "sai", fmt.Sprintf("198.51.100.%d", i), t0)
	}
	if err := login(tx, "thungan", pass, "192.0.2.50", t0.Add(time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("biến thể tên phải cùng bộ đếm: %v", err)
	}
	if err := login(tx, "khong-co-ai", "x", "192.0.2.50", t0.Add(time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("tên không có cũng bị chặn như nhau: %v", err)
	}
}

// Tên có ký tự NUL hoặc UTF-8 hỏng: báo sai tên hoặc mật khẩu, không phải lỗi máy chủ.
func TestLogin_TenKyTuLa(t *testing.T) {
	tx, _ := loginEnv(t)
	for _, name := range []string{"thu\x00ngan", "thu\xffngan"} {
		if err := login(tx, name, "sai", "10.0.0.1", t0); !errors.Is(err, auth.ErrBadLogin) {
			t.Fatalf("%q: %v", name, err)
		}
	}
}

// Tên đăng nhập dài quá 64 ký tự không tạo được (bộ đếm, nhật ký chỉ giữ 64 ký tự).
func TestCreateUser_TenQuaDai(t *testing.T) {
	tx := testkit.Tx(t)
	if _, err := auth.CreateUser(context.Background(), tx, strings.Repeat("a", 65), pass, auth.RoleCashier); err == nil {
		t.Fatal("phải từ chối tên 65 ký tự")
	}
}

// Lớp 2 khi nhiều yêu cầu cùng lúc từ nhiều địa chỉ: đúng 10 lần thử mật khẩu lọt qua.
func TestLogin_CungLucNhieuDiaChi(t *testing.T) {
	pool := testkit.Pool(t)
	ctx := context.Background()
	b := make([]byte, 6)
	rand.Read(b)
	name := "dong_thoi_" + hex.EncodeToString(b)
	if _, err := auth.CreateUser(ctx, pool, name, pass, auth.RoleCashier); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			auth.Login(ctx, pool, auth.Attempt{Username: name, Password: "sai-mat-khau", IP: fmt.Sprintf("10.2.0.%d", i), At: t0})
		}(i)
	}
	wg.Wait()
	var bad int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM login_events WHERE username = $1 AND result = 'bad_password'`, name).Scan(&bad); err != nil {
		t.Fatal(err)
	}
	if bad != auth.AccountMaxFails {
		t.Fatalf("muốn đúng %d lần thử mật khẩu, got %d", auth.AccountMaxFails, bad)
	}
}
