package textnorm

import "testing"

func TestFold(t *testing.T) {
	cases := map[string]string{
		"Sắt hộp  20x40": "sat hop 20x40",
		"Sắt hộp chữ nhật mạ kẽm Cường Phát": "sat hop chu nhat ma kem cuong phat",
		"ĐỘ DÀY":                 "do day",
		"đường kính":             "duong kinh",
		"  Tôn lạnh\tHoa Sen  ":  "ton lanh hoa sen",
		"GẠCH MEN 80x80":         "gach men 80x80",
		"Que hàn Kim Tín 2.5mm":  "que han kim tin 2.5mm",
		"Ống nhựa Bình Minh Ø21": "ong nhua binh minh ø21",
		"":                       "",
		"sat hop 20x40":          "sat hop 20x40",
		"Thép cuộn phi 6 (D6)":   "thep cuon phi 6 (d6)",
		"CÁT CHẤM 4":             "cat cham 4",
		"Ngói Đồng Nai":          "ngoi dong nai",
		"Sơn Dulux nội thất 5L":  "son dulux noi that 5l",
		"Ữ Ỹ Ặ Ẫ Ợ":              "u y a a o",
	}
	for in, want := range cases {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWords(t *testing.T) {
	got := Words("  Sắt  HỘP 20x40 ")
	want := []string{"sat", "hop", "20x40"}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if len(Words("   ")) != 0 {
		t.Fatal("chuỗi trống phải ra 0 từ")
	}
}
