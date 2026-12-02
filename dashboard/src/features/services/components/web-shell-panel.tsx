import { type ReactNode, useId, useState } from "react";
import { Lock } from "lucide-react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { instanceSlug } from "@/common/lib/instance-slug";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { WebShellTerminal } from "@/features/services/components/web-shell-terminal";
import type { ShellGate } from "@/features/services/hooks/use-shell-gate";
import type { ShellInstance } from "@/features/services/hooks/use-shell-instance";

/**
 * The Web Shell panel: Render's instance picker above the in-browser terminal
 * (w2/m55), which is always on the instance the picker shows (w1/m691). A new
 * instance opens a new terminal. With one instance the picker is read-only
 * and says why; with none there is no picker, and its row keeps its height.
 *
 * `shell` is the caller's shell decision (w4/726). The terminal mints its
 * ticket only once that allows it: a caller it refuses, such as a Developer
 * in a protected environment, reads the reason in the terminal's place and
 * no connection is attempted. Once open, a routine re-check (checking, or
 * briefly unavailable) leaves the session alone; only a refusal closes it.
 */
export function WebShellPanel({
  serviceId,
  instance,
  shell,
}: {
  serviceId: string;
  instance: ShellInstance;
  shell: ShellGate;
}) {
  const { instances, selected } = instance;
  // Which service's terminal the decision has let open: keyed, so another
  // service's page waits for its own decision before it mints.
  const [openedFor, setOpenedFor] = useState<string | null>(null);
  if (shell.gate.kind === "ready" && openedFor !== serviceId) {
    setOpenedFor(serviceId);
  }
  const opened = openedFor === serviceId;
  const refused =
    shell.gate.kind === "denied" ||
    (!opened && shell.gate.kind !== "ready" && shell.gate.kind !== "checking");
  const awaitingDecision = !opened && shell.gate.kind === "checking";

  return (
    <div className="space-y-3">
      <div className={cn("flex h-8 items-center gap-2", TOUCH_TARGET_HEIGHT)}>
        <InstancePicker instance={instance} disabled={refused} />
      </div>
      {/* Keyed by the instance, so another one closes this terminal and opens
          a fresh one against its pod. */}
      {refused ? (
        <TerminalFrame testId="web-shell-refused">
          <div className="flex h-96 w-full items-center justify-center gap-2 px-4 text-center text-sm text-neutral-400">
            <Lock className="size-4 shrink-0" aria-hidden />
            <span>{shell.reason}</span>
          </div>
        </TerminalFrame>
      ) : awaitingDecision || instances === null ? (
        // Empty until the shell decision allows it and the instance list
        // says which pod to open on.
        <TerminalFrame
          testId={
            instances === null
              ? "web-shell-awaiting-instances"
              : "web-shell-awaiting-decision"
          }
        />
      ) : (
        <WebShellTerminal
          key={selected}
          serviceId={serviceId}
          instanceId={selected ?? undefined}
          onInstanceGone={instance.drop}
        />
      )}
    </div>
  );
}

function InstancePicker({
  instance: { instances, selected, select, refresh },
  disabled,
}: {
  instance: ShellInstance;
  /** The caller may not open a shell. */
  disabled: boolean;
}) {
  const { t } = useTranslations();
  const labelId = useId();
  if (instances !== null && selected === null) return null;
  const only = !disabled && instances?.length === 1;
  const picker =
    selected === null ? (
      <Skeleton className={cn("h-8 w-[220px]", TOUCH_TARGET_HEIGHT)} />
    ) : (
      <Select
        value={selected}
        onValueChange={select}
        onOpenChange={(open) => {
          if (open) refresh();
        }}
        disabled={disabled || only}
      >
        <SelectTrigger
          size="sm"
          className={cn(
            "w-[220px]",
            only && "disabled:cursor-default disabled:opacity-100",
          )}
          aria-labelledby={labelId}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {instances?.map((id) => (
            <SelectItem key={id} value={id}>
              {instanceSlug(id)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    );
  return (
    <>
      <span id={labelId} className="text-muted-foreground text-sm">
        {t("services.shellInstanceLabel")}
      </span>
      <PermissionTooltip
        reason={
          only && (
            <span className="block max-w-58">
              {t("services.shellInstanceOnlyOne")}
            </span>
          )
        }
      >
        {picker}
      </PermissionTooltip>
    </>
  );
}

/** The terminal's own frame, with `children` in place of the terminal. */
function TerminalFrame({
  testId,
  children = <div className="h-96 w-full" />,
}: {
  testId: string;
  children?: ReactNode;
}) {
  return (
    <div className="space-y-2" data-testid={testId}>
      <div className="h-5" />
      <div className="overflow-hidden rounded-md border bg-[#0a0a0a] p-2">
        {children}
      </div>
    </div>
  );
}
