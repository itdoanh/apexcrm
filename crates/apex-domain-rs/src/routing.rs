//! Chọn chính sách hiệu lực và nút đích theo cây tổ chức (`docs/03`, mục 2.2 và 3).
//!
//! Module này không truy cập I/O. Dữ liệu cây và chính sách được nạp từ DB
//! rồi truyền vào dưới dạng giá trị thuần.

use crate::error::DomainError;
use crate::policy::{DistributionPolicy, Level};

/// Một nút trong cây tổ chức, đã chuẩn hóa để dùng cho định tuyến.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct OrgNode {
    pub id: i64,
    /// Đường dẫn ltree dạng `t1.d2.b3`, dùng để kiểm tra quan hệ tổ tiên.
    pub path: String,
    pub level: Level,
    pub is_active: bool,
    pub receive_blocked: bool,
}

/// Một chính sách gắn với một nút phạm vi và nguồn cụ thể (hoặc mọi nguồn).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ScopedPolicy {
    pub scope_node_id: i64,
    pub scope_path: String,
    /// `None` nghĩa là áp dụng cho mọi nguồn (`ALL_SOURCES`).
    pub source_id: Option<i64>,
    pub policy: DistributionPolicy,
}

/// Trả true nếu `ancestor` là tổ tiên hoặc chính nó của `path` (ngữ nghĩa `@>` của ltree).
pub fn is_ancestor_or_self(ancestor: &str, path: &str) -> bool {
    if ancestor == path {
        return true;
    }
    path.len() > ancestor.len()
        && path.starts_with(ancestor)
        && path.as_bytes()[ancestor.len()] == b'.'
}

/// Chọn chính sách hiệu lực cho một nút đang truy cập.
///
/// Duyệt từ gốc xuống nút hiện tại. Với mỗi tổ tiên, chính sách có `source_id`
/// cụ thể thắng chính sách `ALL_SOURCES` cùng nút. Chính sách ở tổ tiên sâu hơn
/// được ưu tiên hơn tổ tiên nông hơn.
pub fn effective_policy<'a>(
    policies: &'a [ScopedPolicy],
    actor_path: &str,
    source_id: i64,
) -> Option<&'a ScopedPolicy> {
    let mut best: Option<&ScopedPolicy> = None;
    for p in policies {
        if !is_ancestor_or_self(&p.scope_path, actor_path) {
            continue;
        }
        let khop_nguon = match p.source_id {
            Some(id) => id == source_id,
            None => true,
        };
        if !khop_nguon {
            continue;
        }
        best = match best {
            None => Some(p),
            Some(cur) => {
                let depth_p = p.scope_path.matches('.').count();
                let depth_cur = cur.scope_path.matches('.').count();
                // Ưu tiên nguồn cụ thể, sau đó đến chính sách sâu hơn.
                let p_specific = p.source_id.is_some();
                let cur_specific = cur.source_id.is_some();
                if (p_specific, depth_p) > (cur_specific, depth_cur) {
                    Some(p)
                } else {
                    Some(cur)
                }
            }
        };
    }
    best
}

/// Kiểm tra cấp `actor` có bị khóa bởi bất kỳ chính sách tổ tiên nào không.
///
/// Trả `ChinhSachBiKhoaBoiCapTren` nếu một tổ tiên (không phải chính nút đó) khóa cấp này.
pub fn check_locked_by_ancestor(
    policies: &[ScopedPolicy],
    actor_path: &str,
    actor_level: Level,
    source_id: i64,
) -> Result<(), DomainError> {
    for p in policies {
        if p.scope_path == actor_path {
            continue;
        }
        if !is_ancestor_or_self(&p.scope_path, actor_path) {
            continue;
        }
        if p.source_id.is_some_and(|id| id != source_id) {
            continue;
        }
        p.policy.check_not_locked(actor_level)?;
    }
    Ok(())
}

/// Chọn các nút đích hợp lệ: nằm trong cây con của `scope_path`, đúng `target_level`,
/// đang hoạt động và không bị chặn nhận dữ liệu. Sắp theo `id` để thứ tự ổn định.
pub fn valid_targets(nodes: &[OrgNode], scope_path: &str, target_level: Level) -> Vec<i64> {
    let mut ids: Vec<i64> = nodes
        .iter()
        .filter(|n| {
            is_ancestor_or_self(scope_path, &n.path)
                && n.level == target_level
                && n.is_active
                && !n.receive_blocked
        })
        .map(|n| n.id)
        .collect();
    ids.sort_unstable();
    ids
}

#[cfg(test)]
#[allow(clippy::unwrap_used)]
mod tests {
    use super::*;
    use crate::policy::RoutingMode;

    fn lv(v: u8) -> Level {
        Level::new(v).unwrap()
    }

    fn pol(mode: RoutingMode, target: u8, locked: &[u8]) -> DistributionPolicy {
        DistributionPolicy {
            routing_mode: mode,
            target_level: lv(target),
            locked_levels: locked.iter().map(|&v| lv(v)).collect(),
            allow_subordinate_auto_mode: false,
        }
    }

    #[test]
    fn tien_to_ltree_dung_theo_nhanh() {
        assert!(is_ancestor_or_self("t1.d2", "t1.d2"));
        assert!(is_ancestor_or_self("t1.d2", "t1.d2.b3"));
        // Tránh khớp nhầm tiền tố chuỗi: "t1.d2" không phải tổ tiên của "t1.d20".
        assert!(!is_ancestor_or_self("t1.d2", "t1.d20"));
        assert!(!is_ancestor_or_self("t1.d2.b3", "t1.d2"));
    }

    #[test]
    fn chinh_sach_nguon_cu_the_thang_mac_dinh_cung_nut() {
        let policies = vec![
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: None,
                policy: pol(RoutingMode::AutoRoundRobin, 2, &[]),
            },
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: Some(7),
                policy: pol(RoutingMode::AutoWeighted, 3, &[]),
            },
        ];
        let p = effective_policy(&policies, "t1.d2", 7).unwrap();
        assert_eq!(p.policy.routing_mode, RoutingMode::AutoWeighted);
        let p = effective_policy(&policies, "t1.d2", 8).unwrap();
        assert_eq!(p.policy.routing_mode, RoutingMode::AutoRoundRobin);
    }

    #[test]
    fn chinh_sach_o_tien_to_sau_hon_thang() {
        let policies = vec![
            ScopedPolicy {
                scope_node_id: 1,
                scope_path: "t1".into(),
                source_id: None,
                policy: pol(RoutingMode::AutoRoundRobin, 2, &[]),
            },
            ScopedPolicy {
                scope_node_id: 2,
                scope_path: "t1.d2".into(),
                source_id: None,
                policy: pol(RoutingMode::Manual, 3, &[]),
            },
        ];
        let p = effective_policy(&policies, "t1.d2.b3", 1).unwrap();
        assert_eq!(p.policy.routing_mode, RoutingMode::Manual);
    }

    #[test]
    fn cap_tren_khoa_cap_trung_gian_xuyen_tang() {
        // CEO (t1) khóa L3, L4 cho nguồn 7 ở nhánh GĐ Khối (t1.d2).
        let policies = vec![ScopedPolicy {
            scope_node_id: 2,
            scope_path: "t1.d2".into(),
            source_id: Some(7),
            policy: pol(RoutingMode::DirectPassthrough, 5, &[3, 4]),
        }];
        // Ban (L3) và Phòng (L4) dưới nhánh bị khóa.
        assert_eq!(
            check_locked_by_ancestor(&policies, "t1.d2.b3", lv(3), 7),
            Err(DomainError::ChinhSachBiKhoaBoiCapTren(3))
        );
        assert_eq!(
            check_locked_by_ancestor(&policies, "t1.d2.b3.p4", lv(4), 7),
            Err(DomainError::ChinhSachBiKhoaBoiCapTren(4))
        );
        // Nguồn khác không bị khóa.
        assert!(check_locked_by_ancestor(&policies, "t1.d2.b3", lv(3), 8).is_ok());
    }

    #[test]
    fn nut_tao_luat_khong_tu_khoa_minh() {
        let policies = vec![ScopedPolicy {
            scope_node_id: 2,
            scope_path: "t1.d2".into(),
            source_id: None,
            policy: pol(RoutingMode::AutoWeighted, 3, &[2]),
        }];
        // Chính GĐ Khối (L2) tạo luật nên không bị khóa bởi luật của chính mình.
        assert!(check_locked_by_ancestor(&policies, "t1.d2", lv(2), 1).is_ok());
    }

    #[test]
    fn loc_nut_dich_theo_cay_cap_va_trang_thai() {
        let node = |id: i64, path: &str, level: u8, active: bool, blocked: bool| OrgNode {
            id,
            path: path.into(),
            level: lv(level),
            is_active: active,
            receive_blocked: blocked,
        };
        let nodes = vec![
            node(10, "t1.d2.b3.p4.g5", 5, true, false),
            node(11, "t1.d2.b3.p4.g5b", 5, true, false),
            node(12, "t1.d2.b3.p4.g5c", 5, false, false),
            node(13, "t1.d2.b3.p4.g5d", 5, true, true),
            node(14, "t1.d2.b3", 3, true, false),
            node(15, "t1.x9.g5", 5, true, false),
        ];
        assert_eq!(valid_targets(&nodes, "t1.d2", lv(5)), vec![10, 11]);
    }
}
