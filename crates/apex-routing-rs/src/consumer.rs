//! Consumer Kafka của động cơ phân bổ: nghe `crm.leads.lead_created` rồi phân bổ lead.
//!
//! Luồng xử lý một sự kiện:
//! 1. Giải mã phong bì sự kiện, chỉ nhận `crm.leads.lead_created`.
//! 2. Lấy nguồn của lead (`source_id`) từ sự kiện, nếu không có thì lấy trong DB Lead.
//! 3. Gọi `phan_bo_lead` để chọn nút đích và giao lead cho quản lý trực tiếp của nút đó.
//!
//! Sự kiện phát ra (`crm.leads.distributed`) được ghi vào bảng `outbox_events` của DB Lead
//! trong cùng transaction với việc cập nhật lead. Relay của service Lead lo phần gửi Kafka.

use redis::aio::MultiplexedConnection;
use samsa::prelude::{
    BrokerAddress, ConsumeMessage, ConsumerGroupBuilder, TcpConnection, TopicPartitionsBuilder,
};
use serde::Deserialize;
use sqlx::PgPool;
use tokio_stream::StreamExt;

use crate::phan_bo;

/// Topic chứa toàn bộ sự kiện vòng đời của lead.
pub const TOPIC_VONG_DOI: &str = "crm.leads.lifecycle";
/// Loại sự kiện báo lead vừa được tạo. Đây là tín hiệu để bắt đầu phân bổ.
pub const SU_KIEN_LEAD_MOI: &str = "crm.leads.lead_created";
/// Nhóm consumer của động cơ phân bổ. Mọi phiên bản dùng chung nhóm để không phân bổ trùng.
pub const NHOM_CONSUMER: &str = "apex-distribution";

/// Lỗi của consumer.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("sự kiện không phải JSON hợp lệ: {0}")]
    Json(#[from] serde_json::Error),

    #[error("thiếu trường bắt buộc của phong bì sự kiện: {0}")]
    TruongThieu(String),

    #[error("lỗi Kafka: {0}")]
    Kafka(samsa::prelude::Error),

    #[error("lỗi phân bổ lead: {0}")]
    PhanBo(#[from] crate::Error),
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
    /// Cấu hình mặc định: topic vòng đời, nhóm `apex-distribution`, 3 phân vùng.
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
    #[serde(default)]
    source_id: Option<i64>,
}

/// Một sự kiện đã giải mã, dùng để gọi động cơ phân bổ.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SuKienLeadMoi {
    pub lead_id: String,
    /// Nguồn của lead. `None` nghĩa là lead không thuộc nguồn cụ thể, áp dụng chính sách chung.
    pub source_id: Option<i64>,
}

/// Giải mã phong bì sự kiện.
///
/// Trả `None` khi sự kiện không phải `crm.leads.lead_created`, tức là không thuộc
/// loại sự kiện mà động cơ phân bổ xử lý.
pub fn giai_ma(bytes: &[u8]) -> Result<Option<SuKienLeadMoi>, Error> {
    let phong_bi: PhongBi = serde_json::from_slice(bytes)?;
    if phong_bi.event_type != SU_KIEN_LEAD_MOI {
        return Ok(None);
    }
    if phong_bi.payload.lead_id.trim().is_empty() {
        return Err(Error::TruongThieu("payload.lead_id".to_owned()));
    }
    Ok(Some(SuKienLeadMoi {
        lead_id: phong_bi.payload.lead_id,
        source_id: phong_bi.payload.source_id,
    }))
}

/// Xử lý một sự kiện lead đã giải mã.
///
/// Trả `Ok(true)` nếu sự kiện đã được xử lý, `Ok(false)` nếu không phải sự kiện lead mới.
pub async fn xu_ly_su_kien(
    iam: &PgPool,
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
    su_kien: &SuKienLeadMoi,
) -> Result<bool, Error> {
    let ket_qua =
        phan_bo::phan_bo_lead(iam, leads, valkey, &su_kien.lead_id, su_kien.source_id).await?;
    tracing::info!(
        lead_id = %su_kien.lead_id,
        ?ket_qua,
        "đã xử lý sự kiện phân bổ lead"
    );
    Ok(true)
}

/// Kết nối vào nhóm consumer, rồi đọc và xử lý liên tục các sự kiện lead mới.
///
/// Hàm này chạy mãi cho đến khi có lỗi Kafka hoặc được huỷ.
pub async fn chay(
    cfg: &CauHinh,
    iam: &PgPool,
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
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
    tracing::info!(nhom = %cfg.nhom, "consumer phân bổ đã vào nhóm");

    while let Some(lot) = stream.next().await {
        let lot = lot?;
        for tin in lot {
            xu_ly_tin(iam, leads, valkey, &tin).await?;
        }
    }
    Ok(())
}

/// Xử lý một bản ghi Kafka. Bản ghi lỗi không làm dừng consumer, chỉ ghi log.
async fn xu_ly_tin(
    iam: &PgPool,
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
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
    match xu_ly_su_kien(iam, leads, valkey, &su_kien).await {
        Ok(_) => Ok(()),
        Err(err) => {
            tracing::error!(
                lead_id = %su_kien.lead_id,
                "phân bổ lead lỗi: {err}"
            );
            Ok(())
        }
    }
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;

    #[test]
    fn giai_ma_su_kien_lead_moi() {
        let raw = br#"{"event_type":"crm.leads.lead_created","payload":{"lead_id":"lead-1","source_id":7}}"#;
        let su_kien = giai_ma(raw)
            .expect("giải mã được")
            .expect("là sự kiện lead mới");
        assert_eq!(
            su_kien,
            SuKienLeadMoi {
                lead_id: "lead-1".to_owned(),
                source_id: Some(7),
            }
        );
    }

    #[test]
    fn bo_quan_su_kien_khac() {
        let raw = br#"{"event_type":"crm.leads.lead_updated","payload":{"lead_id":"lead-1"}}"#;
        assert!(giai_ma(raw).expect("giải mã được").is_none());
    }

    #[test]
    fn lead_khong_nguon_thi_khong_co_source_id() {
        let raw = br#"{"event_type":"crm.leads.lead_created","payload":{"lead_id":"lead-1"}}"#;
        let su_kien = giai_ma(raw)
            .expect("giải mã được")
            .expect("là sự kiện lead mới");
        assert_eq!(su_kien.source_id, None);
    }

    #[test]
    fn lead_id_rong_bi_tu_choi() {
        let raw = br#"{"event_type":"crm.leads.lead_created","payload":{"lead_id":"  "}}"#;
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
