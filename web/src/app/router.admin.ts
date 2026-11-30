import {
  createRootRoute,
  createRoute,
  createRouter,
  redirect,
} from "@tanstack/react-router";
import { getToken } from "@/shared/api/client";
import { LoginPage } from "@/pages/admin/LoginPage";
import { AdminHomePage } from "@/pages/admin/AdminHomePage";
import { UnauthorizedPage } from "@/pages/admin/UnauthorizedPage";

/**
 * Route tree cua System Admin Portal.
 *
 * Route danh sach dung `ui_capability_manifest` de an hien theo quyen.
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
  component: AdminHomePage,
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

/** Router cua System Admin Portal. */
export const router = createRouter({
  routeTree,
  defaultPreload: "intent",
});
