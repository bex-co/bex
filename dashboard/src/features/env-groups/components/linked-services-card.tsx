import { useRef, useState } from "react";
import { shownName } from "@/common/lib/utils/shown-name";
import { serviceMatchesGroupScope } from "@/features/env-groups/lib/scope";
import {
  AlertTriangle,
  Box,
  GitBranch,
  Link2Off,
  Loader2,
  Server,
} from "lucide-react";
import { Link } from "@tanstack/react-router";
import { GithubIcon } from "@/common/components/github-icon";
import { Badge } from "@/common/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { rowButton, useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import {
  LINKED_SERVICE_ROW_CLASS,
  LINKED_SERVICES_LIST_CLASS,
  LinkedServiceIdPending,
} from "@/features/env-groups/components/linked-service-rows-skeleton";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { ResourceTypeIcon } from "@/features/projects/components/resource-type-icon";
import { toServiceRow } from "@/features/projects/hooks/use-grouped-resources";
import { formatRepoLabel, repoBrowseUrl } from "@/features/services/lib/repo";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { ServiceView } from "@/features/services/types";

export function LinkedServicesCard({
  group,
  services,
  linkGroup,
  unlinkGroup,
  busy,
  error,
  serviceEnvironmentById,
  scopeReady,
  servicesLoading,
}: {
  group: EnvGroupView;
  services: ServiceView[];
  linkGroup: (id: string, serviceId: string) => Promise<boolean>;
  unlinkGroup: (id: string, serviceId: string) => Promise<boolean>;
  busy: boolean;
  error?: Error;
  serviceEnvironmentById: ReadonlyMap<string, string>;
  scopeReady: boolean;
  /** The workspace's services have not been read yet. */
  servicesLoading: boolean;
}) {
  const { t } = useTranslations();
  // A link or an unlink changes a service's environment variables, which a
  // protected environment keeps to Admins (w4/m594).
  const linkReason = useAdminOnlyActions(
    "envGroup",
    group.id,
  )("update_env_vars");
  const [selected, setSelected] = useState("");
  const byId = new Map(services.map((service) => [service.id, service]));
  const available = scopeReady
    ? services.filter(
        (service) =>
          !group.serviceLinks.includes(service.id) &&
          serviceMatchesGroupScope(serviceEnvironmentById, service.id, group),
      )
    : [];
  // An unresolved scope index is empty, not evidence of drift: hold a neutral
  // detail line until it settles rather than claiming every link is legacy.
  // Until the services and the index are read, the card keeps the picker's
  // row and each row's id line, so it does not change height when they land
  // (w1/214).
  const pending = !error && (servicesLoading || !scopeReady);

  // Link and Unlink turn off while they work, and an unlinked row leaves.
  const pickerRef = useRef<HTMLButtonElement>(null);
  const linkRef = useRef<HTMLButtonElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  const focusNext = useFocusNext();

  async function handleLink() {
    if (!selected) return;
    const linked = await linkGroup(group.id, selected);
    if (linked) setSelected("");
    focusNext(() =>
      linked
        ? // No picker is left once every service is linked.
          (pickerRef.current ?? rowButton(listRef.current, Infinity))
        : linkRef.current,
    );
  }

  async function handleUnlink(serviceId: string, index: number) {
    await unlinkGroup(group.id, serviceId);
    focusNext(() => rowButton(listRef.current, index) ?? pickerRef.current);
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("envGroups.servicesTitle")}</CardTitle>
        <CardDescription>{t("envGroups.servicesDescription")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {error ? (
          <div
            role="alert"
            className="flex items-start gap-2 rounded-md border border-destructive/30 bg-destructive/5 p-3 text-sm"
          >
            <AlertTriangle className="mt-0.5 size-4 shrink-0 text-destructive" />
            <span>{t("envGroups.servicesLoadError")}</span>
          </div>
        ) : available.length > 0 || pending ? (
          <div className="flex flex-wrap items-center gap-2">
            <Select
              value={selected}
              onValueChange={setSelected}
              disabled={busy || pending || linkReason != null}
            >
              <SelectTrigger
                ref={pickerRef}
                aria-label={t("envGroups.selectService")}
                className="min-w-56"
              >
                <SelectValue placeholder={t("envGroups.selectService")} />
              </SelectTrigger>
              <SelectContent>
                {available.map((service) => (
                  <SelectItem key={service.id} value={service.id}>
                    {shownName(service.name, service.id)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <PermissionTooltip reason={linkReason}>
              <Button
                ref={linkRef}
                size="sm"
                disabled={!selected || busy || linkReason != null}
                onClick={() => void handleLink()}
              >
                {/* A link in flight, not the reads the picker waits for:
                    the wider button would wrap a row the finished card
                    keeps on one line. */}
                {busy && !pending ? <Loader2 className="animate-spin" /> : null}
                {t("envGroups.linkButton")}
              </Button>
            </PermissionTooltip>
          </div>
        ) : null}

        {group.serviceLinks.length === 0 ? (
          <div className="flex items-center gap-3 rounded-md border border-dashed p-4 text-sm text-muted-foreground">
            <Server className="size-5" />
            {t("envGroups.noLinkedServices")}
          </div>
        ) : (
          <ul ref={listRef} className={LINKED_SERVICES_LIST_CLASS}>
            {group.serviceLinks.map((serviceId, index) => {
              const service = byId.get(serviceId);
              const serviceRow = service ? toServiceRow(service) : null;
              const label = shownName(service?.name, serviceId);
              return (
                <li key={serviceId} className={LINKED_SERVICE_ROW_CLASS}>
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <div className="flex min-w-0 items-center gap-2">
                        {serviceRow ? (
                          <ResourceTypeIcon row={serviceRow} />
                        ) : null}
                        <Link
                          to={
                            service &&
                            serviceBaseForType(service.type) === "/static"
                              ? "/static/$serviceId"
                              : "/services/$serviceId"
                          }
                          params={{ serviceId }}
                          className="truncate font-medium hover:underline"
                        >
                          {label}
                        </Link>
                        {serviceRow?.runtime ? (
                          <Badge variant="outline" className="shrink-0">
                            {serviceRow.runtime}
                          </Badge>
                        ) : null}
                      </div>
                      {service ? (
                        <LinkedServiceSource service={service} />
                      ) : null}
                    </div>
                    {label !== serviceId ? (
                      <p className="truncate text-xs text-muted-foreground">
                        {serviceId}
                      </p>
                    ) : pending ? (
                      <LinkedServiceIdPending />
                    ) : null}
                    {scopeReady &&
                    !serviceMatchesGroupScope(
                      serviceEnvironmentById,
                      serviceId,
                      group,
                    ) ? (
                      <p className="text-destructive text-xs">
                        {t("envGroups.incompatibleLink")}
                      </p>
                    ) : null}
                  </div>
                  <PermissionTooltip reason={linkReason}>
                    <Button
                      data-row-button
                      variant="ghost"
                      size="sm"
                      disabled={busy || linkReason != null}
                      onClick={() => void handleUnlink(serviceId, index)}
                      aria-label={t("envGroups.unlinkServiceAria", {
                        name: label,
                      })}
                    >
                      <Link2Off />
                      {t("envGroups.unlinkButton")}
                    </Button>
                  </PermissionTooltip>
                </li>
              );
            })}
          </ul>
        )}
      </CardContent>
    </Card>
  );
}

/**
 * Render's Linked Services row source metadata (w35/m1086): repository and
 * branch for a repo-backed service (with a browsable link when the repo maps
 * to one), or the configured image path for an image-backed service.
 */
function LinkedServiceSource({ service }: { service: ServiceView }) {
  if (service.repo) {
    const repoUrl = repoBrowseUrl(service.repo, service.branch);
    const repoLabel = formatRepoLabel(service.repo);
    const content = (
      <>
        <GithubIcon className="size-3.5 shrink-0" aria-hidden="true" />
        <span className="truncate">{repoLabel}</span>
        {service.branch ? (
          <span className="inline-flex shrink-0 items-center gap-1">
            <GitBranch className="size-3.5 shrink-0" aria-hidden="true" />
            <span className="truncate">{service.branch}</span>
          </span>
        ) : null}
      </>
    );
    return repoUrl ? (
      <a
        href={repoUrl}
        target="_blank"
        rel="noreferrer"
        className="text-muted-foreground hover:text-foreground inline-flex min-w-0 items-center gap-1.5 text-xs hover:underline"
      >
        {content}
      </a>
    ) : (
      <span className="text-muted-foreground inline-flex min-w-0 items-center gap-1.5 text-xs">
        {content}
      </span>
    );
  }
  if (service.imagePath) {
    return (
      <span
        className="text-muted-foreground inline-flex min-w-0 items-center gap-1.5 font-mono text-xs"
        title={service.imagePath}
      >
        <Box className="size-3.5 shrink-0" aria-hidden="true" />
        <span className="truncate">{service.imagePath}</span>
      </span>
    );
  }
  return null;
}
