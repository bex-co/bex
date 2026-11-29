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
 * Catch-all for unrouted dashboard paths (w3/146): Render's root router table
 * mounts its home page component on `*` alongside `/` and `/services`, keeping
 * the URL in place. Dead resource links still match their own parameterized
 * routes and render w3/m706's not-found page; explicit `notFound()` throws
 * still render `__root.tsx`'s `NotFoundPage`.
 */
export const Route = createFileRoute("/$")({
  staticData: { chrome: true },
  component: HomePage,
  pendingComponent: OverviewPageSkeleton,
  beforeLoad: overviewBeforeLoad,
  loader: overviewLoader,
  validateSearch: validateOverviewSearch,
  head: overviewHead,
});
