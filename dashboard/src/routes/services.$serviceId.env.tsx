import { ServiceTabDescription } from "@/features/services/components/service-tab-description";
import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { createFileRoute } from "@tanstack/react-router";
import { useMemo } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { ServiceEnvironmentEditor } from "@/features/services/components/service-environment-editor";
import { EnvGroupsPanel } from "@/features/services/components/env-groups-panel";
import { ServiceEnvironmentSkeleton } from "@/common/components/route-skeletons";
import { useServer } from "@/features/services/hooks/use-server";
import {
  isDockerBuild,
  isStaticSite,
  secretFilesAccess,
} from "@/features/services/lib/service-type";

export const Route = createFileRoute("/services/$serviceId/env")({
  head: serviceTabHead("services.navEnvironment", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceEnvironmentSkeleton,
});

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceEnvPage key={serviceId} serviceId={serviceId} />;
}

// The Environment tab (w4/m6.5): a Render-style environment surface over bex-api.
// Three stacked sections — env vars (keys list + per-key reveal + CRUD), secret
// files (per-service, same reveal/CRUD shape), and environment groups (reusable
// bundles linked to this service). Create environment group, Render's header
// button, lives in the groups card: above the variables it pushed them below
// the first screen on a phone.
export function ServiceEnvPage({ serviceId }: { serviceId: string }) {
  const { t } = useTranslations();
  // Reads the detail layout's cached document; the layout owns polling.
  const { service, ownerId } = useServer(serviceId, { poll: false });
  // A variable holding the External URL of a datastore in the service's own
  // workspace, whatever region either names (ADR128 D5, w10/066), is offered
  // its Internal URL, as Render's editor does in its region (w1/m699). The
  // region marks the editor as a service's, as Render's `regionId` does. A
  // static site has no runtime to connect from.
  const region = service && !isStaticSite(service) ? service.region : null;
  const externalUrlScope = useMemo(
    () => (ownerId && region ? { ownerId, region } : undefined),
    [ownerId, region],
  );
  // Add variable's Datastore URL, under Render's same conditions: a service
  // with a region that is not a static site (w4/m1190). Its environment picks
  // the datastores it reaches, and its data center which URL each adds.
  const environmentId = service?.environmentId ?? null;
  const dataCenterId = service?.dataCenter?.id ?? null;
  const datastoreUrlScope = useMemo(
    () =>
      ownerId && region ? { ownerId, environmentId, dataCenterId } : undefined,
    [ownerId, region, environmentId, dataCenterId],
  );
  return (
    <div className="space-y-6">
      {/* The tab's description, under the layout's heading. */}
      <ServiceTabDescription>
        {t("services.environmentPageDescription")}
      </ServiceTabDescription>
      <ServiceEnvironmentEditor
        serviceId={serviceId}
        serviceName={service?.name}
        service={service}
        dockerBuild={!!service && isDockerBuild(service)}
        secretFilesAccess={service ? secretFilesAccess(service) : undefined}
        externalUrlScope={externalUrlScope}
        datastoreUrlScope={datastoreUrlScope}
      />
      <EnvGroupsPanel serviceId={serviceId} />
    </div>
  );
}
