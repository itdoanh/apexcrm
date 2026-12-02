/**
 * Kieu du lieu va ham goi API cho cap quyen theo nut to chuc.
 *
 * Nguon su that: `services/iam/internal/transport/httpapi/node_capability.go`.
 *
 * Yeu cau nguoi dung: quyen khong duoc hien mac dinh theo cap bac. Moi quyen
 * duoc cap tai mot nut, ke thua xuong cay, va cap tren co the tat quyen cua
 * cap duoi.
 */
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";

/** Tac dong cua mot ban ghi cap quyen. */
export type CapabilityEffect = "GRANT" | "DENY";

/** Mot quyen da giai quyet ke thua. */
export interface CapabilityGrant {
  capability: string;
  effect: CapabilityEffect;
  /** True khi quyen den tu nut cha. */
  inherited: boolean;
  /** Nut da quyet dinh quyen nay. */
  source_node_id: number;
}

/** Mot quyen gan truc tiep tai nut. */
export interface DirectCapability {
  capability: string;
  effect: CapabilityEffect;
}

/** Trang thai quyen cua mot nut. */
export interface NodeCapabilityView {
  org_node_id: number;
  org_path: string;
  node_name: string;
  /** Quyen dang co sau khi giai quyet ke thua. */
  effective: CapabilityGrant[];
  /** Quyen gan truc tiep tai nut nay (cau hinh cua chinh nut). */
  direct: DirectCapability[];
  /** Danh muc quyen con lai de nguoi quan ly bat. */
  available: string[];
}

export const NODE_CAPABILITIES_QUERY_KEY = ["iam", "node-capabilities"] as const;

/**
 * Tai trang thai quyen cua mot nut.
 *
 * Backend da lo pham vi theo quyen, nen frontend khong tu loc.
 */
export function useNodeCapabilities(nodeId: number | null) {
  return useQuery({
    queryKey: [...NODE_CAPABILITIES_QUERY_KEY, nodeId ?? 0],
    queryFn: () =>
      apiFetch<NodeCapabilityView>(`/org-nodes/${nodeId ?? 0}/capabilities`),
    enabled: typeof nodeId === "number" && nodeId > 0,
    staleTime: 30_000,
  });
}

/**
 * Bat, tat hoac xoa cap quyen tai mot nut.
 *
 * `effect` rong nghia la xoa cau hinh: nut tro ve trang thai ke thua tu nut cha.
 */
export function useSetNodeCapability() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: ({
      nodeId,
      capability,
      effect,
    }: {
      nodeId: number;
      capability: string;
      effect: CapabilityEffect | "";
    }) =>
      apiFetch<NodeCapabilityView>(`/org-nodes/${nodeId}/capabilities`, {
        method: "PUT",
        body: JSON.stringify({ capability, effect }),
      }),
    onSuccess: (data) => {
      void queryClient.invalidateQueries({ queryKey: NODE_CAPABILITIES_QUERY_KEY });
      // Manifest cung thay doi theo quyen, nen phai lam moi.
      void queryClient.invalidateQueries({ queryKey: ["iam", "manifest"] });
      void queryClient.invalidateQueries({ queryKey: ["iam", "org-nodes"] });
      return data;
    },
  });
}

/**
 * Ten hien thi cua tung quyen.
 *
 * Khoa la ma quyen chuan cua backend (`services/iam/internal/domain/manifest.go`).
 * Backend la nguon su that: frontend khong tu dich lai danh muc quyen.
 */
export const CAPABILITY_LABEL: Record<string, string> = {
  "lead.read.own": "Xem lead của mình",
  "lead.read.branch": "Xem lead trong nhánh",
  "lead.read.all": "Xem toàn bộ lead của cây",
  "lead.create": "Tạo lead",
  "lead.assign": "Chia data thủ công",
  "pool.claim": "Nhận số từ kho số",
  "pool.return": "Trả số về kho số",
  "pool.scope.configure": "Cấu hình phạm vi kho số",
  "distribution.configure": "Cấu hình phân bổ data",
  "sla.rule.configure": "Cấu hình luật SLA",
  "status.read": "Xem danh mục trạng thái",
  "hr.manage": "Quản lý vòng đời nhân sự",
  "hr.invite.create": "Tạo link mời nhân sự",
  "hr.approve": "Duyệt hồ sơ nhân sự bước 1",
  "hr.personnel.manage": "Xem & sửa hồ sơ nhân sự",
  "customer.read": "Xem danh sách khách hàng",
  "customer.convert": "Chuyển đổi lead thành khách hàng",
  "notification.policy.configure": "Cấu hình thông báo cá nhân",
  "notification.policy.manage_subordinates": "Cấu hình thông báo cấp dưới",
  "notification.broadcast": "Phát thông báo hàng loạt",
  "audit.inspect": "Tra cứu nhật ký kiểm toán",
  "org.tree.manage": "Quản lý cây tổ chức",
  "marketing.manage": "Quản lý Marketing & Hoa hồng",
  "policy.manage": "Quản trị ma trận quyền",
  "module.sales": "Module kinh doanh",
  "module.pool": "Module kho số",
  "module.distribution": "Module phân bổ data",
  "module.marketing": "Module marketing",
  "module.hr": "Module nhân sự",
  "module.org": "Module cây tổ chức",
  "module.sla": "Module trạng thái & SLA",
  "module.audit": "Module nhật ký kiểm toán",
  "module.notifications": "Module thông báo",
  "module.policy": "Module quản trị quyền",
};

/** Ten hien thi cua quyen, fallback sang ma quyen khi chua co ban dich. */
export function capabilityLabel(capability: string): string {
  return CAPABILITY_LABEL[capability] ?? capability;
}

/** Nhom quyen, dung de gom danh muc theo muc do quyen hanh. */
export const CAPABILITY_GROUP: Record<string, string> = {
  "lead.read.own": "Data & Lead",
  "lead.read.branch": "Data & Lead",
  "lead.read.all": "Data & Lead",
  "lead.create": "Data & Lead",
  "lead.assign": "Data & Lead",
  "pool.claim": "Kho số",
  "pool.return": "Kho số",
  "pool.scope.configure": "Kho số",
  "distribution.configure": "Phân bổ",
  "sla.rule.configure": "Vận hành",
  "hr.manage": "Nhân sự",
  "hr.invite.create": "Nhân sự",
  "hr.approve": "Nhân sự",
  "hr.personnel.manage": "Nhân sự",
  "notification.policy.configure": "Thông báo",
  "notification.policy.manage_subordinates": "Thông báo",
  "notification.broadcast": "Thông báo",
  "audit.inspect": "Giám sát",
  "org.tree.manage": "Quản trị",
  "marketing.manage": "Marketing",
};

/** Ten nhom quyen. */
export function capabilityGroup(capability: string): string {
  return CAPABILITY_GROUP[capability] ?? "Khác";
}
