import { useEffect, useEffectEvent, useId, useRef, useState } from "react";
import { MaximizeButton } from "@/common/components/maximize-button";
import {
  ShellFrame,
  ShellOverlay,
  ShellStarting,
  ShellWindow,
} from "@/common/components/shell-frame";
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
import { ShellRefusalPanel } from "@/features/services/components/shell-refusal";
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
 * A service no release of which has gone live (`unreleased`) can only be
 * refused, so the refusal's shape is drawn while its decision is awaited,
 * with a bar for the reason (w1/201).
 *
 * Render's Maximize sits at the right end of the picker's row (w1/m763),
 * over Render's divider (w1/235), disabled until the terminal opens. It puts
 * the box over the whole window, where Minimize, or an Escape the terminal
 * did not take, brings it back.
 * xterm.js stops the keys it handles, so an Escape typed into the terminal
 * goes to the shell. It is not drawn where no terminal can open: a refusal,
 * or a ticket mint that was refused.
 *
 * `onAccessEnded` is told when the gateway ended a session because access
 * to it ended, so the page can read what decides it again (w1/203).
 */
export function WebShellPanel({
  serviceId,
  instance,
  shell,
  maximized = false,
  onMaximizedChange,
  onAccessEnded,
  unreleased = false,
  ephemeral = false,
}: {
  serviceId: string;
  instance: ShellInstance;
  shell: ShellGate;
  /** The service's read says no release of it has gone live. */
  unreleased?: boolean;
  /** `?mode=maximize` is in the URL. */
  maximized?: boolean;
  onMaximizedChange?: (maximized: boolean) => void;
  onAccessEnded?: () => void;
  /** Cron job temporary shell: do not auto-retry failed starts. */
  ephemeral?: boolean;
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
  // Drawn as refused: refused, or certain to be (w1/201).
  const refusing = refused || (awaitingDecision && unreleased);
  const terminal = !refused && !awaitingDecision && instances !== null;
  // The instance whose terminal had its ticket mint refused: another
  // instance's terminal tries its own.
  const [mintRefusedOn, setMintRefusedOn] = useState<string | null>();
  const mintRefused = terminal && mintRefusedOn === selected;
  const canMaximize = !refusing && !mintRefused;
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

  if (refusing) {
    return <ShellRefusalPanel refusal={refused ? shell : undefined} />;
  }
  return (
    // Maximized, the row and its divider stay behind the overlay, as Render's
    // maximized Shell draws neither.
    <ShellWindow
      controls={
        <>
          <InstancePicker instance={instance} />
          {canMaximize && !shown ? (
            <MaximizeButton
              surface="shell"
              maximized={false}
              disabled={!terminal}
              onToggle={toggle}
              className="ml-auto"
            />
          ) : null}
        </>
      }
    >
      <ShellOverlay
        maximized={shown}
        minimize={
          <MaximizeButton surface="shell" maximized onToggle={toggle} />
        }
      >
        {/* Keyed by the instance, so another one closes this terminal and
            opens a fresh one against its pod. */}
        {awaitingDecision || instances === null ? (
          // Starting, as Render's frame draws it, until the shell decision
          // allows it and the instance list says which pod to open on.
          <ShellFrame
            size={shown ? "maximized" : "page"}
            testId={
              instances === null
                ? "web-shell-awaiting-instances"
                : "web-shell-awaiting-decision"
            }
          >
            <ShellStarting />
          </ShellFrame>
        ) : (
          <WebShellTerminal
            key={selected}
            serviceId={serviceId}
            instanceId={selected ?? undefined}
            onInstanceGone={instance.drop}
            onAccessEnded={onAccessEnded}
            onRefused={() => setMintRefusedOn(selected)}
            maximized={shown}
            ephemeral={ephemeral}
          />
        )}
      </ShellOverlay>
    </ShellWindow>
  );
}

/**
 * Render's picker (w1/199): the button reads "Instance {suffix}", and its
 * label, "Select an instance", is read only by assistive technology, which
 * names the button by both. It is not drawn for a caller who may not open a
 * shell, as Render's is not, nor while no instance runs. Choosing an instance
 * leaves the focus to its terminal (w3-routine/378).
 */
function InstancePicker({
  instance: { instances, selected, select, refresh },
}: {
  instance: ShellInstance;
}) {
  const { t } = useTranslations();
  const labelId = useId();
  const triggerId = useId();
  const chosen = useRef(false);
  if (instances !== null && selected === null) return null;
  const only = instances?.length === 1;
  const picker =
    selected === null ? (
      <Skeleton className={cn("h-8 w-[220px] min-w-0", TOUCH_TARGET_HEIGHT)} />
    ) : (
      <Select
        value={selected}
        onValueChange={(id) => {
          chosen.current = true;
          select(id);
        }}
        onOpenChange={(open) => {
          if (!open) return;
          chosen.current = false;
          refresh();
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
        <SelectContent
          onCloseAutoFocus={(event) => {
            if (chosen.current) event.preventDefault();
          }}
        >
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
