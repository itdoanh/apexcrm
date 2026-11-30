import { apiFetch, setToken, clearToken, getToken } from "@/shared/api/client";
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
 * Xac dinh cong cua nguoi dung.
 *
 * `department_function` cho biet nguoi dung thuoc khoi nao. System Admin
 * Portal chi dung cho quan tri he thong (yeucau.md §2.1). Backend la noi
 * quyet dinh quyen, frontend chi dung thong tin nay de chon dung bundle.
 */
export function portalOf(user: AuthUser): Portal {
  return user.department_function === "SYSTEM_ADMIN" ? "admin" : "crm";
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

/** Dang xuat: xoa token phia trinh duyet. */
export function logout(): void {
  clearToken();
}
