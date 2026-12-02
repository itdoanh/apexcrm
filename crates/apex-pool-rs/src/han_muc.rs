//! Trạng thái hạn mức nhận số của một người dùng.
//!
//! Bộ đếm lượt nhận và khoá hạn mức nằm trong Valkey, nên chỉ động cơ kho số mới
//! đọc được trạng thái thật. Service Go gọi xuống đây để dựng banner hạn mức
//! (`docs/07` §7.5).

use redis::AsyncCommands;
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

use crate::{ChinhSachHanMuc, Error, NguoiGoi, kho, lua, store};

/// Trạng thái hạn mức nhận số của một người dùng.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct TrangThaiHanMuc {
    /// Số lượt đã nhận trong lần tích lũy hiện tại.
    pub used: i32,
    /// Số lượt tối đa được nhận trong một lần tích lũy.
    pub limit: i32,
    /// Thời gian khoá còn lại khi đã chạm hạn mức, tính bằng giây.
    pub cooldown_remaining_seconds: i32,
    /// Trần số lead đang chăm sóc. `None` là không giới hạn.
    pub max_active_leads_cap: Option<i32>,
    /// Số lead đang chăm sóc hiện tại.
    pub active_leads: i32,
}

impl TrangThaiHanMuc {
    /// Đã chạm hạn mức hay chưa.
    pub fn da_cham_han_muc(&self) -> bool {
        self.cooldown_remaining_seconds > 0
    }
}

/// Đọc trạng thái hạn mức của một người dùng.
///
/// Bộ đếm lượt nhận đọc bằng script Lua chỉ đọc, nên lời gọi này không làm thay
/// đổi bộ đếm và có thể gọi thường xuyên (mỗi lần mở màn hình kho số).
pub async fn trang_thai_han_muc(
    leads: &PgPool,
    valkey: &mut MultiplexedConnection,
    nguoi: &NguoiGoi,
) -> Result<TrangThaiHanMuc, Error> {
    let chinh_sach: ChinhSachHanMuc = store::chinh_sach_han_muc(leads, nguoi).await?;

    let khoa_burst = lua::khoa_burst(&nguoi.user_id);
    let used: i64 = lua::script_doc_burst()
        .key(&khoa_burst)
        .invoke_async(&mut *valkey)
        .await?;

    let khoa_cooldown = lua::khoa_cooldown(&nguoi.user_id);
    let cooldown: i64 = valkey.ttl(&khoa_cooldown).await.unwrap_or(0);

    let active_leads = kho::dem_lead_dang_cham_soc(leads, nguoi).await?;

    Ok(TrangThaiHanMuc {
        used: used.clamp(0, i64::from(i32::MAX)) as i32,
        limit: chinh_sach.max_claims_per_burst,
        cooldown_remaining_seconds: cooldown.clamp(0, i64::from(i32::MAX)) as i32,
        max_active_leads_cap: chinh_sach.max_active_leads_cap,
        active_leads: active_leads.clamp(0, i64::from(i32::MAX)) as i32,
    })
}
