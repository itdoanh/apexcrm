import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  clearToken,
  getToken,
  setToken,
} from "./client";
import {
  clearAdminToken,
  getAdminToken,
  setAdminToken,
} from "./admin-client";

/**
 * Kiem tra tach biet hai loai access token.
 *
 * `yeucau.md` §2.1 (Strict Identity Separation) yeu cau token tai khoan
 * nghiep vu va token tai khoan Quan tri He thong tach biet hoan toan:
 *
 *   - Token nghiep vu: issuer `apex-iam`, audience `apex-crm-api`.
 *   - Token quan tri: issuer `apex-admin-system`, audience `apex-admin-api`.
 *
 * Gateway chan hai chieu: token quan tri khong goi duoc route nghiep vu (403),
 * token nghiep vu khong goi duoc route `/api/v1/admin/*` (401).
 *
 * LOI DA TUNG XAY RA: ca hai loai token cung luu vao mot khoa
 * `sessionStorage` (`apex.access_token`). He qua:
 *
 *   1. Dang nhap System Admin ghi de token nghiep vu.
 *   2. `AdminShell` tai manifest bang token quan tri -> **403**.
 *   3. `useNotifySocket` mo WebSocket bang token quan tri -> **401**, client
 *      reconnect lien tuc -> hang loat loi "WebSocket is closed before the
 *      connection is established".
 *   4. Tao link dang ky (`POST /api/v1/invitations`) -> **403**.
 *
 * File nay khoa lai hanh vi tach biet: hai khoa luu trong `sessionStorage`
 * phai la hai khoa khac nhau, va xoa mot loai khong xoa loai kia.
 */

describe("Tach biet token nghiep vu va token quan tri", () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  afterEach(() => {
    sessionStorage.clear();
    vi.restoreAllMocks();
  });

  it("luu hai loai token o hai khoa sessionStorage khac nhau", () => {
    setToken("token-nghiep-vu");
    setAdminToken("token-quan-tri");

    expect(getToken()).toBe("token-nghiep-vu");
    expect(getAdminToken()).toBe("token-quan-tri");
  });

  it("xoa token nghiep vu khong xoa token quan tri", () => {
    setToken("token-nghiep-vu");
    setAdminToken("token-quan-tri");

    clearToken();

    expect(getToken()).toBeNull();
    // Token quan tri phai con nguyen: dang nhap quang tri van hop le.
    expect(getAdminToken()).toBe("token-quan-tri");
  });

  it("xoa token quan tri khong xoa token nghiep vu", () => {
    setToken("token-nghiep-vu");
    setAdminToken("token-quan-tri");

    clearAdminToken();

    expect(getAdminToken()).toBeNull();
    // Token nghiep vu phai con nguyen: dang nhap CEO/HR van hop le.
    expect(getToken()).toBe("token-nghiep-vu");
  });

  it("khoa rieng: ghi token quan tri khong ghi de token nghiep vu", () => {
    setToken("token-nghiep-vu");

    setAdminToken("token-quan-tri");

    expect(getToken()).toBe("token-nghiep-vu");
    expect(getAdminToken()).toBe("token-quan-tri");
  });

  it("doc token quan tri khong tra ve token nghiep vu", () => {
    setToken("token-nghiep-vu");

    // `getAdminToken` phai tra null khi chi co token nghiep vu trong
    // sessionStorage. Neu tra ve token nghiep vu, trang System Admin se goi
    // `/api/v1/admin/*` bang token nghiep vu -> 401.
    expect(getAdminToken()).toBeNull();
  });

  it("doc token nghiep vu khong tra ve token quan tri", () => {
    setAdminToken("token-quan-tri");

    // `getToken` phai tra null khi chi co token quan tri. Neu tra ve token
    // quan tri, khung nghiep vu se tai manifest bang token quan tri -> 403.
    expect(getToken()).toBeNull();
  });
});
