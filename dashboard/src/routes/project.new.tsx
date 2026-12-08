import { createFileRoute } from "@tanstack/react-router";
import { redirectPreservingSuffix } from "@/common/lib/render-alias";

/**
 * Singular create alias for Projects (`/project/new`, w3-routine/215):
 * redirects to `/?new=project` (matching `routes/new.project.tsx`), keeping
 * any extra query params and hash, instead of falling into `project.$projectId`
 * with `projectId="new"`.
 */
export const Route = createFileRoute("/project/new")({
  beforeLoad: ({ location }) => {
    redirectPreservingSuffix("/?new=project", location);
  },
});
