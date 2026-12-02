# Dockerfile chỉ đóng gói binary đã biên dịch.
#
# Vì sao có Dockerfile riêng:
#
# Dockerfile chuẩn (`Dockerfile`) tự biên dịch trong container. Trên máy dev
# Windows, bước `go build` trong WSL2 mất hơn 15 phút và thỉnh thoảng làm
# Docker daemon treo. Script `scripts/build-image.ps1` biên dịch bằng toolchain
# Go trên máy Windows (nhanh hơn nhiều) rồi gọi Dockerfile này để đóng gói.
#
# Lợi ích phụ: image không cần tầng build nên build chỉ mất vài giây, và cache
# image không bị vô hiệu mỗi lần sửa một dòng mã nguồn.
#
# Dùng:
#   .\scripts\build-image.ps1 -Service iam
#
# Khi build trực tiếp bằng Docker, truyền binary sẵn:
#   docker build -f infra/docker/iam/Dockerfile.rl -t apex-iam:local \
#     --build-arg BINARY=services/iam/bin/iam-server-linux infra/docker/iam

FROM gcr.io/distroless/static-debian12:nonroot

# `BINARY` là đường dẫn tới binary Linux đã biên dịch, tương đối so với
# context build (thư mục `infra/docker/iam`).
ARG BINARY=bin/iam-server-linux

COPY ${BINARY} /iam-server

EXPOSE 8081

USER nonroot:nonroot

ENTRYPOINT ["/iam-server"]
