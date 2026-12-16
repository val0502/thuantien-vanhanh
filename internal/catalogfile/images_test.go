package catalogfile_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/images"
)

// fakeFetcher trả ảnh tự tạo theo link; link có chữ "hong" thì lỗi. Đếm số lần tải từng link.
type fakeFetcher struct {
	mu    sync.Mutex
	calls map[string]int
}

func (f *fakeFetcher) Fetch(_ context.Context, link string) ([]byte, error) {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]int{}
	}
	f.calls[link]++
	f.mu.Unlock()
	if strings.Contains(link, "hong") {
		return nil, errors.New("máy chủ trả 404")
	}
	// Ảnh theo tên file (bỏ phần "-copy"): a.jpg và a-copy.jpg cùng nội dung.
	name := link[strings.LastIndex(link, "/")+1:]
	name = strings.Replace(name, "-copy", "", 1)
	img := image.NewRGBA(image.Rect(0, 0, 40+len(name), 30))
	img.Set(int(name[0])%40, 1, color.RGBA{1, 2, 3, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes(), nil
}

func (f *fakeFetcher) total() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		n += c
	}
	return n
}

func imageFile() *catalogfile.File {
	row := func(code string, urls ...string) catalogfile.ProductRow {
		return catalogfile.ProductRow{Code: code, Name: "Hàng " + code, CategoryPath: "GẠCH", BaseUnit: "m2", Active: true, ImageURLs: urls}
	}
	return &catalogfile.File{Products: []catalogfile.ProductRow{
		row("A", "https://kv.example/a.jpg"),
		row("B", "https://kv.example/b.jpg", "https://kv.example/hong.jpg"),
		row("C", "https://kv.example/a-copy.jpg"),
		row("D"),
	}}
}

func keysOf(t *testing.T, e *env, code string) []catalog.ImageRef {
	t.Helper()
	p, err := catalog.GetProductByCode(e.ctx, e.tx, code)
	if err != nil {
		t.Fatal(err)
	}
	return p.Images
}

func count(t *testing.T, e *env, sql string) int {
	t.Helper()
	var n int
	if err := e.tx.QueryRow(e.ctx, sql).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Tiêu chí 2.14 (FR-038): link ảnh ngoài được chép về kho khi nhập; link lỗi là cảnh báo, hàng vẫn
// nhập; nhập lại không tải lại, không báo sửa; xuất rồi nhập lại 0 sửa.
func TestUS2_AC14_ChepAnhKhiNhap(t *testing.T) {
	e := newEnv(t)
	fetch := &fakeFetcher{}
	store := images.Store{Dir: t.TempDir()}
	imp := &catalogfile.Importer{Store: &store, Fetcher: fetch}

	id, pv, err := imp.Upload(e.ctx, e.tx, e.op, "Anh.xlsx", bytesOf(t, imageFile()))
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Errors) != 0 || len(pv.Added) != 4 {
		t.Fatalf("lỗi %v, thêm %d", pv.Errors, len(pv.Added))
	}
	if len(pv.ImageWarnings) != 1 || pv.ImageWarnings[0].Code != "B" || pv.ImageWarnings[0].Row != 3 ||
		!strings.Contains(pv.ImageWarnings[0].Reason, "không tải được ảnh") || !strings.Contains(pv.ImageWarnings[0].Reason, "hong.jpg") {
		t.Fatalf("cảnh báo ảnh: %+v", pv.ImageWarnings)
	}
	if n := count(t, e, `SELECT count(*) FROM product_images`); n != 0 {
		t.Fatalf("xem trước không được ghi ảnh vào hàng: %d", n)
	}
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if fetch.total() != 4 {
		t.Fatalf("xác nhận không được tải lại: %d lần tải", fetch.total())
	}
	a, b, c := keysOf(t, e, "A"), keysOf(t, e, "B"), keysOf(t, e, "C")
	if len(a) != 1 || len(b) != 1 || len(c) != 1 || len(keysOf(t, e, "D")) != 0 {
		t.Fatalf("ảnh: A %v B %v C %v", a, b, c)
	}
	if a[0].SourceURL != "https://kv.example/a.jpg" || !store.Has(a[0].Key) || !store.Has(b[0].Key) {
		t.Fatalf("ảnh A: %+v", a[0])
	}
	// Cùng nội dung chỉ lưu một lần.
	if a[0].Key != c[0].Key || count(t, e, `SELECT count(*) FROM images`) != 2 {
		t.Fatalf("ảnh trùng nội dung: %s %s, %d ảnh", a[0].Key, c[0].Key, count(t, e, `SELECT count(*) FROM images`))
	}

	// Nhập lại cùng file (như chạy lại công cụ KiotViet): không tải lại link đã chép, không báo sửa.
	before := fetch.total()
	_, pv, err = imp.Upload(e.ctx, e.tx, e.op, "Anh.xlsx", bytesOf(t, imageFile()))
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Updated) != 0 || pv.Unchanged != 4 {
		t.Fatalf("nhập lại: sửa %+v, không đổi %d", pv.Updated, pv.Unchanged)
	}
	if fetch.total()-before != 1 { // chỉ link lỗi được thử lại
		t.Fatalf("nhập lại tải %d lần", fetch.total()-before)
	}

	// Xuất: link ảnh trong hệ thống; nhập lại file xuất: 0 sửa, không tải gì.
	var buf bytes.Buffer
	if err := catalogfile.ExportImages(e.ctx, e.tx, &buf, "https://tt.example"); err != nil {
		t.Fatal(err)
	}
	f, err := catalogfile.Read(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range f.Products {
		if p.Code == "A" && (len(p.ImageURLs) != 1 || p.ImageURLs[0] != "https://tt.example/images/"+a[0].Key+"/l.jpg") {
			t.Fatalf("file xuất: %v", p.ImageURLs)
		}
	}
	before = fetch.total()
	_, pv, err = imp.Upload(e.ctx, e.tx, e.op, "Xuat.xlsx", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Updated) != 0 || len(pv.ImageWarnings) != 0 || fetch.total() != before {
		t.Fatalf("nhập lại file xuất: sửa %+v, cảnh báo %+v, tải %d", pv.Updated, pv.ImageWarnings, fetch.total()-before)
	}
	// Nhập lại file xuất không làm mất link gốc.
	if keysOf(t, e, "A")[0].SourceURL != "https://kv.example/a.jpg" {
		t.Fatal("mất link gốc")
	}
}

// Sửa ảnh qua file: đổi link thì báo sửa trường Hình ảnh; hủy lần nhập thì hàng giữ ảnh cũ.
func TestUS2_AC14_DoiAnhVaHuy(t *testing.T) {
	e := newEnv(t)
	imp := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: &fakeFetcher{}}
	id, _, err := imp.Upload(e.ctx, e.tx, e.op, "Anh.xlsx", bytesOf(t, imageFile()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	old := keysOf(t, e, "A")
	f := imageFile()
	f.Products[0].ImageURLs = []string{"https://kv.example/zz.jpg"}
	id, pv, err := imp.Upload(e.ctx, e.tx, e.op, "Doi.xlsx", bytesOf(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Updated) != 1 || pv.Updated[0].Code != "A" || pv.Updated[0].Changes[0].Label != catalog.LabelImages {
		t.Fatalf("đổi ảnh: %+v", pv.Updated)
	}
	if err := imp.Cancel(e.ctx, e.tx, e.op, id); err != nil {
		t.Fatal(err)
	}
	if now := keysOf(t, e, "A"); len(now) != 1 || now[0].Key != old[0].Key {
		t.Fatalf("hủy mà ảnh đổi: %v", now)
	}
}

// Không có bộ tải ảnh (vd công cụ chạy không mạng): link ngoài là cảnh báo, không lỗi.
func TestNhapKhongTaiAnh(t *testing.T) {
	e := newEnv(t)
	_, pv, err := catalogfile.Upload(e.ctx, e.tx, e.op, "Anh.xlsx", bytesOf(t, imageFile()))
	if err != nil || len(pv.Errors) != 0 || len(pv.ImageWarnings) != 4 {
		t.Fatalf("%v %+v %+v", err, pv.Errors, pv.ImageWarnings)
	}
}

// Review ảnh: cùng một ảnh hai lần trong một hàng (lặp link, hoặc hai link cùng nội dung) chỉ tính một
// lần; nhập lại không báo sửa.
func TestAnhLapTrongMotHang(t *testing.T) {
	e := newEnv(t)
	imp := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: &fakeFetcher{}}
	f := imageFile()
	f.Products[0].ImageURLs = []string{"https://kv.example/a.jpg", "https://kv.example/a.jpg", "https://kv.example/a-copy.jpg"}
	for i := 0; i < 2; i++ {
		id, pv, err := imp.Upload(e.ctx, e.tx, e.op, "Lap.xlsx", bytesOf(t, f))
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 && len(pv.Updated) != 0 {
			t.Fatalf("nhập lại báo sửa: %+v", pv.Updated)
		}
		if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := keysOf(t, e, "A"); len(got) != 1 {
		t.Fatalf("ảnh: %v", got)
	}
}

// Review ảnh: tải lâu quá tổng thời gian cho phép thì các link chưa chép thành cảnh báo, không treo
// cả lần nhập.
func TestChepAnhQuaGio(t *testing.T) {
	e := newEnv(t)
	imp := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: slowFetcher{}, FetchBudget: 50 * time.Millisecond}
	start := time.Now()
	_, pv, err := imp.Upload(e.ctx, e.tx, e.op, "Cham.xlsx", bytesOf(t, imageFile()))
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("chờ %v", time.Since(start))
	}
	if len(pv.ImageWarnings) != 4 || !strings.Contains(pv.ImageWarnings[0].Reason, "hết giờ") {
		t.Fatalf("%+v", pv.ImageWarnings)
	}
}

type slowFetcher struct{}

func (slowFetcher) Fetch(ctx context.Context, _ string) ([]byte, error) {
	select {
	case <-time.After(5 * time.Second):
		return nil, errors.New("không tới đây")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Review ảnh: link ảnh của hệ thống mà tệp đã mất khỏi kho thì cảnh báo, không nhận bừa.
func TestLinkCuaHeThongMatTep(t *testing.T) {
	e := newEnv(t)
	imp := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: &fakeFetcher{}}
	id, _, err := imp.Upload(e.ctx, e.tx, e.op, "Anh.xlsx", bytesOf(t, imageFile()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	key := keysOf(t, e, "A")[0].Key
	f := imageFile()
	f.Products[3].ImageURLs = []string{"https://tt.example/images/" + key + "/l.jpg"}
	empty := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: &fakeFetcher{}} // kho khác: không có tệp
	_, pv, err := empty.Upload(e.ctx, e.tx, e.op, "Mat.xlsx", bytesOf(t, f))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range pv.ImageWarnings {
		if w.Code == "D" && strings.Contains(w.Reason, "không còn trong kho") {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", pv.ImageWarnings)
	}
}

// Review ảnh: sửa trường khác của hàng có ảnh thì không ghi lại ảnh (giữ ai thêm, lúc nào).
func TestSuaHangGiuDongAnh(t *testing.T) {
	e := newEnv(t)
	imp := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: &fakeFetcher{}}
	id, _, _ := imp.Upload(e.ctx, e.tx, e.op, "Anh.xlsx", bytesOf(t, imageFile()))
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.tx.Exec(e.ctx, `UPDATE product_images SET created_at = '2026-01-01'`); err != nil {
		t.Fatal(err)
	}
	f := imageFile()
	f.Products[0].Name = "Hàng A mới"
	id, _, _ = imp.Upload(e.ctx, e.tx, e.op, "Sua.xlsx", bytesOf(t, f))
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if n := count(t, e, `SELECT count(*) FROM product_images WHERE created_at <> '2026-01-01'`); n != 0 {
		t.Fatalf("%d dòng ảnh bị ghi lại", n)
	}
}

// Tiêu chí 2.14 (sửa 14/12/2026): nhập file không làm mất ảnh đang có. Link mới tải lỗi thì giữ ảnh
// cũ; ô Hình ảnh trống thì không đổi ảnh.
func TestUS2_AC14_KhongMatAnhCu(t *testing.T) {
	e := newEnv(t)
	imp := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: &fakeFetcher{}}
	id, _, err := imp.Upload(e.ctx, e.tx, e.op, "Anh.xlsx", bytesOf(t, imageFile()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	oldA, oldC := keysOf(t, e, "A"), keysOf(t, e, "C")

	f := imageFile()
	f.Products[0].ImageURLs = []string{"https://kv.example/hong-moi.jpg"} // A: link mới hỏng
	f.Products[2].ImageURLs = nil                                         // C: ô trống
	id, pv, err := imp.Upload(e.ctx, e.tx, e.op, "Lan2.xlsx", bytesOf(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Updated) != 0 {
		t.Fatalf("không được báo sửa ảnh: %+v", pv.Updated)
	}
	found := false
	for _, w := range pv.ImageWarnings {
		if w.Code == "A" && strings.Contains(w.Reason, "hong-moi.jpg") {
			found = true
		}
	}
	if !found {
		t.Fatalf("vẫn phải báo link lỗi: %+v", pv.ImageWarnings)
	}
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if a, c := keysOf(t, e, "A"), keysOf(t, e, "C"); len(a) != 1 || a[0].Key != oldA[0].Key || len(c) != 1 || c[0].Key != oldC[0].Key {
		t.Fatalf("mất ảnh cũ: A %v C %v", a, c)
	}
}

// Ô ảnh trống giữ ảnh cũ của hàng đang có, không lấy ảnh của hàng đã xóa cùng mã (FR-016: mã đã nhả,
// nhập lại là hàng mới).
func TestNhapLaiMaDaXoaKhongLayAnhCu(t *testing.T) {
	e := newEnv(t)
	imp := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: &fakeFetcher{}}
	id, _, err := imp.Upload(e.ctx, e.tx, e.op, "Anh.xlsx", bytesOf(t, imageFile()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	a, err := catalog.GetProductByCode(e.ctx, e.tx, "A")
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.DeleteProduct(e.ctx, e.tx, e.op, a.ID); err != nil {
		t.Fatal(err)
	}
	f := imageFile()
	f.Products[0].ImageURLs = nil
	id, _, err = imp.Upload(e.ctx, e.tx, e.op, "Lan2.xlsx", bytesOf(t, f))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := imp.Confirm(e.ctx, e.tx, e.op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := keysOf(t, e, "A"); len(got) != 0 {
		t.Fatalf("hàng A mới lấy ảnh của hàng A đã xóa: %v", got)
	}
}
