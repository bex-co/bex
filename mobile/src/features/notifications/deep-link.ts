export const notificationEvents = [
  "deploy_started",
  "deploy_succeeded",
  "deploy_failed",
  "server_failed",
  "server_available",
  "service_suspended",
  "service_resumed",
  "cron_failed",
  "agent_needs_decision",
  "agent_pr_ready",
  "agent_failed",
  "agent_automation_paused",
  "postgres_unavailable",
  "postgres_available",
  "key_value_unhealthy",
  "key_value_available",
  "postgres_backup_failed",
  "postgres_restore_failed",
  "postgres_upgrade_failed",
] as const;

type NotificationEvent = (typeof notificationEvents)[number];
type DashboardRoute = `/automations/aut-${string}`;
export type NotificationRoute =
  | `/services/srv-${string}`
  | `/services/crn-${string}`
  | `/databases/dpg-${string}`
  | `/key-values/red-${string}`
  | `/sessions/ags-${string}`
  | DashboardRoute;

export type NotificationEnvelope = {
  schema: "bex.notification.v1";
  notificationId: string;
  event: NotificationEvent;
  route: NotificationRoute;
  subject: string;
  workspaceId: string;
  sessionId: string;
};

const eventSet = new Set<string>(notificationEvents);
const eventName = /^[a-z][a-z0-9_]{0,63}$/;
const notificationId = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$/;
const bindingID = /^[A-Za-z0-9][A-Za-z0-9._:-]{0,199}$/;
const routes = [
  /^\/services\/(?:srv|crn)-[a-z0-9]{1,64}$/,
  /^\/databases\/dpg-[a-z0-9]{1,64}$/,
  /^\/key-values\/red-[a-z0-9]{1,64}$/,
  /^\/sessions\/ags-[a-z0-9]{1,64}$/,
  /^\/automations\/aut-[a-z0-9]{1,64}$/,
];

const isId = (value: unknown): value is string =>
  typeof value === "string" && notificationId.test(value);
const isRoute = (value: unknown): value is NotificationRoute =>
  typeof value === "string" &&
  !value.includes("?") &&
  !value.includes("#") &&
  !value.includes("..") &&
  routes.some((pattern) => pattern.test(value));

/**
 * Whether an inbox item names an alert and one of the app's own routes. Its
 * event can be one that a newer server added, for which the server's words are
 * all there is to show: the inbox comes from the authenticated API, unlike the
 * content of a push, whose events are a closed list.
 */
export function hasInboxDestination(item: {
  id?: unknown;
  event?: unknown;
  route?: unknown;
}): boolean {
  return (
    isId(item.id) &&
    typeof item.event === "string" &&
    eventName.test(item.event) &&
    isRoute(item.route)
  );
}

export function parseNotificationEnvelope(
  value: unknown,
): NotificationEnvelope | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const record = value as Record<string, unknown>;
  const keys = Object.keys(record).sort();
  if (
    keys.join(",") !==
    "event,notificationId,route,schema,sessionId,subject,workspaceId"
  )
    return null;
  if (record.schema !== "bex.notification.v1") return null;
  if (!isId(record.notificationId)) return null;
  if (typeof record.event !== "string" || !eventSet.has(record.event)) {
    return null;
  }
  if (
    typeof record.subject !== "string" ||
    typeof record.workspaceId !== "string" ||
    typeof record.sessionId !== "string" ||
    !bindingID.test(record.subject) ||
    !bindingID.test(record.workspaceId) ||
    !bindingID.test(record.sessionId)
  ) {
    return null;
  }
  if (!isRoute(record.route)) return null;
  return record as NotificationEnvelope;
}

// The app has no automations screen, so an automation's route opens its page
// on the dashboard; every other route is an app screen.
export function isDashboardRoute(
  route: NotificationRoute,
): route is DashboardRoute {
  return route.startsWith("/automations/");
}

export function notificationMatchesBinding(
  envelope: NotificationEnvelope,
  binding: { subject: string; workspaceId: string; sessionId: string } | null,
): boolean {
  return (
    binding !== null &&
    envelope.subject === binding.subject &&
    envelope.workspaceId === binding.workspaceId &&
    envelope.sessionId === binding.sessionId
  );
}
