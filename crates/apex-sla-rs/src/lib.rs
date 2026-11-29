//! Động cơ SLA tự động (SLA Automation Engine).
//!
//! Theo `yeucau.md` §3.4.C và `docs/06-technology-stack.md` phân hệ 6.
//!
//! Ba nguyên tắc bắt buộc của crate này:
//! 1. **Hàng đợi trễ đơn nhất**: toàn bộ hẹn giờ nằm trong một SortedSet `sla:queue`
//!    của Valkey, điểm là `trigger_epoch_timestamp`. Không chia theo cây tổ chức, vì
//!    luật SLA có hiệu lực toàn hệ thống.
//! 2. **Pop nguyên tử**: worker dùng `ZPOPMIN` chứ không dùng `ZRANGEBYSCORE` + `ZREM`.
//!    Nhiều worker chạy song song sẽ không bao giờ lấy trùng một hẹn giờ.
//! 3. **Kiểm tra `status_version`**: trước khi chạy hành động, worker đối chiếu
//!    phiên bản trạng thái hiện tại của lead với phiên bản lúc hẹn giờ. Trạng thái
//!    đã đổi thì bỏ qua, không bắn nhầm cảnh báo cho trạng thái cũ.

#![forbid(unsafe_code)]
#![deny(clippy::unwrap_used, clippy::expect_used)]

pub mod action;
pub mod consumer;
pub mod queue;
pub mod rule;
pub mod worker;

use sqlx::PgPool;

/// Lỗi của động cơ SLA. Thông báo tiếng Việt có dấu.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("lỗi cơ sở dữ liệu: {0}")]
    CoSoDuLieu(#[from] sqlx::Error),

    #[error("lỗi Valkey: {0}")]
    Valkey(#[from] redis::RedisError),

    #[error("lỗi mã hóa nội dung hẹn giờ: {0}")]
    MaHoa(#[from] serde_json::Error),

    #[error("không tìm thấy lead {0}")]
    LeadKhongTonTai(String),

    #[error("không tìm thấy luật SLA {0}")]
    LuatKhongTonTai(i64),

    #[error("múi giờ không hợp lệ: {0}")]
    MuiGioKhongHopLe(String),

    #[error("múi giờ không hỗ trợ giờ hành chính: {0}")]
    MuiGioKhongHoTroGioHanhChinh(String),
}

/// Nhóm hỗ trợ giờ hành chính được hỗ trợ.
///
/// `Asia/Ho_Chi_Minh` là múi giờ của công ty. Múi giờ lưu cố định trong luật SLA để
/// không phụ thuộc múi giờ của máy chủ chạy worker.
pub const MUI_GIO_MAC_DINH: &str = "Asia/Ho_Chi_Minh";

/// Kết nối dùng chung cho các tác vụ SLA.
pub struct KếtNối {
    /// DB chứa bảng `leads`, `status_sla_rules`, `sla_trigger_log` và `outbox_events`.
    pub leads: PgPool,
}
