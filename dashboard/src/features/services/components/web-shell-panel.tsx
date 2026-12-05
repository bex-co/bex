import { useEffect, useEffectEvent, useId, useState } from "react";
import { Lock } from "lucide-react";
import { MaximizeButton } from "@/common/components/maximize-button";
import { ShellFrame, ShellOverlay } from "@/common/components/shell-frame";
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
 * and says why. With none, or for a caller who may not open a shell, there
 * is no picker, and its row keeps its height, so nothing moves when the
 * decision or the list arrives.
 *
 * `shell` is the caller's shell decision (w4/726). The terminal mints its
 * ticket only once that allows it: a caller it refuses, such as a Developer
 * in a protected environment, reads the reason in the terminal's place and
 * no connection is attempted. Once open, a routine re-check (checking, or
 * briefly unavailable) leaves the session alone; only a refusal closes it.
 *
 * Render's Maximize sits at the right end of the picker's row (w1/m763),
 * disabled until the terminal opens. It puts the box over the whole window,
 * where Minimize, or an Escape the terminal did not take, brings it back.
 * xterm.js stops the keys it handles, so an Escape typed into the terminal
 * goes to the shell. It is not drawn where no terminal can open: a refusal,
 * or a ticket mint that was refused.
 */
export function WebShellPanel({
  serviceId,
  instance,
  shell,
  maximized = false,
  onMaximizedChange,
}: {
  serviceId: string;
  instance: ShellInstance;
  shell: ShellGate;
  /** `?mode=maximize` is in the URL. */
  maximized?: boolean;
  onMaximizedChange?: (maximized: boolean) => void;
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
  const terminal = !refused && !awaitingDecision && instances !== null;
  // The instance whose terminal had its ticket mint refused: another
  // instance's terminal tries its own.
  const [mintRefusedOn, setMintRefusedOn] = useState<string | null>();
  const mintRefused = terminal && mintRefusedOn === selected;
  const canMaximize = !refused && !mintRefused;
  const shown = maximized && canMaximize;
  const toggle = () => onMaximizedChange?.(!shown);

  const minimize = useEffectEvent(() => onMaximizedChange?.(false));
  useEffect(() => {
    if (!shown) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") minimize();
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [shown]);

  return (
    <div className="space-y-3">
      <div className={cn("flex h-8 items-center gap-2", TOUCH_TARGET_HEIGHT)}>
        {refused ? null : <InstancePicker instance={instance} />}
        {canMaximize && !shown ? (
          <MaximizeButton
            surface="shell"
            maximized={false}
            disabled={!terminal}
            onToggle={toggle}
            className="ml-auto"
          />
        ) : null}
      </div>
      <ShellOverlay
        maximized={shown}
        minimize={
          <MaximizeButton surface="shell" maximized onToggle={toggle} />
        }
      >
        {/* Keyed by the instance, so another one closes this terminal and
            opens a fresh one against its pod. */}
        {refused ? (
          <ShellRefusal reason={shell.reason} />
        ) : awaitingDecision || instances === null ? (
          // Empty until the shell decision allows it and the instance list
          // says which pod to open on.
          <ShellFrame
            size={shown ? "maximized" : "page"}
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
            onRefusedChange={(refusedNow) =>
              setMintRefusedOn(refusedNow ? selected : undefined)
            }
            maximized={shown}
          />
        )}
      </ShellOverlay>
    </div>
  );
}

/**
 * Why the caller may not open a shell, in the terminal's box with no status
 * bar: the Web Shell's refusal, and a Free service's (w1/m693), where Render
 * also names the permission before the plan. On a Free page (`sample`) the
 * box is the sample terminal's 300 px, so the two match (w1/m763).
 */
export function ShellRefusal({
  reason,
  sample = false,
}: {
  reason: string | undefined;
  sample?: boolean;
}) {
  return (
    <ShellFrame
      testId="web-shell-refused"
      bar={false}
      size={sample ? "sample" : "page"}
    >
      <div className="absolute inset-0 flex items-center justify-center gap-2 px-4 text-center text-sm text-neutral-400">
        <Lock className="size-4 shrink-0" aria-hidden />
        <span>{reason}</span>
      </div>
    </ShellFrame>
  );
}

/**
 * Render's picker (w1/199): the button reads "Instance {suffix}", and its
 * label, "Select an instance", is read only by assistive technology, which
 * names the button by both. It is not drawn for a caller who may not open a
 * shell, as Render's is not, nor while no instance runs.
 */
function InstancePicker({
  instance: { instances, selected, select, refresh },
}: {
  instance: ShellInstance;
}) {
  const { t } = useTranslations();
  const labelId = useId();
  const triggerId = useId();
  if (instances !== null && selected === null) return null;
  const only = instances?.length === 1;
  const picker =
    selected === null ? (
      <Skeleton className={cn("h-8 w-[220px] min-w-0", TOUCH_TARGET_HEIGHT)} />
    ) : (
      <Select
        value={selected}
        onValueChange={select}
        onOpenChange={(open) => {
          if (open) refresh();
        }}
        disabled={only}
      >
        <SelectTrigger
          id={triggerId}
          size="sm"
          className={cn(
            // It gives way to Maximize on a phone (w1/m763).
            "w-[220px] min-w-0",
            only && "disabled:cursor-default disabled:opacity-100",
          )}
          aria-labelledby={`${labelId} ${triggerId}`}
        >
          <span className="flex min-w-0 flex-1 items-center gap-1">
            <span className="text-muted-foreground shrink-0">
              {t("services.shellInstanceLabel")}
            </span>{" "}
            {/* Radix's value takes no class of its own. */}
            <span className="min-w-0 truncate">
              <SelectValue />
            </span>
          </span>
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
      <span id={labelId} className="sr-only">
        {t("services.shellInstancePickerLabel")}
      </span>
      <PermissionTooltip
        className="min-w-0"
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
