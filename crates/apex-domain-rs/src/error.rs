//! Lỗi nghiệp vụ của phân hệ phân bổ. Thông báo tiếng Việt có dấu.

use thiserror::Error;

#[derive(Debug, Clone, PartialEq, Eq, Error)]
pub enum DomainError {
    #[error("không có nút đích hợp lệ để nhận dữ liệu")]
    KhongCoDichHopLe,

    #[error("trọng số {0} nằm ngoài khoảng cho phép 1 đến {1}")]
    TrongSoKhongHopLe(u32, u32),

    #[error("nút đích {0} xuất hiện nhiều lần trong danh sách")]
    DichTrung(i64),

    #[error("cấp {0} không hợp lệ, phải nằm trong khoảng 1 đến 6")]
    CapKhongHopLe(u8),

    #[error("chế độ phân bổ không xác định: {0}")]
    CheDoKhongXacDinh(String),

    #[error("chính sách bị khóa bởi cấp trên (cấp {0} nằm trong danh sách khóa)")]
    ChinhSachBiKhoaBoiCapTren(u8),

    #[error("không tìm thấy nút {0} trong cây tổ chức")]
    NutKhongTonTai(i64),

    #[error("không tìm thấy nút có đường dẫn {0} trong cây tổ chức")]
    NutKhongTonTaiTheoDuongDan(String),

    #[error("dòng chảy phân bổ vượt quá {0} bước, có thể chính sách cấu hình sai")]
    DongChayQuaDai(usize),
}
