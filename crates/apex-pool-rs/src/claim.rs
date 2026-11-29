//! Nhận số nguyên tử từ kho số (`yeucau.md` §3.3.C, `docs/04` §3.3).
//!
//! Trình tự ba bước, đúng như tài liệu quy định:
//! 1. Script Lua kiểm tra hạn mức và khóa phân tán, tăng bộ đếm lượt nhận.
//! 2. `UPDATE` trong PostgreSQL với điều kiện `is_in_pool = TRUE` và
//!    `pool_org_path <@ $scope`, nên chỉ đúng một người nhận được lead.
//! 3. Giải mã số điện thoại và trả về cho người nhận.
//!
//! Nếu bước 2 không được dòng nào, lead đã bị người khác nhận trước. Lượt đếm đã
//! tiêu trong bộ đếm được hoàn lại, nếu không người dùng mất lượt nhận vì lý do
//! không do mình gây ra.

use aes_gcm::aead::{Aead, KeyInit, Payload};
use aes_gcm::{Aes256Gcm, Nonce};
use chrono::{DateTime, Utc};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

use crate::lua::{self, KetQuaLua};
use crate::{Error, KetQuaNhan, LeadDaNhan, NguoiGoi, kho, store};

/// Thời gian sống của khóa phân tán, tính bằng giây.
///
/// Khóa này chỉ cần sống đủ lâu để câu `UPDATE` chạy xong. Nếu sống quá lâu thì lượt
/// nhận thất bại sẽ phải chờ phí. Nếu quá ngắn thì hai người có thể cùng bấm nhận.
const THOI_GIAN_KHOA_PHAN_TAN: i64 = 5;

/// Khóa giải mã số điện thoại, dài 32 byte cho AES-256-GCM.
pub type KhoaGiaiMa = [u8; 32];

/// Độ dài nonce của AES-GCM.
const DO_DAI_NONCE: usize = 12;

/// Sự kiện phát ra khi một lead được nhận khỏi kho.
pub const SU_KIEN_LEAD_DA_NHAN: &str = "crm.pool.lead_claimed";
/// Hành động nhật ký khi lead được nhận khỏi kho.
pub const HANH_DONG_NHAN_KHO: &str = "CLAIM_POOL";
/// Topic phát sự kiện kho số.
pub const TOPIC_KHO_SO: &str = "crm.pool.events";

/// Giải mã số điện thoại đã mã hóa.
///
/// Định dạng khớp với `services/leads/internal/crypto/cipher.go`: nonce 12 byte nối
/// với ciphertext, dùng AES-256-GCM.
pub fn giai_ma_sdt(dung: &[u8], khoa: &KhoaGiaiMa) -> Result<String, Error> {
    if dung.len() < DO_DAI_NONCE {
        return Err(Error::DuLieuMaHoaHong);
    }
    let (nonce, ciphertext) = dung.split_at(DO_DAI_NONCE);
    let bộ = Aes256Gcm::new_from_slice(khoa).map_err(|_| Error::DuLieuMaHoaHong)?;
    let nonce = Nonce::from_slice(nonce);
    let plaintext = bộ
        .decrypt(
            nonce,
            Payload {
                msg: ciphertext,
                aad: b"",
            },
        )
        .map_err(|_| Error::DuLieuMaHoaHong)?;
    String::from_utf8(plaintext).map_err(|_| Error::DuLieuMaHoaHong)
}

/// Nhận một lead từ kho số.
///
/// Phạm vi kho **không** do người gọi truyền vào. Hàm này tự tra phạm vi trong
/// `pool_access_scopes` rồi dùng đường dẫn đó làm điều kiện trong câu `UPDATE`.
/// Nếu nhận phạmvi từ tham số của người gọi thì một người có thể tự khai báo phạm
/// vi rộng hơn và nhận được lead của nhánh khác.
///
/// `khoa` là khóa AES-256-GCM dùng để giải mã số điện thoại.
///
/// Hàm trả `KetQuaNhan` mô tả kết quả nghiệp vụ, không trả lỗi cho các trường hợp
/// dự kiến như hết hạn mức hay tranh chấp. Lỗi chỉ trả khi có sự cố hệ thống.
pub async fn nhan_lead(
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
    nguoi: &NguoiGoi,
    lead_id: &str,
    khoa: &KhoaGiaiMa,
) -> Result<KetQuaNhan, Error> {
    let chinh_sach = store::chinh_sach_han_muc(leads, nguoi).await?;

    // Tra phạm vi kho từ bảng cấp quyền, không tin vào tham số của người gọi.
    let Some(pham_vi) = store::pham_vi_kho(leads, nguoi).await? else {
        return Ok(KetQuaNhan::KhongCoQuyen);
    };

    // Trần số lead đang chăm sóc được kiểm tra trước, vì đây là điều kiện rẻ nhất:
    // không cần chạm vào Valkey khi người dùng vốn đã không được nhận thêm.
    if let Some(tran) = chinh_sach.max_active_leads_cap {
        let dang_cham_soc = kho::dem_lead_dang_cham_soc(leads, nguoi).await?;
        if dang_cham_soc >= i64::from(tran) {
            return Ok(KetQuaNhan::TranChamSocDaDat);
        }
    }

    let khoa_cooldown = lua::khoa_cooldown(&nguoi.user_id);
    let khoa_burst = lua::khoa_burst(&nguoi.user_id);
    let khoa_khoa = lua::khoa_khoa_phan_tan(lead_id);

    // Bước 1: kiểm tra hạn mức và tăng bộ đếm, tất cả trong một lệnh Lua.
    let (ma, so_giay): (i64, i64) = lua::script_kiem_tra()
        .key(&khoa_cooldown)
        .key(&khoa_burst)
        .key(&khoa_khoa)
        .arg(chinh_sach.max_claims_per_burst)
        .arg(chinh_sach.cooldown_duration_seconds)
        .arg(THOI_GIAN_KHOA_PHAN_TAN)
        .invoke_async(valkey)
        .await?;

    match lua::phan_tich_ket_qua(ma, so_giay) {
        KetQuaLua::HanMuc { retry_after } => {
            return Ok(KetQuaNhan::VuotHanMuc { retry_after });
        }
        KetQuaLua::TranhChap { retry_after } => {
            return Ok(KetQuaNhan::TranhChap { retry_after });
        }
        KetQuaLua::ChoPhep { .. } => {}
    }

    // Bước 2: ghi vào cơ sở dữ liệu. Điều kiện phạm vi nằm trong câu UPDATE nên
    // không thể có khoảng thời gian mà người ngoài phạm vi nhận được lead.
    let kết_qua = ghi_vao_db(leads, nguoi, &pham_vi, lead_id).await?;

    let Some(hang) = kết_qua else {
        // Lead đã bị người khác nhận trước, hoặc nằm ngoài phạm vi của người gọi.
        // Hoàn lại lượt đếm đã tiêu và nhả khóa phân tán.
        hoan_tien(valkey, &khoa_burst, &khoa_khoa).await?;
        return Ok(match trang_thai_lead(leads, lead_id).await? {
            // Lead vẫn còn trong kho, nghĩa là người gọi không có phạm vi bao phủ nó.
            Some(true) => KetQuaNhan::NgoaiPhamVi,
            // Lead đã ra khỏi kho, tức là đã có người khác nhận.
            Some(false) => KetQuaNhan::KhongConTrongKho,
            // Lead không tồn tại trong hệ thống.
            None => return Err(Error::LeadKhongTonTai(lead_id.to_owned())),
        });
    };

    // Bước 3: giải mã số điện thoại. Chỉ tới đây số thật mới tồn tại trong bộ nhớ.
    let phone = giai_ma_sdt(&hang.0, khoa)?;

    Ok(KetQuaNhan::ThanhCong {
        lead: LeadDaNhan {
            lead_id: hang.1,
            phone,
            alias_name: hang.2,
            source_id: hang.3,
            status: hang.4,
            tree_id: hang.5,
            owner_user_id: nguoi.user_id.clone(),
            owner_org_node_id: nguoi.org_node_id,
            owner_org_path: nguoi.org_path.clone(),
            entered_pool_at: hang.6,
            returned_count: hang.7,
        },
    })
}

/// Hoàn lại lượt đếm và nhả khóa phân tán.
async fn hoan_tien(
    valkey: &mut MultiplexedConnection,
    khoa_burst: &str,
    khoa_khoa: &str,
) -> Result<(), Error> {
    lua::script_hoan_tien()
        .key(khoa_burst)
        .key(khoa_khoa)
        .invoke_async::<i64>(valkey)
        .await?;
    Ok(())
}

/// Kiểm tra lead còn nằm trong kho số hay không.
///
/// Trả `None` khi lead không tồn tại, `Some(true)` khi lead còn trong kho và
/// `Some(false)` khi lead đã ra khỏi kho.
async fn trang_thai_lead(leads: &PgPool, lead_id: &str) -> Result<Option<bool>, Error> {
    let row: Option<(bool,)> = sqlx::query_as("SELECT is_in_pool FROM leads WHERE id = $1::uuid")
        .bind(lead_id)
        .fetch_optional(leads)
        .await?;
    Ok(row.map(|(trong_kho,)| trong_kho))
}

/// Dữ liệu trả về sau khi `UPDATE` thành công.
type HangDaNhan = (
    Vec<u8>,               // phone_encrypted
    String,                // lead_id
    String,                // alias_name
    Option<i64>,           // source_id
    String,                // status
    i64,                   // tree_id
    Option<DateTime<Utc>>, // entered_pool_at
    i32,                   // returned_count
);

/// Ghi trạng thái nhận số vào cơ sở dữ liệu, trong một transaction duy nhất với nhật ký
/// và sự kiện outbox.
///
/// Trả `None` khi không có dòng nào được sửa: lead đã bị người khác nhận trước, hoặc
/// nằm ngoài phạm vi kho của người gọi.
///
/// Điều kiện `is_in_pool = TRUE` và `pool_org_path <@ $scope` nằm ngay trong câu
/// `UPDATE`, nên hai người bấm nhận cùng lúc chỉ một người nhận được lead.
async fn ghi_vao_db(
    leads: &PgPool,
    nguoi: &NguoiGoi,
    pham_vi: &str,
    lead_id: &str,
) -> Result<Option<HangDaNhan>, Error> {
    let mut tx = leads.begin().await?;

    let hang: Option<HangDaNhan> = sqlx::query_as(
        r#"
        UPDATE leads
        SET is_in_pool = FALSE,
            pool_org_path = NULL,
            pool_priority_rank = NULL,
            owner_user_id = $2::uuid,
            owner_org_node_id = $3,
            owner_org_path = $4::text::ltree,
            claimed_at = NOW(),
            status_version = status_version + 1,
            version = version + 1,
            updated_at = NOW()
        WHERE id = $1::uuid
          AND is_in_pool = TRUE
          AND is_converted_customer = FALSE
          AND pool_org_path <@ $5::text::ltree
        RETURNING phone_encrypted, id::text, alias_name, source_id, status, tree_id,
                  entered_pool_at, returned_count
        "#,
    )
    .bind(lead_id)
    .bind(&nguoi.user_id)
    .bind(nguoi.org_node_id)
    .bind(&nguoi.org_path)
    .bind(pham_vi)
    .fetch_optional(&mut *tx)
    .await?;

    let Some(hang) = hang else {
        // Không có dòng nào được sửa. Huỷ transaction, không ghi nhật ký gì.
        tx.rollback().await?;
        return Ok(None);
    };

    sqlx::query(
        r#"
        INSERT INTO pool_claim_activities (lead_id, actor_user_id, action, detail)
        VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)
        "#,
    )
    .bind(lead_id)
    .bind(&nguoi.user_id)
    .bind(HANH_DONG_NHAN_KHO)
    .bind(
        serde_json::json!({
            "pool_org_path": pham_vi,
            "org_path": nguoi.org_path,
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
        "event_type": SU_KIEN_LEAD_DA_NHAN,
        "occurred_at": occurred_at,
        "payload": {
            "lead_id": lead_id,
            "tree_id": nguoi.tree_id,
            "claimer_user_id": nguoi.user_id,
            "claimer_level": nguoi.level,
            "claimed_at": occurred_at,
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
    .bind(SU_KIEN_LEAD_DA_NHAN)
    .bind(TOPIC_KHO_SO)
    .bind(lead_id)
    .bind(&phong_bi)
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;
    Ok(Some(hang))
}
