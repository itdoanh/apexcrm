//! Động cơ phân bổ lead theo cây tổ chức.
//!
//! Ghép các quy tắc thuần trong `apex-domain-rs` với dữ liệu thật: nạp cây và
//! chính sách từ PostgreSQL, chọn đích bằng SWRR với trạng thái lưu trên Valkey.
//! Phát sự kiện Kafka và ghi chủ sở hữu lead nằm ngoài crate này.

#![forbid(unsafe_code)]
#![deny(clippy::unwrap_used, clippy::expect_used)]

pub mod consumer;
pub mod phan_bo;
pub mod state;
pub mod store;

use apex_domain_rs::{
    DistributionPolicy, DomainError, Level, OrgNode, RoutingMode, ScopedPolicy, SwrrState,
    WeightedTarget, routing,
};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

/// Lỗi của động cơ phân bổ. Thông báo tiếng Việt có dấu.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error(transparent)]
    Nghiep(#[from] DomainError),

    #[error("lỗi cơ sở dữ liệu: {0}")]
    CoSoDuLieu(#[from] sqlx::Error),

    #[error("lỗi Valkey: {0}")]
    Valkey(#[from] redis::RedisError),

    #[error("lỗi mã hóa trạng thái SWRR: {0}")]
    MaHoa(#[from] serde_json::Error),

    #[error("cập nhật trạng thái SWRR tranh chấp quá {0} lần, từ chối để tránh chọn sai nút")]
    XungDotCas(usize),

    #[error("không tìm thấy lead {0}")]
    LeadKhongTonTai(String),

    #[error("lead {lead} đã đổi phiên bản so với {mong_doi}, từ chối ghi đè")]
    LeadDoiPhienBan { lead: String, mong_doi: i32 },

    #[error("lead {lead} đã đổi chủ sở hữu, từ chối ghi đè")]
    ChuSoHuuDaDoi { lead: String },

    #[error("không tìm thấy nút {0} trong cây tổ chức")]
    NutKhongTonTai(i64),
}

/// Người đang giữ lead và cần chuyển xuống cấp dưới.
#[derive(Debug, Clone, Copy)]
pub struct Actor<'a> {
    pub tree_id: i64,
    pub node_id: i64,
    pub path: &'a str,
    pub level: Level,
}

/// Chọn nút đích cho một lead qua toàn bộ quy trình: nạp dữ liệu, kiểm khóa,
/// chọn chính sách, lọc đích hợp lệ, rồi SWRR với trạng thái lưu trên Valkey.
///
/// Chế độ `MANUAL` không dùng Valkey và trả `HoldForManual`.
pub async fn route(
    pool: &PgPool,
    valkey: &mut MultiplexedConnection,
    actor: Actor<'_>,
    source_id: i64,
) -> Result<Decision, Error> {
    let snap = store::load_tree(pool, actor.tree_id).await?;
    let req = Request {
        actor_path: actor.path,
        actor_level: actor.level,
        actor_node_id: actor.node_id,
        source_id,
        policies: &snap.policies,
        nodes: &snap.nodes,
    };

    routing::check_locked_by_ancestor(req.policies, req.actor_path, req.actor_level, source_id)?;
    let scoped = routing::effective_policy(req.policies, req.actor_path, source_id)
        .ok_or(DomainError::KhongCoDichHopLe)?;
    if scoped.policy.routing_mode == RoutingMode::Manual {
        return decide(&req, None).map_err(Error::from);
    }

    let valid = routing::valid_targets(&snap.nodes, &scoped.scope_path, scoped.policy.target_level);
    if valid.is_empty() {
        return Err(DomainError::KhongCoDichHopLe.into());
    }
    let targets = swrr_targets(&snap, scoped, &valid)?;
    let key = swrr_state_key(actor.tree_id, scoped, source_id);

    state::pick_with_state(valkey, &key, &targets, |st| {
        decide(&req, Some(st)).map_err(Error::from)
    })
    .await
}

/// Dựng danh sách đích có trọng số cho SWRR. Chỉ giữ nút hợp lệ.
///
/// `AUTO_WEIGHTED` lấy trọng số đã cấu hình và bỏ nút không có trọng số.
/// Các chế độ còn lại chia đều với trọng số 1.
fn swrr_targets(
    snap: &store::TreeSnapshot,
    scoped: &ScopedPolicy,
    valid: &[i64],
) -> Result<Vec<WeightedTarget>, Error> {
    let targets: Vec<WeightedTarget> = match scoped.policy.routing_mode {
        RoutingMode::AutoWeighted => {
            let configured = snap
                .weights
                .get(&(scoped.scope_node_id, scoped.source_id))
                .map(Vec::as_slice)
                .unwrap_or(&[]);
            configured
                .iter()
                .filter(|(node_id, weight)| *weight > 0 && valid.contains(node_id))
                .map(|&(node_id, weight)| WeightedTarget { node_id, weight })
                .collect()
        }
        _ => valid
            .iter()
            .map(|&node_id| WeightedTarget { node_id, weight: 1 })
            .collect(),
    };
    if targets.is_empty() {
        return Err(DomainError::KhongCoDichHopLe.into());
    }
    Ok(targets)
}

/// Khóa Valkey của trạng thái SWRR, theo cây, nút phạm vi và nguồn.
fn swrr_state_key(tree_id: i64, scoped: &ScopedPolicy, source_id: i64) -> String {
    let nguon = scoped
        .source_id
        .map_or_else(|| "ALL".to_owned(), |id| id.to_string());
    format!(
        "apex:dist:swrr:{tree_id}:{}:{nguon}:{source_id}",
        scoped.scope_node_id
    )
}

/// Kết quả một quyết định phân bổ.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Decision {
    /// Gán trực tiếp cho một nút đích.
    Assign { node_id: i64 },
    /// Giữ lại tại hộp chờ của cấp đang xử lý (chế độ thủ công).
    HoldForManual { holder_node_id: i64 },
}

/// Đầu vào của một quyết định phân bổ.
pub struct Request<'a> {
    pub actor_path: &'a str,
    pub actor_level: Level,
    pub actor_node_id: i64,
    pub source_id: i64,
    pub policies: &'a [ScopedPolicy],
    pub nodes: &'a [OrgNode],
}

/// Chọn đích cho một lead.
///
/// `state` là con trỏ SWRR của chính sách đang áp dụng, dựng từ đúng danh sách
/// đích trả về bởi `plan_targets`. Chế độ `AutoRoundRobin` dùng trọng số bằng 1
/// cho mọi đích. Chế độ `AutoWeighted` dùng trọng số trong `weights`.
///
/// Trả `KhongCoDichHopLe` nếu không có đích hợp lệ hoặc thiếu con trỏ.
pub fn decide(req: &Request<'_>, state: Option<&mut SwrrState>) -> Result<Decision, DomainError> {
    routing::check_locked_by_ancestor(
        req.policies,
        req.actor_path,
        req.actor_level,
        req.source_id,
    )?;

    let scoped = routing::effective_policy(req.policies, req.actor_path, req.source_id)
        .ok_or(DomainError::KhongCoDichHopLe)?;
    let policy: &DistributionPolicy = &scoped.policy;

    match policy.routing_mode {
        RoutingMode::Manual => Ok(Decision::HoldForManual {
            holder_node_id: req.actor_node_id,
        }),
        RoutingMode::AutoRoundRobin
        | RoutingMode::AutoWeighted
        | RoutingMode::DirectPassthrough => {
            let valid = routing::valid_targets(req.nodes, &scoped.scope_path, policy.target_level);
            if valid.is_empty() {
                return Err(DomainError::KhongCoDichHopLe);
            }
            let st = state.ok_or(DomainError::KhongCoDichHopLe)?;
            // Con trỏ phải được dựng từ đúng danh sách đích hợp lệ hiện tại.
            // Nếu cây đã đổi (nút bị khóa hoặc đổi cấp), trạng thái đã lỗi thời.
            let node_id = st.next_target();
            if !valid.contains(&node_id) {
                return Err(DomainError::KhongCoDichHopLe);
            }
            Ok(Decision::Assign { node_id })
        }
    }
}

/// Danh sách đích hợp lệ cho một chính sách, sắp theo `id`.
pub fn plan_targets(req: &Request<'_>) -> Result<Vec<i64>, DomainError> {
    let scoped = routing::effective_policy(req.policies, req.actor_path, req.source_id)
        .ok_or(DomainError::KhongCoDichHopLe)?;
    let targets = routing::valid_targets(req.nodes, &scoped.scope_path, scoped.policy.target_level);
    if targets.is_empty() {
        return Err(DomainError::KhongCoDichHopLe);
    }
    Ok(targets)
}

/// Dựng con trỏ SWRR chia đều (trọng số 1) cho các đích.
pub fn uniform_state(targets: &[i64]) -> Result<SwrrState, DomainError> {
    SwrrState::new(
        targets
            .iter()
            .map(|&node_id| WeightedTarget { node_id, weight: 1 })
            .collect(),
    )
}

/// Dựng con trỏ SWRR theo trọng số. `pairs` là `(node_id, weight)`.
pub fn weighted_state(pairs: &[(i64, u32)]) -> Result<SwrrState, DomainError> {
    SwrrState::new(
        pairs
            .iter()
            .map(|&(node_id, weight)| WeightedTarget { node_id, weight })
            .collect(),
    )
}

#[cfg(test)]
#[allow(clippy::unwrap_used)]
mod tests {
    use super::*;
    use apex_domain_rs::{DistributionPolicy, RoutingMode};

    fn lv(v: u8) -> Level {
        Level::new(v).unwrap()
    }

    fn policy(mode: RoutingMode, target: u8, locked: &[u8]) -> DistributionPolicy {
        DistributionPolicy {
            routing_mode: mode,
            target_level: lv(target),
            locked_levels: locked.iter().map(|&v| lv(v)).collect(),
            allow_subordinate_auto_mode: false,
        }
    }

    fn node(id: i64, path: &str, level: u8) -> OrgNode {
        OrgNode {
            id,
            path: path.into(),
            level: lv(level),
            is_active: true,
            receive_blocked: false,
        }
    }

    /// Cây: t1 (CEO) -> d2 (GĐ Khối) -> b3 (Ban) -> nhóm 5 (Sale) 10, 11, 12.
    fn cay() -> Vec<OrgNode> {
        vec![
            node(10, "t1.d2.b3.g5a", 5),
            node(11, "t1.d2.b3.g5b", 5),
            node(12, "t1.d2.b3.g5c", 5),
        ]
    }

    fn scoped(path: &str, id: i64, p: DistributionPolicy) -> ScopedPolicy {
        ScopedPolicy {
            scope_node_id: id,
            scope_path: path.into(),
            source_id: None,
            policy: p,
        }
    }

    #[test]
    fn round_robin_xoay_deu_qua_moi_nut() {
        let nodes = cay();
        let policies = vec![scoped(
            "t1.d2.b3",
            3,
            policy(RoutingMode::AutoRoundRobin, 5, &[]),
        )];
        let req = Request {
            actor_path: "t1.d2.b3",
            actor_level: lv(3),
            actor_node_id: 3,
            source_id: 1,
            policies: &policies,
            nodes: &nodes,
        };
        let ids = plan_targets(&req).unwrap();
        let mut st = uniform_state(&ids).unwrap();
        let mut dem = std::collections::HashMap::new();
        for _ in 0..30 {
            match decide(&req, Some(&mut st)).unwrap() {
                Decision::Assign { node_id } => *dem.entry(node_id).or_insert(0u32) += 1,
                other => panic!("kỳ vọng Assign, nhận {other:?}"),
            }
        }
        assert_eq!(dem.get(&10), Some(&10));
        assert_eq!(dem.get(&11), Some(&10));
        assert_eq!(dem.get(&12), Some(&10));
    }

    #[test]
    fn che_do_thu_cong_giu_lai_o_hop_cho() {
        let nodes = cay();
        let policies = vec![scoped("t1.d2.b3", 3, policy(RoutingMode::Manual, 5, &[]))];
        let req = Request {
            actor_path: "t1.d2.b3",
            actor_level: lv(3),
            actor_node_id: 3,
            source_id: 1,
            policies: &policies,
            nodes: &nodes,
        };
        assert_eq!(
            decide(&req, None),
            Ok(Decision::HoldForManual { holder_node_id: 3 })
        );
    }

    #[test]
    fn khoa_cap_tren_chan_quyet_dinh() {
        let nodes = cay();
        let policies = vec![
            scoped("t1.d2", 2, policy(RoutingMode::AutoRoundRobin, 5, &[3])),
            scoped("t1.d2.b3", 3, policy(RoutingMode::AutoRoundRobin, 5, &[])),
        ];
        let req = Request {
            actor_path: "t1.d2.b3",
            actor_level: lv(3),
            actor_node_id: 3,
            source_id: 1,
            policies: &policies,
            nodes: &nodes,
        };
        assert_eq!(
            decide(&req, None),
            Err(DomainError::ChinhSachBiKhoaBoiCapTren(3))
        );
    }

    #[test]
    fn khong_co_dich_hop_le_bao_loi() {
        let nodes = vec![node(10, "t9.x.g5", 5)];
        let policies = vec![scoped(
            "t1.d2.b3",
            3,
            policy(RoutingMode::AutoRoundRobin, 5, &[]),
        )];
        let req = Request {
            actor_path: "t1.d2.b3",
            actor_level: lv(3),
            actor_node_id: 3,
            source_id: 1,
            policies: &policies,
            nodes: &nodes,
        };
        let mut st = uniform_state(&[10]).unwrap();
        assert_eq!(
            decide(&req, Some(&mut st)),
            Err(DomainError::KhongCoDichHopLe)
        );
    }

    #[test]
    fn con_tro_loi_thoi_bi_phat_hien() {
        let nodes = cay();
        let policies = vec![scoped(
            "t1.d2.b3",
            3,
            policy(RoutingMode::AutoRoundRobin, 5, &[]),
        )];
        let req = Request {
            actor_path: "t1.d2.b3",
            actor_level: lv(3),
            actor_node_id: 3,
            source_id: 1,
            policies: &policies,
            nodes: &nodes,
        };
        // Con trỏ dựng từ nút 99 không có trong cây hiện tại.
        let mut st = uniform_state(&[99]).unwrap();
        assert_eq!(
            decide(&req, Some(&mut st)),
            Err(DomainError::KhongCoDichHopLe)
        );
    }

    #[test]
    fn trong_so_1_2_3_dung_ti_le() {
        let nodes = cay();
        let policies = vec![scoped(
            "t1.d2.b3",
            3,
            policy(RoutingMode::AutoWeighted, 5, &[]),
        )];
        let req = Request {
            actor_path: "t1.d2.b3",
            actor_level: lv(3),
            actor_node_id: 3,
            source_id: 1,
            policies: &policies,
            nodes: &nodes,
        };
        let mut st = weighted_state(&[(10, 1), (11, 2), (12, 3)]).unwrap();
        let mut dem = std::collections::HashMap::new();
        for _ in 0..600 {
            if let Decision::Assign { node_id } = decide(&req, Some(&mut st)).unwrap() {
                *dem.entry(node_id).or_insert(0u32) += 1;
            }
        }
        assert_eq!(dem.get(&10), Some(&100));
        assert_eq!(dem.get(&11), Some(&200));
        assert_eq!(dem.get(&12), Some(&300));
    }
}
