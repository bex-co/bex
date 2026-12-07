import { createFileRoute } from "@tanstack/react-router";
import {
  redirectCreateSlug,
  renderCreateSlugLanding,
} from "@/common/lib/render-alias";

/**
 * Render's `/:serviceTypeSlug/new` (w3/m705, w1/244): `/postgres/new`,
 * `/kv/new`, `/background-worker/new` and the rest of Render's create slugs
 * open their create page, and any other name the `/new` landing, bare, as
 * Render's loader sends them; another case of a service type's own slug
 * (`/WEB/new`, which its case-sensitive page leaves to this route) keeps the
 * query. Every other route under a first segment bex serves answers first.
 *
 * The redirect runs in the browser, as Render's does: a server redirect
 * cannot see the hash, and the browser carries it to the new URL.
 */
export const Route = createFileRoute("/$serviceTypeSlug/new")({
  ssr: false,
  beforeLoad: ({ params, location }) => {
    const slug = params.serviceTypeSlug;
    redirectCreateSlug(renderCreateSlugLanding(slug), slug, location);
  },
});
