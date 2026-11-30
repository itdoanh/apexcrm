import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { getToken } from "@/shared/api/client";
import { LoginPage } from "@/pages/crm/LoginPage";
import { DashboardPage } from "@/pages/crm/DashboardPage";
import { UnauthorizedPage } from "@/pages/crm/UnauthorizedPage";
import { AppShell } from "@/widgets/app-shell/AppShell";

/**
 * Route tree cua CRM Portal.
 *
 * Dung code-based routing de khong can plugin sinh file. Route dong (vi du
 * `/crm/distribution`) se duoc sinh tu `ui_capability_manifest` khi san sang
 * man hinh tuong ung (docs/07 §4).
 */

const rootRoute = createRootRoute({
  beforeLoad: async ({ location }) => {
    if (getToken() === null) {
      throw redirect({
        to: "/login",
        search: { redirect: location.href },
      });
    }
  },
  component: AppShell,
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

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: DashboardPage,
});

const unauthorizedRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/unauthorized",
  component: UnauthorizedPage,
});

const routeTree = rootRoute.addChildren([
  loginRoute,
  indexRoute,
  unauthorizedRoute,
]);

/** Router cua CRM Portal. */
export const router = createRouter({
  routeTree,
  defaultPreload: "intent",
});
