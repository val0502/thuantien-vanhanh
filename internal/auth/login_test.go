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
	u, err := auth.CreateUser(context.Background(), tx, "thungan", pass, auth.RoleCashier)
	if err != nil {
		t.Fatal(err)
	}
	return tx, u
}

var t0 = time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

// login đăng nhập từ một máy lạ (không có mã máy).
func login(tx pgx.Tx, user, pw, ip string, at time.Time) error {
	return loginDev(tx, user, pw, ip, "", at)
}

func loginDev(tx pgx.Tx, user, pw, ip, device string, at time.Time) error {
	_, _, err := auth.Login(context.Background(), tx, auth.Attempt{Username: user, Password: pw, IP: ip, Device: device, At: at})
	return err
}

// Tiêu chí 6.1 (sửa 13/12/2026): khóa cặp tên + địa chỉ.
func TestUS6_AC1_Khoa5LanSai(t *testing.T) {
	tx, _ := loginEnv(t)
	for i := 0; i < 5; i++ {
		if err := login(tx, "thungan", "sai", "10.0.0.1", t0.Add(time.Duration(i)*time.Minute)); !errors.Is(err, auth.ErrBadLogin) {
			t.Fatalf("lần sai %d: %v", i+1, err)
		}
	}
	err := login(tx, "THUNGAN", pass, "10.0.0.1", t0.Add(5*time.Minute))
	if !errors.Is(err, auth.ErrLocked) || !strings.Contains(err.Error(), "Đăng nhập tạm khóa, thử lại sau.") || strings.Contains(err.Error(), "15") {
		t.Fatalf("lần 6 gõ đúng phải bị khóa: %v", err)
	}
	// Khóa 15 phút tính từ lần sai thứ 5 (phút 4): phút 18 còn khóa, phút 19 vào được.
	if err := login(tx, "thungan", pass, "10.0.0.1", t0.Add(18*time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("phút 18: %v", err)
	}
	if err := login(tx, "thungan", pass, "10.0.0.1", t0.Add(19*time.Minute)); err != nil {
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

// Tiêu chí 6.2 (sửa 13/12/2026): khóa đúng cặp tên + địa chỉ; không khóa tên ở nơi khác, không khóa
// cả địa chỉ.
func TestUS6_AC2_KhoaChiDungTenVaDiaChi(t *testing.T) {
	tx, _ := loginEnv(t)
	if _, err := auth.CreateUser(context.Background(), tx, "chu", "mat-khau-cua-chu", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		login(tx, "thungan", "sai", "203.0.113.9", t0.Add(time.Duration(i)*time.Second))
	}
	if err := login(tx, "thungan", pass, "203.0.113.9", t0.Add(time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("cặp đang khóa: %v", err)
	}
	if err := login(tx, "thungan", pass, "10.0.0.5", t0.Add(time.Minute)); err != nil {
		t.Fatalf("cùng tên, địa chỉ khác vẫn vào được: %v", err)
	}
	if err := login(tx, "chu", "mat-khau-cua-chu", "203.0.113.9", t0.Add(time.Minute)); err != nil {
		t.Fatalf("tên khác, cùng địa chỉ vẫn vào được: %v", err)
	}
	// Đổi tên liên tục từ một địa chỉ: không khóa cả địa chỉ.
	for i := 0; i < 30; i++ {
		login(tx, fmt.Sprintf("ten%d", i), "sai", "198.51.100.7", t0.Add(2*time.Minute))
	}
	if err := login(tx, "chu", "mat-khau-cua-chu", "198.51.100.7", t0.Add(3*time.Minute)); err != nil {
		t.Fatalf("không khóa cả địa chỉ: %v", err)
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
	if got["ok"] != 1 || got["bad_password"] != 5 || got["locked_user"] != 1 {
		t.Fatalf("kết quả: %v", got)
	}
	var n int
	if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM login_events WHERE username ~ 'mat-khau'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("mật khẩu lọt vào nhật ký: %d %v", n, err)
	}
}

// Tiêu chí 6.9: tài khoản bị gõ sai 10 lần trong 1 giờ từ nhiều địa chỉ thì máy lạ bị chặn 1 giờ, máy
// quen vẫn vào.
func TestUS6_AC9_ChanMayLa(t *testing.T) {
	tx, _ := loginEnv(t)
	if err := loginDev(tx, "thungan", pass, "10.0.0.1", "may-quay", t0.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ { // mỗi lần một địa chỉ (VPN), mỗi cặp chỉ 1 lần sai
		login(tx, "thungan", "sai", fmt.Sprintf("198.51.100.%d", i), t0.Add(time.Duration(i)*5*time.Minute))
	}
	last := t0.Add(45 * time.Minute)
	if err := login(tx, "thungan", pass, "192.0.2.50", last.Add(time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("máy lạ phải bị chặn: %v", err)
	}
	if err := loginDev(tx, "thungan", pass, "192.0.2.50", "may-la", last.Add(time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("mã máy chưa từng đăng nhập đúng cũng là máy lạ: %v", err)
	}
	if err := loginDev(tx, "thungan", pass, "10.0.0.1", "may-quay", last.Add(2*time.Minute)); err != nil {
		t.Fatalf("máy quen vẫn vào được: %v", err)
	}
	// Lần đúng của máy quen không làm hết chặn: máy lạ vẫn bị tới lần sai thứ 10 + 1 giờ.
	if err := login(tx, "thungan", pass, "192.0.2.50", last.Add(59*time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("còn trong 1 giờ: %v", err)
	}
	if err := login(tx, "thungan", pass, "192.0.2.50", last.Add(time.Hour)); err != nil {
		t.Fatalf("hết 1 giờ: %v", err)
	}
}

// 9 lần sai trong 1 giờ thì chưa chặn máy lạ.
func TestUS6_AC9_ChinLanChuaChan(t *testing.T) {
	tx, _ := loginEnv(t)
	for i := 0; i < 9; i++ {
		login(tx, "thungan", "sai", fmt.Sprintf("198.51.100.%d", i), t0.Add(time.Duration(i)*time.Minute))
	}
	if err := login(tx, "thungan", pass, "192.0.2.50", t0.Add(10*time.Minute)); err != nil {
		t.Fatalf("9 lần chưa chặn: %v", err)
	}
}

// Tiêu chí 6.10: máy quen theo từng tài khoản, 1 năm từ lần đúng gần nhất; đổi mật khẩu, khóa tài
// khoản thì bỏ máy quen.
func TestUS6_AC10_MayQuen(t *testing.T) {
	tx, _ := loginEnv(t)
	ctx := context.Background()
	if _, err := auth.CreateUser(ctx, tx, "chu", "mat-khau-cua-chu", auth.RoleDirector); err != nil {
		t.Fatal(err)
	}
	attack := func(user string, at time.Time) {
		for i := 0; i < 10; i++ {
			login(tx, user, "sai", fmt.Sprintf("198.51.100.%d", i), at.Add(time.Duration(i)*time.Second))
		}
	}
	loginDev(tx, "thungan", pass, "10.0.0.1", "may-quay", t0)
	attack("chu", t0)
	if err := loginDev(tx, "chu", "mat-khau-cua-chu", "10.0.0.1", "may-quay", t0.Add(time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("máy quen của thungan không là máy quen của chu: %v", err)
	}
	// Quá 1 năm kể từ lần đúng gần nhất: thành máy lạ.
	later := t0.Add(366 * 24 * time.Hour)
	attack("thungan", later)
	if err := loginDev(tx, "thungan", pass, "10.0.0.1", "may-quay", later.Add(time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("quá 1 năm phải là máy lạ: %v", err)
	}
	// Đổi mật khẩu: bỏ máy quen.
	t1 := later.Add(2 * time.Hour)
	if err := loginDev(tx, "thungan", pass, "10.0.0.1", "may-quay", t1); err != nil {
		t.Fatal(err)
	}
	if err := auth.SetPassword(ctx, tx, "thungan", "mat-khau-moi-2026"); err != nil {
		t.Fatal(err)
	}
	attack("thungan", t1.Add(time.Minute))
	if err := loginDev(tx, "thungan", "mat-khau-moi-2026", "10.0.0.1", "may-quay", t1.Add(2*time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("đổi mật khẩu phải bỏ máy quen: %v", err)
	}
	// Khóa tài khoản: bỏ máy quen.
	t2 := t1.Add(3 * time.Hour)
	loginDev(tx, "thungan", "mat-khau-moi-2026", "10.0.0.1", "may-quay", t2)
	auth.SetActive(ctx, tx, "thungan", false)
	auth.SetActive(ctx, tx, "thungan", true)
	attack("thungan", t2.Add(time.Minute))
	if err := loginDev(tx, "thungan", "mat-khau-moi-2026", "10.0.0.1", "may-quay", t2.Add(2*time.Minute)); !errors.Is(err, auth.ErrLocked) {
		t.Fatalf("khóa tài khoản phải bỏ máy quen: %v", err)
	}
}

// Tiêu chí 6.11.
func TestUS6_AC11_NhatKyChanMayLa(t *testing.T) {
	tx, _ := loginEnv(t)
	for i := 0; i < 10; i++ {
		login(tx, "thungan", "sai", fmt.Sprintf("198.51.100.%d", i), t0)
	}
	login(tx, "thungan", pass, "192.0.2.50", t0.Add(time.Minute))
	evs, err := auth.LoginEvents(context.Background(), tx, 1)
	if err != nil || len(evs) != 1 || evs[0].Result != auth.ResultLockedAccount {
		t.Fatalf("%v %+v", err, evs)
	}
}
