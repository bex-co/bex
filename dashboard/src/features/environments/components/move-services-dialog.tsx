import {
  useEffect,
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
import { MovedToast } from "@/features/environments/components/moved-toast";
import { MoveServicesSelect } from "@/features/environments/components/move-services-select";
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
import { failureTitle } from "@/common/lib/graphql-error";
import { shownName } from "@/common/lib/utils/shown-name";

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
 * does not close it, and one toast says what moved. A validation refusal keeps
 * the whole selection available with one message.
 */
export function MoveServicesDialog({
  open,
  onOpenChange,
  ...props
}: MoveServicesDialogProps) {
  const searchRef = useRef<HTMLInputElement>(null);
  const [moving, setMoving] = useState<readonly MoveCandidate[] | null>(null);
  const [listOpen, setListOpen] = useState(false);
  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        // Closing mid-move would lose the reasons of what is refused.
        if (moving === null) {
          if (!next) setListOpen(false);
          onOpenChange(next);
        }
      }}
    >
      <DialogContent
        // One column no wider than the modal, so a long name truncates in it.
        className="grid-cols-[minmax(0,1fr)] sm:max-w-xl"
        onInteractOutside={(event) => event.preventDefault()}
        onEscapeKeyDown={(event) => {
          // First Escape closes only the open Services list; a second closes
          // the modal (Render parity, w1/m685).
          if (listOpen) {
            event.preventDefault();
            setListOpen(false);
          }
        }}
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
          listOpen={listOpen}
          setListOpen={setListOpen}
          onClose={() => {
            setListOpen(false);
            onOpenChange(false);
          }}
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
  listOpen,
  setListOpen,
  onClose,
}: Omit<MoveServicesDialogProps, "open" | "onOpenChange"> & {
  searchRef: RefObject<HTMLInputElement | null>;
  /** The resources being moved, or null. */
  moving: readonly MoveCandidate[] | null;
  setMoving: (moving: readonly MoveCandidate[] | null) => void;
  listOpen: boolean;
  setListOpen: (open: boolean) => void;
  onClose: () => void;
}) {
  useEffect(() => () => setListOpen(false), [setListOpen]);
  const { t } = useTranslations();
  const labelId = useId();
  const errorId = useId();
  const move = useMoveServices();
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

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (moving || chosen.length === 0) return;
    setListOpen(false);
    setMoving(chosen);
    setFailure(null);
    setRefused(new Map());
    let done = false;
    try {
      const outcome = await move(environment.id, chosen);
      setChosenKeys([...outcome.refused.keys()]);
      setRefused(outcome.refused);
      setFailure(outcome.failure ?? null);
      if (outcome.moved.length > 0 && !outcome.failure) {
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
          open={listOpen}
          onOpenChange={setListOpen}
          candidates={candidates}
          selected={selected}
          refused={refusedKeys}
          loading={placement === null || unread.pending.some(isMovable)}
          describedBy={failed ? errorId : undefined}
          onChange={(next) => {
            if (failure !== null) setRefused(new Map());
            setFailure(null);
            setChosenKeys(next.map(({ key }) => key));
          }}
        />
      </fieldset>

      {placementFailed || listsFailed ? (
        <ReadUnavailable
          message={t("environments.moveServicesUnavailable")}
          onRetry={() => {
            if (placementFailed) void retry();
            if (listsFailed) unread.onRetry();
          }}
          retrying={retrying || unread.retrying}
        />
      ) : null}

      {failed ? (
        <Alert variant="destructive" id={errorId}>
          <AlertTitle>
            {failureTitle(
              t("environments.moveErrorTitle"),
              failure ?? refused.get(refusals[0]?.key) ?? "",
            )}
          </AlertTitle>
          <AlertDescription>
            {failure !== null ? (
              <p>{t("environments.moveError", { message: failure })}</p>
            ) : (
              refusals.map(({ key, row }) => (
                <p key={key} className="break-words">
                  {t("environments.moveRefused", {
                    name: shownName(row.name, row.id),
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
  );
}

/** Env groups move from their own pages, so the modal never needs their list. */
const isMovable = (family: ProjectResourceFamily) => family !== "envgroups";
