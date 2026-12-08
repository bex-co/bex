import { createFileRoute } from "@tanstack/react-router";
import { redirectPreservingSuffix } from "@/common/lib/render-alias";

/**
 * Singular create alias for Webhooks (`/webhook/new`, w3-routine/215):
 * redirects to `/webhooks/new`, keeping any query and hash, instead of falling
 * into `webhook.$webhookId` with `webhookId="new"`.
 */
export const Route = createFileRoute("/webhook/new")({
  beforeLoad: ({ location }) => {
    redirectPreservingSuffix("/webhooks/new", location);
  },
});
