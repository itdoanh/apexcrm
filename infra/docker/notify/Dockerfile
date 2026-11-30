# Goc build dich vu Thong bao (Go).
#
# Bien moi truong ban xuat:
# - NOTIFY_DATABASE_URL: chuoi ket noi PostgreSQL.
# - NOTIFY_HTTP_ADDR: dia chi lang nghe. Mac dinh 0.0.0.0:8083 trong container.
# - NOTIFY_JWT_SECRET: kho HS256 dung chung voi IAM.
# - NOTIFY_KAFKA_BROKERS: danh sach host:port broker.
# - NOTIFY_VALKEY_ADDR, NOTIFY_VALKEY_PASSWORD, NOTIFY_VALKEY_DB: ket noi Valkey.

FROM golang:1.27.4-alpine AS build

WORKDIR /src

COPY services/notify/go.mod services/notify/go.sum ./
RUN go mod download

COPY services/notify/ ./

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/notify-server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/notify-server /notify-server

EXPOSE 8083

USER nonroot:nonroot

ENTRYPOINT ["/notify-server"]
