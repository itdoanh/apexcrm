/**
 * Client WebSocket cho kenh thong bao thoi gian thuc.
 *
 * Vi sao token truyen qua header `Sec-WebSocket-Protocol`:
 * Trinh duyet khong cho gui header tuy bien trong yeu cau WebSocket (RFC 6455
 * chi cho phep mot so header dinh san), nen token phai di qua mot header duoc
 * phep. `Sec-WebSocket-Protocol` la lua chon dung.
 *
 * Vi sao KHONG dung query string `?token=`:
 * Query string nam trong dong yeu cau, va dong yeu cau bi ghi vao log cua moi
 * tang trung gian — ke ca `error_log` cua Nginx khi upstream loi (Nginx ghi
 * nguyen van `$request`). `access_log off` khong chan duoc `error_log`. Token
 * trong query string se bi luu tren dia va co the bi doc lai boi nguoi co
 * quyen doc log.
 *
 * Header `Sec-WebSocket-Protocol` nam ngoai dong yeu cau, nen khong bi ghi
 * vao log mac dinh. Doi lai, server phai tra lai dung gia tri header nay trong
 * phan hoi 101, neu khong trinh duyet se huy ket noi (RFC 6455 §4.1).
 *
 * Vi sao khong dung header `Authorization`:
 * Gateway (`services/gateway-bff/internal/domain/routing.go`) khai route
 * `/api/v1/ws` voi `TokenInSubprotocol: true`, nen no cung doc token tu header
 * nay. Neu dua token vao `Authorization`, Gateway se tra 401.
 */
import { getToken } from "@/shared/api/client";

/** Namespace kenh thong bao, khop voi `services/notify/internal/platform/wshub/hub.go`. */
export const NOTIFY_NAMESPACE = "notify";

/** Loai su kien server gui xuong. */
export type NotifyEventKind =
  | "notif:created"
  | "notif:unread_count"
  | "notif:pong";

/** Thoi gian cho giua hai lan ket noi lai. */
export const NOTIFY_RECONNECT_DELAY_MS = 3_000;

/**
 * Thoi gian cho toi da giua hai lan ket noi lai.
 *
 * Khi ket noi that bai lien tiep (vi du token sai nen server tra 401), client
 * phai lui thoi gian cho de khong tao "bao dong" ket noi. Neu phai 3 giay
 * ngay lap tuc, trinh duyet in hang loat canh bao va hau tang bi bao hoa.
 */
export const NOTIFY_RECONNECT_MAX_DELAY_MS = 60_000;

/** Goc cua duong dan API, dung chung voi `shared/api/client.ts`. */
const API_BASE = import.meta.env.VITE_API_BASE_URL ?? "/api/v1";

/** Loi bao khi may chu khong gui duoc su kien nao trong mot khoang thoi gian. */
export const NOTIFY_IDLE_TIMEOUT_MS = 60_000;

/** Goi tin server gui xuong. */
export interface NotifyEnvelope<T = unknown> {
  namespace: string;
  kind: NotifyEventKind;
  data: T;
}

/** Kiem tra gói tin co dung namespace cua kenh thong bao khong. */
export function isNotifyEnvelope(value: unknown): value is NotifyEnvelope {
  if (typeof value !== "object" || value === null) {
    return false;
  }
  const env = value as { namespace?: unknown; kind?: unknown };
  return env.namespace === NOTIFY_NAMESPACE && typeof env.kind === "string";
}

/**
 * Header mang access token cua kenh thong bao.
 *
 * Xem `services/gateway-bff/internal/domain/route.go` (`TokenInSubprotocol`)
 * de hieu vi sao dung header nay thay vi query string.
 */
export const NOTIFY_TOKEN_HEADER = "Sec-WebSocket-Protocol";

/**
 * Tao duong dan WebSocket cho kenh thong bao.
 *
 * Token KHONG nam trong duong dan: no duoc gui trong header
 * `Sec-WebSocket-Protocol`. Xem ghi chu bao dau file.
 */
export function notifySocketUrl(origin?: string): string {
  // `API_BASE` co the la duong dan tuong doi (`/api/v1`) hoac URL tuy het.
  // Khi la URL tuy het, phai lay chinh URL do chu khong dung origin cua trang.
  if (/^https?:\/\//.test(API_BASE)) {
    return `${API_BASE.replace(/^http/, "ws")}/ws/notify`;
  }
  const base = origin ?? window.location.origin;
  return `${base.replace(/^http/, "ws")}${API_BASE}/ws/notify`;
}

/**
 * Ket noi WebSocket toi kenh thong bao, co tu dong ket noi lai khi mat ket noi.
 *
 * Vong doi:
 *   1. Doc token hien tai tu `sessionStorage`. Khong co token thi dung lai.
 *   2. Mo ket noi toi `/api/v1/ws/notify`, token gui qua header
 *      `Sec-WebSocket-Protocol`.
 *   3. Moi su kien den deu duoc phat ra bang `dispatchEvent`.
 *   4. Khi ket noi dong, cho mot khoang roi thu lai. Thoi gian cho luoi
 *      doubles sau moi lan that bai lien tiep (toi da 60 giay) de khong tao
 *      "bao dong" ket noi khi server dang tu choi.
 *
 * Client nay khong tu dong dung phien dang nhap: khi token het han, server
 * tra 401, client dung ket noi lai va de `shared/api/client.ts` xu ly chuyen
 * trang dang nhup khi request HTTP tiep theo that bai.
 */
export class NotifySocket {
  private socket: WebSocket | null = null;
  private reconnectTimer: number | null = null;
  private closed = false;
  /**
   * So lan ket noi that bai lien tiep.
   *
   * Dung de lui thoi gian cho exponentially. Reset ve 0 ngay khi ket noi
   * thanh cong.
   */
  private failCount = 0;
  /** Noi phat su kien. Client theo doi qua `addEventListener`. */
  readonly events: EventTarget;

  constructor(events: EventTarget = new EventTarget()) {
    this.events = events;
  }

  /** Trang thai ket noi hien tai. */
  get state(): "closed" | "connecting" | "open" {
    if (this.socket === null) {
      return "closed";
    }
    if (this.socket.readyState === WebSocket.OPEN) {
      return "open";
    }
    return "connecting";
  }

  /**
   * Bat dau ket noi.
   *
   * Noi duy nhat moi tao duoc socket. Voi cac lan goi sau, ham nem loi neu
   * client dang chay.
   */
  connect(): void {
    if (this.closed) {
      return;
    }
    if (this.socket !== null) {
      // Da co ket noi dang chay (dang bat tay hoac da mo). Bo qua thay vi
      // nem loi: len lich ket noi lai co the chay khi mot socket dang bat tay
      // chua doi trang thai.
      return;
    }

    const token = getToken();
    if (token === null) {
      // Chua dang nhap: khong co gi de nhan. Khong lap thu, vi token se xuat
      // hien sau khi dang nhap va luc do client duoc tao lai.
      return;
    }

    // Token truyen qua tham so thu hai cua `WebSocket`, tuc la danh sach
    // subprotocol. Trinh duyet chan cac header tuy bien trong yeu cau
    // WebSocket, nhung subprotocol la co chu dich (RFC 6455 §4.1).
    //
    // Server phai tra lai dung gia tri subprotocol trong phan hoi 101, neu
    // khong trinh duyet se huy ket noi.
    const socket = new WebSocket(notifySocketUrl(), [token]);
    this.socket = socket;

    socket.addEventListener("open", () => {
      // Ket noi thanh cong: reset bo dem loi de thoi gian cho quay ve muc
      // toi thieu.
      this.failCount = 0;
      this.events.dispatchEvent(new CustomEvent("notify:open"));
    });

    socket.addEventListener("message", (event: MessageEvent<string>) => {
      let parsed: unknown;
      try {
        parsed = JSON.parse(event.data);
      } catch {
        // Goi tin khong phai JSON: bo qua, khong lam sap ket noi.
        return;
      }
      if (!isNotifyEnvelope(parsed)) {
        return;
      }
      this.events.dispatchEvent(
        new CustomEvent("notify:message", { detail: parsed }),
      );
    });

    socket.addEventListener("close", () => {
      // Chi bo rong `this.socket` neu no van la chinh socket vua dong. Neu
      // mot socket moi da duoc tao (vi du `reconnectNow`), socket cu da
      // dong khong duoc xoa ket noi moi.
      if (this.socket === socket) {
        this.socket = null;
        // Ket noi bi dong khong phai do client yeu cau -> dem la mot lan that
        // bai, de lui thoi gian cho lan ket noi lai sau.
        this.failCount += 1;
      }
      this.events.dispatchEvent(new CustomEvent("notify:close"));
      this.scheduleReconnect();
    });

    socket.addEventListener("error", () => {
      // Loi da duoc theo sau boi su kien `close`, nen khong can xu ly them.
    });
  }

  /** Ket noi lai ngay lap tuc. Dung khi dang ky su kien moi. */
  reconnectNow(): void {
    if (this.closed) {
      return;
    }
    this.clearTimer();
    // Reset bo dem loi: day la yeu cau chu dong, khong phai ket noi that bai.
    this.failCount = 0;
    this.closeSocket();
    this.connect();
  }

  /** Dong ket noi va khong ket noi lai nua. */
  close(): void {
    this.closed = true;
    this.clearTimer();
    this.closeSocket();
  }

  /**
   * Len lich ket noi lai sau mot khoang cho san.
   *
   * Thoi gian cho luoi doubles sau moi lan that bai lien tiep, toi da
   * `NOTIFY_RECONNECT_MAX_DELAY_MS`. Cach nay tranh "bao dong" ket noi khi
   * server dang tu choi (vi du token het han), va tranh trinh duyet in hang
   * loat canh bao.
   */
  private scheduleReconnect(): void {
    if (this.closed || this.reconnectTimer !== null) {
      return;
    }
    const delay = Math.min(
      NOTIFY_RECONNECT_DELAY_MS * 2 ** Math.max(0, this.failCount - 1),
      NOTIFY_RECONNECT_MAX_DELAY_MS,
    );
    this.reconnectTimer = window.setTimeout(() => {
      this.reconnectTimer = null;
      this.connect();
    }, delay);
  }

  /** Xoa len lich ket noi lai. */
  private clearTimer(): void {
    if (this.reconnectTimer !== null) {
      window.clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
  }

  /**
   * Dong socket hien tai ma khong gan co `closed`.
   *
   * Xu ly ba trang thai:
   *
   *   - `CONNECTING` (0): chua co phan server nao. Goi `close()` luc do se
   *     lam trinh duyet in canh bao "WebSocket is closed before the connection
   *     is established" (`ws-client.ts:220` cu truoc day) va phat sinh su kien
   *     `error`/`close` o racy. Ta defer: gan mot listener mot lan de dong
   *     ngay khi ban bat tay xong, va bo qua socket do.
   *   - `OPEN` (1): dong bang ma nhin chuan, kem ma trang thai `1000`.
   *   - `CLOSING`/`CLOSED` (2/3): khong can lam gi.
   */
  private closeSocket(): void {
    const socket = this.socket;
    if (socket === null) {
      return;
    }
    this.socket = null;

    if (socket.readyState === WebSocket.CONNECTING) {
      // Defer: dong ngay khi ket noi thanh cong, tranh canh bao cua trinh
      // duyet. `once` nen listener tu goi sau mot lan.
      socket.addEventListener(
        "open",
        () => {
          try {
            socket.close(1000, "client đóng kênh thông báo");
          } catch {
            // Socket da dong o giua luc: bo qua.
          }
        },
        { once: true },
      );
      // Neu ket noi that bai truoc khi mo, socket tu dong vao CLOSED va
      // trinh duyet khong in canh bao.
      return;
    }
    if (socket.readyState === WebSocket.OPEN) {
      socket.close(1000, "client đóng kênh thông báo");
    }
  }
}
