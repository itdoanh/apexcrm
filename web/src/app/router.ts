import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { getToken } from "@/shared/api/client";
import { LoginPage } from "@/pages/crm/LoginPage";
import { DashboardPage } from "@/pages/crm/DashboardPage";
import { OrgTreePage } from "@/pages/shared/OrgTreePage";
import { LeadsWorkspacePage } from "@/pages/crm/LeadsWorkspacePage";
import { DataDistributionPage } from "@/pages/crm/DataDistributionPage";
import { HoldQueuePage } from "@/pages/crm/HoldQueuePage";
import { CustomersPage } from "@/pages/crm/CustomersPage";
import { PoolArenaPage } from "@/pages/crm/PoolArenaPage";
import { NotificationCenterPage } from "@/pages/shared/NotificationCenterPage";
import { NotificationDetailPage } from "@/pages/shared/NotificationDetailPage";
import { MarketingGrowthPage } from "@/pages/shared/MarketingGrowthPage";
import { UnauthorizedPage } from "@/pages/crm/UnauthorizedPage";
import { AccountProfilePage } from "@/pages/shared/AccountProfilePage";
import { AccountManagementPage } from "@/pages/admin/AccountManagementPage";
import { SetupPasswordPage } from "@/pages/shared/SetupPasswordPage";
import { SignupPage } from "@/pages/shared/SignupPage";
import { AppShell } from "@/widgets/app-shell/AppShell";

/**
 * Route tree cua CRM Portal.
 *
 * Dung code-based routing de khong can plugin sinh file. Route dong (vi du
 * `/crm/distribution`) se duoc sinh tu `ui_capability_manifest` khi san sang
 * man hinh tuong ung (docs/07 §4).
 */

/**
 * Route goc chi lo bao ve quyen truy cap, khong render gi.
 *
 * Cac route con: `/login` render trang dang nhup truc tiep, con cac route
 * khac nam trong `shellRoute` dung chung khung ung dung.
 *
 * Khong gan `AppShell` o day: `AppShell` tai manifest quyen hien thi, ma
 * manifest can access token. Trang dang nhup chua co token nen phai render
 * ngoai khung, neu khong se bao loi "khong tai duoc manifest" ngay khi mo
 * trang dang nhup.
 */
const rootRoute = createRootRoute({
  beforeLoad: async ({ location }) => {
    // Route đăng nhập phải nằm ngoài vòng bảo vệ token.
    //
    // `loginRoute` là con của `rootRoute`, nên `beforeLoad` này cũng chạy khi
    // người dùng mở `/crm/login`. Nếu không ngoại lệ, trang đăng nhập sẽ tự
    // chuyển hướng về chính nó và tạo vòng lặp vô hạn.
    //
    // Lưu ý: `location.pathname` ở đây đã được TanStack strip `basepath`, nên
    // nó là đường dẫn nội bộ của router (`/login`), không phải đường dẫn thật
    // trên trình duyệt (`/crm/login`).
    if (location.pathname.endsWith("/login")) {
      return;
    }
    // Trang đặt mật khẩu cũng nằm ngoài vòng bảo vệ token: người dùng bấm
    // link trong thông báo khi chưa đăng nhập, và chính token trong link là
    // bằng chứng xác thực.
    if (location.pathname.endsWith("/setup-password")) {
      return;
    }
    // Trang đăng ký qua link mời cũng nằm ngoài vòng bảo vệ token: người
    // được mời chưa có tài khoản, nên chắc chắn chưa đăng nhập được.
    if (location.pathname.endsWith("/signup")) {
      return;
    }
    if (getToken() === null) {
      throw redirect({
        to: "/login",
        search: { redirect: location.href },
      });
    }
  },
});

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  beforeLoad: () => {
    if (getToken() !== null) {
      throw redirect({ to: "/" });
    }
  },
  component: LoginPage,
});

/**
 * Trang đặt mật khẩu.
 *
 * Nằm NGOÀI `shellRoute`: người dùng bấm link trong thông báo khi chưa đăng
 * nhập, nên trang này phải hiện được mà không cần manifest quyền.
 *
 * Đường dẫn trên trình duyệt là `/crm/setup-password` (tiền tố cổng do
 * `basepath` của router thêm vào).
 */
const setupPasswordRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/setup-password",
  component: SetupPasswordPage,
});

/**
 * Trang đăng ký nhân sự qua link mời.
 *
 * Nằm NGOÀI `shellRoute`: người được mời chưa có tài khoản nên chưa đăng
 * nhập được, và trang này phải hiện được mà không cần manifest quyền.
 *
 * Đường dẫn trên trình duyệt là `/crm/signup?invite=<token>`.
 */
const signupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/signup",
  validateSearch: (search: Record<string, unknown>) => ({
    invite: typeof search.invite === "string" ? search.invite : undefined,
  }),
  component: SignupPage,
});

/**
 * Khung ứng dụng cho mọi trang đã đăng nhập.
 *
 * Route này không có `path`, nên là một layout không đường dẫn: nó render
 * `AppShell` nhưng không thêm segment nào vào URL. Các route con bên trong
 * vẫn dùng đường dẫn đầy đủ.
 *
 * Nhờ vậy trang đăng nhập nằm ngoài khung, không phải tải manifest quyền
 * hiển thị vốn cần access token.
 */
const shellRoute = createRoute({
  getParentRoute: () => rootRoute,
  // Route không đường dẫn cần `id` tường minh.
  id: "shell",
  component: AppShell,
});

const indexRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/",
  component: DashboardPage,
});

/** Studio Cây Tổ chức 6 cấp (docs/07 §7.2). */
const orgRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/org",
  component: OrgTreePage,
});

/** Workspace Sales & slide-over chi tiết (docs/07 §7.4). */
const leadsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/leads",
  component: LeadsWorkspacePage,
});

/**
 * Data cua nhanh (docs/07 §7.4).
 *
 * Backend tach "Data cua toi" va "Data nhanh" thanh hai muc menu. Ca hai cung
 * dung mot man hinh — pham vi duoc backend loc theo quyen, nen frontend khong
 * tu loc.
 */
const leadsBranchRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/leads/branch",
  component: LeadsWorkspacePage,
});

/** Trinh Phan bo data (chi doc) cho nhan vien CRM (docs/03 muc 2). */
const distributionRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/distribution",
  component: DataDistributionPage,
});

/**
 * Hop thu cho chia thu cong (docs/03 muc 3.3).
 *
 * `yeucau.md` §3.2.A: cap nao KHONG bat tu dong chia thi data dung lai o cap
 * do, co thong bao cho quan ly, va co phan giao cho cap duoi hoac nhan vien.
 *
 * Duong dan nay cung la noi thong bao "co data cho ban chia thu cong" tro toi
 * (`MANUAL_DATA_ARRIVED` -> `/distribution/queue` trong notify).
 */
const holdQueueRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/distribution/queue",
  component: HoldQueuePage,
});

/** Danh sach Khach hang (docs/07 §7.4). */
const customersRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/customers",
  component: CustomersPage,
});

/** Kho số Zero-Leakage (docs/07 §7.5). */
const poolRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/pool",
  component: PoolArenaPage,
});

/** Trung tâm Thông báo (docs/07 §7.8). */
const notificationsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/notifications",
  component: NotificationCenterPage,
});

/**
 * Trang đọc một thông báo (riêng biệt).
 *
 * Yêu cầu người dùng: phần thông báo phải có 1 trang riêng để đọc. Trang
 * danh sách chỉ giữ vai trò quản lý và lọc.
 */
const notificationDetailRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/notifications/$notificationId",
  component: NotificationDetailPage,
});

/** Marketing Growth & Sổ cái Hoa hồng 3 nguồn (docs/07 §7.6). */
const marketingRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/marketing",
  component: MarketingGrowthPage,
});

const unauthorizedRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/unauthorized",
  component: UnauthorizedPage,
});

/**
 * Quản lý tài khoản nhân sự trong nhánh.
 *
 * `yeucau.md` §2.4.B.1: cấp Trưởng phòng trở lên có nút tạo link mời và duyệt
 * nhân sự bước 1. Nhờ vậy cấp quản lý ở cổng Business cũng cần màn hình này,
 * dùng chung component với cổng Admin.
 */
const accountsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/users",
  component: AccountManagementPage,
});

/**
 * Trang Tai khoan ca nhan (Hồ sơ của tôi).
 *
 * Dùng chung component với cổng Admin: mỗi tài khoản nghiệp vụ đều có một
 * trang hồ sơ riêng để xem thông tin cá nhân, vị trí trong cây tổ chức và
 * quyền hiệu lực.
 */
const accountRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/account",
  component: AccountProfilePage,
});

const routeTree = rootRoute.addChildren([
  loginRoute,
  signupRoute,
  setupPasswordRoute,
  shellRoute.addChildren([
    indexRoute,
    orgRoute,
    leadsRoute,
    leadsBranchRoute,
    poolRoute,
    distributionRoute,
    holdQueueRoute,
    customersRoute,
    notificationsRoute,
    notificationDetailRoute,
    marketingRoute,
    accountRoute,
    accountsRoute,
    unauthorizedRoute,
  ]),
]);

/**
 * Router cua CRM Portal.
 *
 * `basepath` la `/crm` vi backend sinh menu theo duong dan `/crm/...`
 * (`services/iam/internal/domain/capability.go`). Bundle CRM duoc phuc vu o
 * goc cua Nginx (`location /` tra `index.crm.html`), nen `/crm/leads` la duong
 * dan day du tren trinh duyet va `/leads` la duong dan noi bo cua router.
 */
export const router = createRouter({
  routeTree,
  basepath: "/crm",
  defaultPreload: "intent",
});
