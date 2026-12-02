//! Logic nghiệp vụ dùng chung cho các crate Rust.
//!
//! Thuật toán SWRR và quy tắc khóa cấp trên chỉ được viết ở đây.
//! Không sao chép sang crate khác (`skill 05`, `skill 03`).

#![forbid(unsafe_code)]
#![deny(clippy::unwrap_used, clippy::expect_used)]

pub mod error;
pub mod policy;
pub mod routing;
pub mod swrr;

pub use error::DomainError;
pub use policy::{DistributionPolicy, Level, RoutingMode};
pub use routing::{
    Buoc, ChinhSach, ChonDich, ChonNhanSu, ChonNhanSuDauTien, DongChay, KetThucDongChay, OrgNode,
    ScopedPolicy, StaffMember,
};
pub use swrr::{MAX_WEIGHT, SwrrState, WeightedTarget};
