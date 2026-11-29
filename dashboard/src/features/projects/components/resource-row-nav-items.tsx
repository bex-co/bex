import { Link } from "@tanstack/react-router";
import { Activity, Settings } from "lucide-react";
import {
  DropdownMenuItem,
  DropdownMenuSeparator,
} from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { serviceBaseForType } from "@/features/services/lib/service-base";

export type ResourceRowNavTarget =
  | { kind: "service"; id: string; serviceType: string }
  | { kind: "database"; id: string }
  | { kind: "keyvalue"; id: string };

/**
 * Top section of Render's resource table row menu (`yxe`, w3/m721): Metrics
 * and Settings, followed by a divider. Services route to `/services/<id>/…`
 * (or `/static/<id>/…` for static sites); Postgres and Key Value route Metrics
 * to `/<kind>/<id>/metrics` and Settings to their base Info/Settings route.
 */
export function ResourceRowNavItems({
  target,
  disabled,
}: {
  target: ResourceRowNavTarget;
  disabled?: boolean;
}) {
  const { t } = useTranslations();

  if (target.kind === "service") {
    const isStatic = serviceBaseForType(target.serviceType) === "/static";
    return (
      <>
        <DropdownMenuItem asChild disabled={disabled}>
          {isStatic ? (
            <Link
              to="/static/$serviceId/metrics"
              params={{ serviceId: target.id }}
            >
              <Activity />
              {t("projects.rowActionMetrics")}
            </Link>
          ) : (
            <Link
              to="/services/$serviceId/metrics"
              params={{ serviceId: target.id }}
            >
              <Activity />
              {t("projects.rowActionMetrics")}
            </Link>
          )}
        </DropdownMenuItem>
        <DropdownMenuItem asChild disabled={disabled}>
          {isStatic ? (
            <Link
              to="/static/$serviceId/settings"
              params={{ serviceId: target.id }}
            >
              <Settings />
              {t("projects.rowActionSettings")}
            </Link>
          ) : (
            <Link
              to="/services/$serviceId/settings"
              params={{ serviceId: target.id }}
            >
              <Settings />
              {t("projects.rowActionSettings")}
            </Link>
          )}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
      </>
    );
  }

  if (target.kind === "database") {
    return (
      <>
        <DropdownMenuItem asChild disabled={disabled}>
          <Link
            to="/databases/$databaseId/metrics"
            params={{ databaseId: target.id }}
          >
            <Activity />
            {t("projects.rowActionMetrics")}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem asChild disabled={disabled}>
          <Link to="/databases/$databaseId" params={{ databaseId: target.id }}>
            <Settings />
            {t("projects.rowActionSettings")}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
      </>
    );
  }

  return (
    <>
      <DropdownMenuItem asChild disabled={disabled}>
        <Link
          to="/keyvalue/$keyValueId/metrics"
          params={{ keyValueId: target.id }}
        >
          <Activity />
          {t("projects.rowActionMetrics")}
        </Link>
      </DropdownMenuItem>
      <DropdownMenuItem asChild disabled={disabled}>
        <Link to="/keyvalue/$keyValueId" params={{ keyValueId: target.id }}>
          <Settings />
          {t("projects.rowActionSettings")}
        </Link>
      </DropdownMenuItem>
      <DropdownMenuSeparator />
    </>
  );
}
