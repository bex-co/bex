import { serviceTabHead } from "@/features/services/lib/service-tab-head";
import { useEffect, useRef, type ReactNode } from "react";
import {
  createFileRoute,
  getRouteApi,
  useLocation,
} from "@tanstack/react-router";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/common/components/ui/card";
import { FieldRowsSkeleton } from "@/common/components/detail-skeletons";
import { useTranslations } from "@/common/hooks/use-translations";
import { dataCenterLabel } from "@/common/lib/data-center";
import { useServer } from "@/features/services/hooks/use-server";
import { InstanceTypeRow } from "@/features/services/components/instance-type-row";
import { FreeUsageNotice } from "@/features/services/components/free-service-notices";
import { ComputePlanSection } from "@/features/services/components/compute-plan-section";
import {
  AutoDeployFieldRow,
  BuildSection,
} from "@/features/services/components/build-deploy-section";
import { DeployCard } from "@/features/services/components/deploy-card";
import {
  ServiceSourceCard,
  ServiceSourceRows,
  type ServiceSourceCardProps,
} from "@/features/services/components/service-source-card";
import {
  useBuildSource,
  type BuildSourceOption,
} from "@/features/services/hooks/use-build-sources";
import { CustomDomainsSection } from "@/features/services/components/custom-domains-section";
import { CronDeploySection } from "@/features/services/components/cron-deploy-section";
import { DeleteOrSuspendSection } from "@/features/services/components/delete-or-suspend-section";
import { useServiceLifecycle } from "@/features/services/hooks/use-service-lifecycle";
import { StaticSiteSection } from "@/features/services/components/static-site-section";
import { HealthCheckPathRow } from "@/features/services/components/health-check-path-row";
import { ServicePortRow } from "@/features/services/components/service-port-row";
import { ServiceNotificationsRow } from "@/features/services/components/service-notifications-row";
import { DisplayNameRow } from "@/features/services/components/display-name-row";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { MaxShutdownDelayRow } from "@/features/services/components/max-shutdown-delay-row";
import { ServiceNetworkingPanel } from "@/features/services/components/service-networking-panel";
import { MaintenanceModeSection } from "@/features/services/components/maintenance-mode-section";
import { EdgeCachingSection } from "@/features/services/components/edge-caching-section";
import { RuntimeRow } from "@/features/services/components/runtime-row";
import { RegistryCredentialRow } from "@/features/services/components/registry-credential-section";
import { LogStreamSection } from "@/features/observability/components/log-stream-section";
import { useLogStreams } from "@/features/observability/hooks/use-log-streams";
import { ServiceSettingsNavigation } from "@/features/services/components/service-settings-navigation";
import {
  isCron,
  isDockerBuild,
  isStaticSite,
  runsBuildCommand,
  supportsMaxShutdownDelay,
} from "@/features/services/lib/service-type";
import {
  hasRegistryCredentialRow,
  hasRuntimeRow,
  logStreamPlan,
  serviceSettingsSections,
  SETTINGS_ROW_ANCHORS,
  type ServiceSettingsSectionId,
  type SettingsSectionsService,
} from "@/features/services/lib/settings-sections";
import { isImageSettingsSource } from "@/features/services/lib/settings-source";
import { settingsPort } from "@/features/services/lib/port";
import { hasServed, toServiceView } from "@/features/services/lib/status";
import {
  ServiceSettingsSkeleton,
  SettingsSectionSkeleton,
} from "@/common/components/route-skeletons";
import {
  SECTIONED_BODY_CLASS,
  SECTIONED_GRID_CLASS,
  SECTION_NAVIGATION_STICKY_CLASS,
  SECTION_NAVIGATION_TARGET_CLASS,
} from "@/common/components/section-navigation";
import { cn } from "@/common/lib/utils/utils";
import { useKnownWorkspacePlan } from "@/features/workspaces/hooks/use-known-workspace-plan";

export const Route = createFileRoute("/services/$serviceId/settings")({
  head: serviceTabHead("services.navSettings", "/services/$serviceId"),
  component: RouteComponent,
  pendingComponent: ServiceSettingsPending,
});

function ServiceSettingsPending() {
  const parent = getRouteApi("/services/$serviceId").useLoaderData();
  return (
    <ServiceSettingsSkeleton
      service={
        parent?.state === "ready" ? toServiceView(parent.resource) : undefined
      }
    />
  );
}

function RouteComponent() {
  const { serviceId } = Route.useParams();
  return <ServiceSettingsPage serviceId={serviceId} />;
}

/**
 * The Settings tab (w5/m7, w1/m11.5, w5/m13): Render's sections in Render's
 * order (w1/m1125): General, then Build (a repo-backed service's opens with
 * Source, Branch and Runtime, as Render's does, w3-routine/241) and Deploy,
 * and so on to one "Delete or suspend" section. Which sections a service has,
 * and their order, is serviceSettingsSections: the navigation and the
 * pending skeleton draw the same list (w5/m124).
 */
export function ServiceSettingsPage({ serviceId }: { serviceId: string }) {
  const { service, loading, refetch, ownerId } = useServer(serviceId, {
    poll: false,
  });
  const { pending, run } = useServiceLifecycle({ refetch });
  const { t } = useTranslations();
  // Render's Log Stream section is for a Pro or Scale workspace. bex-api's
  // eligibility decides once read; until then the workspace's plan holds the
  // section's place, as the pending frame drew it, so the sections below it
  // do not move when the read answers (w1/m1125).
  const logStreams = useLogStreams();
  const plan = useKnownWorkspacePlan();
  const sections = serviceSettingsSections(service ?? undefined, {
    logStream: logStreams.loading
      ? logStreamPlan(plan)
      : logStreams.eligibility.canDrop || logStreams.eligibility.canRedirect,
  });
  const { source: linkedSource, loading: linkedSourceLoading } = useBuildSource(
    service?.buildSourceId ?? null,
  );
  const cron = service ? isCron(service) : false;
  const staticSite = service ? isStaticSite(service) : false;
  useScrollToHashedSection(sections);
  // What the Source card, or a repo-backed service's Source rows, show and edit.
  const sourceProps: ServiceSourceCardProps | null = service
    ? {
        serviceId,
        serviceType: service.type,
        repo: service.repo ?? null,
        branch: service.branch ?? null,
        imagePath: service.imagePath ?? null,
        registryCredentialId: service.registryCredentialId ?? null,
        buildSourceId: service.buildSourceId ?? null,
        startCommand:
          (cron
            ? service.command || service.startCommand
            : service.startCommand) ?? null,
        runtime: service.runtime ?? null,
        builder: service.builder ?? null,
        buildCommand: service.buildCommand ?? null,
        publishPath: service.publishPath ?? null,
        rootDir: service.rootDir ?? null,
        repoAccessLost: service.repoAccessLost ?? false,
        pushDeliveryMethod: service.pushDeliveryMethod ?? null,
      }
    : null;

  // A section's content. The list holds the sections that read the loaded
  // service only once it has loaded; the guards narrow its type.
  function renderSection(id: ServiceSettingsSectionId): ReactNode {
    switch (id) {
      case "general":
        return (
          <Card>
            <CardHeader>
              <CardTitle>{t("services.generalTitle")}</CardTitle>
              <CardDescription>
                {t("services.settingsDescription")}
              </CardDescription>
            </CardHeader>
            <CardContent>
              {!service && loading ? (
                <FieldRowsSkeleton rows={4} />
              ) : (
                <div className="space-y-6">
                  <DisplayNameRow
                    key={serviceId}
                    serviceId={serviceId}
                    displayName={service?.displayName}
                    name={service?.name}
                  />
                  {/* Data center, where Render's General card has Region: where
                  the service runs, from the API (ADR128, w10/m1021). Every
                  region maps to it, so a static site, whose files bex serves
                  from the same data center, shows it too, where Render's
                  static Settings omit Region (w5/m57/t003). Permanently
                  disabled (no pencil): it is fixed at creation. */}
                  {service?.dataCenter && (
                    <EditableFieldRow
                      label={t("common.dataCenterLabel")}
                      hint={t("services.dataCenterHint")}
                      value={dataCenterLabel(service.dataCenter, t)}
                      editLabel={t("common.dataCenterLabel")}
                      disabled
                      onSave={async () => false}
                    />
                  )}
                  {/* A static_site has no instance type — it serves from the object
                  store, not a sized pod (Render shows no Instance Type for
                  static sites; w5/m48/t004). The Plan tab is gated the same way.
                  A cron job's plan is its own Compute section below (w3/m554). */}
                  {!staticSite && !cron && (
                    // A Free service's plan carries Render's pointer to its
                    // remaining free usage under it (w4/m727).
                    <div className="space-y-4">
                      <InstanceTypeRow
                        serviceId={serviceId}
                        plan={service?.plan ?? null}
                      />
                      {service?.plan === "free" ? <FreeUsageNotice /> : null}
                    </div>
                  )}
                  {/* No Idle timeout row: as on Render, a Free web service
                  spins down after a fixed 15 minutes without traffic, which
                  is not a setting (w1/m1124). Manual instance count lives on
                  the Scaling tab beside autoscaling (w7/m43 — Render's
                  placement). */}
                  {service && supportsMaxShutdownDelay(service) && (
                    <MaxShutdownDelayRow
                      serviceId={serviceId}
                      maxShutdownDelaySeconds={service.maxShutdownDelaySeconds}
                      hasDisk={service.hasDisk}
                      onChanged={() => void refetch()}
                      live={hasServed(service)}
                    />
                  )}
                </div>
              )}
            </CardContent>
          </Card>
        );
      case "compute":
        // A cron job has no Compute page, so its plan is changed here, in the
        // Compute page's section, as on Render (w3/m554).
        if (!service) return null;
        return (
          <ComputePlanSection
            serviceId={serviceId}
            currentPlan={service.plan ?? null}
            serviceType={service.type}
          />
        );
      case "deploy": {
        if (!service) return null;
        // A linked service's command copy depends on its source: hold the
        // card's skeleton until the source arrives rather than flip labels.
        if (
          !cron &&
          service.buildSourceId &&
          !linkedSource &&
          linkedSourceLoading
        ) {
          return <SettingsSectionSkeleton section="deploy" service={service} />;
        }
        // Auto-Deploy follows the repo's pushes, or for a service linked to a
        // build source that source's builds (On / Off, ADR097); an Existing
        // Image service has nothing to follow (w5/m124).
        const autoDeploy = service.repo ? (
          <AutoDeployFieldRow
            serviceId={serviceId}
            autoDeploy={service.autoDeploy ?? false}
            autoDeployTrigger={service.autoDeployTrigger}
            pushDeliveryMethod={service.pushDeliveryMethod}
          />
        ) : service.buildSourceId ? (
          <AutoDeployFieldRow
            serviceId={serviceId}
            autoDeploy={service.autoDeploy ?? false}
            buildSourceBacked
          />
        ) : undefined;
        if (cron) {
          return (
            <CronDeploySection
              serviceId={serviceId}
              schedule={service.schedule ?? null}
              command={service.command ?? null}
              runtime={service.runtime ?? null}
              builder={service.builder ?? null}
              repo={service.repo ?? null}
              rootDir={service.rootDir ?? null}
              startCommand={service.startCommand ?? null}
              autoDeploy={autoDeploy}
            />
          );
        }
        // A static site runs no container: no Pre-Deploy or start command
        // (w1/m33), so its Deploy is Auto-Deploy and the Deploy Hook. A
        // repo-backed service's commands run from its Root Directory.
        return (
          <DeployCard
            serviceId={serviceId}
            commandKind={deployCommandKind(service, linkedSource)}
            command={service.startCommand ?? null}
            rootDir={service.repo ? (service.rootDir ?? null) : null}
            preDeployCommand={service.preDeployCommand ?? null}
            showPreDeployCommand={!staticSite}
            freePlan={service.plan === "free"}
            showCommand={!staticSite}
            autoDeploy={autoDeploy}
            live={hasServed(service)}
          />
        );
      }
      case "source":
        if (!sourceProps) return null;
        return <ServiceSourceCard {...sourceProps} />;
      case "build":
        if (!service?.repo || !sourceProps) return null;
        return (
          <BuildSection
            serviceId={serviceId}
            sourceRows={
              <>
                <ServiceSourceRows {...sourceProps} />
                {hasRuntimeRow(service) ? (
                  <RuntimeRow
                    key={serviceId}
                    serviceId={serviceId}
                    runtime={service.runtime}
                    builder={service.builder}
                    cron={cron}
                  />
                ) : null}
              </>
            }
            registryCredentialRow={
              hasRegistryCredentialRow(service) ? (
                <RegistryCredentialRow
                  key={serviceId}
                  serviceId={serviceId}
                  registryCredentialId={service.registryCredentialId}
                  onChanged={() => void refetch()}
                />
              ) : null
            }
            rootDir={service.rootDir}
            runtime={service.runtime}
            builder={service.builder}
            buildCommand={service.buildCommand}
            startCommand={service.startCommand}
            command={service.command}
            publishPath={service.publishPath}
            dockerfilePath={service.dockerfilePath}
            dockerContext={service.dockerContext}
            buildFilter={service.buildFilter}
            // A cron job runs its own Command and a static site no container
            // (w1/m33): Verify Settings reviews no start command for either.
            showStartCommand={!cron && !staticSite}
            showDockerfilePath={!staticSite}
            // Build Command shows for every native build — static sites (w7/m41)
            // and native-runtime web/private/worker/cron services (w5/m51,
            // w22/m849). A Dockerfile build shows Dockerfile Path + Docker Build
            // Context Directory instead, and a buildpack build neither: bex-api
            // refuses a build command neither runs (w33/m972).
            showBuildCommand={runsBuildCommand(service)}
            staticSite={staticSite}
            cron={cron}
            live={hasServed(service)}
          />
        );
      case "static-site":
        if (!service) return null;
        return (
          <StaticSiteSection
            serviceId={serviceId}
            service={service}
            refetch={refetch}
          />
        );
      case "domains":
        // The platform-subdomain toggle folds into the bottom of the card
        // (Render parity, w5/m52).
        return (
          <CustomDomainsSection
            serviceId={serviceId}
            ownerId={ownerId}
            subdomain={{
              url: service?.url ?? null,
              renderSubdomainPolicy: service?.renderSubdomainPolicy,
              service: { name: service?.name ?? "", type: service?.type ?? "" },
            }}
          />
        );
      case "networking":
        return (
          <ServiceNetworkingPanel
            serviceId={serviceId}
            serviceType={service?.type ?? ""}
            environmentId={service?.environmentId}
            currentAllowList={service?.ipAllowListEntries}
            proxiedDomains={service?.ipAllowListProxiedDomains}
            onSaved={refetch}
          />
        );
      case "notifications":
        // The per-service deploy-failure override (w4/m21).
        return (
          <Card>
            <CardHeader>
              <CardTitle>{t("services.settingsNotificationsTitle")}</CardTitle>
              <CardDescription>
                {t("services.settingsNotificationsDescription")}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <ServiceNotificationsRow
                serviceId={serviceId}
                ownerId={ownerId}
                notificationsToSend={service?.notificationsToSend}
                cron={cron}
              />
            </CardContent>
          </Card>
        );
      case "port":
        // The container port bex routes to and injects as $PORT (w4/m121/t003).
        return (
          <Card>
            <CardHeader>
              <CardTitle>{t("services.settingsPortTitle")}</CardTitle>
              <CardDescription>
                {t("services.settingsPortDescription")}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <ServicePortRow
                serviceId={serviceId}
                port={service ? settingsPort(service) : undefined}
                // bex-api's imagePorts, not the open-port count: a configured
                // private service also lists the listeners it binds (w3/m273)
                // and must keep the configured-port copy.
                imagePorts={service?.imagePorts === true}
                portConfigured={service?.portConfigured === true}
                portDetected={service?.portDetected === true}
              />
            </CardContent>
          </Card>
        );
      case "health-checks":
        // The HTTP path bex polls before routing traffic (w5/m52).
        return (
          <Card>
            <CardHeader>
              <CardTitle>{t("services.settingsHealthChecksTitle")}</CardTitle>
              <CardDescription>
                {t("services.settingsHealthChecksDescription")}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <HealthCheckPathRow
                serviceId={serviceId}
                healthCheckPath={service?.healthCheckPath}
                live={!service || hasServed(service)}
              />
            </CardContent>
          </Card>
        );
      case "edge-caching":
        if (!service) return null;
        return (
          <EdgeCachingSection
            key={serviceId}
            serviceId={serviceId}
            plan={service.plan}
            runningPlan={service.runningPlan}
            cacheProfile={service.cacheProfile}
            savedCacheProfile={service.savedCacheProfile}
          />
        );
      case "maintenance":
        if (!service) return null;
        return (
          <MaintenanceModeSection
            serviceId={serviceId}
            serviceName={service.name}
            plan={service.plan}
            maintenanceMode={service.maintenanceMode}
          />
        );
      case "service-log-stream":
        if (!service) return null;
        // Its destination is not known until the read answers: the frame's
        // card, not a "None" that may be wrong.
        if (logStreams.loading) {
          return (
            <SettingsSectionSkeleton
              section="service-log-stream"
              service={service}
            />
          );
        }
        return (
          <LogStreamSection
            resourceId={serviceId}
            resourceName={service.name}
            streams={logStreams}
          />
        );
      case "delete-or-suspend":
        // Delete (type-to-confirm on the immutable id) then Suspend or Resume.
        if (!service) return null;
        return (
          <DeleteOrSuspendSection
            service={service}
            pending={pending?.id === service.id ? pending.action : null}
            onRun={run}
          />
        );
      default: {
        const unrendered: never = id;
        return unrendered;
      }
    }
  }

  return (
    <div className={cn("service-settings-layout", SECTIONED_GRID_CLASS)}>
      <ServiceSettingsNavigation
        sections={sections}
        imageSource={
          service ? isImageSettingsSource(service, service.type) : false
        }
        className={SECTION_NAVIGATION_STICKY_CLASS}
      />

      <div className={SECTIONED_BODY_CLASS}>
        {sections.map((id) => (
          <section key={id} id={id} className={SECTION_NAVIGATION_TARGET_CLASS}>
            {renderSection(id)}
          </section>
        ))}
      </div>
    </div>
  );
}

/**
 * Scroll the section the URL's hash names into view once it renders. The
 * router scrolls to a hash as it navigates, but a section that waits for the
 * service read is not on the page yet: a cron job's Compute section, where its
 * Compute URL and the header's plan badge send it (w3/m554). An anchor from
 * before w1/m1125 names a row inside a section (SETTINGS_ROW_ANCHORS): a
 * repo-backed service's `#source` and `#registry-credential` rows of Build,
 * and the `#danger-zone` and `#suspend` rows of "Delete or suspend" (the
 * header's suspended notice links the latter). The row is scrolled to when
 * it is drawn, else its section.
 */
function useScrollToHashedSection(sections: readonly string[]) {
  const hash = useLocation({ select: (location) => location.hash });
  const section = sections.includes(hash) ? hash : SETTINGS_ROW_ANCHORS[hash];
  const rendered = section !== undefined && sections.includes(section);
  const scrolledHash = useRef<string | null>(null);
  useEffect(() => {
    if (!hash) {
      scrolledHash.current = null;
      return;
    }
    if (!rendered || scrolledHash.current === hash) return;
    scrolledHash.current = hash;
    (
      document.getElementById(hash) ?? document.getElementById(section)
    )?.scrollIntoView();
  }, [rendered, hash, section]);
}

/**
 * The Deploy card's command copy: a repo-backed service's Start Command, or
 * Docker Command for a Docker build; an Existing Image service's; or for a
 * service linked to a build source (w2/m262) a Start Command for a native
 * source, a Docker Command for a Dockerfile one, the image's for an image one.
 */
function deployCommandKind(
  service: SettingsSectionsService,
  linkedSource: BuildSourceOption | null,
): "start" | "docker" | "image" {
  if (service.repo) return isDockerBuild(service) ? "docker" : "start";
  if (!service.buildSourceId) return "image";
  if (linkedSource?.nativeRuntime) return "start";
  return linkedSource?.kind === "image" ? "image" : "docker";
}
