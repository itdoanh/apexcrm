import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  NOTIFY_NAMESPACE,
  isNotifyEnvelope,
  notifySocketUrl,
  NotifySocket,
} from "./ws-client";

/**
 * Kiem tra phan giao thuc cua kenh thong bao.
 *
 * Test khoang nay bao dam client dung duong dan va doc dung namespace ma
 * backend (`services/notify/internal/platform/wshub/hub.go`) su dung.
 */

describe("notifySocketUrl", () => {
  it("khong dua token vao duong dan", () => {
    const url = notifySocketUrl("http://127.0.0.1:5173");
    expect(url).toBe("ws://127.0.0.1:5173/api/v1/ws/notify");
  });

  it("khong chua tham so query", () => {
    const url = notifySocketUrl("http://127.0.0.1:5173");
    expect(url).not.toContain("?");
    expect(url).not.toContain("token");
  });

  it("doi http thanh ws", () => {
    const url = notifySocketUrl("https://crm.apex.test");
    expect(url.startsWith("wss://")).toBe(true);
  });
});

describe("isNotifyEnvelope", () => {
  it("nhan goi tin dung namespace", () => {
    expect(
      isNotifyEnvelope({
        namespace: NOTIFY_NAMESPACE,
        kind: "notif:created",
        data: {},
      }),
    ).toBe(true);
  });

  it("tu choi goi tin sai namespace", () => {
    expect(
      isNotifyEnvelope({
        namespace: "khac",
        kind: "notif:created",
        data: {},
      }),
    ).toBe(false);
  });

  it("tu choi gia tri khong phai doi tuong", () => {
    expect(isNotifyEnvelope(null)).toBe(false);
    expect(isNotifyEnvelope("chuoi")).toBe(false);
    expect(isNotifyEnvelope(42)).toBe(false);
  });

  it("tu choi goi tin thieu kind", () => {
    expect(isNotifyEnvelope({ namespace: NOTIFY_NAMESPACE })).toBe(false);
  });
});

/**
 * Kiem tra vong doi ket noi va dong ket noi cua kenh thong bao.
 *
 * LOI DA TUNG XAY RA: `closeSocket()` goi `socket.close()` ngay ca khi socket
 * con dang `CONNECTING` (readyState = 0). Trinh duyet in canh bao "WebSocket
 * is closed before the connection is established" (`ws-client.ts:220`) va
 * phat sinh su kien `error`/`close` o racy.
 *
 * React 19 o che do StrictMode double-mount effect, nen khi mo trang, socket
 * tao xong bi `close()` ngay khi con dang bat tay — dung khoang thoi gian
 * do la hay gap nhat.
 */
describe("NotifySocket vong doi ket noi", () => {
  /** WebSocket gia lap: giu lai readyState va dem so lan goi `close()`. */
  class FakeWebSocket {
    static instances: FakeWebSocket[] = [];

    static readonly CONNECTING = 0;
    static readonly OPEN = 1;
    static readonly CLOSING = 2;
    static readonly CLOSED = 3;

    readyState: number = FakeWebSocket.CONNECTING;
    /** So lan goi `close()`. */
    closeCalls = 0;
    /** So lan goi `addEventListener` cho tung loai su kien. */
    listeners: Record<string, ((event: Event) => void)[]> = {};
    /** Loai su kien duoc dang ky voi `{ once: true }`. */
    onceTypes = new Set<string>();

    constructor(
      readonly url: string,
      readonly protocols?: string | string[],
    ) {
      FakeWebSocket.instances.push(this);
    }

    addEventListener(
      type: string,
      listener: (event: Event) => void,
      options?: { once?: boolean },
    ): void {
      this.listeners[type] = [...(this.listeners[type] ?? []), listener];
      if (options?.once === true) {
        this.onceTypes.add(type);
      }
    }

    close(): void {
      this.closeCalls += 1;
      this.readyState = FakeWebSocket.CLOSED;
    }

    /** Mo socket (mo phong bat tay thanh cong). */
    open(): void {
      this.readyState = FakeWebSocket.OPEN;
      for (const listener of [...(this.listeners["open"] ?? [])]) {
        listener(new Event("open"));
      }
    }

    /** Dong socket (mo phong mat ket noi). */
    emitClose(): void {
      this.readyState = FakeWebSocket.CLOSED;
      for (const listener of [...(this.listeners["close"] ?? [])]) {
        listener(new Event("close"));
      }
    }
  }

  beforeEach(() => {
    FakeWebSocket.instances = [];
    vi.stubGlobal("WebSocket", FakeWebSocket);
    // Dung `sessionStorage` that cua jsdom (co `getItem`/`setItem`), chi
    // reset noi dung.
    sessionStorage.clear();
    sessionStorage.setItem("apex.access_token", "token-test");
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  /**
   * Lay socket gia lap vua tao.
   *
   * `FakeWebSocket.instances[0]` co kieu `FakeWebSocket | undefined`, nen dung
   * mot ham nay de rut gon va bao dam type la `FakeWebSocket`.
   */
  function firstSocket(): FakeWebSocket {
    const socket = FakeWebSocket.instances[0];
    if (socket === undefined) {
      throw new Error("chua tao socket nao");
    }
    return socket;
  }

  it("khong goi close() truc tiep khi socket con dang CONNECTING", () => {
    const socket = new NotifySocket();
    socket.connect();

    const fake = firstSocket();
        expect(fake.readyState).toBe(FakeWebSocket.CONNECTING);

    socket.close();

    // Khong duoc goi `close()` ngay tren socket dang bat tay: trinh duyet se
    // in canh bao "WebSocket is closed before the connection is established".
    expect(fake.closeCalls).toBe(0);
  });

  it("dong socket dang CONNECTING ngay khi bat tay thanh cong", () => {
    const socket = new NotifySocket();
    socket.connect();

    const fake = firstSocket();
    socket.close();

    // Bat tay thanh cong: client phai dong socket ngay, khong de no treo.
    fake.open();

    expect(fake.closeCalls).toBe(1);
  });

  it("goi close() truc tiep khi socket da OPEN", () => {
    const socket = new NotifySocket();
    socket.connect();

    const fake = firstSocket();
    fake.open();

    socket.close();

    expect(fake.closeCalls).toBe(1);
  });

  it("khong ket noi lai sau khi da dong client", () => {
    vi.useFakeTimers();

    const socket = new NotifySocket();
    socket.connect();

    const fake = firstSocket();
    fake.open();

    socket.close();
    fake.emitClose();

    // Client da dong: khong duoc len lich ket noi lai.
    vi.advanceTimersByTime(120_000);

    expect(FakeWebSocket.instances.length).toBe(1);
  });

  it("connect() khong nem loi khi da co socket dang chay", () => {
    const socket = new NotifySocket();
    socket.connect();

    // Loi truoc day: `connect()` nem loi "Kênh thông báo đã được khởi động."
    // khi socket con dang bat tay. Dieu nay lam len lich ket noi lai canh bao.
    expect(() => socket.connect()).not.toThrow();
    expect(FakeWebSocket.instances.length).toBe(1);
  });

  it("sau khi mat ket noi thi ket noi lai voi do tre luoi dan", () => {
    vi.useFakeTimers();

    const socket = new NotifySocket();
    socket.connect();

    const fake = firstSocket();
    fake.open();
    fake.emitClose();

    // Do tre ban dau la 3 giay.
    vi.advanceTimersByTime(3_000);
    expect(FakeWebSocket.instances.length).toBe(2);

    // Ket noi that bai lien tiep: do tre phai luoi dan.
    const second = FakeWebSocket.instances[1];
    if (second === undefined) {
      throw new Error("chua tao socket thu hai");
    }
    second.emitClose();
    vi.advanceTimersByTime(3_000);
    expect(FakeWebSocket.instances.length).toBe(2);

    vi.advanceTimersByTime(3_000);
    expect(FakeWebSocket.instances.length).toBe(3);
  });
});
