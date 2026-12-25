import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { KeyValueCreatePageSkeleton } from "@/common/components/datastore-create-skeletons";
import { NewKeyValuePage } from "@/features/keyvalue/pages/new-key-value-page";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { parseProjectCreateSearch } from "@/common/lib/render-alias";
import { KeyValueInstanceTypesDocument } from "@/graphql/definitions";

/** Render's Key Value create URL (`/new/redis` — the legacy Redis segment,
 *  live captures 2026-07-16 and 2026-11-21): the page lives here, and `/r/new`,
 *  bex's old `/keyvalue/new` and `/project/<id>/new/redis` (w3/148) land on
 *  it. */
export const Route = createFileRoute("/new/redis")({
  staticData: { chrome: true },
  component: NewKeyValueRoutePage,
  pendingComponent: KeyValueCreatePageSkeleton,
  validateSearch: parseProjectCreateSearch,
  beforeLoad: requireAuth(),
  loader: (args) =>
    prefetchCreatePage(args, {
      catalog: KeyValueInstanceTypesDocument,
      framed: true,
      firstResource: true,
      dataCenter: true,
    }),
  head: ({ match }) => translatedTitleHead("keyvalue.createTitle", match),
});

function NewKeyValueRoutePage() {
  const { projectId } = Route.useSearch();
  return <NewKeyValuePage initialProjectId={projectId ?? null} />;
}
