import { getRequest } from "@tanstack/react-start/server";

/** The configured public origin (`BEX_DASHBOARD_URL`): behind the ingress the
 * request's own URL says `http:`. Without one, as in local dev, the request's. */
export function getDashboardOriginOnServer(): string | null {
  const configured = process.env.BEX_DASHBOARD_URL ?? "";
  return new URL(URL.canParse(configured) ? configured : getRequest().url)
    .origin;
}
