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
#   .\scripts\build-image.ps1 -Service notify

FROM gcr.io/distroless/static-debian12:nonroot

# `BINARY` là đường dẫn tới binary Linux đã biên dịch, tương đối so với
# context build (thư mục `infra/docker/notify`).
ARG BINARY=bin/notify-server

COPY ${BINARY} /notify-server

EXPOSE 8083

USER nonroot:nonroot

ENTRYPOINT ["/notify-server"]
