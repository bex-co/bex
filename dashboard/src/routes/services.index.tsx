import { createFileRoute } from "@tanstack/react-router";
import { OverviewPageSkeleton } from "@/common/components/route-skeletons";
import { HomePage } from "@/features/projects/pages/home-page";
import {
  overviewBeforeLoad,
  overviewHead,
  overviewLoader,
  validateOverviewSearch,
} from "@/features/projects/lib/overview-route";

/**
 * Render's `/services` route (w3/146): Render's root router table mounts its
 * home page component at `/services` alongside `/` and `*`, keeping the URL in
 * place. Service detail (`/services/$serviceId`) and create (`/services/new`)
 * remain sibling routes.
 */
export const Route = createFileRoute("/services/")({
  staticData: { chrome: true },
  component: HomePage,
  pendingComponent: OverviewPageSkeleton,
  beforeLoad: overviewBeforeLoad,
  loader: overviewLoader,
  validateSearch: validateOverviewSearch,
  head: overviewHead,
});
