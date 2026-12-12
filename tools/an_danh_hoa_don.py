"""Ẩn danh file chi tiết hóa đơn KiotViet: thay thông tin khách bằng mã khách hàng.

Cần thư viện openpyxl (chỉ dùng cho công cụ này, không phải cho ứng dụng).
Cách chạy: python tools/an_danh_hoa_don.py <file hoa don goc> <file khach hang> <file ra>
Chỉ in ra số đếm, không in dữ liệu cá nhân.
"""
import re
import sys
from collections import Counter

import openpyxl
sys.stdout.reconfigure(encoding="utf-8")

src, cust_path, out = sys.argv[1:4]

DROP = [
    "Tên khách hàng", "Email", "Điện thoại", "Địa chỉ (Khách hàng)", "Ngày sinh",
    "Người nhận", "Điện thoại (Người nhận)", "Địa chỉ (Người nhận)",
]
NOTE_COLS = ["Ghi chú", "Ghi chú giao hàng", "Ghi chú hàng hóa", "Ghi chú trạng thái giao hàng"]
PERSON = re.compile(r"(?i)^(a|anh|c|chi|chị|co|cô|chu|chú|ba|bà|ong|ông|thay|thầy|em|e|cậu|di|dì|bac|bác|o|út|ut)[\s.]+\S")
PHONE = re.compile(r"(?<!\d)(?:\+?84|0)[\s.\-]?\d(?:[\s.\-]?\d){7,9}(?!\d)")


def rows_of(path):
    wb = openpyxl.load_workbook(path, read_only=True)
    ws = wb.worksheets[0]
    it = ws.iter_rows(values_only=True)
    header = list(next(it))
    return header, [list(r) for r in it]


# Danh sách khách: tên -> mã, để thay tên khách xuất hiện trong ghi chú
ch, crows = rows_of(cust_path)
ci_code, ci_name, ci_phone = ch.index("Mã khách hàng"), ch.index("Tên khách hàng"), ch.index("Điện thoại")
name_to_code = {}
phones = set()
for r in crows:
    name = (r[ci_name] or "").strip()
    # Chỉ thay tên có danh xưng người; khách lưu bằng tên địa điểm ("gần xưởng", "chợ Châu Phú")
    # là thông tin giao hàng, giữ nguyên.
    if len(name) >= 5 and PERSON.match(name):
        name_to_code.setdefault(name.lower(), r[ci_code])
    for p in re.findall(r"\d{9,11}", str(r[ci_phone] or "")):
        phones.add(p)
# Tên dài thay trước để "Anh Tư Kênh" không bị "Anh Tư" thay mất một nửa
name_res = [
    (re.compile(r"(?<!\w)" + re.escape(n) + r"(?!\w)", re.IGNORECASE), f"[KH:{c}]")
    for n, c in sorted(name_to_code.items(), key=lambda x: -len(x[0]))
]

header, rows = rows_of(src)
idx = {h: i for i, h in enumerate(header)}
i_code, i_name = idx["Mã khách hàng"], idx["Tên khách hàng"]
stats = Counter()

for r in rows:
    own_name = (r[i_name] or "").strip()
    if not r[i_code]:
        stats["dòng không có mã khách"] += 1
    for col in NOTE_COLS:
        i = idx[col]
        v = r[i]
        if not isinstance(v, str) or not v:
            continue
        new, n = PHONE.subn("[SĐT]", v)
        stats["SĐT thay trong ghi chú"] += n
        if own_name and len(own_name) >= 3:
            new, n = re.subn(r"(?<!\w)" + re.escape(own_name) + r"(?!\w)",
                             f"[KH:{r[i_code] or 'khach-le'}]", new, flags=re.IGNORECASE)
            stats["tên khách của chính đơn thay trong ghi chú"] += n
        for rx, rep in name_res:
            new, n = rx.subn(rep, new)
            stats["tên khách khác thay trong ghi chú"] += n
        r[i] = new

keep = [i for i, h in enumerate(header) if h not in DROP]
wb = openpyxl.Workbook()
ws = wb.active
ws.title = "Chi tiết hóa đơn"
ws.append([header[i] for i in keep])
for r in rows:
    ws.append([r[i] for i in keep])
wb.save(out)

# Kiểm lại: không còn SĐT khách, không còn tên khách trong file ra
leftover_phone = leftover_name = 0
for r in rows:
    text = " ".join(str(r[i]) for i in keep if r[i] is not None)
    digits = re.findall(r"\d{9,11}", re.sub(r"[\s.\-]", "", text))
    leftover_phone += sum(1 for d in digits if d in phones)
    own = (r[i_name] or "").strip()
    if own and len(own) >= 3 and own.lower() in text.lower():
        leftover_name += 1

print("số dòng:", len(rows), "| cột bỏ:", len(DROP), "| cột giữ:", len(keep))
for k, v in stats.items():
    print(f"{k}: {v}")
print("kiểm lại - SĐT khách còn sót:", leftover_phone)
print("kiểm lại - dòng còn tên khách của chính đơn:", leftover_name)
