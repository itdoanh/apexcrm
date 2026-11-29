# SKILL 02: NHẬT KÝ PHIÊN

## Mục đích

Mỗi phiên làm việc để lại một bản ghi đủ để người khác (hoặc AI ở phiên sau) tiếp tục mà không cần hỏi lại. Nhật ký ghi: yêu cầu, kế hoạch, việc đã làm, trạng thái.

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
Ghi nguyên ý, không diễn giải thêm. Mỗi lần người dùng bổ sung yêu cầu thì thêm mục mới kèm giờ.

## 2. Cách hiểu và quyết định
Giả định đã dùng, quyết định kỹ thuật, lý do.

## 3. Kế hoạch
Bảng: bước, nội dung, trạng thái (Chờ / Đang làm / Xong / Bị chặn).

## 4. Nhật ký thực hiện
Theo thời gian: giờ, việc đã làm, file đã tạo hoặc sửa, lệnh đã chạy, kết quả.

## 5. Kiểm chứng
Lệnh đã chạy và kết quả thật. Ghi rõ chưa kiểm chứng phần nào.

## 6. Việc còn lại và rủi ro
```

## Quy tắc ghi

- Ghi trước khi làm (kế hoạch), ghi trong khi làm (tiến độ), ghi sau khi làm (kết quả).
- Không ghi "xong" khi chưa có kết quả kiểm chứng.
- Ghi lệnh và kết quả thật, không tóm tắt sai.
- Không ghi thông tin bí mật: token, mật khẩu, khóa, SĐT khách hàng thật. Nếu cần nhắc đến, chỉ ghi tên biến môi trường.
- Liệt kê câu hỏi đang chờ người dùng trả lời ở mục 6.

## Liên kết

- Skill `00` quy định khi nào phải cập nhật nhật ký.
- Skill `10` quy định việc commit nhật ký. Nhật ký thuộc phần AI nên không đẩy lên remote `apexfintech` (xem `10`).
