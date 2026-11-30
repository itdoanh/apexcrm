//! Hàng đợi trễ SLA trong Valkey (`docs/06` phân hệ 6).
//!
//! Toàn bộ hẹn giờ nằm trong **một** SortedSet `sla:queue`:
//! - Điểm (score) là thời điểm kích hoạt, tính bằng mili giây kể từ Unix epoch.
//! - Giá trị (member) là mã hẹn giờ, chứa `lead_id`, `rule_id` và `status_version`.
//!
//! Worker lấy hẹn giờ bằng `ZPOPMIN` với giá trị ngưỡng bằng thời điểm hiện tại.
//! `ZPOPMIN` là lệnh nguyên tử: trong nhiều worker chạy song song chỉ một worker
//! lấy được một hẹn giờ cụ thể. Nếu dùng `ZRANGEBYSCORE` rồi `ZREM` thì hai worker
//! có thể cùng đọc được một phần tử và cùng chạy hành động.

use chrono::{DateTime, Utc};
use redis::aio::MultiplexedConnection;
use serde::{Deserialize, Serialize};

use crate::{Error, MUI_GIO_MAC_DINH};

/// Khóa SortedSet chứa toàn bộ hẹn giờ SLA.
///
/// Một khóa duy nhất cho toàn hệ thống, không chia theo cây tổ chức: luật SLA có
/// hiệu lực toàn hệ thống nên mọi cây dùng chung một hàng đợi.
pub const KHOA_HANG_DOI: &str = "sla:queue";

/// Biến môi trường ghi đè khóa hàng đợi.
///
/// Hàng đợi SLA là **một khóa dùng chung** nên hai bản chạy cùng một Valkey sẽ
/// tranh nhau phần tử: worker của bản này `ZPOPMIN` mất hẹn giờ của bản kia. Dùng
/// biến này để mỗi môi trường (dev, staging, kiểm thử) có hàng đợi riêng mà
/// không phải sửa mã nguồn.
pub const BIEN_KHOA_HANG_DOI: &str = "SLA_QUEUE_KEY";

/// Khóa hàng đợi của môi trường hiện tại.
///
/// Đọc từ `SLA_QUEUE_KEY`; nếu không có thì dùng [`KHOA_HANG_DOI`].
pub fn khoa_hang_doi() -> String {
    match std::env::var(BIEN_KHOA_HANG_DOI) {
        Ok(gia_tri) if !gia_tri.trim().is_empty() => gia_tri.trim().to_owned(),
        _ => KHOA_HANG_DOI.to_owned(),
    }
}

/// Một hẹn giờ SLA trong hàng đợi.
///
/// `status_version` là phiên bản trạng thái của lead lúc hẹn giờ. Worker đối chiếu
/// với phiên bản hiện tại trước khi chạy hành động.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct HenGio {
    /// Mã hẹn giờ, duy nhất. Dùng làm thành viên của SortedSet.
    pub id: String,
    /// Lead được hẹn giờ.
    pub lead_id: String,
    /// Luật SLA kích hoạt.
    pub rule_id: i64,
    /// Phiên bản trạng thái của lead lúc hẹn giờ.
    pub status_version: i32,
    /// Thời điểm kích hoạt dự kiến.
    pub trigger_at: DateTime<Utc>,
    /// Bậc đếm của trạng thái lúc hẹn giờ. `None` nghĩa là trạng thái không đếm.
    #[serde(default)]
    pub counter_step: Option<i32>,
    /// Mã trạng thái của lead lúc hẹn giờ.
    pub status_code: String,
    /// Cây tổ chức của lead, dùng để tìm kho đích khi thu hồi.
    pub tree_id: i64,
    /// Thời điểm chuyển sang trạng thái hiện tại, tức lúc bắt đầu đo thời gian chờ.
    pub status_changed_at: DateTime<Utc>,
    /// Múi giờ dùng để tính giờ hành chính.
    #[serde(default = "mui_gio_mac_dinh")]
    pub timezone: String,
}

/// Múi giờ mặc định khi hẹn giờ không kèm múi giờ.
fn mui_gio_mac_dinh() -> String {
    MUI_GIO_MAC_DINH.to_owned()
}

/// Điểm (score) của một hẹn giờ trong SortedSet: mili giây kể từ Unix epoch.
pub fn diem_hen_gio(hen: &HenGio) -> i64 {
    hen.trigger_at.timestamp_millis()
}

/// Đóng gói một hẹn giờ thành chuỗi JSON làm thành viên của SortedSet.
fn dong_goi(hen: &HenGio) -> Result<String, Error> {
    Ok(serde_json::to_string(hen)?)
}

/// Giải mã một hẹn giờ từ thành viên của SortedSet.
fn giai_ma(raw: &str) -> Result<HenGio, Error> {
    Ok(serde_json::from_str(raw)?)
}

/// Thêm một hẹn giờ vào hàng đợi.
///
/// Nếu cùng một mã hẹn giờ đã có trong hàng đợi thì lệnh `ZADD` ghi đè điểm và
/// giá trị, nên việc hẹn lại cùng một luật trong cùng một phiên bản trạng thái không
/// sinh ra hàng đợi rác.
///
/// `khoa` là khóa SortedSet đích, xem [`khoa_hang_doi`].
pub async fn them_hen_gio(
    valkey: &mut MultiplexedConnection,
    khoa: &str,
    hen: &HenGio,
) -> Result<(), Error> {
    let thanh_vien = dong_goi(hen)?;
    let _: i64 = redis::cmd("ZADD")
        .arg(khoa)
        .arg(diem_hen_gio(hen))
        .arg(&thanh_vien)
        .query_async(valkey)
        .await?;
    Ok(())
}

/// Xoá một hẹn giờ khỏi hàng đợi.
///
/// Dùng khi luật SLA bị vô hiệu hoá hoặc khi lead đã đổi trạng thái và ta muốn
/// hủy hẹn giờ cũ thay vì để worker tự bỏ qua.
pub async fn xoa_hen_gio(
    valkey: &mut MultiplexedConnection,
    khoa: &str,
    hen: &HenGio,
) -> Result<bool, Error> {
    let thanh_vien = dong_goi(hen)?;
    let da_xoa: i64 = redis::cmd("ZREM")
        .arg(khoa)
        .arg(&thanh_vien)
        .query_async(valkey)
        .await?;
    Ok(da_xoa > 0)
}

/// Lấy tối đa `toi_da` hẹn giờ đến hạn và pop chúng khỏi hàng đợi.
///
/// Dùng `ZPOPMIN` với ngưỡng là thời điểm hiện tại. Lệnh này nguyên tử: chỉ một
/// worker nhận được mỗi hẹn giờ, kể cả khi nhiều worker chạy song song.
///
/// `ZPOPMIN` luôn trả về cặp `<thành viên> <điểm>` xen kẽ nhau, nên phải ghép cặp
/// thủ công. Lệnh này **không** nhận tham số `WITHSCORES` như `ZRANDMEMBER`.
///
/// Hẹn giờ không đọc được (JSON hỏng) vẫn bị pop ra khỏi hàng đợi, nếu không nó sẽ
/// chặn mãi ở đầu hàng đợi và chặn luôn các hẹn giờ hợp lệ phía sau.
pub async fn lay_hen_gio_den_han(
    valkey: &mut MultiplexedConnection,
    khoa: &str,
    gioi_han: DateTime<Utc>,
    toi_da: usize,
) -> Result<Vec<HenGio>, Error> {
    let ngay = gioi_han.timestamp_millis();
    let mut ket_qua = Vec::new();
    for _ in 0..toi_da {
        let hang: Vec<String> = redis::cmd("ZPOPMIN")
            .arg(khoa)
            .arg(1)
            .query_async(valkey)
            .await?;
        if hang.len() < 2 {
            // Không có phần tử nào trong hàng đợi.
            break;
        }
        let thanh_vien = hang[0].clone();
        let diem: i64 = hang[1].parse().map_err(|_| {
            Error::MaHoa(serde_json::Error::io(std::io::Error::new(
                std::io::ErrorKind::InvalidData,
                "điểm hẹn giờ không phải số nguyên",
            )))
        })?;
        // Điểm lớn hơn thời điểm hiện tại nghĩa là hẹn giờ chưa đến hạn. Trả lại
        // vào hàng đợi và dừng, vì SortedSet luôn sắp theo điểm tăng dần.
        if diem > ngay {
            let _: i64 = redis::cmd("ZADD")
                .arg(khoa)
                .arg(diem)
                .arg(&thanh_vien)
                .query_async(valkey)
                .await?;
            break;
        }
        match giai_ma(&thanh_vien) {
            Ok(hen) => ket_qua.push(hen),
            Err(err) => {
                tracing::error!(
                    thanh_vien = %thanh_vien,
                    "bỏ qua hẹn giờ SLA không đọc được: {err}"
                );
            }
        }
    }
    Ok(ket_qua)
}

/// Đếm số hẹn giờ đang chờ trong hàng đợi.
///
/// Dùng để giám sát và kiểm thử giới hạn bộ nhớ.
pub async fn dem_hen_gio(valkey: &mut MultiplexedConnection, khoa: &str) -> Result<i64, Error> {
    let so: i64 = redis::cmd("ZCARD").arg(khoa).query_async(valkey).await?;
    Ok(so)
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;
    use chrono::TimeZone;

    fn hen_mau() -> HenGio {
        HenGio {
            id: "hen-1".to_owned(),
            lead_id: "lead-1".to_owned(),
            rule_id: 7,
            status_version: 3,
            trigger_at: Utc.with_ymd_and_hms(2026, 1, 2, 3, 4, 5).unwrap(),
            counter_step: Some(2),
            status_code: "KHONG_NGHE_MAY".to_owned(),
            tree_id: 11,
            status_changed_at: Utc.with_ymd_and_hms(2026, 1, 2, 2, 0, 0).unwrap(),
            timezone: MUI_GIO_MAC_DINH.to_owned(),
        }
    }

    #[test]
    fn diem_la_mili_giay_tu_epoch() {
        let hen = hen_mau();
        assert_eq!(
            diem_hen_gio(&hen),
            hen.trigger_at.timestamp_millis(),
            "điểm phải là mili giây kể từ Unix epoch"
        );
    }

    #[test]
    fn dong_goi_va_giai_ma_giu_nguyen_noi_dung() {
        let hen = hen_mau();
        let chuoi = dong_goi(&hen).expect("đóng gói được");
        let doc_lai = giai_ma(&chuoi).expect("giải mã được");
        assert_eq!(doc_lai, hen);
    }

    #[test]
    fn giai_ma_noi_dung_hong_bi_tu_choi() {
        assert!(giai_ma("khong phai json").is_err());
    }

    #[test]
    fn hui_dong_mui_gio_mac_dinh() {
        let hen: HenGio = serde_json::from_str(
            r#"{"id":"h","lead_id":"l","rule_id":1,"status_version":0,
                "trigger_at":"2026-01-02T03:04:05Z","status_code":"X","tree_id":1,
                "status_changed_at":"2026-01-02T02:00:00Z"}"#,
        )
        .expect("giải mã được");
        assert_eq!(hen.timezone, MUI_GIO_MAC_DINH);
        assert_eq!(hen.counter_step, None);
    }

    #[test]
    fn khoa_mac_dinh_khi_khong_co_bien_moi_truong() {
        // `khoa_hang_doi` đọc biến môi trường nên không thể kiểm chứng song song
        // với test khác. Kiểm chứng nhánh không đặt biến bằng cách gọi hàm khi
        // biến chưa tồn tại trong môi trường kiểm thử.
        if std::env::var(BIEN_KHOA_HANG_DOI).is_ok() {
            return;
        }
        assert_eq!(khoa_hang_doi(), KHOA_HANG_DOI);
    }
}
