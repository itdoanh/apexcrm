# Goc build dich vu Gateway/BFF (Go).
#
# Stage 1: bien dich tinh, tach kho phu thuoc de image cuoi nho.
# Stage 2: chay tren distroless - khong co shell, khong co package manager,
#   nen khong nang cap duoc sau khi build.
#
# Bien moi truong ban xuat:
# - GATEWAY_HTTP_ADDR: dia chi lang nghe. Mac dinh 0.0.0.0:8080 trong container.
# - GATEWAY_JWT_SECRET: kho HS256 dung chung voi IAM de xac minh token.
# - GATEWAY_VALKEY_ADDR: dia chi Valkey cho rate limit va thu hoi phien.
# - GATEWAY_UPSTREAM_IAM / _LEADS / _NOTIFY: dia chi `host:port` cua service
#   phia sau ma Gateway chuyen tiep toi.

FROM golang:1.27.4-alpine AS build

WORKDIR /src

# Sao chep file module truoc de phan lop cache dependency.
COPY services/gateway-bff/go.mod services/gateway-bff/go.sum ./
RUN go mod download

COPY services/gateway-bff/ ./

# CGO_ENABLED=0 de bien dich tinh, khong can thu vien C cua he thong.
# -trimpath va -ldflags "-s -w" de binary nho va khong lo duong danh may.
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/gateway-bff ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/gateway-bff /gateway-bff

# Cong nghe phuc vu HTTP.
EXPOSE 8080

# Container chay bang user khong co quyen dac biet (uid 65532).
USER nonroot:nonroot

ENTRYPOINT ["/gateway-bff"]
