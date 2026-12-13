package auth_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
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
	if _, err := auth.CreateUser(ctx, pool, name, pass, auth.RoleStaff); err != nil {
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
