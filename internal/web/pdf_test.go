package web

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Đọc PDF do Chromium in ra (chỉ dùng trong test, research R10): số trang, khổ trang, chữ. Chỉ đủ cho
// PDF của Skia: đối tượng không nén, nội dung và bảng ToUnicode nén zlib, chữ là mã 2 byte (Identity-H).

type pdfDoc struct {
	Pages [][2]float64 // rộng, cao (điểm) từng trang
	Text  string       // chữ mọi trang nối liền, theo thứ tự vẽ
}

var (
	pdfObjRe     = regexp.MustCompile(`(?s)(\d+) 0 obj\s*(.*?)endobj`)
	pdfMediaRe   = regexp.MustCompile(`/MediaBox\s*\[\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)\s+([\d.]+)\s*\]`)
	pdfPageRe    = regexp.MustCompile(`/Type\s*/Page[^s]`)
	pdfToUniRe   = regexp.MustCompile(`/ToUnicode\s+(\d+) 0 R`)
	pdfFontRefRe = regexp.MustCompile(`/(F\d+)\s+(\d+) 0 R`)
	pdfFontDict  = regexp.MustCompile(`(?s)/Font\s*<<(.*?)>>`)
	pdfTokRe     = regexp.MustCompile(`(?s)/(F\d+)\s+[\d.]+\s+Tf|<([0-9A-Fa-f]*)>|\[|\]\s*TJ|Tj`)
	pdfBfcharRe  = regexp.MustCompile(`(?s)beginbfchar(.*?)endbfchar`)
	pdfBfrangeRe = regexp.MustCompile(`(?s)beginbfrange(.*?)endbfrange`)
	pdfHexRe     = regexp.MustCompile(`<([0-9A-Fa-f]+)>`)
)

func readPDF(t *testing.T, data []byte) pdfDoc {
	t.Helper()
	dicts := map[string]string{}   // số đối tượng -> phần từ điển
	streams := map[string][]byte{} // số đối tượng -> dòng đã giải nén
	for _, m := range pdfObjRe.FindAllSubmatch(data, -1) {
		id, body := string(m[1]), m[2]
		i := bytes.Index(body, []byte("stream"))
		if i < 0 {
			dicts[id] = string(body)
			continue
		}
		dicts[id] = string(body[:i])
		raw := bytes.TrimLeft(body[i+len("stream"):], "\r\n")
		if j := bytes.LastIndex(raw, []byte("endstream")); j >= 0 {
			raw = raw[:j]
		}
		if strings.Contains(dicts[id], "/FlateDecode") {
			r, err := zlib.NewReader(bytes.NewReader(raw))
			if err != nil {
				continue // ảnh, font: không cần
			}
			raw, _ = io.ReadAll(r)
		}
		streams[id] = raw
	}

	var doc pdfDoc
	cmaps := map[string]map[string]string{} // tên font (F6) -> mã hex -> chữ
	for _, d := range dicts {
		if pdfPageRe.MatchString(d + " ") {
			if m := pdfMediaRe.FindStringSubmatch(d); m != nil {
				x0, _ := strconv.ParseFloat(m[1], 64)
				y0, _ := strconv.ParseFloat(m[2], 64)
				x1, _ := strconv.ParseFloat(m[3], 64)
				y1, _ := strconv.ParseFloat(m[4], 64)
				doc.Pages = append(doc.Pages, [2]float64{x1 - x0, y1 - y0})
			}
		}
		for _, fd := range pdfFontDict.FindAllStringSubmatch(d, -1) {
			for _, ref := range pdfFontRefRe.FindAllStringSubmatch(fd[1], -1) {
				if m := pdfToUniRe.FindStringSubmatch(dicts[ref[2]]); m != nil {
					cm := parseCMap(string(streams[m[1]]))
					if old, ok := cmaps[ref[1]]; ok && len(old) != len(cm) {
						t.Fatalf("PDF có hai font cùng tên %s: chưa đọc được", ref[1])
					}
					cmaps[ref[1]] = cm
				}
			}
		}
	}

	var text strings.Builder
	for id, s := range streams {
		if !bytes.Contains(s, []byte("BT")) || strings.Contains(dicts[id], "/Subtype") {
			continue
		}
		font := ""
		for _, m := range pdfTokRe.FindAllSubmatch(s, -1) {
			switch {
			case m[1] != nil:
				font = string(m[1])
			case m[2] != nil && len(m[0]) > 0 && m[0][0] == '<':
				h := strings.ToUpper(string(m[2]))
				for i := 0; i+4 <= len(h); i += 4 {
					text.WriteString(cmaps[font][h[i:i+4]])
				}
			}
		}
	}
	doc.Text = text.String()
	return doc
}

// parseCMap đọc bảng ToUnicode: bfchar, bfrange (mã 2 byte).
func parseCMap(s string) map[string]string {
	cm := map[string]string{}
	dec := func(h string) string {
		b, _ := hex.DecodeString(h)
		var r []rune
		for i := 0; i+1 < len(b); i += 2 {
			r = append(r, rune(b[i])<<8|rune(b[i+1]))
		}
		return string(r)
	}
	for _, blk := range pdfBfcharRe.FindAllStringSubmatch(s, -1) {
		h := pdfHexRe.FindAllStringSubmatch(blk[1], -1)
		for i := 0; i+1 < len(h); i += 2 {
			cm[strings.ToUpper(h[i][1])] = dec(h[i+1][1])
		}
	}
	for _, blk := range pdfBfrangeRe.FindAllStringSubmatch(s, -1) {
		h := pdfHexRe.FindAllStringSubmatch(blk[1], -1)
		for i := 0; i+2 < len(h); i += 3 {
			lo, _ := strconv.ParseUint(h[i][1], 16, 32)
			hi, _ := strconv.ParseUint(h[i+1][1], 16, 32)
			base, _ := strconv.ParseUint(h[i+2][1], 16, 32)
			for c := lo; c <= hi; c++ {
				cm[strings.ToUpper(strconv.FormatUint(c+0x10000, 16)[1:])] = string(rune(base + c - lo))
			}
		}
	}
	return cm
}
