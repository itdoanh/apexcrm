import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { apiFetch, getToken, refreshOnce, setToken } from "./client";

/**
 * Kiem tra co gia han access token (auto-refresh) cua frontend.
 *
 * Access token song 15 phut. Khi het han, backend tra 401. Neu frontend khong
 * tu lam moi token, nguoi dung bi duong ve trang dang nhap dù phien van con
 * hop le (refresh token con trong cookie). Co nay dung yeu cau `yeucau.md`
 * §5.4: frontend phai lam moi token duoc, khong bat nguoi dung dang nhap lai.
 *
 * Mock trong file nay dong vai backend: kiem tra access token hien han, xoay
 * vong refresh token va phat hien reuse (lan refresh thu hai voi cookie cu
 * tra 401 nhu that).
 */

/** Token access token dang co hieu luc. */
let validAccessToken = "token-dau-tien";
/** So lan frontend goi `POST /session/refresh`. */
let refreshCalls = 0;
/** Lan refresh gan nhat co dung cookie cu hay khong (mo phong reuse). */
let lastRefreshUsedStaleCookie = false;
/** Cookie refresh token browser dang giu. */
let refreshCookie = "refresh-hieu-luc";
/** Token access token ma cac request da gui. */
let sentTokens: (string | null)[] = [];

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

/**
 * Doc header tu `RequestInit`.
 *
 * `init.headers` co the la `Headers` (tu `apiFetch`) hoac object thuan (tu
 * `refreshAccessToken`), nen phai xu ly ca hai.
 */
function headerOf(init: RequestInit | undefined, name: string): string | null {
  const headers = init?.headers;
  if (headers === undefined) {
    return null;
  }
  if (headers instanceof Headers) {
    return headers.get(name);
  }
  const record = headers as Record<string, string>;
  const found = Object.entries(record).find(
    ([key]) => key.toLowerCase() === name.toLowerCase(),
  );
  return found === undefined ? null : found[1];
}

beforeEach(() => {
  validAccessToken = "token-dau-tien";
  refreshCalls = 0;
  lastRefreshUsedStaleCookie = false;
  refreshCookie = "refresh-hieu-luc";
  sentTokens = [];
  sessionStorage.clear();
  localStorage.clear();

  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
      const full = String(url);
      const auth = headerOf(init, "Authorization") ?? "";
      const token = auth.startsWith("Bearer ") ? auth.slice(7) : null;
      sentTokens.push(token);

      if (full.includes("/session/refresh")) {
        refreshCalls += 1;
        // Lan refresh thu hai tro di se dua cookie da xoay vong -> backend
        // phat hien reuse va tra 401.
        if (refreshCalls > 1) {
          lastRefreshUsedStaleCookie = true;
          return jsonResponse(401, { code: "PHIEN_KHONG_HOP_LE" });
        }
        refreshCookie = `refresh-moi-${refreshCalls}`;
        validAccessToken = `token-moi-${refreshCalls}`;
        return jsonResponse(200, {
          access_token: validAccessToken,
          token_type: "Bearer",
          expires_in: 900,
        });
      }

      if (token !== validAccessToken) {
        return jsonResponse(401, { code: "unauthorized" });
      }
      return jsonResponse(200, { ok: true, refresh_cookie: refreshCookie });
    }),
  );
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("auto-refresh access token", () => {
  it("goi lai yeu cau bang token moi khi access token het han", async () => {
    setToken("token-het-han");

    const result = await apiFetch<{ ok: boolean }>("/me");

    expect(result.ok).toBe(true);
    expect(getToken()).toBe("token-moi-1");
    expect(refreshCalls).toBe(1);
  });

  it("chi xoay vong refresh token mot lan khi nhieu yeu cau cung tra 401", async () => {
    setToken("token-het-han");

    const [a, b] = await Promise.all([
      apiFetch<{ ok: boolean }>("/me"),
      apiFetch<{ ok: boolean }>("/me"),
    ]);

    expect(a.ok).toBe(true);
    expect(b.ok).toBe(true);
    // Chi 1 lan xoay vong refresh token cho ca 2 yeu cau song song.
    expect(refreshCalls).toBe(1);
    // Khong co lan refresh thu hai => khong kich hoat co che phat hien reuse.
    expect(lastRefreshUsedStaleCookie).toBe(false);
  });

  it("khong goi refresh khi yeu cau khong phai 401", async () => {
    setToken(validAccessToken);

    await expect(
      apiFetch("/me", { method: "POST", body: "x" }),
    ).resolves.toBeDefined();
    expect(refreshCalls).toBe(0);
  });

  it("khong refresh vo han khi refresh token da bi thu hoi", async () => {
    setToken("token-het-han");
    // Refresh luon tra 401 -> phai dung lai ngay, khong vong lap.
    const original = globalThis.fetch;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string | URL | Request, init?: RequestInit) => {
        if (String(url).includes("/session/refresh")) {
          refreshCalls += 1;
          return jsonResponse(401, { code: "PHIEN_KHONG_HOP_LE" });
        }
        return original(url, init);
      }),
    );

    await expect(apiFetch("/me")).rejects.toThrow();

    expect(refreshCalls).toBe(1);
    expect(getToken()).toBeNull();
  });

  it("gui kem device id va yeu cau gui cookie", async () => {
    setToken(validAccessToken);

    await apiFetch("/me");

    const mock = globalThis.fetch as unknown as {
      mock: { calls: [string, RequestInit][] };
    };
    const init = mock.mock.calls[0]?.[1];
    expect(init).toBeDefined();
    expect(headerOf(init, "X-Device-Id")).not.toBeNull();
    expect(init?.credentials).toBe("include");
  });
});

describe("refreshOnce", () => {
  it("true khi backend cap access token moi", async () => {
    const ok = await refreshOnce();

    expect(ok).toBe(true);
    expect(getToken()).toBe("token-moi-1");
  });

  it("false khi refresh token da bi thu hoi", async () => {
    refreshCalls = 1; // lan tiep theo se bi backend tu choi
    const ok = await refreshOnce();

    expect(ok).toBe(false);
    expect(getToken()).toBeNull();
  });
});
