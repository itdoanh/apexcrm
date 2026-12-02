import {
  apiFetch,
  setToken,
  clearToken,
  getToken,
  refreshOnce,
} from "@/shared/api/client";
import type { Portal } from "@/entities/manifest/types";

/**
 * Hinh dang dang nhap cua IAM (`services/iam/internal/transport/httpapi/handler.go`).
 */
export interface AuthUser {
  id: string;
  email: string;
  full_name: string;
  employee_code?: string;
  tree_id: number;
  org_node_id: number;
  org_path: string;
  level: number;
  level_code: string;
  department_function: string;
  status: string;
}

export interface LoginResponse {
  access_token: string;
  token_type: string;
  expires_in: number;
  user: AuthUser;
}

/**
 * Xác định cổng của người dùng.
 *
 * `department_function` cho biết người dùng thuộc khối nào. Backend là nơi
 * quyết định quyền (`domain.PortalFor`): CEO (cấp 1) hoặc HR sẽ vào cổng
 * Admin, các bộ phận khác vào cổng CRM. Frontend chỉ dùng cùng quy tắc để
 * chọn đúng bundle, không tự quyết quyền.
 */
export function portalOf(user: AuthUser): Portal {
  return user.level === 1 || user.department_function === "HR" ? "admin" : "crm";
}

/**
 * Dang nhap bang Google ID token.
 *
 * Google ID token do frontend lay tu Google Identity Services. Backend xac
 * minh chu ky, audience va issuer (khong phai frontend).
 */
export async function loginWithGoogle(idToken: string): Promise<AuthUser> {
  const response = await apiFetch<LoginResponse>("/auth/google", {
    method: "POST",
    body: JSON.stringify({ id_token: idToken }),
  });
  setToken(response.access_token);
  return response.user;
}

/**
 * Dang nhap bang email va mat khau.
 *
 * Luong nay bo sung cho dang nhap Google. Sau khi ho so duoc phe duyet va
 * nhan vien dat mat khau qua link trong thong bao, ho co the chon dang nhap
 * bang ca hai cach.
 *
 * Backend bam mat khau bang argon2id (`services/iam/internal/platform/password`).
 * Thong bao loi khong phan biet "sai email" voi "sai mat khau", nen frontend
 * hien thi nguyen van thong bao tu server.
 */
export async function loginWithPassword(
  email: string,
  password: string,
): Promise<AuthUser> {
  const response = await apiFetch<LoginResponse>("/auth/login-password", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
  setToken(response.access_token);
  return response.user;
}

/**
 * Dat mat khau cho ho so vua duoc phe duyet.
 *
 * Token lay tu link trong thong bao "dat mat khau". Token dung mot lan, het
 * han sau 7 ngay.
 */
export async function setupPassword(
  token: string,
  password: string,
): Promise<AuthUser> {
  const response = await apiFetch<{ success: boolean; user: AuthUser }>(
    "/auth/setup-password",
    {
      method: "POST",
      body: JSON.stringify({ token, password }),
    },
  );
  return response.user;
}

/**
 * Dang ky nhan su moi bang Google va link moi.
 *
 * Link moi do cap quan ly tao (`POST /api/v1/invitations`) va chia se cho
 * nhan su. Nhan su mo link, dang ky bang Google, va ho so duoc dua vao hang
 * cho duyet bo phan.
 *
 * Luong nay KHONG tao token dang nhap: ho so con o trang thai cho duyet, cho
 * nen nhan su chua the dang nhap. Sau khi duyet, he thong tu dong gui thong
 * bao "dat mat khau" de nhan su chon cach dang nhap.
 *
 * `inviteToken` la secret cua link moi — chi gui len, khong ghi ra log.
 */
export async function signupWithInvite(
  idToken: string,
  inviteToken: string,
): Promise<AuthUser> {
  const response = await apiFetch<{ user: AuthUser; message: string }>(
    "/invitations/accept",
    {
      method: "POST",
      body: JSON.stringify({ id_token: idToken, invite_token: inviteToken }),
    },
  );
  return response.user;
}

/**
 * Dang nhap phat trien bang email, khong can Google ID token.
 *
 * Chi hoat dong khi backend bat `IAM_DEV_LOGIN_ENABLED=true`. Backend tra 404
 * neu khong bat, nen frontend co the hien luon form nay o moi truong va
 * nguoi dung se thay thong bao "khong co endpoint".
 *
 * KHONG dung endpoint nay o moi truong that. No khong xac thuc gi ca.
 */
export async function loginWithDev(email: string): Promise<AuthUser> {
  const response = await apiFetch<LoginResponse>("/auth/dev", {
    method: "POST",
    body: JSON.stringify({ email }),
  });
  setToken(response.access_token);
  return response.user;
}

/** Nhanh process hien tai. Tra null khi chua dang nhap. */
export async function fetchMe(): Promise<AuthUser | null> {
  if (getToken() === null) {
    return null;
  }
  try {
    return await apiFetch<AuthUser>("/me");
  } catch {
    return null;
  }
}

/**
 * Đăng xuất: thu hồi phiên ở backend rồi xoá token phía trình duyệt.
 *
 * Backend tăng `token_version` nên mọi access token đang cầu trở nên không
 * hợp lệ, kể cả token đã sao chép sang máy khác. Xoá token phía trình duyệt
 * là bước cuối, không phải bước duy nhất.
 *
 * Lỗi khi gọi API không chặn đăng xuất: nếu mạng hỏng, người dùng vẫn cần
 * thoát khỏi giao diện.
 */
export async function logout(): Promise<void> {
  try {
    if (getToken() !== null) {
      await apiFetch("/session/logout", { method: "POST" });
    }
  } catch {
    // Bỏ qua lỗi mạng: đăng xuất phía trình duyệt vẫn phải diễn ra.
  } finally {
    clearToken();
  }
}

/**
 * Lam moi access token bang refresh token.
 *
 * Refresh token nam trong cookie `HttpOnly` nen `fetch` tu dong gui kem —
 * frontend khong can (va khong duoc) doc secret do.
 *
 * Backend xoay vong refresh token: moi lan lam moi lai duoc cap token moi va
 * cookie duoc thay the. Neu refresh token da tung duoc dung bi trinh lai (bi
 * copy), backend thu hoi ca ho phien va tra 401 — luc do frontend phai
 * dieu huong ve trang dang nhap.
 */
export async function refreshSession(): Promise<boolean> {
  try {
    // Dung `refreshOnce` cua client de khong xay ra vong lap vo han: yeu cau
    // refresh tra 401 se khong duoc thu lai bang yeu cau refresh khac.
    const refreshed = await refreshOnce();
    if (!refreshed) {
      clearToken();
    }
    return refreshed;
  } catch {
    clearToken();
    return false;
  }
}
