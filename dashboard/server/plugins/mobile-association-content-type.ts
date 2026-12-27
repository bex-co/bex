import { definePlugin } from "nitro";
import type { H3Event } from "nitro/h3";

import { isAssociationPath } from "../association-paths";

// Nitro's static-file handler assigns text/plain to Apple's intentionally
// extensionless AASA filename after route-rule headers run. Override it at the
// response hook—the final response boundary—so both OS verifiers receive JSON.
// A refusal (`middleware/association-miss.ts`) keeps its own type. The path is
// the event's own, decoded, as that middleware reads it.
export default definePlugin((nitroApp) => {
  nitroApp.hooks?.hook("response", (response, event) => {
    if (response.ok && isAssociationPath((event as H3Event).url.pathname)) {
      response.headers.set("content-type", "application/json; charset=utf-8");
    }
  });
});
