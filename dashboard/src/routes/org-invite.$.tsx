import { createFileRoute, redirect } from "@tanstack/react-router";
import { inviteHandoffHref } from "@/common/lib/invite-token";

/** The link in an organization invite's email, at Render's path (w10/079). */
export const Route = createFileRoute("/org-invite/$")({
  beforeLoad: ({ params }) => {
    throw redirect({
      href: inviteHandoffHref("organization", params._splat),
      replace: true,
    });
  },
});
