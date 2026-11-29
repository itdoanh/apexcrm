//! Gom lô sự kiện kiểm toán rồi ghi vào ClickHouse.
//!
//! Đường ống nhật ký bất biến (`yeucau.md` §4.3) yêu cầu consumer gom lô
//! (batch insert) thay vì ghi từng dòng. Lý do:
//!
//! - Mỗi lần ghi vào ClickHouse là một lần gọi HTTP có overhead cố định.
//!   Một lô 500 dòng tiết kiệm hơn 500 lần ghi đơn lẻ rất nhiều.
//! - `MergeTree` chỉ hiệu quả khi dữ liệu đến theo lô, vì nó hợp nhất các
//!   phần (part) nhỏ thành phần lớn.
//!
//! Bảng đích `audit.audit_logs` dùng `MergeTree`, phân vùng theo tháng
//! (`PARTITION BY toYYYYMM(occurred_at)`) và có TTL 7 năm.

use std::future::Future;
use std::pin::Pin;
use std::time::Duration;

use chrono::{DateTime, Utc};
use clickhouse::{Client, Row};
use serde::{Deserialize, Serialize};

use crate::event::SuKienKiemToan;

/// Tên bảng đích trong database `audit`.
pub const BANG_AUDIT_LOGS: &str = "audit_logs";

/// UUID dùng cho hành động của hệ thống, khi không có người gọi xác định.
///
/// Cột `actor_id` của ClickHouse có kiểu `UUID` nên không thể để rỗng. Hành
/// động của hệ thống dùng UUID toàn số 0, giá trị này không thuộc về bất kỳ
/// người dùng nào nên vẫn giữ được tính chất "không ai chịu trách nhiệm".
pub const UUID_HE_THONG: &str = "00000000-0000-0000-0000-000000000000";

/// Một dòng của bảng `audit.audit_logs`.
///
/// Tên trường khớp chính xác tên cột trong bảng, vì derive `Row` của crate
/// `clickhouse` sinh ra danh sách cột từ tên trường.
#[derive(Debug, Clone, Row, Serialize, Deserialize)]
pub struct DongAuditLog {
    /// Thời điểm hành động xảy ra.
    #[serde(with = "clickhouse::serde::chrono::datetime64::millis")]
    pub occurred_at: DateTime<Utc>,
    /// Mã duy nhất của sự kiện.
    #[serde(with = "clickhouse::serde::uuid")]
    pub event_id: uuid::Uuid,
    /// Loại sự kiện.
    pub event_type: String,
    /// Cây tổ chức mà sự kiện thuộc về.
    pub tree_id: i64,
    /// Loại người thực hiện.
    pub actor_type: String,
    /// Mã người thực hiện.
    #[serde(with = "clickhouse::serde::uuid")]
    pub actor_id: uuid::Uuid,
    /// Email người thực hiện.
    pub actor_email: String,
    /// Nhánh tổ chức của người thực hiện.
    pub actor_org_path: String,
    /// Hành động cụ thể.
    pub action: String,
    /// Loại tài nguyên bị tác động.
    pub resource_type: String,
    /// Mã tài nguyên bị tác động.
    pub resource_id: String,
    /// Phương thức HTTP.
    pub http_method: String,
    /// Đường dẫn request.
    pub http_path: String,
    /// Mã trạng thái HTTP.
    pub http_status: u16,
    /// Địa chỉ IP người gọi.
    pub ip_address: String,
    /// Chuỗi user agent.
    pub user_agent: String,
    /// Mã thiết bị.
    pub device_id: String,
    /// Trạng thái trước khi thay đổi, dạng JSON đã thô.
    pub before_json: String,
    /// Trạng thái sau khi thay đổi, dạng JSON đã thô.
    pub after_json: String,
    /// Danh sách tên trường bị thay đổi.
    pub changed_fields: Vec<String>,
    /// Bitmask cờ rủi ro.
    pub risk_flag: u8,
    /// Thời gian xử lý request.
    pub latency_ms: u32,
}

impl DongAuditLog {
    /// Chuyển sự kiện đã giải mã thành dòng của bảng ClickHouse.
    ///
    /// Trả `None` khi sự kiện không đủ thông tin để ghi, ví dụ `event_id` không
    /// phải UUID. Dòng đó bị bỏ qua thay vì làm hỏng cả lô.
    pub fn tu_su_kien(su_kien: &SuKienKiemToan) -> Option<Self> {
        let event_id = su_kien.uuid().ok()?;
        // Người thực hiện rỗng nghĩa là hệ thống tự hành động.
        let actor_id = if su_kien.actor_id.trim().is_empty() {
            uuid::Uuid::parse_str(UUID_HE_THONG).ok()?
        } else {
            uuid::Uuid::parse_str(su_kien.actor_id.trim()).ok()?
        };
        Some(Self {
            occurred_at: su_kien.occurred_at,
            event_id,
            event_type: su_kien.event_type.clone(),
            tree_id: su_kien.tree_id,
            actor_type: su_kien.actor_type.clone(),
            actor_id,
            actor_email: su_kien.actor_email.clone(),
            actor_org_path: su_kien.actor_org_path.clone(),
            action: su_kien.action.clone(),
            resource_type: su_kien.resource_type.clone(),
            resource_id: su_kien.resource_id.clone(),
            http_method: su_kien.http_method.clone(),
            http_path: su_kien.http_path.clone(),
            // `http_status` là UInt16 nên giá trị âm phải bị chặn lại.
            http_status: u16::try_from(su_kien.http_status).unwrap_or(u16::MAX),
            ip_address: su_kien.ip_address.clone(),
            user_agent: su_kien.user_agent.clone(),
            device_id: su_kien.device_id.clone(),
            before_json: chuoi_json(&su_kien.before_state),
            after_json: chuoi_json(&su_kien.after_state),
            changed_fields: su_kien.changed_fields.clone(),
            risk_flag: su_kien.risk_flag,
            // `latency_ms` là UInt32 nên giá trị âm phải bị chặn lại.
            latency_ms: u32::try_from(su_kien.latency_ms).unwrap_or(0),
        })
    }
}

/// Chuyển trạng thái JSON thô của sự kiện thành chuỗi lưu vào ClickHouse.
///
/// Cột `before_json` và `after_json` có kiểu `String`. Trạng thái rỗng được ghi
/// là chuỗi rỗng, tương ứng với việc Go bỏ trường khỏi JSON khi không có.
fn chuoi_json(value: &serde_json::Value) -> String {
    match value {
        serde_json::Value::Null => String::new(),
        serde_json::Value::String(text) => text.clone(),
        khac => khac.to_string(),
    }
}

/// Một lô sự kiện chờ ghi vào ClickHouse.
#[derive(Debug, Default)]
pub struct Batch {
    /// Các dòng chờ ghi.
    pub rows: Vec<DongAuditLog>,
    /// Số sự kiện bị bỏ qua vì thiếu thông tin.
    pub skipped: usize,
}

impl Batch {
    /// Tạo lô rỗng với sức chứa tối đa cho trước.
    pub fn with_capacity(capacity: usize) -> Self {
        Self {
            rows: Vec::with_capacity(capacity),
            skipped: 0,
        }
    }

    /// Thêm một sự kiện vào lô.
    ///
    /// Trả `true` nếu sự kiện được nhận. Sự kiện thiếu thông tin bị đếm vào
    /// `skipped` và bị bỏ qua, không làm hỏng lô.
    pub fn them(&mut self, su_kien: &SuKienKiemToan) -> bool {
        match DongAuditLog::tu_su_kien(su_kien) {
            Some(dong) => {
                self.rows.push(dong);
                true
            }
            None => {
                self.skipped += 1;
                false
            }
        }
    }

    /// Số dòng trong lô.
    pub fn len(&self) -> usize {
        self.rows.len()
    }

    /// Lô có rỗng không.
    pub fn is_empty(&self) -> bool {
        self.rows.is_empty()
    }

    /// Xoá lô để dùng lại.
    pub fn xoa(&mut self) {
        self.rows.clear();
        self.skipped = 0;
    }
}

/// Nơi ghi lô nhật ký xuống.
///
/// Trait dùng future đã đóng gói thay vì `async fn`, để nó là *dyn
/// compatible*. Nhờ vậy consumer có thể nhận bất kỳ người ghi nào, kể cả bộ
/// ghi giả trong kiểm thử, mà không phải sinh mã lại cho từng loại.
///
/// Ràng buộc `Sync` là bắt buộc vì consumer chạy trong một tác vụ nền, mà
/// tác vụ nền của Tokio phải `Send`. Người ghi vì vậy phải dùng được đồng thời
/// từ nhiều luồng.
pub trait BatchWriter: Sync {
    /// Ghi một lô dòng vào kho lưu trữ bất biến.
    fn ghi<'a>(
        &'a self,
        rows: &'a [DongAuditLog],
    ) -> Pin<Box<dyn Future<Output = Result<(), crate::Error>> + Send + 'a>>;
}

/// Người ghi vào ClickHouse.
///
/// Chỉ dùng `INSERT`. Không có lệnh `ALTER`, `UPDATE`, `DELETE` hay `DROP`
/// trong crate này, và tài khoản ClickHouse dùng cho consumer cũng không được
/// cấp các quyền đó. Nhờ vậy nhật ký là bất biến theo cả thiết kế lẫn phân
/// quyền.
#[derive(Clone)]
pub struct ClickHouseWriter {
    client: Client,
}

impl ClickHouseWriter {
    /// Tạo người ghi từ cấu hình kết nối.
    ///
    /// `database` mặc định là `audit`, nơi chứa bảng `audit_logs`.
    pub fn new(
        url: &str,
        user: &str,
        password: &str,
        database: &str,
    ) -> Result<Self, crate::Error> {
        let client = Client::default()
            .with_url(url)
            .with_database(database)
            .with_user(user)
            .with_password(password);
        Ok(Self { client })
    }

    /// Tạo người ghi từ client có sẵn. Dùng trong kiểm thử.
    pub fn tu_client(client: Client) -> Self {
        Self { client }
    }

    /// Kiểm tra kết nối tới ClickHouse.
    pub async fn kiem_tra(&self) -> Result<(), crate::Error> {
        let _: u64 = self
            .client
            .query("SELECT count() FROM audit_logs")
            .fetch_one()
            .await?;
        Ok(())
    }
}

impl BatchWriter for ClickHouseWriter {
    fn ghi<'a>(
        &'a self,
        rows: &'a [DongAuditLog],
    ) -> Pin<Box<dyn Future<Output = Result<(), crate::Error>> + Send + 'a>> {
        Box::pin(async move {
            if rows.is_empty() {
                return Ok(());
            }
            let mut insert = self.client.insert(BANG_AUDIT_LOGS)?;
            for row in rows {
                insert.write(row).await?;
            }
            insert.end().await?;
            Ok(())
        })
    }
}

/// Khoảng thời gian chờ tối đa cho một lần ghi lô.
pub const THOI_GIAN_CHO_GHI: Duration = Duration::from_secs(30);

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;

    fn su_kien_mau() -> SuKienKiemToan {
        SuKienKiemToan::giai_ma(
            br#"{
                "event_id":"0192f0c1-1111-7222-8333-444455556666",
                "event_type":"API_REQUEST",
                "occurred_at":"2026-11-30T01:00:00Z",
                "tree_id":7,
                "actor_type":"BUSINESS_USER",
                "actor_id":"11111111-1111-4111-8111-111111111111",
                "actor_email":"sale@example.vn",
                "actor_org_path":"org_1.org_2",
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
            }"#,
        )
        .expect("giải mã được")
    }

    #[test]
    fn chuyen_doi_su_kien_thanh_dong() {
        let dong = DongAuditLog::tu_su_kien(&su_kien_mau()).expect("chuyển đổi được");
        assert_eq!(dong.tree_id, 7);
        assert_eq!(dong.http_status, 200);
        assert_eq!(dong.latency_ms, 12);
        assert_eq!(dong.actor_email, "sale@example.vn");
        assert_eq!(dong.actor_org_path, "org_1.org_2");
    }

    #[test]
    fn actor_rong_dung_uuid_he_thong() {
        let mut su_kien = su_kien_mau();
        su_kien.actor_id = String::new();
        su_kien.actor_type = "SYSTEM".to_owned();
        let dong = DongAuditLog::tu_su_kien(&su_kien).expect("chuyển đổi được");
        assert_eq!(dong.actor_id.to_string(), UUID_HE_THONG);
        assert_eq!(dong.actor_type, "SYSTEM");
    }

    #[test]
    fn http_status_am_bi_chuyen_thanh_max() {
        let mut su_kien = su_kien_mau();
        su_kien.http_status = -1;
        let dong = DongAuditLog::tu_su_kien(&su_kien).expect("chuyển đổi được");
        assert_eq!(dong.http_status, u16::MAX);
    }

    #[test]
    fn latency_am_bi_chuyen_thanh_0() {
        let mut su_kien = su_kien_mau();
        su_kien.latency_ms = -5;
        let dong = DongAuditLog::tu_su_kien(&su_kien).expect("chuyển đổi được");
        assert_eq!(dong.latency_ms, 0);
    }

    #[test]
    fn trang_thai_roi_vao_cot_json_vao_bang_kiểm_toan() {
        let mut su_kien = su_kien_mau();
        su_kien.before_state = serde_json::json!({"status_code":"MOI"});
        su_kien.after_state = serde_json::json!({"status_code":"DANG_LIEN_HE"});
        let dong = DongAuditLog::tu_su_kien(&su_kien).expect("chuyển đổi được");
        assert_eq!(dong.before_json, r#"{"status_code":"MOI"}"#);
        assert_eq!(dong.after_json, r#"{"status_code":"DANG_LIEN_HE"}"#);
    }

    #[test]
    fn trang_thai_khong_co_ghi_chuoi_rong() {
        let mut su_kien = su_kien_mau();
        su_kien.before_state = serde_json::Value::Null;
        su_kien.after_state = serde_json::Value::Null;
        let dong = DongAuditLog::tu_su_kien(&su_kien).expect("chuyển đổi được");
        assert_eq!(dong.before_json, "");
        assert_eq!(dong.after_json, "");
    }

    #[test]
    fn lo_dem_dong_va_bang_bo_quan() {
        let mut batch = Batch::with_capacity(4);
        assert!(batch.them(&su_kien_mau()));
        let mut hong = su_kien_mau();
        hong.event_id = "khong-phai-uuid".to_owned();
        assert!(!batch.them(&hong));
        assert_eq!(batch.len(), 1);
        assert_eq!(batch.skipped, 1);
        batch.xoa();
        assert!(batch.is_empty());
        assert_eq!(batch.skipped, 0);
    }
}
