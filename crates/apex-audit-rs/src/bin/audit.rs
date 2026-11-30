//! Lệnh chạy đường ống nhật ký kiểm toán: đọc thẳng outbox PostgreSQL rồi gom
//! lô ghi vào ClickHouse.
//!
//! Cấu hình lấy từ biến môi trường:
//! - `AUDIT_DATABASE_URL`: chuỗi kết nối PostgreSQL chứa bảng `outbox_audit_events`.
//! - `AUDIT_CLICKHOUSE_URL`: địa chỉ ClickHouse, ví dụ `http://127.0.0.1:58123`.
//! - `AUDIT_CLICKHOUSE_USER`: tài khoản ghi, mặc định `apex_audit_writer`.
//! - `AUDIT_CLICKHOUSE_PASSWORD`: mật khẩu của tài khoản ghi.
//! - `AUDIT_CLICKHOUSE_DATABASE`: database chứa bảng, mặc định `audit`.
//! - `AUDIT_BATCH_SIZE`: số dòng tối đa trong một lô. Mặc định 500.
//! - `AUDIT_POLL_INTERVAL_MS`: chu kỳ quét outbox. Mặc định 1000.
//!
//! Không còn biến `AUDIT_KAFKA_BROKERS`: đường ống đọc thẳng PostgreSQL nên
//! không có chặng trung gian qua broker. Xem `docs/11-audit-pipeline.md`.

use std::process::ExitCode;
use std::time::Duration;

use apex_audit_rs::batch::ClickHouseWriter;
use apex_audit_rs::outbox::{BoDocOutbox, CauHinh, ket_noi_pool};

#[tokio::main]
async fn main() -> ExitCode {
    if let Err(err) = chay_lien_tuc().await {
        eprintln!("đường ống nhật ký kiểm toán dừng lỗi: {err}");
        return ExitCode::FAILURE;
    }
    ExitCode::SUCCESS
}

async fn chay_lien_tuc() -> Result<(), Box<dyn std::error::Error>> {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::try_from_default_env()
                .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info")),
        )
        .init();

    let url = env_bat_buoc("AUDIT_CLICKHOUSE_URL")?;
    let user = env_mac_dinh("AUDIT_CLICKHOUSE_USER", "apex_audit_writer");
    let password = env_bat_buoc("AUDIT_CLICKHOUSE_PASSWORD")?;
    let database = env_mac_dinh("AUDIT_CLICKHOUSE_DATABASE", "audit");

    let db_url = env_bat_buoc("AUDIT_DATABASE_URL")?;
    let pool = ket_noi_pool(&db_url)
        .await
        .map_err(|err| format!("kết nối PostgreSQL outbox kiểm toán: {err}"))?;

    let mut cfg = CauHinh::default();
    if let Ok(raw) = std::env::var("AUDIT_BATCH_SIZE") {
        let n: usize = raw
            .trim()
            .parse()
            .map_err(|_| "AUDIT_BATCH_SIZE phải là số nguyên dương")?;
        if n == 0 {
            return Err("AUDIT_BATCH_SIZE phải lớn hơn 0".into());
        }
        cfg.kich_thuoc_lo = n;
    }
    if let Ok(raw) = std::env::var("AUDIT_POLL_INTERVAL_MS") {
        let ms: u64 = raw
            .trim()
            .parse()
            .map_err(|_| "AUDIT_POLL_INTERVAL_MS phải là số nguyên dương")?;
        if ms == 0 {
            return Err("AUDIT_POLL_INTERVAL_MS phải lớn hơn 0".into());
        }
        cfg.chu_ky_quet = Duration::from_millis(ms);
    }

    let writer = ClickHouseWriter::new(&url, &user, &password, &database)?;
    writer.kiem_tra().await?;
    let bo_doc = BoDocOutbox::moi(pool, cfg);
    tracing::info!(
        clickhouse = %url,
        database = %database,
        kich_thuoc_lo = bo_doc.cau_hinh().kich_thuoc_lo,
        chu_ky_quet_ms = bo_doc.cau_hinh().chu_ky_quet.as_millis(),
        "đường ống nhật ký kiểm toán đã sẵn sàng"
    );

    bo_doc.chay(&writer).await?;
    Ok(())
}

fn env_bat_buoc(ten: &str) -> Result<String, Box<dyn std::error::Error>> {
    let gia_tri = std::env::var(ten).unwrap_or_default();
    if gia_tri.trim().is_empty() {
        return Err(format!("thiếu biến môi trường {ten}").into());
    }
    Ok(gia_tri.trim().to_owned())
}

fn env_mac_dinh(ten: &str, mac_dinh: &str) -> String {
    let gia_tri = std::env::var(ten).unwrap_or_default();
    if gia_tri.trim().is_empty() {
        mac_dinh.to_owned()
    } else {
        gia_tri.trim().to_owned()
    }
}
