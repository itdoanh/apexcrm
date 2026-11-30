# Goc build dong co phan bo (Rust).
#
# Bien moi truong ban xuat:
# - DISTRIBUTION_IAM_DATABASE_URL: DB IAM, doc cay to chuc va chinh sach phan bo.
# - DISTRIBUTION_LEADS_DATABASE_URL: DB Lead, ghi lead + outbox.
# - DISTRIBUTION_VALKEY_URL: Valkey, luu con tro trong so SWRR.
# - DISTRIBUTION_KAFKA_BROKERS: danh sach host:port broker.
# - DISTRIBUTION_KAFKA_GROUP: nhom consumer. Mac dinh apex-distribution.
# - DISTRIBUTION_TOPIC: topic vong doi lead. Mac dinh crm.leads.lifecycle.
#
# Cache mount cho `cargo registry` va `target`: bien dich phu thuoc chi chay lai
# khi Cargo.lock doi. Cache mount khong nam trong layer image, nen binary duoc
# copy ra `/out` trong cung lenh build.
#
# `-j 2`: may dev co 4 core va 8 GB RAM. Build song song cao se lam build bi
# swap va dong engine Docker.

FROM rust:1.98-slim-bookworm AS build

WORKDIR /src/crates

COPY crates/ ./

RUN --mount=type=cache,target=/usr/local/cargo/registry \
    --mount=type=cache,target=/src/crates/target \
    cargo build --release --locked -j 2 -p apex-routing-rs --bin apex-distribution \
    && mkdir -p /out \
    && cp /src/crates/target/release/apex-distribution /out/apex-distribution

FROM debian:bookworm-slim

# CA certificates de goi HTTPS ra ngoai.
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/apex-distribution /apex-distribution

USER nobody:nogroup

ENTRYPOINT ["/apex-distribution"]
