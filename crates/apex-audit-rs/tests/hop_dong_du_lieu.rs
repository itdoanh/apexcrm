//! Kiểm thử hợp đồng dữ liệu giữa Go (producer) và Rust (consumer).
//!
//! Fixture dùng chung nằm ở
//! `services/leads/internal/audit/testdata/event_contract.json`. Cùng một file
//! đó được đọc bởi:
//!
//! - `services/leads/internal/audit/audit_test.go` — kiểm tra phong bì Go sinh
//!   ra khớp fixture.
//! - `crates/apex-audit-rs/tests/hop_dong_du_lieu.rs` — kiểm tra crate Rust
//!   giải mã được fixture đó và ánh xạ đúng sang dòng ClickHouse.
//!
//! Nhờ vậy một thay đổi định dạng ở một bên mà quên bên kia sẽ làm hỏng cả
//! hai bộ kiểm thử, thay vì làm hỏng im lặng đường ống nhật ký.

use apex_audit_rs::batch::DongAuditLog;
use apex_audit_rs::event::SuKienKiemToan;

/// Đường dẫn tới fixture dùng chung, tính từ thư mục crate.
const DUONG_DAN_FIXTURE: &str = "../../services/leads/internal/audit/testdata/event_contract.json";

/// Đọc fixture hợp đồng dữ liệu dùng chung.
fn doc_fixture() -> Vec<u8> {
    std::fs::read(DUONG_DAN_FIXTURE)
        .unwrap_or_else(|e| panic!("đọc fixture hợp đồng {DUONG_DAN_FIXTURE}: {e}"))
}

#[test]
fn fixture_dung_chung_duoc_giai_ma_thanh_cong() {
    let su_kien = SuKienKiemToan::giai_ma(&doc_fixture()).expect("giải mã fixture được");

    assert_eq!(su_kien.event_type, "crm.leads.status_changed");
    assert_eq!(su_kien.tree_id, 42);
    assert_eq!(su_kien.actor_type, "BUSINESS_USER");
    assert_eq!(su_kien.actor_email, "sale@example.vn");
    assert_eq!(su_kien.actor_org_path, "t1.d2.b3.p4.g5");
    assert_eq!(su_kien.action, "DOI_TRANG_THAI");
    assert_eq!(su_kien.resource_type, "LEAD");
    assert!(su_kien.uuid().is_ok(), "event_id phải là UUID hợp lệ");
}

#[test]
fn trang_thai_fixture_gi_a_nguyen_khi_chuyen_dong() {
    let su_kien = SuKienKiemToan::giai_ma(&doc_fixture()).expect("giải mã fixture được");
    let dong = DongAuditLog::tu_su_kien(&su_kien).expect("chuyển đổi được");

    // Trạng thái trước/sau phải là object JSON, không phải chuỗi rỗng.
    let before: serde_json::Value =
        serde_json::from_str(&dong.before_json).expect("before_json là JSON hợp lệ");
    let after: serde_json::Value =
        serde_json::from_str(&dong.after_json).expect("after_json là JSON hợp lệ");

    assert_eq!(before["status"], serde_json::json!("MOI_TIEP_NHAN"));
    assert_eq!(before["status_version"], serde_json::json!(1));
    assert_eq!(after["status"], serde_json::json!("DANG_LIEN_HE"));
    assert_eq!(after["status_version"], serde_json::json!(2));

    assert_eq!(
        dong.changed_fields,
        vec!["status".to_owned(), "status_version".to_owned()]
    );
}
