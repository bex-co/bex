import { Loader2 } from "lucide-react";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  useSandboxSuspendCause,
  type SandboxRow,
} from "@/features/sandbox-group-pages/hooks/use-group-pages";
import { useSandboxGroupDetail } from "@/features/sandbox-group-pages/lib/group-detail";
import { suspendCause } from "@/features/sandbox-group-pages/lib/sandbox-view";
import { SandboxStatusBadge } from "./parts";

type StatusSandbox = Pick<SandboxRow, "id" | "status" | "idleTimeoutSeconds">;

/**
 * A sandbox's status, and for a suspended one Render's tooltip on it that
 * says why it is suspended: "Reached configured idle timeout (5m)",
 * "ada@example.com via CLI" and the other forms in
 * docs/render-artifacts/sandbox-groups.md § Lifecycle events. The drawer's
 * header and the Sandboxes list both show it; the events are read only when
 * the tooltip opens.
 */
export function SandboxStatus({ sandbox }: { sandbox: StatusSandbox }) {
  const badge = <SandboxStatusBadge status={sandbox.status} />;
  if (sandbox.status !== "suspended") return badge;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        {/* eslint-disable-next-line jsx-a11y-x/no-noninteractive-tabindex -- the tooltip's trigger is focusable so keyboard users can reach its text */}
        <span tabIndex={0} className="inline-flex rounded-md">
          {badge}
        </span>
      </TooltipTrigger>
      <TooltipContent side="bottom" className="max-w-sm">
        <SuspendCauseText sandbox={sandbox} />
      </TooltipContent>
    </Tooltip>
  );
}

function SuspendCauseText({ sandbox }: { sandbox: StatusSandbox }) {
  const { t } = useTranslations();
  const { group } = useSandboxGroupDetail();
  const { events, loading, error } = useSandboxSuspendCause(
    sandbox.id,
    group.ownerId,
  );
  if (loading)
    return (
      <Loader2
        className="size-4 animate-spin"
        aria-label={t("sandboxGroupPages.loading")}
      />
    );
  const cause = events
    ? suspendCause(events, sandbox.idleTimeoutSeconds)
    : null;
  if (!cause)
    return (
      <span className="opacity-70">
        {t(
          error
            ? "sandboxGroupPages.suspendCauseUnavailable"
            : "sandboxGroupPages.suspendCauseNone",
        )}
      </span>
    );
  return t(cause.key, {
    who: cause.who ?? "",
    source: cause.sourceKey ? t(cause.sourceKey) : "",
    timeout: cause.timeout ?? "",
  });
}
