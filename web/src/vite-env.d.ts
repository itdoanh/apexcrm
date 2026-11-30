/// <reference types="vite/client" />

/**
 * Khai bao bien moi truong cho frontend.
 *
 * Chi cac bien `VITE_` moi duoc dua vao bundle. Khong bao gio dat secret
 * (khoa, mat khau) o day - frontend khong duoc biet secret.
 */
interface ImportMetaEnv {
  /** Goc cua API. Mac dinh `/api/v1` de chay cung Gateway. */
  readonly VITE_API_BASE_URL?: string;
  /** Client ID OAuth cua Google Identity Services. */
  readonly VITE_GOOGLE_CLIENT_ID?: string;
  /** Dia chi Gateway de dev server chuyen tiep request. */
  readonly VITE_PROXY_TARGET?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
