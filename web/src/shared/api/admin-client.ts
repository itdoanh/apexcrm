import { catChamNgoi, docJson } from "@/shared/api/client";

/**
 * Client goi API cua System Admin (`/api/v1/admin/*`).
 *
 * TACH BIET HOAN TOAN khong phai voi client nghiep vu
 * (`web/src/shared/api/client.ts`). Ly do:
 *
 *   - Token nghiep vu: issuer `apex-iam`, audience `apex-crm-api`.
 *   - Token System Admin: issuer `apex-admin-system`, audience `apex-admin-api`.
 *
 * Gateway chan hai chieu: token quan tri khong goi duoc route nghiep vu, va
 * token nghiep vu khong goi duoc route `/api/v1/admin/*` (`yeucau.md` §2.1).
 *
 * `yeucau.md` §2.1 yeu cau "tai khoan phai khac han" giua quan tri web va
 * nhan vien. De thuc hien dieu do o tang frontend, hai loai token phai luu o
 * hai khoa `sessionStorage` KHAC NHAU. Truoc day ca hai deu dung chung khoa
 * `apex.access_token`, nen:
 *
 *   1. Dang nhap System Admin -> ghi de token nghiep vu cua nguoi dung.
 *   2. `AdminShell` tai manifest (`GET /api/v1/session/manifest`) bang token
 *      quan tri -> Gateway tra **403** (route nghiep vu, token sai issuer).
 *   3. `useNotifySocket` mo WebSocket `/api/v1/ws/notify` bang token quan tri
 *      -> Gateway tra **401**, client reconnect lien tuc -> hang loat loi
 *      "WebSocket is closed before the connection is established".
 *
 * Vì vậy module nay tu quan ly khoa rieng cho token quan tri, va KHONG dung
 * chung `apiFetch` cua client nghiep vu (client do gan `Authorization` bang
 * token nghiep vu).
 */

/** Khoa luu access token System Admin. Tach biet voi `apex.access_token`. */
const ADMIN_TOKEN_KEY = "apex.admin.access_token";

/** Doc access token System Admin hien tai. */
export function getAdminToken(): string | null {
  return sessionStorage.getItem(ADMIN_TOKEN_KEY);
}

/** Luu access token System Admin sau khi dang nhap 2FA thanh cong. */
export function setAdminToken(token: string): void {
  sessionStorage.setItem(ADMIN_TOKEN_KEY, token);
}

/** Xoa access token System Admin. */
export function clearAdminToken(): void {
  sessionStorage.removeItem(ADMIN_TOKEN_KEY);
}

const BASE_URL = import.meta.env.VITE_API_BASE_URL ?? "/api/v1";

/** Ma loi chuan do backend tra ve. */
export type ApiErrorCode =
  | "unauthorized"
  | "forbidden"
  | "not_found"
  | "validation"
  | "conflict"
  | "internal";

export class AdminApiError extends Error {
  readonly status: number;
  readonly code: ApiErrorCode;

  constructor(status: number, code: ApiErrorCode, message: string) {
    super(message);
    this.name = "AdminApiError";
    this.status = status;
    this.code = code;
  }
}

/** Chuyen status HTTP vao ma loi chuan. */
function mapCode(status: number, payload: unknown): ApiErrorCode {
  const problem = payload as { code?: unknown } | null;
  if (problem && typeof problem.code === "string") {
    const known: ApiErrorCode[] = [
      "unauthorized",
      "forbidden",
      "not_found",
      "validation",
      "conflict",
      "internal",
    ];
    if (known.includes(problem.code as ApiErrorCode)) {
      return problem.code as ApiErrorCode;
    }
  }
  if (status === 401) return "unauthorized";
  if (status === 403) return "forbidden";
  if (status === 404) return "not_found";
  if (status === 409) return "conflict";
  if (status >= 400 && status < 500) return "validation";
  return "internal";
}

/**
 * Lay thong bao loi tieng Viet tu problem detail.
 *
 * Phan hau to ky thuat cua thong diep ("... : khong co quyen thuc hien thao
 * tac nay") duoc cat bo; xem `catChamNgoi` trong `shared/api/client.ts`.
 */
function readMessage(payload: unknown, status: number): string {
  const problem = payload as { detail?: unknown; title?: unknown } | null;
  if (problem && typeof problem.detail === "string" && problem.detail !== "") {
    return catChamNgoi(problem.detail);
  }
  if (problem && typeof problem.title === "string" && problem.title !== "") {
    return problem.title;
  }
  return `Yêu cầu thất bại với mã ${status}.`;
}

/**
 * Device ID cua thiet bi nay.
 *
 * Sinh mot lan va giu trong `localStorage` de con nguyen sau khi dong tab.
 * Backend dung ID nay de gan refresh token vao thiet bi, va de phat hien
 * refresh token bi copy sang thiet bi khac.
 */
function getDeviceId(): string {
  const key = "apex.device_id";
  const existing = localStorage.getItem(key);
  if (existing !== null && existing !== "") {
    return existing;
  }
  const generated =
    typeof crypto !== "undefined" && "randomUUID" in crypto
      ? crypto.randomUUID()
      : `dev-${Date.now()}-${Math.floor(Math.random() * 1e9)}`;
  localStorage.setItem(key, generated);
  return generated;
}

/**
 * Goi API System Admin.
 *
 * Tu gan header `Authorization` bang token quan tri. Khong dung chung
 * `apiFetch` cua client nghiep vu, vi client do gan token nghiep vu vao header
 * `Authorization`.
 */
export async function adminFetch<T>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const token = getAdminToken();
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.body !== undefined && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  if (token !== null) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  headers.set("X-Device-Id", getDeviceId());

  const response = await fetch(`${BASE_URL}${path}`, {
    ...init,
    headers,
    credentials: init.credentials ?? "include",
  });

  if (response.status === 204) {
    return undefined as T;
  }

  const payload: unknown = await docJson(response);

  if (!response.ok) {
    throw new AdminApiError(
      response.status,
      mapCode(response.status, payload),
      readMessage(payload, response.status),
    );
  }

  return payload as T;
}
