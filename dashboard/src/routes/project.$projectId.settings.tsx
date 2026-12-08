import { createFileRoute } from "@tanstack/react-router";
import {
  RESOURCE_STATE_TITLE_OPTIONS,
  routeResourceTitle,
  titleHead,
  translatedText,
} from "@/common/lib/document-head";
import { ProjectSettingsPageSkeleton } from "@/common/components/route-skeletons";
import { ProjectSettingsPage } from "@/features/projects/pages/project-settings-page";

export const Route = createFileRoute("/project/$projectId/settings")({
  component: ProjectSettingsPage,
  pendingComponent: ProjectSettingsPageSkeleton,
  // The project page's name links here with `?edit=name`, as Render's does
  // (w1/m682): the Name card opens editing, and the parameter is cleared.
  validateSearch: (search: Record<string, unknown>): { edit?: "name" } => ({
    edit: search.edit === "name" ? "name" : undefined,
  }),
  loader: async ({ parentMatchPromise }) =>
    (await parentMatchPromise).loaderData,
  head: ({ loaderData, match }) =>
    titleHead(
      routeResourceTitle(
        loaderData,
        (project) => [
          `${project.name} / ${translatedText("common.navSettings")}`,
        ],
        RESOURCE_STATE_TITLE_OPTIONS,
      ),
      match,
    ),
});
