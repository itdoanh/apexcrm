//! Bo gom tin chong bao thong bao (Digest Aggregator).
//!
//! Theo `yeucau.md` §8.2 va `docs/05` §3, khi chien dich marketing day hang
//! trăm data trong mot hai phut, thi duoc gom thanh mot the thong bao tong hop
//! thay vi ban tung the.
//!
//! Luu gom:
//! 1. Quet cac su kien chua gom va chua bi bo qua trong `notification_events`.
//! 2. Voi moi (nguoi nhan, ma su kien), phan giai chinh sach 3 tang de lay cua so
//!    gom. Neu che do giao la `OFF`, danh dau su kien la da bo qua.
//! 3. Gom cac su kien trong cua so gom thanh mot thong bao, ghi vao
//!    `user_notifications`, roi danh dau cac dong su kien da gom.
//!
//! Hai diem quan trong ve xu ly su kien "mo coi" (orphan):
//! - Cong quet theo cua so toi thieu (mac dinh 2 gio) de bat duoc su kien nam
//!   ngoai cua so gom cua chinh sach. Neu khong, su kien do se khong bao gio
//!   duoc gom va thong bao se mat.
//! - Neu su kien da qua han cua so gom thi van gom ngay voi so luong thuc te,
//!   thay vi cho event do nam lao trong hang doi.

use chrono::{DateTime, Duration, Utc};
use sqlx::PgPool;
use uuid::Uuid;

use crate::Error;
use crate::chinh_sach::{self, CheDoGiao, ChinhSachHieuLuc};

/// Topic phat su kien thong bao da tao.
pub const TOPIC_THONG_BAO: &str = "crm.notifications.created";
/// Loai su kien thong bao da tao.
pub const SU_KIEN_THONG_BAO_TAO: &str = "crm.notifications.created";

/// Cua so toi thieu de quet su kien, tinh theo gio.
///
/// Cua so nay phai LON hon cua so gom lon nhat (1 gio) de bat duoc su kien da
/// quay qua han cua so gom ma chinh sach hien tai. Mac dinh 2 gio cho chay bien
/// an toan khi chinh sach doi.
pub const CUA_SO_TOI_THIEU_GIO: i64 = 2;

/// Mot nhom su kien can gom, tim duoc tu bang quet.
#[derive(Debug, Clone)]
pub struct NhomCanGom {
    /// Ma su kien.
    pub ma_su_kien: String,
    /// Nguoi nhan.
    pub nguoi_dung_id: String,
    /// Duong dan to chuc cua nguoi nhan, dung de phan giai chinh sach tầng 2.
    pub duong_dan_to_chuc: String,
}

/// Tom tat mot vong quet.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct TomTat {
    /// So nhom duoc xu ly trong vong quet.
    pub so_nhom: usize,
    /// So thong bao duoc tao.
    pub so_thong_bao: usize,
    /// So nhom bi bo qua do che do giao la OFF.
    pub so_bi_bo_qua: usize,
}

/// Quet cac nhom su kien can gom, loc theo ma su kien.
///
/// Tham so `ma_su_kien` rong nghia la quet tat ca ma su kien.
pub async fn quet_nhom_can_gom_loc(
    db: &PgPool,
    bay: DateTime<Utc>,
    ma_su_kien: Option<&str>,
) -> Result<Vec<NhomCanGom>, Error> {
    let tu_thoi_diem = bay - Duration::hours(CUA_SO_TOI_THIEU_GIO);
    let rows: Vec<(String, String, String)> = sqlx::query_as(
        r#"
        SELECT DISTINCT event_code, user_id::text, COALESCE(org_path::text, '')
        FROM notification_events
        WHERE aggregated_into_notification_id IS NULL
          AND discarded_at IS NULL
          AND event_timestamp >= $1
          AND ($2::text IS NULL OR event_code = $2)
        ORDER BY event_code, user_id
        "#,
    )
    .bind(tu_thoi_diem)
    .bind(ma_su_kien)
    .fetch_all(db)
    .await?;

    Ok(rows
        .into_iter()
        .map(
            |(ma_su_kien, nguoi_dung_id, duong_dan_to_chuc)| NhomCanGom {
                ma_su_kien,
                nguoi_dung_id,
                duong_dan_to_chuc,
            },
        )
        .collect())
}

/// Quet cac nhom su kien can gom.
///
/// Tra ve danh sach nhom theo thu tu uu tien gom. Cac nhom da co su kien chua
/// xu ly duoc loai khoi danh sach.
pub async fn quet_nhom_can_gom(db: &PgPool, bay: DateTime<Utc>) -> Result<Vec<NhomCanGom>, Error> {
    quet_nhom_can_gom_loc(db, bay, None).await
}

/// Giao mot nhom su kien cho mot nguoi dung.
///
/// Ham tra ve `Some` khi da tao thong bao, `None` khi che do giao la OFF (su kien
/// bi danh dau bo qua) hoac khi khong con su kien nao de gom.
pub async fn gom_nhom(
    db: &PgPool,
    nhom: &NhomCanGom,
    chinh_sach_hieu_luc: &ChinhSachHieuLuc,
    bay: DateTime<Utc>,
) -> Result<Option<Uuid>, Error> {
    if !chinh_sach_hieu_luc.co_thong_bao || chinh_sach_hieu_luc.che_do == CheDoGiao::Tat {
        danh_dau_bo_qua(db, &nhom.ma_su_kien, &nhom.nguoi_dung_id).await?;
        return Ok(None);
    }

    // Su kien REALTIME khong duoc gom: no da duoc giao ngay. Neu co su kien
    // REALTIME lot vao bang dem thi bo qua chung, vi gom them se sinh thong bao
    // trung.
    if !chinh_sach_hieu_luc.che_do.co_gom() {
        return Ok(None);
    }

    let cua_so = chinh_sach_hieu_luc
        .che_do
        .cua_so_gom_giay()
        .unwrap_or(CUA_SO_TOI_THIEU_GIO * 3600);
    let tu_thoi_diem = bay - Duration::seconds(cua_so);

    let mut su_kien =
        chinh_sach::doc_su_kien_cho_gom(db, &nhom.nguoi_dung_id, &nhom.ma_su_kien, tu_thoi_diem)
            .await?;

    // Su kien "mo coi" (orphan): su kien da nam ngoai cua so gom cua chinh sach
    // hien tai, vi du vi chinh sach doi sau khi su kien xay ra. Neu chi quet
    // theo cua so gom thi su kien do se khong bao gio duoc gom va thong bao se
    // mat. Vay vay khi cua so gom khong co gi, quet lai theo cua so quet toi
    // thieu va gom ngay voi so luong thuc te.
    if su_kien.is_empty() {
        su_kien = chinh_sach::doc_su_kien_cho_gom(
            db,
            &nhom.nguoi_dung_id,
            &nhom.ma_su_kien,
            bay - Duration::hours(CUA_SO_TOI_THIEU_GIO),
        )
        .await?;
    }
    if su_kien.is_empty() {
        return Ok(None);
    }

    let id_thong_bao = tao_thong_bao(db, nhom, &su_kien, bay).await?;
    danh_dau_da_gom(db, id_thong_bao, &nhom.ma_su_kien, &nhom.nguoi_dung_id).await?;
    Ok(Some(id_thong_bao))
}

/// Danh dau su kien cua nguoi nhan la da bi bo qua (che do giao OFF).
///
/// Viec danh dau nay tranh cho bo quet quet lai vo han su kien do.
async fn danh_dau_bo_qua(db: &PgPool, ma_su_kien: &str, nguoi_dung_id: &str) -> Result<(), Error> {
    sqlx::query(
        r#"
        UPDATE notification_events
        SET discarded_at = NOW()
        WHERE user_id = $1::uuid
          AND event_code = $2
          AND aggregated_into_notification_id IS NULL
          AND discarded_at IS NULL
        "#,
    )
    .bind(nguoi_dung_id)
    .bind(ma_su_kien)
    .execute(db)
    .await?;
    Ok(())
}

/// Danh dau su kien da duoc gom vao mot thong bao.
async fn danh_dau_da_gom(
    db: &PgPool,
    id_thong_bao: Uuid,
    ma_su_kien: &str,
    nguoi_dung_id: &str,
) -> Result<(), Error> {
    sqlx::query(
        r#"
        UPDATE notification_events
        SET aggregated_into_notification_id = $3::uuid
        WHERE user_id = $1::uuid
          AND event_code = $2
          AND aggregated_into_notification_id IS NULL
          AND discarded_at IS NULL
        "#,
    )
    .bind(nguoi_dung_id)
    .bind(ma_su_kien)
    .bind(id_thong_bao)
    .execute(db)
    .await?;
    Ok(())
}

/// Tao thong bao tong hop tu mot nhom su kien.
///
/// Noi dung tong hop phu thuoc ma su kien, vi moi loai su kien co cach dien
/// dat khac nhau. Truong hop la khong quen thi dung mau tong quat.
async fn tao_thong_bao(
    db: &PgPool,
    nhom: &NhomCanGom,
    su_kien: &[chinh_sach::SuKienChoGom],
    bay: DateTime<Utc>,
) -> Result<Uuid, Error> {
    let (tieu_de, tom_tat) = tom_tat_thong_bao(&nhom.ma_su_kien, su_kien);
    let id = Uuid::now_v7();
    let muc_uu_tien = uu_tien_thong_bao(&nhom.ma_su_kien);
    let du_lieu = serde_json::json!({
        "action_url": duong_dan_hanh_dong(&nhom.ma_su_kien),
        "batch_count": su_kien.len(),
        "individual_events": su_kien.len(),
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
    .bind(id)
    .bind(&nhom.nguoi_dung_id)
    .bind(danh_muc_thong_bao(&nhom.ma_su_kien))
    .bind(&nhom.ma_su_kien)
    .bind(muc_uu_tien)
    .bind(&tieu_de)
    .bind(&tom_tat)
    .bind(du_lieu.to_string())
    .bind(bay)
    .execute(&mut *tx)
    .await?;

    // Cap nhat bo dem chua doc theo danh muc, trong cung transaction.
    tang_dem_chua_doc(&mut tx, &nhom.nguoi_dung_id, &nhom.ma_su_kien).await?;

    tx.commit().await?;
    Ok(id)
}

/// Tang bo dem chua doc cua nguoi nhan theo danh muc cua ma su kien.
///
/// Cau lenh SQL duoc chon tu danh sach hang so, khong dung chuoi SQL noi suy
/// bien, de khong bao gio co nguy co tiem diem SQL injection.
pub async fn tang_dem_chua_doc(
    tx: &mut sqlx::Transaction<'_, sqlx::Postgres>,
    nguoi_dung_id: &str,
    ma_su_kien: &str,
) -> Result<(), Error> {
    let cot = cot_dem_theo_danh_muc(ma_su_kien);
    let cau = match cot {
        "data_unread" => SQL_TANG_DEM_DATA,
        "payroll_unread" => SQL_TANG_DEM_PAYROLL,
        "company_unread" => SQL_TANG_DEM_COMPANY,
        "hr_sla_unread" => SQL_TANG_DEM_HR_SLA,
        _ => SQL_TANG_DEM_SYSTEM,
    };
    sqlx::query(cau)
        .bind(nguoi_dung_id)
        .execute(&mut **tx)
        .await?;
    Ok(())
}

/// Cau lenh tang dem chua doc theo danh muc data.
const SQL_TANG_DEM_DATA: &str = r#"
    INSERT INTO user_notification_unread_counts (user_id, total_unread, data_unread)
    VALUES ($1::uuid, 1, 1)
    ON CONFLICT (user_id) DO UPDATE
    SET total_unread = user_notification_unread_counts.total_unread + 1,
        data_unread = user_notification_unread_counts.data_unread + 1,
        updated_at = NOW()
"#;

/// Cau lenh tang dem chua doc theo danh muc luong va hoa hong.
const SQL_TANG_DEM_PAYROLL: &str = r#"
    INSERT INTO user_notification_unread_counts (user_id, total_unread, payroll_unread)
    VALUES ($1::uuid, 1, 1)
    ON CONFLICT (user_id) DO UPDATE
    SET total_unread = user_notification_unread_counts.total_unread + 1,
        payroll_unread = user_notification_unread_counts.payroll_unread + 1,
        updated_at = NOW()
"#;

/// Cau lenh tang dem chua doc theo danh muc cong ty noi bo.
const SQL_TANG_DEM_COMPANY: &str = r#"
    INSERT INTO user_notification_unread_counts (user_id, total_unread, company_unread)
    VALUES ($1::uuid, 1, 1)
    ON CONFLICT (user_id) DO UPDATE
    SET total_unread = user_notification_unread_counts.total_unread + 1,
        company_unread = user_notification_unread_counts.company_unread + 1,
        updated_at = NOW()
"#;

/// Cau lenh tang dem chua doc theo danh muc nhan su va SLA.
const SQL_TANG_DEM_HR_SLA: &str = r#"
    INSERT INTO user_notification_unread_counts (user_id, total_unread, hr_sla_unread)
    VALUES ($1::uuid, 1, 1)
    ON CONFLICT (user_id) DO UPDATE
    SET total_unread = user_notification_unread_counts.total_unread + 1,
        hr_sla_unread = user_notification_unread_counts.hr_sla_unread + 1,
        updated_at = NOW()
"#;

/// Cau lenh tang dem chua doc theo danh muc he thong.
const SQL_TANG_DEM_SYSTEM: &str = r#"
    INSERT INTO user_notification_unread_counts (user_id, total_unread, system_unread)
    VALUES ($1::uuid, 1, 1)
    ON CONFLICT (user_id) DO UPDATE
    SET total_unread = user_notification_unread_counts.total_unread + 1,
        system_unread = user_notification_unread_counts.system_unread + 1,
        updated_at = NOW()
"#;

/// Cot dem chua doc tuong ung voi danh muc cua ma su kien.
fn cot_dem_theo_danh_muc(ma_su_kien: &str) -> &'static str {
    match danh_muc_thong_bao(ma_su_kien) {
        "DATA_DISTRIBUTION" => "data_unread",
        "PAYROLL_COMMISSION" => "payroll_unread",
        "COMPANY_ANNOUNCEMENT" => "company_unread",
        "HR_APPROVAL" | "SLA_COMPLIANCE" => "hr_sla_unread",
        _ => "system_unread",
    }
}

/// Danh muc thong bao cua mot ma su kien.
pub fn danh_muc_thong_bao(ma_su_kien: &str) -> &'static str {
    match ma_su_kien {
        "MANUAL_DATA_ARRIVED" | "AUTO_DATA_DISTRIBUTED" | "LEAD_ASSIGNED_TO_ME" => {
            "DATA_DISTRIBUTION"
        }
        "PAYROLL_COMMISSION" | "COMMISSION_RECORDED" | "PAYROLL_LOCKED" => "PAYROLL_COMMISSION",
        "COMPANY_ANNOUNCEMENT" => "COMPANY_ANNOUNCEMENT",
        "HR_APPROVAL" | "USER_PENDING_APPROVAL" => "HR_APPROVAL",
        "SLA_COMPLIANCE_ALERT" | "LEAD_RECLAIMED_TO_POOL" | "POOL_COOLDOWN_ENDED" => {
            "SLA_COMPLIANCE"
        }
        _ => "SYSTEM_GLOBAL",
    }
}

/// Muc uu tien mac dinh cua mot ma su kien.
pub fn uu_tien_thong_bao(ma_su_kien: &str) -> &'static str {
    match ma_su_kien {
        "LEAD_ASSIGNED_TO_ME" => "HIGH",
        "SLA_COMPLIANCE_ALERT" | "LEAD_RECLAIMED_TO_POOL" => "HIGH",
        _ => "NORMAL",
    }
}

/// Duong dan hanh dong de nguoi dung bam vao thong bao.
pub fn duong_dan_hanh_dong(ma_su_kien: &str) -> &'static str {
    match ma_su_kien {
        "MANUAL_DATA_ARRIVED" | "AUTO_DATA_DISTRIBUTED" => "/distribution/queue",
        "LEAD_ASSIGNED_TO_ME" => "/leads",
        "SLA_COMPLIANCE_ALERT" | "LEAD_RECLAIMED_TO_POOL" => "/leads",
        "POOL_COOLDOWN_ENDED" => "/pool",
        "USER_PENDING_APPROVAL" => "/hr/approvals",
        _ => "/notifications",
    }
}

/// Tao tieu de va tom tat cho mot nhom su kien.
///
/// Moi loai ma su kien co cach dien dat rieng, vi nguoi dung doc bang mat
/// chu khong phai so lieu.
fn tom_tat_thong_bao(ma_su_kien: &str, su_kien: &[chinh_sach::SuKienChoGom]) -> (String, String) {
    match ma_su_kien {
        "MANUAL_DATA_ARRIVED" => {
            let so = su_kien.len();
            let nguon = nguon_duy_nhat(su_kien, "source_name");
            let tieu_de = format!("{so} data moi cho ban chia thu cong");
            let tom_tat = match nguon {
                Some(n) => format!("Nguon: {n}"),
                None => format!("Co {so} data moi dang cho ban chia thu cong"),
            };
            (tieu_de, tom_tat)
        }
        "AUTO_DATA_DISTRIBUTED" => {
            let tong: i64 = su_kien
                .iter()
                .filter_map(|e| {
                    e.du_lieu
                        .get("lead_count")
                        .and_then(serde_json::Value::as_i64)
                })
                .sum();
            let tong = if tong == 0 {
                su_kien.len() as i64
            } else {
                tong
            };
            let so_nut = su_kien_so_nut(su_kien);
            (
                format!("He thong vua tu dong chia {tong} data"),
                format!("Da phan bo {tong} data xuong {so_nut}"),
            )
        }
        "LEAD_ASSIGNED_TO_ME" => {
            let so = su_kien.len();
            let tieu_de = if so == 1 {
                "Ban vua duoc nhan 1 data moi".to_owned()
            } else {
                format!("Ban vua duoc nhan {so} data moi")
            };
            (tieu_de, "Goi ngay trong 5 phut vang".to_owned())
        }
        "SLA_COMPLIANCE_ALERT" => {
            let so = su_kien.len();
            let tieu_de = format!("{so} data canh bao vuot han SLA");
            (
                tieu_de,
                "Kiem tra va xu ly ngay de khong bi thu hoi".to_owned(),
            )
        }
        "LEAD_RECLAIMED_TO_POOL" => {
            let tieu_de = format!("{} data bi he thong thu hoi ve kho", su_kien.len());
            (tieu_de, "Data da tro ve kho so".to_owned())
        }
        _ => {
            let tieu_de = format!("{} su kien moi", su_kien.len());
            let tom_tat = tieu_de.clone();
            (tieu_de, tom_tat)
        }
    }
}

/// Tao tieu de va tom tat cho mot su kien don le (giao tuc thoi).
///
/// Noi dung dung cach dien dat cua tung loai su kien, giong phien ban gom tin
/// nhung voi so lieu cua mot su kien.
pub fn tom_tat_thong_bao_don(ma_su_kien: &str, du_lieu: &serde_json::Value) -> (String, String) {
    match ma_su_kien {
        "MANUAL_DATA_ARRIVED" => {
            let nguon = du_lieu
                .get("source_name")
                .and_then(serde_json::Value::as_str)
                .unwrap_or("chua ro nguon");
            (
                "Co data moi cho ban chia thu cong".to_owned(),
                format!("Nguon: {nguon}"),
            )
        }
        "AUTO_DATA_DISTRIBUTED" => {
            let tong = du_lieu
                .get("lead_count")
                .and_then(serde_json::Value::as_i64)
                .unwrap_or(1);
            (
                format!("He thong vua tu dong chia {tong} data"),
                format!("Da phan bo {tong} data xuong nhanh duoi"),
            )
        }
        "LEAD_ASSIGNED_TO_ME" => (
            "Ban vua duoc nhan 1 data moi".to_owned(),
            "Goi ngay trong 5 phut vang".to_owned(),
        ),
        "SLA_COMPLIANCE_ALERT" => (
            "Data canh bao vuot han SLA".to_owned(),
            "Kiem tra va xu ly ngay de khong bi thu hoi".to_owned(),
        ),
        "LEAD_RECLAIMED_TO_POOL" => (
            "Data bi he thong thu hoi ve kho".to_owned(),
            "Data da tro ve kho so".to_owned(),
        ),
        "POOL_COOLDOWN_ENDED" => (
            "Het thoi gian cho o kho so".to_owned(),
            "Ban co the nhan data tu kho so".to_owned(),
        ),
        "USER_PENDING_APPROVAL" => (
            "Co ho so nhan su cho duyet".to_owned(),
            "Vao man hinh duyet ho so de xu ly".to_owned(),
        ),
        _ => {
            let tieu_de = "Co su kien moi".to_owned();
            (tieu_de.clone(), tieu_de)
        }
    }
}

/// Lay danh sach nguon duy nhat trong cac su kien.
fn nguon_duy_nhat(su_kien: &[chinh_sach::SuKienChoGom], truong: &str) -> Option<String> {
    let mut danh_sach: Vec<String> = su_kien
        .iter()
        .filter_map(|e| {
            e.du_lieu
                .get(truong)
                .and_then(serde_json::Value::as_str)
                .map(str::to_owned)
        })
        .collect();
    danh_sach.sort();
    danh_sach.dedup();
    match danh_sach.len() {
        0 => None,
        1 => danh_sach.into_iter().next(),
        _ => Some(danh_sach.join(", ")),
    }
}

/// So nut to chuc khac nhau trong cac su kien.
fn su_kien_so_nut(su_kien: &[chinh_sach::SuKienChoGom]) -> usize {
    let mut nhom: Vec<String> = su_kien
        .iter()
        .filter_map(|e| {
            e.du_lieu
                .get("target_org_path")
                .and_then(serde_json::Value::as_str)
                .map(str::to_owned)
        })
        .collect();
    nhom.sort();
    nhom.dedup();
    nhom.len().max(1)
}

/// Chay mot vong gom, chi gom mot loai ma su kien.
///
/// Tham so `ma_su_kien` loc cac nhom can gom. Tham so nay dung trong kiểm thử
/// và trong tình huống cần gom lại riêng một loại sự kiện, ví dụ khi chính sách
/// vừa đổi nên gom lại nhóm cũ của loại đó.
pub async fn quet_mot_vong_theo_ma_su_kien(
    db: &PgPool,
    bay: DateTime<Utc>,
    ma_su_kien: &str,
) -> Result<TomTat, Error> {
    let nhom = quet_nhom_can_gom_loc(db, bay, Some(ma_su_kien)).await?;
    let mut tom_tat = TomTat::default();

    for nhom_can_gom in nhom {
        let chinh_sach_hieu_luc = chinh_sach::phan_giai(
            db,
            &nhom_can_gom.ma_su_kien,
            &nhom_can_gom.nguoi_dung_id,
            &nhom_can_gom.duong_dan_to_chuc,
        )
        .await?;
        tom_tat.so_nhom += 1;
        match gom_nhom(db, &nhom_can_gom, &chinh_sach_hieu_luc, bay).await? {
            Some(_) => tom_tat.so_thong_bao += 1,
            None => tom_tat.so_bi_bo_qua += 1,
        }
    }

    Ok(tom_tat)
}

/// Chay mot vong gom.
///
/// Vong nay quet cac nhom can gom, phan giai chinh sach cho tung nhom roi gom.
pub async fn quet_mot_vong(db: &PgPool, bay: DateTime<Utc>) -> Result<TomTat, Error> {
    let nhom = quet_nhom_can_gom(db, bay).await?;
    let mut tom_tat = TomTat::default();

    for nhom_can_gom in nhom {
        let chinh_sach_hieu_luc = chinh_sach::phan_giai(
            db,
            &nhom_can_gom.ma_su_kien,
            &nhom_can_gom.nguoi_dung_id,
            &nhom_can_gom.duong_dan_to_chuc,
        )
        .await?;
        tom_tat.so_nhom += 1;
        match gom_nhom(db, &nhom_can_gom, &chinh_sach_hieu_luc, bay).await? {
            Some(_) => tom_tat.so_thong_bao += 1,
            None => tom_tat.so_bi_bo_qua += 1,
        }
    }

    Ok(tom_tat)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn danh_muc_dung_theo_ma_su_kien() {
        assert_eq!(
            danh_muc_thong_bao("MANUAL_DATA_ARRIVED"),
            "DATA_DISTRIBUTION"
        );
        assert_eq!(
            danh_muc_thong_bao("LEAD_ASSIGNED_TO_ME"),
            "DATA_DISTRIBUTION"
        );
        assert_eq!(
            danh_muc_thong_bao("COMMISSION_RECORDED"),
            "PAYROLL_COMMISSION"
        );
        assert_eq!(danh_muc_thong_bao("SLA_COMPLIANCE_ALERT"), "SLA_COMPLIANCE");
        assert_eq!(danh_muc_thong_bao("KHONG_BIET"), "SYSTEM_GLOBAL");
    }

    #[test]
    fn cot_dem_chon_dung_theo_danh_muc() {
        assert_eq!(cot_dem_theo_danh_muc("MANUAL_DATA_ARRIVED"), "data_unread");
        assert_eq!(
            cot_dem_theo_danh_muc("COMMISSION_RECORDED"),
            "payroll_unread"
        );
        assert_eq!(
            cot_dem_theo_danh_muc("USER_PENDING_APPROVAL"),
            "hr_sla_unread"
        );
        assert_eq!(cot_dem_theo_danh_muc("SYSTEM_GLOBAL"), "system_unread");
    }

    #[test]
    fn duong_dan_hanh_dong_dung_theo_ma_su_kien() {
        assert_eq!(
            duong_dan_hanh_dong("MANUAL_DATA_ARRIVED"),
            "/distribution/queue"
        );
        assert_eq!(duong_dan_hanh_dong("LEAD_ASSIGNED_TO_ME"), "/leads");
        assert_eq!(duong_dan_hanh_dong("POOL_COOLDOWN_ENDED"), "/pool");
    }

    #[test]
    fn uu_tien_lead_cao_hon_thuong() {
        assert_eq!(uu_tien_thong_bao("LEAD_ASSIGNED_TO_ME"), "HIGH");
        assert_eq!(uu_tien_thong_bao("MANUAL_DATA_ARRIVED"), "NORMAL");
    }
}
