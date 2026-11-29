import { createFileRoute } from "@tanstack/react-router";
import { redirectPreservingSuffix } from "@/common/lib/render-alias";

/**
 * Render's `/jules` shortcut (w3/146): Render's router sends `/jules` to
 * `/u/settings#api-keys`, which lands on bex's Account Settings API Keys card.
 */
export const Route = createFileRoute("/jules")({
  beforeLoad: ({ location }) => {
    redirectPreservingSuffix("/settings#api-keys", location);
  },
});
