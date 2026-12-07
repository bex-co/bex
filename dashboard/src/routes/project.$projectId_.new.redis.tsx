import { createFileRoute } from "@tanstack/react-router";
import {
  projectPagePath,
  redirectPreservingSuffix,
} from "@/common/lib/render-alias";

/**
 * Render's project-scoped Key Value create URL `/project/<id>/new/redis`
 * without an environment (w3/148): opens `/new/redis?projectId=<id>` with any
 * extra query and hash kept.
 */
export const Route = createFileRoute("/project/$projectId_/new/redis")({
  beforeLoad: ({ params, location }) => {
    redirectPreservingSuffix(
      projectPagePath("/new/redis", params.projectId),
      location,
    );
  },
});
