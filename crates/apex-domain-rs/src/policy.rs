//! Mô hình chính sách phân bổ và quy tắc khóa cấp trên (`docs/03`, mục 2).

use crate::error::DomainError;

/// Cấp trong cây tổ chức, từ 1 (CEO) đến 6 (Nhân sự).
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord)]
pub struct Level(u8);

impl Level {
    pub fn new(value: u8) -> Result<Self, DomainError> {
        if (1..=6).contains(&value) {
            Ok(Self(value))
        } else {
            Err(DomainError::CapKhongHopLe(value))
        }
    }

    pub fn value(self) -> u8 {
        self.0
    }
}

/// Chế độ phân bổ tại một nút.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum RoutingMode {
    AutoRoundRobin,
    AutoWeighted,
    Manual,
    DirectPassthrough,
}

impl RoutingMode {
    pub fn parse(raw: &str) -> Result<Self, DomainError> {
        match raw {
            "AUTO_ROUND_ROBIN" => Ok(Self::AutoRoundRobin),
            "AUTO_WEIGHTED" => Ok(Self::AutoWeighted),
            "MANUAL" => Ok(Self::Manual),
            "DIRECT_PASSTHROUGH" => Ok(Self::DirectPassthrough),
            other => Err(DomainError::CheDoKhongXacDinh(other.to_owned())),
        }
    }
}

/// Chính sách phân bổ đã nạp từ `distribution_policies`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct DistributionPolicy {
    pub routing_mode: RoutingMode,
    pub target_level: Level,
    pub locked_levels: Vec<Level>,
    pub allow_subordinate_auto_mode: bool,
}

impl DistributionPolicy {
    /// Kiểm tra cấp `actor` có bị cấp trên khóa không.
    /// Trả lỗi `ChinhSachBiKhoaBoiCapTren` nếu cấp đó nằm trong `locked_levels`.
    pub fn check_not_locked(&self, actor: Level) -> Result<(), DomainError> {
        if self.locked_levels.contains(&actor) {
            return Err(DomainError::ChinhSachBiKhoaBoiCapTren(actor.value()));
        }
        Ok(())
    }
}
