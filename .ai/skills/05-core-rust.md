# SKILL 05: CORE RUST

Áp dụng cho: `apex-routing-rs`, `apex-pool-rs`, `apex-sla-rs`, `apex-notify-rs`, `apex-audit-rs`, `apex-domain-rs`, `apex-core-rs` (WASM), `apex-mobile-core` (Phase 3).
Đọc cùng: `03`, `07`, `08`, `09`.

## Phiên bản và công cụ

- Rust stable mới nhất đã cài (máy hiện có rustc 1.98.1). Ghi `rust-version` trong `Cargo.toml` của workspace.
- Workspace Cargo ở thư mục gốc `crates/`. Mọi crate dùng chung phiên bản phụ thuộc qua `[workspace.dependencies]`.
- Định dạng: `cargo fmt --check` (bắt buộc).
- Lint: `cargo clippy --all-targets --all-features -- -D warnings` (bắt buộc, không cho cảnh báo).
- Kiểm thử: `cargo test`, `cargo nextest run` nếu đã cài.
- Kiểm tra kiểu SQL: `sqlx` với `query!` để kiểm tra lúc biên dịch. Cần `DATABASE_URL` hoặc `sqlx prepare` có file `.sqlx/` đã commit.
- Bảo mật phụ thuộc: `cargo audit` và `cargo deny`.
- Benchmark: `criterion`, dùng để kiểm chứng chỉ tiêu hiệu năng trong `docs/06`.

## Thư viện chuẩn của dự án

| Mục đích | Crate |
|---|---|
| Async runtime | `tokio` |
| SQL | `sqlx` (PostgreSQL) |
| Redis/Valkey | `redis` với feature `tokio-comp` |
| gRPC | `tonic`, `prost` |
| JSON | `serde`, `serde_json` |
| Tiền và tỷ lệ | `rust_decimal` |
| Lỗi | `thiserror` cho thư viện, `anyhow` chỉ ở binary |
| Log | `tracing`, `tracing-subscriber` |
| Thời gian | `chrono` hoặc `time`, chọn một và dùng nhất quán |

Thêm crate ngoài danh sách cần ghi lý do vào nhật ký.

## Quy tắc viết code

1. **Không có hàm giả.** Hàm chưa làm được phải trả lỗi có kiểu rõ ràng (`Error::NotImplemented`) và được đánh dấu trong nhật ký. Không trả giá trị mặc định để qua test.
2. **Kiểu dữ liệu đúng nghĩa.** Dùng newtype cho `LeadId`, `OrgPath`, `PhoneHash`. Dùng enum cho trạng thái. Không dùng `String` cho mọi thứ.
3. **Không `unwrap()` và `expect()`** trong code sản xuất. Chỉ cho phép trong test. Cấm bằng `#![deny(clippy::unwrap_used, clippy::expect_used)]` ở crate sản xuất.
4. **Không `unsafe`** nếu chưa có lý do ghi trong nhật ký và test kèm theo. Mỗi khối `unsafe` có chú thích `// SAFETY:`.
5. **Lỗi.** `thiserror` định nghĩa lỗi có ngữ nghĩa. Thông báo lỗi tiếng Việt có dấu. Không nuốt lỗi bằng `.ok()` khi lỗi có ý nghĩa nghiệp vụ.
6. **Không block trong async.** Không gọi I/O đồng bộ trong `async fn`. Tác vụ CPU nặng dùng `spawn_blocking`.
7. **Atomic claim và khóa.** Claim lead thực hiện theo đúng quy trình trong `docs/06` phân hệ 5: Lua check cooldown, rồi `UPDATE ... WHERE is_in_pool = TRUE` trong PostgreSQL. Phải có test đồng thời 500 claim cho kết quả 0 va chạm.
8. **SLA worker.** Dùng `ZPOPMIN` (không dùng `ZRANGEBYSCORE` rồi `ZREM`). Kiểm tra `status_version` trước khi thực thi action.
9. **Số thập phân.** Mọi tiền và tỷ lệ dùng `rust_decimal::Decimal`. Không dùng `f64`.
10. **SWRR.** Thuật toán nằm trong `apex-domain-rs`. Không sao chép sang crate khác. Có test kiểm chứng trọng số đúng với số lần lặp lớn.
11. **Không alloc thừa trong hot path** của phân bổ. Đo bằng `criterion` trước khi tối ưu, không tối ưu theo cảm tính.
12. **WASM.** Crate `apex-core-rs` biên dịch bằng `wasm-pack` hoặc `wasm-bindgen`, không đưa I/O vào. Kích thước gzip mục tiêu dưới 150 KB (`docs/06`), kiểm bằng script đo.

## Kiểm tra trước khi báo xong

```
cargo fmt --all -- --check
cargo clippy --workspace --all-targets -- -D warnings
cargo test --workspace
cargo audit
```

Chi tiết kiểm thử xem `07`.
