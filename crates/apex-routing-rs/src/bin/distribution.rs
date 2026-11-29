//! Lệnh chạy động cơ phân bổ lead: consumer Kafka nghe `crm.leads.lead_created`
//! rồi giao lead cho quản lý trực tiếp của nút đích.
//!
//! Cấu hình lấy từ biến môi trường:
//! - `DISTRIBUTION_IAM_DATABASE_URL`: DB IAM (chứa cây tổ chức và chính sách phân bổ).
//! - `DISTRIBUTION_LEADS_DATABASE_URL`: DB Lead (chứa lead, nhật ký và outbox).
//! - `DISTRIBUTION_VALKEY_URL`: Valkey lưu trạng thái SWRR.
//! - `DISTRIBUTION_KAFKA_BROKERS`: broker Kafka, cách nhau bằng dấu phẩy.
//! - `DISTRIBUTION_KAFKA_GROUP`: nhóm consumer. Mặc định `apex-distribution`.
//! - `DISTRIBUTION_TOPIC`: topic vòng đời lead. Mặc định `crm.leads.lifecycle`.

use std::process::ExitCode;

use apex_routing_rs::consumer::{CauHinh, NHOM_CONSUMER, TOPIC_VONG_DOI};
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

#[tokio::main]
async fn main() -> ExitCode {
    if let Err(err) = chay().await {
        eprintln!("động cơ phân bổ dừng lỗi: {err}");
        return ExitCode::FAILURE;
    }
    ExitCode::SUCCESS
}

async fn chay() -> Result<(), Box<dyn std::error::Error>> {
    tracing_subscriber::fmt()
        .with_env_filter(
            tracing_subscriber::EnvFilter::try_from_default_env()
                .unwrap_or_else(|_| tracing_subscriber::EnvFilter::new("info")),
        )
        .init();

    let iam_url = env_bat_buoc("DISTRIBUTION_IAM_DATABASE_URL")?;
    let leads_url = env_bat_buoc("DISTRIBUTION_LEADS_DATABASE_URL")?;
    let valkey_url = env_bat_buoc("DISTRIBUTION_VALKEY_URL")?;
    let brokers = env_bat_buoc("DISTRIBUTION_KAFKA_BROKERS")?
        .split(',')
        .map(|s| s.trim().to_owned())
        .filter(|s| !s.is_empty())
        .collect::<Vec<String>>();
    if brokers.is_empty() {
        return Err("DISTRIBUTION_KAFKA_BROKERS không có broker nào hợp lệ".into());
    }

    let iam = PgPool::connect(&iam_url).await?;
    let leads = PgPool::connect(&leads_url).await?;
    let valkey_client = redis::Client::open(valkey_url)?;
    let mut valkey: MultiplexedConnection =
        valkey_client.get_multiplexed_async_connection().await?;

    let cfg = CauHinh {
        brokers,
        nhom: std::env::var("DISTRIBUTION_KAFKA_GROUP")
            .unwrap_or_else(|_| NHOM_CONSUMER.to_owned()),
        topic: std::env::var("DISTRIBUTION_TOPIC").unwrap_or_else(|_| TOPIC_VONG_DOI.to_owned()),
        so_phan_vung: 3,
    };

    tracing::info!(
        nhom = %cfg.nhom,
        topic = %cfg.topic,
        "động cơ phân bổ bắt đầu chạy"
    );
    apex_routing_rs::consumer::chay(&cfg, &iam, &leads, &mut valkey).await?;
    Ok(())
}

fn env_bat_buoc(ten: &str) -> Result<String, Box<dyn std::error::Error>> {
    let gia_tri = std::env::var(ten).unwrap_or_default();
    if gia_tri.trim().is_empty() {
        return Err(format!("thiếu biến môi trường {ten}").into());
    }
    Ok(gia_tri.trim().to_owned())
}
