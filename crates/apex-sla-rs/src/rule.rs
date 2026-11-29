//! Luật SLA và cách tính thời điểm kích hoạt (`yeucau.md` §3.4.C).
//!
//! Mỗi luật SLA là một cặp (điều kiện kích hoạt) → (hành động tự động):
//! - Điều kiện: mã trạng thái, bậc đếm (tuỳ chọn), thời gian không có cập nhật mới
//!   và chế độ chỉ tính trong giờ hành chính hay tính liên tục.
//! - Hành động: `NOTIFY_OWNER`, `NOTIFY_MANAGER`, `AUTO_RETURN_TO_POOL`,
//!   `ADJUST_HIDDEN_SCORE`.
//!
//! Thời điểm kích hoạt được tính từ `status_changed_at` (lúc lead chuyển sang
//! trạng thái hiện tại) cộng thêm `duration_minutes`. Với luật chỉ tính giờ hành
//! chính, thời gian được đo bằng **phút làm việc**, nên cuối tuần và ngoài giờ
//! hành chính không làm đồng hồ đi.

use chrono::{
    DateTime, Datelike, Duration, NaiveDate, NaiveTime, TimeZone, Timelike, Utc, Weekday,
};
use chrono_tz::Tz;

use crate::Error;

/// Bốn loại hành động tự động của động cơ SLA.
pub const HANH_DONG_THONG_BAO_CHU: &str = "NOTIFY_OWNER";
pub const HANH_DONG_THONG_BAO_QUAN_LY: &str = "NOTIFY_MANAGER";
pub const HANH_DONG_TRA_VE_KHO: &str = "AUTO_RETURN_TO_POOL";
pub const HANH_DONG_DIEU_CHINH_DIEM_AN: &str = "ADJUST_HIDDEN_SCORE";

/// Giờ bắt đầu giờ hành chính, tính bằng số phút kể từ nửa đêm.
pub const PHUT_BAT_DAU: i64 = 8 * 60;
/// Giờ kết thúc giờ hành chính, tính bằng số phút kể từ nửa đêm.
pub const PHUT_KET_THUC: i64 = 17 * 60;

/// Một luật SLA đọc từ bảng `status_sla_rules`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct LuatSla {
    pub id: i64,
    /// Mã trạng thái mà luật này theo dõi.
    pub status_code: String,
    /// Bậc đếm cụ thể mà luật áp dụng. `None` nghĩa là áp dụng cho mọi bậc.
    pub counter_step: Option<i32>,
    /// Thời gian không có cập nhật mới để kích hoạt luật, tính bằng phút.
    pub duration_minutes: i32,
    /// Chỉ tính trong giờ hành chính hay tính liên tục 24/7.
    pub business_hours_only: bool,
    /// Múi giờ dùng để xác định giờ hành chính.
    pub timezone: String,
    /// Hành động tự động.
    pub action_type: String,
    /// Đích khi thu hồi về kho: TEAM | DEPT | BLOCK | TREE | COMPANY_ROOT.
    pub return_pool_scope: Option<String>,
    /// Điểm ẩn cộng/trừ khi điều chỉnh.
    pub hidden_score_delta: Option<i16>,
    /// Thứ tự ưu tiên khi nhiều luật cùng kích hoạt.
    pub priority: i32,
    /// Luật còn hiệu lực hay không.
    pub is_active: bool,
}

/// Múi giờ dùng cho giờ hành chính, đọc từ chuỗi IANA.
///
/// Trả lỗi nếu chuỗi không phải múi giờ hợp lệ, vì một múi giờ sai làm luật SLA
/// kích hoạt sai thời điểm.
pub fn doc_mui_gio(mui_gio: &str) -> Result<Tz, Error> {
    mui_gio
        .parse::<Tz>()
        .map_err(|_| Error::MuiGioKhongHopLe(mui_gio.to_owned()))
}

/// Luật có áp dụng cho bậc đếm cụ thể không.
///
/// `counter_step` của luật là `None` nghĩa là luật áp dụng cho mọi bậc của trạng
/// thái đếm. Khi trạng thái không phải trạng thái đếm thì bậc là `None` và chỉ
/// luật có `counter_step = None` mới khớp.
pub fn luat_khop_bac(luat: &LuatSla, counter_step: Option<i32>) -> bool {
    match (luat.counter_step, counter_step) {
        (None, _) => true,
        (Some(luat_bac), Some(bac)) => luat_bac == bac,
        (Some(_), None) => false,
    }
}

/// Tính thời điểm kích hoạt của một luật kể từ lúc lead chuyển sang trạng thái.
///
/// Với luật tính liên tục 24/7, thời điểm kích hoạt là `status_changed_at` cộng
/// thêm `duration_minutes`.
///
/// Với luật chỉ tính giờ hành chính, phải cộng đúng số phút làm việc: mỗi ngày
/// làm việc tính được `GIO_KET_THUC - GIO_BAT_DAU` phút, và phần phút cuối cùng
/// của một ngày làm việc có thể vắt sang ngày làm việc kế tiếp.
pub fn tinh_thoi_diem_kich_hoat(
    luat: &LuatSla,
    status_changed_at: DateTime<Utc>,
) -> Result<DateTime<Utc>, Error> {
    if !luat.business_hours_only {
        return Ok(status_changed_at + Duration::minutes(i64::from(luat.duration_minutes)));
    }
    let tz = doc_mui_gio(&luat.timezone)?;
    let bat_dau = status_changed_at.with_timezone(&tz);
    let phut_can = i64::from(luat.duration_minutes);
    // Số phút kể từ nửa đêm của thời điểm bắt đầu.
    let phut_bat_dau = i64::from(bat_dau.time().hour()) * 60 + i64::from(bat_dau.time().minute());

    // Nếu đang ngoài giờ hành chính thì đồng hồ chỉ chạy từ đầu ca kế tiếp.
    // Nếu đang ở cuối tuần thì ca kế tiếp là ca đầu tiên của ngày làm việc kế
    // tiếp, dù thời điểm bắt đầu có nằm trong khung 08:00-17:00 hay không.
    let ngoai_gio_lam_viec = !(PHUT_BAT_DAU..PHUT_KET_THUC).contains(&phut_bat_dau);
    let (mut ngay_lam_viec, mut con_phut) =
        if ngoai_gio_lam_viec || !la_ngay_lam_viec(bat_dau.date_naive()) {
            (ngay_lam_viec_sau(bat_dau.date_naive()), 0_i64)
        } else {
            (bat_dau.date_naive(), phut_bat_dau - PHUT_BAT_DAU)
        };

    // Phút làm việc còn lại trong ca hiện tại.
    let phut_trong_ca = PHUT_KET_THUC - PHUT_BAT_DAU;
    let mut con = phut_can;
    loop {
        let con_trong_ca = phut_trong_ca - con_phut;
        if con <= con_trong_ca {
            con_phut += con;
            break;
        }
        // Hết ca hôm nay, chuyển sang ca kế tiếp.
        con -= con_trong_ca;
        ngay_lam_viec = ngay_lam_viec_sau(ngay_lam_viec);
        con_phut = 0;
    }

    // Giờ kích hoạt trong ngày làm việc. Tổng phút nằm trong khoảng
    // [PHUT_BAT_DAU, PHUT_KET_THUC) nên luôn hợp lệ.
    let tong_phut = PHUT_BAT_DAU + con_phut;
    let gio = NaiveTime::from_hms_opt((tong_phut / 60) as u32, (tong_phut % 60) as u32, 0)
        .unwrap_or_default();
    let khoa = tz
        .from_local_datetime(&ngay_lam_viec.and_time(gio))
        .earliest()
        .ok_or_else(|| Error::MuiGioKhongHopLe(luat.timezone.clone()))?;
    Ok(khoa.with_timezone(&Utc))
}

/// Ngày làm việc kế tiếp sau một ngày cho trước.
///
/// Bỏ qua thứ bảy và chủ nhật.
fn ngay_lam_viec_sau(ngay: NaiveDate) -> NaiveDate {
    let mut ke_tiep = ngay.succ_opt().unwrap_or(ngay);
    while !la_ngay_lam_viec(ke_tiep) {
        ke_tiep = ke_tiep.succ_opt().unwrap_or(ke_tiep);
    }
    ke_tiep
}

/// Ngày có phải ngày làm việc không (thứ hai đến thứ sáu).
fn la_ngay_lam_viec(ngay: NaiveDate) -> bool {
    matches!(
        ngay.weekday(),
        Weekday::Mon | Weekday::Tue | Weekday::Wed | Weekday::Thu | Weekday::Fri
    )
}

#[cfg(test)]
#[allow(clippy::expect_used)]
mod tests {
    use super::*;
    use chrono::TimeZone;

    fn luat_gio_hanh_chinh() -> LuatSla {
        LuatSla {
            id: 1,
            status_code: "DANG_CHAM_SOC".to_owned(),
            counter_step: None,
            duration_minutes: 60,
            business_hours_only: true,
            timezone: crate::MUI_GIO_MAC_DINH.to_owned(),
            action_type: HANH_DONG_THONG_BAO_CHU.to_owned(),
            return_pool_scope: None,
            hidden_score_delta: None,
            priority: 100,
            is_active: true,
        }
    }

    fn luat_24_7() -> LuatSla {
        LuatSla {
            business_hours_only: false,
            ..luat_gio_hanh_chinh()
        }
    }

    #[test]
    fn doc_mui_gio_hop_le() {
        assert!(doc_mui_gio("Asia/Ho_Chi_Minh").is_ok());
    }

    #[test]
    fn doc_mui_gio_sai_bi_tu_choi() {
        assert!(doc_mui_gio("Khong/Ton_Tai").is_err());
    }

    #[test]
    fn luat_24_7_cong_thang_thuoc_ngay() {
        let luat = luat_24_7();
        let bat_dau = Utc.with_ymd_and_hms(2026, 3, 10, 8, 0, 0).unwrap();
        let ket_qua = tinh_thoi_diem_kich_hoat(&luat, bat_dau).expect("tính được");
        assert_eq!(ket_qua, Utc.with_ymd_and_hms(2026, 3, 10, 9, 0, 0).unwrap());
    }

    #[test]
    fn gio_hanh_chinh_bat_dau_luon_co_lai_bon() {
        // 08:00 là đầu ca, cộng 60 phút làm việc ra 09:00 cùng ngày.
        let luat = luat_gio_hanh_chinh();
        let bat_dau = Utc.with_ymd_and_hms(2026, 3, 10, 1, 0, 0).unwrap(); // 08:00 VN
        let ket_qua = tinh_thoi_diem_kich_hoat(&luat, bat_dau).expect("tính được");
        assert_eq!(ket_qua, Utc.with_ymd_and_hms(2026, 3, 10, 2, 0, 0).unwrap());
    }

    #[test]
    fn gio_hanh_chinh_vat_sang_ngay_hien_tai() {
        // 16:30 VN: còn 30 phút làm việc hôm nay, cần thêm 30 phút nữa thì sang
        // ngày mai lúc 08:30 VN.
        let luat = luat_gio_hanh_chinh();
        let bat_dau = Utc.with_ymd_and_hms(2026, 3, 10, 9, 30, 0).unwrap(); // 16:30 VN
        let ket_qua = tinh_thoi_diem_kich_hoat(&luat, bat_dau).expect("tính được");
        assert_eq!(
            ket_qua,
            Utc.with_ymd_and_hms(2026, 3, 11, 1, 30, 0).unwrap()
        ); // 08:30 VN ngày mai
    }

    #[test]
    fn ngoai_gio_hanh_chinh_bat_dau_tu_dau_ca_moi() {
        // 20:00 VN: ngoài giờ làm việc, đồng hồ chỉ chạy từ 08:00 ngày mai.
        let luat = luat_gio_hanh_chinh();
        let bat_dau = Utc.with_ymd_and_hms(2026, 3, 10, 13, 0, 0).unwrap(); // 20:00 VN
        let ket_qua = tinh_thoi_diem_kich_hoat(&luat, bat_dau).expect("tính được");
        assert_eq!(ket_qua, Utc.with_ymd_and_hms(2026, 3, 11, 2, 0, 0).unwrap()); // 09:00 VN ngày mai
    }

    #[test]
    fn cuoi_tuan_bo_qua_ngay_lam_viec() {
        // 2026-03-14 là thứ bảy. Ca bắt đầu ở 08:00 VN thứ hai 2026-03-16.
        let luat = luat_gio_hanh_chinh();
        let bat_dau = Utc.with_ymd_and_hms(2026, 3, 14, 1, 0, 0).unwrap(); // 08:00 VN thứ bảy
        let ket_qua = tinh_thoi_diem_kich_hoat(&luat, bat_dau).expect("tính được");
        assert_eq!(ket_qua, Utc.with_ymd_and_hms(2026, 3, 16, 2, 0, 0).unwrap()); // 09:00 VN thứ hai
    }

    #[test]
    fn ca_dai_hon_mot_ngay_vat_sang_nhieu_ngay() {
        // Một ca làm việc dài 540 phút. 600 phút là hơn một ca nên vắt sang ngày
        // kế tiếp.
        let luat = LuatSla {
            duration_minutes: 600,
            ..luat_gio_hanh_chinh()
        };
        let bat_dau = Utc.with_ymd_and_hms(2026, 3, 10, 1, 0, 0).unwrap(); // 08:00 VN thứ ba
        let ket_qua = tinh_thoi_diem_kich_hoat(&luat, bat_dau).expect("tính được");
        assert_eq!(ket_qua, Utc.with_ymd_and_hms(2026, 3, 11, 2, 0, 0).unwrap()); // 09:00 VN thứ tư
    }

    #[test]
    fn ca_vua_khop_dung_mot_ngay_lam_viec() {
        // 540 phút bằng đúng một ca làm việc, kích hoạt lúc 17:00 VN cùng ngày.
        let luat = LuatSla {
            duration_minutes: 540,
            ..luat_gio_hanh_chinh()
        };
        let bat_dau = Utc.with_ymd_and_hms(2026, 3, 10, 1, 0, 0).unwrap(); // 08:00 VN thứ ba
        let ket_qua = tinh_thoi_diem_kich_hoat(&luat, bat_dau).expect("tính được");
        assert_eq!(
            ket_qua,
            Utc.with_ymd_and_hms(2026, 3, 10, 10, 0, 0).unwrap()
        ); // 17:00 VN
    }

    #[test]
    fn luat_khop_bac_theo_quy_tac() {
        let luat = LuatSla {
            counter_step: None,
            ..luat_24_7()
        };
        assert!(luat_khop_bac(&luat, None));
        assert!(luat_khop_bac(&luat, Some(3)));

        let luat_rieng = LuatSla {
            counter_step: Some(2),
            ..luat_24_7()
        };
        assert!(!luat_khop_bac(&luat_rieng, None));
        assert!(luat_khop_bac(&luat_rieng, Some(2)));
        assert!(!luat_khop_bac(&luat_rieng, Some(3)));
    }
}
