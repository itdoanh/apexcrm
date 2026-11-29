//! Lệnh chạy consumer kiểm toán: nghe `crm.audit.events` rồi gom lô ghi vào ClickHouse.
//!
//! Cấu hình lấy từ biến môi trường:
//! - `AUDIT_CLICKHOUSE_URL`: địa chỉ ClickHouse, ví dụ `http://127.0.0.1:58123`.
//! - `AUDIT_CLICKHOUSE_USER`: tài khoản ghi, mặc định `apex_audit_writer`.
//! - `AUDIT_CLICKHOUSE_PASSWORD`: mật khẩu của tài khoản ghi.
//! - `AUDIT_CLICKHOUSE_DATABASE`: database chứa bảng, mặc định `audit`.
//! - `AUDIT_KAFKA_BROKERS`: broker Kafka, cách nhau bằng dấu phẩy.
//! - `AUDIT_KAFKA_GROUP`: nhóm consumer. Mặc định `apex-audit`.
//! - `AUDIT_TOPIC`: topic kiểm toán. Mặc định `crm.audit.events`.
//! - `AUDIT_BATCH_SIZE`: số dòng tối đa trong một lô. Mặc định 500.
//! - `AUDIT_FLUSH_INTERVAL_MS`: thời gian chờ tối đa trước khi ghi lô. Mặc định 2000.

use std::process::ExitCode;
use std::time::Duration;

use apex_audit_rs::batch::ClickHouseWriter;
use apex_audit_rs::consumer::{CauHinh, NHOM_CONSUMER, TOPIC_KIEM_TOAN, chay};

#[tokio::main]
async fn main() -> ExitCode {
    if let Err(err) = chay_lien_tuc().await {
        eprintln!("consumer kiểm toán dừng lỗi: {err}");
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

    let brokers = env_bat_buoc("AUDIT_KAFKA_BROKERS")?
        .split(',')
        .map(|s| s.trim().to_owned())
        .filter(|s| !s.is_empty())
        .collect::<Vec<String>>();
    if brokers.is_empty() {
        return Err("AUDIT_KAFKA_BROKERS không có broker nào hợp lệ".into());
    }

    let mut cfg = CauHinh::mac_dinh(brokers);
    cfg.nhom = env_mac_dinh("AUDIT_KAFKA_GROUP", NHOM_CONSUMER);
    cfg.topic = env_mac_dinh("AUDIT_TOPIC", TOPIC_KIEM_TOAN);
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
    if let Ok(raw) = std::env::var("AUDIT_FLUSH_INTERVAL_MS") {
        let ms: u64 = raw
            .trim()
            .parse()
            .map_err(|_| "AUDIT_FLUSH_INTERVAL_MS phải là số nguyên dương")?;
        cfg.thoi_gian_cho = Duration::from_millis(ms);
    }

    let writer = ClickHouseWriter::new(&url, &user, &password, &database)?;
    writer.kiem_tra().await?;
    tracing::info!(
        clickhouse = %url,
        database = %database,
        nhom = %cfg.nhom,
        topic = %cfg.topic,
        "consumer kiểm toán đã sẵn sàng"
    );

    chay(&cfg, &writer).await?;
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
