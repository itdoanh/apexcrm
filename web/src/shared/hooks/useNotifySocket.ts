import { useEffect, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  NotifySocket,
  type NotifyEnvelope,
} from "@/shared/api/ws-client";
import { NOTIFICATION_QUERY_KEY } from "@/entities/notification/api";
import { MANIFEST_QUERY_KEY } from "@/entities/manifest/api";

/** Trang thai ket noi kenh thong bao. */
export type NotifySocketState = "closed" | "connecting" | "open";

/**
 * Hook mo kenh thong bao thoi gian thuc.
 *
 * Khi co thong bao moi (`notif:created`) hoac bo dem chua doc thay doi
 * (`notif:unread_count`), hook lam moi du lieu trong cache React Query. Nho
 * vay nguoi dung thay thong bao ngay ma khong can tai lai trang.
 *
 * Hook khong tu dong dung phien dang nhap. Khi token het han, server dong
 * ket noi bang 401; `shared/api/client.ts` xu ly chuyen trang dang nhup khi
 * request HTTP tiep theo that bai.
 *
 * Chi nen goi hook o mot noi duy nhat (khung ung dung), vi `NotifySocket` khong
 * cho phep tao hai ket noi cung luc.
 */
export function useNotifySocket(): NotifySocketState {
  const queryClient = useQueryClient();
  const [state, setState] = useState<NotifySocketState>("closed");

  useEffect(() => {
    const socket = new NotifySocket();

    const onMessage = (event: Event): void => {
      const detail = (event as CustomEvent<NotifyEnvelope>).detail;
      if (detail === undefined) {
        return;
      }
      switch (detail.kind) {
        case "notif:created":
          // Thu moi den: danh sach thong bao va bo dem deu doi.
          void queryClient.invalidateQueries({
            queryKey: NOTIFICATION_QUERY_KEY,
          });
          break;
        case "notif:unread_count":
          // Chi bo dem doi: khong tai lai ca danh sach.
          void queryClient.invalidateQueries({
            queryKey: [...NOTIFICATION_QUERY_KEY, "unread-count"],
          });
          break;
        default:
          break;
      }
    };

    const onOpen = (): void => {
      setState("open");
      // Khi ket noi lai thanh cong, du lieu co the da cu trong luc mat ket
      // noi. Lam moi manifest de menu va quyen hien thi khong bi cu.
      void queryClient.invalidateQueries({ queryKey: MANIFEST_QUERY_KEY });
    };

    const onClose = (): void => {
      setState("closed");
    };

    socket.events.addEventListener("notify:message", onMessage);
    socket.events.addEventListener("notify:open", onOpen);
    socket.events.addEventListener("notify:close", onClose);
    socket.connect();
    setState("connecting");

    return () => {
      socket.events.removeEventListener("notify:message", onMessage);
      socket.events.removeEventListener("notify:open", onOpen);
      socket.events.removeEventListener("notify:close", onClose);
      socket.close();
    };
  }, [queryClient]);

  return state;
}
