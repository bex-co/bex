import { Braces, Package, Rocket, Settings } from "lucide-react";
import {
  resourcePageNav,
  resourcePageNavItem,
  type ResourcePageNavItem,
} from "@/common/components/dashboard-layout/resource-page-nav";
import type { BuildSourceView } from "@/features/build-sources/types";

// A Build Source's pages, in the order and with the icons of Render's sidebar
// (`Builds`, then Manage: `Services`, `Environment`, `Settings`; its entry
// chunk `index-D8BgFBVb.js`, 2026-12-30). One source of truth: the Build
// Source's tab bar (build-source-layout.tsx) and the top bar's last crumb
// draw it.
const ROUTE = "/build-sources/$buildSourceId";

const BUILDS = resourcePageNavItem(ROUTE, "buildSources.tabBuilds", Package, [
  "/builds",
  "/builds/*",
]);
export const BUILD_SOURCE_SERVICES = resourcePageNavItem(
  `${ROUTE}/services`,
  "buildSources.tabServices",
  Rocket,
  ["/services/*"],
);
const ENVIRONMENT = resourcePageNavItem(
  `${ROUTE}/environment`,
  "buildSources.tabEnvironment",
  Braces,
  ["/environment/*"],
);
const SETTINGS = resourcePageNavItem(
  `${ROUTE}/settings`,
  "buildSources.tabSettings",
  Settings,
  ["/settings/*"],
);
const PAGES = [BUILDS, BUILD_SOURCE_SERVICES, ENVIRONMENT, SETTINGS];

const NAV = resourcePageNav(ROUTE, [{ items: PAGES }]);

/** A Build Source's pages: one made from an image builds nothing, and has no
 *  build environment. */
export function buildSourcePages(
  kind: BuildSourceView["kind"],
): ResourcePageNavItem[] {
  return PAGES.filter((page) => page !== ENVIRONMENT || kind === "git");
}

/** Whether the entry `to` is the page `pathname` is on. */
export function isBuildSourcePageOpen(
  pathname: string,
  buildSourceId: string,
  to: string,
): boolean {
  return NAV.isActive(pathname, buildSourceId, to);
}
