# Dockerfile chỉ đóng gói binary đã biên dịch.
#
# Vì sao có Dockerfile riêng:
#
# Dockerfile chuẩn (`Dockerfile`) tự biên dịch trong container. Trên máy dev
# Windows, bước `go build` trong WSL2 mất hơn 15 phút và thỉnh thoảng làm
# Docker daemon treo. Script `scripts/build-image.ps1` biên dịch bằng toolchain
# Go trên máy Windows (nhanh hơn nhiều) rồi gọi Dockerfile này để đóng gói.
#
# Dùng:
#   .\scripts\build-image.ps1 -Service gateway-bff

FROM gcr.io/distroless/static-debian12:nonroot

# `BINARY` là đường dẫn tới binary Linux đã biên dịch, tương đối so với
# context build (thư mục `infra/docker/gateway-bff`).
ARG BINARY=bin/gateway-bff

COPY ${BINARY} /gateway-bff

EXPOSE 8080

USER nonroot:nonroot

ENTRYPOINT ["/gateway-bff"]
