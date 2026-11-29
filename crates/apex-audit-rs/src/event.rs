//! Mô hình sự kiện kiểm toán, dùng chung giữa producer Go và consumer Rust.
//!
//! Định dạng này là hợp đồng giữa `services/leads/internal/domain/audit.go` và
//! crate này. Thay đổi một bên thì phải sửa cả bên kia, vì không có bước dịch
//! trung gian nào trên đường ống.

use chrono::{DateTime, Utc};
use serde::{Deserialize, Serialize};
use uuid::Uuid;

/// Loại sự kiện của tầng 1: mọi yêu cầu HTTP đều được ghi.
pub const SU_KIEN_API_REQUEST: &str = "API_REQUEST";

/// Một sự kiện kiểm toán đã giải mã từ topic `crm.audit.events`.
///
/// Cấu trúc này khớp với `domain.AuditPayload` của service Go.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct SuKienKiemToan {
    /// Mã duy nhất của sự kiện, dùng để chống ghi trùng.
    pub event_id: String,
    /// Loại sự kiện, ví dụ `API_REQUEST` hoặc `crm.leads.status_changed`.
    pub event_type: String,
    /// Thời điểm hành động xảy ra.
    pub occurred_at: DateTime<Utc>,
    /// Cây tổ chức mà sự kiện thuộc về.
    #[serde(default)]
    pub tree_id: i64,
    /// Loại người thực hiện: `ADMIN`, `BUSINESS_USER` hoặc `SYSTEM`.
    pub actor_type: String,
    /// Mã người thực hiện. Rỗng khi `actor_type` là `SYSTEM`.
    #[serde(default)]
    pub actor_id: String,
    /// Email người thực hiện.
    #[serde(default)]
    pub actor_email: String,
    /// Nhánh tổ chức của người thực hiện.
    #[serde(default)]
    pub actor_org_path: String,
    /// Hành động cụ thể.
    pub action: String,
    /// Loại tài nguyên bị tác động.
    #[serde(default)]
    pub resource_type: String,
    /// Mã tài nguyên bị tác động.
    #[serde(default)]
    pub resource_id: String,
    /// Phương thức HTTP. Chỉ có ở tầng 1.
    #[serde(default)]
    pub http_method: String,
    /// Đường dẫn request. Chỉ có ở tầng 1.
    #[serde(default)]
    pub http_path: String,
    /// Mã trạng thái HTTP. Chỉ có ở tầng 1.
    #[serde(default)]
    pub http_status: i32,
    /// Địa chỉ IP người gọi. Chỉ có ở tầng 1.
    #[serde(default)]
    pub ip_address: String,
    /// Chuỗi user agent. Chỉ có ở tầng 1.
    #[serde(default)]
    pub user_agent: String,
    /// Mã thiết bị. Chỉ có ở tầng 1.
    #[serde(default)]
    pub device_id: String,
    /// Trạng thái trước khi thay đổi, dạng JSON đã thô.
    #[serde(default)]
    pub before_state: serde_json::Value,
    /// Trạng thái sau khi thay đổi, dạng JSON đã thô.
    #[serde(default)]
    pub after_state: serde_json::Value,
    /// Danh sách tên trường bị thay đổi.
    #[serde(default)]
    pub changed_fields: Vec<String>,
    /// Bitmask cờ rủi ro: 401, 403, 429 và truy cập vượt phạm vi.
    #[serde(default)]
    pub risk_flag: u8,
    /// Thời gian xử lý request tính bằng mili giây.
    #[serde(default)]
    pub latency_ms: i32,
}

impl SuKienKiemToan {
    /// Giải mã phong bì sự kiện từ byte của Kafka.
    ///
    /// Trả `Err` khi JSON hỏng hoặc thiếu trường bắt buộc, để consumer ghi log
    /// và bỏ qua bản ghi đó thay vì ghi sai vào kho bất biến.
    pub fn giai_ma(bytes: &[u8]) -> Result<Self, crate::Error> {
        let su_kien: SuKienKiemToan = serde_json::from_slice(bytes)?;
        su_kien.kiem_tra()?;
        Ok(su_kien)
    }

    /// Kiểm tra các trường bắt buộc.
    ///
    /// `event_id` phải là UUID hợp lệ vì cột `event_id` của ClickHouse có kiểu
    /// `UUID`, không phải `String`.
    fn kiem_tra(&self) -> Result<(), crate::Error> {
        if self.event_id.trim().is_empty() {
            return Err(crate::Error::TruongThieu("event_id".to_owned()));
        }
        if self.event_type.trim().is_empty() {
            return Err(crate::Error::TruongThieu("event_type".to_owned()));
        }
        Uuid::parse_str(self.event_id.trim())
            .map_err(|_| crate::Error::TruongThieu("event_id không phải UUID".to_owned()))?;
        Ok(())
    }

    /// Trả mã sự kiện dạng UUID để ghi vào ClickHouse.
    pub fn uuid(&self) -> Result<Uuid, crate::Error> {
        Ok(Uuid::parse_str(self.event_id.trim())?)
    }
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;

    #[test]
    fn giai_ma_su_kien_day_du() {
        let raw = br#"{
            "event_id":"0192f0c1-1111-7222-8333-444455556666",
            "event_type":"API_REQUEST",
            "occurred_at":"2026-11-30T01:00:00Z",
            "tree_id":7,
            "actor_type":"BUSINESS_USER",
            "actor_id":"11111111-1111-4111-8111-111111111111",
            "action":"TRUY_CAP_API",
            "resource_type":"API",
            "http_method":"GET",
            "http_path":"/api/v1/leads",
            "http_status":200,
            "ip_address":"10.0.0.1",
            "user_agent":"curl/8",
            "device_id":"dev-1",
            "risk_flag":0,
            "latency_ms":12
        }"#;
        let su_kien = SuKienKiemToan::giai_ma(raw).expect("giải mã được");
        assert_eq!(su_kien.event_type, SU_KIEN_API_REQUEST);
        assert_eq!(su_kien.http_status, 200);
        assert_eq!(su_kien.latency_ms, 12);
        assert!(su_kien.uuid().is_ok());
    }

    #[test]
    fn truong_tuy_chon_co_gia_tri_mac_dinh() {
        let raw = br#"{
            "event_id":"0192f0c1-1111-7222-8333-444455556666",
            "event_type":"crm.leads.status_changed",
            "occurred_at":"2026-11-30T01:00:00Z",
            "actor_type":"SYSTEM",
            "action":"DOI_TRANG_THAI"
        }"#;
        let su_kien = SuKienKiemToan::giai_ma(raw).expect("giải mã được");
        assert_eq!(su_kien.tree_id, 0);
        assert_eq!(su_kien.actor_id, "");
        assert_eq!(su_kien.http_status, 0);
        assert!(su_kien.changed_fields.is_empty());
        assert!(su_kien.before_state.is_null());
    }

    #[test]
    fn trang_thai_doi_duoc_giai_ma_thanh_object() {
        // Go gửi `before_state` và `after_state` dạng object JSON, không phải
        // chuỗi. Nếu hai bên lệch kiểu, mọi dòng tầng 2 sẽ bị bỏ qua.
        let raw = br#"{
            "event_id":"0192f0c1-1111-7222-8333-444455556666",
            "event_type":"crm.leads.status_changed",
            "occurred_at":"2026-11-30T01:00:00Z",
            "actor_type":"BUSINESS_USER",
            "action":"DOI_TRANG_THAI",
            "before_state":{"status_code":"MOI"},
            "after_state":{"status_code":"DANG_LIEN_HE"},
            "changed_fields":["status_code"]
        }"#;
        let su_kien = SuKienKiemToan::giai_ma(raw).expect("giải mã được");
        assert_eq!(
            su_kien.before_state["status_code"],
            serde_json::json!("MOI")
        );
        assert_eq!(
            su_kien.after_state["status_code"],
            serde_json::json!("DANG_LIEN_HE")
        );
        assert_eq!(su_kien.changed_fields, vec!["status_code".to_owned()]);
    }

    #[test]
    fn event_id_rong_bi_tu_choi() {
        let raw = br#"{"event_id":"","event_type":"API_REQUEST","occurred_at":"2026-11-30T01:00:00Z","actor_type":"SYSTEM","action":"X"}"#;
        assert!(SuKienKiemToan::giai_ma(raw).is_err());
    }

    #[test]
    fn event_id_khong_phai_uuid_bi_tu_choi() {
        let raw = br#"{"event_id":"khong-phai-uuid","event_type":"API_REQUEST","occurred_at":"2026-11-30T01:00:00Z","actor_type":"SYSTEM","action":"X"}"#;
        assert!(SuKienKiemToan::giai_ma(raw).is_err());
    }

    #[test]
    fn json_hong_hop_le_bi_tu_choi() {
        assert!(SuKienKiemToan::giai_ma(b"khong phai json").is_err());
    }
}
