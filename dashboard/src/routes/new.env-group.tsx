import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { NewEnvGroupPageSkeleton } from "@/features/env-groups/components/new-env-group-skeleton";
import { NewEnvGroupPage } from "@/features/env-groups/pages/new-env-group-page";

/** Render's New Environment Group page, `/new/env-group` (w1/m684): a
 *  workspace group, opened from Environment Groups' New button. */
export const Route = createFileRoute("/new/env-group")({
  staticData: { chrome: true },
  component: () => <NewEnvGroupPage />,
  pendingComponent: NewEnvGroupPageSkeleton,
  beforeLoad: requireAuth(),
  head: ({ match }) => translatedTitleHead("envGroups.newButton", match),
});
