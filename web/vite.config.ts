import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath } from "node:url";

/**
 * Cau hinh Vite cho Web App.
 *
 * Hai entry point tach biet: `admin` va `crm`. Nguyen tac "Strict Identity
 * Separation" (yeucau.md §2.1) yeu cau 2 bundle rieng, khong dung chung
 * mot bundle cho ca 2 cong.
 */

/**
 * Phuc vi hai trang entry khi chay dev server.
 *
 * Ban build (`vite build`) sinh `dist/index.crm.html` va `dist/index.admin.html`.
 * Dev server khong co `index.html` o goc, nen `/` se tra 404. Plugin nay
 * giu nguyen hanh vi routing cua Nginx o ban production: `/admin/...` phuc vi
 * `index.admin.html`, con lai phuc vi `index.crm.html`.
 *
 * Chi dung cho dev server. Ban build khong can plugin nay.
 */
function dualEntryPlugin(): Plugin {
  return {
    name: "apex-dual-entry",
    configureServer(server) {
      server.middlewares.use((req, _res, next) => {
        const raw = req.url ?? "/";
        const path = raw.split("?")[0] ?? "/";

        // Chi dung lai khi trinh duyet yeu cau trang HTML.
        //
        // Module JS, CSS, anh... phai di qua Vite binh thuong. Neu ghi de
        // tat ca, trinh duyet nhan HTML cho moi duong dan va khong chay duoc
        // bundle.
        const accept = req.headers.accept ?? "";
        const isDocument =
          accept.includes("text/html") && !accept.includes("application/json");

        if (!isDocument || path === "/index.html") {
          next();
          return;
        }

        const isAdmin = path === "/admin" || path.startsWith("/admin/");
        const entry = isAdmin ? "/index.admin.html" : "/index.crm.html";

        const url = req.url ?? "/";
        req.url = entry + (url.includes("?") ? `?${url.split("?")[1]}` : "");
        next();
      });
    },
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), dualEntryPlugin()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
  },
  build: {
    outDir: "dist",
    sourcemap: true,
    rollupOptions: {
      input: {
        crm: fileURLToPath(new URL("./index.crm.html", import.meta.url)),
        admin: fileURLToPath(new URL("./index.admin.html", import.meta.url)),
      },
    },
  },
  server: {
    // Bind rõ ràng trên IPv4. Mặc định Vite chỉ nghe IPv6 loopback (`::1`),
    // nên `127.0.0.1:5173` bị từ chối và script kiểm chứng báo lỗi giả.
    host: "127.0.0.1",
    port: 5173,
    strictPort: true,
    proxy: {
      // Dev server chuyen tiep API sang Gateway/BFF cua moi truong.
      "/api": {
        target: process.env.VITE_PROXY_TARGET ?? "http://127.0.0.1:8080",
        changeOrigin: true,
        // Chuyen tiep ca kenh WebSocket (`/api/v1/ws/notify`).
        //
        // `http-proxy` chi nang cap connection len HTTP/2 khi `ws: true`. Thiếu
        // co, trinh duyet keo WebSocket toi Vite se khong bao gio duoc phan
        // hoi 101 Switching Protocols.
        ws: true,
      },
    },
  },
});
