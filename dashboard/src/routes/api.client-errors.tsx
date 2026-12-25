import { createFileRoute } from "@tanstack/react-router";

// Browser crashes (`common/lib/client-errors.ts`) and the content security
// policy's refusals (`report-uri`, server/security-headers.ts) reach the pod's
// log here. Server code stays out of the client bundle, as `/api/sessions`.
export const Route = createFileRoute("/api/client-errors")({
  server: {
    handlers: ({ createHandlers }) =>
      createHandlers({
        POST: async ({ request }) => {
          const { receiveClientError } =
            await import("@/common/server-fn/client-errors");
          return receiveClientError(request);
        },
      }),
  },
});
