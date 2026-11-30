/**
 * Client goi API cua Gateway/BFF.
 *
 * Nguyen tac:
 * - Token luu trong `sessionStorage`, khong phai `localStorage`, de tab dong
 *   khong giu token cua nguoi dung truoc.
 * - Loi trong vung 4xx duoc nem bang `ApiError` co ma, de UI hien thi thong bao
 *   tieng Viet co dau.
 */

const TOKEN_KEY = "apex.access_token";
const BASE_URL = import.meta.env.VITE_API_BASE_URL ?? "/api/v1";

/** Ma loi chuan do backend tra ve. */
export type ApiErrorCode =
  | "unauthorized"
  | "forbidden"
  | "not_found"
  | "validation"
  | "conflict"
  | "internal";

export class ApiError extends Error {
  readonly status: number;
  readonly code: ApiErrorCode;

  constructor(status: number, code: ApiErrorCode, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

/** Doc access token hien tai. */
export function getToken(): string | null {
  return sessionStorage.getItem(TOKEN_KEY);
}

/** Luu access token sau khi dang nhap. */
export function setToken(token: string): void {
  sessionStorage.setItem(TOKEN_KEY, token);
}

/** Xoa token khi dang xuat. */
export function clearToken(): void {
  sessionStorage.removeItem(TOKEN_KEY);
}

/** Noi dung phai tro ve khi dang nhap. */
export interface AuthSession {
  access_token: string;
  expires_in: number;
  user_id: string;
}

/**
 * Tra ve JSON tu backend.
 *
 * Backend tra loi theo RFC 9457 (`application/problem+json`) nen `detail` va
 * `title` la noi dung thong bao cho nguoi dung.
 */
export async function apiFetch<T>(
  path: string,
  init: RequestInit = {},
): Promise<T> {
  const token = getToken();
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.body !== undefined && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  if (token !== null) {
    headers.set("Authorization", `Bearer ${token}`);
  }

  const response = await fetch(`${BASE_URL}${path}`, { ...init, headers });

  if (response.status === 204) {
    return undefined as T;
  }

  const isJson = response.headers
    .get("Content-Type")
    ?.includes("application/json");
  const payload: unknown = isJson ? await response.json() : null;

  if (!response.ok) {
    throw new ApiError(
      response.status,
      mapCode(response.status, payload),
      readMessage(payload, response.status),
    );
  }

  return payload as T;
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

/** Lay thong bao loi tieng Viet tu problem detail. */
function readMessage(payload: unknown, status: number): string {
  const problem = payload as { detail?: unknown; title?: unknown } | null;
  if (problem && typeof problem.detail === "string" && problem.detail !== "") {
    return problem.detail;
  }
  if (problem && typeof problem.title === "string" && problem.title !== "") {
    return problem.title;
  }
  return `Yêu cầu thất bại với mã ${status}.`;
}
