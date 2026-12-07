import type { ReactNode } from "react";
import { Navigate } from "@tanstack/react-router";
import { Card, CardContent } from "@/common/components/ui/card";
import { StaticEdgeRulesEditorSkeleton } from "@/common/components/route-skeletons";
import { HydrationFieldset } from "@/common/components/hydration-fieldset";
import { useServer } from "@/features/services/hooks/use-server";
import {
  useStaticSiteMutations,
  type UseStaticSiteMutationsResult,
} from "@/features/services/hooks/use-static-site";
import { isStaticSite } from "@/features/services/lib/service-type";
import type { ServiceView } from "@/features/services/types";

/**
 * Shared shell for the two dedicated static-site edge-rule pages (w5/m48/t002)
 * — Render puts Redirects/Rewrites and Headers on their own Manage pages
 * (`/static/<id>/redirects`, `/static/<id>/headers`), not inside Settings. The
 * shell owns the pieces both pages must agree on: the non-static guard (a
 * direct URL for any other type redirects to Settings — these rules only exist
 * for static sites), the skeleton-while-loading state, and the Card scaffold
 * (no duplicate CardTitle — ServiceDetailLayout already renders the page's h2,
 * and the editors carry their own section heading + hint, w3-routine/207). The
 * editors render keyed by service id so their drafts reseed when navigating
 * between services. Rules apply live without a rebuild (w1/m21).
 */
export function StaticEdgeRulePage({
  serviceId,
  renderEditor,
}: {
  serviceId: string;
  renderEditor: (
    service: ServiceView,
    mutations: UseStaticSiteMutationsResult,
  ) => ReactNode;
}) {
  const { service, loading, refetch } = useServer(serviceId, { poll: false });
  const mutations = useStaticSiteMutations(serviceId, refetch);

  if (service && !isStaticSite(service)) {
    return (
      <Navigate
        to="/services/$serviceId/settings"
        params={{ serviceId }}
        replace
      />
    );
  }

  return (
    <Card>
      <CardContent>
        {!service && loading ? (
          <StaticEdgeRulesEditorSkeleton />
        ) : service ? (
          // Uneditable until handlers attach: a rule typed into the server
          // HTML is wiped by hydration (w4/m219).
          <HydrationFieldset>
            {renderEditor(service, mutations)}
          </HydrationFieldset>
        ) : null}
      </CardContent>
    </Card>
  );
}
