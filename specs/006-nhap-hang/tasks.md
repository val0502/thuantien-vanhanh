# Việc: Nhập hàng, tồn kho, nhà cung cấp, kiểm kho

**Đầu vào**: spec.md, plan.md, research.md, data-model.md

**Trạng thái**: Đã duyệt 26/12/2026

Luật chung: mỗi việc test trước, chạy thấy đỏ, rồi code (constitution II). Tên test ghi mã tiêu chí
(`TestNH<câu chuyện>_<tiêu chí>_…`). Test phải bắt được cách làm sai hợp lý (biên ghi trong từng việc). Test gói
`inventory`, `purchasing`, `stockcount`, `sales` gọi helper `checkStock` (tồn = Σ sổ, FR-407) và `checkSupplierDebt`
(SC-402) sau mỗi thao tác. Mỗi việc xong: test xanh, thử phá code thấy test đỏ, commit, push.

## Phase 1: Nền

- [x] T001 Migration `internal/db/migrations/00029_inventory.sql` theo data-model.md: `suppliers`, `product_stock`,
  `stock_moves` (trigger chỉ thêm; đúng một cột chứng từ theo `kind`), `purchases`, `purchase_lines`, `payouts`,
  `payout_allocations`, `stock_counts`, `stock_count_lines`, `sale_lines.cost`; audit entity mới. Test `internal/db`:
  từng CHECK bị chặn khi sai (qty 0, amount âm, `kind` lạ, hai cột chứng từ, payout supplier thiếu supplier_id,
  freight thiếu purchase_id); sửa, xóa `stock_moves` bị chặn; Down chạy được.
- [x] T002 Gói `internal/inventory`: `Move`/`MoveMany` (khóa theo product_id tăng dần, tạo `product_stock` nếu chưa
  có), bình quân khi nhập (research R3), `CostOf` (hàng chế biến: nguyên liệu × hệ số), `Stock(ids)`,
  `History(id)`. Test: nhập 200 cây vốn 118.748 vào tồn 0 → avg 118.748; nhập tiếp 100 cây vốn 121.000 → avg
  (200·118.748 + 100·121.000)/300; tồn −5 rồi nhập 10 vốn 120.000 → avg 120.000, tồn 5 (bắt cách làm sai: tính gộp
  tồn âm); avg trống rồi nhập → vốn lần nhập; xuất không đổi avg; 6 lần xuất 1/6 cây → tồn giảm đúng 1; hai giao
  dịch song song cùng hàng không mất số; hàng chế biến không có `product_stock`.
- [x] T003 Quyền `auth.PermViewCost`, `auth.PermApproveCount` (chủ có, nhân viên không). Test `auth`: bảng quyền.

## Phase 2: Câu chuyện 2 - Tồn kho chạy theo bán hàng (P1)

**Kiểm độc lập**: spec câu chuyện 2.

- [x] T004 [US2] Test `TestNH2_*` (`internal/sales/stock_test.go`): 2.1 hóa đơn 3 cây trừ 3, `cost` = 3 × avg làm
  tròn; 2.2 bán 12 m trừ đúng 2 cây; 2.3 bán quá tồn → âm, không lỗi; 2.4 Lưu đơn đặt không trừ, Xe đi trừ theo
  hóa đơn phần, Giao thiếu (hủy -1, tạo -2) tồn theo số thật giao; 2.5 hủy hóa đơn, Lùi chuyến trả lại đúng số;
  2.6 đổi trả 1 cây lấy 2 cây khác: +1 / −2, hàng trả nhập lại với giá vốn của dòng gốc (không phải avg hiện tại);
  Khách không lấy (NoTake) trả lại kho; 2.7 tôn sóng hệ số 1,05 bán 10 m → tôn phẳng −10,5; 2.8 chưa có giá vốn →
  `cost` NULL, vẫn bán. Biên: hủy hoặc đổi trả hóa đơn trước 0.7.0 (không có dòng sổ) không cộng kho.
- [x] T005 [US2] Sửa `sales.insert`, `insertLines`, `Cancel`, `CancelPart`, lưu phiếu đổi trả, `NoTake` gọi
  `inventory` (plan "Gói và chỗ nối"); `cost` tính trước insert (trigger cấm sửa `sale_lines`). Chạy lại toàn bộ
  test `sales`, `booking` (không đổi hành vi cũ ngoài kho).

## Phase 3: Câu chuyện 1 - Lập phiếu nhập (P1)

- [x] T006 [US1] Gói `internal/purchasing` phần NCC: `CreateSupplier`, `UpdateSupplier`, `ListSuppliers` (kèm số
  phiếu, số phiếu chưa trả hết, đang nợ), `GetSupplier`; mã NCC từ `sales.NextCode`. Test: tên trống bị chặn; sửa
  ghi nhật ký, mã không đổi (3.7).
- [x] T007 [US1] `purchasing.CreatePurchase`: dựng dòng (quy đổi như sales, kg theo barem hoặc gõ), chia tiền xe
  (research R5), giá vốn dòng, gọi `inventory.MoveMany`, trả ngay → phiếu chi, đã trả tiền xe → phiếu chi tiền xe.
  Test `TestNH1_*`: 1.1 kg 1.157,4; 1.2 tiền xe 173.610, vốn 118.748; 1.3 thùng gạch quy m²; 1.4 kg gõ 1.100 →
  lệch −5,0%; 1.5 Tổng tiền 300.000 chia 200.000/100.000; phần lẻ: 100.000 chia ba dòng 1 kg → tổng đúng 100.000;
  1.6 có tiền xe mà dòng kg 0 → lỗi, không lưu gì (tồn không đổi); 1.7 tiền xe 0, thiếu kg → lưu được; 1.8 tồn và
  avg đổi, nhật ký; 1.9 trả ngay > tiền hàng bị chặn, trả ngay tạo phiếu chi trừ vào phiếu; 1.10 tiền xe không
  vào nợ; 1.12 không NCC, không dòng, qty ≤ 0, amount < 0, hàng chế biến → lỗi đúng dòng.
- [x] T008 [US1] Ghi trọng lượng vào danh mục (FR-418, đề xuất 21): `purchasing.WeightHints` (hàng chưa có
  trọng lượng mà dòng có kg gõ) và `catalog.SetWeight` có nhật ký. Test: hàng đã có trọng lượng thì không gợi ý.
- [x] T009 [US1] Web: `GET /purchases/new`, `POST /purchases` (htmx tính lại từng dòng ở máy chủ: kg, tiền xe, vốn;
  "vốn mới" và tồn × vốn chỉ khi `view_cost`), khung thêm NCC từ dòng cuối ô chọn. Test `internal/web`
  `TestNH1_Web_*`: các nhãn dưới ô (theo barem, nặng/nhẹ hơn barem, chưa có trọng lượng chỉ khi có tiền xe), dòng
  Tổng tách khỏi ô thêm hàng; nhân viên không nhận số avg trong HTML; trình duyệt `TestTrinhDuyet_PhieuNhap_*`:
  gõ dòng, đổi đơn vị, đổi Theo kg/Tổng tiền, Lưu, khung NCC mới.

## Phase 4: Câu chuyện 3 - Nhà cung cấp, công nợ, phiếu chi (P1)

- [x] T010 [US3] `purchasing.Pay` (cũ nhất trước hoặc một phiếu; không quá nợ; phiếu đã hủy không nhận). Test
  `TestNH3_*`: 3.3 1.500.000 trả hết PN1, PN2 còn 1.500.000; 3.4 chỉ PN2; 3.5 quá nợ (NCC, phiếu) bị chặn; hai phiếu
  chi song song không trả quá.
- [x] T011 [US3] Web: `/suppliers`, `/suppliers/{id}` (khối Công nợ, khối Trả tiền NCC riêng, hết nợ thì câu "Không
  còn nợ…"), sửa NCC. Test web 3.1, 3.2, 3.6; trình duyệt lập phiếu chi.

## Phase 5: Câu chuyện 4 - Danh sách phiếu nhập, xem, hủy (P2)

- [x] T012 [US4] `purchasing.ListPurchases` (lọc NCC, trạng thái, tìm mã, số hóa đơn NCC, tên hàng), `GetPurchase`,
  `CancelPurchase` (research R4). Test `TestNH4_*`: 4.3 hủy trả tồn, avg về trước nếu chưa nhập sau, giữ avg nếu đã
  nhập sau (nhật ký ghi); 4.4 có phiếu chi thì chặn; hủy hai lần bị chặn.
- [x] T013 [US4] Web: `/purchases`, `/purchases/{id}` (giá vốn dòng chỉ khi `view_cost`), nút Hủy có lý do, Hủy mờ khi
  đã trả. Menu thêm Nhập hàng, Nhà cung cấp (Kiểm kho thêm ở T015, khi có trang). Test web + trình duyệt lọc, hủy.

## Phase 6: Câu chuyện 5 - Kiểm kho (P2)

- [x] T014 [US5] Gói `internal/stockcount`: `Start` (nhóm hoặc danh sách hàng; bỏ hàng chế biến; chặn hàng đang ở
  phiếu khác FR-412), `SetLine` (số đếm, đơn vị hoặc kg, ước tính, lý do; ghi `system_qty` lúc nhập), `Send`, `Back`,
  `Approve` (chỉ `approve_count`; tồn += số đếm − system_qty; `counted_on`), `Drop`. Test `TestNH5_*`: 5.2 bán trước
  khi nhập số thì tồn máy chạy theo, sau khi nhập thì giữ; 5.3 5 bó (hàng thử: 1 bó = 10 cây) → 50 cây, kg → mét theo barem; 5.4 lệch phải có
  lý do; 5.5 Gửi bị chặn khi thiếu lý do, dòng trống không đổi tồn; 5.6 nhân viên Duyệt bị chặn, phiếu chờ duyệt
  không sửa được; 5.7 bán 2 sau lúc đếm rồi duyệt → tồn = đếm − 2 (bắt cách làm sai: gán tồn = số đếm); avg không
  đổi; 5.8 Bỏ phiếu không đổi tồn.
- [x] T015 [US5] Web: `/counts`, `/counts/{id}` theo bản vẽ 13 (lệch thành tiền chỉ khi `view_cost`; nút Duyệt chỉ
  chủ). Test web + trình duyệt: bắt đầu kiểm, nhập số, gửi, chủ duyệt.

## Phase 7: Câu chuyện 6 - Trang hàng hóa, hàng chế biến (P3)

- [x] T016 [US6] Cột Tồn (âm đỏ), Giá vốn (chỉ `view_cost`, cả trong file xuất), Kiểm lần cuối; lọc tồn âm, chưa
  kiểm (`catalog` extras, `web/columns.go`). Test: nhân viên chọn cột Giá vốn không có trong menu và bị bỏ nếu gửi
  thẳng; menu cột thêm nhóm Kho; `TestBangDanhSach_MenuCot` cập nhật (ghi trong commit).
- [x] T017 [US6] Khung sửa hàng chế biến: nhãn Hệ số (`material_qty`), mặc định 1, dòng giải thích; chi tiết hàng có
  lịch sử tồn (`inventory.History`). Test 6.2, 6.3.

## Phase 8: Hoàn thiện

- [x] T018 Ảnh chụp so bản vẽ 13 (`TestTrinhDuyet_NhapHang_AnhChup` khi đặt SHOT_DIR), sửa lệch; `TestStyle`;
  mục giao-dien.md khớp. Review toàn nhánh (subagent), sửa theo review; chạy cả bộ trên CI; báo anh Dũng thử.
  - Review 26/12/2026 (base 3c28aba): sửa phần dư 1e-20 khi bán theo mét (6d7ce4f), ngày kiểm theo giờ Việt Nam
    (128c287), giữ số đang gõ khi máy chủ chậm và khóa Gửi khi dòng đang lưu (1281133), chỉ ghi trọng lượng hàng
    có trong phiếu (eb920a2).
  - Để sau (nhỏ): mã chống gửi trùng khi Lưu phiếu nhập / lập phiếu chi; hủy P1 rồi P2 cùng hàng thì giá vốn về
    avg_before của P2 (còn phần P1) — hỏi anh Dũng; Approve báo rõ mã hàng khi hàng đã thành hàng chế biến;
    ghi vào đặc tả 5.2: tồn máy chụp lúc lưu dòng (lúc có lý do nếu lệch); thiếu test song song FR-412 và hủy
    nhập song song nhập mới.
  - Cả bộ trên CI xanh 27/12/2026 (run 51971440724). Release 0.7.0 cùng ngày theo lời anh Dũng; phần anh thử còn nhớ làm sau.

## Phụ thuộc

T001 → T002 → (T003) → T004/T005 → T006 → T007 → T008/T009 → T010/T011 → T012/T013 → T014/T015 → T016/T017 → T018.
Câu chuyện 2 làm trước câu chuyện 1 vì sửa `sales` là chỗ dễ vỡ nhất, cần chạy sớm với toàn bộ test cũ.
