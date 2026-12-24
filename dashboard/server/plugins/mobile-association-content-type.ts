import { definePlugin } from "nitro";

import { isAssociationPath } from "../association-paths";

// Nitro's static-file handler assigns text/plain to Apple's intentionally
// extensionless AASA filename after route-rule headers run. Override it at the
// response hook—the final response boundary—so both OS verifiers receive JSON.
// A refusal (`middleware/association-miss.ts`) keeps its own type.
export default definePlugin((nitroApp) => {
  nitroApp.hooks?.hook("response", (response, event) => {
    if (response.ok && isAssociationPath(new URL(event.req.url).pathname)) {
      response.headers.set("content-type", "application/json; charset=utf-8");
    }
  });
});
