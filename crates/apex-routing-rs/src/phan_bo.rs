//! Phân bổ một lead đã tạo tới nút đích, rồi giao cho quản lý trực tiếp của nút đó.
//!
//! Quy tắc: khi lead được chọn tới một nút tổ chức (ví dụ nhóm L5), người phụ trách là
//! `org_nodes.manager_user_id` của nút đích, và người đó phải đang hoạt động.
//! Nếu nút chưa có quản lý hợp lệ, lead giữ nguyên chủ sở hữu và ghi nhật ký `THIEU_QUAN_LY`.
//!
//! Dữ liệu tổ chức đọc từ DB IAM (`iam`), còn `leads`, `lead_activities`, `outbox_events` ghi vào DB Lead (`leads`).
//! Hai pool là hai cơ sở dữ liệu khác nhau, nên không có giao dịch xuyên DB. Việc ghi lead dùng khóa lạc quan
//! `version`, và sự kiện outbox được ghi trong cùng transaction với cập nhật lead.

use apex_domain_rs::{Buoc, KetThucDongChay};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

use crate::{Actor, Error, route, store};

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
/// Hành động nhật ký khi lead được tự động đẩy xuống một cấp.
pub const HANH_DONG_DAY_XUONG: &str = "DAY_XUONG_CAP_DUOI";
/// Loại sự kiện phát ra khi lead được giữ trong hộp chờ thủ công.
///
/// Sự kiện này cho biết data đang chờ quản lý chia tay, khác với
/// `crm.leads.distributed` (đã chia xong cho một người nhận).
pub const SU_KIEN_CHO_THU_CONG: &str = "crm.leads.hold_enqueued";
/// Loại sự kiện phát ra ở mỗi bước tự động đẩy data xuống cấp dưới.
///
/// Sự kiện này cho biết hệ thống đã tự động chia data xuống nhánh dưới
/// (`AUTO_DATA_DISTRIBUTED` theo `yeucau.md` §8.3 loại 4B). Người nhận là quản
/// lý của nút vừa đẩy data đi, nên họ thấy data đang chảy trong nhánh mình.
pub const SU_KIEN_DAY_XUONG: &str = "crm.leads.cascade_step";
/// Trạng thái của lead khi nằm trong hộp chờ thủ công.
///
/// Khớp với `domain.StatusPendingManualDistribution` của service Lead và với
/// danh mục trạng thái động trong bảng `statuses`.
pub const TRANG_THAI_CHO_THU_CONG: &str = "PENDING_MANUAL_DISTRIBUTION";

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
        /// Số bước tự động đã đẩy lead xuống các cấp dưới.
        so_buoc: usize,
    },
    /// Lead đã giao cho **một nhân sự cấp 6** trong nhóm của nút đích.
    ///
    /// Đây là kết thúc sâu nhất của dòng chảy: data nằm trong tay nhân viên
    /// kinh doanh, họ xem được, đổi trạng thái được, ghi chú được — đúng như
    /// `yeucau.md` §3.2.A đòi hỏi.
    DaGiaoChoNhanSu {
        node_id: i64,
        nhan_su_user_id: String,
        phien_ban_moi: i32,
        /// Số bước tự động đã đẩy lead xuống các cấp dưới.
        so_buoc: usize,
    },
    /// Nút đích chưa có quản lý đang hoạt động. Lead giữ nguyên chủ sở hữu.
    ThieuQuanLy { node_id: i64 },
    /// Chính sách giữ lead ở hộp thư của cấp đang xử lý.
    ///
    /// `holder_node_id` là nút **giữ hộp thư** — nút có chính sách `MANUAL`,
    /// không phải nút của người tạo lead.
    ChoThuCong {
        holder_node_id: i64,
        /// Số bước tự động đã đẩy lead xuống trước khi dừng lại.
        so_buoc: usize,
    },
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

    let dong_chay = route(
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

    // Ghi nhật ký từng bước tự động và phát sự kiện cho cấp quản lý vừa đẩy
    // data đi. Việc này phải xảy ra TRƯỚC khi giao lead, để lịch sử phản ánh
    // đúng đường đi của data.
    ghi_nhat_ky_cac_buoc(iam, leads, &lead, &dong_chay).await?;

    match &dong_chay.ket_thuc {
        KetThucDongChay::DungLai { node_id, .. } => {
            cho_lead_vao_hop_thu(iam, leads, &lead, *node_id).await?;
            Ok(KetQuaPhanBo::ChoThuCong {
                holder_node_id: *node_id,
                so_buoc: dong_chay.so_buoc_tu_dong(),
            })
        }
        KetThucDongChay::Het { node_id, .. } => {
            let node_id = *node_id;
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
                so_buoc: dong_chay.so_buoc_tu_dong(),
            })
        }
        KetThucDongChay::GiaoNhanSu {
            node_id, user_id, ..
        } => {
            // Data đã tới tay một nhân viên cụ thể. Giao thẳng cho nhân sự đó:
            // họ xem được data, đổi được trạng thái, ghi được chú thích.
            //
            // `owner_org_node_id` vẫn là nút nhóm (để giữ nguyên cấu trúc cây
            // và để cấp quản lý vẫn thấy data thuộc nhóm mình), còn
            // `owner_user_id` là chính nhân sự.
            let node_id = *node_id;
            let path = store::node_path(iam, node_id)
                .await?
                .ok_or(Error::NutKhongTonTai(node_id))?;
            let phien_ban_moi = giao_lead(leads, &lead, node_id, &path, user_id).await?;
            Ok(KetQuaPhanBo::DaGiaoChoNhanSu {
                node_id,
                nhan_su_user_id: user_id.clone(),
                phien_ban_moi,
                so_buoc: dong_chay.so_buoc_tu_dong(),
            })
        }
    }
}

/// Ghi nhật ký từng bước tự động của dòng chảy, và phát sự kiện cho cấp quản lý
/// của nút vừa đẩy data đi.
///
/// Mỗi bước đẩy xuống là một mốc người quản lý cần biết: data của nhánh mình
/// vừa được hệ thống tự động chia xuống (`yeucau.md` §8.3 loại 4B).
///
/// Sự kiện được ghi vào outbox trong transaction riêng, không gộp với giao lead:
/// nếu giao lead thất bại thì nhật ký các bước vẫn còn, và người quản lý vẫn
/// biết data đã đi đến đâu.
async fn ghi_nhat_ky_cac_buoc(
    iam: &PgPool,
    leads: &PgPool,
    lead: &LeadHienTai,
    dong_chay: &crate::DongChay,
) -> Result<(), Error> {
    for buoc in &dong_chay.buoc {
        let Buoc::DayXuong {
            tu_nut,
            den_nut,
            cap_nhan,
        } = buoc
        else {
            continue;
        };

        sqlx::query(
            r#"
            INSERT INTO lead_activities (lead_id, actor_user_id, action, detail)
            VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
            "#,
        )
        .bind(&lead.lead_id)
        .bind(&lead.owner_user_id)
        .bind(HANH_DONG_DAY_XUONG)
        .bind(
            serde_json::json!({
                "tu_nut": tu_nut,
                "den_nut": den_nut,
                "cap_nhan": cap_nhan.value(),
            })
            .to_string(),
        )
        .execute(leads)
        .await?;

        // Người nhận thông báo là quản lý trực tiếp của nút vừa đẩy data đi.
        // Không có quản lý thì bỏ qua bước này: lead vẫn đi tiếp bình thường.
        let Some(quan_ly) = store::find_direct_manager(iam, *tu_nut).await? else {
            continue;
        };
        let path = store::node_path(iam, *den_nut).await?.unwrap_or_default();
        let path_nguon = store::node_path(iam, *tu_nut).await?.unwrap_or_default();
        phat_su_kien_day_xuong(leads, lead, &quan_ly, &path, &path_nguon, *den_nut).await?;
    }
    Ok(())
}

/// Phát sự kiện "đã tự động đẩy data xuống cấp dưới" cho quản lý của nhánh.
async fn phat_su_kien_day_xuong(
    leads: &PgPool,
    lead: &LeadHienTai,
    quan_ly: &str,
    path: &str,
    path_nguon: &str,
    den_nut: i64,
) -> Result<(), Error> {
    let (event_id, occurred_at): (String, String) = sqlx::query_as(
        r#"
        SELECT gen_random_uuid()::text,
               to_char(clock_timestamp() AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')
        "#,
    )
    .fetch_one(leads)
    .await?;

    let phong_bi = serde_json::json!({
        "event_id": event_id,
        "event_type": SU_KIEN_DAY_XUONG,
        "occurred_at": occurred_at,
        "payload": {
            "lead_id": lead.lead_id,
            "tree_id": lead.tree_id,
            "recipient_user_id": quan_ly,
            "owner_user_id": quan_ly,
            "recipient_org_path": path_nguon,
            "owner_org_path": path_nguon,
            "target_org_node_id": den_nut,
            "target_org_path": path,
            "source_code": lead.source_code,
            "status": lead.status,
            "phone_masked": lead.phone_masked,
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
    .bind(SU_KIEN_DAY_XUONG)
    .bind(TOPIC_VONG_DOI)
    .bind(&lead.lead_id)
    .bind(&phong_bi)
    .execute(leads)
    .await?;

    Ok(())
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
            // Người nhận cuối cùng. Có thể là quản lý trực tiếp của nút đích,
            // hoặc một nhân sự cấp 6 nếu dòng chảy đi tới tận nhân viên.
            "nguoi_nhan_user_id": quan_ly,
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
            // Người nhận cuối cùng: quản lý trực tiếp của nút đích. Sự kiện
            // này sinh ra thông báo "bạn vừa được giao data" cho họ
            // (`LEAD_ASSIGNED_TO_ME` theo `yeucau.md` §8.3 loại 4C).
            "owner_user_id": quan_ly,
            "recipient_user_id": quan_ly,
            "recipient_org_path": path,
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

/// Đưa lead vào hộp chờ chia thủ công của một nút tổ chức.
///
/// Theo `docs/03-data-distribution-engine.md` §3.3: khi chính sách phân bổ ở
/// chế độ `MANUAL`, data dừng lại hộp thư đến của cấp đó để quản lý tự tích
/// chọn chia tay cho cấp dưới.
///
/// Việc ghi diễn ra trong một transaction duy nhất với sự kiện outbox, nên
/// hộp thư và sự kiện luôn khớp nhau: không có trường hợp data nằm trong hộp
/// thư mà không ai biết.
///
/// Trạng thái của lead được đổi sang `PENDING_MANUAL_DISTRIBUTION` và trạng
/// thái cũ được lưu lại trong `original_status`, để khi quản lý chia xong thì
/// lead trở lại trạng thái trước đó thay vì trạng thái "chờ chia".
///
/// Lead đã nằm trong hộp thư thì không thêm lần nữa: hàm trả về `Ok(false)`
/// để không phá vỡ tính idempotent của phân bổ.
async fn cho_lead_vao_hop_thu(
    iam: &PgPool,
    leads: &PgPool,
    lead: &LeadHienTai,
    holder_node_id: i64,
) -> Result<bool, Error> {
    // Đường dẫn của nút giữ hộp thư nằm ở DB IAM (cây tổ chức). Bảng
    // `lead_holds` nằm ở DB Lead, nên đường dẫn được đọc từ IAM rồi ghi sang
    // DB Lead. Đây là đọc rồi ghi, không có giao dịch xuyên DB.
    let path = store::node_path(iam, holder_node_id)
        .await?
        .ok_or(Error::NutKhongTonTai(holder_node_id))?;

    // Người nhận thông báo "có data chờ chia thủ công" là quản lý trực tiếp
    // của nút giữ hộp thư — `yeucau.md` §8.3 loại 4A.
    //
    // Không phải người tạo lead: người tạo chỉ đưa data vào hệ thống, còn
    // người phải chia là quản lý của cấp đang giữ data.
    let quan_ly_giu = store::find_direct_manager(iam, holder_node_id).await?;

    let mut tx = leads.begin().await?;

    // Lead đã nằm trong hộp thư rồi thì không thêm lần nữa.
    let da_co: Option<(String,)> =
        sqlx::query_as("SELECT status FROM lead_holds WHERE lead_id = $1::uuid FOR UPDATE")
            .bind(&lead.lead_id)
            .fetch_optional(&mut *tx)
            .await?;
    if let Some((trang_thai,)) = da_co {
        if trang_thai == "PENDING" {
            tx.rollback().await?;
            return Ok(false);
        }
    }

    // Lấy trạng thái hiện tại của lead để lưu làm `original_status`.
    let trang_thai_cu: Option<(String,)> =
        sqlx::query_as("SELECT status FROM leads WHERE id = $1::uuid FOR UPDATE")
            .bind(&lead.lead_id)
            .fetch_optional(&mut *tx)
            .await?;
    let Some((trang_thai_cu,)) = trang_thai_cu else {
        tx.rollback().await?;
        return Err(Error::LeadKhongTonTai(lead.lead_id.clone()));
    };

    sqlx::query(
        r#"
        INSERT INTO lead_holds
          (tree_id, lead_id, holder_org_node_id, holder_org_path, source_id, source_code,
           status, original_status, created_at)
        VALUES ($1, $2::uuid, $3, $4::text::ltree, $5, $6, 'PENDING', $7, NOW())
        ON CONFLICT (lead_id) DO NOTHING
        "#,
    )
    .bind(lead.tree_id)
    .bind(&lead.lead_id)
    .bind(holder_node_id)
    .bind(&path)
    .bind(lead.source_id)
    .bind(&lead.source_code)
    .bind(&trang_thai_cu)
    .execute(&mut *tx)
    .await?;

    let phien_ban_moi: Option<i32> = sqlx::query_scalar(
        r#"
        UPDATE leads
        SET status = $3,
            status_version = status_version + 1,
            version = version + 1,
            updated_at = NOW()
        WHERE id = $1::uuid AND version = $2
        RETURNING version
        "#,
    )
    .bind(&lead.lead_id)
    .bind(lead.version)
    .bind(TRANG_THAI_CHO_THU_CONG)
    .fetch_optional(&mut *tx)
    .await?;

    let Some(phien_ban_moi) = phien_ban_moi else {
        // Phiên bản đã lệch: tiến trình khác đã sửa lead. Huỷ transaction và
        // để tiến trình đó xử lý, không ghi đè.
        tx.rollback().await?;
        return Ok(false);
    };

    sqlx::query(
        r#"
        INSERT INTO lead_activities (lead_id, actor_user_id, action, detail)
        VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
        "#,
    )
    .bind(&lead.lead_id)
    .bind(&lead.owner_user_id)
    .bind(HANH_DONG_CHO_THU_CONG)
    .bind(
        serde_json::json!({
            "holder_org_node_id": holder_node_id,
            "holder_org_path": path,
            "from_status": trang_thai_cu,
            "to_status": TRANG_THAI_CHO_THU_CONG,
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
        "event_type": SU_KIEN_CHO_THU_CONG,
        "occurred_at": occurred_at,
        "payload": {
            "lead_id": lead.lead_id,
            "tree_id": lead.tree_id,
            // `owner_user_id` là người tạo lead, dùng để truy vết ai đưa data
            // vào hệ thống. Không phải người nhận thông báo.
            "owner_user_id": lead.owner_user_id,
            // `owner_org_path` là nhánh của người tạo lead.
            "owner_org_path": lead.owner_org_path,
            "holder_org_node_id": holder_node_id,
            // `holder_org_path` là nhánh GIỮ hộp thư — nhánh của người nhận
            // thông báo, dùng để phân giải chính sách tầng 2 theo nhánh cây.
            "holder_org_path": path,
            // Người nhận thông báo: quản lý của nút giữ hộp thư. Rỗng khi nút
            // đó chưa có quản lý đang hoạt động — khi đó không có ai để gửi.
            "recipient_user_id": quan_ly_giu,
            "recipient_org_path": path,
            "source_code": lead.source_code,
            "status": TRANG_THAI_CHO_THU_CONG,
            "phone_masked": lead.phone_masked,
            "version": phien_ban_moi,
            "changed_fields": ["status"],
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
    .bind(SU_KIEN_CHO_THU_CONG)
    .bind(TOPIC_VONG_DOI)
    .bind(&lead.lead_id)
    .bind(&phong_bi)
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;
    Ok(true)
}
