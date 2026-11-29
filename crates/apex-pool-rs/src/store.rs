//! Truy cập dữ liệu kho số: cấu hình hạn mức nhận số, phạm vi kho và danh sách kho.
//!
//! Mọi truy vấn đều dùng `pool_org_path <@ $scope` để kiểm tra phạmvi ở tầng SQL, theo
//! `yeucau.md` §3.3.B.2. Không có bước "kiểm tra quyền rồi mới đọc" ở tầng ứng dụng,
//! vì giữa hai câu lệnh đó phạm vi kho có thể đã thay đổi.

use sqlx::PgPool;

use crate::{ChinhSachHanMuc, Error, NguoiGoi};

/// Cấu hình hạn mức nhận số của một người, đã áp dụng theo thứ tự ưu tiên.
///
/// Thứ tự áp dụng: `BY_USER` → `BY_TREE` → `BY_LEVEL` → `GLOBAL`. Chính sách cụ thể
/// hơn thì đè lên chính sách tổng quát.
pub async fn chinh_sach_han_muc(
    leads: &PgPool,
    nguoi: &NguoiGoi,
) -> Result<ChinhSachHanMuc, Error> {
    // Mỗi phạm vi được tra riêng vì `scope_ref` của GLOBAL là NULL, nên không thể
    // dùng một phép so sánh duy nhất cho cả bốn loại.
    let theo_nguoi = chinh_sach_theo(leads, nguoi.tree_id, "BY_USER", Some(&nguoi.user_id)).await?;
    let theo_cay = chinh_sach_theo(
        leads,
        nguoi.tree_id,
        "BY_TREE",
        Some(&nguoi.tree_id.to_string()),
    )
    .await?;
    let theo_cap = chinh_sach_theo(
        leads,
        nguoi.tree_id,
        "BY_LEVEL",
        Some(&nguoi.level.to_string()),
    )
    .await?;
    let toan_cuc = chinh_sach_theo(leads, nguoi.tree_id, "GLOBAL", None).await?;

    Ok(theo_nguoi
        .or(theo_cay)
        .or(theo_cap)
        .or(toan_cuc)
        .unwrap_or_default())
}

/// Đọc một chính sách hạn mức theo loại phạm vi và tham chiếu.
async fn chinh_sach_theo(
    leads: &PgPool,
    tree_id: i64,
    loai: &str,
    tham_chieu: Option<&str>,
) -> Result<Option<ChinhSachHanMuc>, Error> {
    // `cooldown_duration_seconds` là INT4 trong cơ sở dữ liệu nhưng được ép sang
    // BIGINT để đọc ra kiểu `i64` khớp với kiểu của `ChinhSachHanMuc`.
    let row: Option<(i32, i64, Option<i32>)> = sqlx::query_as(
        r#"
        SELECT max_claims_per_burst, cooldown_duration_seconds::bigint, max_active_leads_cap
        FROM pool_rate_limit_policies
        WHERE tree_id = $1 AND scope_type = $2 AND scope_ref IS NOT DISTINCT FROM $3
          AND is_active = TRUE
        LIMIT 1
        "#,
    )
    .bind(tree_id)
    .bind(loai)
    .bind(tham_chieu)
    .fetch_optional(leads)
    .await?;

    Ok(row.map(|(burst, cooldown, cap)| ChinhSachHanMuc {
        max_claims_per_burst: burst,
        cooldown_duration_seconds: cooldown,
        max_active_leads_cap: cap,
    }))
}

/// Phạm vi kho mà một người được phép xem, dạng đường dẫn ltree.
///
/// Mặc định nhân sự chỉ thấy kho của nhóm mình (`OWN_TEAM`). Cấp trên có thể mở
/// rộng lên `OWN_DEPT`, `OWN_BLOCK`, `OWN_TREE` hoặc `COMPANY_ROOT`.
///
/// Phạm vi có thể được cấp cho **người dùng** hoặc cho **nút tổ chức**. Khi cấp cho
/// nút tổ chức thì mọi người thuộc nút đó đều được hưởng phạm vi đó. Vì vậy truy vấn
/// phải gộp cả hai nguồn.
///
/// Trả `None` khi người dùng không được cấp phạm vi nào, tức là không được xem kho.
///
/// Khi có nhiều phạm vi, chọn phạmvi **hẹp nhất** (nhỏ nhất) để nguyên tắc đặt
/// quyền tối thiểu được tôn trọng: cấp `OWN_TREE` cho một người rồi cấp `OWN_TEAM`
/// cho người đó thì người đó chỉ được thấy kho nhóm của mình.
pub async fn pham_vi_kho(leads: &PgPool, nguoi: &NguoiGoi) -> Result<Option<String>, Error> {
    // Lấy các phạm vi cấp trực tiếp cho người dùng và các phạm vi cấp cho nút tổ
    // chức mà người đó đang thuộc.
    let hang: Vec<(String,)> = sqlx::query_as(
        r#"
        SELECT scope_level
        FROM pool_access_scopes
        WHERE tree_id = $1
          AND is_active = TRUE
          AND (
                (subject_type = 'USER'    AND subject_user_id = $2::uuid)
             OR (subject_type = 'ORG_NODE' AND subject_node_id = $3)
          )
        "#,
    )
    .bind(nguoi.tree_id)
    .bind(&nguoi.user_id)
    .bind(nguoi.org_node_id)
    .fetch_all(leads)
    .await?;

    if hang.is_empty() {
        return Ok(None);
    }

    // Đổi mỗi cấp bậc phạmvi thành đường dẫn ltree tương ứng.
    let duong_dan: Vec<String> = hang
        .iter()
        .filter_map(|(cap_bac,)| duong_dan_theo_cap_bac(cap_bac, &nguoi.org_path))
        .collect();

    if duong_dan.is_empty() {
        return Ok(None);
    }

    // Chọn đường dẫn **sâu nhất**, tức là phạm vi hẹp nhất. Các đường dẫn ứng viên đều
    // là tiền tố của cùng một `org_path` nên chúng xếp chồng lên nhau theo thứ tự:
    // đường dẫn càng sâu thì cây con bao phủ càng nhỏ.
    // Ví dụ `t1` (toàn cây) bao phủ nhiều hơn `t1.d2.b3.p4.g5` (chỉ nhóm).
    let hep_nhat = duong_dan
        .iter()
        .max_by_key(|d| d.split('.').count())
        .cloned()
        .unwrap_or_default();

    Ok(Some(hep_nhat))
}

/// Đổi cấp bậc phạm vi kho thành đường dẫn ltree.
fn duong_dan_theo_cap_bac(cap_bac: &str, org_path: &str) -> Option<String> {
    match cap_bac {
        "OWN_TEAM" => Some(org_path.to_owned()),
        "OWN_DEPT" => Some(cha_cua(org_path)),
        "OWN_BLOCK" => Some(cha_cha_cua(org_path)),
        "OWN_TREE" | "COMPANY_ROOT" => Some(goc_cay(org_path)),
        _ => None,
    }
}

/// Nút cha của một đường dẫn ltree. Đường dẫn một đoạn thì không có cha.
fn cha_cua(path: &str) -> String {
    match path.rsplit_once('.') {
        Some((cha, _)) => cha.to_owned(),
        None => path.to_owned(),
    }
}

/// Nút ông của một đường dẫn ltree.
fn cha_cha_cua(path: &str) -> String {
    cha_cua(&cha_cua(path))
}

/// Gốc cây của một đường dẫn ltree, tức đoạn đầu tiên.
fn goc_cay(path: &str) -> String {
    path.split('.').next().unwrap_or(path).to_owned()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn cha_cua_du_dung_so_don() {
        assert_eq!(cha_cua("t1.d2.b3.p4.g5"), "t1.d2.b3.p4");
        assert_eq!(cha_cua("t1"), "t1");
    }

    #[test]
    fn cha_cha_cua_du_dung_so_don() {
        assert_eq!(cha_cha_cua("t1.d2.b3.p4.g5"), "t1.d2.b3");
        assert_eq!(cha_cha_cua("t1.d2"), "t1");
    }

    #[test]
    fn goc_cay_lay_doan_dau() {
        assert_eq!(goc_cay("t1.d2.b3.p4.g5"), "t1");
        assert_eq!(goc_cay("t1"), "t1");
    }

    #[test]
    fn duong_dan_theo_cap_bac_dung_tung_cap() {
        let path = "t1.d2.b3.p4.g5";
        assert_eq!(
            duong_dan_theo_cap_bac("OWN_TEAM", path),
            Some("t1.d2.b3.p4.g5".to_owned())
        );
        assert_eq!(
            duong_dan_theo_cap_bac("OWN_DEPT", path),
            Some("t1.d2.b3.p4".to_owned())
        );
        assert_eq!(
            duong_dan_theo_cap_bac("OWN_BLOCK", path),
            Some("t1.d2.b3".to_owned())
        );
        assert_eq!(
            duong_dan_theo_cap_bac("OWN_TREE", path),
            Some("t1".to_owned())
        );
        assert_eq!(
            duong_dan_theo_cap_bac("COMPANY_ROOT", path),
            Some("t1".to_owned())
        );
        assert_eq!(duong_dan_theo_cap_bac("KHONG_CO", path), None);
    }
}
