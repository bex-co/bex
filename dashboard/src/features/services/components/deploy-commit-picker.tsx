import { useRef, type KeyboardEvent, type ReactNode } from "react";
import { RotateCcw, Search, SearchX, TriangleAlert } from "lucide-react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { TextField } from "@/common/components/text-field";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { SLOT } from "@/common/lib/translation-slot";
import { cn } from "@/common/lib/utils/utils";
import { ConfirmGateStatus } from "@/features/capabilities/components/confirm-gate-status";
import {
  useCommitPicker,
  type CommitPicker,
  type CommitPickerEmptyState,
} from "@/features/services/hooks/use-commit-picker";
import {
  LATEST_COMMITS,
  type RepoCommit,
} from "@/features/services/hooks/use-repo-commits";

/**
 * Render's Deploy a specific commit dialog (w2/m861): its description, the
 * auto-deploy warning, and the picker, or a typed-SHA field for a repository
 * whose commits bex cannot list. Deploy commit stays disabled until a commit
 * is chosen. Mount it only while open: its reads, search and choice last as
 * long as the dialog.
 */
export function DeployCommitDialog({
  serviceId,
  branch,
  autoDeploy,
  pending,
  blockedReason,
  onClose,
  onDeploy,
}: {
  serviceId: string;
  branch: string;
  autoDeploy: boolean;
  pending: boolean;
  /** Why access keeps the dialog from dispatching right now, if it does. */
  blockedReason?: string;
  onClose: () => void;
  onDeploy: (sha: string) => void;
}) {
  const { t } = useTranslations();
  const picker = useCommitPicker({
    source: { kind: "service", id: serviceId },
    branch,
  });
  const sha = picker.chosen?.id ?? "";
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => !open && onClose()}
      title={t("services.deployCommitTitle")}
      description={<DeployCommitDescription autoDeploy={autoDeploy} />}
      cancelLabel={t("services.confirmCancel")}
      confirmLabel={t("services.deployCommitConfirm")}
      destructive={false}
      pending={pending}
      closeOnConfirm={false}
      confirmDisabled={!sha || !!blockedReason}
      onConfirm={() => onDeploy(sha)}
      // The whole viewport, not 90dvh: the dialog is 680 px tall, and a smaller
      // cap would hide its buttons at rest on a common 657 px laptop window.
      contentClassName="max-h-dvh overflow-y-auto sm:max-w-2xl"
    >
      <DeployCommitPicker picker={picker} />
      <ConfirmGateStatus reason={blockedReason} />
    </ConfirmDialog>
  );
}

/**
 * Render's description of the dialog, with its warning while auto-deploy is
 * on: deploying a chosen commit turns it off, so the next push cannot
 * replace the commit (w4/m431).
 */
function DeployCommitDescription({ autoDeploy }: { autoDeploy: boolean }) {
  const { t } = useTranslations();
  const [before, after = ""] = t("services.deployCommitAutoDeployWarning", {
    autoDeploy: SLOT,
  }).split(SLOT);
  return (
    <span className="block space-y-2">
      <span className="block">{t("services.deployCommitBody")}</span>
      {autoDeploy ? (
        <span className="flex items-start gap-2 text-amber-700 dark:text-amber-400">
          <TriangleAlert
            className="mt-0.5 size-4 shrink-0"
            aria-hidden="true"
          />
          <span>
            {before}
            <strong className="font-semibold">
              {t("services.deployCommitAutoDeploy")}
            </strong>
            {after}
          </span>
        </span>
      ) : null}
    </span>
  );
}

/** The list's fixed height: its header, Render's ten 36 px rows and the
 *  border, so no state moves the dialog. */
const LIST_HEIGHT = "h-[394px]";

/**
 * The picker itself: its search, the fixed-height list and Render's empty
 * states, or the typed-SHA field for a repository whose commits bex cannot
 * list. A Build Source's Build a specific commit shows it too (w2/m862).
 */
export function DeployCommitPicker({ picker }: { picker: CommitPicker }) {
  const { t } = useTranslations();
  if (picker.unlistable) {
    return (
      <TextField
        id="deploy-commit-sha"
        label={t("services.deployCommitLabel")}
        value={picker.typed}
        onChange={picker.setTyped}
        error={
          picker.typed.trim() !== "" && !picker.chosen
            ? t("services.deployCommitInvalid")
            : undefined
        }
      />
    );
  }
  return <CommitSearch picker={picker} />;
}

function CommitSearch({ picker }: { picker: CommitPicker }) {
  const { t } = useTranslations();
  const {
    search,
    setSearch,
    query,
    commits,
    loading,
    emptyState,
    selectedId,
    setSelectedId,
  } = picker;

  const inputRef = useRef<HTMLInputElement>(null);
  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key !== "Enter") return;
    event.preventDefault();
    // Enter takes the one commit a search leaves, as on Render.
    if (commits.length === 1 && !loading) setSelectedId(commits[0].id);
  };

  const resultCount = loading
    ? picker.lookingUp
      ? t("services.deployCommitLookingUp", { ref: query.value })
      : ""
    : query.kind !== "empty"
      ? t("services.deployCommitMatches", { count: commits.length })
      : "";

  return (
    <div className="min-w-0 space-y-3">
      <Input
        ref={inputRef}
        aria-label={t("services.deployCommitLabel")}
        placeholder={t("services.deployCommitSearchPlaceholder")}
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        onKeyDown={onKeyDown}
        autoComplete="off"
        spellCheck={false}
      />
      <div className={cn("overflow-hidden rounded-lg border", LIST_HEIGHT)}>
        <div
          role="status"
          data-testid="commit-picker-status"
          className={
            emptyState
              ? "flex h-full items-center justify-center p-4"
              : "sr-only"
          }
        >
          {emptyState ? (
            <EmptyState
              state={emptyState}
              branch={picker.branch}
              onRetry={picker.retry}
              onReset={() => {
                setSearch("");
                inputRef.current?.focus();
              }}
            />
          ) : (
            resultCount
          )}
        </div>
        {emptyState ? null : (
          <CommitList
            commits={commits}
            loading={loading}
            skeletonRows={query.kind === "empty" ? LATEST_COMMITS : 1}
            selectedId={selectedId}
            onSelect={setSelectedId}
          />
        )}
      </div>
    </div>
  );
}

function CommitList({
  commits,
  loading,
  skeletonRows,
  selectedId,
  onSelect,
}: {
  commits: RepoCommit[];
  loading: boolean;
  skeletonRows: number;
  selectedId: string | null;
  onSelect: (id: string) => void;
}) {
  const { t } = useTranslations();
  const row = "grid grid-cols-[6.5rem_minmax(0,1fr)] items-center gap-3 px-3";
  return (
    <div className="flex h-full flex-col">
      <div
        aria-hidden="true"
        className={cn(
          row,
          "h-8 shrink-0 border-b bg-muted/50 text-xs font-medium text-muted-foreground",
        )}
      >
        <span>{t("services.deployCommitColumnCommit")}</span>
        <span>{t("services.deployCommitColumnMessage")}</span>
      </div>
      {loading ? (
        <div aria-busy="true" className="divide-y">
          {Array.from({ length: skeletonRows }, (_, i) => (
            <div key={i} className={cn(row, "h-9")}>
              <Skeleton className="h-4 w-16" />
              <Skeleton className="h-4 w-1/2" />
            </div>
          ))}
        </div>
      ) : (
        <div
          role="radiogroup"
          aria-label={t("services.deployCommitListLabel")}
          className="min-h-0 flex-1 divide-y overflow-y-auto"
        >
          {commits.map((commit) => (
            <label
              key={commit.id}
              className={cn(
                row,
                "relative h-9 cursor-pointer text-sm transition-colors hover:bg-muted",
                "has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring has-[:focus-visible]:ring-inset",
                selectedId === commit.id &&
                  "bg-primary/5 shadow-[inset_2px_0_0_var(--primary)] hover:bg-primary/10 dark:bg-primary/15",
              )}
            >
              <input
                type="radio"
                name="deploy-commit"
                value={commit.id}
                checked={selectedId === commit.id}
                onChange={() => onSelect(commit.id)}
                className="sr-only"
              />
              <a
                href={commit.url}
                target="_blank"
                rel="noreferrer"
                className="w-fit font-mono text-xs underline-offset-2 hover:underline"
              >
                {commit.shortId}
              </a>
              <span className="truncate" title={commit.message}>
                {commit.message.split("\n", 1)[0]}
              </span>
            </label>
          ))}
        </div>
      )}
    </div>
  );
}

function EmptyState({
  state,
  branch,
  onRetry,
  onReset,
}: {
  state: CommitPickerEmptyState;
  branch: string;
  onRetry: () => void;
  onReset: () => void;
}) {
  const { t } = useTranslations();
  const code = (text: string) => (
    <code className="rounded bg-muted px-1 font-mono text-xs break-all">
      {text}
    </code>
  );
  // A sentence with one value set as code, where each language puts it.
  const withCode = (
    key: Parameters<typeof t>[0],
    slot: string,
    value: string,
    extra: Record<string, string> = {},
  ): ReactNode => {
    const [before, after = ""] = t(key, { ...extra, [slot]: SLOT }).split(SLOT);
    return (
      <>
        {before}
        {code(value)}
        {after}
      </>
    );
  };

  let icon: ReactNode = null;
  let message: ReactNode;
  let action: "retry" | "reset" | null = "reset";
  switch (state.kind) {
    case "loadError":
      icon = (
        <TriangleAlert className="size-4 text-destructive" aria-hidden="true" />
      );
      message = t("services.deployCommitLoadError");
      action = "retry";
      break;
    case "noCommits":
      message = withCode("services.deployCommitEmpty", "branch", branch);
      action = null;
      break;
    case "lookupError":
      icon = (
        <TriangleAlert className="size-4 text-destructive" aria-hidden="true" />
      );
      message = withCode("services.deployCommitLookupError", "ref", state.ref);
      action = "retry";
      break;
    case "noMatch":
      icon = <SearchX className="size-4" aria-hidden="true" />;
      message = withCode("services.deployCommitNoMatch", "ref", state.ref);
      break;
    case "notACommit":
      icon = <SearchX className="size-4" aria-hidden="true" />;
      message = t("services.deployCommitNotACommit");
      break;
    case "noRecentMatch":
      icon = <Search className="size-4" aria-hidden="true" />;
      message = withCode(
        "services.deployCommitNoRecentMatch",
        "branch",
        branch,
        {
          text: state.text,
        },
      );
      break;
  }

  return (
    <div className="flex max-w-md flex-col items-center gap-3 text-center text-sm text-muted-foreground">
      {icon}
      <p className="break-words">{message}</p>
      {action === "retry" ? (
        <Button type="button" variant="outline" size="sm" onClick={onRetry}>
          <RotateCcw className="size-3.5" aria-hidden="true" />
          {t("services.deployCommitRetry")}
        </Button>
      ) : action === "reset" ? (
        <Button type="button" variant="outline" size="sm" onClick={onReset}>
          <SearchX className="size-3.5" aria-hidden="true" />
          {t("services.deployCommitResetSearch")}
        </Button>
      ) : null}
    </div>
  );
}
