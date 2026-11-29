# SKILL 09: NGÔN NGỮ TIẾNG VIỆT VÀ MÃ HÓA

## Quy tắc chung

Toàn bộ hệ thống dùng tiếng Việt: tài liệu, nhật ký, giao diện, thông báo lỗi, thông báo người dùng, nội dung email và thông báo, commit message, và mô tả pull request.

Chú thích trong code có thể viết bằng tiếng Anh hoặc tiếng Việt, tùy người viết. Không trộn cả hai trong cùng một câu chú thích.

## Phân loại: cái gì bắt buộc tiếng Việt, cái gì được phép tiếng Anh

| Loại | Ngôn ngữ | Ghi chú |
|---|---|---|
| Giao diện, thông báo người dùng, lỗi API trả client | Tiếng Việt có dấu | Bắt buộc |
| Tài liệu, nhật ký, skill | Tiếng Việt có dấu | Bắt buộc |
| Commit message | Tiếng Việt có dấu | Bắt buộc. Tiền tố kiểu Conventional Commits (`feat:`, `fix:`) được giữ bằng tiếng Anh vì là từ khóa công cụ |
| Chú thích trong code | Tiếng Anh hoặc tiếng Việt | Tùy ý |
| Tên biến, hàm, kiểu, file, package | Tiếng Anh, ASCII | Bắt buộc. Lý do: tương thích toolchain, không lỗi mã hóa trong đường dẫn và import |
| Tên bảng, cột, topic Kafka, tên biến môi trường | Tiếng Anh, `snake_case` hoặc `UPPER_SNAKE` | Bắt buộc |
| Log hệ thống (dành cho kỹ sư) | Tiếng Việt hoặc Anh | Chọn một và giữ nhất quán trong một service |
| Thông báo lỗi trong log kỹ thuật | Tiếng Việt | Khuyến nghị |

Tên định danh tiếng Việt không dấu (ví dụ `nguoiDung`) bị cấm. Chưa có quyết định của người dùng về việc cho phép tên định danh tiếng Việt, mặc định dùng tiếng Anh.

## Mã hóa và định dạng file

1. **UTF-8 không BOM** cho mọi file văn bản. Đã cấu hình trong `.editorconfig`.
2. **Xuống dòng LF.** Đã cấu hình trong `.gitattributes`. File `.ps1` là ngoại lệ dùng CRLF.
3. **Dựng chuỗi tiếng Việt bằng Unicode dựng sẵn (NFC).** Chuẩn hóa NFC trước khi so sánh, tìm kiếm, băm, hoặc lưu. Ví dụ `ệ` có thể là một ký tự (U+1EC7) hoặc hai ký tự (`e` + dấu). Phải chuẩn hóa về NFC để tránh tìm kiếm sai và trùng lặp.
4. **Không để lẫn bảng mã cũ** (TCVN3, VNI, VIQR) trong dữ liệu. Nếu nhận dữ liệu Excel cũ từ nguồn khác, chuyển sang Unicode trước khi lưu và ghi nhận trong nhật ký.
5. **Database**: PostgreSQL `UTF8`, collation hỗ trợ tiếng Việt, ví dụ `vi_VN.UTF-8` nếu có sẵn trên hệ điều hành, hoặc `C.UTF-8` kèm so sánh đã chuẩn hóa. Kiểm tra bằng truy vấn `SHOW server_encoding`.
6. **Tìm kiếm không dấu.** Ô tìm kiếm có thể nhập không dấu. Dùng hàm bỏ dấu đã kiểm thử trên tất cả ký tự tiếng Việt (đ, Đ, các thanh điệu). Không tự viết bảng thay thế thiếu sót.
7. **Sắp xếp tiếng Việt.** Sắp xếp theo tiếng Việt đúng thứ tự bảng chữ cái, không theo mã Unicode. Ví dụ `đ` đứng sau `d`.
8. **Ngày giờ.** Định dạng `dd/MM/yyyy HH:mm`, múi giờ `Asia/Ho_Chi_Minh`. Tiền tệ `1.234.567 ₫`, dùng dấu chấm cho hàng nghìn theo `vi-VN`.
9. **Số điện thoại.** Lưu E.164 (`+84...`). Hiển thị theo định dạng Việt Nam (`0901 234 567`) khi cần.

## Quy trình kiểm tra lỗi dấu (bắt buộc trước commit)

Chạy các lệnh sau để tìm dấu hiệu mojibake (chuỗi UTF-8 bị đọc sai bảng mã):

```powershell
# Tìm chuỗi mojibake phổ biến (khớp chuỗi UTF-8 bị đọc nhầm bảng mã Windows-1252)
$pat = '[\u00C3\u00C4][\u0080-\u00BF]|\u00C6\u00B0|\u00E1[\u00BA\u00BB][\u0080-\u00BF]|\u00E2\u20AC|\uFFFD'
Get-ChildItem -Recurse -File -Include *.md,*.go,*.rs,*.ts,*.tsx,*.sql,*.yml,*.py |
  Where-Object { $_.FullName -notmatch '\\\.git\\' } |
  Where-Object { [System.IO.File]::ReadAllText($_.FullName, [System.Text.Encoding]::UTF8) -cmatch $pat }
```

Lưu ý: một chuỗi mojibake có thể xuất hiện trong tài liệu như ví dụ (ví dụ trong chính skill này). Kết quả khớp phải được xem xét từng dòng, không tự động coi là lỗi.

Kiểm tra file có BOM hoặc CRLF không mong muốn:

```powershell
# Tìm file có BOM UTF-8 (EF BB BF)
Get-ChildItem -Recurse -File | Where-Object { $_.FullName -notmatch '\\\.git\\' } | ForEach-Object {
  $b = [System.IO.File]::ReadAllBytes($_.FullName)
  if ($b.Length -ge 3 -and $b[0] -eq 0xEF -and $b[1] -eq 0xBB -and $b[2] -eq 0xBF) { $_.FullName }
}
```

Mục tiêu: kết quả rỗng. Nếu có kết quả, sửa trước khi tiếp tục.

## Quy tắc viết nội dung tiếng Việt

- Viết đủ dấu. Không viết không dấu trong tài liệu, giao diện, thông báo.
- Dùng đúng thuật ngữ đã thống nhất trong `docs/`. Ví dụ: "Kho số", "Phân bổ", "Khóa / Xuyên tầng", "Nhân viên", "Trưởng Ban". Không tự đặt biệt danh.
- Câu ngắn, rõ chủ ngữ. Tránh viết tắt chưa định nghĩa lần đầu.
- Tên riêng và thuật ngữ kỹ thuật giữ nguyên tiếng Anh khi chuẩn (ví dụ "Kafka", "gRPC", "SWRR").

## Khi có dữ liệu hoặc file tiếng Việt từ bên ngoài

- Đọc file bằng UTF-8 rõ ràng. Trên PowerShell 5 dùng `Get-Content -Encoding UTF8`. PowerShell 7 mặc định đã là UTF-8.
- Không mở và lưu file bằng công cụ dùng bảng mã mặc định (ANSI/Windows-1252) trên Windows.
- Khi ghi file bằng PowerShell, dùng `Set-Content -Encoding utf8NoBOM` hoặc công cụ ghi file của Cursor. Không dùng `>` không chỉ định mã hóa.

## Kiểm chứng

Sau khi tạo hoặc sửa file tiếng Việt, mở lại file và kiểm tra ít nhất một chuỗi có dấu (ví dụ "Người dùng" và "Đường dẫn") để chắc chắn hiển thị đúng. Ghi kết quả vào nhật ký.
