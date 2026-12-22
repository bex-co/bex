import { useCallback, useState, type FormEvent, type ReactNode } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useApolloClient } from "@apollo/client/react";
import { ChevronDown, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/common/components/ui/button";
import { Checkbox } from "@/common/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { Label } from "@/common/components/ui/label";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import {
  BuildSourceBuildsDocument,
  ServiceAutoDeployDocument,
} from "@/graphql/definitions";
import {
  BUILD_AND_DEPLOY_DIALOG_CLASS,
  BuildAndDeployStep,
} from "@/features/build-sources/components/rebuild-and-deploy-dialog";
import {
  useRebuildAndDeploy,
  type DeployAttempt,
  type RebuildAndDeployState,
} from "@/features/build-sources/hooks/use-rebuild-and-deploy";
import { deploysStartedMessage } from "@/features/build-sources/lib/linked-services";
import type { BuildSourceView } from "@/features/build-sources/types";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { DeployCommitPicker } from "@/features/services/components/deploy-commit-picker";
import {
  useCommitPicker,
  type CommitPicker,
} from "@/features/services/hooks/use-commit-picker";

/** The two Manual Build entries that open a dialog. */
export type ManualBuildKind = "commit" | "clearCache";

/**
 * Render's Manual Build menu on a git Build Source (w2/m862, its entry
 * chunk's `Gce`): Build latest commit starts a build at once; Build a specific
 * commit and Clear build cache & build open a dialog whose last step picks the
 * linked services the build deploys to. Render offers Build a specific commit
 * while the source names a branch, which a bex git source always does: an
 * unnamed one builds `main`.
 */
export function ManualBuildMenu({
  buildSource,
  gate,
  buildLatest,
  building,
}: {
  buildSource: BuildSourceView;
  /** Whether the member may build, and why not (`useTriggerBuildGate`). */
  gate: { allowed: boolean; reason: ReactNode };
  buildLatest: () => void;
  /** Build latest commit is in flight. */
  building: boolean;
}) {
  const { t } = useTranslations();
  const [dialog, setDialog] = useState<ManualBuildKind | null>(null);
  return (
    <>
      <DropdownMenu>
        <PermissionTooltip reason={gate.reason}>
          {/* Radix opens the menu on pointerdown and reads the trigger's own
              disabled prop, so it is set here and reaches the button. */}
          <DropdownMenuTrigger asChild disabled={building || !gate.allowed}>
            <Button size="sm">
              {building ? (
                <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              ) : null}
              {t("buildSources.manualBuild")}
              <ChevronDown className="size-3.5" aria-hidden="true" />
            </Button>
          </DropdownMenuTrigger>
        </PermissionTooltip>
        <DropdownMenuContent align="end" className="whitespace-nowrap">
          <DropdownMenuItem onSelect={buildLatest}>
            {t("buildSources.buildLatestCommit")}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => setDialog("commit")}>
            {t("buildSources.buildSpecificCommit")}
          </DropdownMenuItem>
          <DropdownMenuItem onSelect={() => setDialog("clearCache")}>
            {t("buildSources.clearCacheAndBuild")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      {gate.allowed && dialog ? (
        <ManualBuildDialog
          kind={dialog}
          buildSource={buildSource}
          branch={buildSource.git?.branch || "main"}
          onClose={() => setDialog(null)}
        />
      ) : null}
    </>
  );
}

/**
 * Render's Build a specific commit and Clear build cache & build dialogs
 * (its `Hce`): for a commit, the picker and "Clear build cache", then Next to
 * the linked services; for a cleared cache, the linked services at once. The
 * build starts with or without services chosen, and opens once it starts.
 * Both steps keep one width. Mount it only while open: its reads, picker and
 * results last as long as the dialog.
 */
export function ManualBuildDialog({
  kind,
  buildSource,
  branch,
  onClose,
}: {
  kind: ManualBuildKind;
  buildSource: BuildSourceView;
  branch: string;
  onClose: () => void;
}) {
  const client = useApolloClient();
  const afterAttempt = useCallback(
    async ({ buildId, results }: DeployAttempt) => {
      if (buildId === null) return;
      const reads: Promise<unknown>[] = [
        client.refetchQueries({ include: [BuildSourceBuildsDocument] }),
      ];
      // A commit behind the branch head turns auto-deploy off on each service
      // the build deploys (w41/m2): read theirs again, so their Settings and
      // header banner show it without a reload.
      if (kind === "commit") {
        for (const id of Object.keys(results)) {
          reads.push(
            client.query({
              query: ServiceAutoDeployDocument,
              variables: { id },
              fetchPolicy: "network-only",
            }),
          );
        }
      }
      await Promise.all(reads);
    },
    [client, kind],
  );
  const deployState = useRebuildAndDeploy(buildSource.id, afterAttempt);
  const dismiss = () => {
    if (!deployState.running) onClose();
  };

  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) dismiss();
      }}
    >
      <DialogContent className={BUILD_AND_DEPLOY_DIALOG_CLASS}>
        {kind === "commit" ? (
          <BuildCommitFlow
            buildSource={buildSource}
            branch={branch}
            deployState={deployState}
            onDismiss={dismiss}
            onClose={onClose}
          />
        ) : (
          <ServicesStep
            step={{ kind: "clearCache" }}
            buildSource={buildSource}
            deployState={deployState}
            onDismiss={dismiss}
            onClose={onClose}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

interface FlowProps {
  buildSource: BuildSourceView;
  deployState: RebuildAndDeployState;
  /** Close, unless a build is starting. */
  onDismiss: () => void;
  /** Close after the build started. */
  onClose: () => void;
}

/** The commit chosen in the first step. */
type ChosenCommit = NonNullable<CommitPicker["chosen"]>;

/**
 * Build a specific commit's two steps. The picker lives here, so Back finds
 * the search and the choice as they were.
 */
function BuildCommitFlow({ branch, ...props }: FlowProps & { branch: string }) {
  const { t } = useTranslations();
  const picker = useCommitPicker({
    source: { kind: "buildSource", id: props.buildSource.id },
    branch,
  });
  const [clearCache, setClearCache] = useState(false);
  const [chosen, setChosen] = useState<ChosenCommit | null>(null);

  if (chosen) {
    return (
      <ServicesStep
        {...props}
        step={{
          kind: "commit",
          commit: chosen,
          clearCache,
          onBack: () => setChosen(null),
        }}
      />
    );
  }

  function next(event: FormEvent) {
    event.preventDefault();
    if (picker.chosen) setChosen(picker.chosen);
  }

  return (
    <form onSubmit={next} className="grid min-w-0 gap-4">
      <DialogHeader>
        <DialogTitle>{t("buildSources.buildSpecificCommit")}</DialogTitle>
        <DialogDescription>
          {t("buildSources.buildCommitDescription")}
        </DialogDescription>
      </DialogHeader>
      <DeployCommitPicker picker={picker} />
      <div className="flex items-center gap-2">
        <Checkbox
          id="build-commit-clear-cache"
          checked={clearCache}
          onCheckedChange={(checked) => setClearCache(checked === true)}
        />
        <Label htmlFor="build-commit-clear-cache" className="font-normal">
          {t("buildSources.buildCommitClearCache")}
        </Label>
      </div>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={props.onDismiss}>
          {t("common.close")}
        </Button>
        <Button type="submit" disabled={!picker.chosen}>
          {t("buildSources.buildNext")}
        </Button>
      </DialogFooter>
    </form>
  );
}

/** What the services step builds: the chosen commit, or the branch head
 *  without the cache. */
type ServicesStepKind =
  | {
      kind: "commit";
      commit: ChosenCommit;
      clearCache: boolean;
      onBack: () => void;
    }
  | { kind: "clearCache" };

/** The linked services step both dialogs end on (Render's `fD`). */
function ServicesStep({
  step,
  buildSource,
  deployState,
  onDismiss,
  onClose,
}: FlowProps & { step: ServicesStepKind }) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const isCommit = step.kind === "commit";
  return (
    <BuildAndDeployStep
      buildSourceId={buildSource.id}
      buildSourceName={buildSource.name}
      ownerId={buildSource.ownerId || null}
      title={t(
        isCommit
          ? "buildSources.buildSpecificCommit"
          : "buildSources.clearCacheAndBuild",
      )}
      description={(name) =>
        step.kind === "commit"
          ? withNodes(
              {
                commit: (
                  <code className="rounded bg-muted px-1 font-mono text-xs">
                    {step.commit.shortId}
                  </code>
                ),
                name,
              },
              (values) =>
                t("buildSources.buildCommitServicesDescription", values),
            )
          : withNodes({ name }, (values) =>
              t("buildSources.clearCacheServicesDescription", values),
            )
      }
      defaultSelectedIds={() => []}
      allowBuildOnly
      submitLabel={(count) =>
        count > 0
          ? t("buildSources.buildAndDeploySubmit", { count })
          : t(
              isCommit
                ? "buildSources.buildCommitSubmit"
                : "buildSources.buildSubmit",
            )
      }
      build={
        step.kind === "commit"
          ? { clearCache: step.clearCache, commitId: step.commit.id }
          : { clearCache: true }
      }
      deployState={deployState}
      onBack={step.kind === "commit" ? step.onBack : undefined}
      onDismiss={onDismiss}
      onStarted={(results, buildId) => {
        onClose();
        // Render toasts only when a deploy queued: the build's page already
        // shows the ones that started.
        if (Object.values(results).some(({ status }) => status === "queued")) {
          toast.info(deploysStartedMessage(t, results));
        }
        if (buildId) {
          void navigate({
            to: "/build-sources/$buildSourceId/builds/$buildId",
            params: { buildSourceId: buildSource.id, buildId },
          });
        }
      }}
    />
  );
}
