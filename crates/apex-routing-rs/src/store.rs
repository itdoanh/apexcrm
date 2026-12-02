//! Nạp cây tổ chức và chính sách phân bổ từ PostgreSQL (`docs/03`, mục 2).
//!
//! Đọc `org_nodes` của IAM (cùng cơ sở dữ liệu), `distribution_policies`,
//! `distribution_policy_targets` và `distribution_node_blocks`. Cấp của một nút
//! lấy từ số đoạn của đường dẫn ltree: `t1.d2.b3` là cấp 3.

use std::collections::HashMap;

use apex_domain_rs::{DistributionPolicy, Level, OrgNode, RoutingMode, ScopedPolicy, StaffMember};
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
    /// Nhân sự cấp 6 có thể nhận data trực tiếp.
    ///
    /// Nhân sự cấp 6 **không phải nút cây tổ chức** — họ là người dùng thuộc
    /// một nút (nhóm). Bước cuối của dòng chảy dùng danh sách này để giao data
    /// tới đúng một nhân viên cụ thể.
    pub staff: Vec<StaffMember>,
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

    // Nhân sự cấp 6 có thể nhận data trực tiếp.
    //
    // Điều kiện lọc:
    // - Cấp 6 (nhân viên kinh doanh), đang hoạt động.
    // - Có `org_node_id` — tức thuộc một nút nhóm cụ thể.
    // - Nút nhóm không bị khóa nhận data (`distribution_node_blocks`).
    //
    // Nhân sự bị khóa nhận data vẫn được nêu trong `yeucau.md` §2.4: khối
    // Điều hành & Giám sát "khóa tạm thời quyền nhận data của nhân sự vi
    // phạm quy chế".
    let staff_rows: Vec<(String, i64, String)> = sqlx::query_as(
        r#"
        SELECT u.id::text, u.org_node_id, u.org_path::text
        FROM users u
        WHERE u.tree_id = $1
          AND u.level = 6
          AND u.is_active = TRUE
          AND u.org_node_id IS NOT NULL
          AND NOT EXISTS (SELECT 1 FROM distribution_node_blocks b
                          WHERE b.org_node_id = u.org_node_id)
        ORDER BY u.id
        "#,
    )
    .bind(tree_id)
    .fetch_all(pool)
    .await?;

    let staff = staff_rows
        .into_iter()
        .map(|(user_id, org_node_id, org_path)| StaffMember {
            user_id,
            org_node_id,
            org_path,
            weight: None,
        })
        .collect();

    Ok(TreeSnapshot {
        nodes,
        policies,
        weights,
        staff,
    })
}

/// Tìm quản lý trực tiếp đang hoạt động của một nút đích.
///
/// Trả `None` khi nút chưa gán quản lý, hoặc quản lý đã nghỉ việc (`is_active = FALSE`).
/// Mã người dùng trả dạng chuỗi UUID để tầng gọi ghi thẳng vào `leads` mà không cần crate `uuid`.
pub async fn find_direct_manager<'e, E>(executor: E, node_id: i64) -> Result<Option<String>, Error>
where
    E: sqlx::PgExecutor<'e>,
{
    let row: Option<(String,)> = sqlx::query_as(
        r#"
        SELECT u.id::text
        FROM org_nodes n
        JOIN users u ON u.id = n.manager_user_id
        WHERE n.id = $1 AND u.is_active = TRUE
        "#,
    )
    .bind(node_id)
    .fetch_optional(executor)
    .await?;
    Ok(row.map(|(id,)| id))
}

/// Tìm mã nút theo đường dẫn ltree trong một cây.
pub async fn node_id_by_path<'e, E>(
    executor: E,
    tree_id: i64,
    path: &str,
) -> Result<Option<i64>, Error>
where
    E: sqlx::PgExecutor<'e>,
{
    let row: Option<(i64,)> = sqlx::query_as(
        "SELECT id FROM org_nodes WHERE tree_id = $1 AND org_path = $2::text::ltree",
    )
    .bind(tree_id)
    .bind(path)
    .fetch_optional(executor)
    .await?;
    Ok(row.map(|(id,)| id))
}

/// Đường dẫn ltree của một nút.
pub async fn node_path<'e, E>(executor: E, node_id: i64) -> Result<Option<String>, Error>
where
    E: sqlx::PgExecutor<'e>,
{
    let row: Option<(String,)> =
        sqlx::query_as("SELECT org_path::text FROM org_nodes WHERE id = $1")
            .bind(node_id)
            .fetch_optional(executor)
            .await?;
    Ok(row.map(|(path,)| path))
}

/// Cấp của nút theo số đoạn ltree. Đường dẫn quá sâu trả lỗi cấp không hợp lệ.
pub(crate) fn level_from_path(path: &str) -> Result<Level, Error> {
    let depth = path.split('.').count();
    Level::new(u8::try_from(depth).unwrap_or(u8::MAX)).map_err(Error::from)
}

/// Chuyển cấp đọc từ DB sang `Level`. Giá trị ngoài 1..6 bị từ chối.
fn level_from_db(value: i16) -> Result<Level, Error> {
    Level::new(u8::try_from(value).unwrap_or(0)).map_err(Error::from)
}
