import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import { router } from "./router";
import { ThemeProvider } from "./providers/ThemeProvider";
import "./styles/tokens.css";

/**
 * Entry point cua CRM Portal (Business Portal).
 *
 * Bundle nay tach rieng voi `index.admin.html` theo nguyen tac "Strict
 * Identity Separation" (yeucau.md §2.1).
 */

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // Khong refetch khi focus: manifest da duoc lam moi qua WebSocket.
      refetchOnWindowFocus: false,
      retry: 1,
    },
  },
});

const container = document.getElementById("root");
if (container === null) {
  throw new Error("Không tìm thấy phần tử gốc #root trong trang.");
}

createRoot(container).render(
  <StrictMode>
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
);
