package web

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"thuantien/internal/catalog"
	"thuantien/internal/images"
)

type upFile struct {
	name string
	data []byte
}

// uploadMany gửi nhiều tệp một lần ở trường field, kèm các ô thường.
func (c *client) uploadMany(path, field string, files []upFile, vals url.Values, hdr ...string) *httptest.ResponseRecorder {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, vs := range vals {
		for _, v := range vs {
			mw.WriteField(k, v)
		}
	}
	for _, f := range files {
		fw, err := mw.CreateFormFile(field, f.name)
		if err != nil {
			c.t.Fatal(err)
		}
		fw.Write(f.data)
	}
	mw.Close()
	req := httptest.NewRequest("POST", path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	c.srv.ServeHTTP(rec, req)
	return rec
}

var imageFieldRe = regexp.MustCompile(`<input type="hidden" form="pform" name="image" value="([^"]+)">`)

// Tiêu chí 4.16: ảnh ở form thêm (tải nhiều tệp một lần, lưu thì gắn, lưu lỗi giữ), nhiều tệp ở form sửa,
// tệp sai báo lỗi mà tệp đúng vẫn nhận, tối đa 10 ảnh (FR-040).
func TestUS4_AC16_AnhKhiThem(t *testing.T) {
	s, owner, _ := newTestServer(t)
	s.Images = &images.Store{Dir: t.TempDir()}
	loadSmall(t, s)
	ctx := context.Background()

	_, body := get(owner, "/products/new", nil, hx...)
	if !strings.Contains(body, `hx-post="/products/new/images"`) || !strings.Contains(body, `name="image"`) || !strings.Contains(body, "multiple") {
		t.Fatalf("form thêm thiếu ô ảnh nhiều tệp: %s", body)
	}

	// Tải 2 ảnh và 1 tệp sai một lần: 2 ảnh nhận, tệp sai báo lỗi.
	files := []upFile{{"a.png", pngBytes(t, 30, 20)}, {"b.png", pngBytes(t, 40, 20)}, {"c.txt", []byte("không phải ảnh")}}
	rec := owner.uploadMany("/products/new/images", "image", files, nil, hx...)
	b := rec.Body.String()
	got := imageFieldRe.FindAllStringSubmatch(b, -1)
	if len(got) != 2 || !strings.Contains(b, "c.txt") || !strings.Contains(b, "không phải ảnh JPEG, PNG hoặc WebP") {
		t.Fatalf("tải nhiều tệp ở form thêm: %d %s", rec.Code, b)
	}
	keep := url.Values{"image": {got[0][1], got[1][1]}}
	// Bỏ một ảnh ở form thêm: còn ảnh kia.
	rec = owner.do("POST", "/products/new/images/remove?key="+strings.SplitN(got[0][1], ":", 2)[0], keep, hx...)
	if left := imageFieldRe.FindAllStringSubmatch(rec.Body.String(), -1); len(left) != 1 || left[0][1] != got[1][1] {
		t.Fatalf("bỏ ảnh ở form thêm: %s", rec.Body.String())
	}
	// Tải thêm ở form thêm: giữ các ảnh đã có.
	rec = owner.uploadMany("/products/new/images", "image", []upFile{{"d.png", pngBytes(t, 50, 20)}}, keep, hx...)
	if n := len(imageFieldRe.FindAllStringSubmatch(rec.Body.String(), -1)); n != 3 {
		t.Fatalf("tải thêm: %d ảnh, muốn 3", n)
	}

	// Review: lần tải không có tệp nào (lỗi) vẫn giữ các ảnh đã tải.
	rec = owner.uploadMany("/products/new/images", "image", nil, keep, hx...)
	if rec.Code != http.StatusUnprocessableEntity || len(imageFieldRe.FindAllStringSubmatch(rec.Body.String(), -1)) != 2 {
		t.Fatalf("tải không có tệp phải giữ 2 ảnh: %d %s", rec.Code, rec.Body.String())
	}

	// Lưu lỗi (trùng mã): ảnh vẫn giữ trong form.
	f := newProductForm("SH-2X4-12")
	f["image"] = keep["image"]
	rec = owner.do("POST", "/products", f, hx...)
	if rec.Code != http.StatusUnprocessableEntity || len(imageFieldRe.FindAllStringSubmatch(rec.Body.String(), -1)) != 2 {
		t.Fatalf("lưu lỗi phải giữ 2 ảnh: %d", rec.Code)
	}
	// Lưu được: hàng mới có 2 ảnh.
	f.Set("code", "SO-ANH-1")
	if rec := owner.do("POST", "/products", f, hx...); rec.Code != http.StatusOK {
		t.Fatalf("lưu: %d %s", rec.Code, rec.Body.String())
	}
	p, _ := catalog.GetProductByCode(ctx, s.DB, "SO-ANH-1")
	if p == nil || len(p.Images) != 2 || p.Images[0].Width == 0 {
		t.Fatalf("ảnh hàng mới: %+v", p)
	}
	// Khóa ảnh không có trong kho (gửi thẳng): lỗi ở ô ảnh, không ghi.
	f.Set("code", "SO-ANH-2")
	f["image"] = []string{strings.Repeat("a", 64) + ":10:10"}
	if rec := owner.do("POST", "/products", f, hx...); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "tải lại ảnh") {
		t.Fatalf("khóa ảnh lạ: %d %s", rec.Code, rec.Body.String())
	}

	// Form sửa: tải nhiều tệp một lần, tới 10 ảnh thì từ chối phần dư.
	id := productID(t, s, "SH-2X4-12")
	var many []upFile
	for i := 0; i < 9; i++ {
		many = append(many, upFile{fmt.Sprintf("%d.png", i), pngBytes(t, 20+i, 20)})
	}
	rec = owner.uploadMany(fmt.Sprintf("/products/%d/images", id), "image", many, nil, hx...)
	if p, _ := catalog.GetProduct(ctx, s.DB, id); rec.Code != http.StatusOK || len(p.Images) != 9 {
		t.Fatalf("sửa, 9 ảnh: %d %d", rec.Code, len(p.Images))
	}
	rec = owner.uploadMany(fmt.Sprintf("/products/%d/images", id), "image",
		[]upFile{{"x.png", pngBytes(t, 60, 20)}, {"y.png", pngBytes(t, 61, 20)}}, nil, hx...)
	if p, _ := catalog.GetProduct(ctx, s.DB, id); len(p.Images) != 10 || !strings.Contains(rec.Body.String(), "tối đa 10 ảnh") {
		t.Fatalf("quá 10 ảnh: %d ảnh, %s", len(p.Images), rec.Body.String())
	}
	// Form thêm cũng không nhận quá 10.
	var eleven []upFile
	for i := 0; i < 11; i++ {
		eleven = append(eleven, upFile{fmt.Sprintf("n%d.png", i), pngBytes(t, 70+i, 20)})
	}
	rec = owner.uploadMany("/products/new/images", "image", eleven, nil, hx...)
	if n := len(imageFieldRe.FindAllStringSubmatch(rec.Body.String(), -1)); n != 10 || !strings.Contains(rec.Body.String(), "tối đa 10 ảnh") {
		t.Fatalf("form thêm 11 ảnh: %d", n)
	}
}
