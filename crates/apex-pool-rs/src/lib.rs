//! Động cơ kho số đa tầng.
//!
//! Kho số là bộ sưu tập lead được chia sẻ giữa các nhân sự, mỗi cấp tổ chức có một
//! kho riêng và kho cấp trên bao gồm kho của các cấp dưới (`yeucau.md` §3.3).
//!
//! Ba nguyên tắc bắt buộc của crate này:
//! 1. **Zero-Leakage**: danh sách kho số không bao giờ chứa SĐT thô. Số điện thoại chỉ
//!    được giải mã và trả về sau khi lần nhận thành công.
//! 2. **Atomic claim**: bộ đếm giới hạn nhận số tăng trong cùng một lệnh Lua, nên
//!    nhiều người bấm nhận cùng lúc không vượt hạn mức và không nhận trùng một lead.
//! 3. **BOLA guard ở tầng SQL**: điều kiện phạm vi kho nằm trong câu truy vấn, không
//!    kiểm tra quyền ở tầng ứng dụng rồi mới ghi.

#![forbid(unsafe_code)]
#![deny(clippy::unwrap_used, clippy::expect_used)]

pub mod claim;
pub mod grpc;
pub mod han_muc;
pub mod kho;
pub mod lua;
pub mod store;
pub mod tra_kho;

use sqlx::PgPool;

/// Lỗi của động cơ kho số. Thông báo tiếng Việt có dấu.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("lỗi cơ sở dữ liệu: {0}")]
    CoSoDuLieu(#[from] sqlx::Error),

    #[error("lỗi Valkey: {0}")]
    Valkey(#[from] redis::RedisError),

    #[error("lỗi mã hóa trạng thái kho: {0}")]
    MaHoa(#[from] serde_json::Error),

    #[error("không tìm thấy lead {0}")]
    LeadKhongTonTai(String),

    #[error("lead {lead} không còn nằm trong kho số")]
    LeadKhongTrongKho { lead: String },

    #[error("không tìm thấy nút tổ chức {0} trong cây")]
    NutKhongTonTai(i64),

    #[error("không tìm thấy cây tổ chức {0}")]
    CayKhongTonTai(i64),

    #[error("người gọi không có quyền truy cập kho số này")]
    KhongCoQuyenKho,

    #[error("lead {lead} không thuộc về người gọi nên không thao tác được")]
    LeadKhongThuocSoHu { lead: String },

    #[error("đã vượt hạn mức nhận số, thử lại sau {retry_after} giây")]
    VuotHanMuc { retry_after: i64 },

    #[error("người khác đang giữ lead này, thử lại sau {retry_after} giây")]
    TranhChap { retry_after: i64 },

    #[error("đã đạt trần số lead đang chăm sóc, không thể nhận thêm")]
    TranChamSocDaDat,

    #[error("dữ liệu mã hóa SĐT không hợp lệ")]
    DuLieuMaHoaHong,

    #[error("chưa cấu hình khóa giải mã SĐT")]
    ChuaCauHinhKhoa,
}

/// Người gọi API kho số, đã được xác thực ở tầng trên.
#[derive(Debug, Clone)]
pub struct NguoiGoi {
    pub user_id: String,
    pub tree_id: i64,
    pub org_node_id: i64,
    pub org_path: String,
    pub level: i32,
}

/// Cấu hình thời gian chờ cho một lần nhận số.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct ChinhSachHanMuc {
    /// Số lead tối đa được nhận trong một lần tích lũy.
    pub max_claims_per_burst: i32,
    /// Thời gian khóa sau khi chạm hạn mức, tính bằng giây.
    pub cooldown_duration_seconds: i64,
    /// Trần số lead đang chăm sóc. `None` là không giới hạn.
    pub max_active_leads_cap: Option<i32>,
}

impl Default for ChinhSachHanMuc {
    fn default() -> Self {
        Self {
            max_claims_per_burst: 10,
            cooldown_duration_seconds: 3600,
            max_active_leads_cap: None,
        }
    }
}

/// Kết quả một lần nhận lead thành công.
#[derive(Debug, Clone)]
pub struct LeadDaNhan {
    pub lead_id: String,
    /// Số điện thoại đã giải mã. Chỉ có sau khi nhận thành công.
    pub phone: String,
    pub alias_name: String,
    pub source_id: Option<i64>,
    pub status: String,
    pub tree_id: i64,
    pub owner_user_id: String,
    pub owner_org_node_id: i64,
    pub owner_org_path: String,
    pub entered_pool_at: Option<chrono::DateTime<chrono::Utc>>,
    pub returned_count: i32,
}

/// Kết quả thử nhận lead.
#[derive(Debug, Clone)]
pub enum KetQuaNhan {
    /// Nhận thành công.
    ThanhCong { lead: LeadDaNhan },
    /// Đã vượt hạn mức nhận số, cần chờ hết thời gian khóa.
    VuotHanMuc { retry_after: i64 },
    /// Người khác đang giữ lead này.
    TranhChap { retry_after: i64 },
    /// Đã đạt trần số lead đang chăm sóc.
    TranChamSocDaDat,
    /// Lead không còn trong kho số.
    KhongConTrongKho,
    /// Lead vẫn nằm trong kho số nhưng nằm ngoài phạm vi của người gọi.
    ///
    /// Phân biệt với `KhongConTrongKho` là cần thiết: cả hai đều khiến câu `UPDATE`
    /// không sửa được dòng nào, nhưng nguyên nhân khác nhau và người dùng cần biết
    /// mình có thể nhận lead khác hay không.
    NgoaiPhamVi,
    /// Người gọi chưa được cấp phạmvi kho nào.
    KhongCoQuyen,
}

/// Pool kết nối dùng chung cho các thao tác kho số.
pub struct KếtNối {
    pub leads: PgPool,
}
