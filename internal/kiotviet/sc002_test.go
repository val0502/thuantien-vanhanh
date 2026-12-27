package kiotviet_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"image"
	"image/color"
	"image/png"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thuantien/internal/auth"
	"thuantien/internal/catalog"
	"thuantien/internal/catalogfile"
	"thuantien/internal/config"
	"thuantien/internal/images"
	"thuantien/internal/kiotviet"
	"thuantien/internal/testkit"
	"thuantien/internal/units"
)

// linkImage trả ảnh PNG nhỏ riêng cho từng link (màu theo băm của link), để mỗi link một ảnh khác nhau.
type linkImage struct{}

func (linkImage) Fetch(_ context.Context, link string) ([]byte, error) {
	h := sha256.Sum256([]byte(link))
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		img.Set(x, 0, color.RGBA{h[x], h[x+8], h[x+16], 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// SC-002: đối chiếu từng trường FR-019 của mọi hàng sau khi nhập (qua công cụ rồi đường nhập file, có
// chép ảnh) với file KiotViet gốc. Chỉ chấp nhận chỗ lệch mà công cụ đã sửa và ghi trong báo cáo
// (đổi mã in hoa, sửa tay, luật 6000mm, dòng lỗi bị bỏ) hoặc luật tự động của FR-020 (bỏ khoảng trắng
// thừa, đơn vị viết thường).
func TestSC002_DoiChieuTungTruong(t *testing.T) {
	root, err := config.RepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(filepath.Join(root, "docs", "du-lieu-mau", "DanhSachSanPham_KV12122026-154332-781.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	rows, err := kiotviet.Read(in)
	if err != nil {
		t.Fatal(err)
	}
	ff, err := os.Open(filepath.Join(root, "data", "kiotviet", "bang-sua-tay.csv"))
	if err != nil {
		t.Fatal(err)
	}
	defer ff.Close()
	fixes, err := kiotviet.ReadFixes(ff)
	if err != nil {
		t.Fatal(err)
	}
	file, rep := kiotviet.Convert(rows, fixes)
	var buf bytes.Buffer
	if err := catalogfile.Write(&buf, file); err != nil {
		t.Fatal(err)
	}

	tx := testkit.Tx(t)
	ctx := context.Background()
	u, err := auth.CreateUser(ctx, tx, "chu_sc002", "mat-khau-dai-du", auth.RoleDirector)
	if err != nil {
		t.Fatal(err)
	}
	op := catalog.Op{ActorID: u.ID}
	imp := &catalogfile.Importer{Store: &images.Store{Dir: t.TempDir()}, Fetcher: linkImage{}}
	id, pv, err := imp.Upload(ctx, tx, op, "MauNhap.xlsx", buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(pv.Errors) != 0 {
		t.Fatalf("file mẫu có %d dòng lỗi, vd %+v", len(pv.Errors), pv.Errors[0])
	}
	if _, err := imp.Confirm(ctx, tx, op, id, catalog.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	ps, err := catalog.ListProducts(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]*catalog.Product{}
	unitOwner := map[string]*catalog.ProductUnit{} // mã KiotViet của dòng đơn vị → đơn vị trong hệ thống
	for _, p := range ps {
		byCode[p.Code] = p
		for i := range p.Units {
			for _, c := range p.Units[i].OldCodes {
				unitOwner[c] = &p.Units[i]
			}
		}
	}

	// Chỗ lệch công cụ đã ghi trong báo cáo.
	codeChanged := map[string]bool{} // mã gốc → đã ghi ở trang DoiMa
	for _, c := range rep.CodeChanges {
		codeChanged[c.Old] = true
	}
	errLine := map[int]bool{}
	for _, e := range rep.Errors {
		errLine[e.Line] = true
	}
	howOf := map[string]string{} // mã đơn vị KiotViet → cách đổi quy đổi (trang QuyDoi)
	for _, c := range rep.Conversions {
		howOf[c.OldCode] = c.How
	}
	// unitOK: tên đơn vị trong hệ thống khớp cách viết KiotViet (viết thường, bỏ khoảng trắng thừa), hoặc
	// do một dòng sửa tay đã áp đổi thành.
	unitOK := func(kv, got, code string) bool {
		want := catalog.NormalizeUnitName(kv)
		if got == want {
			return true
		}
		for _, f := range rep.Fixes {
			if f.Applied && f.Old == want && f.New == got &&
				(f.Kind == kiotviet.FixMergeUnit || f.Kind == kiotviet.FixRenameUnit && f.Code == code) {
				return true
			}
		}
		return false
	}

	var diffs, accepted int
	bad := func(line int, code, field string, want, got any) {
		t.Helper()
		diffs++
		if diffs <= 40 {
			t.Errorf("dòng %d %s, %s: KiotViet %v, hệ thống %v", line, code, field, want, got)
		}
	}
	families := map[string]bool{}
	for _, r := range rows {
		if r.BaseCode == "" && r.Related != "" {
			families[catalog.NormalizeCode(r.Related)] = true
		}
	}

	var compared int
	for _, r := range rows {
		code := catalog.NormalizeCode(r.Code)
		if code != strings.TrimSpace(r.Code) {
			if !codeChanged[r.Code] {
				bad(r.Line, code, "mã (đổi in hoa không ghi báo cáo)", r.Code, code)
			}
			accepted++
		}
		if r.BaseCode != "" {
			// Dòng đơn vị quy đổi.
			pu, ok := unitOwner[code]
			if !ok {
				if errLine[r.Line] {
					accepted++
				} else {
					bad(r.Line, code, "dòng đơn vị", "có", "không có, không ghi lỗi")
				}
				continue
			}
			if !unitOK(r.Unit, pu.Unit, code) {
				bad(r.Line, code, "đơn vị", r.Unit, pu.Unit)
			}
			if pu.Barcode != r.Barcode {
				bad(r.Line, code, "mã vạch đơn vị", r.Barcode, pu.Barcode)
			}
			q, _ := catalogfile.ParseNumber(r.Conversion)
			perUnit := new(big.Rat).Set(pu.Factor) // số đơn vị cơ bản trong 1 đơn vị này
			if pu.BigSide == units.BigBase {
				perUnit.Inv(perUnit)
			}
			switch how := howOf[code]; {
			case how == kiotviet.HowKeep:
				if q == nil || perUnit.Cmp(q) != 0 {
					bad(r.Line, code, "quy đổi", r.Conversion, perUnit.FloatString(4))
				}
			case how == kiotviet.HowRule6000 || how == kiotviet.HowFix:
				accepted++
			default:
				bad(r.Line, code, "quy đổi (không có ở trang QuyDoi)", r.Conversion, perUnit.FloatString(4))
			}
			continue
		}

		p, ok := byCode[code]
		if !ok {
			if errLine[r.Line] {
				accepted++
			} else {
				bad(r.Line, code, "hàng", "có", "không có, không ghi lỗi")
			}
			continue
		}
		compared++
		parts := strings.Split(r.Category, catalog.CategoryPathSep)
		for i := range parts {
			parts[i] = catalog.NormalizeName(parts[i])
		}
		if cat := catalog.JoinCategoryPath(parts); !strings.EqualFold(cat, p.CategoryPath) {
			bad(r.Line, code, "nhóm hàng", r.Category, p.CategoryPath)
		}
		if p.Barcode != r.Barcode {
			bad(r.Line, code, "mã vạch", r.Barcode, p.Barcode)
		}
		if p.Name != catalog.NormalizeName(r.Name) {
			bad(r.Line, code, "tên", r.Name, p.Name)
		}
		if !strings.EqualFold(p.Brand, catalog.NormalizeName(r.Brand)) {
			bad(r.Line, code, "thương hiệu", r.Brand, p.Brand)
		}
		if !unitOK(r.Unit, p.BaseUnit, code) {
			bad(r.Line, code, "đơn vị cơ bản", r.Unit, p.BaseUnit)
		}
		kvAttrs, _ := catalogfile.ParseAttributes(r.Attributes)
		if attrText(kvAttrs) != attrText(p.Attributes) {
			bad(r.Line, code, "thuộc tính", attrText(kvAttrs), attrText(p.Attributes))
		}
		wantFam := catalog.NormalizeCode(r.Related)
		if wantFam == "" && families[code] {
			wantFam = code // hàng gốc mà "Mã HH liên quan" của hàng khác trỏ tới
		}
		if p.FamilyCode != wantFam {
			bad(r.Line, code, "nhóm cùng loại", r.Related, p.FamilyCode)
		}
		var links []string
		for _, im := range p.Images {
			links = append(links, im.SourceURL)
		}
		if strings.Join(links, ",") != strings.Join(catalogfile.SplitList(r.Images), ",") {
			bad(r.Line, code, "hình ảnh", r.Images, strings.Join(links, ","))
		}
		w, _ := catalogfile.ParseNumber(r.Weight)
		if w != nil && w.Sign() == 0 {
			w = nil // 0 trong KiotViet = chưa có trọng lượng (data-model.md products.weight_kg)
		}
		if (w == nil) != (p.WeightKg == nil) || w != nil && w.Cmp(p.WeightKg) != 0 {
			bad(r.Line, code, "trọng lượng", r.Weight, catalog.DecimalText(p.WeightKg))
		}
		if wantActive := r.Active != "0"; wantActive != (p.Status == catalog.StatusActive) {
			bad(r.Line, code, "đang kinh doanh", r.Active, p.Status)
		}
		var mats []string
		for _, m := range p.Recipes {
			mats = append(mats, m.MaterialCode+":"+catalog.DecimalText(m.Qty))
		}
		var kvMats []string
		if r.Components != "" {
			for _, part := range strings.Split(r.Components, ",") {
				m, q, _ := strings.Cut(part, ":")
				n, _ := catalogfile.ParseNumber(strings.TrimSpace(q))
				kvMats = append(kvMats, catalog.NormalizeCode(m)+":"+catalog.DecimalText(n))
			}
		}
		if strings.Join(sortedCopy(mats), ",") != strings.Join(sortedCopy(kvMats), ",") {
			bad(r.Line, code, "hàng thành phần", r.Components, strings.Join(mats, ","))
		}
	}
	t.Logf("đối chiếu %d hàng, %d dòng KiotViet; %d chỗ lệch có trong báo cáo, %d chỗ lệch không có", compared, len(rows), accepted, diffs)
	if compared != 2356 {
		t.Errorf("đối chiếu %d hàng, muốn 2356", compared)
	}
}

func attrText(as []catalog.Attr) string {
	parts := make([]string, len(as))
	for i, a := range as {
		parts[i] = strings.ToUpper(catalog.NormalizeName(a.Name)) + "=" + catalog.NormalizeName(a.Value)
	}
	return strings.Join(sortedCopy(parts), "|")
}

func sortedCopy(s []string) []string {
	out := append([]string(nil), s...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
