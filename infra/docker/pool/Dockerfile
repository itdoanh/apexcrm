# Goc build dong co kho so (Rust).
#
# Bien moi truong ban xuat:
# - POOL_DATABASE_URL: DB chua bang leads va cac bang kho so.
# - POOL_VALKEY_URL: Valkey luu bo dem luot nhan va khoa phan tan.
# - POOL_GRPC_ADDR: dia chi lang nghe gRPC. Mac dinh 0.0.0.0:9090 trong container.
# - POOL_PHONE_ENC_KEY: kho AES-256-GCM base64, dung 32 byte sau giai ma.
#   Phai giong kho ma service Lead dung de ma hoa SĐT.
#
# Cache mount cho `cargo registry` va `target`: bien dich phu thuoc chi chay lai
# khi Cargo.lock doi. Cache mount khong nam trong layer image, nen binary duoc
# copy ra `/out` trong cung lenh build.
#
# `-j 2`: may dev co 4 core va 8 GB RAM. Build song song cao se lam build bi
# swap va dong engine Docker.
#
# Luu y: crate nay sinh ma gRPC tu `proto/apex/pool/v1/pool.proto`, nen `proto/`
# phai duoc copy vao cung image build.

FROM rust:1.98-slim-bookworm AS build

WORKDIR /src/crates

# Hop dong protobuf dung chung cho ca workspace.
COPY proto/ /src/proto/

COPY crates/ ./

RUN --mount=type=cache,target=/usr/local/cargo/registry \
    --mount=type=cache,target=/src/crates/target \
    cargo build --release --locked -j 2 -p apex-pool-rs --bin apex-pool \
    && mkdir -p /out \
    && cp /src/crates/target/release/apex-pool /out/apex-pool

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/apex-pool /apex-pool

# Cong gRPC.
EXPOSE 9090

USER nobody:nogroup

ENTRYPOINT ["/apex-pool"]
