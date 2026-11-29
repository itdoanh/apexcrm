//! Bốn hành động tự động của động cơ SLA (`yeucau.md` §3.4.C).
//!
//! 1. `NOTIFY_OWNER`: gửi cảnh báo cho Sales phụ trách.
//! 2. `NOTIFY_MANAGER`: gửi cảnh báo vượt cấp lên Trưởng nhóm.
//! 3. `AUTO_RETURN_TO_POOL`: tự động thu hồi lead về kho số, xoá quyền truy cập
//!    của sale đó tức thì.
//! 4. `ADJUST_HIDDEN_SCORE`: cộng/trừ điểm đánh giá ẩn của lead.
//!
//! Mọi hành động đều ghi lại sự kiện vào `outbox_events` để relay của service
//! Lead đẩy lên Kafka. Nhờ vậy hành động SLA vẫn nằm trong nguyên tắc
//! Zero-Omission Auditability: mọi thao tác đều có dấu vết.

use chrono::{DateTime, Utc};
use sqlx::PgPool;

use crate::rule::LuatSla;
use crate::{Error, rule};

/// Loại sự kiện phát ra khi SLA thông báo cho chủ sở hữu.
pub const SU_KIEN_THONG_BAO_CHU: &str = "crm.sla.notify_owner";
/// Loại sự kiện phát ra khi SLA thông báo cho quản lý.
pub const SU_KIEN_THONG_BAO_QUAN_LY: &str = "crm.sla.notify_manager";
/// Loại sự kiện phát ra khi SLA tự động thu hồi lead về kho.
pub const SU_KIEN_THAU_HOI_KHO: &str = "crm.sla.lead_reclaimed";
/// Loại sự kiện phát ra khi SLA điều chỉnh điểm ẩn.
pub const SU_KIEN_DIEU_CHINH_DIEM_AN: &str = "crm.sla.hidden_score_adjusted";
/// Topic phát toàn bộ sự kiện SLA.
pub const TOPIC_SLA: &str = "crm.sla.triggers";

/// Hành động nhật ký khi SLA tự động thu hồi lead về kho.
///
/// `yeucau.md` §3.4.C yêu cầu ghi log hệ thống `SYSTEM_SLA_RECLAIM`.
pub const HANH_DONG_THAU_HOI: &str = "SYSTEM_SLA_RECLAIM";

/// Kết quả chạy một hành động SLA.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct KetQuaHanhDong {
    /// Loại hành động đã chạy.
    pub action_type: String,
    /// Người nhận thông báo. `None` với hành động không gửi thông báo.
    pub nguoi_nhan: Option<String>,
    /// Đường dẫn kho lead được thu hồi về. `None` với hành động khác.
    pub pool_org_path: Option<String>,
    /// Điểm ẩn sau khi điều chỉnh. `None` với hành động khác.
    pub hidden_score: Option<i16>,
}

/// Thông tin lead cần cho hành động SLA, đọc từ bảng `leads`.
#[derive(Debug, Clone)]
pub struct LeadSla {
    pub id: String,
    pub tree_id: i64,
    pub status: String,
    pub status_version: i32,
    /// Chủ sở hữu hiện tại. `None` nghĩa là lead không có chủ (đang nằm kho).
    pub owner_user_id: Option<String>,
    /// Nút tổ chức của chủ sở hữu hiện tại.
    pub owner_org_node_id: Option<i64>,
    /// Đường dẫn tổ chức của chủ sở hữu hiện tại.
    pub owner_org_path: Option<String>,
    /// Điểm ẩn hiện tại. `None` nghĩa là chưa chấm điểm.
    pub hidden_score: Option<i16>,
    /// Lead đã trở thành khách hàng giao dịch hay chưa.
    pub is_converted_customer: bool,
}

/// Chạy hành động SLA tương ứng với luật.
///
/// Hàm nhận thông tin lead đã được xác thực bằng cách đối chiếu `status_version`
/// với bản ghi trong DB. Việc đối chiếu nằm ở tầng worker, không ở đây, vì chỉ
/// worker mới biết phiên bản trạng thái lúc hẹn giờ.
pub async fn chay_hanh_dong(
    leads: &PgPool,
    luat: &LuatSla,
    lead: &LeadSla,
    muc_kho: Option<&str>,
    thoi_diem: DateTime<Utc>,
) -> Result<KetQuaHanhDong, Error> {
    match luat.action_type.as_str() {
        rule::HANH_DONG_THONG_BAO_CHU => thong_bao(leads, luat, lead, muc_kho, thoi_diem).await,
        rule::HANH_DONG_THONG_BAO_QUAN_LY => {
            thong_bao_quan_ly(leads, luat, lead, muc_kho, thoi_diem).await
        }
        rule::HANH_DONG_TRA_VE_KHO => tra_ve_kho(leads, luat, lead, thoi_diem).await,
        rule::HANH_DONG_DIEU_CHINH_DIEM_AN => {
            dieu_chinh_diem_an(leads, luat, lead, thoi_diem).await
        }
        khac => Err(Error::CoSoDuLieu(sqlx::Error::Protocol(format!(
            "hành động SLA không hợp lệ: {khac}"
        )))),
    }
}

/// Ghi một sự kiện SLA vào outbox.
async fn ghi_su_kien(
    leads: &PgPool,
    su_kien_type: &str,
    khoa_phan_vung: &str,
    payload: serde_json::Value,
    thoi_diem: DateTime<Utc>,
) -> Result<(), Error> {
    let (event_id, occurred_at): (String, String) = sqlx::query_as(
        r#"
        SELECT gen_random_uuid()::text,
               to_char($1 AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
        "#,
    )
    .bind(thoi_diem)
    .fetch_one(leads)
    .await?;

    let phong_bi = serde_json::json!({
        "event_id": event_id,
        "event_type": su_kien_type,
        "occurred_at": occurred_at,
        "payload": payload,
    })
    .to_string();

    sqlx::query(
        r#"
        INSERT INTO outbox_events (event_id, event_type, topic, partition_key, payload)
        VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
        "#,
    )
    .bind(&event_id)
    .bind(su_kien_type)
    .bind(TOPIC_SLA)
    .bind(khoa_phan_vung)
    .bind(&phong_bi)
    .execute(leads)
    .await?;
    Ok(())
}

/// Hành động `NOTIFY_OWNER`: gửi cảnh báo cho Sales phụ trách.
async fn thong_bao(
    leads: &PgPool,
    luat: &LuatSla,
    lead: &LeadSla,
    muc_kho: Option<&str>,
    thoi_diem: DateTime<Utc>,
) -> Result<KetQuaHanhDong, Error> {
    let Some(nguoi) = lead.owner_user_id.clone() else {
        // Lead không có chủ sở hữu thì không có ai để thông báo. Không coi đây là lỗi.
        return Ok(KetQuaHanhDong {
            action_type: luat.action_type.clone(),
            nguoi_nhan: None,
            pool_org_path: None,
            hidden_score: None,
        });
    };
    ghi_su_kien(
        leads,
        SU_KIEN_THONG_BAO_CHU,
        &lead.id,
        serde_json::json!({
            "lead_id": lead.id,
            "tree_id": lead.tree_id,
            "recipient_user_id": nguoi,
            "rule_id": luat.id,
            "status_code": lead.status,
            "status_version": lead.status_version,
            "triggered_at": thoi_diem,
            "reason": muc_kho,
        }),
        thoi_diem,
    )
    .await?;
    Ok(KetQuaHanhDong {
        action_type: luat.action_type.clone(),
        nguoi_nhan: Some(nguoi),
        pool_org_path: None,
        hidden_score: None,
    })
}

/// Hành động `NOTIFY_MANAGER`: gửi cảnh báo vượt cấp lên Trưởng nhóm.
///
/// Người nhận là quản lý trực tiếp của nút tổ chức đang giữ lead. Nếu nút chưa
/// gán quản lý thì không có người nhận, hành động kết thúc mà không ghi sự kiện.
async fn thong_bao_quan_ly(
    leads: &PgPool,
    luat: &LuatSla,
    lead: &LeadSla,
    muc_kho: Option<&str>,
    thoi_diem: DateTime<Utc>,
) -> Result<KetQuaHanhDong, Error> {
    let Some(node_id) = lead.owner_org_node_id else {
        return Ok(KetQuaHanhDong {
            action_type: luat.action_type.clone(),
            nguoi_nhan: None,
            pool_org_path: None,
            hidden_score: None,
        });
    };
    let quan_ly: Option<(String,)> = sqlx::query_as(
        "SELECT manager_user_id::text FROM org_nodes WHERE id = $1 AND manager_user_id IS NOT NULL",
    )
    .bind(node_id)
    .fetch_optional(leads)
    .await?;

    let Some((quan_ly_id,)) = quan_ly else {
        return Ok(KetQuaHanhDong {
            action_type: luat.action_type.clone(),
            nguoi_nhan: None,
            pool_org_path: None,
            hidden_score: None,
        });
    };

    ghi_su_kien(
        leads,
        SU_KIEN_THONG_BAO_QUAN_LY,
        &lead.id,
        serde_json::json!({
            "lead_id": lead.id,
            "tree_id": lead.tree_id,
            "recipient_user_id": quan_ly_id,
            "owner_org_node_id": node_id,
            "rule_id": luat.id,
            "status_code": lead.status,
            "status_version": lead.status_version,
            "triggered_at": thoi_diem,
            "reason": muc_kho,
        }),
        thoi_diem,
    )
    .await?;
    Ok(KetQuaHanhDong {
        action_type: luat.action_type.clone(),
        nguoi_nhan: Some(quan_ly_id),
        pool_org_path: None,
        hidden_score: None,
    })
}

/// Hành động `AUTO_RETURN_TO_POOL`: tự động thu hồi lead về kho số.
///
/// Lead trở lại kho với `pool_org_path` của kho đích theo phạm vi cấu hình, và
/// `entered_pool_at` mới để thời gian chờ được tính lại từ đầu. `status_version`
/// tăng thêm một lần nữa để các hẹn giờ SLA cũ của chính lead này bị bỏ qua.
///
/// Quyền truy cập của sale bị xoá ngay: `owner_user_id` và đường dẫn chủ sở hữu
/// được đặt về NULL. Ràng buộc `chk_leads_pool_path` trong migration `0004` yêu
/// cầu lead nằm kho thì phải có `pool_org_path`, nên hai cột này được ghi đồng thời.
///
/// Ba cột chủ sở hữu cho phép NULL từ migration `0008`, vì lead nằm kho không có
/// chủ sở hữu. Không có migration đó thì lệnh `UPDATE` này sẽ bị PostgreSQL từ
/// chối vì vi phạm ràng buộc NOT NULL.
async fn tra_ve_kho(
    leads: &PgPool,
    luat: &LuatSla,
    lead: &LeadSla,
    thoi_diem: DateTime<Utc>,
) -> Result<KetQuaHanhDong, Error> {
    let pham_vi = luat.return_pool_scope.as_deref().unwrap_or("TEAM");
    let duong_dan_kho = doi_chieu_kho(leads, lead, pham_vi).await?;

    let mut tx = leads.begin().await?;

    let hang: Option<(String, i32)> = sqlx::query_as(
        r#"
        UPDATE leads
        SET is_in_pool = TRUE,
            pool_org_path = $2::text::ltree,
            pool_priority_rank = COALESCE(pool_priority_rank, 0),
            entered_pool_at = $3,
            claimed_at = NULL,
            owner_user_id = NULL,
            owner_org_node_id = NULL,
            owner_org_path = NULL,
            returned_count = returned_count + 1,
            status_version = status_version + 1,
            version = version + 1,
            updated_at = $3
        WHERE id = $1::uuid
          AND is_in_pool = FALSE
          AND is_converted_customer = FALSE
        RETURNING id::text, returned_count
        "#,
    )
    .bind(&lead.id)
    .bind(&duong_dan_kho)
    .bind(thoi_diem)
    .fetch_optional(&mut *tx)
    .await?;

    let Some((lead_id, returned_count)) = hang else {
        // Lead đã vào kho bởi một nguyên nhân khác, hoặc đã thành khách hàng giao
        // dịch. Không ghi nhật ký gì để tránh báo sai.
        tx.rollback().await?;
        return Ok(KetQuaHanhDong {
            action_type: luat.action_type.clone(),
            nguoi_nhan: None,
            pool_org_path: None,
            hidden_score: None,
        });
    };

    sqlx::query(
        r#"
        INSERT INTO lead_ownership_history
            (lead_id, from_user_id, to_user_id, to_org_node_id, to_org_path,
             change_type, counter_at_change, actor_user_id, detail, occurred_at)
        VALUES ($1::uuid, $2::uuid, NULL, NULL, NULL, 'SLA_RECLAIMED', 0, NULL, $3::jsonb, $4)
        "#,
    )
    .bind(&lead_id)
    .bind(&lead.owner_user_id)
    .bind(
        serde_json::json!({
            "rule_id": luat.id,
            "return_pool_scope": pham_vi,
            "pool_org_path": duong_dan_kho,
            "returned_count": returned_count,
        })
        .to_string(),
    )
    .bind(thoi_diem)
    .execute(&mut *tx)
    .await?;

    let (event_id, occurred_at): (String, String) = sqlx::query_as(
        r#"
        SELECT gen_random_uuid()::text,
               to_char($1 AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
        "#,
    )
    .bind(thoi_diem)
    .fetch_one(&mut *tx)
    .await?;

    let phong_bi = serde_json::json!({
        "event_id": event_id,
        "event_type": SU_KIEN_THAU_HOI_KHO,
        "occurred_at": occurred_at,
        "payload": {
            "lead_id": lead_id,
            "tree_id": lead.tree_id,
            "rule_id": luat.id,
            "return_pool_scope": pham_vi,
            "pool_org_path": duong_dan_kho,
            "previous_owner_user_id": lead.owner_user_id,
            "returned_count": returned_count,
            "triggered_at": occurred_at,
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
    .bind(SU_KIEN_THAU_HOI_KHO)
    .bind(TOPIC_SLA)
    .bind(&lead_id)
    .bind(&phong_bi)
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;

    Ok(KetQuaHanhDong {
        action_type: luat.action_type.clone(),
        nguoi_nhan: None,
        pool_org_path: Some(duong_dan_kho),
        hidden_score: None,
    })
}

/// Đổi phạm vi kho thành đường dẫn ltree cụ thể.
///
/// Phạm vi lấy từ đường dẫn tổ chức của chủ sở hữu hiện tại. Nếu lead không còn
/// chủ thì dùng kho gốc của cây.
async fn doi_chieu_kho(leads: &PgPool, lead: &LeadSla, pham_vi: &str) -> Result<String, Error> {
    let goc = lead
        .owner_org_path
        .as_deref()
        .and_then(|p| p.split('.').next())
        .map(str::to_owned)
        .unwrap_or_default();

    let duong_dan = match pham_vi {
        "COMPANY_ROOT" | "TREE" => goc,
        "DEPT" => lead
            .owner_org_path
            .as_deref()
            .and_then(|p| p.rsplit_once('.').map(|(cha, _)| cha.to_owned()))
            .unwrap_or_else(|| goc.clone()),
        "BLOCK" => {
            let mut phan = lead
                .owner_org_path
                .as_deref()
                .unwrap_or_default()
                .split('.')
                .map(str::to_owned)
                .collect::<Vec<String>>();
            // Cắt bớt hai cấp: khối nằm trên phòng.
            let do_dai = phan.len();
            if do_dai > 2 {
                phan.truncate(do_dai - 2);
            }
            if phan.is_empty() {
                goc.clone()
            } else {
                phan.join(".")
            }
        }
        // "TEAM" là mặc định: kho của chính nhóm đang giữ lead.
        _ => lead.owner_org_path.clone().unwrap_or_else(|| goc.clone()),
    };

    if duong_dan.trim().is_empty() {
        return Err(Error::CoSoDuLieu(sqlx::Error::Protocol(
            "không xác định được kho đích cho SLA".into(),
        )));
    }

    // Kiểm tra kho đích có tồn tại thật không. Nếu không tồn tại thì lead sẽ nằm
    // kho mà không ai nhìn thấy, đó là mất dữ liệu.
    let ton_tai: bool = sqlx::query_scalar(
        "SELECT EXISTS (SELECT 1 FROM org_nodes WHERE tree_id = $1 AND org_path = $2::text::ltree)",
    )
    .bind(lead.tree_id)
    .bind(&duong_dan)
    .fetch_one(leads)
    .await?;
    if !ton_tai {
        return Err(Error::CoSoDuLieu(sqlx::Error::Protocol(format!(
            "kho đích SLA không tồn tại: {duong_dan}"
        ))));
    }
    Ok(duong_dan)
}

/// Hành động `ADJUST_HIDDEN_SCORE`: cộng/trừ điểm đánh giá ẩn.
///
/// Điểm ẩn nằm trong khoảng 0-1000 (ràng buộc CHECK của migration `0004`), nên
/// kết quả được chặn trong khoảng đó.
async fn dieu_chinh_diem_an(
    leads: &PgPool,
    luat: &LuatSla,
    lead: &LeadSla,
    thoi_diem: DateTime<Utc>,
) -> Result<KetQuaHanhDong, Error> {
    let muc_tang = i32::from(luat.hidden_score_delta.unwrap_or(0));

    let mut tx = leads.begin().await?;
    let hang: Option<(Option<i16>,)> = sqlx::query_as(
        r#"
        UPDATE leads
        SET hidden_score = LEAST(1000, GREATEST(0, COALESCE(hidden_score, 0) + $2)),
            version = version + 1,
            updated_at = $3
        WHERE id = $1::uuid
        RETURNING hidden_score
        "#,
    )
    .bind(&lead.id)
    .bind(muc_tang)
    .bind(thoi_diem)
    .fetch_optional(&mut *tx)
    .await?;

    let Some((diem_moi,)) = hang else {
        tx.rollback().await?;
        return Err(Error::LeadKhongTonTai(lead.id.clone()));
    };

    let (event_id, occurred_at): (String, String) = sqlx::query_as(
        r#"
        SELECT gen_random_uuid()::text,
               to_char($1 AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
        "#,
    )
    .bind(thoi_diem)
    .fetch_one(&mut *tx)
    .await?;

    let phong_bi = serde_json::json!({
        "event_id": event_id,
        "event_type": SU_KIEN_DIEU_CHINH_DIEM_AN,
        "occurred_at": occurred_at,
        "payload": {
            "lead_id": lead.id,
            "tree_id": lead.tree_id,
            "rule_id": luat.id,
            "delta": muc_tang,
            "hidden_score": diem_moi,
            "triggered_at": occurred_at,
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
    .bind(SU_KIEN_DIEU_CHINH_DIEM_AN)
    .bind(TOPIC_SLA)
    .bind(&lead.id)
    .bind(&phong_bi)
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;

    Ok(KetQuaHanhDong {
        action_type: luat.action_type.clone(),
        nguoi_nhan: None,
        pool_org_path: None,
        hidden_score: diem_moi,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn ten_hanh_dong_khop_luat() {
        assert_eq!(rule::HANH_DONG_THONG_BAO_CHU, "NOTIFY_OWNER");
        assert_eq!(rule::HANH_DONG_THONG_BAO_QUAN_LY, "NOTIFY_MANAGER");
        assert_eq!(rule::HANH_DONG_TRA_VE_KHO, "AUTO_RETURN_TO_POOL");
        assert_eq!(rule::HANH_DONG_DIEU_CHINH_DIEM_AN, "ADJUST_HIDDEN_SCORE");
    }

    #[test]
    fn topic_sla_dung_theo_tai_lieu() {
        assert_eq!(TOPIC_SLA, "crm.sla.triggers");
    }
}
