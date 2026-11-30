# Goc build dich vu IAM (Go).
#
# Stage 1: bien dich tinh, tach kho phu thuoc de image cuoi nho.
# Stage 2: chay tren distroless - khong co shell, khong co package manager,
#   nen khong nang cap duoc sau khi build.
#
# Bien moi truong ban xuat:
# - IAM_DATABASE_URL: chuoi ket noi PostgreSQL.
# - IAM_HTTP_ADDR: dia chi lang nghe. Mac dinh 0.0.0.0:8081 trong container.
# - IAM_GOOGLE_CLIENT_ID: client ID OAuth Google.
# - IAM_JWT_SECRET: kho HS256 dung chung voi cac service khac.
# - IAM_KAFKA_BROKERS: danh sach host:port broker, cach nhau bang dau phay.

FROM golang:1.27.4-alpine AS build

WORKDIR /src

# Sao chep file module truoc de phan lop cache dependency.
COPY services/iam/go.mod services/iam/go.sum ./
RUN go mod download

COPY services/iam/ ./

# CGO_ENABLED=0 de bien dich tinh, khong can thu vien C cua he thong.
# -trimpath va -ldflags "-s -w" de binary nho va khong lo duong danh may.
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/iam-server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/iam-server /iam-server

# Cong nghe phuc vu HTTP.
EXPOSE 8081

# Container chay bang user khong co quyen dac biet (uid 65532).
USER nonroot:nonroot

ENTRYPOINT ["/iam-server"]
