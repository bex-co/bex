import { createFileRoute } from "@tanstack/react-router";
import {
  projectSandboxGroupCreatePath,
  redirectPreservingSuffix,
} from "@/common/lib/render-alias";

/**
 * Render's project-scoped sandbox group create URL
 * `/project/<id>/sandbox-group/new` without an environment (w3/148): opens the
 * overview's New Sandbox Group dialog carrying `projectId` (and any extra
 * query and hash).
 */
export const Route = createFileRoute("/project/$projectId_/sandbox-group/new")({
  beforeLoad: ({ params, location }) => {
    redirectPreservingSuffix(
      projectSandboxGroupCreatePath(params.projectId),
      location,
    );
  },
});
