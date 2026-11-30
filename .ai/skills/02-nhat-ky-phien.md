# SKILL 02: NHẬT KÝ PHIÊN

## Mục đích

Mỗi phiên làm việc để lại một bản ghi đủ để người khác (hoặc AI ở phiên sau) tiếp tục mà không cần hỏi lại. Nhật ký ghi: yêu cầu, kế hoạch, việc đã làm, trạng thái.

Nhật ký phiên và skill `12-trang-thai-he-thong.md` là **hai tài liệu khác nhau, phải cập nhật cả hai**:

| Tài liệu | Ghi gì | Mức độ chi tiết |
|---|---|---|
| `.ai/logs/` | Quá trình: từng lượt yêu cầu, từng bước suy nghĩ kỹ thuật, từng lệnh đã chạy | **Rất chi tiết** |
| `.ai/skills/12-trang-thai-he-thong.md` | Kết quả: hệ thống sau phiên này đang ở trạng thái nào | Tóm tắt, có cấu trúc |

Nhật ký là bản ghi dòng thời gian. Skill 12 là ảnh chụp trạng thái. Cả hai đều bắt buộc.

## Vị trí và tên file

- Thư mục: `.ai/logs/`
- Định dạng: Markdown `.md`, UTF-8, tiếng Việt có dấu.
- Tên file: `YYYY-MM-DD_NN-tu-khoa-ngan.md`
  - `NN` là số thứ tự trong ngày, bắt đầu từ `01`.
  - Ví dụ: `2026-11-29_01-setup-he-thong.md`
- Mỗi phiên tạo một file mới. Khi tiếp tục cùng một việc trong phiên, cập nhật file đó, không tạo file trùng.

## Cấu trúc bắt buộc

```markdown
# NHẬT KÝ PHIÊN NN: TIÊU ĐỀ NGẮN

- Ngày:
- Trạng thái: Đang làm / Hoàn tất / Bị chặn
- Phạm vi:

## 1. Yêu cầu của người dùng
## 2. Cách hiểu và quyết định
## 3. Kế hoạch
## 4. Nhật ký thực hiện
## 5. Kiểm chứng
## 6. Việc còn lại và rủi ro
## 7. Cập nhật trạng thái hệ thống
```

## Quy tắc ghi

### 4.1. Quy tắc chung

- Ghi trước khi làm (kế hoạch), ghi trongi khi làm (tiến độ), ghi sau khi làm (kết quả).
- Không ghi "xong" khi chưa có kết quả kiểm chứng.
- Ghi lệnh và kết quả thật, không tóm tắt sai.
- Không ghi thông tin bí mật: token, mật khẩu, khóa, SĐT khách hàng thật. Nếu cần nhắc đến, chỉ ghi tên biến môi trường.
- Liệt kê câu hỏi đang chờ người dùng trả lời ở mục 6.

### 4.2. Quy tắc ghi CHI TIẾT (bắt buộc)

Mục 1 và mục 4 phải ghi **từng lượt yêu cầu** và **từng bước**, không gom thành một đoạn.

**Mục 1 — Yêu cầu của người dùng:**

- Mỗi lượt người dùng nhắn là một mục con riêng, đánh số theo thứ tự.
- Ghi **nguyên văn** lời yêu cầu trong dấu backtick.
- Ghi thời điểm nhận nếu biết (ví dụ "lượt 2, sau khi báo cáo xong lượt 1").
- Ghi rõ yêu cầu đó phát sinh thêm việc gì không.

```markdown
### Lượt 1 — "đọc tất cả các file liên quan, kiểm tra, xác định trạng thái hiện tại và làm, code tiếp các phần trong pj. Sau đó tạo 1 file trong ai skills chuyên ghi về trạng thái hệ thống hiện tại"

**Ý nghĩa đã hiểu:**
1. Kiểm kê toàn bộ dự án, xác định trạng thái hiện tại mỗi phân hệ.
2. Tiếp tục code phần còn thiếu của Giai đoạn 1.
3. Tạo skill ghi trạng thái hệ thống, bắt buộc cập nhật sau mỗi phiên.
4. Nhật ký phải ghi chi tiết hơn.

**Việc phát sinh:** chọn `services/gateway-bff` làm phần tiếp theo vì Nginx đang trỏ tới nó mà service chưa tồn tại → lỗi 502.
```

**Mục 4 — Nhật ký thực hiện:**

- Mỗi bước làm là một mục con, theo thứ tự thời gian.
- Ghi **lệnh đã chạy** và **kết quả thật** (kể cả khi lỗi).
- Ghi **suy nghĩ kỹ thuật**: vì sao chọn cách này, vì sao bỏ cách kia.
- Ghi rõ **file nào tạo/sửa**.
- Ghi cả những lần thử sai và cách sửa, không chỉ ghi kết quả cuối.

```markdown
### Bước 12 — 17:40 — Viết `internal/transport/httpapi/proxy.go`

**Suy nghĩ kỹ thuật:** Handler cần 4 thứ: bảng định tuyến, bộ xác minh token, bộ giới hạn tần suất, nơi đọc `token_version`. Để test không cần dựng Valkey, định nghĩa interface `RateLimiter` và `TokenVersionStore` trong package `httpapi`, rồi `valkeycache.RateLimiter` kế thừa interface đó.

**Lệnh:** `go build ./...`
**Kết quả:** lỗi `undefined: slog` ở `proxy.go:43` — thiếu import `log/slog`.

**Sửa:** thêm `"log/slog"` vào khối import.

**Lệnh:** `go build ./...` → lỗi `h.writeProblem undefined` (8 chỗ).
**Nguyên nhân:** `writeProblem` được viết là method của `*Handler` nhưng lớp phục hồi panic dùng ở mức package.
**Sửa:** đổi thành hàm ở mức package trong `problem.go`, lấy `h.writeProblem(...)` ra khỏi `proxy.go`.

**Lệnh:** `go build ./...` → thành công.
```

**Mục 7 — Cập nhật trạng thái hệ thống:**

Ghi lại những gì đã thay đổi trong `.ai/skills/12-trang-thai-he-thong.md` trong phiên này. Nếu không có gì thay đổi, ghi rõ "không có thay đổi trạng thái hệ thống".

```markdown
### Đã cập nhật `.ai/skills/12-trang-thai-he-thong.md`

- Thêm mục 2.1 mô tả `services/gateway-bff`: cấu trúc mã, bảng định tuyến, biến môi trường, số đo.
- Thêm mục 7 lệch so với thiết kế: thiếu cột `token_version` ở IAM, `PortalFor` bị lặp ở 2 service.
- Cập nhật mục 9 lịch sử thay đổi.
```

## Mức độ chi tiết mong đợi

| Mục | Mức độ |
|---|---|
| 1. Yêu cầu | Từng lượt, nguyên văn, kèm cách hiểu và việc phát sinh |
| 2. Cách hiểu và quyết định | Từng quyết định kỹ thuật, kèm lý do và phương án bị loại |
| 3. Kế hoạch | Bảng bước / nội dung / trạng thái |
| 4. Nhật ký thực hiện | Từng bước, có lệnh và kết quả thật, có cả lần sai |
| 5. Kiểm chứng | Từng lệnh kiểm chứng và kết quả; ghi rõ phần **chưa** kiểm chứng |
| 6. Việc còn lại | Danh sách cụ thể, kèm câu hỏi đang chờ |
| 7. Cập nhật trạng thái | Liệt kê thay đổi trong skill 12 |

## Liên kết

- Skill `00` quy định khi nào phải cập nhật nhật ký.
- Skill `12` là nơi ghi trạng thái hệ thống sau mỗi phiên.
- Skill `10` quy định việc commit nhật ký. Nhật ký thuộc phần AI nên không đẩy lên remote `apexfintech` (xem `10`).
