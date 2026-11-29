//! Trả lead đã nhận về kho số (`yeucau.md` §3.4.C, hành động `AUTO_RETURN_TO_POOL`).
//!
//! Lead trở lại kho với `pool_org_path` của nút nhận lại và `entered_pool_at` mới, để
//! thời gian chờ được tính lại từ đầu. `returned_count` tăng mỗi lần trả về, dùng cho
//! điểm ẩn (suy giảm chất lượng theo số lần bị trả).

use chrono::{DateTime, Utc};
use sqlx::PgPool;

use crate::{Error, NguoiGoi};

/// Hành động nhật ký khi lead được trả về kho.
pub const HANH_DONG_TRA_KHO: &str = "RETURN_POOL";
/// Sự kiện phát ra khi một lead được trả về kho.
pub const SU_KIEN_LEAD_DA_TRA: &str = "crm.pool.lead_returned";
/// Topic phát sự kiện kho số.
pub const TOPIC_KHO_SO: &str = "crm.pool.events";

/// Kết quả trả lead về kho.
#[derive(Debug, Clone)]
pub struct KetQuaTraKho {
    /// Lead đã trở lại kho.
    pub lead_id: String,
    /// Kho lead đã vào, dạng đường dẫn ltree.
    pub pool_org_path: String,
    /// Thời điểm vào kho mới.
    pub entered_pool_at: DateTime<Utc>,
    /// Số lần đã bị trả về kho, tính cả lần này.
    pub returned_count: i32,
}

/// Trả một lead đã nhận về kho số.
///
/// `pool_org_path` là nút kho nhận lại. Khi rỗng thì dùng kho của chính người trả,
/// tức là lead quay lại đúng nhóm đang làm việc.
///
/// Ràng buộc an toàn: chỉ chủ sở hữu hiện tại của lead mới được trả. Người khác
/// không thể đẩy lead ra khỏi danh sách chăm sóc của nhau.
///
/// Khi trả về kho thì ba cột chủ sở hữu bị xoá (`owner_user_id`,
/// `owner_org_node_id`, `owner_org_path`). Lead nằm kho là lead chưa ai nhận, nên
/// nếu giữ lại chủ sở hữu cũ thì người đó vẫn truy cập được lead đã trả, trái với
/// yêu cầu "xoá quyền truy cập" của `yeucau.md` §3.4.C. Ba cột này cho phép NULL
/// từ migration `0008`.
pub async fn tra_lead_ve_kho(
    leads: &PgPool,
    nguoi: &NguoiGoi,
    lead_id: &str,
    pool_org_path: &str,
    pool_priority_rank: Option<i16>,
) -> Result<KetQuaTraKho, Error> {
    // Đường dẫn kho phải nằm trong cây của người trả, nếu không thì một người có
    // thể đẩy lead sang kho của cây khác.
    let duong_dan_kho = if pool_org_path.trim().is_empty() {
        nguoi.org_path.clone()
    } else {
        pool_org_path.to_owned()
    };
    if duong_dan_kho != nguoi.org_path
        && !duong_dan_kho.starts_with(&format!("{}.", nguoi.org_path))
    {
        return Err(Error::KhongCoQuyenKho);
    }

    let mut tx = leads.begin().await?;

    let hang: Option<(String, DateTime<Utc>, i32)> = sqlx::query_as(
        r#"
        UPDATE leads
        SET is_in_pool = TRUE,
            pool_org_path = $4::text::ltree,
            pool_priority_rank = COALESCE($5::smallint, pool_priority_rank, 0),
            entered_pool_at = NOW(),
            claimed_at = NULL,
            owner_user_id = NULL,
            owner_org_node_id = NULL,
            owner_org_path = NULL,
            returned_count = returned_count + 1,
            status_version = status_version + 1,
            version = version + 1,
            updated_at = NOW()
        WHERE id = $1::uuid
          AND is_in_pool = FALSE
          AND owner_user_id = $2::uuid
        RETURNING id::text, entered_pool_at, returned_count
        "#,
    )
    .bind(lead_id)
    .bind(&nguoi.user_id)
    .bind(nguoi.org_node_id)
    .bind(&duong_dan_kho)
    .bind(pool_priority_rank)
    .fetch_optional(&mut *tx)
    .await?;

    let Some((lead_id, entered_pool_at, returned_count)) = hang else {
        tx.rollback().await?;
        return Err(Error::LeadKhongThuocSoHu {
            lead: lead_id.to_owned(),
        });
    };

    sqlx::query(
        r#"
        INSERT INTO pool_claim_activities (lead_id, actor_user_id, action, detail)
        VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
        "#,
    )
    .bind(&lead_id)
    .bind(&nguoi.user_id)
    .bind(HANH_DONG_TRA_KHO)
    .bind(
        serde_json::json!({
            "pool_org_path": duong_dan_kho,
            "org_path": nguoi.org_path,
            "returned_count": returned_count,
        })
        .to_string(),
    )
    .execute(&mut *tx)
    .await?;

    let (event_id, occurred_at): (String, String) = sqlx::query_as(
        r#"
        SELECT gen_random_uuid()::text,
               to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
        "#,
    )
    .fetch_one(&mut *tx)
    .await?;

    let phong_bi = serde_json::json!({
        "event_id": event_id,
        "event_type": SU_KIEN_LEAD_DA_TRA,
        "occurred_at": occurred_at,
        "payload": {
            "lead_id": lead_id,
            "tree_id": nguoi.tree_id,
            "returner_user_id": nguoi.user_id,
            "pool_org_path": duong_dan_kho,
            "returned_count": returned_count,
            "returned_at": occurred_at,
        }
    })
    .to_string();

    sqlx::query(
        r#"
        INSERT INTO outbox_events (event_id, event_type, topic, partition_key, payload)
        VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
        "#,
    )
    .bind(&event_id)
    .bind(SU_KIEN_LEAD_DA_TRA)
    .bind(TOPIC_KHO_SO)
    .bind(&lead_id)
    .bind(&phong_bi)
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;

    Ok(KetQuaTraKho {
        lead_id,
        pool_org_path: duong_dan_kho,
        entered_pool_at,
        returned_count,
    })
}
