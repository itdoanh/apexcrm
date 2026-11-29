# SKILL 01: TÀI LIỆU VÀ YÊU CẦU

## Mục đích

Bảo đảm mọi quyết định kỹ thuật bám sát đặc tả. AI không được bịa nghiệp vụ.

## Nguồn tài liệu, theo thứ tự ưu tiên

1. `yeucau.md`: Bản phân tích và thiết kế hệ thống (SAD v1.1), nguồn gốc cao nhất.
2. `docs/PENDING-QUESTIONS.md`: Trạng thái quyết định. Mục "ĐÃ QUYẾT" có hiệu lực. Mục "❓" là chưa quyết.
3. `docs/00` đến `docs/07`: Thiết kế chi tiết theo chủ đề.
   - `00` tóm tắt và roadmap
   - `01` nghiệp vụ
   - `02` tài khoản và cây tổ chức 6 cấp
   - `03` phân bổ data
   - `04` kho số và bảo mật
   - `05` thông báo
   - `06` công nghệ
   - `07` giao diện
4. `.ai/skills/`: Quy chuẩn thực hiện.

Khi tài liệu chi tiết mâu thuẫn với `yeucau.md`, lấy `yeucau.md` và ghi mâu thuẫn vào nhật ký để người dùng quyết.

## Cách tra cứu

- Dùng số mục trong tiêu đề, ví dụ `§3.2.A`, `§2.4.5`, `§8.3.1`, để tra đúng đoạn.
- Mọi tính năng được code phải truy vết được về một mục trong `yeucau.md` hoặc `docs/`. Ghi mã truy vết trong commit hoặc nhật ký, ví dụ `Ref: yeucau.md §3.2.B`.
- Nếu không tìm thấy mục nào liên quan, dừng và hỏi. Không tự suy diễn nghiệp vụ.

## Cách xử lý câu hỏi mở

- Câu hỏi trong `PENDING-QUESTIONS.md` có ô `❓` là chưa được quyết.
- Không chọn phương án thay người dùng. Có thể đề xuất "Recommended", nhưng phải chờ xác nhận.
- Trong lúc chờ, chỉ làm phần không phụ thuộc câu hỏi, và đánh dấu rõ phần bị chặn.

## Chuẩn đối chiếu nhanh các con số đã chốt

Các con số dưới đây lấy từ tài liệu, không được tự đổi:

- Link mời có TTL mặc định 30 ngày, cấu hình được theo link (Q2.1).
- Mã nhân viên giữ nguyên khi tái tuyển dụng. Mã dạng `APX-000182` (Q2.2).
- Cây tổ chức 6 cấp: CEO, Giám đốc, Quản lý Khối, Trưởng Ban, Quản lý Ban, Nhân viên (Q2.3 và `02`).
- Phân bổ có 4 chế độ: `AUTO_ROUND_ROBIN`, `AUTO_WEIGHTED`, `MANUAL`, `DIRECT_PASSTHROUGH` (Q3.1).
- Rate limit kho số 10 lượt mỗi 1 giờ (`06`, phân hệ 5).
- SLA chạy quét mỗi 1 giây, dùng ZPOPMIN (`06`, phân hệ 6).
- Audit log ClickHouse lưu 7 năm, user chỉ có INSERT và SELECT (`06`, phần 1.2).
- Số điện thoại chuẩn hóa E.164 và băm HMAC-SHA256 blind index (Q1.3).

Nếu gặp con số không có trong bảng này, tra `yeucau.md` trước khi dùng.

## Đầu ra bắt buộc khi làm một tính năng

1. Mục tài liệu liên quan (số mục, tên file).
2. Quy tắc nghiệp vụ được áp dụng, viết lại bằng lời của mình để chứng minh đã hiểu.
3. Phần nào còn chờ quyết định.
