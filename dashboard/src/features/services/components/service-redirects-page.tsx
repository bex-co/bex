import { StaticEdgeRulePage } from "@/features/services/components/static-edge-rule-page";
import { RoutesEditor } from "@/features/services/components/static-site-section";

/** The dedicated Redirects/Rewrites page (w5/m48/t002) — see StaticEdgeRulePage. */
export function ServiceRedirectsPage({ serviceId }: { serviceId: string }) {
  return (
    <StaticEdgeRulePage
      serviceId={serviceId}
      renderEditor={(service, { setRoutes, busy }) => (
        <RoutesEditor
          key={service.id}
          routes={service.routes}
          onSave={setRoutes}
          busy={busy}
        />
      )}
    />
  );
}
