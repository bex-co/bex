import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { ServiceChooserPageSkeleton } from "@/features/environments/components/service-chooser-skeleton";
import { NewServiceChooserPage } from "@/features/environments/pages/environment-new-service-page";

/**
 * Render's `/new` service-type chooser (w3/154): "Create a new Service" over a
 * card per create type, each linking to its create page. The same page
 * `/project/<id>/environment/<envId>/new` draws inside an environment.
 */
export const Route = createFileRoute("/new/")({
  staticData: { chrome: true },
  component: NewServiceChooserPage,
  pendingComponent: ServiceChooserPageSkeleton,
  beforeLoad: requireAuth(),
  head: ({ match }) =>
    translatedTitleHead("environments.chooserPageTitle", match),
});
