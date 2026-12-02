/**
 * Guard quyen cho route: chan truy cap truc tiep bang duong dan.
 *
 * An menu theo quyen (manifest da loc san) chua du: nguoi dung van go thang
 * URL `/crm/pool` de thu mo man hinh da bi tat.
 *
 * Yeu cau nguoi dung: "Admin co the bat tat moi chuc nang chi tiet... nguoi
 * dung se khong thay phan do nua". Voi vay phai chan ca o giao dien (menu) va
 * o duong dan truc tiep.
 *
 * Backend cung chan o tang edge (Gateway tra 403) va o tang service. Guard
 * o day la lop phong thu thu ba: ngan nguoi thay man hinh trong khi doi.
 */
import { useEffect } from "react";
import { useLocation, useNavigate } from "@tanstack/react-router";
import { useManifest } from "@/entities/manifest/api";
import { CAPABILITY, type Capability } from "@/entities/manifest/types";

/**
 * Map duong dan noi bo cua router sang quyen can co.
 *
 * Key la duong dan sau khi router bo `basepath` (vi du `/pool` cho router
 * CRM co basepath `/crm`).
 *
 * Route khong co trong map thi khong can quyen rieng: nhung route do dang
 * nghiep vu chung, vi du `/account` va `/notifications`.
 */
const ROUTE_CAPABILITY: Record<string, Capability> = {
  "/leads": CAPABILITY.leadReadOwn,
  "/leads/branch": CAPABILITY.leadReadBranch,
  "/pool": CAPABILITY.poolClaim,
  "/distribution": CAPABILITY.distributionConfigure,
  "/customers": CAPABILITY.customerRead,
  "/marketing": CAPABILITY.marketingManage,
  "/org": CAPABILITY.orgTreeManage,
  "/statuses": CAPABILITY.slaRuleConfigure,
  "/audit": CAPABILITY.auditInspect,
  "/broadcasts": CAPABILITY.notificationBroadcast,
  "/feature-flags": CAPABILITY.orgTreeManage,
  "/capabilities": CAPABILITY.policyManage,
  "/users": CAPABILITY.hrPersonnelManage,
};

/**
 * Kiem tra nguoi dang nhap co quyen vao route hien tai.
 *
 * Route khong yeu cau quyen rieng thi luon cho qua.
 */
export function useCapabilityGuard(): void {
  const location = useLocation();
  const navigate = useNavigate();
  const manifest = useManifest(true);

  useEffect(() => {
    if (manifest.isPending || manifest.isError || manifest.data === undefined) {
      return;
    }
    const required = ROUTE_CAPABILITY[location.pathname];
    if (required === undefined) {
      return;
    }
    if (manifest.data.permissions[required] === true) {
      return;
    }
    void navigate({ to: "/unauthorized", replace: true });
  }, [
    location.pathname,
    manifest.isPending,
    manifest.isError,
    manifest.data,
    navigate,
  ]);
}
