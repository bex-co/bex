import { createFileRoute } from "@tanstack/react-router";
import {
  projectCreatePath,
  redirectPreservingSuffix,
} from "@/common/lib/render-alias";

/**
 * Render's project-scoped Postgres create URL `/project/<id>/new/database`
 * without an environment (w3/148): opens `/new/database?projectId=<id>` with
 * any extra query and hash kept.
 */
export const Route = createFileRoute("/project/$projectId_/new/database")({
  beforeLoad: ({ params, location }) => {
    redirectPreservingSuffix(
      projectCreatePath("database", params.projectId),
      location,
    );
  },
});
