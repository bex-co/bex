import { createFileRoute } from "@tanstack/react-router";
import { WebhookCreatePageSkeleton } from "@/common/components/route-skeletons";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { NewWebhookPage } from "@/features/webhooks/pages/new-webhook-page";

// The trailing underscore deliberately escapes the /webhooks list route's
// component hierarchy while keeping the public URL `/webhooks/new` — the list
// is a page without an <Outlet />, so nesting would leave it mounted (the
// env-groups_.$groupId precedent).
export const Route = createFileRoute("/webhooks_/new")({
  staticData: { chrome: true },
  component: NewWebhookPage,
  pendingComponent: WebhookCreatePageSkeleton,
  beforeLoad: requireAuth(),
  head: ({ match }) => translatedTitleHead("webhooks.newTitle", match),
});
