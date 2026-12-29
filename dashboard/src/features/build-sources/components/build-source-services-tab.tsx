import { useCallback, useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { ExternalLink, Link2, Plus, Server } from "lucide-react";
import { useApolloClient } from "@apollo/client/react";
import { shownName } from "@/common/lib/utils/shown-name";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { dataCenterLabel } from "@/common/lib/data-center";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useServices } from "@/features/services/hooks/use-services";
import {
  SERVICE_TYPE_LABEL,
  deriveServiceType,
} from "@/features/services/lib/service-type";
import {
  BuildSourceDocument,
  BuildSourcesDocument,
  ServicesDocument,
} from "@/graphql/definitions";
import { useBuildSourceDetailContext } from "@/features/build-sources/components/build-source-detail-context";
import {
  BuildSourceServiceDeployDialogs,
  BuildSourceServiceDeployRowMenu,
} from "@/features/build-sources/components/build-source-service-deploy-menu";
import { LinkServicesModal } from "@/features/build-sources/components/link-services-modal";
import { useBuildSourceServiceDeploy } from "@/features/build-sources/hooks/use-build-source-service-deploy";
import { MAX_BUILD_SOURCE_LINKED_SERVICES } from "@/features/build-sources/lib/linkable-services";

/**
 * Linked Services tab (`/build-sources/$buildSourceId/services`, `w2/m614/t005`,
 * upgraded to Render's multi-select Link services modal in `w36/m838`):
 * displays all linked services with type/data center/auto-deploy info, navigation to
 * change/unlink source, and a `can_create` + 150-cap gated Link services modal.
 */
export function BuildSourceServicesTab() {
  const { t } = useTranslations();
  const client = useApolloClient();
  const { buildSource, refetch } = useBuildSourceDetailContext();
  const capabilities = useCapabilities();
  const { canCreate } = capabilities;
  const createReasonKey = capabilities.reasonKey("can_create");
  const createReason = createReasonKey ? t(createReasonKey) : undefined;
  const { services } = useServices({ poll: false });

  const [linkOpen, setLinkOpen] = useState(false);
  const deploy = useBuildSourceServiceDeploy();

  const serviceById = useMemo(
    () => new Map(services.map((s) => [s.id, s])),
    [services],
  );

  const atCapacity =
    buildSource.serviceLinks.length >= MAX_BUILD_SOURCE_LINKED_SERVICES;
  const linkDisabled = !canCreate || atCapacity;
  const linkDisabledReason = !canCreate
    ? createReason
    : atCapacity
      ? t("buildSources.linkCapReachedTooltip", {
          max: MAX_BUILD_SOURCE_LINKED_SERVICES,
        })
      : undefined;

  const handleLinked = useCallback(async () => {
    await refetch().catch(() => undefined);
    await client
      .refetchQueries({
        include: [BuildSourceDocument, BuildSourcesDocument, ServicesDocument],
      })
      .catch(() => undefined);
  }, [client, refetch]);

  return (
    <div data-region="linked-services" className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-semibold">
            {t("buildSources.servicesTabTitle")}
          </h2>
          <p className="text-muted-foreground text-sm">
            {t("buildSources.servicesTabDescription")}
          </p>
        </div>
        <PermissionTooltip reason={linkDisabledReason}>
          <Button
            size="sm"
            variant="outline"
            disabled={linkDisabled}
            onClick={() => setLinkOpen(true)}
          >
            <Plus className="size-4" aria-hidden="true" />
            {t("buildSources.linkServices")}
          </Button>
        </PermissionTooltip>
      </div>

      {buildSource.serviceLinks.length === 0 ? (
        <div className="flex flex-col items-center gap-2 rounded-lg border border-dashed px-4 py-12 text-center">
          <Server className="text-muted-foreground size-8" aria-hidden="true" />
          <p className="text-sm font-medium">
            {t("buildSources.servicesEmptyTitle")}
          </p>
          <p className="text-muted-foreground max-w-md text-xs">
            {t("buildSources.servicesEmptyDescription")}
          </p>
          <PermissionTooltip reason={linkDisabledReason}>
            <Button
              size="sm"
              variant="outline"
              className="mt-2"
              disabled={linkDisabled}
              onClick={() => setLinkOpen(true)}
            >
              <Link2 className="size-4" aria-hidden="true" />
              {t("buildSources.linkServices")}
            </Button>
          </PermissionTooltip>
        </div>
      ) : (
        <div className="space-y-3">
          {buildSource.serviceLinks.map((link) => {
            const svc = serviceById.get(link.id);
            const typeKey = svc ? deriveServiceType(svc.type) : null;
            return (
              <Card key={link.id} className="py-4">
                <CardContent className="flex flex-wrap items-center justify-between gap-3 px-4">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <Link
                        to="/services/$serviceId"
                        params={{ serviceId: link.id }}
                        className="truncate font-medium hover:underline"
                      >
                        {shownName(svc?.name ?? link.name, link.id)}
                      </Link>
                      {typeKey ? (
                        <Badge variant="outline">
                          {t(SERVICE_TYPE_LABEL[typeKey])}
                        </Badge>
                      ) : null}
                      {svc?.dataCenter ? (
                        <Badge variant="secondary">
                          {dataCenterLabel(svc.dataCenter, t)}
                        </Badge>
                      ) : null}
                      {svc ? (
                        <Badge
                          variant={svc.autoDeploy ? "success" : "secondary"}
                        >
                          {t(
                            svc.autoDeploy
                              ? "buildSources.autoDeployOn"
                              : "buildSources.autoDeployOff",
                          )}
                        </Badge>
                      ) : null}
                      {svc?.suspended ? (
                        <Badge variant="destructive">
                          {t("buildSources.skippedReasonSuspended")}
                        </Badge>
                      ) : null}
                    </div>
                    <p className="text-muted-foreground font-mono text-xs">
                      {link.id}
                    </p>
                  </div>

                  <div className="flex shrink-0 items-center gap-2">
                    <Button asChild size="sm" variant="outline">
                      <Link
                        to="/services/$serviceId/settings"
                        params={{ serviceId: link.id }}
                      >
                        {t("buildSources.changeOrUnlinkSource")}
                        <ExternalLink className="size-3.5" aria-hidden="true" />
                      </Link>
                    </Button>
                    <BuildSourceServiceDeployRowMenu
                      buildSource={buildSource}
                      serviceId={link.id}
                      serviceName={shownName(svc?.name ?? link.name, link.id)}
                      service={svc}
                      busy={deploy.busy}
                      onDeployLatest={deploy.deployLatest}
                      onChooseBuild={deploy.chooseBuild}
                    />
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>
      )}

      <BuildSourceServiceDeployDialogs
        buildSourceId={buildSource.id}
        controller={deploy}
      />

      <LinkServicesModal
        open={linkOpen}
        buildSource={buildSource}
        onOpenChange={setLinkOpen}
        onLinked={handleLinked}
      />
    </div>
  );
}
