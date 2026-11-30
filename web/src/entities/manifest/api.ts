import { useQuery, type UseQueryResult } from "@tanstack/react-query";
import { apiFetch } from "@/shared/api/client";
import type { Manifest } from "./types";

/**
 * Khoa cache cua manifest.
 *
 * Backend phat WS event `crm.policy.updated` khi chinh sach doi; khi do
 * frontend invalidate query nay (xem `shared/api/ws-client.ts`). staleTime 60
 * la du phong khi WebSocket mat ket noi.
 */
export const MANIFEST_QUERY_KEY = ["manifest"] as const;

/**
 * Tai manifest hien tai.
 *
 * Backend tra 403 neu nguoi dung thuoc cong khong dung, nen `enabled` phai
 * kiem tra token da co truoc khi goi.
 */
export function useManifest(enabled = true): UseQueryResult<Manifest, Error> {
  return useQuery({
    queryKey: MANIFEST_QUERY_KEY,
    queryFn: () => apiFetch<Manifest>("/session/manifest"),
    enabled,
    staleTime: 60_000,
    retry: 1,
  });
}
