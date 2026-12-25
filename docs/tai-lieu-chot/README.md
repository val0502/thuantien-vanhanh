# Tài liệu nghiệp vụ đã chốt

Nguồn luật nghiệp vụ của hệ thống (constitution, nguyên tắc XII). Mỗi file có một dòng
**Trạng thái**:

- **CHƯA CHỐT** — placeholder. Không lấy làm luật. Khi làm tới phần liên quan, hỏi anh Dũng, ghi
  câu trả lời vào file, rồi đổi trạng thái.
- **ĐANG CHỐT** — có một phần đã trả lời; phần còn lại ghi rõ là chưa chốt.
- **ĐÃ CHỐT (ngày)** — dùng được làm luật và làm giá trị mặc định cho thiết lập (nguyên tắc XIII).

Cách làm đã thống nhất 12/12/2026: vừa làm vừa chốt dần; không chặn việc khác, nhưng tính năng
nào dựa vào file CHƯA CHỐT thì đặc tả của tính năng đó phải chốt phần liên quan trước khi code.

| File | Nội dung | Trạng thái |
| --- | --- | --- |
| [mau-in.md](mau-in.md) | Mẫu hóa đơn, phiếu giao, báo giá… | CHƯA CHỐT |
| [phan-quyen.md](phan-quyen.md) | Vai trò, chức vụ, quyền mặc định | ĐANG CHỐT |
| [giao-dien.md](giao-dien.md) | Chữ, màu, thanh menu, thanh lọc, bảng dùng chung | ĐANG CHỐT |

Tài liệu nội bộ của cửa hàng nằm ở `docs/noi-bo/` (git bỏ qua, chỉ trên máy; anh Dũng sao lưu riêng;
chuyển ra khỏi repo 23/12/2026 để sau này repo công khai được): quy-tac-gia.md (bảng giá, công thức giá,
làm tròn), phi-giao-hang.md (bảng phí phụ xe, xe lôi), noi-quy.md, luong.md. Số liệu thật khi đã làm tính
năng nằm trong cơ sở dữ liệu (trang Thiết lập), không ghi vào tài liệu.
