import { Fragment, type ReactNode, type RefCallback } from "react";
import { Link } from "@tanstack/react-router";
import {
  Archive,
  ArchiveRestore,
  GitMerge,
  GitPullRequest,
} from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useArchiveToggle } from "@/features/agent-sessions/hooks/use-archive-toggle";
import { Card, CardContent } from "@/common/components/ui/card";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { Skeleton } from "@/common/components/ui/skeleton";
import { cn } from "@/common/lib/utils/utils";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspaceSubjectLabel } from "@/common/hooks/use-workspace-subject-label";
import { RelativeAge } from "@/common/components/relative-time";
import { LocalDateTime } from "@/common/components/local-time";
import type {
  AgentSessionArchivedFilter,
  AgentSessionPhase,
  AgentSessionPrState,
  AgentSessionView,
} from "@/features/agent-sessions/types";
import { AgentSessionsEmptyState } from "@/features/agent-sessions/components/empty-state";
import { SandboxWaitStatus } from "@/features/agent-sessions/components/sandbox-wait-status";
import {
  agentSessionStatusPhraseKey,
  sessionTitleShort,
} from "@/features/agent-sessions/lib/mapper";

type ChipVariant = "success" | "destructive" | "secondary" | "outline";

const ACTIVE_CHIP_CLASS =
  "border-transparent bg-blue-600/15 text-blue-700 dark:text-blue-400";

const PHASE_CHIP: Record<
  AgentSessionPhase,
  { variant: ChipVariant; className?: string }
> = {
  completed: { variant: "success" },
  failed: { variant: "destructive" },
  canceled: { variant: "secondary" },
  canceling: { variant: "secondary" },
  creating: { variant: "outline", className: ACTIVE_CHIP_CLASS },
  running: { variant: "outline", className: ACTIVE_CHIP_CLASS },
  resuming: { variant: "outline", className: ACTIVE_CHIP_CLASS },
  redispatching: { variant: "outline", className: ACTIVE_CHIP_CLASS },
};

/**
 * The lifecycle chip: color-keyed on `phase`. Shared by denser list rows and
 * the detail header so the color mapping can't drift.
 */
export function AgentSessionPhaseChip({ phase }: { phase: AgentSessionPhase }) {
  const { t } = useTranslations();
  const chip = PHASE_CHIP[phase] ?? { variant: "outline" as ChipVariant };
  return (
    <Badge variant={chip.variant} className={chip.className}>
      {t(`agentSessions.phase.${phase}`)}
    </Badge>
  );
}

/**
 * The PR's state as bex last read it from GitHub, in the phase
 * chip's colors: an open PR is live work (blue), a merged one landed (the
 * success green), a closed one was abandoned (grey, like a canceled session).
 */
const PR_STATE_CHIP: Record<
  AgentSessionPrState,
  { variant: ChipVariant; className?: string }
> = {
  open: { variant: "outline", className: ACTIVE_CHIP_CLASS },
  merged: { variant: "success" },
  closed: { variant: "secondary" },
};

/**
 * The badge beside a session's PR link: Open, Merged or Closed. Renders
 * nothing until bex has read the PR's state. Shared by the list rows and the
 * detail header so the copy and colors can't drift.
 */
export function AgentSessionPrStateBadge({
  state,
}: {
  state: AgentSessionPrState | null;
}) {
  const { t } = useTranslations();
  if (state == null) return null;
  const chip = PR_STATE_CHIP[state];
  return (
    <Badge
      variant={chip.variant}
      className={chip.className}
      data-pr-state={state}
    >
      {t(`agentSessions.prState.${state}`)}
    </Badge>
  );
}

const PR_AUTO_MERGE_METHODS = ["merge", "squash", "rebase"] as const;

/**
 * The GitHub auto-merge armed on a session's open PR, or its place in the
 * merge queue, beside its state (w10/047), as Devin Review's merge bar shows
 * them: the badge says which, and its tooltip who armed it, with which method
 * and when. Renders nothing when neither holds.
 */
export function AgentSessionPrMergeBadge({
  session,
}: {
  session: AgentSessionView;
}) {
  const { t } = useTranslations();
  const { prAutoMerge: armed, prMergeQueued: queued } = session;
  if (!armed && !queued) return null;
  const method = PR_AUTO_MERGE_METHODS.find((m) => m === armed?.method);
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Badge
          variant="outline"
          // Focusable so keyboard users reach who armed it.
          tabIndex={0}
          data-pr-merge={queued ? "queued" : "auto"}
        >
          <GitMerge />
          {queued
            ? t("agentSessions.prMergeQueued")
            : t("agentSessions.prAutoMerge")}
        </Badge>
      </TooltipTrigger>
      <TooltipContent className="max-w-xs space-y-0.5">
        {queued ? <p>{t("agentSessions.prMergeQueuedHint")}</p> : null}
        {armed ? (
          <>
            <p className="font-medium">
              {armed.enabledBy
                ? t("agentSessions.prAutoMergeEnabledBy", {
                    login: armed.enabledBy,
                  })
                : t("agentSessions.prAutoMergeEnabled")}
            </p>
            <p>
              {method
                ? t(`agentSessions.prAutoMergeMethod.${method}`)
                : armed.method}
              {armed.enabledAt ? (
                <>
                  {" · "}
                  <LocalDateTime value={armed.enabledAt} />
                </>
              ) : null}
            </p>
            {queued ? null : <p>{t("agentSessions.prAutoMergeHint")}</p>}
          </>
        ) : null}
      </TooltipContent>
    </Tooltip>
  );
}

/**
 * A session's pull request as a badge, a link when its URL is known, with its
 * state beside it.
 */
export function AgentSessionPrLink({
  session,
  className,
  iconClassName,
}: {
  session: AgentSessionView;
  className?: string;
  iconClassName?: string;
}) {
  const { t } = useTranslations();
  const badge = (
    <Badge
      variant="secondary"
      className={cn("gap-1", session.prUrl && "hover:bg-secondary/70")}
    >
      <GitPullRequest className={iconClassName} />
      {t("agentSessions.prBadge", { number: session.prNumber ?? 0 })}
    </Badge>
  );
  return (
    <span className={cn("inline-flex items-center gap-1", className)}>
      {session.prUrl ? (
        <a
          href={session.prUrl}
          target="_blank"
          rel="noreferrer"
          onClick={(e) => e.stopPropagation()}
          className="inline-flex"
        >
          {badge}
        </a>
      ) : (
        badge
      )}
      <AgentSessionPrStateBadge state={session.prState} />
    </span>
  );
}

function PrBadge({
  session,
  hideEmpty,
}: {
  session: AgentSessionView;
  hideEmpty?: boolean;
}) {
  if (session.prNumber == null || session.prNumber === 0) {
    if (hideEmpty) return null;
    return <span className="text-muted-foreground">—</span>;
  }
  return <AgentSessionPrLink session={session} />;
}

const META_SEPARATOR = " · ";

/**
 * A row's meta line, built from the parts that are actually there.
 *
 * The separator used to be interleaved by hand — `{phrase}{" · "}{s.repo}{" · "}
 * {age}` — which renders `Working… · ·` the moment a part is empty, and a
 * repo-less (chat-only) session has no repo (w1/m90 t003).
 */
function MetaLine({
  parts,
  className,
}: {
  parts: ReadonlyArray<ReactNode | false | undefined>;
  className?: string;
}) {
  const present = parts.filter(
    (part) =>
      part !== null && part !== undefined && part !== false && part !== "",
  );
  return (
    <span
      className={cn(
        "text-muted-foreground mt-1 block truncate text-xs",
        className,
      )}
      data-testid="agent-session-meta"
    >
      {present.map((part, i) => (
        <Fragment key={i}>
          {i > 0 ? META_SEPARATOR : null}
          {part}
        </Fragment>
      ))}
    </span>
  );
}

/** Who started a session (w7/m296): the roster label, or the raw subject. */
function SessionCreatorLabel({ subject }: { subject: string }) {
  const { t } = useTranslations();
  const name = useWorkspaceSubjectLabel(subject);
  return <>{t("agentSessions.startedByPerson", { name })}</>;
}

export interface SessionListProps {
  /** Takes the element whose children are the rows. */
  rowsRef?: RefCallback<HTMLElement>;
  sessions: AgentSessionView[];
  loading: boolean;
  error?: Error;
  onChanged?: () => void | Promise<unknown>;
  onRetry?: () => void;
  onClearFilters?: () => void;
  archiveFilter?: AgentSessionArchivedFilter;
  phase?: AgentSessionPhase;
  /** The active tag filter, when the list is narrowed to one tag (w21/002). */
  tag?: string;
  /** The active PR-state filter. */
  prState?: AgentSessionPrState;
}

/**
 * A session's tags as filter links (`/agents?tag=…`). Kept outside the row's own
 * link so a chip is a real control, not a link nested in a link.
 */
function SessionTags({
  tags,
  activeTag,
}: {
  tags: string[];
  activeTag?: string;
}) {
  const { t } = useTranslations();
  if (tags.length === 0) return null;
  return (
    <ul
      className="flex flex-wrap gap-1 px-2 pb-2"
      aria-label={t("agentSessions.tagsLabel")}
    >
      {tags.map((tag) => (
        <li key={tag}>
          <Link
            to="/agents"
            search={{ tag }}
            aria-label={t("agentSessions.filterByTag", { tag })}
            aria-current={tag === activeTag ? "true" : undefined}
          >
            <Badge variant={tag === activeTag ? "secondary" : "outline"}>
              {tag}
            </Badge>
          </Link>
        </li>
      ))}
    </ul>
  );
}

function ArchiveRowAction({
  session,
  busy,
  onToggle,
}: {
  session: AgentSessionView;
  busy: boolean;
  onToggle: (session: AgentSessionView) => void;
}) {
  const { t } = useTranslations();
  const label = session.isArchived
    ? t("agentSessions.unarchive")
    : t("agentSessions.archive");

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          size="icon"
          variant="ghost"
          aria-label={label}
          disabled={busy}
          className="size-7"
          onClick={(e) => {
            e.stopPropagation();
            onToggle(session);
          }}
        >
          {session.isArchived ? (
            <ArchiveRestore className="size-4" />
          ) : (
            <Archive className="size-4" />
          )}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}

export function RecentsRowsSkeleton({ rows = 5 }: { rows?: number }) {
  return (
    <div className="space-y-2" data-testid="agent-sessions-recents-skeleton">
      {Array.from({ length: rows }).map((_, i) => (
        <Skeleton key={i} className="h-14 w-full rounded-lg" />
      ))}
    </div>
  );
}

/**
 * Default `/agents` history: full-row recents. Archived / All keep the denser
 * table. Phase chips stay on the table and on detail, not on recents.
 */
export function SessionList({
  rowsRef,
  sessions,
  loading,
  error,
  onChanged,
  onRetry,
  onClearFilters,
  archiveFilter,
  phase,
  tag,
  prState,
}: SessionListProps) {
  const { t } = useTranslations();
  const { toggle, busyId } = useArchiveToggle(onChanged);
  const dense = archiveFilter === "archived" || archiveFilter === "all";

  if (loading && sessions.length === 0) {
    return dense ? (
      <Skeleton className="h-40 w-full" />
    ) : (
      <RecentsRowsSkeleton />
    );
  }
  if (error && sessions.length === 0) {
    return (
      <div className="flex flex-wrap items-center gap-3 py-2">
        <p className="text-sm">{t("agentSessions.errorTitle")}</p>
        {onRetry ? (
          <Button size="sm" variant="outline" onClick={onRetry}>
            {t("agentSessions.retry")}
          </Button>
        ) : null}
      </div>
    );
  }
  if (sessions.length === 0) {
    return (
      <AgentSessionsEmptyState
        mode={
          phase || tag || prState
            ? "filtered"
            : archiveFilter === "archived"
              ? "archived"
              : "default"
        }
        onClearFilters={onClearFilters}
      />
    );
  }

  if (!dense) {
    return (
      <ul
        ref={rowsRef}
        className="divide-y"
        data-testid="agent-sessions-recents"
      >
        {sessions.map((s) => (
          <li key={s.id} className="group">
            <div className="flex items-start gap-1">
              <Link
                to="/agents/$agentSessionId"
                params={{ agentSessionId: s.id }}
                search={{
                  fromArchived: archiveFilter,
                  fromPhase: phase,
                }}
                className="hover:bg-muted/40 min-w-0 flex-1 rounded-md px-2 py-3"
                title={sessionTitleShort(s)}
              >
                <span className="block truncate font-medium">
                  {sessionTitleShort(s)}
                </span>
                <MetaLine
                  parts={[
                    // A turn waiting for a sandbox machine says so, with the
                    // time it has waited (w10/m497), in the phrase's place.
                    s.waitingFor ? (
                      <SandboxWaitStatus session={s} />
                    ) : (
                      t(agentSessionStatusPhraseKey(s))
                    ),
                    s.repo,
                    s.createdBy && (
                      <SessionCreatorLabel subject={s.createdBy} />
                    ),
                    <RelativeAge value={s.createdAt} />,
                  ]}
                />
              </Link>
              <div className="flex shrink-0 items-center gap-1 py-3 pr-1">
                <PrBadge session={s} hideEmpty />
                <ArchiveRowAction
                  session={s}
                  busy={busyId === s.id}
                  onToggle={(session) => void toggle(session)}
                />
              </div>
            </div>
            <SessionTags tags={s.tags} activeTag={tag} />
          </li>
        ))}
      </ul>
    );
  }

  return (
    <Card className="gap-0 overflow-hidden py-0 shadow-none">
      <CardContent className="p-0">
        <Table>
          <TableHeader className="bg-muted/30">
            <TableRow>
              <TableHead className="pl-4">
                {t("agentSessions.colTask")}
              </TableHead>
              <TableHead>{t("agentSessions.colPhase")}</TableHead>
              <TableHead>{t("agentSessions.colPr")}</TableHead>
              <TableHead className="hidden sm:table-cell">
                {t("agentSessions.colCreated")}
              </TableHead>
              <TableHead>
                <span className="sr-only">{t("agentSessions.colActions")}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody ref={rowsRef}>
            {sessions.map((s) => (
              <TableRow key={s.id} className="group">
                <TableCell className="max-w-[420px] py-3 pl-4 font-medium">
                  <Link
                    to="/agents/$agentSessionId"
                    params={{ agentSessionId: s.id }}
                    search={{
                      fromArchived: archiveFilter,
                      fromPhase: phase,
                    }}
                    className={cn(
                      "block truncate hover:underline",
                      "group-hover:text-foreground",
                    )}
                    title={sessionTitleShort(s)}
                  >
                    {sessionTitleShort(s)}
                  </Link>
                  <MetaLine
                    className="font-normal"
                    parts={[
                      // The phase chip still reads its starting phase; the
                      // line says why it has not started (w10/m497).
                      s.waitingFor && <SandboxWaitStatus session={s} />,
                      s.repo,
                      s.branch && <span className="font-mono">{s.branch}</span>,
                      s.agentConfig.agent && (
                        <span className="capitalize">
                          {s.agentConfig.agent}
                        </span>
                      ),
                      s.createdBy && (
                        <SessionCreatorLabel subject={s.createdBy} />
                      ),
                    ]}
                  />
                  <SessionTags tags={s.tags} activeTag={tag} />
                </TableCell>
                <TableCell>
                  <span className="inline-flex items-center gap-1.5">
                    <AgentSessionPhaseChip phase={s.phase} />
                    {s.isArchived ? (
                      <Badge variant="outline" className="gap-1">
                        <Archive className="size-3" />
                        {t("agentSessions.archivedBadge")}
                      </Badge>
                    ) : null}
                  </span>
                </TableCell>
                <TableCell>
                  <PrBadge session={s} />
                </TableCell>
                <TableCell className="text-muted-foreground hidden text-sm sm:table-cell">
                  <RelativeAge value={s.createdAt} />
                </TableCell>
                <TableCell className="text-right">
                  <ArchiveRowAction
                    session={s}
                    busy={busyId === s.id}
                    onToggle={(session) => void toggle(session)}
                  />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  );
}
