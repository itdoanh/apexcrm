//! Consumer kiểm toán (Audit Consumer).
//!
//! Theo `yeucau.md` §4.3 và `docs/06` phân hệ 8, đây là đầu cuối của đường ống
//! nhật ký bất biến:
//!
//! ```text
//! Go API ──> outbox_audit_events (PostgreSQL) ──> relay ──> Kafka crm.audit.events
//!                                                              │
//!                                                              ▼
//!                                            Rust consumer ──> ClickHouse audit.audit_logs
//! ```
//!
//! Ba nguyên tắc bắt buộc:
//!
//! 1. **Chỉ ghi, không sửa**: consumer chỉ dùng `INSERT`. Tài khoản ClickHouse
//!    `apex_audit_writer` không có quyền `ALTER`, `UPDATE`, `DELETE` hay `DROP`,
//!    nên kể cả muốn thì cũng không sửa được dấu vết.
//! 2. **Gom lô**: sự kiện được gom trong bộ đệm rồi ghi một lần bằng `RowBinary`,
//!    giảm số lần gọi HTTP xuống ClickHouse.
//! 3. **Không mất dòng**: chỉ khi lô ghi thành công mới đánh dấu offset đã xử lý;
//!    lỗi thì thử lại, không bỏ qua.

#![forbid(unsafe_code)]
#![deny(clippy::unwrap_used, clippy::expect_used)]

pub mod batch;
pub mod consumer;
pub mod event;

pub use batch::{Batch, BatchWriter, ClickHouseWriter};
pub use consumer::{CauHinh, NHOM_CONSUMER, TOPIC_KIEM_TOAN, chay};
pub use event::{SU_KIEN_API_REQUEST, SuKienKiemToan};

/// Lỗi của consumer kiểm toán.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("sự kiện kiểm toán không phải JSON hợp lệ: {0}")]
    Json(#[from] serde_json::Error),

    #[error("thiếu trường bắt buộc của sự kiện kiểm toán: {0}")]
    TruongThieu(String),

    #[error("lỗi Kafka: {0}")]
    Kafka(samsa::prelude::Error),

    #[error("lỗi ClickHouse: {0}")]
    ClickHouse(#[from] clickhouse::error::Error),

    #[error("mã sự kiện kiểm toán không phải UUID hợp lệ: {0}")]
    Uuid(#[from] uuid::Error),
}

/// `samsa::Error` không implement `std::error::Error`, nên không dùng `#[from]` của `thiserror`.
impl From<samsa::prelude::Error> for Error {
    fn from(value: samsa::prelude::Error) -> Self {
        Self::Kafka(value)
    }
}
