/**
 * Kieu du lieu cua `ui_capability_manifest`.
 *
 * Nguon su that: `services/iam/internal/domain/manifest.go` (Go). Frontend
 * khai bao tuong ung de khong hard-code quyen theo cap bac.
 *
 * Quy tac (docs/07 §4): manifest la nguon su that cho menu, quyen hien thi va
 * co tinh nang. Khong suy luận quyen tu `level` trong component.
 */

/** Capability ma backend tra ve. Khoa cua `Manifest.permissions`. */
export const CAPABILITY = {
  leadReadOwn: "lead.read.own",
  leadReadBranch: "lead.read.branch",
  leadReadAll: "lead.read.all",
  leadCreate: "lead.create",
  leadAssign: "lead.assign",
  poolClaim: "pool.claim",
  poolReturn: "pool.return",
  poolScopeConfigure: "pool.scope.configure",
  distributionConfigure: "distribution.configure",
  slaRuleConfigure: "sla.rule.configure",
  statusRead: "status.read",
  hrManage: "hr.manage",
  hrInviteCreate: "hr.invite.create",
  hrApprove: "hr.approve",
  hrPersonnelManage: "hr.personnel.manage",
  customerRead: "customer.read",
  customerConvert: "customer.convert",
  notificationPolicyConfigure: "notification.policy.configure",
  notificationPolicyManageSubordinates:
    "notification.policy.manage_subordinates",
  notificationBroadcast: "notification.broadcast",
  auditInspect: "audit.inspect",
  orgTreeManage: "org.tree.manage",
  marketingManage: "marketing.manage",
  policyManage: "policy.manage",
} as const;

export type Capability = (typeof CAPABILITY)[keyof typeof CAPABILITY];

/** Co tinh nang dang ky san cho Giai doan 3 (yeucau.md §9.2). */
export const FEATURE_FLAG = {
  internalMessaging: "INTERNAL_MESSAGING",
  ocrBienLai: "OCR_BIEND_LAI",
  webgpuCharts: "WEBGPU_CHARTS",
} as const;

export type FeatureFlag = (typeof FEATURE_FLAG)[keyof typeof FEATURE_FLAG];

/** Cong dang hoat dong. `crm` la Business Portal, `admin` la System Admin Portal. */
export type Portal = "crm" | "admin";

/** Che do mat do bang (docs/07 §2.4). */
export type Density = "compact" | "comfortable";

export interface ManifestUser {
  id: string;
  level: number;
  level_code: string;
  department_function: string;
  org_path: string;
  employee_code: string;
  full_name: string;
}

export interface NavigationItem {
  key: string;
  label: string;
  href: string;
  icon: string;
}

export interface Manifest {
  portal: Portal;
  user: ManifestUser;
  navigation: NavigationItem[];
  permissions: Record<string, boolean>;
  feature_flags: Record<string, boolean>;
  density: Density;
}

/**
 * Kiem tra quyen tu manifest.
 *
 * Khong duoc thay bang logic cap bac: backend da loc san danh sach menu va
 * quyen theo cay to chuc.
 */
export function can(manifest: Manifest | null, capability: Capability): boolean {
  return manifest?.permissions[capability] === true;
}

/** Kiem tra co tinh nang dang mo hay khong. */
export function isFeatureEnabled(
  manifest: Manifest | null,
  flag: FeatureFlag,
): boolean {
  return manifest?.feature_flags[flag] === true;
}
