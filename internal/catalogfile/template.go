package catalogfile

import (
	"bytes"

	"thuantien/internal/catalog"
	"thuantien/internal/units"
)

// Template là file mẫu để điền (tiêu chí 2.10, contracts/mau-nhap-danh-muc.md): đúng mẫu nhập, có
// sẵn một hàng ví dụ cho mỗi trường hợp, mã bắt đầu "VD-". Người dùng xóa ví dụ rồi điền.
func Template() ([]byte, error) {
	var buf bytes.Buffer
	if err := Write(&buf, templateFile()); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func templateFile() *File {
	d := units.MustDecimal
	ton := func(code, day string) ProductRow {
		return ProductRow{Code: code, Name: "Tôn lạnh Hoa Sen AZ100 (ví dụ)", CategoryPath: "TÔN - MÁI>>TÔN LẠNH",
			Brand: "Hoa Sen", BaseUnit: "mét", FamilyCode: "VD-TON-HS", Active: true,
			Attributes: []catalog.Attr{{Name: "ĐỘ DÀY", Value: day}}}
	}
	price := func(v int64) *int64 { return &v }
	return &File{
		PriceColumns: AllPriceColumns,
		Products: []ProductRow{
			{Code: "VD-CAT-CHAM-4", Name: "Cát chấm 4 (ví dụ: hàng thường, có giá lẻ và giá sàn)", CategoryPath: "CÁT - ĐÁ", BaseUnit: "m3",
				Active: true, Price: price(450000), Floor: price(420000)},
			{Code: "VD-XM-HT-PCB40", Name: "Xi măng Hà Tiên PCB40 (ví dụ: đủ thông tin)", CategoryPath: "XI MĂNG",
				Brand: "Hà Tiên", BaseUnit: "bao", Barcode: "8930000000017", WeightKg: d("50"),
				ImageURLs: []string{"https://example.com/xi-mang.jpg"}, Description: "Bao 50 kg", Active: true},
			{Code: "VD-SH-2X4-12", Name: "Sắt hộp 20x40 dày 1.2mm (ví dụ: nhiều đơn vị)", CategoryPath: "SẮT THÉP>>SẮT HỘP",
				BaseUnit: "cây", WeightKg: d("5.94"), Active: true, Price: price(209000),
				Attributes: []catalog.Attr{{Name: "KÍCH THƯỚC", Value: "20x40mm"}, {Name: "ĐỘ DÀY", Value: "1.2mm"}}},
			{Code: "VD-QUE-HAN", Name: "Que hàn 2.5mm (ví dụ: hai đơn vị)", CategoryPath: "VẬT TƯ PHỤ", BaseUnit: "hộp", Active: true},
			{Code: "VD-GACH-8080", Name: "Gạch men 80x80 (ví dụ: đơn vị có mã vạch riêng)", CategoryPath: "GẠCH", BaseUnit: "m2", Active: true},
			ton("VD-TON-HS-3D", "0.30mm"),
			ton("VD-TON-HS-4D", "0.40mm"),
			ton("VD-TON-HS-5D", "0.50mm"),
			{Code: "VD-TON-HS-4D-SV", Name: "Tôn 9 sóng vuông 0.40mm (ví dụ: hàng chế biến)", CategoryPath: "TÔN - MÁI>>TÔN LẠNH",
				Brand: "Hoa Sen", BaseUnit: "mét", MaterialCode: "VD-TON-HS-4D", MaterialQty: d("1"), Active: true},
			{Code: "VD-TON-HS-4D-MANG", Name: "Máng xối tôn 0.40mm (ví dụ: 2 nguyên liệu, nguyên liệu là hàng chế biến)",
				CategoryPath: "TÔN - MÁI>>TÔN LẠNH", Brand: "Hoa Sen", BaseUnit: "mét", MaterialCode: "VD-TON-HS-4D-SV",
				MaterialQty: d("0.5"), Active: true},
			{Code: "VD-CUA-SAT", Name: "Cửa sắt làm theo đơn (ví dụ: hàng đặt)", CategoryPath: "CỬA", BaseUnit: "bộ",
				MadeToOrder: true, Active: true},
			{Code: "VD-SON-CU", Name: "Sơn loại cũ (ví dụ: ngừng kinh doanh, có mã cũ, cho bán dưới giá sàn để bán tháo)",
				CategoryPath: "SƠN - CHỐNG THẤM", BaseUnit: "thùng", OldCodes: []string{"VD-SON-CU-OLD"}, Active: false,
				Price: price(800000), Floor: price(700000), AllowBelowFloor: true},
		},
		Units: []UnitRow{
			{ProductCode: "VD-SH-2X4-12", Unit: "mét", BigUnit: "cây", N: d("6"), OldCodes: []string{"VD-SH-2X4-12-MET"}, Price: price(41000)},
			{ProductCode: "VD-QUE-HAN", Unit: "cây", BigUnit: "hộp", N: d("140")},
			{ProductCode: "VD-QUE-HAN", Unit: "thùng", BigUnit: "thùng", N: d("10")},
			{ProductCode: "VD-GACH-8080", Unit: "thùng", BigUnit: "thùng", N: d("1.92"), Barcode: "8930000000024"},
		},
		Materials: []MaterialRow{{ProductCode: "VD-TON-HS-4D-MANG", Code: "VD-TON-HS-3D", Qty: d("0.2")}},
	}
}
