//! Đọc trực tiếp outbox kiểm toán của PostgreSQL rồi gom lô ghi vào ClickHouse.
//!
//! Đây là thay thế cho kiến trúc "Go poll outbox → đẩy Kafka → Rust consumer
//! đọc Kafka". Kiến trúc cũ có một chặng trung gian không cần thiết:
//!
//! - Sự kiện phải được mã hóa thành JSON rồi giải mã lại ở phía Rust, dù
//!   cả hai vế đều là định dạng cột rõ ràng.
//! - Chạy một broker Kafka chỉ để chuyển tiếp một loại sự kiện là tốn tài nguyên
//!   vô ích (broker, phân vùng, retention, consumer group).
//! - Độ trễ thêm một chặng ghi + đọc disk của Kafka.
//!
//! Ở đây crate Rust đọc thẳng bảng `outbox_audit_events` bằng cơ chế
//! `FOR UPDATE SKIP LOCKED`, nên nhiều bản sao chạy song song không ghi trùng
//! một dòng. Dòng chỉ được đánh dấu `published_at` **sau khi** lô đã ghi thành
//! công vào ClickHouse, đúng nguyên tắc "không mất dòng" của `yeucau.md` §4.
//!
//! ```text
//! Go API ──> outbox_audit_events (PostgreSQL, cùng transaction nghiệp vụ)
//!                          │
//!                          │ FOR UPDATE SKIP LOCKED
//!                          ▼
//!              Rust audit poller ──batch insert──> ClickHouse audit.audit_logs
//!                          │
//!                          └── published_at = NOW() (chỉ sau khi ghi thành công)
//! ```

use std::time::Duration;

use chrono::{DateTime, Utc};
use sqlx::postgres::PgPoolOptions;
use sqlx::{PgPool, Row};

use crate::batch::{Batch, BatchWriter, DongAuditLog};

/// Cấu hình chạy bộ đọc outbox kiểm toán.
#[derive(Debug, Clone)]
pub struct CauHinh {
    /// Số dòng tối đa trong một lô đọc từ outbox.
    pub kich_thuoc_lo: usize,
    /// Chu kỳ quét outbox khi không còn dòng nào chờ ghi.
    pub chu_ky_quet: Duration,
}

impl Default for CauHinh {
    fn default() -> Self {
        Self {
            kich_thuoc_lo: 500,
            chu_ky_quet: Duration::from_secs(1),
        }
    }
}

/// Một dòng outbox kiểm toán đọc thẳng từ PostgreSQL.
///
/// Khác với `SuKienKiemToan`, cấu trúc này **không** đi qua JSON: đọc thẳng từ
/// cột nên không có bước mã hóa/giải mã và không thể lệch kiểu do thay đổi hợp
/// đồng phong bì.
#[derive(Debug, Clone)]
pub struct DongOutbox {
    /// Khóa nội bộ của dòng outbox, dùng để đánh dấu đã ghi.
    pub id: i64,
    /// Mã sự kiện dạng UUID.
    pub event_id: uuid::Uuid,
    /// Loại sự kiện.
    pub event_type: String,
    /// Thời điểm hành động xảy ra.
    pub occurred_at: DateTime<Utc>,
    /// Cây tổ chức mà sự kiện thuộc về.
    pub tree_id: i64,
    /// Loại người thực hiện.
    pub actor_type: String,
    /// Mã người thực hiện. Rỗng khi hệ thống tự hành động.
    pub actor_id: String,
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
    /// Phương thức HTTP. Chỉ có ở tầng 1.
    pub http_method: String,
    /// Đường dẫn request. Chỉ có ở tầng 1.
    pub http_path: String,
    /// Mã trạng thái HTTP. Chỉ có ở tầng 1.
    pub http_status: i32,
    /// Địa chỉ IP người gọi. Chỉ có ở tầng 1.
    pub ip_address: String,
    /// Chuỗi user agent. Chỉ có ở tầng 1.
    pub user_agent: String,
    /// Mã thiết bị. Chỉ có ở tầng 1.
    pub device_id: String,
    /// Trạng thái trước khi thay đổi, dạng JSON thô.
    pub before_json: String,
    /// Trạng thái sau khi thay đổi, dạng JSON thô.
    pub after_json: String,
    /// Danh sách tên trường bị thay đổi.
    pub changed_fields: Vec<String>,
    /// Bitmask cờ rủi ro.
    pub risk_flag: i16,
    /// Thời gian xử lý request.
    pub latency_ms: i32,
}

/// Câu truy vấn đọc lô dòng chưa ghi, khoá để nhiều bản sao không đụng nhau.
///
/// Mỗi cột được đặt tên cột thay vì để tên biểu thức, vì `sqlx` tra tên cột
/// theo tên cột thật của PostgreSQL chứ không theo tên biểu thức. Với
/// `COALESCE(actor_id::text, '')` thì tên cột là `coalesce`, nên phải đặt
/// `AS actor_id` để đọc được.
const CAU_DOC_LO: &str = r#"
    SELECT id,
           event_id,
           event_type,
           occurred_at,
           tree_id,
           actor_type,
           COALESCE(actor_id::text, '') AS actor_id,
           actor_email,
           COALESCE(actor_org_path::text, '') AS actor_org_path,
           action,
           resource_type,
           resource_id,
           http_method,
           http_path,
           http_status,
           ip_address,
           user_agent,
           device_id,
           COALESCE(before_state::text, '') AS before_json,
           COALESCE(after_state::text, '') AS after_json,
           changed_fields,
           risk_flag,
           latency_ms
    FROM outbox_audit_events
    WHERE published_at IS NULL
    ORDER BY id
    LIMIT $1
    FOR UPDATE SKIP LOCKED
"#;

/// Bộ đọc outbox kiểm toán.
///
/// Mỗi lô được xử lý trong một transaction riêng. Transaction giữ khoá dòng
/// (`FOR UPDATE SKIP LOCKED`) suốt thời gian ghi xuống ClickHouse, nên một bản
/// sao khác không thể ghi trùng dòng đang được xử lý.
pub struct BoDocOutbox {
    pool: PgPool,
    cfg: CauHinh,
}

impl BoDocOutbox {
    /// Tạo bộ đọc outbox từ pool PostgreSQL.
    pub fn moi(pool: PgPool, cfg: CauHinh) -> Self {
        Self { pool, cfg }
    }

    /// Pool PostgreSQL mà bộ này dùng.
    pub fn pool(&self) -> &PgPool {
        &self.pool
    }

    /// Cấu hình hiện tại.
    pub fn cau_hinh(&self) -> &CauHinh {
        &self.cfg
    }

    /// Chạy vòng lặp đọc outbox cho tới khi `ctx` bị hủy.
    ///
    /// Hàm này không bao giờ trả về lỗi do một lô hỏng: lỗi được ghi log và
    /// thử lại ở vòng sau, vì nhật ký là kho bất biến, bỏ qua một dòng còn tệ hơn
    /// là chậm một chút.
    pub async fn chay(&self, writer: &dyn BatchWriter) -> Result<(), crate::Error> {
        let mut tick = tokio::time::interval(self.cfg.chu_ky_quet);
        tick.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);

        loop {
            match self.xu_ly_mot_lot(writer).await {
                Ok(0) => {}
                Ok(so_dong) => {
                    tracing::info!(so_dong, "đã ghi lô nhật ký kiểm toán vào ClickHouse");
                }
                Err(err) => {
                    tracing::error!("ghi lô nhật ký kiểm toán lỗi: {err}");
                }
            }

            tick.tick().await;
        }
    }

    /// Đọc một lô dòng chưa ghi, ghi xuống ClickHouse rồi đánh dấu đã ghi.
    ///
    /// Trả về số dòng đã ghi thành công. Trả `Ok(0)` khi không còn dòng nào
    /// chờ.
    ///
    /// Hàm này là `pub` để kiểm thử tích hợp gọi trực tiếp một lô và kiểm chứng
    /// kết quả, thay vì phải chờ vòng lặp nền.
    pub async fn xu_ly_mot_lot(&self, writer: &dyn BatchWriter) -> Result<usize, crate::Error> {
        let mut tx = self.pool.begin().await?;

        let dong = doc_lo(&mut tx, self.cfg.kich_thuoc_lo).await?;
        if dong.is_empty() {
            // Không có gì để ghi. Rollback để nhả khoá và trả về.
            tx.rollback().await?;
            return Ok(0);
        }

        // Chuyển từng dòng outbox thành dòng bảng ClickHouse.
        let mut batch = Batch::with_capacity(dong.len());
        for hang in &dong {
            match hang.thanh_dong_audit_log() {
                Some(d) => {
                    batch.rows.push(d);
                }
                None => {
                    // Dòng không chuyển đổi được (ví dụ `actor_id` không phải
                    // UUID) thì không ghi, nhưng vẫn đánh dấu đã xử lý để không
                    // kẹt vòng lặp vô hạn. Sự kiện hỏng được ghi log để Admin
                    // tra cứu.
                    tracing::error!(
                        id = hang.id,
                        event_id = %hang.event_id,
                        "bỏ qua dòng outbox kiểm toán không chuyển đổi được"
                    );
                    batch.skipped += 1;
                }
            }
        }

        // Chỉ khi lô đã ghi thành công vào ClickHouse thì mới đánh dấu đã ghi.
        // Nếu không, transaction bị rollback và dòng sẽ được đọc lại ở vòng sau.
        if !batch.rows.is_empty() {
            writer.ghi(&batch.rows).await?;
        }

        let ids: Vec<i64> = dong.iter().map(|d| d.id).collect();
        danh_dau_da_ghi(&mut tx, &ids).await?;
        tx.commit().await?;

        Ok(batch.rows.len())
    }
}

/// Đọc lô dòng outbox chưa ghi, khoá tới hết transaction.
async fn doc_lo(
    tx: &mut sqlx::Transaction<'_, sqlx::Postgres>,
    gioi_han: usize,
) -> Result<Vec<DongOutbox>, crate::Error> {
    let hang = sqlx::query(CAU_DOC_LO)
        .bind(gioi_han as i64)
        .fetch_all(&mut **tx)
        .await?;

    let mut ket_qua = Vec::with_capacity(hang.len());
    for r in hang {
        // `try_get` trả lỗi nếu kiểu cột không khớp, nên lỗi lệch kiểu được
        // phát hiện ngay thay vì làm hỏng dữ liệu.
        let dong = DongOutbox {
            id: r.try_get("id")?,
            event_id: r.try_get("event_id")?,
            event_type: r.try_get("event_type")?,
            occurred_at: r.try_get("occurred_at")?,
            tree_id: r.try_get("tree_id")?,
            actor_type: r.try_get("actor_type")?,
            actor_id: r.try_get("actor_id")?,
            actor_email: r.try_get("actor_email")?,
            actor_org_path: r.try_get("actor_org_path")?,
            action: r.try_get("action")?,
            resource_type: r.try_get("resource_type")?,
            resource_id: r.try_get("resource_id")?,
            http_method: r.try_get("http_method")?,
            http_path: r.try_get("http_path")?,
            http_status: r.try_get("http_status")?,
            ip_address: r.try_get("ip_address")?,
            user_agent: r.try_get("user_agent")?,
            device_id: r.try_get("device_id")?,
            before_json: r.try_get("before_json")?,
            after_json: r.try_get("after_json")?,
            changed_fields: r.try_get("changed_fields")?,
            risk_flag: r.try_get("risk_flag")?,
            latency_ms: r.try_get("latency_ms")?,
        };
        ket_qua.push(dong);
    }
    Ok(ket_qua)
}

/// Đánh dấu các dòng outbox đã được ghi vào ClickHouse.
async fn danh_dau_da_ghi(
    tx: &mut sqlx::Transaction<'_, sqlx::Postgres>,
    ids: &[i64],
) -> Result<(), crate::Error> {
    if ids.is_empty() {
        return Ok(());
    }
    sqlx::query(
        "UPDATE outbox_audit_events
         SET published_at = NOW(), attempts = attempts + 1, last_error = ''
         WHERE id = ANY($1)",
    )
    .bind(ids)
    .execute(&mut **tx)
    .await?;
    Ok(())
}

/// Chuẩn hoá chuỗi JSON để so sánh và lưu trữ ổn định.
///
/// PostgreSQL ép kiểu `jsonb::text` ra chuỗi có khoảng trắng sau dấu hai chấm,
/// ví dụ `{"a": 1}`. Mà Go ghi ra `{"a":1}`. Cùng một dữ liệu nhưng hai cách
/// biểu diễn khác nhau sẽ làm So sánh Trước/Sau (Visual JSON Diff) hiển thị
/// sai. Vì vậy chuỗi được giải mã rồi mã hóa lại, cho ra một dạng duy nhất.
fn chuan_hoa_json(text: &str) -> String {
    let trimmed = text.trim();
    if trimmed.is_empty() {
        return String::new();
    }
    match serde_json::from_str::<serde_json::Value>(trimmed) {
        Ok(value) => value.to_string(),
        // Trạng thái không phải JSON hợp lệ thì giữ nguyên, không làm mất dữ
        // liệu. Lô ghi vẫn thành công vì cột ClickHouse có kiểu `String`.
        Err(_) => trimmed.to_owned(),
    }
}

impl DongOutbox {
    /// Chuyển dòng outbox thành dòng của bảng ClickHouse.
    ///
    /// Trả `None` khi dòng không đủ thông tin để ghi, ví dụ `actor_id` không phải
    /// UUID. Dòng đó bị bỏ qua thay vì làm hỏng cả lô.
    pub fn thanh_dong_audit_log(&self) -> Option<DongAuditLog> {
        let actor_id = if self.actor_id.trim().is_empty() {
            // Người thực hiện rỗng nghĩa là hệ thống tự hành động. Cột
            // `actor_id` của ClickHouse có kiểu `UUID` nên không thể để rỗng.
            uuid::Uuid::parse_str(crate::batch::UUID_HE_THONG).ok()?
        } else {
            uuid::Uuid::parse_str(self.actor_id.trim()).ok()?
        };
        Some(DongAuditLog {
            occurred_at: self.occurred_at,
            event_id: self.event_id,
            event_type: self.event_type.clone(),
            tree_id: self.tree_id,
            actor_type: self.actor_type.clone(),
            actor_id,
            actor_email: self.actor_email.clone(),
            actor_org_path: self.actor_org_path.clone(),
            action: self.action.clone(),
            resource_type: self.resource_type.clone(),
            resource_id: self.resource_id.clone(),
            http_method: self.http_method.clone(),
            http_path: self.http_path.clone(),
            // `http_status` là UInt16 nên giá trị âm phải bị chặn lại.
            http_status: u16::try_from(self.http_status).unwrap_or(u16::MAX),
            ip_address: self.ip_address.clone(),
            user_agent: self.user_agent.clone(),
            device_id: self.device_id.clone(),
            before_json: chuan_hoa_json(&self.before_json),
            after_json: chuan_hoa_json(&self.after_json),
            changed_fields: self.changed_fields.clone(),
            risk_flag: u8::try_from(self.risk_flag).unwrap_or(0),
            // `latency_ms` là UInt32 nên giá trị âm phải bị chặn lại.
            latency_ms: u32::try_from(self.latency_ms).unwrap_or(0),
        })
    }
}

/// Tạo pool PostgreSQL cho bộ đọc outbox.
///
/// Hàm này dùng chung cho binary lệnh và kiểm thử tích hợp.
pub async fn ket_noi_pool(url: &str) -> Result<PgPool, crate::Error> {
    Ok(PgPoolOptions::new().max_connections(4).connect(url).await?)
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;

    fn dong_mau() -> DongOutbox {
        DongOutbox {
            id: 7,
            event_id: uuid::Uuid::parse_str("0192f0c1-1111-7222-8333-444455556666")
                .expect("UUID hợp lệ"),
            event_type: "crm.leads.status_changed".to_owned(),
            occurred_at: DateTime::from_timestamp(1_763_904_000, 0).expect("mốc thời gian hợp lệ"),
            tree_id: 42,
            actor_type: "BUSINESS_USER".to_owned(),
            actor_id: "11111111-1111-4111-8111-111111111111".to_owned(),
            actor_email: "sale@example.vn".to_owned(),
            actor_org_path: "t1.d2.b3.p4.g5".to_owned(),
            action: "DOI_TRANG_THAI".to_owned(),
            resource_type: "LEAD".to_owned(),
            resource_id: "33333333-3333-4333-8333-333333333333".to_owned(),
            http_method: String::new(),
            http_path: String::new(),
            http_status: 0,
            ip_address: String::new(),
            user_agent: String::new(),
            device_id: String::new(),
            before_json: r#"{"status":"MOI_TIEP_NHAN"}"#.to_owned(),
            after_json: r#"{"status":"DANG_LIEN_HE"}"#.to_owned(),
            changed_fields: vec!["status".to_owned()],
            risk_flag: 0,
            latency_ms: 0,
        }
    }

    #[test]
    fn chuyen_doi_dong_outbox_thanh_dong_clickhouse() {
        let dong = dong_mau().thanh_dong_audit_log().expect("chuyển đổi được");
        assert_eq!(dong.tree_id, 42);
        assert_eq!(dong.actor_email, "sale@example.vn");
        assert_eq!(dong.before_json, r#"{"status":"MOI_TIEP_NHAN"}"#);
        assert_eq!(dong.after_json, r#"{"status":"DANG_LIEN_HE"}"#);
        assert_eq!(dong.changed_fields, vec!["status".to_owned()]);
        assert_eq!(dong.http_status, 0);
    }

    #[test]
    fn actor_rong_dung_uuid_he_thong() {
        let mut hang = dong_mau();
        hang.actor_id = String::new();
        hang.actor_type = "SYSTEM".to_owned();
        let dong = hang.thanh_dong_audit_log().expect("chuyển đổi được");
        assert_eq!(dong.actor_id.to_string(), crate::batch::UUID_HE_THONG);
    }

    #[test]
    fn actor_khong_phai_uuid_bi_bo_qua() {
        let mut hang = dong_mau();
        hang.actor_id = "khong-phai-uuid".to_owned();
        assert!(hang.thanh_dong_audit_log().is_none());
    }

    #[test]
    fn gia_tri_am_bi_chuyen_thanh_gia_tri_an_toan() {
        let mut hang = dong_mau();
        hang.http_status = -1;
        hang.latency_ms = -5;
        hang.risk_flag = -1;
        let dong = hang.thanh_dong_audit_log().expect("chuyển đổi được");
        assert_eq!(dong.http_status, u16::MAX);
        assert_eq!(dong.latency_ms, 0);
        assert_eq!(dong.risk_flag, 0);
    }

    #[test]
    fn cau_hinh_mac_dinh_co_kich_thuoc_lo_hop_le() {
        let cfg = CauHinh::default();
        assert!(cfg.kich_thuoc_lo > 0);
        assert!(cfg.chu_ky_quet > Duration::ZERO);
    }

    #[test]
    fn json_due_chuan_hoa_ve_mot_dang_duy_nhat() {
        // PostgreSQL ép `jsonb::text` ra có khoảng trắng, Go ghi ra không có.
        // Cả hai phải quy về cùng một dạng.
        assert_eq!(
            chuan_hoa_json(r#"{"status_code":"MOI_TIEP_NHAN"}"#),
            r#"{"status_code":"MOI_TIEP_NHAN"}"#
        );
        assert_eq!(
            chuan_hoa_json(r#"{"status_code": "MOI_TIEP_NHAN"}"#),
            r#"{"status_code":"MOI_TIEP_NHAN"}"#
        );
    }

    #[test]
    fn json_rong_giu_nguyen_chuoi_rong() {
        assert_eq!(chuan_hoa_json(""), "");
        assert_eq!(chuan_hoa_json("   "), "");
    }

    #[test]
    fn json_khong_hop_le_giu_nguyen_de_khong_mat_du_lieu() {
        assert_eq!(chuan_hoa_json("khong phai json"), "khong phai json");
    }

    #[test]
    fn trang_thai_duoc_chuan_hoa_khi_chuyen_doi_dong() {
        let mut hang = dong_mau();
        hang.before_json = r#"{"status": "MOI_TIEP_NHAN"}"#.to_owned();
        let dong = hang.thanh_dong_audit_log().expect("chuyển đổi được");
        assert_eq!(dong.before_json, r#"{"status":"MOI_TIEP_NHAN"}"#);
    }
}
