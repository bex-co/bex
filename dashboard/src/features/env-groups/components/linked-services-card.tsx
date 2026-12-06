import { useState } from "react";
import { serviceMatchesGroupScope } from "@/features/env-groups/lib/scope";
import { AlertTriangle, Link2Off, Loader2, Server } from "lucide-react";
import { Link } from "@tanstack/react-router";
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
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import {
  LINKED_SERVICE_ROW_CLASS,
  LINKED_SERVICES_LIST_CLASS,
  LinkedServiceIdPending,
} from "@/features/env-groups/components/linked-service-rows-skeleton";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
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

  async function handleLink() {
    if (!selected) return;
    if (await linkGroup(group.id, selected)) setSelected("");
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
                aria-label={t("envGroups.selectService")}
                className="min-w-56"
              >
                <SelectValue placeholder={t("envGroups.selectService")} />
              </SelectTrigger>
              <SelectContent>
                {available.map((service) => (
                  <SelectItem key={service.id} value={service.id}>
                    {service.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <PermissionTooltip reason={linkReason}>
              <Button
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
          <ul className={LINKED_SERVICES_LIST_CLASS}>
            {group.serviceLinks.map((serviceId) => {
              const service = byId.get(serviceId);
              return (
                <li key={serviceId} className={LINKED_SERVICE_ROW_CLASS}>
                  <div className="min-w-0">
                    <Link
                      to="/services/$serviceId"
                      params={{ serviceId }}
                      className="font-medium hover:underline"
                    >
                      {service?.name ?? serviceId}
                    </Link>
                    {service?.name && service.name !== serviceId ? (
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
                      variant="ghost"
                      size="sm"
                      disabled={busy || linkReason != null}
                      onClick={() => void unlinkGroup(group.id, serviceId)}
                      aria-label={t("envGroups.unlinkServiceAria", {
                        name: service?.name ?? serviceId,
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
