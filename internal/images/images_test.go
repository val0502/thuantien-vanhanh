package images

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, x*h/w, color.RGBA{200, 30, 30, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// webp1x1 là ảnh WebP 1×1 điểm (thư viện Go chỉ đọc WebP, không ghi được).
var webp1x1, _ = base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")

func size(t *testing.T, b []byte) (int, int) {
	t.Helper()
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || format != "jpeg" {
		t.Fatalf("bản thu nhỏ phải là JPEG: %q %v", format, err)
	}
	return cfg.Width, cfg.Height
}

// FR-038: nhận JPEG, PNG, WebP; ra 2 cỡ JPEG (s cạnh dài 200, l cạnh dài tối đa 1200, không phóng to).
func TestProcess(t *testing.T) {
	img, err := Process(pngBytes(t, 3000, 1500))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := size(t, img.Small); w != 200 || h != 100 {
		t.Errorf("s: %dx%d", w, h)
	}
	if w, h := size(t, img.Large); w != 1200 || h != 600 || img.Width != 1200 || img.Height != 600 {
		t.Errorf("l: %dx%d (%dx%d)", w, h, img.Width, img.Height)
	}
	if !ValidKey(img.Key) {
		t.Errorf("khóa %q", img.Key)
	}

	// Ảnh đứng, nhỏ hơn 1200: bản lớn giữ nguyên cỡ.
	img, err = Process(jpegBytes(t, 300, 600))
	if err != nil {
		t.Fatal(err)
	}
	if w, h := size(t, img.Small); w != 100 || h != 200 {
		t.Errorf("s ảnh đứng: %dx%d", w, h)
	}
	if w, h := size(t, img.Large); w != 300 || h != 600 {
		t.Errorf("l không được phóng to: %dx%d", w, h)
	}

	// Ảnh nhỏ hơn cả bản s: không phóng to.
	img, err = Process(webp1x1)
	if err != nil {
		t.Fatalf("WebP: %v", err)
	}
	if w, h := size(t, img.Small); w != 1 || h != 1 {
		t.Errorf("WebP s: %dx%d", w, h)
	}
}

// Cùng nội dung thì cùng khóa (ảnh trùng chỉ lưu một lần); khác nội dung khác khóa.
func TestProcess_KhoaTheoNoiDung(t *testing.T) {
	a, _ := Process(pngBytes(t, 50, 50))
	b, _ := Process(pngBytes(t, 50, 50))
	c, _ := Process(pngBytes(t, 51, 50))
	if a.Key != b.Key || a.Key == c.Key {
		t.Fatalf("%s %s %s", a.Key, b.Key, c.Key)
	}
}

func TestProcess_TuChoi(t *testing.T) {
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	for name, data := range map[string][]byte{
		"chữ đổi đuôi .jpg": []byte("đây không phải ảnh"),
		"GIF":               gif,
		"rỗng":              nil,
	} {
		if _, err := Process(data); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: %v", name, err)
		}
	}
	big := append(pngBytes(t, 10, 10), make([]byte, MaxBytes)...)
	if _, err := Process(big); !errors.Is(err, ErrTooBig) {
		t.Errorf("quá 10 MB: %v", err)
	}
	// Lời báo bằng tiếng Việt, người dùng đọc được.
	if !strings.Contains(ErrFormat.Error(), "JPEG, PNG") || !strings.Contains(ErrTooBig.Error(), "10 MB") {
		t.Errorf("lời báo: %q %q", ErrFormat, ErrTooBig)
	}
}

func TestStore(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	img, err := Process(pngBytes(t, 400, 400))
	if err != nil {
		t.Fatal(err)
	}
	if st.Has(img.Key) {
		t.Fatal("kho trống mà đã có")
	}
	if err := st.Put(img); err != nil {
		t.Fatal(err)
	}
	if err := st.Put(img); err != nil { // ghi lại cùng ảnh: không lỗi
		t.Fatal(err)
	}
	if !st.Has(img.Key) {
		t.Fatal("ghi xong phải có")
	}
	for size, want := range map[string][]byte{"s": img.Small, "l": img.Large} {
		f, err := st.Open(img.Key, size)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		buf.ReadFrom(f)
		f.Close()
		if !bytes.Equal(buf.Bytes(), want) {
			t.Errorf("%s đọc lại khác", size)
		}
	}
	for _, bad := range [][2]string{{img.Key, "x"}, {"../../etc", "s"}, {strings.Repeat("0", 64), "s"}} {
		if _, err := st.Open(bad[0], bad[1]); err == nil {
			t.Errorf("Open(%q, %q) phải lỗi", bad[0], bad[1])
		}
	}
	// Không để lại tệp tạm.
	entries, _ := os.ReadDir(filepath.Join(st.Dir, img.Key))
	if len(entries) != 2 {
		t.Errorf("thư mục ảnh có %d tệp", len(entries))
	}
}

func TestHTTPFetcher(t *testing.T) {
	ok := pngBytes(t, 20, 20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.png":
			w.Write(ok)
		case "/cham":
			time.Sleep(300 * time.Millisecond)
			w.Write(ok)
		case "/to":
			w.Write(make([]byte, MaxBytes+1))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	f := &HTTPFetcher{Timeout: 100 * time.Millisecond, AllowPrivate: true} // httptest chạy trong máy
	ctx := context.Background()
	if b, err := f.Fetch(ctx, srv.URL+"/ok.png"); err != nil || !bytes.Equal(b, ok) {
		t.Fatalf("tải được: %v", err)
	}
	for path, want := range map[string]string{"/khong-co": "404", "/cham": "hết thời gian", "/to": "10 MB"} {
		_, err := f.Fetch(ctx, srv.URL+path)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v (muốn chứa %q)", path, err, want)
		}
	}
	if _, err := f.Fetch(ctx, "ftp://x/y.png"); err == nil {
		t.Error("chỉ nhận http, https")
	}
}

// Nhiều link cùng một ảnh được cất cùng lúc (nhập file tải 8 link một lúc): không lỗi.
func TestStore_GhiCungLuc(t *testing.T) {
	st := Store{Dir: t.TempDir()}
	img, err := Process(pngBytes(t, 300, 300))
	if err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		go func() { errs <- st.Put(img) }()
	}
	for i := 0; i < 16; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
}

// pngHeader là đầu file PNG khai cỡ w×h (chỉ đủ để đọc cỡ): kiểm chặn ảnh quá nhiều điểm ảnh mà không
// phải tạo ảnh thật.
func pngHeader(w, h uint32) []byte {
	ihdr := []byte{0, 0, 0, 0, 0, 0, 0, 0, 8, 2, 0, 0, 0}
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	binary.Write(&b, binary.BigEndian, uint32(len(ihdr)))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

// Review ảnh: ảnh quá 25 triệu điểm ảnh bị từ chối (giải ra tốn quá nhiều bộ nhớ trên Cloud Run).
func TestProcess_QuaNhieuDiemAnh(t *testing.T) {
	if _, err := Process(pngHeader(6000, 5000)); !errors.Is(err, ErrPixels) {
		t.Fatalf("30 triệu điểm ảnh: %v", err)
	}
}

// Review ảnh: không tải từ địa chỉ trong máy, mạng nội bộ (chặn dò mạng nội bộ qua link ảnh).
func TestHTTPFetcher_ChanMangNoiBo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("x")) }))
	defer srv.Close()
	f := &HTTPFetcher{}
	_, err := f.Fetch(context.Background(), srv.URL+"/a.png")
	if err == nil || !strings.Contains(err.Error(), "không được tải") {
		t.Fatalf("địa chỉ trong máy: %v", err)
	}
}
