import { createFileRoute } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import { translatedTitleHead } from "@/common/lib/document-head";
import { DatabaseCreatePageSkeleton } from "@/common/components/datastore-create-skeletons";
import { NewDatabasePage } from "@/features/databases/pages/new-database-page";
import { prefetchCreatePage } from "@/common/lib/create-page-prefetch";
import { parseProjectCreateSearch } from "@/common/lib/render-alias";
import { DatabaseInstanceTypesDocument } from "@/graphql/definitions";

/**
 * Render's New-menu Postgres create URL (`/new/database`, live captures
 * 2026-07-16 and 2026-11-21) — a full page on the shared create template, as
 * on Render, which every Postgres create landing (`/d/new`, the overview's old
 * `?new=database`, `/project/<id>/new/database`) now reaches
 * (RENDER_CREATE_LANDINGS, w3/148).
 */
export const Route = createFileRoute("/new/database")({
  staticData: { chrome: true },
  component: NewDatabaseRoutePage,
  pendingComponent: DatabaseCreatePageSkeleton,
  validateSearch: parseProjectCreateSearch,
  beforeLoad: requireAuth(),
  loader: (args) =>
    prefetchCreatePage(args, {
      catalog: DatabaseInstanceTypesDocument,
      framed: true,
      firstResource: true,
      dataCenter: true,
    }),
  head: ({ match }) => translatedTitleHead("databases.createTitle", match),
});

function NewDatabaseRoutePage() {
  const { projectId } = Route.useSearch();
  return <NewDatabasePage initialProjectId={projectId ?? null} />;
}
