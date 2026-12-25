"""Ẩn danh file KiotViet: thay thông tin khách bằng mã khách hàng.

Cần thư viện openpyxl (chỉ dùng cho công cụ này, không phải cho ứng dụng).
Cách chạy:
  python tools/an_danh_hoa_don.py <file hoa don goc> <file khach hang> <file ra>
  python tools/an_danh_hoa_don.py khach <file khach hang> <file ra>
Chỉ in ra số đếm, không in dữ liệu cá nhân.

Mã khách không đúng dạng KH + 6 chữ số (KiotViet cho đặt mã tùy ý; có khách lấy số điện thoại làm mã) được
thay bằng mã giả KHX + 5 chữ số, cùng một mã giả cho cùng một khách ở mọi file (sửa 23/12/2026).
"""
import re
import sys
from collections import Counter

import openpyxl
sys.stdout.reconfigure(encoding="utf-8")

MODE_CUST = len(sys.argv) > 1 and sys.argv[1] == "khach"
if MODE_CUST:
    cust_path, out = sys.argv[2:4]
else:
    src, cust_path, out = sys.argv[1:4]
GOOD_CODE = re.compile(r"^KH\d{6}$")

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
# Mã giả cho mã khác dạng: xếp theo mã gốc để chạy lại ra cùng mã giả.
odd = sorted({str(r[ci_code]).strip() for r in crows if r[ci_code] and not GOOD_CODE.match(str(r[ci_code]).strip())})
fake_code = {c: f"KHX{i + 1:05d}" for i, c in enumerate(odd)}


def safe_code(c):
    c = str(c).strip() if c else c
    if not c or GOOD_CODE.match(c):
        return c
    return fake_code.setdefault(c, f"KHX{len(fake_code) + 1:05d}")


name_to_code = {}
phones = set(re.sub(r"\D", "", c) for c in odd if re.sub(r"\D", "", c))
for r in crows:
    r[ci_code] = safe_code(r[ci_code])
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

if MODE_CUST:
    # File danh sách khách: giữ cấu trúc cột để thử phần nhập khách; tên, điện thoại, địa chỉ thay bằng giả.
    CUST_DROP_TEXT = {"Tên khách hàng": lambda r, n: f"Khách {r[ci_code]}",
                      "Điện thoại": lambda r, n: f"0900{n:06d}",
                      "SĐT (xuất HĐ)": lambda r, n: f"0901{n:06d}"}
    CUST_BLANK = ["Địa chỉ", "Khu vực giao hàng", "Phường/Xã", "Ngày sinh", "Email", "Facebook", "Ghi chú",
                  "Tên người mua (xuất HĐ)", "Tên công ty (xuất HĐ)", "Địa chỉ chi tiết (xuất HĐ)", "MST (xuất HĐ)",
                  "Số CCCD/CMND (xuất HĐ)", "Số hộ chiếu (xuất HĐ)", "Email (xuất HĐ)", "Số TK ngân hàng (xuất HĐ)"]
    cidx = {h: i for i, h in enumerate(ch)}
    stats = Counter()
    for n, r in enumerate(crows, 1):
        for col, fake in CUST_DROP_TEXT.items():
            i = cidx.get(col)
            if i is not None and r[i] not in (None, ""):
                r[i] = fake(r, n)
                stats[f"thay giả: {col}"] += 1
        for col in CUST_BLANK:
            i = cidx.get(col)
            if i is not None and r[i] not in (None, ""):
                # Địa chỉ: giữ là "có" để thử phần nhập, không giữ chữ thật
                r[i] = "[có]" if col == "Địa chỉ" else None
                stats[f"bỏ: {col}"] += 1
    wb = openpyxl.Workbook()
    ws = wb.active
    ws.title = "Danh sách khách hàng"
    ws.append(ch)
    for r in crows:
        ws.append(r)
    wb.save(out)
    left = sum(1 for r in crows for v in r if isinstance(v, str) and re.sub(r"\D", "", v) in phones and phones)
    left += sum(1 for r in crows for v in r if isinstance(v, str) and re.fullmatch(r"0\d{9}", v.strip())
                and not v.startswith(("0900", "0901")))
    print("số khách:", len(crows), "| mã khác dạng thay giả:", len(odd))
    for k, v in sorted(stats.items()):
        print(f"{k}: {v}")
    print("kiểm lại - ô còn giống số điện thoại thật:", left)
    sys.exit(0)

header, rows = rows_of(src)
idx = {h: i for i, h in enumerate(header)}
i_code, i_name = idx["Mã khách hàng"], idx["Tên khách hàng"]
stats = Counter()

for r in rows:
    if r[i_code] and not GOOD_CODE.match(str(r[i_code]).strip()):
        stats["mã khách khác dạng thay giả"] += 1
    r[i_code] = safe_code(r[i_code])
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
    # Ô nào còn nguyên dạng số điện thoại (kể cả cột mã) cũng tính là sót
    leftover_phone += sum(1 for i in keep if isinstance(r[i], str) and re.fullmatch(r"0\d{9}", r[i].strip()))
    own = (r[i_name] or "").strip()
    if own and len(own) >= 3 and own.lower() in text.lower():
        leftover_name += 1

print("số dòng:", len(rows), "| cột bỏ:", len(DROP), "| cột giữ:", len(keep))
for k, v in stats.items():
    print(f"{k}: {v}")
print("kiểm lại - SĐT khách còn sót:", leftover_phone)
print("kiểm lại - dòng còn tên khách của chính đơn:", leftover_name)
