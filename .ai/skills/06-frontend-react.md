# SKILL 06: FRONTEND REACT

Áp dụng cho thư mục `web/`.
Đọc cùng: `docs/07-frontend-design-system.md`, `yeucau.md` §10, `03`, `07`, `09`.

## Stack đã chốt (`docs/07`)

- React 19 và TypeScript 5.x, build bằng Vite.
- Tailwind CSS v4 với `@theme` cho design tokens, UI kit là shadcn/ui trên Radix.
- Dữ liệu từ server: TanStack Query. Form: React Hook Form kèm Zod.
- Kiểm thử: Vitest, React Testing Library, Playwright.
- PWA: `vite-plugin-pwa`.
- Lint và định dạng: ESLint (flat config), Prettier, `tsc --noEmit`.

Không thêm thư viện state toàn cục (Redux, Zustand) nếu chưa có lý do ghi trong nhật ký. TanStack Query đã đủ cho dữ liệu server.

## Cấu trúc

```
web/src/
├── app/            # router, providers, layout toàn cục
├── features/       # theo nghiệp vụ: auth, invite, leads, pool-claim, distribution
│   └── leads/
│       ├── api/        # gọi API, kiểu dữ liệu từ OpenAPI hoặc Protobuf
│       ├── components/
│       ├── hooks/
│       └── index.ts    # chỉ export những gì cần ra ngoài
├── shared/         # UI dùng chung, tiện ích thuần
└── styles/         # Tailwind entry và design tokens
```

Module chỉ import qua `index.ts` của feature khác. Không import xuyên sâu vào `components/` của feature khác.

## Quy tắc viết code

1. **Không dữ liệu giả trong giao diện.** Không hard-code danh sách lead, số liệu, hay danh mục. Mọi dữ liệu lấy từ API thật. Khi API chưa có, hiển thị trạng thái "chưa kết nối" rõ ràng, không điền dữ liệu mẫu.
2. **Trạng thái đầy đủ.** Mỗi màn hình có đủ trạng thái: đang tải, rỗng, lỗi, thành công. Thiếu một trạng thái là lỗi.
3. **TypeScript nghiêm ngặt.** `strict: true`. Cấm `any`. Cấm `@ts-ignore`, chỉ cho phép `@ts-expect-error` có lý do.
4. **Tiền và số lớn.** Không dùng `number` cho tiền. Nhận chuỗi từ API, dùng thư viện decimal để hiển thị.
5. **Hiển thị tiếng Việt.** Chuỗi giao diện nằm trong `shared/i18n/vi.ts` (hoặc tương đương), có dấu đầy đủ. Định dạng ngày giờ theo `vi-VN`, múi giờ `Asia/Ho_Chi_Minh`. Xem `09`.
6. **Số điện thoại.** Giao diện chỉ hiển thị SĐT đã che (`098****412`) trừ khi người dùng có quyền và đã claim lead. Không lưu SĐT thô trong state lâu hơn cần thiết, không đưa vào localStorage.
7. **Bảo mật render.** Nội dung Markdown của thông báo đi qua DOMPurify với allowlist thẻ. Không dùng `dangerouslySetInnerHTML` ngoài trường hợp đã sanitize.
8. **Không lưu token trong localStorage.** Token theo cơ chế cookie HttpOnly do BFF cấp (theo thiết kế xác thực trong `docs/02`). Ghi rõ nếu thiết kế khác.
9. **Accessibility.** Mọi control có nhãn. Điều hướng bằng bàn phím. Dùng `aria-live` cho thông báo động. Kiểm bằng axe trong Playwright.
10. **Realtime.** Kết nối WebTransport, lùi về WebSocket khi không hỗ trợ (`docs/07` §5). Không mở socket thứ hai cho cùng một người dùng.
11. **Hiệu năng.** Danh sách dài dùng virtualization hoặc phân trang keyset. Không render hàng nghìn dòng DOM.
12. **Chú thích.** Tiếng Anh hoặc tiếng Việt đều được. Không chú thích điều đã rõ từ tên.

## Kiểm tra trước khi báo xong

```
npm run typecheck     # tsc --noEmit
npm run lint
npm run test          # Vitest
npm run test:e2e      # Playwright, chạy trên backend thật
npm run build
```

Các script này phải được thêm vào `web/package.json` khi tạo `web/`. Chi tiết kiểm thử xem `07`.
