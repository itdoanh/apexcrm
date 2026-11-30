//! Đường ống nhật ký bất biến (Audit Pipeline).
//!
//! Theo `yeucau.md` §4.3 và `docs/06` phân hệ 8, đây là đầu cuối của đường ống
//! nhật ký bất biến:
//!
//! ```text
//! Go API ──> outbox_audit_events (PostgreSQL, cùng transaction nghiệp vụ)
//!                          │
//!                          │ FOR UPDATE SKIP LOCKED
//!                          ▼
//!              Rust audit poller ──batch insert──> ClickHouse audit.audit_logs
//!                          │
//!                          └── published_at = NOW() (chỉ sau khi ghi thành công)
//! ```
//!
//! Không còn chặng trung gian qua Kafka: crate Rust đọc thẳng bảng outbox của
//! PostgreSQL. Lý do nằm ở `docs/11-audit-pipeline.md`.
//!
//! Ba nguyên tắc bắt buộc:
//!
//! 1. **Chỉ ghi, không sửa**: crate này chỉ dùng `INSERT`. Tài khoản ClickHouse
//!    `apex_audit_writer` không có quyền `ALTER`, `UPDATE`, `DELETE` hay `DROP`,
//!    nên kể cả muốn thì cũng không sửa được dấu vết.
//! 2. **Gom lô**: sự kiện được gom trong bộ đệm rồi ghi một lần bằng `RowBinary`,
//!    giảm số lần gọi HTTP xuống ClickHouse.
//! 3. **Không mất dòng**: chỉ khi lô ghi thành công mới đánh dấu dòng outbox là
//!    đã ghi; lỗi thì thử lại, không bỏ qua.

#![forbid(unsafe_code)]
#![deny(clippy::unwrap_used, clippy::expect_used)]

pub mod batch;
pub mod event;
pub mod outbox;

pub use batch::{Batch, BatchWriter, ClickHouseWriter, DongAuditLog};
pub use event::{SU_KIEN_API_REQUEST, SuKienKiemToan};
pub use outbox::{BoDocOutbox, CauHinh, DongOutbox};

/// Lỗi của đường ống nhật ký kiểm toán.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("sự kiện kiểm toán không phải JSON hợp lệ: {0}")]
    Json(#[from] serde_json::Error),

    #[error("thiếu trường bắt buộc của sự kiện kiểm toán: {0}")]
    TruongThieu(String),

    #[error("lỗi cơ sở dữ liệu: {0}")]
    CoSoDuLieu(#[from] sqlx::Error),

    #[error("lỗi ClickHouse: {0}")]
    ClickHouse(#[from] clickhouse::error::Error),

    #[error("mã sự kiện kiểm toán không phải UUID hợp lệ: {0}")]
    Uuid(#[from] uuid::Error),
}
