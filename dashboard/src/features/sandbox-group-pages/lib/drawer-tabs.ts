import type { en } from "@/i18n";

/** The sandbox drawer's tabs in Render's order: Events, Logs, Shell, Details
 *  (Render's `configurations`). Render's drawer has no Snapshots tab: a
 *  snapshot is reached from the event that took it (w8-routine/503). */
export const SANDBOX_DRAWER_TABS = [
  "events",
  "logs",
  "shell",
  "details",
] as const;
export type SandboxDrawerTab = (typeof SANDBOX_DRAWER_TABS)[number];

/** Each sandbox drawer tab's label, for the drawer and its loading frame. */
export const SANDBOX_DRAWER_TAB_LABEL = {
  events: "sandboxGroupPages.tabEvents",
  logs: "sandboxGroupPages.tabLogs",
  shell: "sandboxGroupPages.tabShell",
  details: "sandboxGroupPages.tabDetails",
} as const satisfies Record<SandboxDrawerTab, keyof typeof en>;

export function isSandboxDrawerTab(value: unknown): value is SandboxDrawerTab {
  return (
    typeof value === "string" &&
    (SANDBOX_DRAWER_TABS as readonly string[]).includes(value)
  );
}

/** The image drawer's tabs, Render's Versions, Details and Sandboxes. */
export const IMAGE_DRAWER_TABS = ["versions", "details", "sandboxes"] as const;
export type ImageDrawerTab = (typeof IMAGE_DRAWER_TABS)[number];

export function isImageDrawerTab(value: unknown): value is ImageDrawerTab {
  return (
    typeof value === "string" &&
    (IMAGE_DRAWER_TABS as readonly string[]).includes(value)
  );
}
