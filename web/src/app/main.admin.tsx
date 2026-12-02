import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { router } from "./router.admin";
import { ThemeProvider } from "./providers/ThemeProvider";
import "./styles/tokens.css";

/**
 * Entry point cua System Admin Portal.
 *
 * Bundle rieng, accent Violet (docs/07 §2.1). Lop `admin-portal` tren phan tu
 * goc ap dung bang mau dark-first rieng.
 */

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
});

const container = document.getElementById("root");
if (container === null) {
  throw new Error("Không tìm thấy phần tử gốc #root trong trang.");
}

document.documentElement.classList.add("admin-portal");
// Portal Admin luon dark-first: khoa che do toi, nguoi dung khong doi duoc.
document.documentElement.classList.add("dark");

createRoot(container).render(
  <StrictMode>
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
);
