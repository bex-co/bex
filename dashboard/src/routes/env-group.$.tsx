import { createFileRoute } from "@tanstack/react-router";
import {
  envGroupAliasPath,
  redirectCreateSlug,
  redirectOrNotFound,
  splatParts,
} from "@/common/lib/render-alias";

const isCreate = (splat: string | undefined) => splatParts(splat)[0] === "new";

/**
 * Render's environment group URL, `/env-group/<evg-id>` (w3/m705; Render's
 * `urls` chunk builds `/env-group/${id}`): redirects to bex's
 * `/env-groups/<evg-id>` with the query and hash kept. A sub-path lands on
 * the group, Render's group having one page; `/env-group/new` reaches
 * Render's create slug loader, which opens New Environment Group bare, in
 * the browser, where the hash is (w1/244), and a path with no id is not
 * found.
 */
export const Route = createFileRoute("/env-group/$")({
  ssr: ({ params }) =>
    params.status === "success" && !isCreate(params.value._splat),
  beforeLoad: ({ params, location }) => {
    const path = envGroupAliasPath(splatParts(params._splat));
    if (path && isCreate(params._splat)) {
      redirectCreateSlug(path, "env-group", location);
    }
    redirectOrNotFound(path, location);
  },
});
