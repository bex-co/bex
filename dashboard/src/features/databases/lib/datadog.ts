/**
 * The Datadog sites bex-api sends a database's metrics to: the four of
 * Render's Datadog site list. US1 is Render's default, and the site an
 * omitted one means. bex-api reads Render's dashboard id `EU` as `EU1`, and
 * answers `EU1` (w6/m1097).
 */
export const DATADOG_SITES = ["US1", "US3", "US5", "EU1"] as const;

export const DEFAULT_DATADOG_SITE = "US1";

/**
 * The longest key Render's Add Datadog API Key dialog takes (its schema's
 * `max(100)`, w6/m1098). bex-api itself takes up to 256.
 */
export const DATADOG_API_KEY_MAX_LENGTH = 100;

/**
 * bex's page on Datadog monitoring, which the dialog's "Read the docs" opens
 * where Render's opens Render's own (w3-routine/363).
 */
export const DATADOG_DOCS_URL = "https://bex.co/docs/platform/postgres-datadog";

/**
 * Where the dialog sends an error: Datadog's authentication docs for an
 * invalid key, as Render's does, else the errors on bex's page.
 */
export function datadogErrorHref(message: string): string {
  return message.includes("invalid Datadog API key")
    ? "https://docs.datadoghq.com/api/latest/authentication/"
    : `${DATADOG_DOCS_URL}#errors`;
}
