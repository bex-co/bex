import { createFileRoute } from "@tanstack/react-router";
import {
  projectPagePath,
  redirectPreservingSuffix,
} from "@/common/lib/render-alias";

/**
 * Render's project-scoped Build Source create URL
 * `/project/<id>/build-sources/new` (w22/113), where its New menu links from a
 * project's pages: opens `/build-sources/new?projectId=<id>` with any extra
 * query and hash kept.
 */
export const Route = createFileRoute("/project/$projectId_/build-sources/new")({
  beforeLoad: ({ params, location }) => {
    redirectPreservingSuffix(
      projectPagePath("/build-sources/new", params.projectId),
      location,
    );
  },
});
