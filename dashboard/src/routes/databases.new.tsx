import { createFileRoute } from "@tanstack/react-router";
import { redirectPreservingSuffix } from "@/common/lib/render-alias";

/**
 * Create alias for Postgres databases (`/databases/new`, w3-routine/215):
 * redirects to Render's `/new/database` create page, keeping any query (such
 * as `?projectId=…`) and hash, instead of falling into `databases.$databaseId`
 * with `databaseId="new"`.
 */
export const Route = createFileRoute("/databases/new")({
  beforeLoad: ({ location }) => {
    redirectPreservingSuffix("/new/database", location);
  },
});
