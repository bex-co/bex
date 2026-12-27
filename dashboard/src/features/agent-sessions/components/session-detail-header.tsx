import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import {
  Archive,
  ArchiveRestore,
  ArrowLeft,
  ChevronDown,
  CircleStop,
  Code2,
  Cpu,
  ExternalLink,
  GitBranch,
  Hourglass,
  Loader2,
  MoreHorizontal,
  PackageCheck,
  Server,
  Settings2,
  SquareTerminal,
  Tag,
  Terminal,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import { useNow } from "@/common/hooks/use-now";
import { Button } from "@/common/components/ui/button";
import { Badge } from "@/common/components/ui/badge";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { CopyButton } from "@/common/components/copy-button";
import { SessionFilesButton } from "@/features/agent-sessions/components/session-files-sheet";
import { SessionTerminalSheet } from "@/features/agent-sessions/components/session-terminal-sheet";
import { useSessionTerminalOffered } from "@/features/agent-sessions/hooks/use-agent-session-terminal";
import { useSessionPane } from "@/features/agent-sessions/hooks/use-session-pane";
import { SessionModelCost } from "@/features/agent-sessions/components/session-model-cost";
import { shortModel } from "@/features/agent-sessions/lib/models";
import { namedTemplateLabel } from "@/features/agent-sessions/lib/templates";
import { useAgentSessionCapabilities } from "@/features/agent-sessions/hooks/use-agent-session-capabilities";
import { SessionSecrets } from "@/features/agent-sessions/components/session-secrets";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspaceSubjectLabel } from "@/common/hooks/use-workspace-subject-label";
import { useAgentAutomation } from "@/features/agent-automations/hooks/use-agent-automation";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { AddSshKeyCta } from "@/features/ssh-keys/components/add-ssh-key-cta";
import { RequiresSshKey } from "@/features/ssh-keys/components/requires-ssh-key";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useAgentSessionMutations } from "@/features/agent-sessions/hooks/use-agent-session-mutations";
import { useArchiveToggle } from "@/features/agent-sessions/hooks/use-archive-toggle";
import { agentSessionErrorMessage } from "@/features/agent-sessions/lib/errors";
import {
  agentSessionDisplayName,
  agentSessionDurationMs,
  formatDurationShort,
} from "@/features/agent-sessions/lib/mapper";
import type {
  AgentSessionListSearch,
  AgentSessionView,
} from "@/features/agent-sessions/types";
import {
  AgentSessionPhaseChip,
  AgentSessionPrLink,
  AgentSessionPrMergeBadge,
} from "@/features/agent-sessions/components/session-list";
import { EditTagsDialog } from "@/features/agent-sessions/components/edit-tags-dialog";
import { SessionSettingsDialog } from "@/features/agent-sessions/components/session-settings-dialog";
import { SandboxWaitStatus } from "@/features/agent-sessions/components/sandbox-wait-status";

function LiveSessionDuration({ session }: { session: AgentSessionView }) {
  return <SessionDuration session={session} nowMs={useNow(1_000)} />;
}

function SessionDuration({
  session,
  nowMs,
}: {
  session: AgentSessionView;
  nowMs?: number;
}) {
  const { t } = useTranslations();
  const duration = formatDurationShort(agentSessionDurationMs(session, nowMs));
  // Server and client clocks can straddle a second during hydration.
  return (
    <span suppressHydrationWarning>
      {t("agentSessions.metaDuration", { duration })}
    </span>
  );
}

export interface SessionDetailHeaderProps {
  session: AgentSessionView;
  /** Re-read the session after a lifecycle action (the header owns no cache). */
  onChanged?: () => void | Promise<unknown>;
  /** List filters to restore when the mobile Back affordance is used. */
  backSearch?: AgentSessionListSearch;
}

/**
 * The full-page chat header (ADR047 D9, w3/m44): a compact top bar with a
 * back-to-sessions link, the phase chip + the session's derived name (w1/m90 —
 * its repo, or its prompt when the session is repo-less), a compact meta row
 * (the wait for a sandbox machine while the pool is full (w10/m497), branch
 * when there is one, ticking duration, turns, the model and the sandbox
 * template it runs on (w10/m516, w10/m519), model cost — ADR091 D6),
 * an inline draft-PR badge `#N`, Files, the Terminal (w10/m615), the Open
 * in Zed action (w2/m65), a "…"
 * overflow menu (open PR), and cancel-with-confirm. The duration ticks live
 * while the session is non-terminal; once terminal it pins to the session's
 * own end timestamp (via the mapper). Cancel is offered only while the session can
 * still be stopped and is disabled with a reason once canceling/canceled — the
 * confirm copy states pushed work is preserved. Beside it, while a turn is in
 * flight, Stop turn (ADR047 D12) ends only that turn and asks no confirmation.
 */
export function SessionDetailHeader({
  session,
  onChanged,
  backSearch,
}: SessionDetailHeaderProps) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { cancel, interrupt, deleteSession } = useAgentSessionMutations();
  const handleArchiveChanged = useCallback(async () => {
    if (session.isArchived) {
      await onChanged?.();
      return;
    }
    await navigate({ to: "/agents" });
  }, [navigate, onChanged, session.isArchived]);
  const { toggle: toggleArchive, busyId: archiveBusyId } =
    useArchiveToggle(handleArchiveChanged);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [canceling, setCanceling] = useState(false);
  const [stopping, setStopping] = useState(false);
  // The turn a stop was delivered for: the turn ends at the driver's next
  // poll and the Completer settles it within a few seconds (a request another
  // replica served costs up to its 15 s tick), so the phase still reads
  // running after the 202 and Stop turn must not offer itself again.
  const [stoppedTurn, setStoppedTurn] = useState<number | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);
  // The Terminal's sheet (w10/m615): its header button from 640 px up, the
  // "…" menu below that.
  const terminalOffered = useSessionTerminalOffered(session);
  // The open sheet, Files or Terminal, remembered per session in this
  // browser (w10/060).
  const { pane, restored: paneRestored, setPane } = useSessionPane(session.id);
  const [deleting, setDeleting] = useState(false);
  const [tagsOpen, setTagsOpen] = useState(false);
  const [settingsOpen, setSettingsOpen] = useState(false);
  // Who started it (w7/m296): the roster label, or the raw subject for an API
  // key or a removed member. "" skips the roster read.
  const startedBy = useWorkspaceSubjectLabel(session.createdBy ?? "");

  // Archive is list-state (ADR065 D1) — allowed in any phase; delete is the
  // destructive verb, offered only once no sandbox work is possible
  // (a live session must cancel first).
  const deletable = session.isFinished;
  // Deleting needs the Developer role (ADR065 D4). The capability answer is the
  // selected workspace's, and this page opens a session of any workspace the
  // caller belongs to, so another workspace's is left to bex-api's answer.
  const { currentWorkspaceId } = useWorkspace();
  const createGate = useCapabilityGate("canCreate");
  const deleteGate =
    currentWorkspaceId !== null && session.ownerId !== currentWorkspaceId
      ? { denied: false, reason: undefined }
      : createGate;

  async function handleDelete() {
    setDeleting(true);
    try {
      await deleteSession(session.id);
      toast.success(t("agentSessions.deleteSuccess"));
      await navigate({ to: "/agents", replace: true });
    } catch (err) {
      toast.error(agentSessionErrorMessage(err, t));
      setDeleting(false);
      setDeleteOpen(false);
    }
  }

  const displayName = agentSessionDisplayName(
    session,
    t("agentSessions.untitled"),
  );

  // Cancelable = a session still doing work. `canceling` shows the button
  // disabled with a reason; the terminal completed/failed/canceled states hide
  // it (canceled included — there is nothing left to stop).
  const isCanceling = session.phase === "canceling";
  const cancelable = !session.isTerminal && !isCanceling;
  const showCancel = cancelable || isCanceling;

  // Stop turn (ADR047 D12) is offered while a turn is in flight and works once
  // its sandbox is up (the server refuses it as AGENT_SESSION_TURN_STARTING
  // before then). It ends only the turn: the session stays open, steerable and
  // keeps its queue, so unlike Cancel it asks for no confirmation.
  const canStopNow = cancelable && session.phase === "running";
  // A delivered stop rests until the turn is over: the phase is no longer
  // running, or a later turn (the next queued message's) has begun.
  const stopRequested =
    stoppedTurn !== null &&
    session.phase === "running" &&
    session.turns === stoppedTurn;
  const stopResting = stopping || stopRequested;
  const handleStop = useCallback(async () => {
    if (stopResting) return;
    setStopping(true);
    try {
      await interrupt(session.id);
      setStoppedTurn(session.turns);
      toast.success(t("agentSessions.stopTurnSuccess"));
    } catch (err) {
      toast.error(agentSessionErrorMessage(err, t));
    } finally {
      setStopping(false);
      // Whatever the answer, show what is true now: the turn is settling, or
      // had already ended on its own.
      void Promise.resolve(onChanged?.()).catch(() => undefined);
    }
  }, [interrupt, onChanged, session.id, session.turns, stopResting, t]);

  // Cmd/Ctrl+Shift+Backspace stops the running turn from anywhere on the page
  // (Devin's shortcut), without leaving the composer.
  useEffect(() => {
    if (!canStopNow) return;
    function onKeyDown(e: KeyboardEvent) {
      if (e.key !== "Backspace" || !e.shiftKey || !(e.metaKey || e.ctrlKey)) {
        return;
      }
      e.preventDefault();
      if (!e.repeat) void handleStop();
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [canStopNow, handleStop]);

  async function handleConfirm() {
    setCanceling(true);
    try {
      await cancel(session.id);
      toast.success(t("agentSessions.cancelSuccess"));
      await onChanged?.();
    } catch (err) {
      toast.error(agentSessionErrorMessage(err, t));
    } finally {
      setCanceling(false);
      setConfirmOpen(false);
    }
  }

  return (
    <div className="bg-background/95 supports-backdrop-filter:bg-background/60 flex shrink-0 items-center gap-3 border-b px-4 py-2 backdrop-blur">
      {/* Back to the sessions list (the sidebar handles this on wide screens,
          but the link keeps /agents reachable on mobile where it is hidden). */}
      <Button
        asChild
        size="icon"
        variant="ghost"
        className="shrink-0 lg:hidden"
      >
        <Link
          to="/agents"
          search={backSearch}
          aria-label={t("agentSessions.backToList")}
        >
          <ArrowLeft className="size-4" />
        </Link>
      </Button>

      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <AgentSessionPhaseChip phase={session.phase} />
          <h1
            className="truncate text-sm font-semibold"
            title={displayName.full}
          >
            {displayName.text}
          </h1>
        </div>
        {/* One 16px line at every width, as the route skeleton draws it: on a
            narrow screen the metadata scrolls sideways instead of wrapping to
            a second line and shifting the page on load. */}
        <div className="text-muted-foreground mt-0.5 flex h-4 items-center gap-x-3 overflow-x-auto text-xs whitespace-nowrap scrollbar-none [&>*]:shrink-0">
          {/* The turn waits for a sandbox machine (w10/m497): first, so a
              narrow screen shows it before the line scrolls. */}
          {session.waitingFor ? (
            <span className="text-foreground inline-flex items-center gap-1">
              <Hourglass aria-hidden className="size-3" />
              <SandboxWaitStatus session={session} />
            </span>
          ) : null}
          {/* A repo-less (chat-only) session has no branch — drop the whole
              element, icon included, rather than leaving an orphan GitBranch
              floating next to nothing (w1/m90 t002). */}
          {session.branch ? (
            <span className="inline-flex items-center gap-1 font-mono">
              <GitBranch className="size-3" />
              {session.branch}
            </span>
          ) : null}
          {session.isTerminal ? (
            <SessionDuration session={session} />
          ) : (
            <LiveSessionDuration session={session} />
          )}
          <span>{t("agentSessions.metaTurns", { count: session.turns })}</span>
          {/* The model the session runs (w10/m516): a message can switch it. */}
          {session.agentConfig.model ? (
            <span
              className="inline-flex items-center gap-1 font-mono"
              title={t("agentSessions.metaModel", {
                model: session.agentConfig.model,
              })}
              data-testid="session-model"
            >
              <Cpu aria-hidden className="size-3" />
              {shortModel(session.agentConfig.model)}
            </span>
          ) : null}
          {/* The sandbox template it runs on (w10/m519): bex-api records the
              resolved one, so every session names it. */}
          {session.agentConfig.template ? (
            <SessionSandbox
              template={session.agentConfig.template}
              ownerId={session.ownerId}
            />
          ) : null}
          <SessionModelCost session={session} />
          {session.automationId ? (
            <StartedByAutomation
              automationId={session.automationId}
              runsAs={session.createdBy ? startedBy : null}
            />
          ) : session.createdBy ? (
            <span data-testid="started-by">
              {t("agentSessions.startedByPerson", { name: startedBy })}
            </span>
          ) : null}
          {session.tags.length > 0 ? (
            <span
              className="inline-flex items-center gap-1"
              data-testid="session-tags"
            >
              <Tag className="size-3" />
              {session.tags.join(", ")}
            </span>
          ) : null}
          <SessionSecrets session={session} />
          {/* The latest turn booted from a repository environment build
              (ADR111 D4) instead of running the setup steps itself. */}
          {session.environmentBuildId ? (
            <Badge
              variant="secondary"
              className="gap-1"
              title={t("agentSessions.startedFromSnapshotTitle", {
                id: session.environmentBuildId,
              })}
              data-testid="session-environment-build"
            >
              <PackageCheck className="size-3" />
              {t("agentSessions.startedFromSnapshot")}
            </Badge>
          ) : null}
          {session.isArchived ? (
            <Badge variant="secondary" className="gap-1">
              <Archive className="size-3" />
              {t("agentSessions.archivedBadge")}
            </Badge>
          ) : null}
        </div>
      </div>

      <HeaderPrBadge session={session} />

      <SessionFilesButton
        sessionId={session.id}
        open={pane === "files"}
        onOpenChange={(open) => setPane(open ? "files" : null)}
      />

      {terminalOffered ? (
        <SessionTerminalSheet
          session={session}
          open={pane === "terminal"}
          restored={paneRestored}
          onOpenChange={(open) => setPane(open ? "terminal" : null)}
        />
      ) : null}

      <OpenInZedButton session={session} />

      {/* resuming starts a sandbox for an editor (ADR054 D8): no turn runs. */}
      {cancelable && session.phase !== "resuming" ? (
        <StopTurnButton
          disabled={!canStopNow || stopResting}
          stopping={stopResting}
          reason={
            !canStopNow
              ? t("agentSessions.stopTurnStarting")
              : stopRequested
                ? t("agentSessions.stopTurnSuccess")
                : t("agentSessions.stopTurnHint")
          }
          onClick={() => void handleStop()}
        />
      ) : null}

      {showCancel ? (
        <CancelButton
          disabled={!cancelable || canceling}
          reason={
            isCanceling ? t("agentSessions.cancelDisabledCanceling") : null
          }
          onClick={() => setConfirmOpen(true)}
        />
      ) : null}

      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            size="icon"
            variant="ghost"
            className="shrink-0"
            aria-label={t("agentSessions.menuMore")}
          >
            <MoreHorizontal className="size-4" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          {terminalOffered ? (
            <DropdownMenuItem
              className="sm:hidden"
              onClick={() => setPane("terminal")}
            >
              <SquareTerminal className="size-4" />
              {t("agentSessions.terminalButton")}
            </DropdownMenuItem>
          ) : null}
          {session.prUrl ? (
            <DropdownMenuItem asChild>
              <a href={session.prUrl} target="_blank" rel="noreferrer">
                <ExternalLink className="size-4" />
                {t("agentSessions.openPr")}
              </a>
            </DropdownMenuItem>
          ) : null}
          {/* An archived session can be viewed, not modified (ADR065 D1). */}
          {session.isArchived ? null : (
            <DropdownMenuItem onClick={() => setTagsOpen(true)}>
              <Tag className="size-4" />
              {t("agentSessions.editTags")}
            </DropdownMenuItem>
          )}
          {/* The session's settings (w10/m599): its gh binding, which only a
              repo session has; every member sees what applies. */}
          {session.isArchived || !session.repo ? null : (
            <DropdownMenuItem onClick={() => setSettingsOpen(true)}>
              <Settings2 className="size-4" />
              {t("agentSessions.settings")}
            </DropdownMenuItem>
          )}
          <DropdownMenuItem
            disabled={archiveBusyId === session.id}
            onClick={() => void toggleArchive(session)}
          >
            {session.isArchived ? (
              <>
                <ArchiveRestore className="size-4" />
                {t("agentSessions.unarchive")}
              </>
            ) : (
              <>
                <Archive className="size-4" />
                {t("agentSessions.archive")}
              </>
            )}
          </DropdownMenuItem>
          {deletable ? (
            <PermissionMenuItem
              variant="destructive"
              disabled={deleteGate.denied}
              permissionReason={deleteGate.reason}
              onSelect={() => setDeleteOpen(true)}
            >
              <Trash2 className="size-4" />
              {t("agentSessions.delete")}
            </PermissionMenuItem>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>

      {tagsOpen ? (
        <EditTagsDialog
          sessionId={session.id}
          tags={session.tags}
          onOpenChange={setTagsOpen}
        />
      ) : null}

      {settingsOpen ? (
        <SessionSettingsDialog
          session={session}
          onOpenChange={setSettingsOpen}
        />
      ) : null}

      <ConfirmDialog
        open={deleteOpen}
        onOpenChange={(open) => !open && !deleting && setDeleteOpen(false)}
        title={t("agentSessions.deleteConfirmTitle")}
        description={t("agentSessions.deleteConfirmBody")}
        cancelLabel={t("agentSessions.deleteConfirmDismiss")}
        confirmLabel={
          deleting ? (
            <>
              <Loader2 className="animate-spin" />
              {t("agentSessions.deleting")}
            </>
          ) : (
            t("agentSessions.deleteConfirmProceed")
          )
        }
        pending={deleting}
        onConfirm={() => void handleDelete()}
      />

      <ConfirmDialog
        open={confirmOpen}
        onOpenChange={(open) => !open && !canceling && setConfirmOpen(false)}
        title={t("agentSessions.cancelConfirmTitle")}
        description={t("agentSessions.cancelConfirmBody")}
        cancelLabel={t("agentSessions.cancelConfirmDismiss")}
        confirmLabel={
          canceling ? (
            <>
              <Loader2 className="animate-spin" />
              {t("agentSessions.canceling")}
            </>
          ) : (
            t("agentSessions.cancelConfirmProceed")
          )
        }
        pending={canceling}
        onConfirm={() => void handleConfirm()}
      />
    </div>
  );
}

/**
 * The "Open in Zed" affordance (ADR054 D5, D9): a Connect-style dropdown
 * offering a `zed://ssh/…/workspace` hotlink that opens the session's sandbox
 * as a Zed remote project, plus a copyable `ssh <address>` command for any
 * other editor or a one-shot shell, whenever the backend surfaces
 * `sshAddress` (BEX_SSH_HOST set, the session neither canceled nor
 * archived). A sandbox that closed at its idle timeout starts when the
 * editor or `ssh` connects, which waits for it, as SSH into a sleeping Devin
 * session wakes it (w10/m597); the trigger spins while a sandbox starts.
 * Where the deployment serves no SSH there is no address, so a dangling
 * target is never offered. The `zed://` href is an intentional
 * external-protocol link (the first custom scheme in the dashboard); the
 * browser hands it to the OS, which launches Zed. Narrow screens keep the
 * icon alone, still named Connect for assistive tech (w10/055).
 */
function OpenInZedButton({ session }: { session: AgentSessionView }) {
  const { t } = useTranslations();
  if (!session.sshAddress) return null;
  const starting = session.phase === "resuming";
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="outline"
          size="sm"
          className="shrink-0"
          aria-label={t("agentSessions.connect")}
        >
          {starting ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <Code2 className="size-4" />
          )}
          <span className="hidden sm:inline">{t("agentSessions.connect")}</span>
          <ChevronDown className="size-3.5" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-80 p-3">
        {/* Gate the doomed payload behind key registration (w2/m66): with no
            key, the zed:// link + ssh command would fail off-surface in Zed's
            own dialog, so swap them for an add-key CTA that returns here. The
            trigger stays visible so the feature is still discoverable. The
            in-browser door needs no key: the header's Terminal (w10/m615). */}
        <RequiresSshKey
          surface="agent-session-zed"
          fallback={
            <AddSshKeyCta
              surface="agent-session-zed"
              returnTo={`/agents/${session.id}`}
            />
          }
        >
          <ZedConnectTargets address={session.sshAddress} />
        </RequiresSshKey>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** The live sandbox's targets: the `zed://` hotlink and the `ssh` command. */
function ZedConnectTargets({ address }: { address: string }) {
  const { t } = useTranslations();
  const command = `ssh ${address}`;
  return (
    <>
      <DropdownMenuItem asChild className="mb-2 cursor-pointer">
        {/* An intentional external-scheme anchor — the OS launches Zed. */}
        <a href={`zed://ssh/${address}/workspace`}>
          <Code2 className="size-4" />
          {t("agentSessions.openInZed")}
        </a>
      </DropdownMenuItem>
      <DropdownMenuLabel className="flex items-center gap-2 px-0 pt-0">
        <Terminal className="size-4" />
        {t("agentSessions.connectSSH")}
      </DropdownMenuLabel>
      <div className="bg-muted flex min-w-0 items-center gap-1 rounded-md py-1 pr-1 pl-2">
        <code className="min-w-0 flex-1 truncate text-xs" title={command}>
          {command}
        </code>
        <CopyButton
          value={command}
          label={t("agentSessions.sshCopy")}
          successText={t("agentSessions.sshCopied")}
          errorText={t("agentSessions.sshCopyError")}
        />
      </div>
      <p className="text-muted-foreground mt-2 text-xs">
        {t("agentSessions.openInZedHint")}
      </p>
    </>
  );
}

/**
 * The inline PR badge `#N` — links `prUrl` in a new tab when present — with
 * the PR's state (Open/Merged/Closed) beside it once bex has read it, and its
 * auto-merge or merge queue after that (w10/047).
 */
function HeaderPrBadge({ session }: { session: AgentSessionView }) {
  if (session.prNumber == null || session.prNumber === 0) return null;
  return (
    <span className="hidden shrink-0 items-center gap-1 sm:inline-flex">
      <AgentSessionPrLink session={session} iconClassName="size-3.5" />
      <AgentSessionPrMergeBadge session={session} />
    </span>
  );
}

/**
 * The Stop turn affordance (ADR047 D12): ends the running turn only. Its label
 * and icon differ from Cancel's, which ends the session. The tooltip names the
 * shortcut, or says why the button rests (the turn's sandbox is still starting,
 * a stop is in flight or delivered and the turn has not ended yet). Narrow screens keep the icon alone, still named for
 * assistive tech.
 */
function StopTurnButton({
  disabled,
  stopping,
  reason,
  onClick,
}: {
  disabled: boolean;
  stopping: boolean;
  reason: string;
  onClick: () => void;
}) {
  const { t } = useTranslations();
  const label = stopping
    ? t("agentSessions.stoppingTurn")
    : t("agentSessions.stopTurn");
  return (
    <Tooltip>
      {/* A disabled button swallows pointer events, so wrap it for the tooltip. */}
      <TooltipTrigger asChild>
        {/* eslint-disable-next-line jsx-a11y-x/no-noninteractive-tabindex -- the wrapper is the tooltip's trigger, focusable so keyboard users can reach the reason a disabled button explains */}
        <span className="shrink-0" tabIndex={disabled ? 0 : undefined}>
          <Button
            size="sm"
            variant="secondary"
            disabled={disabled}
            onClick={onClick}
            aria-label={label}
            aria-keyshortcuts="Control+Shift+Backspace Meta+Shift+Backspace"
            className="shrink-0"
          >
            {stopping ? <Loader2 className="animate-spin" /> : <CircleStop />}
            <span className="hidden sm:inline">{label}</span>
          </Button>
        </span>
      </TooltipTrigger>
      <TooltipContent>{reason}</TooltipContent>
    </Tooltip>
  );
}

/** The cancel affordance; a disabled button wears its reason in a tooltip. */
function CancelButton({
  disabled,
  reason,
  onClick,
}: {
  disabled: boolean;
  reason: string | null;
  onClick: () => void;
}) {
  const { t } = useTranslations();
  const button = (
    <Button
      size="sm"
      variant="outline"
      disabled={disabled}
      onClick={onClick}
      className="shrink-0"
    >
      {t("agentSessions.cancel")}
    </Button>
  );
  if (!reason) return button;
  return (
    <Tooltip>
      {/* A disabled button swallows pointer events, so wrap it for the tooltip. */}
      <TooltipTrigger asChild>
        {/* eslint-disable-next-line jsx-a11y-x/no-noninteractive-tabindex -- the wrapper is the tooltip's trigger, focusable so keyboard users can reach the reason a disabled button explains */}
        <span className="shrink-0" tabIndex={0}>
          {button}
        </span>
      </TooltipTrigger>
      <TooltipContent>{reason}</TooltipContent>
    </Tooltip>
  );
}

/**
 * The session's sandbox template with its size (w10/m519), the size read from
 * the workspace's template list; a template the list no longer carries (one
 * retired since) shows its name alone.
 */
function SessionSandbox({
  template,
  ownerId,
}: {
  template: string;
  ownerId: string;
}) {
  const { t, i18n } = useTranslations();
  const { capabilities } = useAgentSessionCapabilities(ownerId);
  const label = namedTemplateLabel(
    template,
    capabilities?.sandbox.templates ?? [],
    t,
    i18n.language,
  );
  return (
    <span
      className="inline-flex items-center gap-1 font-mono"
      title={t("agentSessions.metaSandbox", { template: label })}
      data-testid="session-sandbox"
    >
      <Server aria-hidden className="size-3" />
      {label}
    </span>
  );
}

/**
 * "Started by automation <name>" (ADR101 D9): the link from a session back to
 * the automation whose schedule fired it. The name is read on its own, so a
 * viewer who cannot read automations still sees the link, labelled by its id.
 */
function StartedByAutomation({
  automationId,
  runsAs,
}: {
  automationId: string;
  /** The member the automation ran as (w7/m296); null on older sessions. */
  runsAs: string | null;
}) {
  const { t } = useTranslations();
  const { automation } = useAgentAutomation(automationId);
  return (
    <span data-testid="started-by">
      {t("agentAutomations.startedBy")}{" "}
      <Link
        to="/automations/$automationId"
        params={{ automationId }}
        className="text-foreground underline underline-offset-2"
      >
        {automation?.name ?? automationId}
      </Link>
      {runsAs
        ? ` ${t("agentSessions.startedForPerson", { name: runsAs })}`
        : null}
    </span>
  );
}
