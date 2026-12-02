/**
 * Toast — thong bao xep chong.
 *
 * Khung thiet ke UI/UX §3.3: "Thong bao Xep Chong (Stacked Toast Notifications):
 * xuat hien o goc duoi ben phai. Khi co nhieu thong bao, chung xep chong
 * len nhau dang 3D gon rang; khi di chuot vao moi xoe ra thanh danh sach va
 * co nut 'Hoan tac' (Undo) ngay tren thong bao."
 *
 * Trien khai bang Zustand de moi noi dung deu goi duoc `toast.success(...)`
 * ma khong can truyen qua props.
 */

import { create } from "zustand";

export type ToastTone = "info" | "success" | "warning" | "danger";

export interface ToastAction {
  label: string;
  onClick: () => void;
}

export interface Toast {
  id: string;
  tone: ToastTone;
  title: string;
  description?: string;
  /** Hanh dong "Hoan tac" hien ngay tren thong bao. */
  action?: ToastAction;
  /** Thoi gian tu hien (ms). 0 = khong tu an. */
  duration: number;
}

interface ToastState {
  toasts: Toast[];
  push: (toast: Omit<Toast, "id" | "duration"> & { id?: string; duration?: number }) => string;
  dismiss: (id: string) => void;
  dismissAll: () => void;
}

/** Thoi gian mac dinh theo do nghiem trong (ms). */
const DEFAULT_DURATION: Record<ToastTone, number> = {
  info: 5000,
  success: 4000,
  warning: 7000,
  danger: 8000,
};

let counter = 0;

function nextId(): string {
  counter += 1;
  return `toast-${counter}`;
}

export const useToastStore = create<ToastState>((set) => ({
  toasts: [],
  push: (toast) => {
    const id = toast.id ?? nextId();
    const duration = toast.duration ?? DEFAULT_DURATION[toast.tone];
    set((state) => ({
      // Giu toi da 4 thong bao; thong bao cu hon bi day ra.
      toasts: [...state.toasts, { ...toast, id, duration }].slice(-4),
    }));
    if (duration > 0) {
      setTimeout(() => {
        set((state) => ({
          toasts: state.toasts.filter((t) => t.id !== id),
        }));
      }, duration);
    }
    return id;
  },
  dismiss: (id) =>
    set((state) => ({ toasts: state.toasts.filter((t) => t.id !== id) })),
  dismissAll: () => set({ toasts: [] }),
}));

/** Ham goi nhanh, dung trong moi noi dung ma khong can truyen props. */
export const toast = {
  info: (title: string, description?: string, action?: ToastAction): string =>
    useToastStore.getState().push({ tone: "info", title, description, action }),
  success: (title: string, description?: string, action?: ToastAction): string =>
    useToastStore.getState().push({ tone: "success", title, description, action }),
  warning: (title: string, description?: string, action?: ToastAction): string =>
    useToastStore.getState().push({ tone: "warning", title, description, action }),
  danger: (title: string, description?: string, action?: ToastAction): string =>
    useToastStore.getState().push({ tone: "danger", title, description, action }),
};
