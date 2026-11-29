import { createFileRoute } from "@tanstack/react-router";
import {
  redirectPreservingSuffix,
  searchParamFromHref,
  selectRepoLanding,
} from "@/common/lib/render-alias";

/**
 * Render's `/select-repo` repository picker (w3/148; e.g.
 * `/select-repo?type=blueprint`). bex embeds repository selection on each
 * create form, so `?type=` opens the matching form (`/blueprint/new`,
 * `/web/new`, …) and an absent or unknown type opens `/web/new`, with the
 * query and hash kept.
 */
export const Route = createFileRoute("/select-repo")({
  beforeLoad: ({ location }) => {
    redirectPreservingSuffix(
      selectRepoLanding(searchParamFromHref(location.href, "type")),
      location,
    );
  },
});
