/**
 * API quản trị ma trận quyền và tính năng.
 *
 * Nguồn sự thật: `services/iam/internal/transport/httpapi/user_capability.go`
 * (`/api/v1/capabilities/catalog`, `/api/v1/capabilities/scope`,
 * `/api/v1/user-capabilities/{id}`).
 *
 * Yêu cầu người dùng: "Admin có thể bật tắt mọi chức năng chi tiết toàn cây
 * hay từng acc. Ví dụ có thể tắt phần kinh doanh thì cả cấp đó hoặc cả cây
 * hoặc những cấp được chọn hoặc những acc được chọn sẽ không thấy phần đó
 * nữa, tương tự với mọi phần".
 *
 * Ba phạm vi được backend hỗ trợ: `TREE` (toàn cây), `NODE` (theo nút tổ
 * chức) và `USERS` (theo tài khoản được chọn).
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Phạm vi áp dụng một thay đổi quyền. */
export type CapabilityScope = "TREE" | "NODE" | "USERS";

/** Tác động của một bản ghi cấp quyền. */
export type CapabilityEffect = "GRANT" | "DENY";

/** Một module chức năng kèm các quyền hành động thuộc về nó. */
export interface CapabilityModule {
  code: string;
  label: string;
  description: string;
  capabilities: string[];
}

/** Danh mục quyền và module do backend trả về. */
export interface CapabilityCatalog {
  capabilities: string[];
  modules: CapabilityModule[];
}

/** Một quyền gán trực tiếp cho một tài khoản. */
export interface UserCapabilityGrant {
  capability: string;
  effect: CapabilityEffect;
}

/** Trạng thái quyền của một tài khoản, đã giải quyết đủ ba tầng. */
export interface UserCapabilityView {
  user_id: string;
  full_name: string;
  employee_code: string;
  org_path: string;
  /** Quyền gán trực tiếp cho tài khoản này. */
  direct: UserCapabilityGrant[];
  /** Bản đồ quyền cuối cùng của tài khoản. */
  effective: Record<string, boolean>;
  /** Nguồn quyết định của từng quyền: "user", "node", "tree" hoặc "default". */
  sources: Record<string, string>;
  /** Danh mục quyền người quản lý được bật. */
  available: string[];
}

/** Trạng thái của một quyền ở một phạm vi. */
export interface ScopeCapabilityState {
  capability: string;
  /** "GRANT", "DENY" hoặc rỗng (không có bản ghi trực tiếp). */
  effect: CapabilityEffect | "";
}

/** Trạng thái quyền của một mục trong phạm vi. */
export interface ScopeCapabilityEntry {
  scope: CapabilityScope;
  org_node_id: number;
  user_id: string;
  label: string;
  capabilities: ScopeCapabilityState[];
}

/** Trạng thái quyền của một phạm vi. */
export interface ScopeCapabilityView {
  scope: CapabilityScope;
  entries: ScopeCapabilityEntry[];
}

/** Kết quả áp dụng quyền theo phạm vi. */
export interface ApplyCapabilityScopeResult {
  scope: CapabilityScope;
  capability: string;
  effect: CapabilityEffect | "";
  affected_user_ids: string[];
  affected_count: number;
}

export const CAPABILITY_CATALOG_QUERY_KEY = [
  "iam",
  "capabilities",
  "catalog",
] as const;
export const USER_CAPABILITIES_QUERY_KEY = [
  "iam",
  "user-capabilities",
] as const;

/** Tải danh mục quyền và module. */
export function useCapabilityCatalog() {
  return useQuery({
    queryKey: CAPABILITY_CATALOG_QUERY_KEY,
    queryFn: () => apiFetch<CapabilityCatalog>("/capabilities/catalog"),
    staleTime: 5 * 60_000,
  });
}

/** Tải trạng thái quyền của một tài khoản. */
export function useUserCapabilities(userId: string | null) {
  return useQuery({
    queryKey: [...USER_CAPABILITIES_QUERY_KEY, userId],
    queryFn: () =>
      apiFetch<UserCapabilityView>(`/user-capabilities/${userId ?? ""}`),
    enabled: typeof userId === "string" && userId.length > 0,
    staleTime: 30_000,
  });
}

/**
 * Bật, tắt hoặc xoá một quyền cho một tài khoản.
 *
 * `effect` rỗng nghĩa là xoá cấu hình: tài khoản trở về trạng thái kế
 * thừa từ nút tổ chức.
 */
export function useSetUserCapability() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      userId,
      capability,
      effect,
    }: {
      userId: string;
      capability: string;
      effect: CapabilityEffect | "";
    }) =>
      apiFetch<UserCapabilityView>(`/user-capabilities/${userId}`, {
        method: "PUT",
        body: JSON.stringify({ capability, effect }),
      }),
    onSuccess: (data) => {
      void queryClient.invalidateQueries({
        queryKey: USER_CAPABILITIES_QUERY_KEY,
      });
      // Manifest của chính người dùng cũng đổi theo quyền.
      void queryClient.invalidateQueries({ queryKey: ["iam", "manifest"] });
      return data;
    },
  });
}

/**
 * Đọc trạng thái quyền gán trực tiếp của một phạm vi.
 *
 * Giao diện dùng để hiển thị công tắc bật/tắt đúng trạng thái hiện tại.
 */
export function useScopeCapabilities(
  scope: CapabilityScope,
  orgNodeIds: number[],
  userIds: string[],
  enabled = true,
) {
  return useQuery({
    queryKey: [
      ...USER_CAPABILITIES_QUERY_KEY,
      "scope",
      scope,
      [...orgNodeIds].sort((a, b) => a - b),
      [...userIds].sort(),
    ],
    queryFn: () => {
      const params = new URLSearchParams();
      params.set("scope", scope);
      if (orgNodeIds.length > 0) {
        params.set("org_node_ids", orgNodeIds.join(","));
      }
      if (userIds.length > 0) {
        params.set("user_ids", userIds.join(","));
      }
      return apiFetch<ScopeCapabilityView>(`/capabilities/scope?${params.toString()}`);
    },
    enabled,
    staleTime: 30_000,
  });
}

/**
 * Gán hoặc thu quyền theo phạm vi: toàn cây, theo nút tổ chức hoặc theo danh
 * sách tài khoản được chọn.
 */
export function useApplyCapabilityScope() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      scope,
      orgNodeIds,
      userIds,
      capability,
      effect,
    }: {
      scope: CapabilityScope;
      orgNodeIds?: number[];
      userIds?: string[];
      capability: string;
      effect: CapabilityEffect | "";
    }) =>
      apiFetch<ApplyCapabilityScopeResult>("/capabilities/scope", {
        method: "POST",
        body: JSON.stringify({
          scope,
          org_node_ids: orgNodeIds ?? [],
          user_ids: userIds ?? [],
          capability,
          effect,
        }),
      }),
    onSuccess: () => {
      void queryClient.invalidateQueries({
        queryKey: USER_CAPABILITIES_QUERY_KEY,
      });
      void queryClient.invalidateQueries({ queryKey: ["iam", "manifest"] });
      void queryClient.invalidateQueries({ queryKey: ["iam", "node-capabilities"] });
      void queryClient.invalidateQueries({ queryKey: ["iam", "org-nodes"] });
    },
  });
}
