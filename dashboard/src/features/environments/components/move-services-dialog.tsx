import {
  useId,
  useMemo,
  useRef,
  useState,
  type FormEvent,
  type RefObject,
} from "react";
import { flushSync } from "react-dom";
import { Link } from "@tanstack/react-router";
import { FolderOpen, Loader2 } from "lucide-react";
import { toast } from "sonner";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { ReadUnavailable } from "@/common/components/read-unavailable";
import { useCatalogRetry } from "@/common/hooks/use-catalog-retry";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { useStrandedLinkGuard } from "@/features/env-groups/hooks/use-stranded-link-guard";
import { strandedPromptItems } from "@/features/env-groups/lib/stranded";
import { MovedToast } from "@/features/environments/components/moved-toast";
import { MoveServicesSelect } from "@/features/environments/components/move-services-select";
import {
  StrandedGroupsConfirmDialog,
  type StrandedGroupPromptItem,
} from "@/features/environments/components/stranded-groups-confirm-dialog";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { useMoveServices } from "@/features/environments/hooks/use-move-services";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import {
  moveCandidates,
  type MoveCandidate,
} from "@/features/environments/lib/move-candidates";
import type { UnreadResources } from "@/features/environments/lib/unread-resources";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import {
  toDatabaseRow,
  toKeyValueRow,
  toSandboxGroupRow,
  toServiceRow,
} from "@/features/projects/hooks/use-grouped-resources";
import type { ProjectResourceFamily } from "@/features/projects/lib/resource-filter";
import type { SandboxGroupItem } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import type { ServiceView } from "@/features/services/types";

export interface MoveServicesDialogProps {
  environment: EnvironmentView;
  projectName: string;
  /** The workspace's resources, wherever they are. */
  services: ServiceView[];
  databases: DatabaseView[];
  keyValues: KeyValueView[];
  sandboxGroups: SandboxGroupItem[];
  /** Resource lists that have not answered (w4/m227). */
  unread: UnreadResources;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

/**
 * Render's Move Services modal (w1/m685), which an environment's empty state
 * and New menu open: the workspace's resources outside this environment, from
 * any project or none, to pick from and move in. As on Render, a click outside
 * does not close it, and one toast says what moved. A resource whose move was
 * refused stays chosen, with its reason, while the others go; Render refuses
 * the whole selection with one message. bex also asks first when a move would
 * leave a linked env group behind (w4/m238), which Render refuses instead.
 */
export function MoveServicesDialog({
  open,
  onOpenChange,
  ...props
}: MoveServicesDialogProps) {
  const searchRef = useRef<HTMLInputElement>(null);
  const [moving, setMoving] = useState<readonly MoveCandidate[] | null>(null);
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        // Closing mid-move would lose the reasons of what is refused.
        if (moving === null) onOpenChange(next);
      }}
    >
      <DialogContent
        // One column no wider than the modal, so a long name truncates in it.
        className="grid-cols-[minmax(0,1fr)] sm:max-w-xl"
        onInteractOutside={(event) => event.preventDefault()}
        onOpenAutoFocus={(event) => {
          event.preventDefault();
          searchRef.current?.focus();
        }}
      >
        {/* Mounted only while open, so each opening starts empty. */}
        <MoveServicesForm
          {...props}
          searchRef={searchRef}
          moving={moving}
          setMoving={setMoving}
          onClose={() => onOpenChange(false)}
        />
      </DialogContent>
    </Dialog>
  );
}

function MoveServicesForm({
  environment,
  projectName,
  services,
  databases,
  keyValues,
  sandboxGroups,
  unread,
  searchRef,
  moving,
  setMoving,
  onClose,
}: Omit<MoveServicesDialogProps, "open" | "onOpenChange"> & {
  searchRef: RefObject<HTMLInputElement | null>;
  /** The resources being moved, or null. */
  moving: readonly MoveCandidate[] | null;
  setMoving: (moving: readonly MoveCandidate[] | null) => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const labelId = useId();
  const errorId = useId();
  const move = useMoveServices();
  const guard = useStrandedLinkGuard();
  const { placement, error: placementError, refetch } = useWorkspacePlacement();
  const { retry, retrying } = useCatalogRetry(refetch);
  const candidates = useMemo(
    () =>
      placement
        ? moveCandidates(
            environment.id,
            [
              ...services.map(toServiceRow),
              ...databases.map(toDatabaseRow),
              ...keyValues.map(toKeyValueRow),
              ...sandboxGroups.map(toSandboxGroupRow),
            ],
            placement,
          )
        : [],
    [environment.id, services, databases, keyValues, sandboxGroups, placement],
  );

  const [chosenKeys, setChosenKeys] = useState<readonly string[]>([]);
  const [refused, setRefused] = useState<ReadonlyMap<string, string>>(
    new Map(),
  );
  const [failure, setFailure] = useState<string | null>(null);
  const [stranded, setStranded] = useState<StrandedGroupPromptItem[]>([]);

  // A chosen resource counts only while it can still move here. During a move
  // the list updates under the modal, so that shows what it is moving.
  const chosen = useMemo(() => {
    const byKey = new Map(candidates.map((c) => [c.key, c]));
    return chosenKeys.flatMap((key) => byKey.get(key) ?? []);
  }, [candidates, chosenKeys]);
  const selected = moving ?? chosen;
  const refusals = selected.filter(({ key }) => refused.has(key));
  const refusedKeys = useMemo(() => new Set(refused.keys()), [refused]);
  const failed = failure !== null || refusals.length > 0;

  // Without the placement nothing can be offered; without a list, only what
  // the others hold.
  const placementFailed = placement === null && placementError !== undefined;
  const listsFailed = unread.failed.some(isMovable);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (moving || chosen.length === 0) return;
    const serviceIds = chosen
      .filter(({ row }) => row.kind === "service")
      .map(({ row }) => row.id);
    if (serviceIds.length > 0) {
      if (!guard.ready) {
        setFailure(t("environments.strandedScopeUnknown"));
        return;
      }
      const groups = guard.strandedFor(serviceIds, environment.id);
      if (groups.length > 0) {
        setStranded(strandedPromptItems(groups, guard.scopeNameFor));
        return;
      }
    }
    void run();
  }

  async function run() {
    setMoving(chosen);
    setFailure(null);
    setRefused(new Map());
    let done = false;
    try {
      const outcome = await move(environment.id, chosen);
      setChosenKeys([...outcome.refused.keys()]);
      setRefused(outcome.refused);
      if (outcome.moved.length > 0) {
        toast.success(
          <MovedToast
            rows={outcome.moved.map(({ row }) => row)}
            project={{ id: environment.projectId, name: projectName }}
            environment={environment}
          />,
        );
      }
      done = outcome.refused.size === 0;
    } catch {
      // Only the read before the first write throws: nothing was written.
      setFailure(t("environments.moveFailed", { count: chosen.length }));
    }
    // The button that had the focus was disabled during the move, so the focus
    // goes to the search, once that is enabled again.
    flushSync(() => setMoving(null));
    if (done) onClose();
    else searchRef.current?.focus();
  }

  const count = selected.length;
  return (
    <>
      <form onSubmit={submit} className="grid min-w-0 gap-4">
        <DialogHeader>
          <DialogTitle>{t("environments.moveServicesTitle")}</DialogTitle>
          <DialogDescription>
            {withNodes(
              {
                environment: (
                  <Badge
                    asChild
                    variant="outline"
                    className="max-w-[20em] align-middle"
                  >
                    <Link
                      to="/project/$projectId/environment/$environmentId"
                      params={{
                        projectId: environment.projectId,
                        environmentId: environment.id,
                      }}
                      target="_blank"
                    >
                      <FolderOpen aria-hidden />
                      <span className="truncate">{environment.name}</span>
                    </Link>
                  </Badge>
                ),
              },
              (values) => t("environments.moveServicesDescription", values),
            )}
          </DialogDescription>
        </DialogHeader>

        <fieldset
          disabled={moving !== null || placementFailed}
          className="grid min-w-0 gap-2 disabled:opacity-70"
        >
          <span id={labelId} className="text-sm leading-none font-medium">
            {t("environments.moveServicesLabel")}
          </span>
          <MoveServicesSelect
            labelId={labelId}
            searchRef={searchRef}
            candidates={candidates}
            selected={selected}
            refused={refusedKeys}
            loading={placement === null || unread.pending.some(isMovable)}
            describedBy={failed ? errorId : undefined}
            onChange={(next) => {
              setFailure(null);
              setChosenKeys(next.map(({ key }) => key));
            }}
          />
        </fieldset>

        {placementFailed || listsFailed ? (
          <ReadUnavailable
            message={t("environments.moveServicesUnavailable")}
            onRetry={() => {
              if (placementFailed) {
                void retry();
                // The env group check reads the placement itself.
                guard.retry();
              }
              if (listsFailed) unread.onRetry();
            }}
            retrying={retrying || unread.retrying}
          />
        ) : null}

        {failed ? (
          <Alert variant="destructive" id={errorId}>
            <AlertTitle>{t("environments.moveErrorTitle")}</AlertTitle>
            <AlertDescription>
              {failure !== null ? (
                <p>{t("environments.moveError", { message: failure })}</p>
              ) : (
                refusals.map(({ key, row }) => (
                  <p key={key} className="break-words">
                    {t("environments.moveRefused", {
                      name: row.name,
                      reason: refused.get(key) ?? "",
                    })}
                  </p>
                ))
              )}
            </AlertDescription>
          </Alert>
        ) : null}

        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={onClose}
            disabled={moving !== null}
          >
            {t("environments.cancel")}
          </Button>
          <Button type="submit" disabled={count === 0 || moving !== null}>
            {moving ? <Loader2 className="animate-spin" /> : null}
            {count > 1
              ? t("environments.moveServicesSubmitCount", { count })
              : t("environments.moveServicesSubmit")}
          </Button>
        </DialogFooter>
      </form>
      <StrandedGroupsConfirmDialog
        open={stranded.length > 0}
        onOpenChange={(next) => {
          if (!next) setStranded([]);
        }}
        items={stranded}
        onConfirm={() => {
          setStranded([]);
          void run();
        }}
      />
    </>
  );
}

/** Env groups move from their own pages, so the modal never needs their list. */
const isMovable = (family: ProjectResourceFamily) => family !== "envgroups";
