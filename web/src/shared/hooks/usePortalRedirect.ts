import { useEffect } from "react";
import { useManifest } from "@/entities/manifest/api";
import type { Portal } from "@/entities/manifest/types";

/**
 * Chuyen huong nguoi dung sang dung cong theo manifest.
 *
 * Nguyen tac "Strict Identity Separation" (yeucau.md §2.1): CEO va HR thuoc
 * cong Admin, nhan vien nghiep vu thuoc cong Business. Backend sinh menu theo
 * cong cua nguoi goi, nen frontend chi can kiem tra `manifest.portal` va dua
 * nguoi dung sang dung bundle.
 *
 * Bundle CRM phuc vu duoi `/crm/`, bundle Admin duoi `/admin/`. Vite dev server
 * phuc vu `index.crm.html` cho moi duong dan khac `/admin`, va Nginx production
 * lam viec tuong tu — nen chuyen huong bang `window.location.replace` de tai
 * lai dung bundle.
 *
 * Khong chuyen huong khi manifest chua tai: nguoi dung chua duoc xac thuc thi
 * khong biet cong nao.
 */
export function usePortalRedirect(expected: Portal): void {
  const manifest = useManifest(true);

  const portal: Portal | undefined = manifest.data?.portal;

  useEffect(() => {
    if (portal === undefined || portal === expected) {
      return;
    }

    // Duong dan goc cua tung bundle.
    const target = portal === "admin" ? "/admin/" : "/crm/";
    if (window.location.pathname !== target) {
      window.location.replace(target);
    }
  }, [portal, expected]);
}
