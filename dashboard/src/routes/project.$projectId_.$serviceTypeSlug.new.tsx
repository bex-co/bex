import { createFileRoute } from "@tanstack/react-router";
import {
  projectCreatePath,
  redirectCreateSlug,
} from "@/common/lib/render-alias";

/**
 * Render's project-scoped create URL `/project/<id>/<slug>/new` without an
 * environment (w3/148, w1/244): a service type's own slug opens its create
 * page with `?projectId=<id>`, and any other name its page outside the
 * project (`projectCreatePath`), keeping the query and hash as Render's
 * loader does (`redirectCreateSlug`), in the browser, where the hash is.
 */
export const Route = createFileRoute(
  "/project/$projectId_/$serviceTypeSlug/new",
)({
  ssr: false,
  beforeLoad: ({ params, location }) => {
    const slug = params.serviceTypeSlug;
    redirectCreateSlug(
      projectCreatePath(slug, params.projectId),
      slug,
      location,
    );
  },
});
