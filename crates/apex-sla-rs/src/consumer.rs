//! Consumer Kafka của động cơ SLA: nghe `crm.leads.lifecycle` rồi hẹn giờ SLA.
//!
//! Luồng xử lý một sự kiện:
//! 1. Giải mã phong bì sự kiện, chỉ nhận `crm.leads.lead_updated`.
//! 2. Đọc lead trong DB để biết trạng thái hiện tại, phiên bản trạng thái và thời
//!    điểm chuyển trạng thái.
//! 3. Tìm các luật SLA khớp trạng thái đó và đưa hẹn giờ vào hàng đợi Valkey.
//!
//! Sự kiện đổi trạng thái được phát bởi service Lead qua transactional outbox, nên
//! việc hẹn giờ không cần giao tiếp đồng bộ với service Lead.

use chrono::{DateTime, Utc};
use redis::aio::MultiplexedConnection;
use samsa::prelude::{
    BrokerAddress, ConsumeMessage, ConsumerGroupBuilder, TcpConnection, TopicPartitionsBuilder,
};
use serde::Deserialize;
use sqlx::PgPool;
use tokio_stream::StreamExt;

use crate::worker;

/// Topic chứa toàn bộ sự kiện vòng đời của lead.
pub const TOPIC_VONG_DOI: &str = "crm.leads.lifecycle";
/// Loại sự kiện báo lead vừa được cập nhật. Đây là tín hiệu để hẹn giờ SLA.
pub const SU_KIEN_LEAD_CAP_NHAT: &str = "crm.leads.lead_updated";
/// Nhóm consumer của động cơ SLA.
pub const NHOM_CONSUMER: &str = "apex-sla";

/// Lỗi của consumer.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("sự kiện không phải JSON hợp lệ: {0}")]
    Json(#[from] serde_json::Error),

    #[error("thiếu trường bắt buộc của phong bì sự kiện: {0}")]
    TruongThieu(String),

    #[error("lỗi Kafka: {0}")]
    Kafka(samsa::prelude::Error),

    #[error("lỗi động cơ SLA: {0}")]
    Sla(#[from] crate::Error),

    #[error("lỗi cơ sở dữ liệu: {0}")]
    CoSoDuLieu(#[from] sqlx::Error),
}

/// `samsa::Error` không implement `std::error::Error`, nên không dùng `#[from]` của `thiserror`.
impl From<samsa::prelude::Error> for Error {
    fn from(value: samsa::prelude::Error) -> Self {
        Self::Kafka(value)
    }
}

/// Cấu hình chạy consumer.
#[derive(Debug, Clone)]
pub struct CauHinh {
    /// Địa chỉ broker Kafka, dạng `host:port`.
    pub brokers: Vec<String>,
    /// Nhóm consumer.
    pub nhom: String,
    /// Topic chứa sự kiện vòng đời của lead.
    pub topic: String,
    /// Số phân vùng của topic vòng đời.
    pub so_phan_vung: i32,
}

impl CauHinh {
    /// Cấu hình mặc định: topic vòng đời, nhóm `apex-sla`, 3 phân vùng.
    pub fn mac_dinh(brokers: Vec<String>) -> Self {
        Self {
            brokers,
            nhom: NHOM_CONSUMER.to_owned(),
            topic: TOPIC_VONG_DOI.to_owned(),
            so_phan_vung: 3,
        }
    }
}

/// Dựng danh sách địa chỉ broker cho client Kafka.
fn dia_chi_broker(brokers: &[String]) -> Result<Vec<BrokerAddress>, Error> {
    let mut ket_qua = Vec::with_capacity(brokers.len());
    for broker in brokers {
        let (host, port) = broker
            .rsplit_once(':')
            .ok_or_else(|| Error::TruongThieu(format!("địa chỉ broker không hợp lệ: {broker}")))?;
        let port = port
            .parse::<u16>()
            .map_err(|_| Error::TruongThieu(format!("cổng broker không hợp lệ: {broker}")))?;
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

/// Nội dung sự kiện lead.
#[derive(Debug, Deserialize)]
struct Payload {
    lead_id: String,
}

/// Một sự kiện đã giải mã, dùng để hẹn giờ SLA.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SuKienLeadCapNhat {
    pub lead_id: String,
}

/// Trạng thái hiện tại của một lead, đọc từ DB để hẹn giờ SLA.
///
/// Dùng tuple có tên kiểu này thay vì struct với derive `FromRow`, vì crate cố tình
/// không bật feature `macros` của `sqlx` (chỉ cần truy vấn động, không cần macro
/// sinh mã lúc biên dịch). `sqlx` ghep nối tuple theo thứ tự cột trong `SELECT`.
type TrangThaiLeadHienTai = (String, i32, DateTime<Utc>, i64, Option<i32>);

/// Giải mã phong bì sự kiện.
///
/// Trả `None` khi sự kiện không phải `crm.leads.lead_updated`, tức là không thuộc
/// loại sự kiện mà động cơ SLA xử lý.
pub fn giai_ma(bytes: &[u8]) -> Result<Option<SuKienLeadCapNhat>, Error> {
    let phong_bi: PhongBi = serde_json::from_slice(bytes)?;
    if phong_bi.event_type != SU_KIEN_LEAD_CAP_NHAT {
        return Ok(None);
    }
    if phong_bi.payload.lead_id.trim().is_empty() {
        return Err(Error::TruongThieu("payload.lead_id".to_owned()));
    }
    Ok(Some(SuKienLeadCapNhat {
        lead_id: phong_bi.payload.lead_id,
    }))
}

/// Hẹn giờ SLA cho một lead vừa đổi trạng thái.
///
/// Đọc trạng thái hiện tại của lead trong DB thay vì tin vào sự kiện, vì sự kiện
/// có thể đến trễ và lúc đó trạng thái đã đổi tiếp. Hẹn giờ gắn với phiên bản
/// trạng thái hiện tại nên worker vẫn bỏ qua đúng nếu trạng thái đổi tiếp.
pub async fn hen_cho_su_kien(
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
    khoa: &str,
    su_kien: &SuKienLeadCapNhat,
) -> Result<usize, Error> {
    let hang: Option<TrangThaiLeadHienTai> = sqlx::query_as(
        r#"
        SELECT l.id::text, l.status_version, l.updated_at, l.tree_id,
               CASE WHEN s.is_counter_status THEN l.no_answer_count ELSE NULL END
        FROM leads l
        JOIN statuses s ON s.status_code = l.status
        WHERE l.id = $1::uuid
        "#,
    )
    .bind(&su_kien.lead_id)
    .fetch_optional(leads)
    .await?;

    let Some(hang) = hang else {
        tracing::warn!(lead_id = %su_kien.lead_id, "lead không tồn tại, bỏ qua hẹn giờ SLA");
        return Ok(0);
    };
    let (lead_id, status_version, updated_at, tree_id, counter_step) = hang;

    let status_code: String = sqlx::query_scalar("SELECT status FROM leads WHERE id = $1::uuid")
        .bind(&lead_id)
        .fetch_one(leads)
        .await?;

    let nguon = worker::NguonHen {
        lead_id,
        status_code,
        status_version,
        status_changed_at: updated_at,
        tree_id,
        counter_step,
    };
    let so_hen = worker::hen_cho_lead(leads, valkey, khoa, &nguon).await?;

    if so_hen > 0 {
        tracing::info!(
            lead_id = %nguon.lead_id,
            status = %nguon.status_code,
            status_version = nguon.status_version,
            so_hen,
            "đã hẹn giờ SLA"
        );
    }
    Ok(so_hen)
}

/// Kết nối vào nhóm consumer, rồi đọc và xử lý liên tục các sự kiện lead.
///
/// Hàm này chạy mãi cho đến khi có lỗi Kafka hoặc được huỷ.
pub async fn chay(
    cfg: &CauHinh,
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
    khoa: &str,
) -> Result<(), Error> {
    let dia_chi = dia_chi_broker(&cfg.brokers)?;
    let phan_vung: Vec<i32> = (0..cfg.so_phan_vung).collect();
    let phan_bo_topic = TopicPartitionsBuilder::new()
        .assign(cfg.topic.clone(), phan_vung)
        .build();

    let nhom = ConsumerGroupBuilder::<TcpConnection>::new(
        dia_chi.clone(),
        cfg.nhom.clone(),
        phan_bo_topic,
    )
    .await?
    .build()
    .await?;

    let stream = nhom.into_stream();
    tokio::pin!(stream);
    tracing::info!(nhom = %cfg.nhom, "consumer SLA đã vào nhóm");

    while let Some(lot) = stream.next().await {
        let lot = lot?;
        for tin in lot {
            xu_ly_tin(leads, valkey, khoa, &tin).await?;
        }
    }
    Ok(())
}

/// Xử lý một bản ghi Kafka. Bản ghi lỗi không làm dừng consumer, chỉ ghi log.
async fn xu_ly_tin(
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
    khoa: &str,
    tin: &ConsumeMessage,
) -> Result<(), Error> {
    let su_kien = match giai_ma(&tin.value) {
        Ok(Some(su_kien)) => su_kien,
        Ok(None) => return Ok(()),
        Err(err) => {
            tracing::error!(
                partition = tin.partition_index,
                offset = tin.offset,
                "bỏ qua sự kiện không đọc được: {err}"
            );
            return Ok(());
        }
    };
    match hen_cho_su_kien(leads, valkey, khoa, &su_kien).await {
        Ok(_) => Ok(()),
        Err(err) => {
            tracing::error!(lead_id = %su_kien.lead_id, "hẹn giờ SLA lỗi: {err}");
            Ok(())
        }
    }
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;

    #[test]
    fn giai_ma_su_kien_lead_cap_nhat() {
        let raw = br#"{"event_type":"crm.leads.lead_updated","payload":{"lead_id":"lead-1"}}"#;
        let su_kien = giai_ma(raw)
            .expect("giải mã được")
            .expect("là sự kiện lead cập nhật");
        assert_eq!(
            su_kien,
            SuKienLeadCapNhat {
                lead_id: "lead-1".to_owned()
            }
        );
    }

    #[test]
    fn bo_quan_su_kien_khac() {
        let raw = br#"{"event_type":"crm.leads.lead_created","payload":{"lead_id":"lead-1"}}"#;
        assert!(giai_ma(raw).expect("giải mã được").is_none());
    }

    #[test]
    fn lead_id_rong_bi_tu_choi() {
        let raw = br#"{"event_type":"crm.leads.lead_updated","payload":{"lead_id":"  "}}"#;
        assert!(giai_ma(raw).is_err());
    }

    #[test]
    fn json_hong_hop_le_bi_tu_choi() {
        assert!(giai_ma(b"khong phai json").is_err());
    }

    #[test]
    fn dia_chi_broker_tach_dung_ho_va_cong() {
        let dia_chi = dia_chi_broker(&["127.0.0.1:59092".to_owned()]).expect("địa chỉ hợp lệ");
        assert_eq!(dia_chi.len(), 1);
        assert_eq!(dia_chi[0].host, "127.0.0.1");
        assert_eq!(dia_chi[0].port, 59092);
    }

    #[test]
    fn dia_chi_broker_khong_cong_bi_tu_choi() {
        assert!(dia_chi_broker(&["127.0.0.1".to_owned()]).is_err());
        assert!(dia_chi_broker(&["127.0.0.1:khong_phai_so".to_owned()]).is_err());
    }
}
