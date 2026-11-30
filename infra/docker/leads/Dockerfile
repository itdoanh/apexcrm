# Goc build dich vu Lead (Go).
#
# Bien moi truong ban xuat:
# - LEADS_DATABASE_URL: chuoi ket noi PostgreSQL.
# - LEADS_HTTP_ADDR: dia chi lang nghe. Mac dinh 0.0.0.0:8082 trong container.
# - LEADS_JWT_SECRET: kho HS256 dung chung voi IAM.
# - LEADS_KAFKA_BROKERS: danh sach host:port broker.
# - LEADS_PHONE_ENC_KEY: kho AES-256-GCM base64, dung 32 byte.
# - LEADS_PHONE_HMAC_KEY: kho HMAC-SHA256 base64, it nhat 32 byte.
# - LEADS_PHONE_MASK, LEADS_PHONE_MASK_PREFIX, LEADS_PHONE_MASK_SUFFIX.

FROM golang:1.27.4-alpine AS build

WORKDIR /src

COPY services/leads/go.mod services/leads/go.sum ./
RUN go mod download

COPY services/leads/ ./

RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/leads-server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/leads-server /leads-server

EXPOSE 8082

USER nonroot:nonroot

ENTRYPOINT ["/leads-server"]
