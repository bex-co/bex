import { createFileRoute } from "@tanstack/react-router";
import { ImagesPageSkeleton } from "@/features/sandbox-group-pages/components/group-page-skeletons";
import { ImagesPage } from "@/features/sandbox-group-pages/components/images-page";
import {
  isImageDrawerTab,
  type ImageDrawerTab,
} from "@/features/sandbox-group-pages/lib/drawer-tabs";
import { sandboxGroupPageHead } from "@/features/sandbox-group-pages/lib/page-head";

export interface ImagesSearch {
  /** The image name whose drawer is open. */
  image?: string;
  /** The drawer's tab; Versions when absent or unknown. */
  tab?: ImageDrawerTab;
  /** One version of the open image, by id, shown in its drawer (w22/066). */
  version?: string;
}

function searchString(value: unknown): string | undefined {
  return typeof value === "string" && value.trim() !== "" ? value : undefined;
}

/**
 * A sandbox group's Custom images page, Render's `builds/*` (w1/m658);
 * `?image=<name>&tab=<tab>` opens an image's drawer, and `&version=<id>` one
 * of its versions, as Render's `builds/<name>?version=<id>` does (w22/066).
 */
export const Route = createFileRoute("/sandbox-groups_/$sandboxGroupId/images")(
  {
    head: sandboxGroupPageHead("sandboxGroupPages.navImages"),
    component: RouteComponent,
    pendingComponent: ImagesPageSkeleton,
    validateSearch: (search: Record<string, unknown>): ImagesSearch => ({
      image: searchString(search.image),
      tab: isImageDrawerTab(search.tab) ? search.tab : undefined,
      version: searchString(search.version),
    }),
  },
);

function RouteComponent() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <ImagesPage
      openImage={search.image}
      openTab={search.tab ?? "versions"}
      openVersion={search.version}
      onOpen={(image, tab) =>
        void navigate({
          search: {
            image,
            tab: tab === "versions" ? undefined : tab,
            version: undefined,
          },
        })
      }
      onClose={() =>
        void navigate({
          search: { image: undefined, tab: undefined, version: undefined },
        })
      }
    />
  );
}
