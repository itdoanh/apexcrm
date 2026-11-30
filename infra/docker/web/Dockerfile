# Goc build Web App (React 19 + Vite).
#
# Stage 1: build bundle production.
# Stage 2: phuc vu file tinh bang Nginx chay khong phai root.
#
# Bien moi truong build (khong phai bien runtime):
# - VITE_API_BASE_URL: goc API ma frontend goi. Mac dinh /api/v1.
# - VITE_GOOGLE_CLIENT_ID: client ID OAuth cua Google Identity Services.
#
# Bien moi truong runtime (khong nam trong bundle):
# - Khong co. Frontend khong duoc biet secret nao.

FROM node:24-alpine AS build

WORKDIR /src

# Sao chep manifest truoc de phan lop cache dependency.
COPY web/package.json web/package-lock.json ./
RUN npm ci

COPY web/ ./

# Vite nen cac bien VITE_ vao bundle luc build. Khong truyen secret o day.
ARG VITE_API_BASE_URL=/api/v1
ARG VITE_GOOGLE_CLIENT_ID=""
ENV VITE_API_BASE_URL=$VITE_API_BASE_URL
ENV VITE_GOOGLE_CLIENT_ID=$VITE_GOOGLE_CLIENT_ID

RUN npm run build

# `nginx-unprivileged` chay tren port 8080 khong can quyen root va khong can
# `CAP_NET_BIND_SERVICE`. Ban `nginx` chuan yeu cau quyen root de bind port
# duoi 1024 va de ghi pid file.
FROM nginxinc/nginx-unprivileged:1.27-alpine

COPY infra/docker/web/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/dist /usr/share/nginx/html

# Cong HTTP khong can quyen dac biet.
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1

CMD ["nginx", "-g", "daemon off;"]
