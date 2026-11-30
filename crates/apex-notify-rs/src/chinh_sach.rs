//! Bang chinh sach thong bao 3 tang va che do giao.
//!
//! Theo `yeucau.md` §8.2 va `docs/05` §2, chinh sach thong bao duoc phan giai theo
//! 3 tang, tang sau chi duoc dung khi tang truoc khong khoa:
//!
//! 1. `GLOBAL_ADMIN`: cau hinh goc toan he thong.
//! 2. `ORG_NODE_ANCESTOR`: cau hinh cua cap tren cho nhanh vien duoi.
//! 3. `USER_PERSONAL`: lua chon ca nhan cua nguoi dung.
//!
//! Tu vong sang phai sang trai theo thu tu, va policy gan nhat voi nguoi dung
//! (do sau duong dan ltree lon nhat) la policy duoc uu tien.

use chrono::{DateTime, Utc};
use sqlx::PgPool;

use crate::Error;

/// Pham vi cua mot chinh sach thong bao.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum PhamVi {
    /// Chinh sach goc cua System Admin.
    QuanLyToanCuc,
    /// Chinh sach cua cap tren trong cay to chuc.
    TocNgu,
    /// Chinh sach ca nhan cua nguoi dung.
    CaNhan,
}

impl PhamVi {
    /// Doi ten pham vi sang chuoi dung trong database.
    pub fn as_str(self) -> &'static str {
        match self {
            PhamVi::QuanLyToanCuc => "GLOBAL_ADMIN",
            PhamVi::TocNgu => "ORG_NODE_ANCESTOR",
            PhamVi::CaNhan => "USER_PERSONAL",
        }
    }

    /// Doi ten pham vi tu chuoi trong database sang enum.
    pub fn parse(raw: &str) -> Result<Self, Error> {
        match raw {
            "GLOBAL_ADMIN" => Ok(PhamVi::QuanLyToanCuc),
            "ORG_NODE_ANCESTOR" => Ok(PhamVi::TocNgu),
            "USER_PERSONAL" => Ok(PhamVi::CaNhan),
            khac => Err(Error::ChinhSachKhongHopLe(format!(
                "pham vi chinh sach khong hop le: {khac}"
            ))),
        }
    }
}

/// Che do giao thong bao.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum CheDoGiao {
    /// Giao ngay, khong gom.
    ThucThi,
    /// Gom trong 5 phut.
    Gom5Phut,
    /// Gom trong 15 phut.
    Gom15Phut,
    /// Gom trong 1 gio.
    Gom1Gio,
    /// Tat, khong tao thong bao.
    Tat,
}

impl CheDoGiao {
    /// Doi ten che do giao sang chuoi dung trong database.
    pub fn as_str(self) -> &'static str {
        match self {
            CheDoGiao::ThucThi => "REALTIME",
            CheDoGiao::Gom5Phut => "DIGEST_5M",
            CheDoGiao::Gom15Phut => "DIGEST_15M",
            CheDoGiao::Gom1Gio => "DIGEST_HOURLY",
            CheDoGiao::Tat => "OFF",
        }
    }

    /// Doi ten che do giao tu chuoi trong database sang enum.
    pub fn parse(raw: &str) -> Result<Self, Error> {
        match raw {
            "REALTIME" => Ok(CheDoGiao::ThucThi),
            "DIGEST_5M" => Ok(CheDoGiao::Gom5Phut),
            "DIGEST_15M" => Ok(CheDoGiao::Gom15Phut),
            "DIGEST_HOURLY" => Ok(CheDoGiao::Gom1Gio),
            "OFF" => Ok(CheDoGiao::Tat),
            khac => Err(Error::ChinhSachKhongHopLe(format!(
                "che do giao khong hop le: {khac}"
            ))),
        }
    }

    /// Cua so gom theo giay. Che do giao tuc thi va tat khong gom.
    pub fn cua_so_gom_giay(self) -> Option<i64> {
        match self {
            CheDoGiao::ThucThi | CheDoGiao::Tat => None,
            CheDoGiao::Gom5Phut => Some(5 * 60),
            CheDoGiao::Gom15Phut => Some(15 * 60),
            CheDoGiao::Gom1Gio => Some(60 * 60),
        }
    }

    /// Che do co gom thong bao hay khong.
    pub fn co_gom(self) -> bool {
        matches!(
            self,
            CheDoGiao::Gom5Phut | CheDoGiao::Gom15Phut | CheDoGiao::Gom1Gio
        )
    }
}

/// Cac kenh giao thong bao.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default)]
pub struct Kenh {
    /// Hien thi trong ung dung.
    pub trong_app: bool,
    /// Phat am thanh.
    pub am_thanh: bool,
    /// Rung manh hinh.
    pub rung: bool,
    /// Day thong bao qua web push.
    pub web_push: bool,
    /// Day thong bao qua mobile push (giai doan 3).
    pub mobile_push: bool,
}

/// Mot dong chinh sach doc tu database.
#[derive(Debug, Clone)]
pub struct ChinhSach {
    /// Pham vi cua chinh sach.
    pub pham_vi: PhamVi,
    /// Ma su kien, ví dụ `MANUAL_DATA_ARRIVED`.
    pub ma_su_kien: String,
    /// Chinh sach co bat khong.
    pub bat: bool,
    /// Che do giao.
    pub che_do: CheDoGiao,
    /// Cac kenh giao.
    pub kenh: Kenh,
    /// Tang duoc khoa de cap duoi khong doi duoc.
    pub khoa_cap_duoi: bool,
}

/// Chinh sach hieu luc cua mot nguoi dung cho mot ma su kien.
#[derive(Debug, Clone)]
pub struct ChinhSachHieuLuc {
    /// Che do giao cuoi cung.
    pub che_do: CheDoGiao,
    /// Cac kenh giao cuoi cung.
    pub kenh: Kenh,
    /// Tang nao da quyet dinh che do giao.
    pub tang_quyet_dinh: PhamVi,
    /// Co thong bao khong. Chinh sach tat o tang cao hon duoc bo qua.
    pub co_thong_bao: bool,
}

/// Che do giao mac dinh khi khong co chinh sach nao.
pub const CHE_DO_MAC_DINH: CheDoGiao = CheDoGiao::ThucThi;

/// Che do giao mac dinh cua tung loai su kien khi chua co cau hinh.
///
/// `LEAD_ASSIGNED_TO_ME` luon la `REALTIME` theo `yeucau.md` §8.2: sale can
/// goi ngay trong "5 phut vang", nen khong duoc gom.
fn che_do_mac_dinh_theo_su_kien(ma_su_kien: &str) -> CheDoGiao {
    match ma_su_kien {
        "LEAD_ASSIGNED_TO_ME" => CheDoGiao::ThucThi,
        _ => CHE_DO_MAC_DINH,
    }
}

/// Doi che do giao tu chuoi trong database sang enum.
fn parse_che_do(raw: &str) -> Result<CheDoGiao, Error> {
    CheDoGiao::parse(raw)
}

/// Doc cac kenh giao tu JSONB.
///
/// JSONB co the thieu truong, thieu thì mac dinh bat cho `trong_app` va `am_thanh`,
/// tat cho `web_push` va `mobile_push`.
fn parse_kenh(raw: &serde_json::Value) -> Kenh {
    Kenh {
        trong_app: bool_field(raw, "in_app", true),
        am_thanh: bool_field(raw, "sound", true),
        rung: bool_field(raw, "vibration", true),
        web_push: bool_field(raw, "web_push", false),
        mobile_push: bool_field(raw, "mobile_push", false),
    }
}

fn bool_field(raw: &serde_json::Value, ten: &str, mac_dinh: bool) -> bool {
    raw.get(ten)
        .and_then(serde_json::Value::as_bool)
        .unwrap_or(mac_dinh)
}

/// Mot dong chinh sach doc tu database, theo thu tu cot.
type DongChinhSach = (
    String,
    String,
    bool,
    String,
    serde_json::Value,
    bool,
    Option<i32>,
);

/// Doc tat ca chinh sach cua mot ma su kien cho mot nguoi dung.
///
/// Cac chinh sach duoc tra ve theo pham vi, de bo phan giai quyet dinh thu tu uu tien.
pub async fn doc_chinh_sach(
    db: &PgPool,
    ma_su_kien: &str,
    nguoi_dung_id: &str,
    duong_dan_to_chuc: &str,
) -> Result<Vec<ChinhSach>, Error> {
    let rows: Vec<DongChinhSach> = sqlx::query_as(
        r#"
        SELECT scope_type, event_code, is_enabled, delivery_mode, channels,
               lock_subordinate_override, nlevel(target_org_path)
        FROM notification_policies
        WHERE event_code = $1
          AND (
                scope_type = 'GLOBAL_ADMIN'
             OR (scope_type = 'ORG_NODE_ANCESTOR' AND target_org_path <@ $3::text::ltree)
             OR (scope_type = 'USER_PERSONAL' AND target_user_id = $2::uuid)
          )
        ORDER BY nlevel(target_org_path) DESC NULLS LAST, id
        "#,
    )
    .bind(ma_su_kien)
    .bind(nguoi_dung_id)
    .bind(duong_dan_to_chuc)
    .fetch_all(db)
    .await?;

    let mut ket_qua = Vec::with_capacity(rows.len());
    for (pham_vi_raw, ma, bat, che_do_raw, kenh_raw, khoa, _do_sau) in rows {
        ket_qua.push(ChinhSach {
            pham_vi: PhamVi::parse(&pham_vi_raw)?,
            ma_su_kien: ma,
            bat,
            che_do: parse_che_do(&che_do_raw)?,
            kenh: parse_kenh(&kenh_raw),
            khoa_cap_duoi: khoa,
        });
    }
    Ok(ket_qua)
}

/// Phan giai chinh sach hieu luc cho mot nguoi dung va mot ma su kien.
///
/// Thu tu uu tien theo `docs/05` §2.3:
/// 1. Doc chinh sach `GLOBAL_ADMIN`. Neu chinh sach nay khoa cap duoi thi ket thuc
///    ngay tai day, bo qua hoan toan hai tang con lai.
/// 2. Doc chinh sach `ORG_NODE_ANCESTOR`. Chinh sach gan nhat voi nguoi dung (do sau
///    duong dan ltree lon nhat) la chinh sach duoc uu tien. Neu no khoa cap duoi thi
///    ket thuc, bo qua chinh sach ca nhan.
/// 3. Doc chinh sach `USER_PERSONAL` va dung neu co.
///
/// Khi khong tang nao co quyet dinh, dung che do mac dinh cua loai su kien.
pub async fn phan_giai(
    db: &PgPool,
    ma_su_kien: &str,
    nguoi_dung_id: &str,
    duong_dan_to_chuc: &str,
) -> Result<ChinhSachHieuLuc, Error> {
    let tat_ca = doc_chinh_sach(db, ma_su_kien, nguoi_dung_id, duong_dan_to_chuc).await?;

    let chinh_sach_quan_ly = tat_ca.iter().find(|c| c.pham_vi == PhamVi::QuanLyToanCuc);
    let chinh_sach_toc = tat_ca.iter().find(|c| c.pham_vi == PhamVi::TocNgu);
    let chinh_sach_ca_nhan = tat_ca.iter().find(|c| c.pham_vi == PhamVi::CaNhan);

    // Tang 1: System Admin. Chinh sach bat tat (is_enabled = FALSE) van co hieu luc
    // o tang nay, va khoa cap duoi thi chan hoan toan tang 2 va 3.
    if let Some(c) = chinh_sach_quan_ly {
        if c.khoa_cap_duoi {
            return Ok(hieu_luc_from(c, PhamVi::QuanLyToanCuc));
        }
    }

    // Tang 2: cap tren. Chinh sach gan nhat da duoc sap xep san trong `doc_chinh_sach`.
    if let Some(c) = chinh_sach_toc {
        if c.khoa_cap_duoi {
            return Ok(ChinhSachHieuLuc {
                che_do: c.che_do,
                kenh: c.kenh,
                tang_quyet_dinh: PhamVi::TocNgu,
                co_thong_bao: c.bat,
            });
        }
    }

    // Tang 3: ca nhan. Co ca nhan thi ca nhan quyet dinh.
    if let Some(c) = chinh_sach_ca_nhan {
        return Ok(hieu_luc_from(c, PhamVi::CaNhan));
    }

    // Khong co chinh sach ca nhan: chinh sach cua cap tren van co hieu luc, vi cap
    // tren chi bi bo qua khi nguoi dung tu dat chinh sach khac.
    if let Some(c) = chinh_sach_toc {
        return Ok(hieu_luc_from(c, PhamVi::TocNgu));
    }

    // Khong co tang nao quyet dinh: dung che do mac dinh cua loai su kien.
    let che_do = che_do_mac_dinh_theo_su_kien(ma_su_kien);
    Ok(ChinhSachHieuLuc {
        che_do,
        kenh: Kenh {
            trong_app: true,
            am_thanh: true,
            rung: true,
            web_push: false,
            mobile_push: false,
        },
        tang_quyet_dinh: PhamVi::QuanLyToanCuc,
        co_thong_bao: che_do != CheDoGiao::Tat,
    })
}

/// Dung chinh sach hieu luc tu mot dong chinh sach da chon.
///
/// Su kien bat buoc khong bao gio duoc tat, va `LEAD_ASSIGNED_TO_ME` luon giao
/// tuc thoi va bat am thanh.
fn hieu_luc_from(c: &ChinhSach, tang: PhamVi) -> ChinhSachHieuLuc {
    let mut che_do = c.che_do;
    let mut kenh = c.kenh;
    let mut co_thong_bao = c.bat;

    if su_kien_bat_buoc(c.ma_su_kien.as_str()) {
        co_thong_bao = true;
        if che_do == CheDoGiao::Tat {
            che_do = CheDoGiao::ThucThi;
        }
        if c.ma_su_kien == "LEAD_ASSIGNED_TO_ME" {
            che_do = CheDoGiao::ThucThi;
            kenh.am_thanh = true;
            kenh.trong_app = true;
        }
    }
    if che_do == CheDoGiao::Tat {
        co_thong_bao = false;
    }

    ChinhSachHieuLuc {
        che_do,
        kenh,
        tang_quyet_dinh: tang,
        co_thong_bao,
    }
}

/// Cac ma su kien bat buoc khong duoc tat.
///
/// Theo `yeucau.md` §8.1 va §8.2: thong bao chot luong, canh bao SLA va
/// thu hoi kho deu la bat buoc. `LEAD_ASSIGNED_TO_ME` luon giao tuc thoi.
pub const SU_KIEN_BAT_BUOC: [&str; 4] = [
    "LEAD_ASSIGNED_TO_ME",
    "PAYROLL_LOCKED",
    "SLA_COMPLIANCE_ALERT",
    "LEAD_RECLAIMED_TO_POOL",
];

/// Kiem tra mot ma su kien co bat buoc khong.
pub fn su_kien_bat_buoc(ma_su_kien: &str) -> bool {
    SU_KIEN_BAT_BUOC.contains(&ma_su_kien)
}

/// Chi muc cua muc do lao, dung khi can tim nhanh cac su kien cho mot nguoi dung.
#[derive(Debug, Clone)]
pub struct SuKienChoGom {
    /// Id cua dong su kien trong `notification_events`.
    pub id: i64,
    /// Ma su kien.
    pub ma_su_kien: String,
    /// Nguoi nhan.
    pub nguoi_dung_id: String,
    /// Duong dan to chuc cua nguoi nhan.
    pub duong_dan_to_chuc: String,
    /// Thoi diem su kien xay ra.
    pub thoi_diem: DateTime<Utc>,
    /// Du lieu chi tiet cua su kien.
    pub du_lieu: serde_json::Value,
}

/// Doc cac su kien cho gom cua mot nguoi dung va mot ma su kien.
///
/// Su kien da duoc gom (`aggregated_into_notification_id` khac NULL) hoac da bi
/// bo qua (`discarded_at` khac NULL) thi khong duoc lay lai.
pub async fn doc_su_kien_cho_gom(
    db: &PgPool,
    nguoi_dung_id: &str,
    ma_su_kien: &str,
    tu_thoi_diem: DateTime<Utc>,
) -> Result<Vec<SuKienChoGom>, Error> {
    let rows: Vec<(
        i64,
        String,
        String,
        String,
        DateTime<Utc>,
        serde_json::Value,
    )> = sqlx::query_as(
        r#"
        SELECT id, event_code, user_id::text, COALESCE(org_path::text, ''),
               event_timestamp, event_data
        FROM notification_events
        WHERE user_id = $1::uuid
          AND event_code = $2
          AND aggregated_into_notification_id IS NULL
          AND discarded_at IS NULL
          AND event_timestamp >= $3
        ORDER BY event_timestamp, id
        "#,
    )
    .bind(nguoi_dung_id)
    .bind(ma_su_kien)
    .bind(tu_thoi_diem)
    .fetch_all(db)
    .await?;

    Ok(rows
        .into_iter()
        .map(
            |(id, ma, nguoi, duong_dan, thoi_diem, du_lieu)| SuKienChoGom {
                id,
                ma_su_kien: ma,
                nguoi_dung_id: nguoi,
                duong_dan_to_chuc: duong_dan,
                thoi_diem,
                du_lieu,
            },
        )
        .collect())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn pham_vi_doi_chiều_hai_chiều() {
        for pham_vi in [PhamVi::QuanLyToanCuc, PhamVi::TocNgu, PhamVi::CaNhan] {
            let chuoi = pham_vi.as_str();
            assert_eq!(PhamVi::parse(chuoi).unwrap_or(PhamVi::CaNhan), pham_vi);
        }
    }

    #[test]
    fn pham_vi_lai_bi_tu_choi() {
        assert!(PhamVi::parse("KHONG_CO").is_err());
    }

    #[test]
    fn che_do_giao_doi_chiều_hai_chiều() {
        for che_do in [
            CheDoGiao::ThucThi,
            CheDoGiao::Gom5Phut,
            CheDoGiao::Gom15Phut,
            CheDoGiao::Gom1Gio,
            CheDoGiao::Tat,
        ] {
            let chuoi = che_do.as_str();
            assert_eq!(CheDoGiao::parse(chuoi).unwrap_or(CheDoGiao::Tat), che_do);
        }
    }

    #[test]
    fn che_do_giao_lai_bi_tu_choi() {
        assert!(CheDoGiao::parse("DIGEST_30M").is_err());
    }

    #[test]
    fn cua_so_gom_dung_theo_che_do() {
        assert_eq!(CheDoGiao::ThucThi.cua_so_gom_giay(), None);
        assert_eq!(CheDoGiao::Tat.cua_so_gom_giay(), None);
        assert_eq!(CheDoGiao::Gom5Phut.cua_so_gom_giay(), Some(300));
        assert_eq!(CheDoGiao::Gom15Phut.cua_so_gom_giay(), Some(900));
        assert_eq!(CheDoGiao::Gom1Gio.cua_so_gom_giay(), Some(3600));
    }

    #[test]
    fn chi_che_do_gom_moi_co_gom() {
        assert!(!CheDoGiao::ThucThi.co_gom());
        assert!(!CheDoGiao::Tat.co_gom());
        assert!(CheDoGiao::Gom5Phut.co_gom());
        assert!(CheDoGiao::Gom15Phut.co_gom());
        assert!(CheDoGiao::Gom1Gio.co_gom());
    }

    #[test]
    fn lead_luon_giao_tuc_thi() {
        assert_eq!(
            che_do_mac_dinh_theo_su_kien("LEAD_ASSIGNED_TO_ME"),
            CheDoGiao::ThucThi
        );
    }

    #[test]
    fn kenh_mac_dinh_khi_thieu_truong() {
        let kenh = parse_kenh(&serde_json::json!({}));
        assert!(kenh.trong_app);
        assert!(kenh.am_thanh);
        assert!(!kenh.web_push);
        assert!(!kenh.mobile_push);
    }

    #[test]
    fn kenh_doc_dung_tu_json() {
        let kenh = parse_kenh(&serde_json::json!({
            "in_app": true, "sound": false, "vibration": true, "web_push": true
        }));
        assert!(kenh.trong_app);
        assert!(!kenh.am_thanh);
        assert!(kenh.rung);
        assert!(kenh.web_push);
    }
}
