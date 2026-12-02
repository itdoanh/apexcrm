import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { getToken } from "@/shared/api/client";
import { getAdminToken } from "@/shared/api/admin-client";
import { LoginPage } from "@/pages/admin/LoginPage";
import { SystemAdminConsolePage } from "@/pages/admin/SystemAdminConsolePage";
import { AdminHomePage } from "@/pages/admin/AdminHomePage";
import { UnauthorizedPage } from "@/pages/admin/UnauthorizedPage";
import { StatusBuilderPage } from "@/pages/admin/StatusBuilderPage";
import { AuditInspectorPage } from "@/pages/admin/AuditInspectorPage";
import { FeatureFlagsPage } from "@/pages/admin/FeatureFlagsPage";
import { DataDistributionPage } from "@/pages/admin/DataDistributionPage";
import { BroadcastAdminPage } from "@/pages/admin/BroadcastAdminPage";
import { OrgTreePage } from "@/pages/shared/OrgTreePage";
import { MarketingGrowthPage } from "@/pages/shared/MarketingGrowthPage";
import { NotificationCenterPage } from "@/pages/shared/NotificationCenterPage";
import { NotificationDetailPage } from "@/pages/shared/NotificationDetailPage";
import { AdminAccountManagementPage } from "@/pages/admin/AdminAccountManagementPage";
import { CapabilityMatrixPage } from "@/pages/admin/CapabilityMatrixPage";
import { AccountProfilePage } from "@/pages/shared/AccountProfilePage";
import { SetupPasswordPage } from "@/pages/shared/SetupPasswordPage";
import { SignupPage } from "@/pages/shared/SignupPage";
import { AdminShell } from "@/widgets/app-shell/AdminShell";

/**
 * Route tree cua System Admin Portal.
 *
 * Route danh sach dung `ui_capability_manifest` de an hien theo quyen.
 */

/**
 * Route goc chi lo bao ve quyen truy cap, khong render gi.
 *
 * Cac route con: `/login` render trang dang nhup truc tiep, con cac route
 * khac nam trong `shellRoute` dung chung khung ung dung.
 *
 * Khong gan khung ung dung o day: khung do tai manifest quyen hien thi, ma
 * manifest can access token. Trang dang nhup chua co token nen phai render
 * ngoai khung, neu khong se bao loi "khong tai duoc manifest" ngay khi mo
 * trang dang nhup.
 */
const rootRoute = createRootRoute({
  beforeLoad: async ({ location }) => {
    // Route đăng nhập phải nằm ngoài vòng bảo vệ token.
    //
    // `loginRoute` là con của `rootRoute`, nên `beforeLoad` này cũng chạy khi
    // người dùng mở `/login`. Nếu không ngoại lệ, trang đăng nhập sẽ tự
    // chuyển hướng về chính nó và tạo vòng lặp vô hạn.
    if (location.pathname === "/login") {
      return;
    }
    if (location.pathname === "/system-admin") {
      return;
    }
    // Trang đặt mật khẩu nằm ngoài vòng bảo vệ token: người dùng bấm link
    // trong thông báo khi chưa đăng nhập.
    if (location.pathname === "/setup-password") {
      return;
    }
    // Trang đăng ký qua link mời cũng nằm ngoài vòng bảo vệ token: người
    // được mời chưa có tài khoản nên chắc chắn chưa đăng nhập được.
    if (location.pathname === "/signup") {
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
 * Bang dieu khien cua tai khoan Quan tri He thong (System Admin).
 *
 * Route nay nam NGOAI `shellRoute` vi no khong dung manifest nghiep vu:
 * manifest la API cua tai khoan nghiep vu, ma System Admin khong duoc goi
 * route nghiep vu (`yeucau.md` §2.1). Trang nay goi duoc `/api/v1/admin/*`
 * bang token quan tri rieng.
 */
const systemAdminRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/system-admin",
  beforeLoad: () => {
    if (getAdminToken() === null) {
      throw redirect({ to: "/login" });
    }
  },
  component: SystemAdminConsolePage,
});

/**
 * Khung ứng dụng cho mọi trang đã đăng nhập.
 *
 * Route này không có `path`, nên là một layout không đường dẫn: nó render
 * `AdminShell` nhưng không thêm segment nào vào URL. Các route con bên trong
 * vẫn dùng đường dẫn đầy đủ.
 *
 * Nhờ vậy trang đăng nhập nằm ngoài khung, không phải tải manifest quyền
 * hiển thị vốn cần access token.
 */
/**
 * Trang đặt mật khẩu.
 *
 * Nằm ngoài `shellRoute` vì người dùng bấm link trong thông báo khi chưa đăng
 * nhập. Đường dẫn thật trên trình duyệt là `/admin/setup-password`.
 */
const setupPasswordRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/setup-password",
  component: SetupPasswordPage,
});

/**
 * Trang đăng ký nhân sự qua link mời.
 *
 * Nằm ngoài `shellRoute` vì người được mời chưa có tài khoản. Đường dẫn
 * thật trên trình duyệt là `/admin/signup?invite=<token>`.
 */
const signupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/signup",
  validateSearch: (search: Record<string, unknown>) => ({
    invite: typeof search.invite === "string" ? search.invite : undefined,
  }),
  component: SignupPage,
});

const shellRoute = createRoute({
  getParentRoute: () => rootRoute,
  // Route không đường dẫn cần `id` tường minh.
  id: "shell",
  component: AdminShell,
});

const indexRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/",
  component: AdminHomePage,
});

/** Trình xây dựng Trạng thái & Luật SLA (docs/07 §7.7 mục 1). */
const statusesRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/statuses",
  component: StatusBuilderPage,
});

/** Trình khám phá Nhật ký Audit ClickHouse (docs/07 §7.7 mục 2). */
const auditRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/audit",
  component: AuditInspectorPage,
});

/** Trung tâm Phát Thông báo & Bảo trì (docs/07 §7.7 mục 3). */
const broadcastsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/broadcasts",
  component: BroadcastAdminPage,
});

/** Quản lý Cờ tính năng (docs/07 §7.7). */
const featureFlagsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/feature-flags",
  component: FeatureFlagsPage,
});

/** Phân bổ Data & Khóa xuyên tầng (docs/03 mục 2, docs/07 §7.3). */
const distributionRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/distribution",
  component: DataDistributionPage,
});

/**
 * Cây tổ chức (docs/07 §7.2).
 *
 * Dùng chung component với cổng CRM: cùng một nguồn sự thật về cây tổ chức,
 * khác nhau ở phạm vi dữ liệu mà backend lọc theo quyền.
 */
const orgRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/org",
  component: OrgTreePage,
});

/** Marketing & Hoa hồng (docs/07 §7.6). */
const marketingRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/marketing",
  component: MarketingGrowthPage,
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
 * Dùng chung component với cổng CRM: cùng một nguồn sự thật về thông báo.
 */
const notificationDetailRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/notifications/$notificationId",
  component: NotificationDetailPage,
});

/**
 * Quản lý tài khoản nhân sự.
 *
 * Trang chi tiết: vòng đời tài khoản, duyệt hồ sơ và chia sẻ link đăng ký.
 */
const accountsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/users",
  component: AdminAccountManagementPage,
});

const unauthorizedRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/unauthorized",
  component: UnauthorizedPage,
});

/**
 * Ma tran quyen & tinh nang.
 *
 * Cho phep Admin bat tat tung chuc nang chi tiet theo toan cay, theo nut to
 * chuc hoac theo tung tai khoan.
 */
const capabilitiesRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/capabilities",
  component: CapabilityMatrixPage,
});

/**
 * Trang Tai khoan ca nhan (Hồ sơ của tôi).
 *
 * Dùng chung component với cổng CRM: mỗi tài khoản nghiệp vụ đều có một
 * trang hồ sơ riêng để xem thông tin cá nhân, vị trí trong cây tổ chức và
 * quyền hiệu lực.
 */
const accountProfileRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/account",
  component: AccountProfilePage,
});

const routeTree = rootRoute.addChildren([
  loginRoute,
  signupRoute,
  setupPasswordRoute,
  systemAdminRoute,
  shellRoute.addChildren([
    indexRoute,
    statusesRoute,
    auditRoute,
    broadcastsRoute,
    featureFlagsRoute,
    distributionRoute,
    orgRoute,
    marketingRoute,
    notificationsRoute,
    notificationDetailRoute,
    accountsRoute,
    accountProfileRoute,
    capabilitiesRoute,
    unauthorizedRoute,
  ]),
]);

/**
 * Router cua System Admin Portal.
 *
 * `basepath` là `/admin` vì bundle admin duoc phuc vu duoi duong dan `/admin/`
 * (Nginx: `location /admin/` tra `index.admin.html`). Khai bao `basepath` thi
 * router biet duong dan that cua tung route, nen khong tim nham `Not Found`.
 */
export const router = createRouter({
  routeTree,
  basepath: "/admin",
  defaultPreload: "intent",
});
