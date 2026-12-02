/**
 * Client goi API cua Gateway/BFF.
 *
 * Nguyen tac:
 * - Token luu trong `sessionStorage`, khong phai `localStorage`, de tab dong
 *   khong giu token cua nguoi dung truoc.
 * - Loi trong vung 4xx duoc nem bang `ApiError` co ma, de UI hien thi thong bao
 *   tieng Viet co dau.
 *
 * Ve refresh token (`yeucau.md` §5.4):
 * - Refresh token khong bao gio nam trong JS. Backend luu no trong cookie
 *   `HttpOnly Secure SameSite`, nen `fetch` tu dong gui kem ma khong can JS
 *   biet secret.
 * - `device_id` sinh mot lan tren thiet bi va luu trong `localStorage` (khong
 *   phai `sessionStorage`): refresh token gan theo thiet bi, nen phai con
 *   nguyen sau khi dong tab.
 */

const TOKEN_KEY = "apex.access_token";
const DEVICE_ID_KEY = "apex.device_id";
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

/**
 * Device ID cua thiet bi nay.
 *
 * Sinh mot lan va giu trong `localStorage` de con nguyen sau khi dong tab.
 * Backend dung ID nay de gan refresh token vao thiet bi, va de phat hien
 * refresh token bi copy sang thiet bi khac.
 */
export function getDeviceId(): string {
  const existing = localStorage.getItem(DEVICE_ID_KEY);
  if (existing !== null && existing !== "") {
    return existing;
  }
  const generated =
    typeof crypto !== "undefined" && "randomUUID" in crypto
      ? crypto.randomUUID()
      : `dev-${Date.now()}-${Math.floor(Math.random() * 1e9)}`;
  localStorage.setItem(DEVICE_ID_KEY, generated);
  return generated;
}

/**
 * Duong dan trang dang nhap cua cong dang chay.
 *
 * Bundle CRM phuc vu duoi `/crm/`, bundle Admin duoi `/admin/`. Doi `/admin` ->
 * `/admin/login`, con lai giu nguyen `/crm/login`.
 *
 * Phai khop `basepath` cua tung router (`web/src/app/router.ts` va
 * `router.admin.ts`), neu khong trinh duyet se khong tim thay route dang nhup.
 */
function loginPath(): string {
  return window.location.pathname.startsWith("/admin") ? "/admin/login" : "/crm/login";
}

/**
 * Xu ly token het han.
 *
 * Access token het han sau 15 phut. Neu khong xu ly, moi request deu tra 401
 * ma nguoi dung khong hieu vi sao — man hinh chi bao "tai duoc manifest" roi
 * chet. O day ta xoa token va dua nguoi dung ve trang dang nhap voi thong bao
 * ro rang.
 *
 * Chi xu ly 401. 403 la "khong duoc phep" — nguoi dung dang dung, dung lai.
 */
function handleUnauthorized(): void {
  clearToken();
  const url = new URL(loginPath(), window.location.origin);
  url.searchParams.set("expired", "1");
  window.location.replace(url.toString());
}

/**
 * Co dang chay `POST /session/refresh` hay khong.
 *
 * De tranh gọi refresh vong lap: khi chinh yeu cau refresh tra 401 thi
 * phai dung thuc tiep chuc khong duoc goi lai. Flag nay chan do.
 */
let refreshInFlight: Promise<boolean> | null = null;

/**
 * Lam moi access token bang refresh token trong cookie.
 *
 * Backend luu refresh token trong cookie `HttpOnly` nen JS khong doc duoc;
 * `fetch` tu dong gui kem cookie do. Backend xoay vong refresh token: moi lan
 * lam moi lai duoc cap token moi va cookie duoc thay the.
 *
 * Tra ve `true` neu co access token moi, `false` neu refresh token da bi thu
 * hoi (dang xuat o may khac, tai khoan bi khoa) — luc do phai ve trang dang
 * nhap.
 */
async function refreshAccessToken(): Promise<boolean> {
  const response = await fetch(`${BASE_URL}/session/refresh`, {
    method: "POST",
    headers: {
      Accept: "application/json",
      "X-Device-Id": getDeviceId(),
    },
    credentials: "include",
  });
  if (!response.ok) {
    // Refresh token khong con hop le (da bi thu hoi): bo access token cu, nguoi
    // dung phai dang nhap lai.
    clearToken();
    return false;
  }
  const payload = (await response.json()) as { access_token?: unknown };
  const token =
    typeof payload.access_token === "string" ? payload.access_token : null;
  if (token === null) {
    clearToken();
    return false;
  }
  setToken(token);
  return true;
}

/**
 * Moi request 401 deu duoc thu lai mot lan sau khi lam moi token.
 *
 * Nhieu request chay song song (React Query, bang du lieu...) se cung tra 401
 * cung luc. Chi yeu cau dau tien duoc gọi refresh; cac yeu cau con lai dung
 * chung mot promise nen chi co mot lan xoay vong refresh token duoc thuc hien.
 */
export function refreshOnce(): Promise<boolean> {
  if (refreshInFlight !== null) {
    return refreshInFlight;
  }
  const pending = refreshAccessToken()
    .catch(() => false)
    .finally(() => {
      refreshInFlight = null;
    });
  refreshInFlight = pending;
  return pending;
}

/** Noi dung phai tro ve khi dang nhap. */
export interface AuthSession {
  access_token: string;
  expires_in: number;
  user_id: string;
}

/**
 * Doc phan JSON cua mot phan hoi HTTP.
 *
 * Backend tra loi theo RFC 9457 voi kieu noi dung `application/problem+json`.
 * Kieu nay KHONG chua chuoi con `application/json`, nen neu kiem tra bang
 * `includes("application/json")` thi phan JSON bi bo qua — `detail` va `title`
 * (noi dung thong bao cho nguoi dung) mat hoan toan va nguoi dung chi thay
 * thong bao chung chung.
 *
 * Vi vay ta chap nhan ca `application/json` lan `application/problem+json`.
 * Neu phan hoi khong phai JSON (vi du HTML tu reverse proxy) thi tra `null`.
 */
export async function docJson(response: Response): Promise<unknown> {
  const contentType = response.headers.get("Content-Type") ?? "";
  const laJson =
    contentType.includes("application/json") ||
    contentType.includes("application/problem+json");
  if (!laJson) {
    return null;
  }
  try {
    return await response.json();
  } catch {
    // Noi dung co kieu dich JSON nhung than phai JSON -> co the la HTML
    // rong. Tra null de lop tren dung thong bao theo ma HTTP.
    return null;
  }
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
  return await apiFetchWithRetry(path, init, true);
}

/**
 * Thuc thi request, co thu lai mot lan sau khi lam moi token.
 *
 * `allowRefresh = false` dung cho chinh yeu cau refresh, neu khong se xay ra
 * vong lap: refresh tra 401 -> thu refresh lai -> ...
 */
async function apiFetchWithRetry<T>(
  path: string,
  init: RequestInit,
  allowRefresh: boolean,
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
  // `device_id` dinh danh thiet bi. Backend gan refresh token vao thiet bi
  // theo ID nay, va dung no de phat hien refresh token bi copy.
  headers.set("X-Device-Id", getDeviceId());

  // `include` de browser gui cookie `HttpOnly` chua refresh token.
  //
  // Mac dinh cua `fetch` la `same-origin`, nen cookie cung domain van duoc
  // gui. `include` lam ro cho ca truong hop API o domain khac (dev dung Vite
  // proxy nen van la `same-origin`).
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
    if (response.status === 401 && allowRefresh) {
      // Token da duoc thay moi boi yeu cau khac (nhieu yeu cau chay song
      // song) -> thu lai ngay voi token moi, khong can xoay vong refresh
      // token them. Neu khong, hai yeu cau se cung xoay vong refresh token
      // va backend phat hien reuse -> thu hoi ca ho phien, dang xuat nguoi
      // dung oan.
      if (getToken() !== token) {
        return await apiFetchWithRetry(path, init, false);
      }
      const refreshed = await refreshOnce();
      if (refreshed) {
        return await apiFetchWithRetry(path, init, false);
      }
    }
    if (response.status === 401) {
      // Token het han hoac bi thu hoi: phai ve trang dang nhup, khong phai bao loi.
      handleUnauthorized();
    }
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

/**
 * Cat phan hau to ky thuat cua thong diep loi.
 *
 * Backend bo loi theo dang `<ly do>: <loi noi bo>` vi du "thong tin dang nhap
 * khong dung: khong co quyen thuc hien thao tac nay". Phan sau dau hai cham la
 * thong diep cua lop domain, nguoi dung khong can biet va no chi gay nhieu.
 *
 * Chi cat khi phan truoc dau hai cham van la cau hoan chinh — tuc la khong
 * phai truong hop dau hai cham nam giua tieng Viet (vi du "mat khau: can it
 * nhat 12 ky tu"). Neu khong chac chan thi giu nguyen thong diep.
 */
export function catChamNgoi(detail: string): string {
  const viTri = detail.indexOf(": ");
  if (viTri <= 0) {
    return detail;
  }
  const phanDau = detail.slice(0, viTri).trim();
  // Phan dau phai du dai va bat dau bang chu thuong (cau tieng Viet),
  // neu khong thi dau hai cham nhieu kha nang nam trong chinh cau.
  if (phanDau.length < 8 || !/[a-zà-ỹ]/.test(phanDau[0] ?? "")) {
    return detail;
  }
  return phanDau;
}

/** Lay thong bao loi tieng Viet tu problem detail. */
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
