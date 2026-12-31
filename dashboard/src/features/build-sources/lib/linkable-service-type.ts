/**
 * Service types Render allows linking to a Build Source (`buildSourceLinkTypes`
 * in `lego/backend/internal/apps/build_sources.go`). `static_site` is excluded.
 */
const LINKABLE_SERVICE_TYPES = new Set([
  "web_service",
  "private_service",
  "background_worker",
  "cron_job",
]);

export function isLinkableServiceType(
  type: string | null | undefined,
): boolean {
  return type != null && LINKABLE_SERVICE_TYPES.has(type);
}
