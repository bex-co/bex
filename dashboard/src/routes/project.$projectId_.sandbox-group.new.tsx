import { createFileRoute } from "@tanstack/react-router";
import {
  projectSandboxGroupCreatePath,
  redirectPreservingSuffix,
} from "@/common/lib/render-alias";

/**
 * Render's project-scoped sandbox group create URL
 * `/project/<id>/sandbox-group/new` without an environment (w3/148, w3/156):
 * opens `/sandbox-group/new?projectId=<id>` with any extra query and hash kept.
 */
export const Route = createFileRoute("/project/$projectId_/sandbox-group/new")({
  beforeLoad: ({ params, location }) => {
    redirectPreservingSuffix(
      projectSandboxGroupCreatePath(params.projectId),
      location,
    );
  },
});
