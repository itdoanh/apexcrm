//! Giao thong bao tuc thoi (REALTIME).
//!
//! Theo `yeucau.md` §8.2 va `docs/05` §3.2, su kien giao tuc thoi:
//! - Ghi thang vao `user_notifications` (fan-out on write).
//! - KHONG ghi vao `notification_events`, vi bo gom se tao them mot thong bao trung.
//! - Phat su kien `crm.notifications.created` de frontend theo doi.
//!
//! Su kien `LEAD_ASSIGNED_TO_ME` luon di theo duong nay, vi no luon la REALTIME.

use chrono::{DateTime, Utc};
use sqlx::PgPool;
use uuid::Uuid;

use crate::Error;
use crate::chinh_sach::{self, CheDoGiao, ChinhSachHieuLuc};

/// Topic phat su kien thong bao da tao.
pub const TOPIC_THONG_BAO: &str = "crm.notifications.created";
/// Loai su kien thong bao da tao.
pub const SU_KIEN_THONG_BAO_TAO: &str = "crm.notifications.created";

/// Ket qua giao thong bao tuc thoi.
#[derive(Debug, Clone)]
pub struct KetQuaGiao {
    /// Id cua thong bao vua tao.
    pub id_thong_bao: Uuid,
    /// Id cua su kien da ghi vao outbox.
    pub id_su_kien: Uuid,
}

/// Giao mot su kien tuc thoi cho nguoi nhan.
///
/// Tra ve `None` khi che do giao khong phai REALTIME, hoac khi chinh sach tat
/// thong bao. Khi do su kien phai duoc gom, xem `crate::gom_tin`.
pub async fn giao_tuc_thoi(
    db: &PgPool,
    ma_su_kien: &str,
    nguoi_nhan: &str,
    duong_dan_to_chuc: &str,
    du_lieu: &serde_json::Value,
    bay: DateTime<Utc>,
) -> Result<Option<KetQuaGiao>, Error> {
    let chinh_sach_hieu_luc =
        chinh_sach::phan_giai(db, ma_su_kien, nguoi_nhan, duong_dan_to_chuc).await?;
    if !chinh_sach_hieu_luc.co_thong_bao {
        return Ok(None);
    }
    if chinh_sach_hieu_luc.che_do != CheDoGiao::ThucThi {
        return Ok(None);
    }
    Ok(Some(
        giao_thong_bao(
            db,
            ma_su_kien,
            nguoi_nhan,
            du_lieu,
            bay,
            &chinh_sach_hieu_luc,
        )
        .await?,
    ))
}

/// Ghi thong bao tuc thoi va su kien outbox trong cung transaction.
///
/// Hai thao tac cung transaction de tranh truong hop co thong bao nhung khong
/// co su kien, hoac co su kien nhung khong co thong bao.
pub async fn giao_thong_bao(
    db: &PgPool,
    ma_su_kien: &str,
    nguoi_nhan: &str,
    du_lieu: &serde_json::Value,
    bay: DateTime<Utc>,
    chinh_sach_hieu_luc: &ChinhSachHieuLuc,
) -> Result<KetQuaGiao, Error> {
    let id_thong_bao = Uuid::now_v7();
    let id_su_kien = Uuid::now_v7();
    let danh_muc = crate::gom_tin::danh_muc_thong_bao(ma_su_kien);
    let muc_uu_tien = crate::gom_tin::uu_tien_thong_bao(ma_su_kien);
    let (tieu_de, tom_tat) = crate::gom_tin::tom_tat_thong_bao_don(ma_su_kien, du_lieu);
    let du_lieu_thong_bao = serde_json::json!({
        "action_url": crate::gom_tin::duong_dan_hanh_dong(ma_su_kien),
        "batch_count": 1,
        "individual_events": 1,
        "event_data": du_lieu,
    });

    let mut tx = db.begin().await?;

    sqlx::query(
        r#"
        INSERT INTO user_notifications
            (id, recipient_user_id, category, event_code, priority, title, summary,
             payload_json, is_read, read_at, is_pinned, created_at)
        VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8::jsonb, FALSE, NULL, FALSE, $9)
        "#,
    )
    .bind(id_thong_bao)
    .bind(nguoi_nhan)
    .bind(danh_muc)
    .bind(ma_su_kien)
    .bind(muc_uu_tien)
    .bind(&tieu_de)
    .bind(&tom_tat)
    .bind(du_lieu_thong_bao.to_string())
    .bind(bay)
    .execute(&mut *tx)
    .await?;

    // Cap nhat bo dem chua doc theo danh muc, trong cung transaction.
    crate::gom_tin::tang_dem_chua_doc(&mut tx, nguoi_nhan, ma_su_kien).await?;

    let phong_bi = serde_json::json!({
        "event_id": id_su_kien,
        "event_type": SU_KIEN_THONG_BAO_TAO,
        "occurred_at": bay,
        "payload": {
            "notification_id": id_thong_bao,
            "user_id": nguoi_nhan,
            "event_code": ma_su_kien,
            "category": danh_muc,
            "priority": muc_uu_tien,
            "delivery_mode": chinh_sach_hieu_luc.che_do.as_str(),
            "channels": {
                "in_app": chinh_sach_hieu_luc.kenh.trong_app,
                "sound": chinh_sach_hieu_luc.kenh.am_thanh,
                "vibration": chinh_sach_hieu_luc.kenh.rung,
                "web_push": chinh_sach_hieu_luc.kenh.web_push,
                "mobile_push": chinh_sach_hieu_luc.kenh.mobile_push,
            },
            "created_at": bay,
        }
    });
    sqlx::query(
        r#"
        INSERT INTO outbox_events (event_id, event_type, topic, partition_key, payload)
        VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
        "#,
    )
    .bind(id_su_kien)
    .bind(SU_KIEN_THONG_BAO_TAO)
    .bind(TOPIC_THONG_BAO)
    .bind(nguoi_nhan)
    .bind(phong_bi.to_string())
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;

    Ok(KetQuaGiao {
        id_thong_bao,
        id_su_kien,
    })
}
