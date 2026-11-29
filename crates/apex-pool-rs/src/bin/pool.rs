//! Lệnh chạy động cơ kho số: máy chủ gRPC phục vụ `PoolService`.
//!
//! Cấu hình lấy từ biến môi trường:
//! - `POOL_DATABASE_URL`: DB chứa bảng `leads` và các bảng kho số.
//! - `POOL_VALKEY_URL`: Valkey lưu bộ đếm lượt nhận và khóa phân tán.
//! - `POOL_GRPC_ADDR`: địa chỉ lắng nghe. Mặc định `127.0.0.1:9090`.
//! - `POOL_PHONE_ENC_KEY`: khóa AES-256-GCM base64, đúng 32 byte sau khi giải mã.
//!   Khóa này phải giống khóa mà service Lead dùng để mã hóa SĐT.

use std::process::ExitCode;

use apex_pool_rs::claim::KhoaGiaiMa;
use apex_pool_rs::grpc::DichVuKho;
use apex_pool_rs::grpc::pb::pool_service_server::PoolServiceServer;
use redis::aio::MultiplexedConnection;
use sqlx::PgPool;

#[tokio::main]
async fn main() -> ExitCode {
    if let Err(err) = chay().await {
        eprintln!("động cơ kho số dừng lỗi: {err}");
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

    let db_url = env_bat_buoc("POOL_DATABASE_URL")?;
    let valkey_url = env_bat_buoc("POOL_VALKEY_URL")?;
    let dia_chi = std::env::var("POOL_GRPC_ADDR")
        .ok()
        .filter(|s| !s.trim().is_empty())
        .unwrap_or_else(|| "127.0.0.1:9090".to_owned());
    let khoa = doc_khoa_giai_ma()?;

    let leads = PgPool::connect(&db_url).await?;
    let valkey_client = redis::Client::open(valkey_url)?;
    let valkey: MultiplexedConnection = valkey_client.get_multiplexed_async_connection().await?;

    let dich_vu = DichVuKho::new(leads, valkey, khoa);
    tracing::info!(dia_chi = %dia_chi, "động cơ kho số bắt đầu chạy");

    tonic::transport::Server::builder()
        .add_service(PoolServiceServer::new(dich_vu))
        .serve(dia_chi.parse()?)
        .await?;

    Ok(())
}

/// Đọc khóa giải mã SĐT từ biến môi trường dạng base64.
fn doc_khoa_giai_ma() -> Result<KhoaGiaiMa, Box<dyn std::error::Error>> {
    use base64::Engine;

    let raw = env_bat_buoc("POOL_PHONE_ENC_KEY")?;
    let gia_tri = base64::engine::general_purpose::STANDARD.decode(raw.trim())?;
    let khoa: KhoaGiaiMa = gia_tri
        .try_into()
        .map_err(|_| "POOL_PHONE_ENC_KEY phải giải mã ra đúng 32 byte".to_owned())?;
    Ok(khoa)
}

fn env_bat_buoc(ten: &str) -> Result<String, Box<dyn std::error::Error>> {
    let gia_tri = std::env::var(ten).unwrap_or_default();
    if gia_tri.trim().is_empty() {
        return Err(format!("thiếu biến môi trường {ten}").into());
    }
    Ok(gia_tri.trim().to_owned())
}
