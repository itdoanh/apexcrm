//! Consumer Kafka của đường ống kiểm toán: nghe `crm.audit.events` rồi gom lô ghi
//! vào ClickHouse.
//!
//! Luồng xử lý:
//! 1. Giải mã phong bì sự kiện kiểm toán.
//! 2. Gom vào lô cho tới khi đủ `kich_thuoc_lo` hoặc hết thời gian chờ.
//! 3. Ghi lô xuống ClickHouse bằng một lệnh `INSERT`.
//!
//! Sự kiện không đọc được chỉ được ghi log rồi bỏ qua: nhật ký là kho bất biến,
//! ghi một dòng sai vào còn tệ hơn bỏ qua một dòng hỏng. Lỗi ghi xuống
//! ClickHouse thì thử lại cả lô, không bỏ dòng nào.

use std::time::Duration;

use samsa::prelude::{
    BrokerAddress, ConsumeMessage, ConsumerGroupBuilder, TcpConnection, TopicPartitionsBuilder,
};
use tokio_stream::StreamExt;

use crate::batch::{Batch, BatchWriter};
use crate::event::SuKienKiemToan;

/// Topic chứa toàn bộ sự kiện kiểm toán.
pub const TOPIC_KIEM_TOAN: &str = "crm.audit.events";
/// Nhóm consumer của đường ống kiểm toán.
pub const NHOM_CONSUMER: &str = "apex-audit";

/// Cấu hình chạy consumer.
#[derive(Debug, Clone)]
pub struct CauHinh {
    /// Địa chỉ broker Kafka, dạng `host:port`.
    pub brokers: Vec<String>,
    /// Nhóm consumer.
    pub nhom: String,
    /// Topic chứa sự kiện kiểm toán.
    pub topic: String,
    /// Số phân vùng của topic.
    pub so_phan_vung: i32,
    /// Số dòng tối đa trong một lô ghi xuống ClickHouse.
    pub kich_thuoc_lo: usize,
    /// Thời gian chờ tối đa trước khi ghi lô dù chưa đủ số dòng.
    pub thoi_gian_cho: Duration,
}

impl CauHinh {
    /// Cấu hình mặc định: topic kiểm toán, nhóm `apex-audit`, 3 phân vùng.
    pub fn mac_dinh(brokers: Vec<String>) -> Self {
        Self {
            brokers,
            nhom: NHOM_CONSUMER.to_owned(),
            topic: TOPIC_KIEM_TOAN.to_owned(),
            so_phan_vung: 3,
            kich_thuoc_lo: 500,
            thoi_gian_cho: Duration::from_secs(2),
        }
    }
}

/// Dựng danh sách địa chỉ broker cho client Kafka.
fn dia_chi_broker(brokers: &[String]) -> Result<Vec<BrokerAddress>, crate::Error> {
    let mut ket_qua = Vec::with_capacity(brokers.len());
    for broker in brokers {
        let (host, port) = broker.rsplit_once(':').ok_or_else(|| {
            crate::Error::TruongThieu(format!("địa chỉ broker không hợp lệ: {broker}"))
        })?;
        let port = port.parse::<u16>().map_err(|_| {
            crate::Error::TruongThieu(format!("cổng broker không hợp lệ: {broker}"))
        })?;
        ket_qua.push(BrokerAddress {
            host: host.to_owned(),
            port,
        });
    }
    Ok(ket_qua)
}

/// Kết nối vào nhóm consumer, rồi đọc và ghi lô liên tục các sự kiện kiểm toán.
///
/// Hàm này chạy mãi cho đến khi có lỗi Kafka hoặc được huỷ.
pub async fn chay(cfg: &CauHinh, writer: &dyn BatchWriter) -> Result<(), crate::Error> {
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
    tracing::info!(nhom = %cfg.nhom, topic = %cfg.topic, "consumer kiểm toán đã vào nhóm");

    let mut batch = Batch::with_capacity(cfg.kich_thuoc_lo);
    let mut tick = tokio::time::interval(cfg.thoi_gian_cho);
    tick.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);

    loop {
        tokio::select! {
            lot = stream.next() => {
                let Some(lot) = lot else {
                    tracing::warn!("stream Kafka kết thúc");
                    return Ok(());
                };
                let lot = lot?;
                for tin in lot {
                    them_vao_lo(&mut batch, &tin, cfg.kich_thuoc_lo);
                }
                if batch.len() >= cfg.kich_thuoc_lo {
                    ghi_lo(writer, &mut batch).await;
                }
            }
            _ = tick.tick() => {
                if !batch.is_empty() {
                    ghi_lo(writer, &mut batch).await;
                }
            }
        }
    }
}

/// Thêm một bản ghi Kafka vào lô, bỏ qua bản ghi không đọc được.
fn them_vao_lo(batch: &mut Batch, tin: &ConsumeMessage, gioi_han: usize) {
    match SuKienKiemToan::giai_ma(&tin.value) {
        Ok(su_kien) => {
            batch.them(&su_kien);
        }
        Err(err) => {
            tracing::error!(
                partition = tin.partition_index,
                offset = tin.offset,
                "bỏ qua sự kiện kiểm toán không đọc được: {err}"
            );
        }
    }
    if batch.len() > gioi_han {
        // Lô vượt giới hạn thì không thêm nữa. Việc ghi lô diễn ra ở vòng lặp
        // chính, nên lô sẽ được ghi ngay sau khi thoát khỏi khối xử lý.
        tracing::warn!("lô nhật ký vượt giới hạn, sẽ được ghi ở vòng tiếp theo");
    }
}

/// Ghi lô xuống ClickHouse và xoá lô khi thành công.
///
/// Lỗi ghi không làm dừng consumer: lô được giữ lại và thử ghi lại ở vòng sau.
async fn ghi_lo(writer: &dyn BatchWriter, batch: &mut Batch) {
    if batch.is_empty() {
        return;
    }
    let so_dong = batch.len();
    match writer.ghi(&batch.rows).await {
        Ok(()) => {
            tracing::info!(so_dong, "đã ghi lô nhật ký kiểm toán vào ClickHouse");
            batch.xoa();
        }
        Err(err) => {
            tracing::error!(so_dong, "ghi lô nhật ký kiểm toán lỗi: {err}");
        }
    }
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;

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
        assert!(dia_chi_broker(&["127.0.0.1:khong-phai-so".to_owned()]).is_err());
    }

    #[test]
    fn cau_hinh_mac_dinh_dung_topic_kiem_toan() {
        let cfg = CauHinh::mac_dinh(vec!["127.0.0.1:59092".to_owned()]);
        assert_eq!(cfg.topic, TOPIC_KIEM_TOAN);
        assert_eq!(cfg.nhom, NHOM_CONSUMER);
        assert_eq!(cfg.so_phan_vung, 3);
        assert!(cfg.kich_thuoc_lo > 0);
    }
}
