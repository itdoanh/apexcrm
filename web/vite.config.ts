import { defineConfig } from "vite";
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
export default defineConfig({
  plugins: [react(), tailwindcss()],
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
    port: 5173,
    proxy: {
      // Dev server chuyen tiep API sang Gateway/BFF cua moi truong.
      "/api": {
        target: process.env.VITE_PROXY_TARGET ?? "http://127.0.0.1:8080",
        changeOrigin: true,
      },
    },
  },
});
