//! Sinh mã gRPC từ hợp đồng `proto/apex/pool/v1/pool.proto`.
//!
//! `PROTOC` được ưu tiên lấy từ biến môi trường. Nếu máy không có sẵn, crate
//! `protoc-bin-vendored` cung cấp bản `protoc` đi kèm, nên build không phụ thuộc
//! vào việc cài đặt thủ công trên máy CI.

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let proto = "../../proto/apex/pool/v1/pool.proto";

    println!("cargo:rerun-if-changed={proto}");

    let mut config = prost_build::Config::new();
    if std::env::var_os("PROTOC").is_none() {
        // Chỉ dùng bản protoc đi kèm khi máy không có sẵn.
        let duong_dan = protoc_bin_vendored::protoc_bin_path()?;
        config.protoc_executable(duong_dan);
    }

    tonic_prost_build::configure()
        .build_server(true)
        .build_client(true)
        .compile_with_config(config, &[proto], &["../../proto"])?;
    Ok(())
}
