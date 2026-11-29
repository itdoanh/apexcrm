//! Danh sách kho số: keyset pagination và DTO che số điện thoại.
//!
//! Câu truy vấn **không hề** chọn `phone_encrypted` hay `phone_hash`. Đây là yêu cầu
//! zero-leakage của `yeucau.md` §3.3.B.1: dù soi DevTools, Postman hay Burp Suite thì
//! cũng không thấy số điện thoại thật khi chưa bấm nhận số.

use chrono::{DateTime, Utc};
use serde::{Deserialize, Serialize};
use sqlx::PgPool;

use crate::Error;

/// Con trỏ phân trang keyset của danh sách kho số.
///
/// Con trỏ gồm ba trường vì thứ tự sắp xếp là
/// `pool_priority_rank DESC, entered_pool_at ASC, id ASC`.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ConTroKho {
    pub pool_priority_rank: i16,
    pub entered_pool_at: DateTime<Utc>,
    pub id: String,
}

/// Một mục trong kho số, dạng tóm tắt đã che số điện thoại.
///
/// Cấu trúc này là DTO đầu ra của API kho số. Nó cố ý **không** có trường nào chứa
/// số điện thoại thật, mật điểm ẩn hay email.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct TongQuanKhoSo {
    pub pool_item_id: String,
    /// Số điện thoại đã che, ví dụ `098****412` hoặc `*****`.
    pub phone_masked: String,
    pub alias_name: String,
    pub source_id: Option<i64>,
    pub source_code: String,
    pub status: String,
    pub returned_count: i32,
    pub entered_pool_at: Option<DateTime<Utc>>,
    pub tree_id: i64,
}

/// Một trang kho số.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct TrangKhoSo {
    pub muc: Vec<TongQuanKhoSo>,
    /// Con trỏ của trang tiếp theo. `None` khi đã tới cuối danh sách.
    pub con_tro_tiep: Option<ConTroKho>,
}

/// Một dòng thô đọc từ bảng `leads`.
type HangKho = (
    String,                // id
    String,                // phone_masked
    String,                // alias_name
    Option<i64>,           // source_id
    String,                // source_code
    String,                // status
    i32,                   // returned_count
    Option<DateTime<Utc>>, // entered_pool_at
    i64,                   // tree_id
    i16,                   // pool_priority_rank
);

/// Lấy một trang kho số theo phạm vi đã được cấp quyền.
///
/// `pham_vi` là đường dẫn ltree. Câu truy vấn dùng toán tử `<@` của ltree, nên kho
/// cấp Phòng thấy được cả kho của các Nhóm con.
pub async fn liet_ke(
    leads: &PgPool,
    pham_vi: &str,
    con_tro: Option<&ConTroKho>,
    so_muc_toi_da: i64,
) -> Result<TrangKhoSo, Error> {
    // Lấy thêm một dòng để biết đã tới cuối danh sách hay chưa.
    let gioi_han = so_muc_toi_da + 1;

    let hang: Vec<HangKho> = match con_tro {
        Some(c) => {
            // Điều kiện keyset so sánh từng cặp theo đúng hướng sắp xếp: ưu tiên giảm dần,
            // rồi tăng dần. Không dùng so sánh bộ ba `(a,b,c) > (x,y,z)` vì hướng sắp xếp
            // không đồng nhất, sẽ bỏ sót hoặc lặp dòng.
            sqlx::query_as::<_, HangKho>(
                r#"
                SELECT l.id::text, l.phone_masked, l.alias_name, l.source_id,
                       l.source_code, l.status, l.returned_count, l.entered_pool_at,
                       l.tree_id, l.pool_priority_rank
                FROM leads l
                WHERE l.is_in_pool = TRUE
                  AND l.is_converted_customer = FALSE
                  AND l.pool_org_path <@ $1::text::ltree
                  AND (
                        l.pool_priority_rank < $2::smallint
                     OR (l.pool_priority_rank = $2::smallint AND l.entered_pool_at > $3::timestamptz)
                     OR (l.pool_priority_rank = $2::smallint AND l.entered_pool_at = $3::timestamptz AND l.id > $4::uuid)
                  )
                ORDER BY l.pool_priority_rank DESC, l.entered_pool_at ASC, l.id ASC
                LIMIT $5
                "#,
            )
            .bind(pham_vi)
            .bind(c.pool_priority_rank)
            .bind(c.entered_pool_at)
            .bind(&c.id)
            .bind(gioi_han)
            .fetch_all(leads)
            .await?
        }
        None => {
            sqlx::query_as::<_, HangKho>(
                r#"
                SELECT l.id::text, l.phone_masked, l.alias_name, l.source_id,
                       l.source_code, l.status, l.returned_count, l.entered_pool_at,
                       l.tree_id, l.pool_priority_rank
                FROM leads l
                WHERE l.is_in_pool = TRUE
                  AND l.is_converted_customer = FALSE
                  AND l.pool_org_path <@ $1::text::ltree
                ORDER BY l.pool_priority_rank DESC, l.entered_pool_at ASC, l.id ASC
                LIMIT $2
                "#,
            )
            .bind(pham_vi)
            .bind(gioi_han)
            .fetch_all(leads)
            .await?
        }
    };

    // Con trỏ phải trỏ tới mục cuối cùng **của trang đang trả về**, không phải mục
    // thừa dùng để dò trang kế tiếp. Nếu lấy mục thừa thì mục đó bị bỏ sót khi
    // duyệt tiếp, và danh sách thiếu một dòng.
    let con_tro_tiep = if so_muc_toi_da > 0 && hang.len() > so_muc_toi_da as usize {
        hang.get(so_muc_toi_da as usize - 1).and_then(|h| {
            let entered = h.7?;
            Some(ConTroKho {
                pool_priority_rank: h.9,
                entered_pool_at: entered,
                id: h.0.clone(),
            })
        })
    } else {
        None
    };

    let muc = hang
        .into_iter()
        .take(so_muc_toi_da as usize)
        .map(|h| TongQuanKhoSo {
            pool_item_id: h.0,
            phone_masked: h.1,
            alias_name: h.2,
            source_id: h.3,
            source_code: h.4,
            status: h.5,
            returned_count: h.6,
            entered_pool_at: h.7,
            tree_id: h.8,
        })
        .collect();

    Ok(TrangKhoSo { muc, con_tro_tiep })
}

/// Đếm số lead đang chăm sóc của một người, dùng cho trần chăm sóc.
pub async fn dem_lead_dang_cham_soc(leads: &PgPool, nguoi: &crate::NguoiGoi) -> Result<i64, Error> {
    let so: i64 = sqlx::query_scalar(
        "SELECT count(*) FROM leads WHERE owner_user_id = $1::uuid AND is_in_pool = FALSE",
    )
    .bind(&nguoi.user_id)
    .fetch_one(leads)
    .await?;
    Ok(so)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn dto_tom_tat_khong_chua_truong_so_dien_thoai_that() {
        let muc = TongQuanKhoSo {
            pool_item_id: "a".to_owned(),
            phone_masked: "*****".to_owned(),
            alias_name: String::new(),
            source_id: None,
            source_code: "WEBHOOK".to_owned(),
            status: "DANG_CHAM_SOC".to_owned(),
            returned_count: 0,
            entered_pool_at: None,
            tree_id: 1,
        };
        let ket_qua = serde_json::to_string(&muc);
        assert!(ket_qua.is_ok(), "DTO phải mã hóa được sang JSON");
        let json = ket_qua.unwrap_or_default();
        assert!(json.contains("phone_masked"));
        assert!(!json.contains("phone_encrypted"));
        assert!(!json.contains("phone_hash"));
        assert!(!json.contains("hidden_score"));
    }
}
