package auth_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"thuantien/internal/auth"
	"thuantien/internal/testkit"
)

const pass = "mat-khau-dai-du"

func loginEnv(t *testing.T) (pgx.Tx, *auth.User) {
	t.Helper()
	tx := testkit.Tx(t)
	u, err := auth.CreateUser(context.Background(), tx, "thungan", pass, auth.RoleStaff)
	if err != nil {
		t.Fatal(err)
	}
	return tx, u
}

var t0 = time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

func login(tx pgx.Tx, user, pw, ip string, at time.Time) error {
	_, _, err := auth.Login(context.Background(), tx, user, pw, ip, at)
	return err
}

// Tiêu chí 6.1.
func TestUS6_AC1_Khoa5LanSai(t *testing.T) {
	tx, _ := loginEnv(t)
	for i := 0; i < 5; i++ {
		if err := login(tx, "thungan", "sai", "10.0.0.1", t0.Add(time.Duration(i)*time.Minute)); !errors.Is(err, auth.ErrBadLogin) {
			t.Fatalf("lần sai %d: %v", i+1, err)
		}
	}
	err := login(tx, "THUNGAN", pass, "10.0.0.2", t0.Add(5*time.Minute))
	if !errors.Is(err, auth.ErrLocked) || !strings.Contains(err.Error(), "thử lại sau 15 phút") {
		t.Fatalf("lần 6 gõ đúng phải bị khóa: %v", err)
	}
	// Khóa 15 phút tính từ lần sai thứ 5 (phút 4): phút 18 còn khóa, phút 19 vào được.
	if err := login(tx, "thungan", pass, "10.0.0.2", t0.Add(18*time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("phút 18: %v", err)
	}
	if err := login(tx, "thungan", pass, "10.0.0.2", t0.Add(19*time.Minute)); err != nil {
		t.Fatalf("hết khóa: %v", err)
	}
	// Tên không có: cùng lời báo khóa.
	for i := 0; i < 5; i++ {
		login(tx, "khong_co", "sai", "10.0.0.3", t0.Add(time.Duration(i)*time.Second))
	}
	err2 := login(tx, "khong_co", "sai", "10.0.0.3", t0.Add(time.Minute))
	if !errors.Is(err2, auth.ErrLocked) || err2.Error() != err.Error() {
		t.Fatalf("tên không có phải cùng lời báo: %v / %v", err2, err)
	}
}

// 5 lần sai cách nhau quá 15 phút thì không khóa.
func TestUS6_AC1_SaiRaiRacKhongKhoa(t *testing.T) {
	tx2, _ := loginEnv(t)
	for i := 0; i < 5; i++ {
		login(tx2, "thungan", "sai", "10.0.0.1", t0.Add(time.Duration(i)*5*time.Minute))
	}
	if err := login(tx2, "thungan", pass, "10.0.0.1", t0.Add(21*time.Minute)); err != nil {
		t.Fatalf("sai rải rác không khóa: %v", err)
	}
}

// Tiêu chí 6.2.
func TestUS6_AC2_KhoaDiaChi20Lan(t *testing.T) {
	tx, _ := loginEnv(t)
	for i := 0; i < 20; i++ {
		login(tx, fmt.Sprintf("ten%d", i), "sai", "203.0.113.9", t0.Add(time.Duration(i)*10*time.Second))
	}
	if err := login(tx, "thungan", pass, "203.0.113.9", t0.Add(5*time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("địa chỉ sai 20 lần phải bị chặn: %v", err)
	}
	if err := login(tx, "thungan", pass, "10.0.0.5", t0.Add(5*time.Minute)); err != nil {
		t.Fatalf("địa chỉ khác vẫn vào được: %v", err)
	}
}

// Tiêu chí 6.3: đúng thì đếm lần sai về 0.
func TestUS6_AC3_DungThiDemVe0(t *testing.T) {
	tx, _ := loginEnv(t)
	for i := 0; i < 4; i++ {
		login(tx, "thungan", "sai", "10.0.0.1", t0.Add(time.Duration(i)*time.Second))
	}
	if err := login(tx, "thungan", pass, "10.0.0.1", t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		login(tx, "thungan", "sai", "10.0.0.1", t0.Add(2*time.Minute+time.Duration(i)*time.Second))
	}
	if err := login(tx, "thungan", pass, "10.0.0.1", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("4 + 4 lần sai cách nhau một lần đúng không được khóa: %v", err)
	}
}

// Tiêu chí 6.6.
func TestUS6_AC6_NhatKyDangNhap(t *testing.T) {
	tx, u := loginEnv(t)
	login(tx, "thungan", pass, "10.0.0.1", t0)
	for i := 0; i < 5; i++ {
		login(tx, "Thungan", "mat-khau-sai-"+fmt.Sprint(i), "10.0.0.1", t0.Add(time.Minute))
	}
	login(tx, "thungan", pass, "10.0.0.1", t0.Add(2*time.Minute))
	for i := 0; i < 20; i++ {
		login(tx, fmt.Sprintf("x%d", i), "sai", "10.9.9.9", t0)
	}
	login(tx, "y", "sai", "10.9.9.9", t0)
	evs, err := auth.LoginEvents(context.Background(), tx, 1000)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, e := range evs {
		if strings.HasPrefix(e.Username, "dong_thoi_") {
			continue // dòng đã commit của TestLogin_CungLucKhongVuotGioiHan (chạy trên pool, không rollback)
		}
		got[e.Result]++
		if strings.Contains(e.Username, "mat-khau") || strings.Contains(e.Username, pass) {
			t.Fatal("nhật ký không được có mật khẩu")
		}
		if e.Username == "thungan" && (e.UserID == nil || *e.UserID != u.ID || e.IP != "10.0.0.1") {
			t.Errorf("sự kiện %+v", e)
		}
	}
	if got["ok"] != 1 || got["bad_password"] != 25 || got["locked_user"] != 1 || got["locked_ip"] != 1 {
		t.Fatalf("kết quả: %v", got)
	}
	var n int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM login_events WHERE username ~ 'mat-khau'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("mật khẩu lọt vào nhật ký: %d %v", n, err)
	}
}
