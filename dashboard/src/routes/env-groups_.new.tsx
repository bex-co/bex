import { createFileRoute } from "@tanstack/react-router";
import {
  redirectCreateSlug,
  renderCreateSlugLanding,
} from "@/common/lib/render-alias";

/**
 * `/env-groups/new`, one of Render's create slugs (w3/m705): New Environment
 * Group, not a group named `new` under `env-groups_.$groupId`, opened bare
 * as Render's loader opens it, in the browser, where the hash is (w1/244).
 */
export const Route = createFileRoute("/env-groups_/new")({
  ssr: false,
  beforeLoad: ({ location }) => {
    redirectCreateSlug(
      renderCreateSlugLanding("env-groups"),
      "env-groups",
      location,
    );
  },
});
