//! Lenh chay trung tam thong bao: consumer Kafka ghi su kien vao bang dem va
//! bo gom tin chong bao thong bao.
//!
//! Cau hinh lay tu bien moi truong:
//! - `NOTIFY_DATABASE_URL`: DB chua bang thong bao.
//! - `NOTIFY_KAFKA_BROKERS`: broker Kafka, cach nhau bang dau phay.
//! - `NOTIFY_KAFKA_GROUP`: nhom consumer. Mac dinh `apex-notify`.
//! - `NOTIFY_SCAN_INTERVAL_MS`: chu ky quet bo gom. Mac dinh 60000 (mot phut).

use std::process::ExitCode;
use std::time::Duration;

use apex_notify_rs::consumer::CauHinh;
use apex_notify_rs::gom_tin;
use sqlx::PgPool;

#[tokio::main]
async fn main() -> ExitCode {
    if let Err(err) = chay().await {
        eprintln!("trung tam thong bao dung loi: {err}");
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

    let db_url = env_bat_buoc("NOTIFY_DATABASE_URL")?;
    let brokers = env_bat_buoc("NOTIFY_KAFKA_BROKERS")?
        .split(',')
        .map(|s| s.trim().to_owned())
        .filter(|s| !s.is_empty())
        .collect::<Vec<String>>();
    if brokers.is_empty() {
        return Err("NOTIFY_KAFKA_BROKERS khong co broker nao hop le".into());
    }

    let db = PgPool::connect(&db_url).await?;

    let chu_ky = match std::env::var("NOTIFY_SCAN_INTERVAL_MS") {
        Ok(raw) => {
            let ms = raw
                .trim()
                .parse::<u64>()
                .map_err(|_| "NOTIFY_SCAN_INTERVAL_MS phai la so nguyen duong")?;
            Duration::from_millis(ms)
        }
        Err(_) => Duration::from_secs(60),
    };

    let cfg = CauHinh {
        brokers,
        nhom: std::env::var("NOTIFY_KAFKA_GROUP")
            .unwrap_or_else(|_| apex_notify_rs::consumer::NHOM_CONSUMER.to_owned()),
        so_phan_vung: 3,
    };

    tracing::info!(
        nhom = %cfg.nhom,
        chu_ky_ms = chu_ky.as_millis() as u64,
        "trung tam thong bao bat dau chay"
    );

    // Vong lap quet bo gom chay song song voi consumer.
    let db_quet = db.clone();
    let quet = tokio::spawn(async move {
        let mut tick = tokio::time::interval(chu_ky);
        tick.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Delay);
        loop {
            tick.tick().await;
            let bay = chrono::Utc::now();
            match gom_tin::quet_mot_vong(&db_quet, bay).await {
                Ok(tom_tat) if tom_tat.so_nhom > 0 => {
                    tracing::info!(
                        so_nhom = tom_tat.so_nhom,
                        so_thong_bao = tom_tat.so_thong_bao,
                        so_bi_bo_qua = tom_tat.so_bi_bo_qua,
                        "da gom thong bao"
                    );
                }
                Ok(_) => {}
                Err(err) => {
                    tracing::error!("quet gom thong bao loi: {err}");
                }
            }
        }
    });

    let ket_qua = apex_notify_rs::consumer::chay(&cfg, &db).await;
    quet.abort();
    ket_qua?;
    Ok(())
}

fn env_bat_buoc(ten: &str) -> Result<String, Box<dyn std::error::Error>> {
    let gia_tri = std::env::var(ten).unwrap_or_default();
    if gia_tri.trim().is_empty() {
        return Err(format!("thieu bien moi truong {ten}").into());
    }
    Ok(gia_tri.trim().to_owned())
}
