//! Động cơ thông báo đa tầng (`yeucau.md` §8, `docs/05`).
//!
//! Crate này gồm hai phần:
//! 1. **Bộ phân giải chính sách 3 tầng** (`chinh_sach`): đọc `notification_policies`
//!    và quyết định chế độ giao (REALTIME / DIGEST_5M / DIGEST_15M / DIGEST_HOURLY / OFF)
//!    cùng các kênh bật cho một người dùng và một mã sự kiện.
//! 2. **Bộ gom tin chống bão** (`gom_tin`): quét `notification_events` theo cửa sổ trượt,
//!    gom nhiều sự kiện cùng người nhận thành một thông báo, và đánh dấu sự kiện đã
//!    gom để không gom lần hai.
//!
//! Ba nguyên tắc bắt buộc:
//! 1. **Tầng 1 khóa tầng 2 và 3**: nếu chính sách `GLOBAL_ADMIN` có
//!    `lock_subordinate_override = TRUE` thì chính sách cá nhân bị bỏ qua hoàn toàn.
//! 2. **Tầng 2 khóa tầng 3**: nếu chính sách `ORG_NODE_ANCESTOR` khóa thì người dùng
//!    không tự đổi được chế độ giao.
//! 3. **Không gom sự kiện REALTIME**: sự kiện giao tức thời không được ghi vào
//!    `notification_events`, nếu ghi thì bộ gom sẽ tạo thông báo trùng.

#![forbid(unsafe_code)]
#![deny(clippy::unwrap_used, clippy::expect_used)]

pub mod chinh_sach;
pub mod consumer;
pub mod giao_ngay;
pub mod gom_tin;

/// `samsa::Error` không implement `std::error::Error`, nên không dùng `#[from]` của `thiserror`.
impl From<samsa::prelude::Error> for Error {
    fn from(value: samsa::prelude::Error) -> Self {
        Self::Kafka(value)
    }
}

/// Lỗi của động cơ thông báo. Thông báo tiếng Việt có dấu.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("lỗi cơ sở dữ liệu: {0}")]
    CoSoDuLieu(#[from] sqlx::Error),

    #[error("lỗi Kafka: {0}")]
    Kafka(samsa::prelude::Error),

    #[error("lỗi mã hóa nội dung sự kiện: {0}")]
    MaHoa(#[from] serde_json::Error),

    #[error("chính sách thông báo không hợp lệ: {0}")]
    ChinhSachKhongHopLe(String),

    #[error("sự kiện thông báo không hợp lệ: {0}")]
    SuKienKhongHopLe(String),
}
