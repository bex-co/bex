import { definePlugin } from "nitro";
import type { H3Event } from "nitro/h3";

import { isAssetsPath } from "../assets-paths";
import { NEVER_STORED } from "../security-headers";

// Runs after route-rule headers. HTML embeds the visitor's Kratos session, so
// it is never `public`; a missing asset file (`isAssetsPath`) must not keep
// the route rule's immutable header (w21/m394 t004, R25-08).
//
// For the same reason a page varies by cookie. Back and Forward show a page the
// browser stored without asking for it again, `no-cache` or not, but only while
// the cookies are those it was stored under, so a page never comes back to
// another sign-in (docs/ADR012-auth.md § 8c-2). Only pages say so: an asset is
// the same for everyone.
//
// The path is the event's own, decoded, as the middlewares read it. The hook's
// declared event type leaves `url` out.
export default definePlugin((nitroApp) => {
  nitroApp.hooks?.hook("response", (response, event) => {
    const isHTML = /\btext\/html\b/i.test(
      response.headers.get("content-type") ?? "",
    );
    if (isHTML) response.headers.append("vary", "Cookie");
    if (
      isHTML &&
      /\bpublic\b/i.test(response.headers.get("cache-control") ?? "")
    ) {
      response.headers.set("cache-control", NEVER_STORED);
    } else if (
      response.status === 404 &&
      isAssetsPath((event as H3Event).url.pathname)
    ) {
      response.headers.set("cache-control", "no-store");
    }
  });
});
