package web

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"thuantien/internal/images"
)

// withImage gắn một ảnh (đã cất vào kho của s) cho hàng code; trả khóa ảnh.
func withImage(t *testing.T, s *Server, code string) string {
	t.Helper()
	var buf bytes.Buffer
	png.Encode(&buf, image.NewGray(image.Rect(0, 0, 300, 200)))
	img, err := images.Process(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Images.Put(img); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := s.DB.Exec(ctx, `INSERT INTO images (key, width, height) VALUES ($1, $2, $3)`, img.Key, img.Width, img.Height); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO product_images (product_id, position, image_key, created_by)
		SELECT id, 1, $2, (SELECT id FROM users WHERE username = 'chu') FROM products WHERE code = $1`, code, img.Key); err != nil {
		t.Fatal(err)
	}
	return img.Key
}

// Tiêu chí 4.10 (phần xem): ảnh chỉ trả cho người đã đăng nhập, lưu đệm lâu ở trình duyệt.
func TestAnh_TraAnh(t *testing.T) {
	s, _, staff := newTestServer(t)
	s.Images = &images.Store{Dir: t.TempDir()}
	loadSmall(t, s)
	key := withImage(t, s, "SH-2X4-12")

	for _, size := range []string{"s", "l"} {
		rec := staff.do("GET", "/images/"+key+"/"+size+".jpg", nil)
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/jpeg" || rec.Body.Len() == 0 {
			t.Fatalf("%s: %d %q", size, rec.Code, rec.Header().Get("Content-Type"))
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "private, max-age=31536000, immutable" {
			t.Errorf("Cache-Control %q", cc)
		}
	}
	anon := &client{t: t, srv: s}
	if rec := anon.do("GET", "/images/"+key+"/s.jpg", nil); rec.Code == http.StatusOK {
		t.Fatalf("chưa đăng nhập mà xem được ảnh: %d", rec.Code)
	}
	for _, p := range []string{"/images/" + key + "/x.jpg", "/images/" + key + "/s.png", "/images/abc/s.jpg",
		"/images/" + strings.Repeat("0", 64) + "/s.jpg", "/images/..%2F..%2Fgo.mod/s.jpg"} {
		if rec := staff.do("GET", p, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

// Tiêu chí 4.11: ô ảnh có kích thước đặt trước; hàng có ảnh có thẻ <img> trong ô, hàng không ảnh chỉ
// có ô (hình giữ chỗ là nền của ô).
func TestAnh_OAnhVaHinhGiuCho(t *testing.T) {
	s, _, staff := newTestServer(t)
	s.Images = &images.Store{Dir: t.TempDir()}
	loadSmall(t, s)
	key := withImage(t, s, "SH-2X4-12")

	_, body := get(staff, "/products", nil, "HX-Request", "true")
	small := fmt.Sprintf(`<span class="img-box"><img src="/images/%s/s.jpg"`, key)
	if !strings.Contains(body, small) {
		t.Fatalf("dòng có ảnh thiếu %s:\n%s", small, body)
	}
	if strings.Count(body, `class="img-box"`) != 3 || strings.Count(body, "<img") != 1 {
		t.Fatalf("3 hàng thì 3 ô ảnh, 1 ảnh: %s", body)
	}
	_, body = get(staff, fmt.Sprintf("/products/%d/row", productID(t, s, "SH-2X4-12")), nil, "HX-Request", "true")
	if !strings.Contains(body, fmt.Sprintf(`<span class="img-box big"><img src="/images/%s/l.jpg"`, key)) {
		t.Fatalf("chi tiết thiếu ảnh lớn: %s", body)
	}
	_, body = get(staff, fmt.Sprintf("/products/%d/row", productID(t, s, "TON-HS-PHANG-4D")), nil, "HX-Request", "true")
	if !strings.Contains(body, `<span class="img-box big"></span>`) {
		t.Fatalf("hàng không ảnh: ô ảnh rỗng (hình giữ chỗ): %s", body)
	}
	if code, css := get(staff, "/static/style.css", nil); code != http.StatusOK || !strings.Contains(css, "no-image.svg") {
		t.Fatal("ô ảnh phải có nền hình giữ chỗ")
	}
	if code, svg := get(staff, "/static/no-image.svg", nil); code != http.StatusOK || !strings.Contains(svg, "<svg") {
		t.Fatal("thiếu hình giữ chỗ")
	}
}
