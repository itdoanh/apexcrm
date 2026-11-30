# Goc build dong co kiem toan (Rust).
#
# Bien moi truong ban xuat:
# - AUDIT_DATABASE_URL: chuoi ket noi PostgreSQL chua bang outbox_audit_events.
# - AUDIT_CLICKHOUSE_URL: dia chi ClickHouse, vi du http://clickhouse:8123.
# - AUDIT_CLICKHOUSE_USER: tai khoan ghi. Mac dinh apex_audit_writer.
# - AUDIT_CLICKHOUSE_PASSWORD: mat khau cua tai khoan ghi.
# - AUDIT_CLICKHOUSE_DATABASE: database chua bang audit_logs. Mac dinh audit.
# - AUDIT_BATCH_SIZE: so dong toi da trong mot lo. Mac dinh 500.
# - AUDIT_POLL_INTERVAL_MS: chu ky quet outbox. Mac dinh 1000.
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
    cargo build --release --locked -j 2 -p apex-audit-rs --bin apex-audit \
    && mkdir -p /out \
    && cp /src/crates/target/release/apex-audit /out/apex-audit

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /out/apex-audit /apex-audit

# `nobody` co san trong Debian nhung khong co group cung ten. Tao group
# `nogroup` de lenh `USER nobody:nogroup` chay duoc.
USER nobody:nogroup

ENTRYPOINT ["/apex-audit"]
