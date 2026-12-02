//! Worker SLA: quét hàng đợi trễ, kiểm tra `status_version` và chạy hành động.
//!
//! Vòng lặp theo `docs/06` phân hệ 6:
//! 1. Mỗi nhịp (mặc định 100 ms) lấy hẹn giờ đến hạn bằng `ZPOPMIN`.
//! 2. Đọc lead trong DB và đối chiếu `status_version` với phiên bản lúc hẹn giờ.
//! 3. Nếu phiên bản khác thì bỏ qua: trạng thái đã đổi, không bắn nhầm.
//! 4. Nếu khớp thì chạy hành động của luật và ghi nhật ký `sla_trigger_log`.
//!
//! Ràng buộc UNIQUE `(rule_id, lead_id, status_version)` trên `sla_trigger_log` là
//! lớp bảo vệ cuối cùng chống chạy trùng, bổ sung cho việc kiểm tra
//! `status_version` ở tầng ứng dụng.

use chrono::{DateTime, Utc};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

use crate::Error;
use crate::action::{self, LeadSla};
use crate::queue::{self, HenGio};
use crate::rule::{self, LuatSla};

/// Kết quả của một lần quét hàng đợi.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub struct TomTatQuet {
    /// Số hẹn giờ đã lấy ra khỏi hàng đợi.
    pub da_lay: usize,
    /// Số hẹn giờ bị bỏ qua vì trạng thái đã đổi.
    ///
    /// Đây là nhóm bỏ qua **bình thường**: lead đã sang trạng thái khác nên hẹn giờ
    /// cũ không còn đúng. Không phải lỗi của hệ thống.
    pub bo_qua_doi_trang_thai: usize,
    /// Số hẹn giờ bị bỏ qua vì luật không còn khớp: luật bị vô hiệu hoá, bậc đếm
    /// không khớp, hoặc lead đã thành khách hàng giao dịch.
    pub bo_qua_luat: usize,
    /// Số hẹn giờ bị bỏ qua vì luật này đã chạy với phiên bản trạng thái này rồi.
    pub bo_qua_trung: usize,
    /// Số hành động đã chạy thành công.
    pub da_chay: usize,
}

/// Worker SLA.
pub struct Worker {
    /// DB chứa lead, luật SLA và nhật ký kích hoạt.
    pub leads: PgPool,
    /// Chu kỳ quét hàng đợi.
    pub chu_ky: std::time::Duration,
    /// Số hẹn giờ tối đa lấy trong một lượt quét.
    pub toi_da_mot_luot: usize,
    /// Khóa SortedSet chứa hàng đợi hẹn giờ.
    ///
    /// Xem [`queue::khoa_hang_doi`] để biết vì sao khóa này phải cấu hình được.
    pub khoa_hang_doi: String,
}

impl Worker {
    /// Tạo worker với chu kỳ quét mặc định 100 ms, đúng như `docs/06` phân hệ 6.
    pub fn new(leads: PgPool) -> Self {
        Self {
            leads,
            chu_ky: std::time::Duration::from_millis(100),
            toi_da_mot_luot: 100,
            khoa_hang_doi: queue::khoa_hang_doi(),
        }
    }

    /// Quét một lượt hàng đợi và xử lý các hẹn giờ đến hạn.
    pub async fn quet_mot_luot(
        &self,
        valkey: &mut MultiplexedConnection,
        bay: DateTime<Utc>,
    ) -> Result<TomTatQuet, Error> {
        let hen_gios =
            queue::lay_hen_gio_den_han(valkey, &self.khoa_hang_doi, bay, self.toi_da_mot_luot)
                .await?;
        let mut tom_tat = TomTatQuet {
            da_lay: hen_gios.len(),
            ..Default::default()
        };

        for hen in hen_gios {
            match self.xu_ly_hen_gio(&hen, bay).await {
                Ok(KeTheHienThi::DaChay) => tom_tat.da_chay += 1,
                Ok(KeTheHienThi::BoQuaDoiTrangThai) => tom_tat.bo_qua_doi_trang_thai += 1,
                Ok(KeTheHienThi::BoQuaLuat) => tom_tat.bo_qua_luat += 1,
                Ok(KeTheHienThi::BoQuaTrung) => tom_tat.bo_qua_trung += 1,
                Err(err) => {
                    tracing::error!(
                        lead_id = %hen.lead_id,
                        rule_id = hen.rule_id,
                        "xử lý hẹn giờ SLA lỗi: {err}"
                    );
                }
            }
        }
        Ok(tom_tat)
    }

    /// Xử lý một hẹn giờ: đọc lead, đối chiếu phiên bản trạng thái rồi chạy hành động.
    async fn xu_ly_hen_gio(&self, hen: &HenGio, bay: DateTime<Utc>) -> Result<KeTheHienThi, Error> {
        let Some(luat) = doc_luat(&self.leads, hen.rule_id).await? else {
            ghi_nhat_ky_bi_bo_qua(&self.leads, hen, None, "LUAT_KHONG_TON_TAI").await?;
            return Ok(KeTheHienThi::BoQuaLuat);
        };
        if !luat.is_active {
            ghi_nhat_ky_bi_bo_qua(&self.leads, hen, Some(luat.id), "LUAT_KHONG_CON_HIEU_LUC")
                .await?;
            return Ok(KeTheHienThi::BoQuaLuat);
        }

        let Some(lead) = doc_lead(&self.leads, &hen.lead_id).await? else {
            ghi_nhat_ky_bi_bo_qua(&self.leads, hen, Some(luat.id), "LEAD_KHONG_TON_TAI").await?;
            return Ok(KeTheHienThi::BoQuaLuat);
        };

        // Chống bắn nhầm: trạng thái đã đổi thì hẹn giờ cũ không còn đúng.
        if lead.status_version != hen.status_version {
            ghi_nhat_ky_bi_bo_qua(&self.leads, hen, Some(luat.id), "DOI_TRANG_THAI").await?;
            return Ok(KeTheHienThi::BoQuaDoiTrangThai);
        }

        // Trạng thái cũng phải khớp, phòng trường hợp `status_version` bị sửa tay.
        if lead.status != hen.status_code {
            ghi_nhat_ky_bi_bo_qua(&self.leads, hen, Some(luat.id), "MA_TRANG_THAI_KHONG_KHOP")
                .await?;
            return Ok(KeTheHienThi::BoQuaDoiTrangThai);
        }

        // Luật phải còn khớp bậc đếm hiện tại của lead.
        let counter_step = counter_step_hien_tai(&self.leads, &lead).await?;
        if !rule::luat_khop_bac(&luat, counter_step) {
            ghi_nhat_ky_bi_bo_qua(&self.leads, hen, Some(luat.id), "BAC_DEM_KHONG_KHOP").await?;
            return Ok(KeTheHienThi::BoQuaLuat);
        }

        // Lead đã thành khách hàng giao dịch thì không thu hồi về kho nữa.
        if lead.is_converted_customer && luat.action_type == rule::HANH_DONG_TRA_VE_KHO {
            ghi_nhat_ky_bi_bo_qua(&self.leads, hen, Some(luat.id), "DA_CHUYEN_DOI_KHACH_HANG")
                .await?;
            return Ok(KeTheHienThi::BoQuaLuat);
        }

        let muc_kho = muc_kho_bien_dich(luat.duration_minutes);

        // Ghi nhật ký "đã kích hoạt" trước khi chạy hành động. Ràng buộc UNIQUE
        // `(rule_id, lead_id, status_version)` chặn chạy trùng nếu hai worker cùng
        // tới một hẹn giờ.
        if !ghi_nhat_ky_kich_hoat(&self.leads, hen, &luat).await? {
            return Ok(KeTheHienThi::BoQuaTrung);
        }

        match action::chay_hanh_dong(&self.leads, &luat, &lead, muc_kho.as_deref(), bay).await {
            Ok(ket_qua) => {
                ghi_nhat_ky_da_chay(&self.leads, hen, &luat, &ket_qua).await?;
                tracing::info!(
                    lead_id = %hen.lead_id,
                    rule_id = hen.rule_id,
                    action = %ket_qua.action_type,
                    "đã chạy hành động SLA"
                );
                Ok(KeTheHienThi::DaChay)
            }
            Err(err) => {
                ghi_nhat_ky_that_bai(&self.leads, hen, &luat, &err).await?;
                Err(err)
            }
        }
    }
}

/// Kết quả xử lý một hẹn giờ.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum KeTheHienThi {
    /// Hành động đã chạy.
    DaChay,
    /// Hẹn giờ bị bỏ qua vì trạng thái của lead đã đổi.
    BoQuaDoiTrangThai,
    /// Hẹn giờ bị bỏ qua vì luật không còn khớp.
    BoQuaLuat,
    /// Hẹn giờ bị bỏ qua vì luật này đã chạy với phiên bản trạng thái này rồi.
    BoQuaTrung,
}

/// Đọc một luật SLA theo mã.
pub async fn doc_luat(leads: &PgPool, rule_id: i64) -> Result<Option<LuatSla>, Error> {
    let hang: Option<LuatSlaRow> = sqlx::query_as(
        r#"
        SELECT id, status_code, counter_step, duration_minutes, business_hours_only,
               timezone, action_type, return_pool_scope, hidden_score_delta, priority,
               is_active
        FROM status_sla_rules
        WHERE id = $1
        "#,
    )
    .bind(rule_id)
    .fetch_optional(leads)
    .await?;

    Ok(hang.map(thanh_luat))
}

/// Kiểu dòng thô của bảng `status_sla_rules`.
type LuatSlaRow = (
    i64,            // id
    String,         // status_code
    Option<i32>,    // counter_step
    i32,            // duration_minutes
    bool,           // business_hours_only
    String,         // timezone
    String,         // action_type
    Option<String>, // return_pool_scope
    Option<i16>,    // hidden_score_delta
    i32,            // priority
    bool,           // is_active
);

/// Đổi dòng thô của `status_sla_rules` thành luật SLA dùng được.
fn thanh_luat(hang: LuatSlaRow) -> LuatSla {
    LuatSla {
        id: hang.0,
        status_code: hang.1,
        counter_step: hang.2,
        duration_minutes: hang.3,
        business_hours_only: hang.4,
        timezone: hang.5,
        action_type: hang.6,
        return_pool_scope: hang.7,
        hidden_score_delta: hang.8,
        priority: hang.9,
        is_active: hang.10,
    }
}

/// Đọc trạng thái SLA cần thiết của một lead.
pub async fn doc_lead(leads: &PgPool, lead_id: &str) -> Result<Option<LeadSla>, Error> {
    let hang: Option<LeadSlaRow> = sqlx::query_as(
        r#"
        SELECT id::text, tree_id, status, status_version,
               owner_user_id::text, owner_org_node_id, owner_org_path::text,
               hidden_score, is_converted_customer
        FROM leads
        WHERE id = $1::uuid
        "#,
    )
    .bind(lead_id)
    .fetch_optional(leads)
    .await?;

    Ok(hang.map(thanh_lead))
}

/// Kiểu dòng thô của bảng `leads` cho mục đích SLA.
type LeadSlaRow = (
    String,         // id
    i64,            // tree_id
    String,         // status
    i32,            // status_version
    Option<String>, // owner_user_id
    Option<i64>,    // owner_org_node_id
    Option<String>, // owner_org_path
    Option<i16>,    // hidden_score
    bool,           // is_converted_customer
);

/// Đổi dòng thô của `leads` thành trạng thái lead dùng được cho SLA.
fn thanh_lead(hang: LeadSlaRow) -> LeadSla {
    LeadSla {
        id: hang.0,
        tree_id: hang.1,
        status: hang.2,
        status_version: hang.3,
        owner_user_id: hang.4,
        owner_org_node_id: hang.5,
        owner_org_path: hang.6,
        hidden_score: hang.7,
        is_converted_customer: hang.8,
    }
}

/// Bậc đếm hiện tại của lead, đọc từ cột `no_answer_count`.
///
/// Lead đang ở trạng thái đếm thì `no_answer_count` là bậc hiện tại. Lead đã rời
/// trạng thái đếm thì bộ đếm được đặt lại về 0, nên bậc là `None`.
async fn counter_step_hien_tai(leads: &PgPool, lead: &LeadSla) -> Result<Option<i32>, Error> {
    let hang: Option<(Option<i32>,)> = sqlx::query_as(
        r#"
        SELECT CASE WHEN s.is_counter_status THEN l.no_answer_count ELSE NULL END
        FROM leads l
        JOIN statuses s ON s.tree_id = l.tree_id AND s.status_code = l.status
        WHERE l.id = $1::uuid
        "#,
    )
    .bind(&lead.id)
    .fetch_optional(leads)
    .await?;
    Ok(hang.and_then(|(buoc,)| buoc))
}

/// Mô tả lý do kích hoạt, đưa vào sự kiện để người dùng hiểu vì sao bị cảnh báo.
fn muc_kho_bien_dich(duration_minutes: i32) -> Option<String> {
    if duration_minutes >= 1440 {
        Some(format!("không cập nhật {} ngày", duration_minutes / 1440))
    } else if duration_minutes >= 60 {
        Some(format!("không cập nhật {} giờ", duration_minutes / 60))
    } else {
        Some(format!("không cập nhật {duration_minutes} phút"))
    }
}

/// Ghi nhật ký kích hoạt. Trả `false` nếu luật này đã chạy với phiên bản trạng thái
/// này rồi, tức là bỏ qua để không chạy trùng.
///
/// Câu lệnh dùng `ON CONFLICT (rule_id, lead_id, status_version)` thay vì
/// `ON CONFLICT ON CONSTRAINT`. Lý do: ràng buộc UNIQUE có thể là **chỉ mục** hoặc
/// **ràng buộc**, còn `ON CONFLICT ON CONSTRAINT` chỉ chấp nhận tên ràng buộc.
/// Migration `0008` đã đổi chỉ mục thành ràng buộc, nhưng cách viết theo cột thì
/// đúng trong cả hai trường hợp và không phụ thuộc tên đối tượng trong DB.
async fn ghi_nhat_ky_kich_hoat(
    leads: &PgPool,
    hen: &HenGio,
    luat: &LuatSla,
) -> Result<bool, Error> {
    let ke: Option<(i64,)> = sqlx::query_as(
        r#"
        INSERT INTO sla_trigger_log (rule_id, lead_id, status_version, action_type, outcome, detail)
        VALUES ($1, $2::uuid, $3, $4, 'FIRED', $5::jsonb)
        ON CONFLICT (rule_id, lead_id, status_version) DO NOTHING
        RETURNING id
        "#,
    )
    .bind(luat.id)
    .bind(&hen.lead_id)
    .bind(hen.status_version)
    .bind(&luat.action_type)
    .bind(
        serde_json::json!({
            "status_code": hen.status_code,
            "counter_step": hen.counter_step,
            "trigger_at": hen.trigger_at,
        })
        .to_string(),
    )
    .fetch_optional(leads)
    .await?;

    Ok(ke.is_some())
}

/// Ghi nhật ký cho hẹn giờ bị bỏ qua.
async fn ghi_nhat_ky_bi_bo_qua(
    leads: &PgPool,
    hen: &HenGio,
    rule_id: Option<i64>,
    ly_do: &str,
) -> Result<(), Error> {
    let Some(rule_id) = rule_id else {
        // Không có luật thì không ghi được vào `sla_trigger_log` vì cột `rule_id`
        // bắt buộc tham chiếu `status_sla_rules`. Chỉ ghi log cảnh báo.
        tracing::warn!(
            lead_id = %hen.lead_id,
            rule_id = hen.rule_id,
            "bỏ qua hẹn giờ SLA: {ly_do}"
        );
        return Ok(());
    };
    sqlx::query(
        r#"
        INSERT INTO sla_trigger_log (rule_id, lead_id, status_version, action_type, outcome, detail)
        VALUES ($1, $2::uuid, $3, 'SKIPPED', 'SKIPPED_VERSION', $4::jsonb)
        ON CONFLICT (rule_id, lead_id, status_version) DO NOTHING
        "#,
    )
    .bind(rule_id)
    .bind(&hen.lead_id)
    .bind(hen.status_version)
    .bind(
        serde_json::json!({
            "reason": ly_do,
            "status_code": hen.status_code,
        })
        .to_string(),
    )
    .execute(leads)
    .await?;
    Ok(())
}

/// Cập nhật nhật ký sau khi hành động chạy xong.
async fn ghi_nhat_ky_da_chay(
    leads: &PgPool,
    hen: &HenGio,
    luat: &LuatSla,
    ket_qua: &action::KetQuaHanhDong,
) -> Result<(), Error> {
    sqlx::query(
        r#"
        UPDATE sla_trigger_log
        SET detail = detail || $4::jsonb
        WHERE rule_id = $1 AND lead_id = $2::uuid AND status_version = $3
        "#,
    )
    .bind(luat.id)
    .bind(&hen.lead_id)
    .bind(hen.status_version)
    .bind(
        serde_json::json!({
            "recipient_user_id": ket_qua.nguoi_nhan,
            "pool_org_path": ket_qua.pool_org_path,
            "hidden_score": ket_qua.hidden_score,
        })
        .to_string(),
    )
    .execute(leads)
    .await?;
    Ok(())
}

/// Ghi nhật ký khi hành động thất bại.
async fn ghi_nhat_ky_that_bai(
    leads: &PgPool,
    hen: &HenGio,
    luat: &LuatSla,
    err: &Error,
) -> Result<(), Error> {
    sqlx::query(
        r#"
        UPDATE sla_trigger_log
        SET outcome = 'FAILED', detail = detail || $4::jsonb
        WHERE rule_id = $1 AND lead_id = $2::uuid AND status_version = $3
        "#,
    )
    .bind(luat.id)
    .bind(&hen.lead_id)
    .bind(hen.status_version)
    .bind(serde_json::json!({ "error": err.to_string() }).to_string())
    .execute(leads)
    .await?;
    Ok(())
}

/// Ngữ cảnh của một lead tại thời điểm hẹn giờ SLA.
///
/// Gom các tham số vào một struct để hàm không vượt quá số tham số mà clippy cho
/// phép, và để ý nghĩa của từng tham số rõ ràng hơn.
#[derive(Debug, Clone)]
pub struct NguonHen {
    /// Lead được hẹn giờ.
    pub lead_id: String,
    /// Mã trạng thái hiện tại của lead.
    pub status_code: String,
    /// Phiên bản trạng thái hiện tại.
    pub status_version: i32,
    /// Thời điểm chuyển sang trạng thái hiện tại, tức lúc bắt đầu đo thời gian chờ.
    pub status_changed_at: DateTime<Utc>,
    /// Cây tổ chức của lead, dùng để tìm kho đích khi thu hồi.
    pub tree_id: i64,
    /// Bậc đếm hiện tại. `None` nghĩa là trạng thái không đếm.
    pub counter_step: Option<i32>,
}

/// Hẹn giờ cho các luật SLA đang có hiệu lực mà lead hiện tại khớp.
///
/// Hàm này được gọi khi lead vừa đổi trạng thái, để hẹn giờ mới được đưa vào
/// hàng đợi.
///
/// `khoa` là khóa SortedSet đích, xem [`queue::khoa_hang_doi`].
pub async fn hen_cho_lead(
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
    khoa: &str,
    nguon: &NguonHen,
) -> Result<usize, Error> {
    let luat_list = doc_luat_theo_trang_thai(
        leads,
        nguon.tree_id,
        &nguon.status_code,
        nguon.counter_step,
    )
    .await?;

    let mut so_hen = 0_usize;
    for luat in luat_list {
        let trigger_at = rule::tinh_thoi_diem_kich_hoat(&luat, nguon.status_changed_at)?;
        let hen = HenGio {
            id: format!("{}:{}:{}", nguon.lead_id, luat.id, nguon.status_version),
            lead_id: nguon.lead_id.clone(),
            rule_id: luat.id,
            status_version: nguon.status_version,
            trigger_at,
            counter_step: nguon.counter_step,
            status_code: nguon.status_code.clone(),
            tree_id: nguon.tree_id,
            status_changed_at: nguon.status_changed_at,
            timezone: luat.timezone.clone(),
        };
        queue::them_hen_gio(valkey, khoa, &hen).await?;
        so_hen += 1;
    }
    Ok(so_hen)
}

/// Đọc các luật SLA đang có hiệu lực cho một mã trạng thái và bậc đếm.
///
/// `tree_id` khoá theo cây tổ chức: mỗi cây có bộ luật SLA riêng (migration
/// 0015 của service Lead), nên cùng một mã trạng thái ở hai cây khác nhau có thể
/// dẫn tới hành động khác nhau.
pub async fn doc_luat_theo_trang_thai(
    leads: &PgPool,
    tree_id: i64,
    status_code: &str,
    counter_step: Option<i32>,
) -> Result<Vec<LuatSla>, Error> {
    let hang: Vec<LuatSlaRow> = sqlx::query_as(
        r#"
        SELECT id, status_code, counter_step, duration_minutes, business_hours_only,
               timezone, action_type, return_pool_scope, hidden_score_delta, priority,
               is_active
        FROM status_sla_rules
        WHERE tree_id = $1 AND status_code = $2 AND is_active = TRUE
              AND (counter_step IS NULL OR counter_step = $3)
        ORDER BY priority, id
        "#,
    )
    .bind(tree_id)
    .bind(status_code)
    .bind(counter_step)
    .fetch_all(leads)
    .await?;

    Ok(hang
        .into_iter()
        .map(thanh_luat)
        .filter(|luat| rule::luat_khop_bac(luat, counter_step))
        .collect())
}
