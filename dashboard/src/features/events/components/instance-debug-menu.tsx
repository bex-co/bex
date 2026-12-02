import { useId } from "react";
import { Link } from "@tanstack/react-router";
import {
  ChartNoAxesCombined,
  ChevronDown,
  ScrollText,
  SquareTerminal,
} from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import { instanceFailureDebugTargets } from "@/features/events/lib/instance-debug-links";

export interface InstanceDebugMenuProps {
  serviceId: string;
  serviceSlug?: string | null;
  instanceId: string;
  timestamp?: string | null;
  runningInstances: ReadonlySet<string>;
}

/**
 * Render's `ServerFailed` Debug dropdown (w3/162): links the failing
 * instance's Logs (`[t - 1h, t + 1m]`), Metrics (`[t - 1h, t + 15m]`) and
 * SSH shell, disabling SSH with Render's reason once the instance is gone.
 */
export function InstanceDebugMenu({
  serviceId,
  serviceSlug,
  instanceId,
  timestamp,
  runningInstances,
}: InstanceDebugMenuProps) {
  const { t } = useTranslations();
  const reasonId = useId();
  const { logsSearch, metricsSearch, shellInstance } =
    instanceFailureDebugTargets({
      serviceId,
      serviceSlug,
      instanceId,
      timestamp,
      runningInstances,
    });

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          aria-label={t("services.eventsDebugAria", { instance: instanceId })}
        >
          {t("services.eventsDebug")}
          <ChevronDown className="size-3.5 opacity-70" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-44">
        <DropdownMenuItem asChild>
          <Link
            to="/services/$serviceId/logs"
            params={{ serviceId }}
            search={logsSearch}
          >
            <ScrollText aria-hidden="true" />
            <span>{t("services.navLogs")}</span>
          </Link>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <Link
            to="/services/$serviceId/metrics"
            params={{ serviceId }}
            search={metricsSearch}
          >
            <ChartNoAxesCombined aria-hidden="true" />
            <span>{t("services.navMetrics")}</span>
          </Link>
        </DropdownMenuItem>
        {shellInstance ? (
          <DropdownMenuItem asChild>
            <Link
              to="/services/$serviceId/shell/$instance"
              params={{ serviceId, instance: shellInstance }}
            >
              <SquareTerminal aria-hidden="true" />
              <span>{t("services.eventsDebugSsh")}</span>
            </Link>
          </DropdownMenuItem>
        ) : (
          // A disabled item takes no pointer events, so its reason hangs on a
          // wrapper, matching LogRowMenu and Render's tooltip.
          <Tooltip>
            <TooltipTrigger asChild>
              <div>
                <DropdownMenuItem disabled aria-describedby={reasonId}>
                  <SquareTerminal aria-hidden="true" />
                  <span>{t("services.eventsDebugSsh")}</span>
                </DropdownMenuItem>
                <span id={reasonId} className="sr-only">
                  {t("logs.sshInstanceNotRunning")}
                </span>
              </div>
            </TooltipTrigger>
            <TooltipContent className="max-w-64">
              {t("logs.sshInstanceNotRunning")}
            </TooltipContent>
          </Tooltip>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
