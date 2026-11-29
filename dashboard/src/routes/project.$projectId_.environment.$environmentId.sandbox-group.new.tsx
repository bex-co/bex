import { createFileRoute, redirect } from "@tanstack/react-router";
import { canonicalEnvironmentLinkId } from "@/features/environments/lib/link-id";

/**
 * Render's sandbox group create URL inside an environment (w1/m684). bex
 * creates a group in the overview's New Sandbox Group dialog, so this opens
 * that dialog with the environment chosen.
 */
export const Route = createFileRoute(
  "/project/$projectId_/environment/$environmentId/sandbox-group/new",
)({
  beforeLoad: ({ params }) => {
    throw redirect({
      to: "/",
      search: {
        new: "sandbox-group",
        environmentId: canonicalEnvironmentLinkId(params.environmentId),
      },
      replace: true,
    });
  },
});
