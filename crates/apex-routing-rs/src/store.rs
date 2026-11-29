//! Nạp cây tổ chức và chính sách phân bổ từ PostgreSQL (`docs/03`, mục 2).
//!
//! Đọc `org_nodes` của IAM (cùng cơ sở dữ liệu), `distribution_policies`,
//! `distribution_policy_targets` và `distribution_node_blocks`. Cấp của một nút
//! lấy từ số đoạn của đường dẫn ltree: `t1.d2.b3` là cấp 3.

use std::collections::HashMap;

use apex_domain_rs::{DistributionPolicy, Level, OrgNode, RoutingMode, ScopedPolicy};
use sqlx::PgPool;

use crate::Error;

/// Khóa trọng số: `(nút phạm vi, nguồn)`.
type KhoaTrongSo = (i64, Option<i64>);
/// Danh sách `(nút đích, trọng số)` của một chính sách.
type DanhSachTrongSo = Vec<(i64, u32)>;
/// Một dòng chính sách đọc từ DB.
type DongChinhSach = (i64, String, Option<i64>, String, i16, Vec<i16>, bool);

/// Ảnh chụp cây và chính sách của một cây tổ chức tại một thời điểm.
#[derive(Debug, Clone)]
pub struct TreeSnapshot {
    pub nodes: Vec<OrgNode>,
    pub policies: Vec<ScopedPolicy>,
    /// Trọng số của chính sách `AUTO_WEIGHTED`, khóa theo `(nút phạm vi, nguồn)`.
    pub weights: HashMap<KhoaTrongSo, DanhSachTrongSo>,
}

/// Nạp toàn bộ cây, chính sách đang bật và trọng số của một cây tổ chức.
pub async fn load_tree(pool: &PgPool, tree_id: i64) -> Result<TreeSnapshot, Error> {
    let node_rows: Vec<(i64, String, bool, bool)> = sqlx::query_as(
        r#"
        SELECT n.id, n.org_path::text, n.is_active, (b.org_node_id IS NOT NULL)
        FROM org_nodes n
        LEFT JOIN distribution_node_blocks b ON b.org_node_id = n.id
        WHERE n.tree_id = $1
        ORDER BY n.id
        "#,
    )
    .bind(tree_id)
    .fetch_all(pool)
    .await?;

    let mut nodes = Vec::with_capacity(node_rows.len());
    for (id, path, is_active, receive_blocked) in node_rows {
        let level = level_from_path(&path)?;
        nodes.push(OrgNode {
            id,
            path,
            level,
            is_active,
            receive_blocked,
        });
    }

    let policy_rows: Vec<DongChinhSach> = sqlx::query_as(
        r#"
        SELECT scope_org_node_id, scope_org_path::text, source_id, routing_mode,
               target_level, locked_levels, allow_subordinate_auto_mode
        FROM distribution_policies
        WHERE tree_id = $1 AND is_active = TRUE
        ORDER BY id
        "#,
    )
    .bind(tree_id)
    .fetch_all(pool)
    .await?;

    let mut policies = Vec::with_capacity(policy_rows.len());
    for (
        scope_node_id,
        scope_path,
        source_id,
        routing_mode,
        target_level,
        locked_levels,
        allow_subordinate_auto_mode,
    ) in policy_rows
    {
        let locked_levels = locked_levels
            .into_iter()
            .map(level_from_db)
            .collect::<Result<Vec<Level>, Error>>()?;
        policies.push(ScopedPolicy {
            scope_node_id,
            scope_path,
            source_id,
            policy: DistributionPolicy {
                routing_mode: RoutingMode::parse(&routing_mode)?,
                target_level: level_from_db(target_level)?,
                locked_levels,
                allow_subordinate_auto_mode,
            },
        });
    }

    let weight_rows: Vec<(i64, Option<i64>, i64, i32)> = sqlx::query_as(
        r#"
        SELECT p.scope_org_node_id, p.source_id, t.target_node_id, t.weight
        FROM distribution_policy_targets t
        JOIN distribution_policies p ON p.id = t.policy_id
        WHERE p.tree_id = $1 AND p.is_active = TRUE
        ORDER BY p.id, t.target_node_id
        "#,
    )
    .bind(tree_id)
    .fetch_all(pool)
    .await?;

    let mut weights: HashMap<KhoaTrongSo, DanhSachTrongSo> = HashMap::new();
    for (scope_node_id, source_id, target_node_id, weight) in weight_rows {
        // Trọng số DB đã có CHECK 1..1000. Giá trị lỗi thành 0 và bị domain từ chối.
        let weight = u32::try_from(weight).unwrap_or(0);
        weights
            .entry((scope_node_id, source_id))
            .or_default()
            .push((target_node_id, weight));
    }

    Ok(TreeSnapshot {
        nodes,
        policies,
        weights,
    })
}

/// Cấp của nút theo số đoạn ltree. Đường dẫn quá sâu trả lỗi cấp không hợp lệ.
fn level_from_path(path: &str) -> Result<Level, Error> {
    let depth = path.split('.').count();
    Level::new(u8::try_from(depth).unwrap_or(u8::MAX)).map_err(Error::from)
}

/// Chuyển cấp đọc từ DB sang `Level`. Giá trị ngoài 1..6 bị từ chối.
fn level_from_db(value: i16) -> Result<Level, Error> {
    Level::new(u8::try_from(value).unwrap_or(0)).map_err(Error::from)
}
