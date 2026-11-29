# NHẬT KÝ PHIÊN 02: NGÔN NGỮ TIẾNG VIỆT VÀ MÃ HÓA UTF-8

- **Ngày:** 2026-11-29 (10:21)
- **Trạng thái:** Đã đưa vào skills `09-ngon-ngu-va-ma-hoa-tieng-viet.md`, `README.md`, và các skill liên quan.

## 1. Yêu cầu của người dùng

- Toàn hệ thống chỉ dùng tiếng Việt. Tài liệu, log, commit, thông báo lỗi hiển thị cho người dùng, giao diện đều tiếng Việt.
- Định dạng tiếng Việt phải đúng để tránh lỗi dấu và lỗi chữ, kể cả khi viết code.
- Chú thích trong code có thể dùng tiếng Anh hoặc tiếng Việt, tùy ý.

## 2. Cách hiểu và quyết định

- Tên biến, hàm, kiểu dữ liệu trong code dùng tiếng Anh ASCII. Lý do: tránh lỗi mã hóa trong toolchain, dễ tương thích với thư viện. Đây là quyết định kỹ thuật, không phải câu chữ người dùng nêu. Nếu người dùng muốn tên định danh tiếng Việt không dấu hoặc có dấu, cần xác nhận lại.
- Chuỗi hiển thị cho người dùng đặt trong file i18n `vi.json` (hoặc tương đương), luôn có dấu đầy đủ.
- Mọi file văn bản: UTF-8 không BOM, xuống dòng LF.

## 3. Trạng thái

- [x] Ghi nhận yêu cầu.
- [x] Thêm quy tắc vào `.ai/skills/09-ngon-ngu-va-ma-hoa-tieng-viet.md`.
- [x] Thêm vào chỉ mục `.ai/README.md` và quy trình `00-quy-trinh-lam-viec.md`.
- [ ] Kiểm tra lại toàn bộ file sau khi tạo xong, xác nhận không có lỗi mã hóa.
