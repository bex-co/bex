import { Activity, Settings } from "lucide-react";
import {
  resourcePageNav,
  resourcePageNavItem,
} from "@/common/components/dashboard-layout/resource-page-nav";

// A webhook's pages, as Render's sidebar lists them
// (docs/render-artifacts/webhooks-ui.md): Activity, also the bare URL's page
// (w3/m707), then Settings. One source of truth: the webhook's tab bar
// (routes/webhook.$webhookId.tsx) and the top bar's last crumb draw it.
export const WEBHOOK_PAGES = [
  resourcePageNavItem(
    "/webhook/$webhookId/activity",
    "webhooks.tabActivity",
    Activity,
    ["", "/activity/*"],
  ),
  resourcePageNavItem(
    "/webhook/$webhookId/settings",
    "webhooks.tabSettings",
    Settings,
    ["/settings/*"],
  ),
];

const NAV = resourcePageNav("/webhook/$webhookId", [{ items: WEBHOOK_PAGES }]);

/** Whether the entry `to` is the page `pathname` is on. */
export function isWebhookPageOpen(
  pathname: string,
  webhookId: string,
  to: string,
): boolean {
  return NAV.isActive(pathname, webhookId, to);
}
