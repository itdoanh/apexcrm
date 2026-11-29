//! Phân bổ một lead đã tạo tới nút đích, rồi giao cho quản lý trực tiếp của nút đó.
//!
//! Quy tắc: khi lead được chọn tới một nút tổ chức (ví dụ nhóm L5), người phụ trách là
//! `org_nodes.manager_user_id` của nút đích, và người đó phải đang hoạt động.
//! Nếu nút chưa có quản lý hợp lệ, lead giữ nguyên chủ sở hữu và ghi nhật ký `THIEU_QUAN_LY`.
//!
//! Dữ liệu tổ chức đọc từ DB IAM (`iam`), còn `leads`, `lead_activities`, `outbox_events` ghi vào DB Lead (`leads`).
//! Hai pool là hai cơ sở dữ liệu khác nhau, nên không có giao dịch xuyên DB. Việc ghi lead dùng khóa lạc quan
//! `version`, và sự kiện outbox được ghi trong cùng transaction với cập nhật lead.

use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

use crate::{Actor, Decision, Error, route, store};

/// Topic vòng đời của lead, khớp với `TopicLifecycle` của service Lead.
pub const TOPIC_VONG_DOI: &str = "crm.leads.lifecycle";
/// Loại sự kiện phát ra khi lead được giao cho người phụ trách mới.
pub const SU_KIEN_DA_PHAN_BO: &str = "crm.leads.distributed";
/// Hành động nhật ký khi lead được giao tự động.
pub const HANH_DONG_PHAN_BO: &str = "PHAN_BO_TU_DONG";
/// Hành động nhật ký khi nút đích không có quản lý hợp lệ.
pub const HANH_DONG_THIEU_QUAN_LY: &str = "THIEU_QUAN_LY";
/// Hành động nhật ký khi chính sách giữ lead ở hộp chờ thủ công.
pub const HANH_DONG_CHO_THU_CONG: &str = "CHO_PHAN_BO_THU_CONG";

/// Hàng loạt dữ liệu từ lead_activities.
#[allow(clippy::type_complexity)]
type DuLieuHoatDong = (
    String,
    i64,
    String,
    i64,
    String,
    i32,
    String,
    String,
    String,
    Option<i64>,
    bool,
);

/// Kết quả xử lý một lead.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum KetQuaPhanBo {
    /// Lead đã giao cho quản lý trực tiếp của nút đích.
    DaGiao {
        node_id: i64,
        quan_ly_user_id: String,
        phien_ban_moi: i32,
    },
    /// Nút đích chưa có quản lý đang hoạt động. Lead giữ nguyên chủ sở hữu.
    ThieuQuanLy { node_id: i64 },
    /// Chính sách giữ lead ở hộp chờ của cấp đang xử lý.
    ChoThuCong { holder_node_id: i64 },
    /// Lead đã được phân bổ tự động trước đó. Không phân bổ lại.
    DaPhanBo { quan_ly_user_id: String },
}

/// Số lần đọc lại lead khi ghi gặp xung đột phiên bản.
///
/// Xung đột phiên bản là do tiến trình khác sửa lead giữa lúc đọc và lúc ghi.
/// Mỗi lần thử lại đọc trạng thái mới nhất, nên số lần thử lại là số lần
/// tranh chấp tối đa mà một lần phân bổ chịu được trước khi bỏ qua.
const SO_LAN_THU_LAI: usize = 3;

/// Dữ liệu lead đọc từ bảng `leads` để phân bổ.
#[derive(Debug, Clone)]
struct LeadHienTai {
    lead_id: String,
    tree_id: i64,
    owner_user_id: String,
    owner_org_node_id: i64,
    owner_org_path: String,
    version: i32,
    source_code: String,
    status: String,
    phone_masked: String,
    /// Nguồn của lead trong DB Lead. Có thể trống khi lead không thuộc nguồn cụ thể.
    source_id: Option<i64>,
    /// Lead đã được phân bổ tự động trước đó, thể hiện qua nhật ký `PHAN_BO_TU_DONG`.
    da_phan_bo: bool,
}

impl LeadHienTai {
    /// Nguồn dùng để chọn chính sách phân bổ.
    ///
    /// Nguồn của sự kiện là nguồn chính xác nhất. Nếu sự kiện không mang trường này
    /// (sự kiện cũ, hoặc lead tạo tay), dùng nguồn lưu trong DB Lead.
    /// Nguồn không xác định dùng mã 0: chính sách chung có `source_id IS NULL` nên vẫn khớp,
    /// còn chính sách theo nguồn cụ thể không khớp mã 0 nên bị loại đúng như mong muốn.
    fn source_id_effective(&self, source_id_su_kien: Option<i64>) -> i64 {
        source_id_su_kien.or(self.source_id).unwrap_or(0)
    }
}

/// Phân bổ một lead đã có trong DB Lead.
///
/// `source_id` là nguồn của chính sách phân bổ (`lead_sources.id` ở DB Lead).
/// `None` nghĩa là không xác định được nguồn, nên hàm đọc `leads.source_id` làm dự phòng.
/// Hàm này không tự suy ra nguồn từ `source_code`, vì hai mã đó không cùng một danh mục.
///
/// Hàm là đồng nhất: gọi lại trên cùng một lead đã được phân bổ sẽ trả `DaPhanBo`
/// chứ không ghi đè chủ sở hữu mới. Vì vậy sự kiện Kafka được gửi lặp không gây hại.
///
/// Việc chọn đích chỉ chạy đúng một lần cho mỗi lần gọi. Khi ghi gặp xung đột
/// phiên bản, hàm đọc lại lead và thử ghi lại với phiên bản mới, không chạy lại
/// bước chọn đích, để không làm lệch con trỏ SWRR giữa các lead.
pub async fn phan_bo_lead(
    iam: &PgPool,
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
    lead_id: &str,
    source_id: Option<i64>,
) -> Result<KetQuaPhanBo, Error> {
    let lead = doc_lead(leads, lead_id).await?;

    // Lead đã được phân bổ tự động trước đó. Không phân bổ lại, không ghi đè.
    if lead.da_phan_bo {
        return Ok(KetQuaPhanBo::DaPhanBo {
            quan_ly_user_id: lead.owner_user_id,
        });
    }

    let quyet = route(
        iam,
        valkey,
        Actor {
            tree_id: lead.tree_id,
            node_id: lead.owner_org_node_id,
            path: &lead.owner_org_path,
            level: store::level_from_path(&lead.owner_org_path)?,
        },
        lead.source_id_effective(source_id),
    )
    .await?;

    match quyet {
        Decision::HoldForManual { holder_node_id } => {
            ghi_nhat_ky(leads, &lead, HANH_DONG_CHO_THU_CONG, holder_node_id).await?;
            Ok(KetQuaPhanBo::ChoThuCong { holder_node_id })
        }
        Decision::Assign { node_id } => {
            let path = store::node_path(iam, node_id)
                .await?
                .ok_or(Error::NutKhongTonTai(node_id))?;
            let Some(quan_ly) = store::find_direct_manager(iam, node_id).await? else {
                ghi_nhat_ky(leads, &lead, HANH_DONG_THIEU_QUAN_LY, node_id).await?;
                return Ok(KetQuaPhanBo::ThieuQuanLy { node_id });
            };
            let phien_ban_moi = giao_lead(leads, &lead, node_id, &path, &quan_ly).await?;
            Ok(KetQuaPhanBo::DaGiao {
                node_id,
                quan_ly_user_id: quan_ly,
                phien_ban_moi,
            })
        }
    }
}

async fn doc_lead(leads: &PgPool, lead_id: &str) -> Result<LeadHienTai, Error> {
    let row: Option<DuLieuHoatDong> = sqlx::query_as(
        r#"
        SELECT l.id::text, l.tree_id, l.owner_user_id::text, l.owner_org_node_id,
               l.owner_org_path::text, l.version, l.source_code, l.status, l.phone_masked,
               l.source_id,
               EXISTS (SELECT 1 FROM lead_activities a
                       WHERE a.lead_id = l.id AND a.action = 'PHAN_BO_TU_DONG')
        FROM leads l
        WHERE l.id = $1::uuid
        "#,
    )
    .bind(lead_id)
    .fetch_optional(leads)
    .await?;

    let (
        id,
        tree_id,
        owner,
        node,
        path,
        version,
        source_code,
        status,
        phone_masked,
        source_id,
        da_phan_bo,
    ) = row.ok_or_else(|| Error::LeadKhongTonTai(lead_id.to_owned()))?;
    Ok(LeadHienTai {
        lead_id: id,
        tree_id,
        owner_user_id: owner,
        owner_org_node_id: node,
        owner_org_path: path,
        version,
        source_code,
        status,
        phone_masked,
        source_id,
        da_phan_bo,
    })
}

/// Giao lead cho người phụ trách mới trong một transaction duy nhất với sự kiện outbox.
///
/// Trả phiên bản mới của lead.
///
/// Khi lead đã bị tiến trình khác sửa (`version` lệch), hàm đọc lại lead và thử ghi
/// lại với phiên bản mới, tối đa `SO_LAN_THU_LAI` lần. Chỉ thử lại khi chủ sở hữu
/// vẫn là người đang giữ lead: nếu người khác đã đổi chủ sở hữu (nhân viên tự claim,
/// hay một tiến trình phân bổ khác đã giao), hàm từ chối ghi đè và trả `ChuSoHuuDaDoi`.
async fn giao_lead(
    leads: &PgPool,
    lead: &LeadHienTai,
    node_id: i64,
    path: &str,
    quan_ly: &str,
) -> Result<i32, Error> {
    let mut hien_tai = lead.clone();
    for lan_thu in 1..=SO_LAN_THU_LAI {
        match giao_lead_mot_lan(leads, &hien_tai, node_id, path, quan_ly).await {
            Ok(Some(phien_ban_moi)) => return Ok(phien_ban_moi),
            Ok(None) => {
                // Phiên bản đã lệch, đọc lại lead rồi thử ghi lại.
                if lan_thu == SO_LAN_THU_LAI {
                    return Err(Error::LeadDoiPhienBan {
                        lead: hien_tai.lead_id.clone(),
                        mong_doi: hien_tai.version,
                    });
                }
                // Đọc lại trạng thái mới nhất của lead để lấy phiên bản đúng.
                let moi = doc_lead(leads, &hien_tai.lead_id).await?;
                // Chủ sở hữu đã đổi: tiến trình khác đã xử lý lead này, không ghi đè.
                if moi.owner_user_id != hien_tai.owner_user_id {
                    return Err(Error::ChuSoHuuDaDoi {
                        lead: hien_tai.lead_id.clone(),
                    });
                }
                hien_tai = moi;
            }
            Err(err) => return Err(err),
        }
    }
    Err(Error::LeadDoiPhienBan {
        lead: hien_tai.lead_id.clone(),
        mong_doi: hien_tai.version,
    })
}

/// Ghi lead và nhật ký trong một transaction. Trả `None` khi phiên bản không còn khớp.
async fn giao_lead_mot_lan(
    leads: &PgPool,
    lead: &LeadHienTai,
    node_id: i64,
    path: &str,
    quan_ly: &str,
) -> Result<Option<i32>, Error> {
    let mut tx = leads.begin().await?;

    let phien_ban_moi: Option<i32> = sqlx::query_scalar(
        r#"
        UPDATE leads
        SET owner_user_id = $3::uuid,
            owner_org_node_id = $4,
            owner_org_path = $5::text::ltree,
            version = version + 1,
            updated_at = NOW()
        WHERE id = $1::uuid AND version = $2
        RETURNING version
        "#,
    )
    .bind(&lead.lead_id)
    .bind(lead.version)
    .bind(quan_ly)
    .bind(node_id)
    .bind(path)
    .fetch_optional(&mut *tx)
    .await?;

    let Some(phien_ban_moi) = phien_ban_moi else {
        // Không có dòng nào được sửa: phiên bản đã lệch. Huỷ transaction và thử lại.
        tx.rollback().await?;
        return Ok(None);
    };

    sqlx::query(
        r#"
        INSERT INTO lead_activities (lead_id, actor_user_id, action, detail)
        VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
        "#,
    )
    .bind(&lead.lead_id)
    .bind(&lead.owner_user_id)
    .bind(HANH_DONG_PHAN_BO)
    .bind(
        serde_json::json!({
            "tu_nut": lead.owner_org_node_id,
            "den_nut": node_id,
            "quan_ly_user_id": quan_ly,
        })
        .to_string(),
    )
    .execute(&mut *tx)
    .await?;

    let (event_id, occurred_at): (String, String) = sqlx::query_as(
        r#"
        SELECT gen_random_uuid()::text,
               to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
        "#,
    )
    .fetch_one(&mut *tx)
    .await?;

    let phong_bi = serde_json::json!({
        "event_id": event_id,
        "event_type": SU_KIEN_DA_PHAN_BO,
        "occurred_at": occurred_at,
        "payload": {
            "lead_id": lead.lead_id,
            "tree_id": lead.tree_id,
            "owner_user_id": quan_ly,
            "owner_org_path": path,
            "source_code": lead.source_code,
            "status": lead.status,
            "phone_masked": lead.phone_masked,
            "version": phien_ban_moi,
            "changed_fields": ["owner_user_id", "owner_org_path"],
        }
    })
    .to_string();

    sqlx::query(
        r#"
        INSERT INTO outbox_events (event_id, event_type, topic, partition_key, payload)
        VALUES ($1::uuid, $2, $3, $4, $5::jsonb)
        "#,
    )
    .bind(&event_id)
    .bind(SU_KIEN_DA_PHAN_BO)
    .bind(TOPIC_VONG_DOI)
    .bind(&lead.lead_id)
    .bind(&phong_bi)
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;
    Ok(Some(phien_ban_moi))
}

/// Ghi nhật ký không đổi chủ sở hữu (hộp chờ hoặc thiếu quản lý).
async fn ghi_nhat_ky(
    leads: &PgPool,
    lead: &LeadHienTai,
    hanh_dong: &str,
    node_id: i64,
) -> Result<(), Error> {
    sqlx::query(
        r#"
        INSERT INTO lead_activities (lead_id, actor_user_id, action, detail)
        VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
        "#,
    )
    .bind(&lead.lead_id)
    .bind(&lead.owner_user_id)
    .bind(hanh_dong)
    .bind(serde_json::json!({ "node_id": node_id }).to_string())
    .execute(leads)
    .await?;
    Ok(())
}
