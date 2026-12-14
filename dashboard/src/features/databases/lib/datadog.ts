/**
 * The Datadog sites bex-api sends a database's metrics to (w2/130): the four
 * of Render's Datadog site list. US1 is Render's default, and the site an
 * omitted one means.
 */
export const DATADOG_SITES = ["US1", "US3", "US5", "EU1"] as const;

export const DEFAULT_DATADOG_SITE = "US1";
