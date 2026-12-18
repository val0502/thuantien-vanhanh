package catalogfile

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"thuantien/internal/catalog"
	"thuantien/internal/db"
	"thuantien/internal/images"
)

// Importer nhập, xuất file mẫu kèm ảnh (FR-038). Store hoặc Fetcher nil thì không chép được link ngoài
// (link đó thành cảnh báo, hàng vẫn nhập).
type Importer struct {
	Store   *images.Store
	Fetcher images.Fetcher
	// FetchBudget: tổng thời gian chép ảnh của một lần tải file lên (0 = DefaultFetchBudget). Hết giờ
	// thì link chưa chép thành cảnh báo; nhập lại file thì chép tiếp (ảnh đã chép không tải lại).
	FetchBudget time.Duration
}

// DefaultFetchBudget giữ một lần tải file lên dưới giới hạn thời gian của một yêu cầu trên Cloud Run.
const DefaultFetchBudget = 3 * time.Minute

const errBudget = "hết giờ chép ảnh, nhập lại file để chép tiếp"

// imageResult là kết quả giải một link ảnh: ảnh trong kho, hoặc lời báo vì sao không chép được.
type imageResult struct {
	Key    string `json:"key,omitempty"`
	Width  int    `json:"w,omitempty"`
	Height int    `json:"h,omitempty"`
	Own    bool   `json:"own,omitempty"` // link ảnh của chính hệ thống (file xuất)
	Err    string `json:"err,omitempty"`
}

// ownLink nhận link ảnh của hệ thống: …/images/<khóa>/l.jpg (hoặc s.jpg), không kể tên máy.
var ownLink = regexp.MustCompile(`/images/([0-9a-f]{64})/[sl]\.jpg$`)

// ImageLink là link ảnh của hệ thống ghi vào file xuất. base là địa chỉ trang, vd https://tt.example.
func ImageLink(base, key string) string {
	return strings.TrimRight(base, "/") + "/images/" + key + "/l.jpg"
}

// resolveImages giải mọi link ảnh trong f: link của hệ thống (ảnh đã có), link đã chép trước đây
// (product_images.source_url), còn lại tải về, thu nhỏ, cất vào kho (FetchParallel link cùng lúc).
func (imp *Importer) resolveImages(ctx context.Context, c db.Conn, f *File) (map[string]imageResult, error) {
	out := map[string]imageResult{}
	var links []string
	for _, p := range f.Products {
		for _, l := range p.ImageURLs {
			if _, ok := out[l]; !ok && l != "" {
				out[l] = imageResult{}
				links = append(links, l)
			}
		}
	}
	if len(links) == 0 {
		return out, nil
	}
	sort.Strings(links)
	// Ảnh đã có trong cơ sở dữ liệu: theo khóa (link của hệ thống) hoặc theo link gốc đã chép.
	var keys []string
	for _, l := range links {
		if m := ownLink.FindStringSubmatch(l); m != nil {
			keys = append(keys, m[1])
		}
	}
	known := map[string]imageResult{}
	rows, err := c.Query(ctx, `SELECT key, width, height FROM images WHERE key = ANY($1)`, keys)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var r imageResult
		if err := rows.Scan(&r.Key, &r.Width, &r.Height); err != nil {
			rows.Close()
			return nil, err
		}
		r.Own = true
		known[r.Key] = r
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	copied := map[string]imageResult{}
	rows, err = c.Query(ctx, `SELECT DISTINCT ON (pi.source_url) pi.source_url, i.key, i.width, i.height
		FROM product_images pi JOIN images i ON i.key = pi.image_key
		WHERE pi.source_url = ANY($1) ORDER BY pi.source_url, pi.created_at DESC`, links)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var src string
		var r imageResult
		if err := rows.Scan(&src, &r.Key, &r.Width, &r.Height); err != nil {
			rows.Close()
			return nil, err
		}
		copied[src] = r
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var fetch []string
	for _, l := range links {
		if m := ownLink.FindStringSubmatch(l); m != nil {
			if r, ok := known[m[1]]; ok {
				if imp.Store != nil && !imp.Store.Has(r.Key) {
					r = imageResult{Err: "ảnh không còn trong kho của hệ thống"}
				}
				out[l] = r
				continue
			}
		}
		if r, ok := copied[l]; ok {
			out[l] = r
			continue
		}
		fetch = append(fetch, l)
	}
	if len(fetch) == 0 {
		return out, nil
	}
	if imp.Store == nil || imp.Fetcher == nil {
		for _, l := range fetch {
			out[l] = imageResult{Err: "máy chủ chưa bật chép ảnh"}
		}
		return out, nil
	}
	budget := imp.FetchBudget
	if budget == 0 {
		budget = DefaultFetchBudget
	}
	fctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	var mu sync.Mutex
	sem := make(chan struct{}, images.FetchParallel)
	var wg sync.WaitGroup
	for _, l := range fetch {
		select {
		case sem <- struct{}{}:
		case <-fctx.Done():
		}
		if fctx.Err() != nil {
			mu.Lock()
			out[l] = imageResult{Err: errBudget}
			mu.Unlock()
			continue
		}
		wg.Add(1)
		go func(l string) {
			defer wg.Done()
			defer func() { <-sem }()
			r := imp.copyOne(fctx, l)
			if r.Err != "" && fctx.Err() != nil {
				r = imageResult{Err: errBudget}
			}
			mu.Lock()
			out[l] = r
			mu.Unlock()
		}(l)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err // người dùng bỏ ngang yêu cầu
	}
	return out, nil
}

// copyOne tải một link, thu nhỏ, cất vào kho. Tệp cất trước khi xác nhận là vô hại: theo khóa nội
// dung, hủy lần nhập thì chỉ dư tệp.
func (imp *Importer) copyOne(ctx context.Context, link string) imageResult {
	data, err := imp.Fetcher.Fetch(ctx, link)
	if err != nil {
		return imageResult{Err: err.Error()}
	}
	img, err := images.Process(data)
	if err != nil {
		return imageResult{Err: err.Error()}
	}
	if err := imp.Store.Put(img); err != nil {
		return imageResult{Err: "không cất được ảnh vào kho"}
	}
	return imageResult{Key: img.Key, Width: img.Width, Height: img.Height}
}

// existingImages là ảnh đang có của các hàng theo mã hiện tại (theo thứ tự).
func existingImages(ctx context.Context, c db.Conn, inputs []catalog.ProductInput) (map[string][]catalog.ImageRef, error) {
	codes := make([]string, 0, len(inputs))
	for _, in := range inputs {
		codes = append(codes, in.Code)
	}
	rows, err := c.Query(ctx, `SELECT p.code, i.key, COALESCE(pi.source_url, ''), i.width, i.height
		FROM products p JOIN product_images pi ON pi.product_id = p.id JOIN images i ON i.key = pi.image_key
		WHERE p.code = ANY($1) AND p.deleted_at IS NULL ORDER BY p.code, pi.position`, codes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]catalog.ImageRef{}
	for rows.Next() {
		var code string
		var r catalog.ImageRef
		if err := rows.Scan(&code, &r.Key, &r.SourceURL, &r.Width, &r.Height); err != nil {
			return nil, err
		}
		out[code] = append(out[code], r)
	}
	return out, rows.Err()
}

// applyImages điền ảnh đã giải vào từng hàng (giữ thứ tự link) và trả cảnh báo cho link không chép
// được. rows: dòng Excel của từng mã. Nhập file không làm mất ảnh (tiêu chí 2.14): ô trống, hoặc có link
// không chép được, thì hàng giữ ảnh đang có (existing) nếu đã có.
func applyImages(f *File, inputs []catalog.ProductInput, res map[string]imageResult, rows map[string]int,
	existing map[string][]catalog.ImageRef) []RowError {
	links := map[string][]string{}
	for _, p := range f.Products {
		if _, ok := links[p.Code]; !ok {
			links[p.Code] = p.ImageURLs
		}
	}
	var warns []RowError
	for i := range inputs {
		in := &inputs[i]
		seen := map[string]bool{}
		failed := false
		for _, l := range links[in.Code] {
			r, ok := res[l]
			switch {
			case !ok || l == "":
			case r.Err != "":
				failed = true
				warns = append(warns, RowError{Sheet: SheetProducts, Row: rows[in.Code], Code: in.Code,
					Reason: fmt.Sprintf("không tải được ảnh %s: %s", l, r.Err)})
			case seen[r.Key]: // cùng ảnh hai lần (lặp link, hoặc hai link cùng nội dung): giữ lần đầu
			default:
				seen[r.Key] = true
				src := l
				if r.Own {
					src = ""
				}
				in.Images = append(in.Images, catalog.ImageRef{Key: r.Key, SourceURL: src, Width: r.Width, Height: r.Height})
			}
		}
		if old := existing[in.Code]; len(old) > 0 && (failed || len(links[in.Code]) == 0) {
			in.Images = old
		}
	}
	sort.SliceStable(warns, func(i, j int) bool { return warns[i].Row < warns[j].Row })
	return warns
}

func encodeImageMap(m map[string]imageResult) ([]byte, error) { return json.Marshal(m) }

func decodeImageMap(b []byte) (map[string]imageResult, error) {
	m := map[string]imageResult{}
	if len(b) == 0 {
		return m, nil
	}
	return m, json.Unmarshal(b, &m)
}
