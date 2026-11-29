import { createFileRoute } from "@tanstack/react-router";
import { OverviewPageSkeleton } from "@/common/components/route-skeletons";
import { HomePage } from "@/features/projects/pages/home-page";
import {
  overviewBeforeLoad,
  overviewHead,
  overviewLoader,
  validateOverviewSearch,
} from "@/features/projects/lib/overview-route";

export const Route = createFileRoute("/")({
  staticData: { chrome: true },
  component: HomePage,
  pendingComponent: OverviewPageSkeleton,
  beforeLoad: overviewBeforeLoad,
  loader: overviewLoader,
  validateSearch: validateOverviewSearch,
  head: overviewHead,
});
