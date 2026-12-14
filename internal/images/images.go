// Package images là ảnh hàng (FR-038): kiểm loại ảnh, thu nhỏ thành 2 cỡ JPEG, cất vào kho thư mục,
// tải ảnh từ link ngoài. Kho chạy thật là bucket Google Cloud Storage gắn vào Cloud Run làm thư mục
// (plan.md, sửa 14/12/2026), nên ở đây chỉ có thư mục.
package images

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // đọc PNG

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // đọc WebP
)

const (
	MaxBytes  = 10 << 20 // ảnh gốc tối đa 10 MB
	SmallSide = 200      // cạnh dài bản s (danh sách)
	LargeSide = 1200     // cạnh dài tối đa bản l (xem)
	quality   = 82
	maxPixels = 25_000_000 // chặn ảnh "bom"; 25 triệu điểm ảnh giải ra ~100 MB, ảnh điện thoại 12–24 MP vẫn qua
)

var (
	ErrFormat = errors.New("không phải ảnh JPEG, PNG hoặc WebP")
	ErrTooBig = errors.New("ảnh lớn quá 10 MB")
	ErrPixels = errors.New("ảnh quá nhiều điểm ảnh (tối đa 25 triệu), hãy thu nhỏ rồi tải lại")
)

// Image là một ảnh đã xử lý.
type Image struct {
	Key           string // SHA-256 nội dung gốc, 64 ký tự hex
	Small, Large  []byte // JPEG
	Width, Height int    // cỡ bản Large
}

// Process kiểm ảnh (theo nội dung, không theo đuôi file) và thu nhỏ thành 2 cỡ JPEG; bỏ file gốc.
// decodeParallel: số ảnh giải cùng lúc trong cả máy chủ (giữ bộ nhớ dưới mức máy Cloud Run nhỏ).
const decodeParallel = 2

var decodeSem = make(chan struct{}, decodeParallel)

func Process(data []byte) (*Image, error) {
	if len(data) > MaxBytes {
		return nil, ErrTooBig
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png" && format != "webp") {
		return nil, ErrFormat
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrFormat
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, ErrPixels
	}
	// Giải tối đa decodeParallel ảnh cùng lúc dù tải 8 link một lúc: mỗi ảnh giải ra tới ~100 MB.
	decodeSem <- struct{}{}
	defer func() { <-decodeSem }()
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}
	sum := sha256.Sum256(data)
	out := &Image{Key: hex.EncodeToString(sum[:])}
	large := fit(src, LargeSide)
	if out.Large, err = encode(large); err != nil {
		return nil, err
	}
	b := large.Bounds()
	out.Width, out.Height = b.Dx(), b.Dy()
	if out.Small, err = encode(fit(large, SmallSide)); err != nil {
		return nil, err
	}
	return out, nil
}

// fit thu nhỏ src để cạnh dài nhất không quá side (ảnh nhỏ hơn giữ nguyên cỡ). Nền trong suốt thành
// trắng (JPEG không có nền trong suốt).
func fit(src image.Image, side int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > side || h > side {
		if w >= h {
			w, h = side, max(1, h*side/w)
		} else {
			w, h = max(1, w*side/h), side
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func encode(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ValidKey: k đúng dạng khóa ảnh (64 ký tự hex thường).
func ValidKey(k string) bool {
	if len(k) != 64 {
		return false
	}
	for _, c := range k {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
