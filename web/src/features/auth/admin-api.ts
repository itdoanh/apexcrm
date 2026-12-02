import { adminFetch, setAdminToken, clearAdminToken } from "@/shared/api/admin-client";

/**
 * Client dang nhap System Admin (2FA).
 *
 * Luong dang nhap System Admin KHAC luong cua tai khoan nghiep vu:
 *
 *   - Tai khoan nghiep vu: Google ID token, 1 buoc, issuer `apex-iam`.
 *   - Tai khoan System Admin: email + mat khau (argon2id), 2 buoc, kem ma TOTP
 *     (RFC 6238), issuer `apex-admin-system`.
 *
 * Hai loai token tach biet hoan toan (`yeucau.md` §2.1). Gateway chan hai chieu:
 * token quan tri khong goi duoc route nghiep vu, va token nghiep vu khong goi
 * duoc route `/api/v1/admin/*`.
 *
 * API (`services/iam/internal/transport/httpapi/admin.go`):
 *   - `POST /api/v1/admin/auth/login` — buoc 1: email + mat khau -> `PASSWORD_OK`.
 *   - `POST /api/v1/admin/auth/login` — buoc 2: them `totp_code` -> `COMPLETE`.
 */

/** Ho so tai khoan quan tri, khong chua mat khau hay bi mat TOTP da ma hoa. */
export interface SystemAdmin {
  id: string;
  email: string;
  full_name: string;
  is_active: boolean;
  /** 2FA da bat. */
  totp_enabled: boolean;
  /** 2FA da duoc xac nhan (da quet ma QR va nhap ma dung mot lan). */
  totp_confirmed: boolean;
  last_login_at?: string;
}

/** Giai doan cua luong dang nhap. */
export type AdminLoginStage = "PASSWORD_OK" | "COMPLETE";

export interface AdminLoginResponse {
  stage: AdminLoginStage;
  /** Co mat khi `stage` la `COMPLETE`. */
  access_token?: string;
  token_type?: string;
  expires_in?: number;
  admin: SystemAdmin;
  /**
   * Bi mat TOTP dang ban ro. Chi co mat khi tai khoan CHUA thiet lap 2FA.
   *
   * Day la lan duy nhat secret duoc tra ve dang ro, de nguoi dung quet ma QR.
   * Cac lan sau server khong tra lai.
   */
  totp_secret?: string;
  /** URI `otpauth://` cho QR. */
  totp_provisioning_uri?: string;
}

/**
 * Buoc 1: kiem tra mat khau.
 *
 * Tra ve phan hoi cua server de client biet phai nhap ma TOTP hay can quet
 * ma QR moi. Khong luu token o buoc nay — server chua cap.
 */
export async function adminLoginPassword(
  email: string,
  password: string,
): Promise<AdminLoginResponse> {
  return await adminFetch<AdminLoginResponse>("/admin/auth/login", {
    method: "POST",
    body: JSON.stringify({ email, password }),
  });
}

/**
 * Buoc 2: xac nhan ma TOTP.
 *
 * Server cap access token khi ma dung. Token luu vao khoa `sessionStorage` RIENG
 * cho tai khoan quan tri (`apex.admin.access_token`), khong dung chung khoa voi
 * token nghiep vu. Xem `web/src/shared/api/admin-client.ts` de biet ly do.
 */
export async function adminLoginTOTP(
  email: string,
  password: string,
  totpCode: string,
): Promise<AdminLoginResponse> {
  const response = await adminFetch<AdminLoginResponse>("/admin/auth/login", {
    method: "POST",
    body: JSON.stringify({ email, password, totp_code: totpCode }),
  });
  if (response.stage === "COMPLETE" && response.access_token !== undefined) {
    setAdminToken(response.access_token);
  }
  return response;
}

/** Ho so tai khoan quan tri dang dang nhap. */
export async function fetchAdminMe(): Promise<SystemAdmin | null> {
  try {
    return await adminFetch<SystemAdmin>("/admin/me");
  } catch {
    return null;
  }
}

/**
 * Doi mat khau cua tai khoan quan tri.
 *
 * Backend tang so thu tu phien sau khi doi, nen moi phien dang mo deu bi thu hoi.
 */
export async function adminChangePassword(
  currentPassword: string,
  newPassword: string,
): Promise<void> {
  await adminFetch("/admin/auth/password", {
    method: "POST",
    body: JSON.stringify({
      current_password: currentPassword,
      new_password: newPassword,
    }),
  });
}

/**
 * Sinh lai bi mat TOTP.
 *
 * Dung khi nguoi dung doi dien thoai va mat ung dung Authenticator. Moi phien
 * dang mo deu bi thu hoi, lan dang nhap sau se yeu cau quet ma QR moi.
 */
export async function adminResetTOTP(): Promise<{
  totp_secret: string;
  totp_provisioning_uri: string;
}> {
  return await adminFetch<{
    totp_secret: string;
    totp_provisioning_uri: string;
  }>("/admin/auth/totp/reset", { method: "POST" });
}

/**
 * Cấu hình thời gian lưu trữ đăng nhập mà System Admin đọc được.
 *
 * Dùng `adminFetch` vì route `/api/v1/admin/session-settings` chỉ nhận token
 * quản trị (`yeucau.md` §2.1).
 */
export async function adminSessionSettings(): Promise<{
  staff_session_days: number;
  admin_session_days: number;
  min_session_days: number;
  max_session_days: number;
  updated_at?: string;
}> {
  return await adminFetch("/admin/session-settings");
}

/**
 * System Admin đổi được cả hạn của tài khoản nhân sự lẫn hạn của tài khoản
 * quản trị.
 */
export async function adminSaveSessionSettings(input: {
  staff_session_days: number;
  admin_session_days: number;
}): Promise<void> {
  await adminFetch("/admin/session-settings", {
    method: "PUT",
    body: JSON.stringify(input),
  });
}

/** Dang xuat tai khoan quan tri. */
export async function adminLogout(): Promise<void> {
  try {
    await adminFetch("/admin/auth/logout", { method: "POST" });
  } catch {
    // Bo qua loi mang: dang xuat phia trinh duyet van phai dien ra.
  } finally {
    clearAdminToken();
  }
}

// ---------------------------------------------------------------------------
// Tổng quan hệ thống: quản lý công ty và tài khoản System Admin.
//
// Phần này là "quản lý mọi thứ" của System Admin (`yeucau.md` §2.1), tách
// hoàn toàn khỏi cổng quản trị nghiệp vụ dành cho Tổng Giám Đốc: mỗi
// công ty là một cây tổ chức do một Tổng Giám Đốc làm nút gốc, và Tổng Giám
// Đốc chỉ quản lý công ty của mình.
// ---------------------------------------------------------------------------

/** Số đo toàn hệ thống cho bảng điều khiển System Admin. */
export interface SystemOverview {
  /** Số công ty (cây tổ chức) đang vận hành. */
  tree_count: number;
  /** Số Tổng Giám Đốc đang hoạt động. */
  ceo_active_count: number;
  /** Số nhân sự đang hoạt động. */
  personnel_count: number;
  /** Số nhân sự đã nghỉ việc. */
  personnel_inactive_count: number;
  /** Số tài khoản System Admin. */
  admin_count: number;
  /** Số tài khoản System Admin còn hoạt động. */
  admin_active_count: number;
  /** Số tài khoản System Admin chưa xác nhận 2FA. */
  admin_pending_totp: number;
}

/** Hồ sơ Tổng Giám Đốc của một công ty. */
export interface TreeRootUser {
  id: string;
  full_name: string;
  email: string;
  employee_code?: string;
  status: string;
  department?: string;
  level: number;
  level_code?: string;
  activated_at?: string;
}

/** Tổng quan một công ty (cây tổ chức). */
export interface TreeOverview {
  id: number;
  code: string;
  name: string;
  /** Còn ở chế độ khởi tạo: CEO tự tạo và tự duyệt cấp dưới. */
  is_bootstrap_mode: boolean;
  headcount: number;
  node_count: number;
  root_user: TreeRootUser;
}

/** Đọc số đo toàn hệ thống. */
export async function adminOverview(): Promise<SystemOverview> {
  return await adminFetch<SystemOverview>("/admin/overview");
}

/** Đọc danh sách công ty kèm Tổng Giám Đốc gốc. */
export async function adminListTrees(): Promise<TreeOverview[]> {
  const response = await adminFetch<{ trees: TreeOverview[] }>("/admin/trees");
  return response.trees;
}

/** Kết quả tạo công ty mới. */
export interface CreatedTree {
  tree: {
    id: number;
    code: string;
    name: string;
    is_bootstrap_mode: boolean;
  };
  root_user: {
    id: string;
    full_name: string;
    email: string;
    employee_code: string;
    level: number;
    level_code: string;
    department: string;
    status: string;
  };
  /** CEO đã có mật khẩu để đăng nhập, hay phải đặt mật khẩu qua thông báo. */
  password_set: boolean;
}

/**
 * Tạo công ty mới kèm tài khoản Tổng Giám Đốc.
 *
 * `password` rỗng nghĩa là CEO sẽ đặt mật khẩu qua link trong thông báo mà
 * hệ thống gửi lúc kích hoạt hồ sơ.
 */
export async function adminCreateTree(input: {
  code: string;
  name: string;
  ceo: { email: string; full_name: string; password?: string };
}): Promise<CreatedTree> {
  return await adminFetch<CreatedTree>("/admin/trees", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

/** Tạo tài khoản System Admin mới. */
export async function adminCreateAdmin(input: {
  email: string;
  full_name: string;
  password: string;
}): Promise<SystemAdmin> {
  const response = await adminFetch<{ admin: SystemAdmin }>("/admin/admins", {
    method: "POST",
    body: JSON.stringify(input),
  });
  return response.admin;
}

/** Bật hoặc khóa tài khoản System Admin. */
export async function adminSetAdminActive(
  id: string,
  isActive: boolean,
): Promise<void> {
  await adminFetch(`/admin/admins/${id}/active`, {
    method: "PUT",
    body: JSON.stringify({ is_active: isActive }),
  });
}

/** Đọc danh sách tài khoản System Admin. */
export async function adminListAdmins(): Promise<SystemAdmin[]> {
  const response = await adminFetch<{ admins: SystemAdmin[] }>("/admin/admins");
  return response.admins;
}

// ---------------------------------------------------------------------------
// Quản trị chi tiết từng cây tổ chức.
//
// System Admin nằm ngoài cây tổ chức (`yeucau.md` §2.1) nên token của nó
// không có `tree_id`. Vì vậy mọi endpoint quản trị cây đều nhận `tree_id`
// trong đường dẫn: `/api/v1/admin/trees/{tree_id}/*`.
//
// Đây là phần "setup tất cả mọi chức năng như tổng giám đốc nhưng đầy đủ
// hơn, chi tiết hơn" mà PO yêu cầu: Admin tùy chỉnh được mọi cây và mọi
// thông số của cây, không bị giới hạn nhánh như CEO.
// ---------------------------------------------------------------------------

/** Một nút tổ chức trong cây, kèm số nhân sự và người quản lý. */
export interface AdminTreeNode {
  id: number;
  tree_id: number;
  /** Đường dẫn ltree: `t1`, `t1.d2`, `t1.d2.b3`… */
  org_path: string;
  node_name: string;
  department_function: string;
  headcount: number;
  manager_user_id?: string;
  manager_full_name?: string;
  manager_employee_code?: string;
}

/** Một hồ sơ nhân sự trong cây. */
export interface AdminTreeUser {
  id: string;
  email: string;
  full_name: string;
  employee_code?: string;
  tree_id: number;
  org_node_id: number;
  org_path: string;
  level: number;
  level_code?: string;
  department_function?: string;
  status: string;
  activated_at?: string;
}

/** Quyền đã giải quyết kế thừa tại một nút. */
export interface CapabilityGrant {
  capability: string;
  effect: string;
  inherited: boolean;
  source_node_id: number;
}

/** Quyền gán trực tiếp tại một nút hoặc một tài khoản. */
export interface DirectCapability {
  capability: string;
  effect: string;
}

/** Trạng thái quyền của một nút tổ chức. */
export interface NodeCapabilityView {
  org_node_id: number;
  org_path: string;
  node_name: string;
  effective: CapabilityGrant[];
  direct: DirectCapability[];
  available: string[];
}

/** Trạng thái quyền của một tài khoản. */
export interface UserCapabilityView {
  user_id: string;
  full_name: string;
  employee_code: string;
  org_path: string;
  direct: DirectCapability[];
  effective: Record<string, boolean>;
  sources: Record<string, string>;
  available: string[];
}

/** Một chính sách phân bổ data. */
export interface AdminDistributionPolicy {
  id: number;
  tree_id: number;
  scope_org_node_id: number;
  scope_org_path: string;
  source_id: number;
  defined_by_user_id: string;
  defined_by_level: number;
  routing_mode: string;
  target_level: number;
  locked_levels: number[];
  allow_subordinate_auto_mode: boolean;
  is_active: boolean;
  targets: { node_id: number; weight: number }[];
}

/** Đọc toàn bộ nút tổ chức của một cây. */
export async function adminListTreeNodes(
  treeId: number,
): Promise<AdminTreeNode[]> {
  const response = await adminFetch<{ org_nodes: AdminTreeNode[] }>(
    `/admin/trees/${treeId}/org-nodes`,
  );
  return response.org_nodes;
}

/** Đọc danh sách nhân sự của một cây. */
export async function adminListTreeUsers(
  treeId: number,
  status?: string,
): Promise<AdminTreeUser[]> {
  const query = status === undefined || status === "" ? "" : `?status=${encodeURIComponent(status)}`;
  const response = await adminFetch<{ users: AdminTreeUser[] }>(
    `/admin/trees/${treeId}/users${query}`,
  );
  return response.users;
}

/** Đọc trạng thái quyền của một nút tổ chức. */
export async function adminGetNodeCapabilities(
  treeId: number,
  nodeId: number,
): Promise<NodeCapabilityView> {
  return await adminFetch<NodeCapabilityView>(
    `/admin/trees/${treeId}/org-nodes/${nodeId}/capabilities`,
  );
}

/**
 * Bật, tắt hoặc xoá một quyền tại một nút.
 *
 * `effect` rỗng nghĩa là xoá cấu hình tại nút, đưa nút về trạng thái kế thừa
 * từ nút cha.
 */
export async function adminSetNodeCapability(
  treeId: number,
  nodeId: number,
  capability: string,
  effect: string,
): Promise<NodeCapabilityView> {
  return await adminFetch<NodeCapabilityView>(
    `/admin/trees/${treeId}/org-nodes/${nodeId}/capabilities`,
    {
      method: "PUT",
      body: JSON.stringify({ capability, effect }),
    },
  );
}

/** Đọc trạng thái quyền của một tài khoản trong cây. */
export async function adminGetUserCapabilities(
  treeId: number,
  userId: string,
): Promise<UserCapabilityView> {
  return await adminFetch<UserCapabilityView>(
    `/admin/trees/${treeId}/user-capabilities/${userId}`,
  );
}

/** Bật, tắt hoặc xoá một quyền cho một tài khoản trong cây. */
export async function adminSetUserCapability(
  treeId: number,
  userId: string,
  capability: string,
  effect: string,
): Promise<UserCapabilityView> {
  return await adminFetch<UserCapabilityView>(
    `/admin/trees/${treeId}/user-capabilities/${userId}`,
    {
      method: "PUT",
      body: JSON.stringify({ capability, effect }),
    },
  );
}

/** Đọc danh sách chính sách phân bổ của một cây. */
export async function adminListTreeDistributionPolicies(
  treeId: number,
): Promise<AdminDistributionPolicy[]> {
  const response = await adminFetch<{ data: AdminDistributionPolicy[] }>(
    `/admin/trees/${treeId}/distribution/policies`,
  );
  return response.data;
}

/** Ghi chính sách phân bổ cho một cây. */
export async function adminUpsertTreeDistributionPolicy(
  treeId: number,
  input: {
    scope_org_node_id: number;
    source_id: number;
    routing_mode: string;
    target_level: number;
    locked_levels?: number[];
    allow_subordinate_auto_mode?: boolean;
    is_active?: boolean;
    targets?: { node_id: number; weight: number }[];
  },
): Promise<AdminDistributionPolicy> {
  return await adminFetch<AdminDistributionPolicy>(
    `/admin/trees/${treeId}/distribution/policies`,
    {
      method: "POST",
      body: JSON.stringify({
        locked_levels: [],
        allow_subordinate_auto_mode: false,
        is_active: true,
        targets: [],
        ...input,
      }),
    },
  );
}

/** Xoá một chính sách phân bổ của cây. */
export async function adminDeleteTreeDistributionPolicy(
  treeId: number,
  policyId: number,
): Promise<void> {
  await adminFetch(`/admin/trees/${treeId}/distribution/policies/${policyId}`, {
    method: "DELETE",
  });
}

/** Bật hoặc tắt một cờ tính năng của nút tổ chức. */
export async function adminSetNodeFeatureFlag(
  treeId: number,
  nodeId: number,
  key: string,
  enabled: boolean,
): Promise<void> {
  await adminFetch(
    `/admin/trees/${treeId}/org-nodes/${nodeId}/feature-flags/${key}`,
    {
      method: "PUT",
      body: JSON.stringify({ enabled }),
    },
  );
}

/** Bật hoặc tắt chế độ khởi tạo của cây. */
export async function adminSetTreeBootstrap(
  treeId: number,
  enabled: boolean,
): Promise<void> {
  await adminFetch(`/admin/trees/${treeId}/bootstrap`, {
    method: "PUT",
    body: JSON.stringify({ enabled }),
  });
}

// ---------------------------------------------------------------------------
// Dữ liệu lead, hoa hồng và phễu chuyển đổi theo cây.
//
// Yêu cầu của PO (phiên 38): System Admin phải "xem được cả lead/data khách
// hàng và báo cáo hoa hồng" của mọi cây.
//
// Ranh giới PII: số điện thoại luôn ở dạng đã che (`phone_masked`). Tầng quản
// trị chỉ đọc, không có endpoint ghi dữ liệu khách hàng.
// ---------------------------------------------------------------------------

/** Một dòng lead mà System Admin xem được. */
export interface AdminTreeLead {
  id: string;
  tree_id: number;
  /** Số điện thoại đã che. Không bao giờ có số thô. */
  phone_masked: string;
  alias_name: string;
  source_code: string;
  source_id?: number | null;
  status: string;
  owner_user_id: string;
  owner_org_path: string;
  is_in_pool: boolean;
  pool_org_path: string;
  is_converted_customer: boolean;
  is_orphan_hold: boolean;
  orphan_hold_user_id: string;
  created_at: string;
  updated_at: string;
}

/** Một dòng sổ cái hoa hồng mà System Admin xem được. */
export interface AdminTreeCommission {
  id: string;
  tree_id: number;
  user_id: string;
  stream: string;
  reference: string;
  description: string;
  amount: string;
  currency: string;
  formula: string;
  status: string;
  period: string;
  occurred_at: string;
  created_at: string;
}

/** Số liệu phễu chuyển đổi của một cây. */
export interface AdminTreeFunnel {
  tree_id: number;
  total_leads: number;
  reached_out: number;
  learned: number;
  deposited: number;
  converted: number;
  opened_account: number;
  traded: number;
  total_spend: string;
  total_revenue: string;
}

/** Một trang lead của cây, kèm tổng số và con trỏ trang sau. */
export interface AdminTreeLeadPage {
  tree_id: number;
  leads: AdminTreeLead[];
  total: number;
  next_cursor: string;
}

/** Đọc một trang lead của một cây. */
export async function adminListTreeLeads(
  treeId: number,
  options?: {
    status?: string;
    sourceId?: number;
    cursor?: string;
    limit?: number;
  },
): Promise<AdminTreeLeadPage> {
  const query = new URLSearchParams();
  if (options?.status !== undefined && options.status !== "") {
    query.set("status", options.status);
  }
  if (options?.sourceId !== undefined && options.sourceId > 0) {
    query.set("source_id", String(options.sourceId));
  }
  if (options?.cursor !== undefined && options.cursor !== "") {
    query.set("cursor", options.cursor);
  }
  if (options?.limit !== undefined && options.limit > 0) {
    query.set("limit", String(options.limit));
  }
  const suffix = query.toString() === "" ? "" : `?${query.toString()}`;
  return await adminFetch<AdminTreeLeadPage>(
    `/admin/trees/${treeId}/leads${suffix}`,
  );
}

/** Đọc sổ cái hoa hồng của một cây. */
export async function adminListTreeCommissions(
  treeId: number,
  options?: { userId?: string; stream?: string; period?: string },
): Promise<AdminTreeCommission[]> {
  const query = new URLSearchParams();
  if (options?.userId !== undefined && options.userId !== "") {
    query.set("user_id", options.userId);
  }
  if (options?.stream !== undefined && options.stream !== "") {
    query.set("stream", options.stream);
  }
  if (options?.period !== undefined && options.period !== "") {
    query.set("period", options.period);
  }
  const suffix = query.toString() === "" ? "" : `?${query.toString()}`;
  const response = await adminFetch<{ commissions: AdminTreeCommission[] }>(
    `/admin/trees/${treeId}/commissions${suffix}`,
  );
  return response.commissions;
}

/** Đọc số liệu phễu chuyển đổi của một cây. */
export async function adminGetTreeFunnel(
  treeId: number,
  options?: { sourceId?: number; from?: string; to?: string },
): Promise<AdminTreeFunnel> {
  const query = new URLSearchParams();
  if (options?.sourceId !== undefined && options.sourceId > 0) {
    query.set("source_id", String(options.sourceId));
  }
  if (options?.from !== undefined && options.from !== "") {
    query.set("from", options.from);
  }
  if (options?.to !== undefined && options.to !== "") {
    query.set("to", options.to);
  }
  const suffix = query.toString() === "" ? "" : `?${query.toString()}`;
  return await adminFetch<AdminTreeFunnel>(
    `/admin/trees/${treeId}/funnel${suffix}`,
  );
}

// ---------------------------------------------------------------------------
// Trạng thái và luật SLA theo cây.
//
// Cấu hình này thuộc sở hữu của service Lead, nên IAM làm cầu nối: tra mã Tổng
// Giám Đốc của cây rồi truyền xuống, để khoá ngoại tới bảng `users` vẫn hợp lệ
// trong khi nhật ký ghi đúng tài khoản quản trị đã thao tác.
// ---------------------------------------------------------------------------

/** Một trạng thái trong danh mục của một cây. */
export interface AdminTreeStatus {
  id: number;
  code: string;
  name: string;
  group: string;
  display_order: number;
  display_color: string;
  is_conversion_status: boolean;
  is_counter_status: boolean;
  max_counter?: number | null;
  min_interval_minutes: number;
  is_active: boolean;
}

/** Một luật SLA trong một cây. */
export interface AdminTreeSlaRule {
  id: number;
  status_code: string;
  counter_step?: number | null;
  duration_minutes: number;
  business_hours_only: boolean;
  timezone: string;
  action_type: string;
  return_pool_scope: string;
  hidden_score_delta?: number | null;
  priority: number;
  is_active: boolean;
}

/** Đọc danh mục trạng thái của một cây. */
export async function adminListTreeStatuses(
  treeId: number,
  includeInactive = false,
): Promise<AdminTreeStatus[]> {
  const suffix = includeInactive ? "?include_inactive=1" : "";
  const response = await adminFetch<{ statuses: AdminTreeStatus[] }>(
    `/admin/trees/${treeId}/statuses${suffix}`,
  );
  return response.statuses;
}

/** Tạo một trạng thái mới trong danh mục của một cây. */
export async function adminCreateTreeStatus(
  treeId: number,
  input: {
    code: string;
    name: string;
    group?: string;
    display_order?: number;
    display_color?: string;
    is_conversion_status?: boolean;
    is_counter_status?: boolean;
    max_counter?: number | null;
    min_interval_minutes?: number;
    is_active?: boolean;
  },
): Promise<AdminTreeStatus> {
  return await adminFetch<AdminTreeStatus>(
    `/admin/trees/${treeId}/statuses`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
}

/** Sửa một trạng thái trong danh mục của một cây. */
export async function adminUpdateTreeStatus(
  treeId: number,
  code: string,
  input: Partial<{
    name: string;
    group: string;
    display_order: number;
    display_color: string;
    is_conversion_status: boolean;
    is_counter_status: boolean;
    max_counter: number | null;
    min_interval_minutes: number;
    is_active: boolean;
  }>,
): Promise<AdminTreeStatus> {
  return await adminFetch<AdminTreeStatus>(
    `/admin/trees/${treeId}/statuses/${encodeURIComponent(code)}`,
    {
      method: "PATCH",
      body: JSON.stringify(input),
    },
  );
}

/** Đọc danh sách luật SLA của một cây. */
export async function adminListTreeSlaRules(
  treeId: number,
  options?: { statusCode?: string; includeInactive?: boolean },
): Promise<AdminTreeSlaRule[]> {
  const query = new URLSearchParams();
  if (options?.statusCode !== undefined && options.statusCode !== "") {
    query.set("status_code", options.statusCode);
  }
  if (options?.includeInactive === true) {
    query.set("include_inactive", "1");
  }
  const suffix = query.toString() === "" ? "" : `?${query.toString()}`;
  const response = await adminFetch<{ sla_rules: AdminTreeSlaRule[] }>(
    `/admin/trees/${treeId}/sla-rules${suffix}`,
  );
  return response.sla_rules;
}

/** Tạo một luật SLA mới trong một cây. */
export async function adminCreateTreeSlaRule(
  treeId: number,
  input: {
    status_code: string;
    counter_step?: number | null;
    duration_minutes: number;
    business_hours_only?: boolean;
    timezone?: string;
    action_type?: string;
    return_pool_scope?: string;
    hidden_score_delta?: number | null;
    priority?: number;
    is_active?: boolean;
  },
): Promise<AdminTreeSlaRule> {
  return await adminFetch<AdminTreeSlaRule>(
    `/admin/trees/${treeId}/sla-rules`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
  );
}

/** Sửa một luật SLA trong một cây. */
export async function adminUpdateTreeSlaRule(
  treeId: number,
  ruleId: number,
  input: Partial<{
    status_code: string;
    counter_step: number | null;
    duration_minutes: number;
    business_hours_only: boolean;
    timezone: string;
    action_type: string;
    return_pool_scope: string;
    hidden_score_delta: number | null;
    priority: number;
    is_active: boolean;
  }>,
): Promise<AdminTreeSlaRule> {
  return await adminFetch<AdminTreeSlaRule>(
    `/admin/trees/${treeId}/sla-rules/${ruleId}`,
    {
      method: "PATCH",
      body: JSON.stringify(input),
    },
  );
}

// ---------------------------------------------------------------------------
// Chính sách thông báo theo cây.
//
// Cấu hình thuộc sở hữu của service Thông báo. IAM làm cầu nối qua credential
// nội bộ. Tầng cấu cây đứng sau `GLOBAL_ADMIN` và trước `ORG_NODE_ANCESTOR`:
// cấu hình toàn hệ thống vẫn thắng, còn cấu hình cục bộ của cây thắng cấu
// trên bên trong cây đó.
// ---------------------------------------------------------------------------

/** Một dòng chính sách thông báo cấp cây. */
export interface AdminTreeNotifyPolicy {
  id: number;
  tree_id: number;
  event_code: string;
  defined_by_admin_id: string;
  is_enabled: boolean;
  delivery_mode: string;
  lock_subordinate_override: boolean;
  created_at: string;
  updated_at: string;
}

/** Đọc chính sách thông báo của một cây. */
export async function adminListTreeNotifyPolicies(
  treeId: number,
  eventCode?: string,
): Promise<AdminTreeNotifyPolicy[]> {
  const query =
    eventCode !== undefined && eventCode !== ""
      ? `?event_code=${encodeURIComponent(eventCode)}`
      : "";
  const response = await adminFetch<{ policies: AdminTreeNotifyPolicy[] }>(
    `/admin/trees/${treeId}/notification-policies${query}`,
  );
  return response.policies;
}

/**
 * Đặt chính sách thông báo cho một cây.
 *
 * Một cây chỉ có một dòng chính sách cho một mã sự kiện: đặt lại là cập nhật
 * dòng đó, không tạo bản ghi trùng.
 */
export async function adminSetTreeNotifyPolicy(
  treeId: number,
  input: {
    event_code: string;
    is_enabled?: boolean;
    delivery_mode?: string;
    channels?: Record<string, unknown>;
    lock_subordinate_override?: boolean;
  },
): Promise<AdminTreeNotifyPolicy> {
  return await adminFetch<AdminTreeNotifyPolicy>(
    `/admin/trees/${treeId}/notification-policies`,
    {
      method: "PUT",
      body: JSON.stringify(input),
    },
  );
}

/** Xoá một chính sách thông báo cấp cây. */
export async function adminDeleteTreeNotifyPolicy(
  treeId: number,
  policyId: number,
): Promise<void> {
  await adminFetch(`/admin/trees/${treeId}/notification-policies/${policyId}`, {
    method: "DELETE",
  });
}
