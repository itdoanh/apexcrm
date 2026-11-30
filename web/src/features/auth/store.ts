import { create } from "zustand";
import type { AuthUser } from "./api";

/**
 * Luu thong tin nguoi dang nhap.
 *
 * Chi luu thong tin hien thi (ten, ma nhan vien). Access token nam trong
 * `sessionStorage` qua `shared/api/client.ts`, khong nam trong store de tranh
 * bi ghi ra bo nho dai.
 */
interface AuthState {
  user: AuthUser | null;
  setUser: (user: AuthUser | null) => void;
}

export const useAuthStore = create<AuthState>((set) => ({
  user: null,
  setUser: (user) => set({ user }),
}));
