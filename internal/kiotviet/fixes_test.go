package kiotviet

import (
	"os"
	"strings"
	"testing"
)

func TestReadFixes(t *testing.T) {
	csv := "loai,ma,cu,moi,ghi_chu\n" +
		"gop_don_vi,,Mét,M,gộp mét vào m\n" +
		"doi_don_vi,que-han-cay,Cây,Que,\n" +
		"quy_doi,QUE-HAN-CAY,,1 Hộp = 140 que,\n"
	fs, err := ReadFixes(strings.NewReader(csv))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 3 {
		t.Fatalf("got %+v", fs)
	}
	if fs[0].Kind != FixMergeUnit || fs[0].Old != "mét" || fs[0].New != "m" || fs[0].Line != 2 {
		t.Fatalf("gop_don_vi: %+v", fs[0])
	}
	if fs[1].Kind != FixRenameUnit || fs[1].Code != "QUE-HAN-CAY" || fs[1].Old != "cây" || fs[1].New != "que" {
		t.Fatalf("doi_don_vi: %+v", fs[1])
	}
	if fs[2].Kind != FixConversion || fs[2].Code != "QUE-HAN-CAY" || fs[2].New != "1 Hộp = 140 que" {
		t.Fatalf("quy_doi: %+v", fs[2])
	}
}

func TestReadFixes_TieuDeSai(t *testing.T) {
	if _, err := ReadFixes(strings.NewReader("a,b\n1,2\n")); err == nil {
		t.Fatal("tiêu đề sai phải báo lỗi")
	}
}

// Bảng sửa tay trong repo đọc được.
func TestReadFixes_BangTrongRepo(t *testing.T) {
	f, err := os.Open(fixesPath(t))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fs, err := ReadFixes(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) < 2 {
		t.Fatalf("bảng sửa tay phải có ít nhất 2 dòng QUE-HAN-CAY, got %d", len(fs))
	}
}

// Dòng sửa tay không áp được thì vào báo cáo, không dừng.
func TestFixKhongApDuocVaoBaoCao(t *testing.T) {
	rows := []Row{
		{Line: 2, Type: "Hàng hóa", Category: "G", Code: "A", Name: "A", Unit: "hộp", Conversion: "1", Active: "1"},
	}
	fixes := []Fix{
		{Line: 2, Kind: FixRenameUnit, Code: "KHONG-CO", Old: "cây", New: "que"},
		{Line: 3, Kind: FixConversion, Code: "A", New: "1 hộp = 140 que"},
		{Line: 4, Kind: "doi_ten", Code: "A", New: "x"},
	}
	_, rep := Convert(rows, fixes)
	if len(rep.Fixes) != 3 {
		t.Fatalf("got %+v", rep.Fixes)
	}
	for _, f := range rep.Fixes {
		if f.Applied || f.Note == "" {
			t.Errorf("dòng %d phải là không áp được, có lý do: %+v", f.Line, f)
		}
	}
}
