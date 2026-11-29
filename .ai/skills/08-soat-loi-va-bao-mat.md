# SKILL 08: SOÁT LỖI VÀ BẢO MẬT

Chạy trước mỗi commit và trước khi báo hoàn thành. Checklist này được dùng cho cả con người và AI.

## A. Soát lỗi tổng quát

- [ ] Build thành công từ sạch (không dùng cache cũ).
- [ ] Không còn `TODO`, `FIXME`, `XXX` không có mã theo dõi trong nhật ký.
- [ ] Không có hàm trả dữ liệu giả, `return nil, nil`, `return true` vô điều kiện, dữ liệu hard-code để qua test.
- [ ] Không có code chết, import thừa, biến không dùng.
- [ ] Mọi lỗi được xử lý hoặc trả ra có chủ đích, không bị nuốt.
- [ ] Không có `console.log`, `fmt.Println`, `println!`, `dbg!` còn lại trong code sản xuất.
- [ ] Mọi thay đổi có test, và test có kiểm chứng hành vi thật.

## B. Soát lỗi logic nghiệp vụ

- [ ] Đối chiếu với mục tương ứng trong `yeucau.md` (ghi số mục).
- [ ] Trạng thái chuyển đúng state machine. Không có đường chuyển trái phép.
- [ ] Phân quyền theo cây tổ chức: người không thuộc nhánh không đọc hoặc sửa được bản ghi.
- [ ] Override duyệt thay: có ghi audit với người duyệt và lý do.
- [ ] Mọi thao tác ghi có audit cùng transaction.
- [ ] Rate limit và cooldown được áp dụng đúng số liệu trong tài liệu.
- [ ] Trường hợp biên: danh sách rỗng, một phần tử, số lớn, giá trị âm, ký tự tiếng Việt có dấu, chuỗi Unicode tổ hợp.

## C. Soát lỗi tài chính và số liệu

- [ ] Không có `float64` hoặc `number` cho tiền và tỷ lệ.
- [ ] Làm tròn có quy định rõ, ghi trong code và test.
- [ ] Tổng các phần chia bằng tổng gốc (không mất hoặc thừa đồng).
- [ ] Số liệu có thể truy vết về bản ghi nguồn.

## D. Soát lỗi tiếng Việt và mã hóa

- [ ] Mọi file văn bản là UTF-8 không BOM, xuống dòng LF (`.editorconfig`, `.gitattributes`).
- [ ] Chuỗi hiển thị cho người dùng có dấu đầy đủ và đúng chính tả.
- [ ] Không có ký tự lỗi kiểu `Ã`, `Æ°`, `Ä`, `�` trong bất kỳ file nào. Xem quy trình kiểm tra trong `09`.
- [ ] Ngày giờ, tiền tệ hiển thị theo chuẩn Việt Nam.
- [ ] Tên file không có dấu hoặc ký tự đặc biệt gây lỗi trên Windows, Linux.

## E. Bảo mật

- [ ] Băm mật khẩu (nếu có) dùng **argon2id**. Không dùng bcrypt, scrypt, MD5, SHA thường cho mật khẩu. Tham số tối thiểu theo OWASP, ghi trong code và nhật ký. Quyết định của người dùng ngày 29/11/2026.
- [ ] Không có bí mật trong code, log, commit. Chạy `gitleaks detect` trước commit.
- [ ] `.env` không được commit. Chỉ `.env.example` không có giá trị thật.
- [ ] SQL dùng tham số hóa (`sqlc`, `sqlx`, placeholder). Không nối chuỗi SQL với dữ liệu người dùng.
- [ ] Input được validate tại biên: BFF, webhook, Excel import.
- [ ] Webhook có chữ ký `X-Apex-Signature` (HMAC-SHA256) được kiểm trước khi xử lý.
- [ ] Không log PII, token, mật khẩu.
- [ ] Phụ thuộc mới đã được kiểm tra (`govulncheck`, `cargo audit`, `npm audit`).
- [ ] Chống IDOR (BOLA): mọi ID từ client được kiểm tra quyền sở hữu trên server.
- [ ] Ảnh Docker dùng phiên bản cố định, không dùng `latest` trong sản xuất.
- [ ] Container không chạy quyền root khi có thể tránh được.
- [ ] Cổng database và Kafka không mở ra ngoài trong Compose sản xuất.

## F. Công cụ chạy soát lỗi

```
gofmt -l . ; go vet ./... ; golangci-lint run ; govulncheck ./...
cargo fmt --all -- --check ; cargo clippy --workspace -- -D warnings ; cargo audit
npm run typecheck ; npm run lint ; npm audit --omit=dev
gitleaks detect --source . --no-banner
```

Một công cụ chưa cài được thì cài, không bỏ qua. Ghi lệnh đã cài vào nhật ký.

## G. Khi phát hiện lỗi

1. Ghi lỗi vào nhật ký: triệu chứng, cách tái hiện, file và dòng.
2. Tìm nguyên nhân gốc, không sửa triệu chứng.
3. Sửa, thêm test hồi quy.
4. Chạy lại toàn bộ kiểm tra liên quan.
5. Ghi kết quả.

Nếu lỗi nằm ở thiết kế trong `docs/`, dừng và báo người dùng. Không tự đổi thiết kế.
