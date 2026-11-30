//! Lệnh chạy động cơ SLA: worker quét hàng đợi trễ và consumer Kafka hẹn giờ.
//!
//! Cấu hình lấy từ biến môi trường:
//! - `SLA_DATABASE_URL`: DB chứa bảng `leads`, `status_sla_rules` và `sla_trigger_log`.
//! - `SLA_VALKEY_URL`: Valkey lưu hàng đợi trễ `sla:queue`.
//! - `SLA_KAFKA_BROKERS`: broker Kafka, cách nhau bằng dấu phẩy.
//! - `SLA_KAFKA_GROUP`: nhóm consumer. Mặc định `apex-sla`.
//! - `SLA_TOPIC`: topic vòng đời lead. Mặc định `crm.leads.lifecycle`.
//! - `SLA_SCAN_INTERVAL_MS`: chu kỳ quét hàng đợi. Mặc định 100 ms.

use std::process::ExitCode;
use std::time::Duration;

use apex_sla_rs::consumer::{CauHinh, NHOM_CONSUMER, TOPIC_VONG_DOI};
use apex_sla_rs::worker::Worker;
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

#[tokio::main]
async fn main() -> ExitCode {
    if let Err(err) = chay().await {
        eprintln!("động cơ SLA dừng lỗi: {err}");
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

    let db_url = env_bat_buoc("SLA_DATABASE_URL")?;
    let valkey_url = env_bat_buoc("SLA_VALKEY_URL")?;
    let brokers = env_bat_buoc("SLA_KAFKA_BROKERS")?
        .split(',')
        .map(|s| s.trim().to_owned())
        .filter(|s| !s.is_empty())
        .collect::<Vec<String>>();
    if brokers.is_empty() {
        return Err("SLA_KAFKA_BROKERS không có broker nào hợp lệ".into());
    }

    let leads = PgPool::connect(&db_url).await?;
    let valkey_client = redis::Client::open(valkey_url)?;
    let mut valkey: MultiplexedConnection =
        valkey_client.get_multiplexed_async_connection().await?;

    let cfg = CauHinh {
        brokers,
        nhom: std::env::var("SLA_KAFKA_GROUP").unwrap_or_else(|_| NHOM_CONSUMER.to_owned()),
        topic: std::env::var("SLA_TOPIC").unwrap_or_else(|_| TOPIC_VONG_DOI.to_owned()),
        so_phan_vung: 3,
    };

    // Khóa hàng đợi hẹn giờ. Mặc định là `sla:queue`; đặt `SLA_QUEUE_KEY` để mỗi
    // môi trường có hàng đợi riêng (ví dụ kiểm thử chạy song song với dev).
    let khoa = apex_sla_rs::queue::khoa_hang_doi();

    let mut worker = Worker::new(leads.clone());
    if let Ok(raw) = std::env::var("SLA_SCAN_INTERVAL_MS") {
        let ms: u64 = raw
            .trim()
            .parse()
            .map_err(|_| "SLA_SCAN_INTERVAL_MS phải là số nguyên dương")?;
        worker.chu_ky = Duration::from_millis(ms);
    }

    tracing::info!(
        nhom = %cfg.nhom,
        topic = %cfg.topic,
        khoa_hang_doi = %khoa,
        chu_ky_ms = worker.chu_ky.as_millis() as u64,
        "động cơ SLA bắt đầu chạy"
    );

    // Hai vòng lặp chạy song song: consumer hẹn giờ, worker chạy hành động.
    // Chúng dùng hai kết nối Valkey riêng vì `MultiplexedConnection` không an toàn
    // khi dùng chung cho nhiều tác vụ đồng thời.
    let mut valkey_worker: MultiplexedConnection =
        valkey_client.get_multiplexed_async_connection().await?;

    let nhat_ky = {
        let worker = Worker {
            leads: leads.clone(),
            chu_ky: worker.chu_ky,
            toi_da_mot_luot: worker.toi_da_mot_luot,
            khoa_hang_doi: khoa.clone(),
        };
        tokio::spawn(async move {
            let mut tick = tokio::time::interval(worker.chu_ky);
            tick.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);
            loop {
                tick.tick().await;
                let bay = chrono::Utc::now();
                match worker.quet_mot_luot(&mut valkey_worker, bay).await {
                    Ok(tom_tat) if tom_tat.da_chay > 0 => {
                        tracing::info!(
                            da_chay = tom_tat.da_chay,
                            bo_qua_luat = tom_tat.bo_qua_luat,
                            bo_qua_doi_trang_thai = tom_tat.bo_qua_doi_trang_thai,
                            "đã xử lý hẹn giờ SLA đến hạn"
                        );
                    }
                    Ok(_) => {}
                    Err(err) => {
                        tracing::error!("quét hàng đợi SLA lỗi: {err}");
                    }
                }
            }
        })
    };

    let ket_qua = apex_sla_rs::consumer::chay(&cfg, &leads, &mut valkey, &khoa).await;
    nhat_ky.abort();
    ket_qua?;
    Ok(())
}

fn env_bat_buoc(ten: &str) -> Result<String, Box<dyn std::error::Error>> {
    let gia_tri = std::env::var(ten).unwrap_or_default();
    if gia_tri.trim().is_empty() {
        return Err(format!("thiếu biến môi trường {ten}").into());
    }
    Ok(gia_tri.trim().to_owned())
}
