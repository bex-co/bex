import { createFileRoute, redirect } from "@tanstack/react-router";
import { inviteHandoffHref } from "@/common/lib/invite-token";

/** The link in a workspace invite's email, at Render's path (w10/079). */
export const Route = createFileRoute("/team-invite/$")({
  beforeLoad: ({ params }) => {
    throw redirect({
      href: inviteHandoffHref("workspace", params._splat),
      replace: true,
    });
  },
});
