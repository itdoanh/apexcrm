# Goc build dong co SLA (Rust).
#
# Bien moi truong ban xuat:
# - SLA_DATABASE_URL: DB chua bang leads, status_sla_rules va sla_trigger_log.
# - SLA_VALKEY_URL: Valkey luu hang doi tri sla:queue.
# - SLA_KAFKA_BROKERS: danh sach host:port broker.
# - SLA_KAFKA_GROUP: nhom consumer. Mac dinh apex-sla.
# - SLA_TOPIC: topic vong doi lead. Mac dinh crm.leads.lifecycle.
# - SLA_SCAN_INTERVAL_MS: chu ky quet hang doi. Mac dinh 100 ms.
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
    cargo build --release --locked -j 2 -p apex-sla-rs --bin apex-sla \
    && mkdir -p /out \
    && cp /src/crates/target/release/apex-sla /out/apex-sla

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/apex-sla /apex-sla

USER nobody:nogroup

ENTRYPOINT ["/apex-sla"]
