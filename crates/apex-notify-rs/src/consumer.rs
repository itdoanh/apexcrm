//! Consumer Kafka cua trung tam thong bao: nghe cac su kien nguon va ghi vao
//! bang dem `notification_events` de bo gom tin xu ly.
//!
//! Cac su kien duoc nghe:
//! - `crm.leads.distributed` (topic `crm.leads.lifecycle`): data da duoc tu dong chia.
//! - `crm.leads.lead_created` (topic `crm.leads.lifecycle`): data moi den hang doi.
//! - `crm.sla.notify_owner` va `crm.sla.notify_manager` (topic `crm.sla.triggers`):
//!   canh bao SLA.
//! - `crm.sla.lead_reclaimed` (topic `crm.sla.triggers`): data bi thu hoi ve kho.
//! - `crm.pool.lead_claimed` (topic `crm.pool.events`): sale nhan data tu kho.
//!
//! Voi su kien `LEAD_ASSIGNED_TO_ME`, che do giao luon la REALTIME theo
//! `yeucau.md` Â§8.2. Do do su kien do duoc giao thang TUC THOI: ghi thang vao
//! `user_notifications` va day badge, khong ghi vao `notification_events`.
//! Neu ghi vao bang dem, bo gom se tao them mot thong bao trung.

use chrono::{DateTime, Utc};
use samsa::prelude::{
    BrokerAddress, ConsumeMessage, ConsumerGroupBuilder, TcpConnection, TopicPartitionsBuilder,
};
use serde::Deserialize;
use sqlx::PgPool;
use tokio_stream::StreamExt;

use crate::chinh_sach::{self, CheDoGiao};

/// Topic vong doi cua lead, chua su kien lead duoc tao va lead duoc chia.
pub const TOPIC_VONG_DOI: &str = "crm.leads.lifecycle";
/// Topic su kien cua dong co SLA.
pub const TOPIC_SLA: &str = "crm.sla.triggers";
/// Topic su kien cua kho so.
pub const TOPIC_KHO_SO: &str = "crm.pool.events";
/// Nhom consumer cua trung tam thong bao.
pub const NHOM_CONSUMER: &str = "apex-notify";

/// Su kien data da duoc tu dong chia xuong nhanh duoi.
pub const SU_KIEN_DA_PHAN_BO: &str = "crm.leads.distributed";
/// Su kien data moi den hang doi, cho nguoi dung co the chia thu cong.
pub const SU_KIEN_LEAD_MOI: &str = "crm.leads.lead_created";
/// Su kien SLA canh bao chu so huu.
pub const SU_KIEN_SLA_CHU: &str = "crm.sla.notify_owner";
/// Su kien SLA canh bao quan ly.
pub const SU_KIEN_SLA_QUAN_LY: &str = "crm.sla.notify_manager";
/// Su kien data bi thu hoi ve kho so.
pub const SU_KIEN_THAU_HOI_KHO: &str = "crm.sla.lead_reclaimed";

/// Ma su kien thong bao tuong ung voi su kien nguon.
pub const MA_SU_KIEN_CHIA_THU_CONG: &str = "MANUAL_DATA_ARRIVED";
pub const MA_SU_KIEN_CHIA_TU_DONG: &str = "AUTO_DATA_DISTRIBUTED";
pub const MA_SU_KIEN_NHAN_DATA: &str = "LEAD_ASSIGNED_TO_ME";
pub const MA_SU_KIEN_CANH_BAO_SLA: &str = "SLA_COMPLIANCE_ALERT";
pub const MA_SU_KIEN_THAU_HOI: &str = "LEAD_RECLAIMED_TO_POOL";

/// Loi cua consumer.
#[derive(Debug, thiserror::Error)]
pub enum ConsumerError {
    #[error("su kien khong phai JSON hop le: {0}")]
    Json(#[from] serde_json::Error),

    #[error("thieu truong bat buoc cua phong bi su kien: {0}")]
    TruongThieu(String),

    #[error("loi dong co thong bao: {0}")]
    ThongBao(#[from] crate::Error),

    #[error("loi Kafka: {0}")]
    Kafka(samsa::prelude::Error),
}

/// `samsa::Error` khong implement `std::error::Error`, nen khong dung `#[from]`
/// cua `thiserror` cho truong hop nay.
impl From<samsa::prelude::Error> for ConsumerError {
    fn from(value: samsa::prelude::Error) -> Self {
        Self::Kafka(value)
    }
}

/// Cau hinh chay consumer.
#[derive(Debug, Clone)]
pub struct CauHinh {
    /// Danh sach dia chi broker, dang `host:port`.
    pub brokers: Vec<String>,
    /// Nhom consumer.
    pub nhom: String,
    /// So phan vung cua cac topic.
    pub so_phan_vung: i32,
}

impl CauHinh {
    /// Cau hinh mac dinh: nhom `apex-notify`, 3 phan vung.
    pub fn mac_dinh(brokers: Vec<String>) -> Self {
        Self {
            brokers,
            nhom: NHOM_CONSUMER.to_owned(),
            so_phan_vung: 3,
        }
    }
}

/// Dung danh dia chi broker cho client Kafka.
fn dia_chi_broker(brokers: &[String]) -> Result<Vec<BrokerAddress>, ConsumerError> {
    let mut ket_qua = Vec::with_capacity(brokers.len());
    for broker in brokers {
        let (host, port) = broker.rsplit_once(':').ok_or_else(|| {
            ConsumerError::TruongThieu(format!("dia chi broker khong hop le: {broker}"))
        })?;
        let port = port.parse::<u16>().map_err(|_| {
            ConsumerError::TruongThieu(format!("cong broker khong hop le: {broker}"))
        })?;
        ket_qua.push(BrokerAddress {
            host: host.to_owned(),
            port,
        });
    }
    Ok(ket_qua)
}

#[derive(Debug, Deserialize)]
struct PhongBi {
    event_type: String,
    payload: Payload,
}

/// Noi dung su kien nguon.
#[derive(Debug, Deserialize)]
struct Payload {
    #[serde(default)]
    lead_id: String,
    #[serde(default)]
    tree_id: i64,
    #[serde(default)]
    owner_user_id: Option<String>,
    #[serde(default)]
    owner_org_path: Option<String>,
    #[serde(default)]
    recipient_user_id: Option<String>,
    #[serde(default)]
    source_code: Option<String>,
    #[serde(default)]
    status: Option<String>,
    #[serde(default)]
    lead_count: Option<i64>,
    #[serde(default)]
    status_version: Option<i32>,
    #[serde(default)]
    pool_org_path: Option<String>,
    #[serde(default)]
    previous_owner_user_id: Option<String>,
}

/// Mot su kien da giai ma.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SuKienNguon {
    /// Loai su kien goc.
    pub loai: String,
    /// Ma nguoi nhan thong bao.
    pub nguoi_nhan: String,
    /// Duong dan to chuc cua nguoi nhan.
    pub duong_dan_to_chuc: String,
    /// Ma su kien thong bao tuong ung.
    pub ma_su_kien: String,
    /// Du lieu chi tiet cua su kien.
    pub du_lieu: serde_json::Value,
}

/// Giai ma phong bi su kien va chuyen thanh su kien thong bao.
///
/// Tra `None` khi su kien khong thuoc loai trung tam thong bao quan ly.
pub fn giai_ma(bytes: &[u8]) -> Result<Option<SuKienNguon>, ConsumerError> {
    let phong_bi: PhongBi = serde_json::from_slice(bytes)?;
    let payload = phong_bi.payload;

    let (ma_su_kien, nguoi_nhan, duong_dan_to_chuc) = match phong_bi.event_type.as_str() {
        SU_KIEN_DA_PHAN_BO => {
            let Some(nguoi) = payload.owner_user_id.clone() else {
                return Ok(None);
            };
            (
                MA_SU_KIEN_CHIA_TU_DONG.to_owned(),
                nguoi,
                payload.owner_org_path.clone().unwrap_or_default(),
            )
        }
        SU_KIEN_LEAD_MOI => {
            // Su kien data moi khong co nguoi nhan cu the: nguoi nhan la quan ly
            // cua nut chua data. Che do giao cho su kien nay thuoc ve cap quan ly
            // va duoc phan giai theo chinh sach 3 tang cua chinh nguoi do.
            let Some(nguoi) = payload.owner_user_id.clone() else {
                return Ok(None);
            };
            (
                MA_SU_KIEN_CHIA_THU_CONG.to_owned(),
                nguoi,
                payload.owner_org_path.clone().unwrap_or_default(),
            )
        }
        SU_KIEN_SLA_CHU | SU_KIEN_SLA_QUAN_LY => {
            let Some(nguoi) = payload.recipient_user_id.clone() else {
                return Ok(None);
            };
            (
                MA_SU_KIEN_CANH_BAO_SLA.to_owned(),
                nguoi,
                payload.owner_org_path.clone().unwrap_or_default(),
            )
        }
        SU_KIEN_THAU_HOI_KHO => {
            // Nguoi nhan la chu so huu cu, vi doanh nghiep thu hoi data cua nguoi do.
            let Some(nguoi) = payload.previous_owner_user_id.clone() else {
                return Ok(None);
            };
            (
                MA_SU_KIEN_THAU_HOI.to_owned(),
                nguoi,
                payload.owner_org_path.clone().unwrap_or_default(),
            )
        }
        _ => return Ok(None),
    };

    if nguoi_nhan.trim().is_empty() {
        return Err(ConsumerError::TruongThieu("nguoi nhan".to_owned()));
    }

    let mut du_lieu = serde_json::Map::new();
    du_lieu.insert("lead_id".to_owned(), serde_json::json!(payload.lead_id));
    du_lieu.insert("tree_id".to_owned(), serde_json::json!(payload.tree_id));
    if let Some(v) = payload.source_code.clone() {
        du_lieu.insert("source_name".to_owned(), serde_json::json!(v));
    }
    if let Some(v) = payload.status.clone() {
        du_lieu.insert("status".to_owned(), serde_json::json!(v));
    }
    if let Some(v) = payload.lead_count {
        du_lieu.insert("lead_count".to_owned(), serde_json::json!(v));
    }
    if let Some(v) = payload.status_version {
        du_lieu.insert("status_version".to_owned(), serde_json::json!(v));
    }
    if let Some(v) = payload.pool_org_path.clone() {
        du_lieu.insert("pool_org_path".to_owned(), serde_json::json!(v));
    }

    Ok(Some(SuKienNguon {
        loai: phong_bi.event_type,
        nguoi_nhan,
        duong_dan_to_chuc,
        ma_su_kien,
        du_lieu: serde_json::Value::Object(du_lieu),
    }))
}

/// Ghi mot su kien vao bang dem `notification_events`.
///
/// Chi ghi khi che do giao cua nguoi nhan la che do gom. Che do REALTIME duoc
/// xu ly ngay o `xu_ly_tin` va khong ghi vao bang dem, tranh sinh thong bao trung.
pub async fn ghi_vao_bang_dem(
    db: &PgPool,
    su_kien: &SuKienNguon,
    bay: DateTime<Utc>,
) -> Result<bool, crate::Error> {
    let chinh_sach_hieu_luc = chinh_sach::phan_giai(
        db,
        &su_kien.ma_su_kien,
        &su_kien.nguoi_nhan,
        &su_kien.duong_dan_to_chuc,
    )
    .await?;

    if !chinh_sach_hieu_luc.co_thong_bao {
        return Ok(false);
    }
    if !chinh_sach_hieu_luc.che_do.co_gom() {
        // Che do REALTIME: giao ngay, khong gom.
        return Ok(false);
    }

    sqlx::query(
        r#"
        INSERT INTO notification_events
            (event_code, user_id, org_path, event_data, event_timestamp)
        VALUES ($1, $2::uuid, NULLIF($3, '')::text::ltree, $4::jsonb, $5)
        "#,
    )
    .bind(&su_kien.ma_su_kien)
    .bind(&su_kien.nguoi_nhan)
    .bind(&su_kien.duong_dan_to_chuc)
    .bind(su_kien.du_lieu.to_string())
    .bind(bay)
    .execute(db)
    .await?;
    Ok(true)
}

/// Giao mot su kien cho nguoi nhan theo che do giao cua chinh sach.
///
/// Khi che do giao la REALTIME, thong bao duoc ghi ngay vao `user_notifications` va
/// su kien `crm.notifications.created` duoc ghi vao outbox. Khi che do giao la
/// gom tin, su kien duoc ghi vao bang dem `notification_events` de bo gom xu ly
/// sau. Khi che do giao la OFF, su kien bi bo qua hoan toan.
///
/// Tra ve `true` neu su kien da duoc xu ly theo che do giao tuc thoi.
pub async fn xu_ly_su_kien(
    db: &PgPool,
    su_kien: &SuKienNguon,
    bay: DateTime<Utc>,
) -> Result<bool, crate::Error> {
    let chinh_sach_hieu_luc = chinh_sach::phan_giai(
        db,
        &su_kien.ma_su_kien,
        &su_kien.nguoi_nhan,
        &su_kien.duong_dan_to_chuc,
    )
    .await?;

    if !chinh_sach_hieu_luc.co_thong_bao || chinh_sach_hieu_luc.che_do == CheDoGiao::Tat {
        return Ok(false);
    }
    if chinh_sach_hieu_luc.che_do == CheDoGiao::ThucThi {
        crate::giao_ngay::giao_thong_bao(
            db,
            &su_kien.ma_su_kien,
            &su_kien.nguoi_nhan,
            &su_kien.du_lieu,
            bay,
            &chinh_sach_hieu_luc,
        )
        .await?;
        return Ok(true);
    }
    // Che do giao gom tin: su kien duoc ghi vao bang de cho bo gom xu ly sau.
    // Tra ve false vi su kien chua duoc giao ngay cho nguoi dung.
    ghi_vao_bang_dem(db, su_kien, bay).await?;
    Ok(false)
}

/// Ket noi vao nhom consumer, roi doc va xu ly lien tuc cac su kien.
pub async fn chay(cfg: &CauHinh, db: &PgPool) -> Result<(), ConsumerError> {
    let dia_chi = dia_chi_broker(&cfg.brokers)?;
    let phan_vung: Vec<i32> = (0..cfg.so_phan_vung).collect();

    let phan_bo = TopicPartitionsBuilder::new()
        .assign(TOPIC_VONG_DOI.to_owned(), phan_vung.clone())
        .assign(TOPIC_SLA.to_owned(), phan_vung.clone())
        .assign(TOPIC_KHO_SO.to_owned(), phan_vung)
        .build();

    let nhom = ConsumerGroupBuilder::<TcpConnection>::new(dia_chi, cfg.nhom.clone(), phan_bo)
        .await?
        .build()
        .await?;

    let stream = nhom.into_stream();
    tokio::pin!(stream);
    tracing::info!(nhom = %cfg.nhom, "consumer thong bao da vao nhom");

    while let Some(lot) = stream.next().await {
        let lot = lot?;
        for tin in lot {
            xu_ly_tin(db, &tin).await?;
        }
    }
    Ok(())
}

/// Xu ly mot ban ghi Kafka. Ban ghi loi khong lam dung consumer, chi ghi log.
async fn xu_ly_tin(db: &PgPool, tin: &ConsumeMessage) -> Result<(), ConsumerError> {
    let su_kien = match giai_ma(&tin.value) {
        Ok(Some(su_kien)) => su_kien,
        Ok(None) => return Ok(()),
        Err(err) => {
            tracing::error!(
                partition = tin.partition_index,
                offset = tin.offset,
                "bo qua su kien khong doc duoc: {err}"
            );
            return Ok(());
        }
    };

    let bay = Utc::now();
    match xu_ly_su_kien(db, &su_kien, bay).await {
        Ok(ghi) => {
            if ghi {
                tracing::info!(
                    ma_su_kien = %su_kien.ma_su_kien,
                    nguoi_nhan = %su_kien.nguoi_nhan,
                    "da xu ly su kien thong bao"
                );
            }
        }
        Err(err) => {
            tracing::error!(
                ma_su_kien = %su_kien.ma_su_kien,
                "ghi su kien thong bao loi: {err}"
            );
        }
    }
    Ok(())
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;

    #[test]
    fn giai_ma_su_kien_lead_moi() {
        let raw = br#"{"event_type":"crm.leads.lead_created","payload":{"lead_id":"l1","tree_id":7,"owner_user_id":"u1","owner_org_path":"t1.d2","source_code":"FB"}}"#;
        let su_kien = giai_ma(raw)
            .expect("giai ma duoc")
            .expect("la su kien lead moi");
        assert_eq!(su_kien.ma_su_kien, MA_SU_KIEN_CHIA_THU_CONG);
        assert_eq!(su_kien.nguoi_nhan, "u1");
        assert_eq!(su_kien.duong_dan_to_chuc, "t1.d2");
        assert_eq!(su_kien.du_lieu["source_name"], serde_json::json!("FB"));
    }

    #[test]
    fn giai_ma_su_kien_da_phan_bo() {
        let raw = br#"{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1","tree_id":7,"owner_user_id":"u2","owner_org_path":"t1.d2.b3"}}"#;
        let su_kien = giai_ma(raw)
            .expect("giai ma duoc")
            .expect("la su kien da phan bo");
        assert_eq!(su_kien.ma_su_kien, MA_SU_KIEN_CHIA_TU_DONG);
        assert_eq!(su_kien.nguoi_nhan, "u2");
    }

    #[test]
    fn giai_ma_su_kien_sla_canh_bao() {
        let raw = br#"{"event_type":"crm.sla.notify_owner","payload":{"lead_id":"l1","recipient_user_id":"u3"}}"#;
        let su_kien = giai_ma(raw)
            .expect("giai ma duoc")
            .expect("la su kien canh bao SLA");
        assert_eq!(su_kien.ma_su_kien, MA_SU_KIEN_CANH_BAO_SLA);
        assert_eq!(su_kien.nguoi_nhan, "u3");
    }

    #[test]
    fn giai_ma_su_kien_thu_hoi_kho() {
        let raw = br#"{"event_type":"crm.sla.lead_reclaimed","payload":{"lead_id":"l1","previous_owner_user_id":"u4"}}"#;
        let su_kien = giai_ma(raw)
            .expect("giai ma duoc")
            .expect("la su kien thu hoi kho");
        assert_eq!(su_kien.ma_su_kien, MA_SU_KIEN_THAU_HOI);
        assert_eq!(su_kien.nguoi_nhan, "u4");
    }

    #[test]
    fn bo_quan_su_kien_khac() {
        let raw = br#"{"event_type":"crm.pool.lead_claimed","payload":{"lead_id":"l1"}}"#;
        assert!(giai_ma(raw).expect("giai ma duoc").is_none());
    }

    #[test]
    fn su_kien_khong_co_nguoi_nhan_bi_bo_qua() {
        // Su kien khong co nguoi nhan thi khong co ai de gui, nen bo qua chu
        // khong phai loi.
        let raw = br#"{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1"}}"#;
        assert!(giai_ma(raw).expect("giai ma duoc").is_none());
    }

    #[test]
    fn su_kien_co_nguoi_nhan_rong_bi_tu_choi() {
        let raw = br#"{"event_type":"crm.leads.distributed","payload":{"lead_id":"l1","owner_user_id":"  "}}"#;
        assert!(giai_ma(raw).is_err());
    }

    #[test]
    fn json_hong_hop_le_bi_tu_choi() {
        assert!(giai_ma(b"khong phai json").is_err());
    }

    #[test]
    fn dia_chi_broker_tach_dung_ho_va_cong() {
        let dia_chi = dia_chi_broker(&["127.0.0.1:59092".to_owned()]).expect("dia chi hop le");
        assert_eq!(dia_chi.len(), 1);
        assert_eq!(dia_chi[0].host, "127.0.0.1");
        assert_eq!(dia_chi[0].port, 59092);
    }

    #[test]
    fn dia_chi_broker_khong_cong_bi_tu_choi() {
        assert!(dia_chi_broker(&["127.0.0.1".to_owned()]).is_err());
    }
}
