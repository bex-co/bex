import { createFileRoute } from "@tanstack/react-router";
import { SandboxGroupCredentialsPageSkeleton } from "@/features/sandbox-group-pages/components/group-page-skeletons";
import { SandboxGroupCredentialsPage } from "@/features/sandbox-group-pages/components/credentials-page";
import { sandboxGroupPageHead } from "@/features/sandbox-group-pages/lib/page-head";

/**
 * A sandbox group's Credentials page, Render's `credentials` (w6/m865):
 * its brokered credentials' rules, versions and secrets.
 */
export const Route = createFileRoute(
  "/sandbox-groups_/$sandboxGroupId/credentials",
)({
  head: sandboxGroupPageHead("sandboxGroupPages.navCredentials"),
  component: SandboxGroupCredentialsPage,
  pendingComponent: SandboxGroupCredentialsPageSkeleton,
});
