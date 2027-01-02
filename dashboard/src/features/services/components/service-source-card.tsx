import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { Loader2, TriangleAlert } from "lucide-react";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { CopyButton } from "@/common/components/copy-button";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardAction,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Combobox, type ComboboxOption } from "@/common/components/ui/combobox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  CREATE_INPUT_CLASS,
  CREATE_SELECT_CLASS,
} from "@/common/components/create-form";
import { CREATE_COMMAND_CLASS } from "@/common/components/create-text-field";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { isValidGitUrl, parseGitHubPage } from "@/common/lib/utils/git-url";
import { cn } from "@/common/lib/utils/utils";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { ShellCommandTextarea } from "@/common/components/shell-command-textarea";
import { isValidDockerImageRef } from "@/common/lib/utils/docker-image";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useRegistryCredential } from "@/features/registry-credentials/hooks/use-registry-credential";
import {
  ServiceSourcePicker,
  type SourceTab,
} from "@/features/services/components/service-source-picker";
import {
  buildSourceDisplayLabel,
  defaultStartCommand,
  useBuildSource,
  useBuildSources,
  type BuildSourceOption,
} from "@/features/services/hooks/use-build-sources";
import { useLinkBuildSource } from "@/features/services/hooks/use-link-build-source";
import { useRepoBranches } from "@/features/services/hooks/use-repo-branches";
import {
  useRepoRefusal,
  type RefusedRepo,
} from "@/features/services/hooks/use-repo-refusal";
import { useBranchCheck } from "@/features/git/hooks/use-branch-check";
import type { RepoView } from "@/features/services/hooks/use-repos";
import { useSetImage } from "@/features/services/hooks/use-set-image";
import {
  useImageCheck,
  type ImageCheckStatus,
} from "@/features/services/hooks/use-image-check";
import { useSetRepo } from "@/features/services/hooks/use-set-repo";
import { commandText } from "@/features/services/lib/command-text";
import {
  isImageSettingsSource,
  settingsSourceDescription,
  settingsSourceTitleKey,
} from "@/features/services/lib/settings-source";
import { publishDirectoryError } from "@/features/services/lib/publish-directory";
import {
  formatRepoLabel,
  repoSlug,
  sameRepo,
} from "@/features/services/lib/repo";
import {
  isNativeRuntime,
  RUNTIME_COMMANDS,
  RUNTIME_DEFS,
  type GitRuntime,
} from "@/features/services/lib/runtime";
import { useServiceBase } from "@/features/services/lib/service-base";
import {
  isCronType,
  isDockerBuild,
  isStaticSiteType,
} from "@/features/services/lib/service-type";

// 44 px on a phone, where the two share the row.
const FOOTER_BUTTON_CLASS = cn(CREATE_INPUT_CLASS, "max-sm:flex-1");
// Disabled, the primary action turns neutral: the default half-strength green
// still read as a button to press, most of all on the dark surface.
const FOOTER_PRIMARY_CLASS = cn(
  FOOTER_BUTTON_CLASS,
  "disabled:bg-muted disabled:text-muted-foreground disabled:opacity-100",
);

// The body's lower edge while fields run on below it: a native runtime's two
// command fields can, on a short screen, once the repository list is at its
// minimum. The page's section bar fades its clipped edge the same way.
const BODY_MORE_BELOW_CLASS =
  "[mask-image:linear-gradient(to_bottom,#000_calc(100%_-_2rem),transparent)]";

const DEFAULT_BUILD_COMMANDS = new Set(
  Object.values(RUNTIME_COMMANDS).map((c) => c.build),
);
const DEFAULT_START_COMMANDS = new Set(
  Object.values(RUNTIME_COMMANDS).map((c) => c.start),
);

function resolveSavedRuntime(
  runtime: string | null | undefined,
  builder: string | null | undefined,
  repo: string | null,
): GitRuntime | null {
  const known = RUNTIME_DEFS.find((d) => d.id === runtime)?.id;
  if (known) return known;
  if (repo && isDockerBuild({ runtime, builder })) return "docker";
  return null;
}

export interface ServiceSourceCardProps {
  serviceId: string;
  /** The service type (`web_service`, `static_site`, `cron_job`, etc.). */
  serviceType?: string | null;
  repo: string | null;
  branch: string | null;
  imagePath: string | null;
  registryCredentialId: string | null;
  /** The build source this service builds from (w2/m254), else null. */
  buildSourceId: string | null;
  /** The service's start command (or cron command), prefilled for native builds. */
  startCommand: string | null;
  /** The service's configured runtime (docker or a native runtime), else null. */
  runtime?: string | null;
  /** Legacy build strategy fallback when runtime is unset. */
  builder?: string | null;
  buildCommand?: string | null;
  /** Static site publish directory (spec.publishPath). */
  publishPath?: string | null;
  /** Repository subdirectory used to validate static-site Publish Directory. */
  rootDir?: string | null;
  /**
   * bex's GitHub app connected the repository and can no longer read it, so
   * no push reaches bex (w10/m490): the card says so and what to do.
   */
  repoAccessLost?: boolean;
  /**
   * How a push to the repository reaches bex. `github_app` means the
   * workspace's GitHub connection grants the repository, so Update Source
   * opens on the GitHub tab with it selected; any other repository is a URL,
   * on the Public Git URL tab.
   */
  pushDeliveryMethod?: string | null;
}

/** Whether the viewer may change the source, and the reason when not. */
function useSourceEditGate() {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const reasonKey = capabilities.reasonKey("can_create");
  return {
    canCreate: capabilities.canCreate,
    reason: reasonKey ? t(reasonKey) : undefined,
  };
}

/**
 * bex's GitHub app connected the repository and can no longer read it, so no
 * push reaches bex (w10/m490).
 */
function RepoAccessLostAlert({ className }: { className?: string }) {
  const { t } = useTranslations();
  return (
    <Alert className={className} data-testid="source-repo-access-lost">
      <TriangleAlert />
      <AlertTitle>{t("services.sourceRepoAccessLostTitle")}</AlertTitle>
      <AlertDescription>
        <p>{t("services.sourceRepoAccessLostBody")}</p>
      </AlertDescription>
    </Alert>
  );
}

/**
 * Render-style Settings → Source card (w5/m76, w4/m593). Settings draws it as
 * the Image section of an image-backed service and the Build section of one
 * linked to a build source; a repository-backed service's Source and Branch
 * open its Build card instead (ServiceSourceRows, w3-routine/241). Edit opens
 * the Update Source dialog to reconfirm build settings, deploy immediately,
 * and navigate to the new deploy.
 */
export function ServiceSourceCard(props: ServiceSourceCardProps) {
  const { t } = useTranslations();
  const serviceType = props.serviceType ?? "";
  const image = isImageSettingsSource(props, serviceType);
  const { source: linked, loading: linkedLoading } = useBuildSource(
    props.buildSourceId,
  );
  const { canCreate, reason } = useSourceEditGate();

  return (
    <Card>
      <CardHeader>
        <div className="space-y-1.5">
          <CardTitle>{t(settingsSourceTitleKey(image))}</CardTitle>
          <CardDescription>
            {settingsSourceDescription(image, serviceType, t)}
          </CardDescription>
        </div>
        {/* The card's action, top right like every other card's: as a bare
            grid item the button stretched across the card above the
            values it edits. */}
        <CardAction>
          <SourceEditDialog {...props} disabled={!canCreate} />
        </CardAction>
      </CardHeader>
      <CardContent>
        <dl className={cn("grid gap-4 text-sm", !image && "sm:grid-cols-2")}>
          <div className="space-y-1">
            <dt className="text-muted-foreground">
              {t(
                props.buildSourceId
                  ? "services.sourceBuildSourceLabel"
                  : "services.buildDeploySourceLabel",
              )}
            </dt>
            <dd className="break-all font-mono font-medium">
              {props.buildSourceId ? (
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    {linkedLoading && !linked ? (
                      <Skeleton className="inline-block h-4 w-32 align-middle" />
                    ) : (
                      <Link
                        to="/build-sources/$buildSourceId"
                        params={{ buildSourceId: props.buildSourceId }}
                        className="text-primary hover:underline"
                      >
                        {linked?.name ?? props.buildSourceId}
                      </Link>
                    )}
                    {linked ? (
                      <Badge
                        variant="outline"
                        className="font-sans text-xs font-normal"
                      >
                        {t(
                          linked.kind === "git"
                            ? "services.buildSourceKindGit"
                            : "services.buildSourceKindImage",
                        )}
                      </Badge>
                    ) : null}
                  </div>
                  <div className="flex items-center gap-1 text-xs font-normal text-muted-foreground">
                    <span className="break-all">{props.buildSourceId}</span>
                    <CopyButton
                      value={props.buildSourceId}
                      label={t("common.copyField", {
                        field: t("services.sourceBuildSourceIdLabel"),
                      })}
                      successText={t("services.sourceBuildSourceIdCopied")}
                      errorText={t("services.sourceBuildSourceIdCopyFailed")}
                    />
                  </div>
                </div>
              ) : props.repo ? (
                formatRepoLabel(props.repo)
              ) : (
                props.imagePath || t("services.sourceMissing")
              )}
            </dd>
          </div>
          {props.buildSourceId && (linked?.source || linkedLoading) && (
            <div className="space-y-1">
              <dt className="text-muted-foreground">
                {t("services.sourceBuildSourceBuildsFrom")}
              </dt>
              <dd className="break-all font-mono font-medium">
                {linked?.source ? (
                  buildSourceDisplayLabel(linked)
                ) : (
                  <Skeleton className="inline-block h-4 w-32 align-middle" />
                )}
              </dd>
            </div>
          )}
          {props.repo && (
            <div className="space-y-1">
              <dt className="text-muted-foreground">
                {t("services.buildDeployBranchLabel")}
              </dt>
              <dd className="break-all font-mono font-medium">
                {props.branch || "main"}
              </dd>
            </div>
          )}
          {image && (
            <div className="space-y-1">
              <dt className="text-muted-foreground">
                {t("services.sourceCredentialLabel")}
              </dt>
              <dd className="min-w-0 font-medium">
                {props.registryCredentialId ? (
                  <ImageCredentialName id={props.registryCredentialId} />
                ) : (
                  t("services.sourceNoCredentials")
                )}
              </dd>
            </div>
          )}
        </dl>
        {props.repo && props.repoAccessLost && (
          <RepoAccessLostAlert className="mt-4" />
        )}
        {reason && (
          <p className="mt-4 text-sm text-muted-foreground">{reason}</p>
        )}
      </CardContent>
    </Card>
  );
}

/**
 * A repository-backed service's Source and Branch rows, the first rows of its
 * Build card: Render's Build section opens with Source ("The build source for
 * your <type>", the repository with Edit), then Branch (w3-routine/241). The
 * Source row keeps the `source` anchor earlier links name.
 */
export function ServiceSourceRows(props: ServiceSourceCardProps) {
  const { t } = useTranslations();
  const { canCreate, reason } = useSourceEditGate();

  return (
    <>
      <div
        id="source"
        className={cn("space-y-2", SECTION_NAVIGATION_TARGET_CLASS)}
        data-slot="source-row"
      >
        <div>
          <div className="text-sm font-medium">
            {t("services.buildDeploySourceLabel")}
          </div>
          <div className="mt-1 text-sm text-muted-foreground">
            {settingsSourceDescription(false, props.serviceType ?? "", t)}
          </div>
        </div>
        <div className="flex items-center gap-2">
          <span className="min-w-0 flex-1 break-all font-mono text-sm font-medium">
            {props.repo ? formatRepoLabel(props.repo) : null}
          </span>
          <SourceEditDialog {...props} disabled={!canCreate} />
        </div>
        {reason && <p className="text-sm text-muted-foreground">{reason}</p>}
        {props.repoAccessLost && <RepoAccessLostAlert />}
      </div>
      <div className="space-y-2" data-slot="branch-row">
        <div className="text-sm font-medium">
          {t("services.buildDeployBranchLabel")}
        </div>
        <div className="break-all font-mono text-sm font-medium">
          {props.branch || "main"}
        </div>
      </div>
    </>
  );
}

function ImageCredentialName({ id }: { id: string }) {
  const { credential, loading } = useRegistryCredential(id);
  if (!credential && loading) {
    return <Skeleton className="inline-block h-4 w-32 align-middle" />;
  }
  const name = credential?.name || id;
  return (
    <span className="block truncate" title={name}>
      {name}
    </span>
  );
}

type SourceEditDialogProps = ServiceSourceCardProps & { disabled: boolean };

/**
 * Where Update Source opens, from the service's saved source: its tab, the
 * Public Git URL field, and the runtime.
 */
function sourceEditOpening({
  serviceType,
  repo,
  buildSourceId,
  runtime,
  builder,
  pushDeliveryMethod,
}: ServiceSourceCardProps) {
  const staticSite = isStaticSiteType(serviceType ?? "");
  // The service's repository when the workspace's GitHub connection grants it:
  // a repository to pick on the GitHub tab, not a URL to paste, a private one
  // least of all.
  const connectedRepo =
    !buildSourceId && repo && pushDeliveryMethod === "github_app" ? repo : null;
  const initialTab: SourceTab = staticSite
    ? connectedRepo
      ? "github"
      : "git"
    : buildSourceId
      ? "build-source"
      : connectedRepo
        ? "github"
        : repo
          ? "git"
          : "image";
  const initialGitUrl = connectedRepo ? "" : (repo ?? "");
  const savedRuntime = staticSite
    ? null
    : resolveSavedRuntime(runtime, builder, repo);
  const defaultRuntime: GitRuntime =
    savedRuntime ?? (builder === "native" ? "node" : "docker");
  return {
    staticSite,
    connectedRepo,
    initialTab,
    initialGitUrl,
    savedRuntime,
    defaultRuntime,
  };
}

type SourceEditOpening = ReturnType<typeof sourceEditOpening>;

/**
 * The Update Source draft: each field's value, and whether the last save's
 * refusal shows. Opening the dialog resets it to the service's saved source.
 */
function useSourceDraft(
  saved: ServiceSourceCardProps,
  { initialTab, initialGitUrl, defaultRuntime }: SourceEditOpening,
) {
  const [showError, setShowError] = useState(false);
  const [tab, setTab] = useState<SourceTab>(initialTab);
  const [sourceId, setSourceId] = useState(saved.buildSourceId ?? "");
  const [selectedRuntime, setSelectedRuntime] =
    useState<GitRuntime>(defaultRuntime);
  const [startCommand, setStartCommand] = useState(saved.startCommand ?? "");
  const [buildCommand, setBuildCommand] = useState(saved.buildCommand ?? "");
  const [publishPath, setPublishPath] = useState(saved.publishPath ?? "");
  const [publishTouched, setPublishTouched] = useState(false);
  const [selectedRepo, setSelectedRepo] = useState<RepoView | null>(null);
  const [gitUrl, setGitUrl] = useState(initialGitUrl);
  const [branch, setBranch] = useState(saved.branch ?? "main");
  const [image, setImageValue] = useState(saved.imagePath ?? "");
  const [credentialId, setCredentialId] = useState(
    saved.registryCredentialId ?? "",
  );

  function reset() {
    setTab(initialTab);
    setSourceId(saved.buildSourceId ?? "");
    setSelectedRuntime(defaultRuntime);
    setStartCommand(saved.startCommand ?? "");
    setBuildCommand(saved.buildCommand ?? "");
    setPublishPath(saved.publishPath ?? "");
    setPublishTouched(false);
    setSelectedRepo(null);
    setGitUrl(initialGitUrl);
    setBranch(saved.branch || "main");
    setImageValue(saved.imagePath ?? "");
    setCredentialId(saved.registryCredentialId ?? "");
    setShowError(false);
  }

  return {
    showError,
    setShowError,
    tab,
    setTab,
    sourceId,
    setSourceId,
    selectedRuntime,
    setSelectedRuntime,
    startCommand,
    setStartCommand,
    buildCommand,
    setBuildCommand,
    publishPath,
    setPublishPath,
    publishTouched,
    setPublishTouched,
    selectedRepo,
    setSelectedRepo,
    gitUrl,
    setGitUrl,
    branch,
    setBranch,
    image,
    setImageValue,
    credentialId,
    setCredentialId,
    reset,
  };
}

type SourceDraft = ReturnType<typeof useSourceDraft>;

/** Whether a repository picked on the GitHub tab is the service's own. */
function isServiceRepo(picked: RepoView, repo: string | null) {
  return Boolean(repo && sameRepo(picked.htmlUrl, repo));
}

/**
 * The repository a Git tab would save, and whether it is one: the GitHub
 * tab's pick, or the Public Git URL tab's typed URL.
 */
function draftRepository(
  { tab, selectedRepo, gitUrl, selectedRuntime }: SourceDraft,
  { staticSite, connectedRepo }: SourceEditOpening,
  repo: string | null,
) {
  // The GitHub tab's repository: the one picked, else the service's own. The
  // service's own keeps the URL it already stores, which may end in ".git"
  // where GitHub's page URL does not, so picking it again changes nothing.
  const githubRepo = selectedRepo
    ? isServiceRepo(selectedRepo, repo)
      ? (repo ?? "")
      : selectedRepo.htmlUrl
    : (connectedRepo ?? "");
  const sourceRepo = tab === "github" ? githubRepo : gitUrl;
  const gitTab = tab === "github" || tab === "git";
  const nativeGit = gitTab && !staticSite && isNativeRuntime(selectedRuntime);
  const repoValid =
    tab === "github"
      ? githubRepo !== ""
      : isValidGitUrl(gitUrl) && !parseGitHubPage(gitUrl)?.file;
  return { sourceRepo, gitTab, nativeGit, repoValid };
}

/**
 * The branch Render looks up before Update Source saves it (w2/m863): one
 * that changes here, unless it is the picked repository's default. Null when
 * there is none to look up.
 */
function branchLookupTarget({
  gitTab,
  repoValid,
  repo,
  sourceRepo,
  savedBranch,
  currentBranch,
  selectedRepo,
}: {
  gitTab: boolean;
  repoValid: boolean;
  repo: string | null;
  sourceRepo: string;
  savedBranch: string;
  currentBranch: string | null;
  selectedRepo: RepoView | null;
}) {
  return gitTab &&
    repoValid &&
    (!repo ||
      sourceRepo.trim() !== repo.trim() ||
      savedBranch !== (currentBranch?.trim() || "main")) &&
    savedBranch !== selectedRepo?.defaultBranch
    ? { repo: sourceRepo.trim(), branch: savedBranch }
    : null;
}

/**
 * A static site's Publish Directory: the message under the field, and whether
 * it can be saved. Any other type has none.
 */
function publishDirectoryCheck(
  { publishPath, publishTouched }: SourceDraft,
  staticSite: boolean,
  rootDir: string | null | undefined,
): { errorKey: Parameters<Translate>[0] | null; valid: boolean } {
  if (!staticSite) return { errorKey: null, valid: true };
  if (publishPath.trim() === "") {
    return {
      errorKey: publishTouched
        ? "services.sourcePublishDirectoryRequired"
        : null,
      valid: false,
    };
  }
  const errorKey = publishDirectoryError(publishPath, {
    rootDir,
    repoBacked: true,
  });
  return { errorKey, valid: errorKey === null };
}

/** Whether the open tab's fields are complete and well formed. */
function sourceDraftValid(
  { tab, startCommand, buildCommand, image }: SourceDraft,
  {
    selectedSource,
    needsStart,
    imageStatus,
    repoValid,
    publishPathValid,
    nativeGit,
    branchHeld,
  }: {
    selectedSource: BuildSourceOption | undefined;
    needsStart: boolean;
    imageStatus: ImageCheckStatus;
    repoValid: boolean;
    publishPathValid: boolean;
    nativeGit: boolean;
    branchHeld: boolean;
  },
) {
  // Render's Update Source requires both for a native Git source (its
  // dashboard bundle read 2026-12-04, w6/m782), though its API and bex-api
  // take an empty build command.
  const nativeCommandsValid =
    !nativeGit || (buildCommand.trim() !== "" && startCommand.trim() !== "");

  return tab === "build-source"
    ? selectedSource !== undefined &&
        (!needsStart || startCommand.trim() !== "")
    : tab === "image"
      ? isValidDockerImageRef(image) && imageStatus === "deployable"
      : repoValid && publishPathValid && nativeCommandsValid && !branchHeld;
}

/**
 * Whether the draft changes what the service is saved with.
 *
 * An image-backed service's repo arrives as "" (bex-api), not null, so
 * source kind is repo presence — as the tab and the card already decide it
 * (w4/275). Build-setting confirmation changes also mark the form dirty so
 * reconfirming with a new runtime, command, or publish directory deploys.
 */
function sourceDraftDirty(
  {
    tab,
    sourceId,
    startCommand,
    buildCommand,
    publishPath,
    branch,
    image,
    credentialId,
    selectedRuntime,
  }: SourceDraft,
  {
    repo,
    branch: currentBranch,
    imagePath,
    registryCredentialId,
    buildSourceId,
    startCommand: currentStartCommand,
    buildCommand: currentBuildCommand,
    publishPath: currentPublishPath,
  }: ServiceSourceCardProps,
  {
    staticSite,
    savedRuntime,
    needsStart,
    sourceRepo,
  }: {
    staticSite: boolean;
    savedRuntime: GitRuntime | null;
    needsStart: boolean;
    sourceRepo: string;
  },
) {
  return tab === "build-source"
    ? sourceId !== (buildSourceId ?? "") ||
        (needsStart &&
          commandText(startCommand) !== commandText(currentStartCommand ?? ""))
    : tab === "image"
      ? Boolean(repo) ||
        Boolean(buildSourceId) ||
        image.trim() !== (imagePath ?? "").trim() ||
        (credentialId.trim() || null) !== (registryCredentialId?.trim() || null)
      : !repo ||
        sourceRepo.trim() !== repo.trim() ||
        (branch.trim() || "main") !== (currentBranch?.trim() || "main") ||
        (staticSite
          ? commandText(buildCommand) !==
              commandText(currentBuildCommand ?? "") ||
            publishPath.trim() !== (currentPublishPath ?? "").trim()
          : selectedRuntime !== savedRuntime ||
            (isNativeRuntime(selectedRuntime) &&
              (commandText(buildCommand) !==
                commandText(currentBuildCommand ?? "") ||
                commandText(startCommand) !==
                  commandText(currentStartCommand ?? ""))));
}

/**
 * Why the primary action is disabled, else null. A malformed URL, publish
 * directory, or image also has its own message under the field; the footer
 * still says the form is not ready.
 */
function sourceEditIdleReason(
  t: Translate,
  { tab, gitUrl, image }: SourceDraft,
  {
    repoValid,
    imageStatus,
    selectedSource,
    sources,
    sourcesLoading,
    valid,
    dirty,
  }: {
    repoValid: boolean;
    imageStatus: ImageCheckStatus;
    selectedSource: BuildSourceOption | undefined;
    sources: BuildSourceOption[];
    sourcesLoading: boolean;
    valid: boolean;
    dirty: boolean;
  },
) {
  return tab === "github" && !repoValid
    ? t("services.sourceSelectRepo")
    : tab === "git" && gitUrl.trim() === ""
      ? t("services.sourceEnterRepoUrl")
      : tab === "image" && image.trim() === ""
        ? t("services.sourceEnterImage")
        : tab === "image" && imageStatus === "checking"
          ? t("services.sourceCheckingImage")
          : tab === "build-source" && selectedSource === undefined
            ? sourcesLoading
              ? null
              : t(
                  sources.length > 0
                    ? "services.sourceSelectBuildSource"
                    : "services.sourceNoBuildSources",
                )
            : !valid
              ? t("services.sourceFixField")
              : !dirty
                ? t(
                    tab === "image"
                      ? "services.sourceNoChangesConnect"
                      : "services.sourceNoChangesDeploy",
                  )
                : null;
}

/**
 * What submitting will deploy. The choice is otherwise a check mark on one
 * row of a list that scrolls and filters: out of sight, nothing named it.
 * A GitHub tab's repository reads "owner/name": the tab names the forge. A
 * typed URL keeps its host in view (formatRepoLabel).
 */
function pendingSourceLabel(
  { tab, image, branch }: SourceDraft,
  sourceRepo: string,
  selectedSource: BuildSourceOption | undefined,
) {
  const pendingRepo =
    tab === "github"
      ? (repoSlug(sourceRepo) ?? sourceRepo)
      : formatRepoLabel(sourceRepo.trim());
  return tab === "build-source"
    ? (selectedSource?.name ?? "")
    : tab === "image"
      ? image.trim()
      : `${pendingRepo} · ${branch.trim() || "main"}`;
}

/**
 * Each tab is a different height, and CSS cannot ease between two `auto`
 * heights: after a switch the dialog's height is animated from what it was.
 * Read from a ResizeObserver, not an effect on `tab`: Radix mounts the new
 * panel one render after the tab changes, so an effect still measures the
 * old height. The body does not scroll meanwhile, or a scrollbar flashes
 * while a taller tab is still growing into its height.
 */
function useTabSwitchEasing() {
  const [dialog, setDialog] = useState<HTMLDivElement | null>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const tabSwitchedRef = useRef(false);
  useEffect(() => {
    if (!dialog) return;
    let height = dialog.offsetHeight;
    const observer = new ResizeObserver(() => {
      const from = height;
      height = dialog.offsetHeight;
      if (!tabSwitchedRef.current || from === height) return;
      tabSwitchedRef.current = false;
      if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
      const timing = { duration: 200, easing: "ease-out" };
      dialog.animate(
        [{ height: `${from}px` }, { height: `${height}px` }],
        timing,
      );
      bodyRef.current?.animate(
        [{ overflowY: "hidden" }, { overflowY: "hidden" }],
        timing,
      );
    });
    observer.observe(dialog);
    return () => observer.disconnect();
  }, [dialog]);
  return { setDialog, bodyRef, tabSwitchedRef };
}

/**
 * Whether fields run on below the body's lower edge: the end of the fields
 * is out of the body's view. An observer, not a measure on render: the
 * fields change height without this component rendering (a tab's panel
 * mounts a render late, a branch list arrives), and so does the screen.
 */
function useMoreBelow() {
  const [bodyEnd, setBodyEnd] = useState<HTMLDivElement | null>(null);
  const [moreBelow, setMoreBelow] = useState(false);
  useEffect(() => {
    const body = bodyEnd?.parentElement;
    if (!bodyEnd || !body || typeof IntersectionObserver === "undefined") {
      return;
    }
    const observer = new IntersectionObserver(
      ([entry]) => setMoreBelow(entry !== undefined && !entry.isIntersecting),
      { root: body },
    );
    observer.observe(bodyEnd);
    return () => observer.disconnect();
  }, [bodyEnd]);
  return { setBodyEnd, moreBelow };
}

function SourceEditDialog(props: SourceEditDialogProps) {
  const {
    serviceId,
    serviceType,
    repo,
    branch: currentBranch,
    startCommand: currentStartCommand,
    buildCommand: currentBuildCommand,
    rootDir,
    disabled,
  } = props;
  const { t } = useTranslations();
  const navigate = useNavigate();
  const base = useServiceBase();
  const { setRepo, busy: repoBusy, lastError: repoError } = useSetRepo();
  const {
    linkBuildSource,
    busy: linkBusy,
    lastError: linkError,
  } = useLinkBuildSource();
  const { setImage, busy: imageBusy, lastError: imageError } = useSetImage();

  const cron = isCronType(serviceType ?? "");
  const commandLabelKey = cron
    ? "services.deployCommandLabel"
    : "services.startCommandLabel";
  const opening = sourceEditOpening(props);
  const { staticSite, connectedRepo, savedRuntime } = opening;

  // The value the server last refused; editing away from it clears the
  // under-field message (w4/406).
  const [refusedImage, setRefusedImage] = useState<string | null>(null);
  const [refusedRepo, setRefusedRepo] = useState<RefusedRepo | null>(null);
  const [open, setOpen] = useState(false);
  const draft = useSourceDraft(props, opening);
  const {
    showError,
    setShowError,
    tab,
    setTab,
    sourceId,
    setSourceId,
    selectedRuntime,
    setSelectedRuntime,
    startCommand,
    setStartCommand,
    buildCommand,
    setBuildCommand,
    publishPath,
    setPublishPath,
    setPublishTouched,
    selectedRepo,
    setSelectedRepo,
    gitUrl,
    setGitUrl,
    branch,
    setBranch,
    image,
    setImageValue,
    credentialId,
    setCredentialId,
  } = draft;

  const {
    sources,
    loading: sourcesLoading,
    error: sourcesError,
  } = useBuildSources(open && !staticSite);
  const selectedSource = sources.find((source) => source.id === sourceId);
  const needsStart = selectedSource?.nativeRuntime != null;
  // Render's Update Image checks the image from its registry as it opens and
  // as it is edited, and saves only a deployable one (w1/m673).
  const imageCheck = useImageCheck({
    image,
    credentialId,
    enabled: open && tab === "image",
  });

  const { sourceRepo, gitTab, nativeGit, repoValid } = draftRepository(
    draft,
    opening,
    repo,
  );

  const repoRefusal = useRepoRefusal({
    refusedRepo,
    repo: gitTab ? sourceRepo.trim() : null,
    errorId: "update-source-repo-error",
  });

  const { branches } = useRepoBranches(
    open && gitTab ? sourceRepo || null : null,
  );
  const branchOptions = useMemo(
    () => branches.map((value) => ({ value, label: value })),
    [branches],
  );

  const savedBranch = branch.trim() || "main";
  const branchTarget = branchLookupTarget({
    gitTab,
    repoValid,
    repo,
    sourceRepo,
    savedBranch,
    currentBranch,
    selectedRepo,
  });
  const branchCheck = useBranchCheck(branchTarget);
  const { setDialog, bodyRef, tabSwitchedRef } = useTabSwitchEasing();
  const { setBodyEnd, moreBelow } = useMoreBelow();

  const publishDirectory = publishDirectoryCheck(draft, staticSite, rootDir);
  const valid = sourceDraftValid(draft, {
    selectedSource,
    needsStart,
    imageStatus: imageCheck.status,
    repoValid,
    publishPathValid: publishDirectory.valid,
    nativeGit,
    branchHeld: branchCheck.held,
  });
  const dirty = sourceDraftDirty(draft, props, {
    staticSite,
    savedRuntime,
    needsStart,
    sourceRepo,
  });

  const busy = repoBusy || imageBusy || linkBusy || branchCheck.checking;
  const inlineError =
    !showError || tab === "image"
      ? null
      : tab === "build-source"
        ? linkError
        : repoError;
  const idleReason = sourceEditIdleReason(t, draft, {
    repoValid,
    imageStatus: imageCheck.status,
    selectedSource,
    sources,
    sourcesLoading,
    valid,
    dirty,
  });

  function changeOpen(next: boolean) {
    if (next) {
      draft.reset();
      branchCheck.reset();
      setRefusedRepo(null);
    }
    setOpen(next);
  }

  function selectRepo(next: RepoView) {
    setSelectedRepo(next);
    setShowError(false);
    // Another repository starts on its default branch; the service's own
    // keeps the branch the service deploys.
    setBranch(
      (isServiceRepo(next, repo) ? currentBranch : next.defaultBranch) ||
        "main",
    );
  }

  function selectSource(id: string) {
    setSourceId(id);
    setShowError(false);
    const next = sources.find((source) => source.id === id);
    if (next && !startCommand.trim())
      setStartCommand(defaultStartCommand(next));
  }

  function changeRuntime(next: GitRuntime) {
    setSelectedRuntime(next);
    setShowError(false);
    if (!isNativeRuntime(next)) return;
    const defaults = RUNTIME_COMMANDS[next];
    const targetBuild =
      next === savedRuntime && currentBuildCommand
        ? currentBuildCommand
        : defaults.build;
    const targetStart =
      next === savedRuntime && currentStartCommand
        ? currentStartCommand
        : defaults.start;
    if (
      !buildCommand.trim() ||
      DEFAULT_BUILD_COMMANDS.has(buildCommand.trim())
    ) {
      setBuildCommand(targetBuild);
    }
    if (
      !startCommand.trim() ||
      DEFAULT_START_COMMANDS.has(startCommand.trim())
    ) {
      setStartCommand(targetStart);
    }
  }

  function changeTab(next: SourceTab) {
    tabSwitchedRef.current = true;
    setTab(next);
    setShowError(false);
    if (next === "github" && selectedRepo && !branch) {
      setBranch(selectedRepo.defaultBranch || "main");
    }
  }

  async function save() {
    setShowError(false);
    setRefusedRepo(null);
    let branchToSave = savedBranch;
    if (branchTarget) {
      const checked = await branchCheck.check(branches);
      if (checked === null) return;
      // The repository's own spelling is the one saved, as on Render.
      branchToSave = checked;
      if (checked !== branchTarget.branch) setBranch(checked);
    }
    const result =
      tab === "build-source"
        ? await linkBuildSource(
            serviceId,
            sourceId,
            needsStart ? commandText(startCommand) : undefined,
            true,
          )
        : tab === "image"
          ? await setImage(
              serviceId,
              image.trim(),
              credentialId || undefined,
              true,
            )
          : await setRepo(serviceId, {
              repo: sourceRepo.trim(),
              branch: branchToSave,
              deploy: true,
              ...(staticSite
                ? {
                    buildCommand: commandText(buildCommand),
                    publishPath: publishPath.trim(),
                  }
                : {
                    runtime: selectedRuntime,
                    ...(isNativeRuntime(selectedRuntime) && {
                      buildCommand: commandText(buildCommand),
                      ...(cron
                        ? { command: commandText(startCommand) }
                        : { startCommand: commandText(startCommand) }),
                    }),
                  }),
            });
    if (!result.ok) {
      if (result.repoRefused) setRefusedRepo({ repo: sourceRepo.trim() });
      else if (tab === "image") setRefusedImage(image.trim());
      else setShowError(true);
      return;
    }
    setRefusedImage(null);
    setOpen(false);
    if (result.deployId) {
      void navigate({
        to: `${base}/$serviceId/deploys/$deployId`,
        params: { serviceId, deployId: result.deployId },
      });
    }
  }

  return (
    <Dialog open={open} onOpenChange={changeOpen}>
      <Button
        variant="outline"
        size="sm"
        disabled={disabled}
        onClick={() => changeOpen(true)}
      >
        {t("services.sourceEdit")}
      </Button>
      {/* Header and footer stay put and the body between them scrolls, so the
          primary action is on screen at any height. Hung from where its
          tallest tab starts, not centred: each tab is a different height, and
          a centred dialog moved the tab row out from under the pointer on
          every switch (its height eases to the new tab's, above).
          A column, not the default grid: a grid track grows to its widest
          unwrappable line (a long repository name), which pushed the whole
          dialog sideways on a phone. */}
      <DialogContent
        ref={setDialog}
        className={cn(
          "top-4 flex max-h-[calc(100dvh-2rem)] translate-y-0 flex-col gap-0 overflow-hidden p-0 sm:max-w-2xl",
          // With the repository list showing, the dialog is as tall as it may
          // be (`h-dvh` clamped by the cap), and the list takes what the
          // fields under it leave (`fillHeight` below).
          "has-[[data-repo-list]]:h-dvh",
          // The cap holds the tallest body: a native runtime's GitHub tab, the
          // list at its minimum over Branch, Runtime and the two commands.
          "sm:top-[max(1rem,calc((100dvh-51rem)/2))] sm:max-h-[min(calc(100dvh-2rem),51rem)]",
        )}
      >
        <DialogHeader className="shrink-0 border-b px-6 pt-6 pb-4 text-left">
          <DialogTitle className="pl-0">
            {t("services.sourceDialogTitle")}
          </DialogTitle>
          <DialogDescription className="text-pretty">
            {t(
              staticSite
                ? "services.sourceDialogDescriptionStatic"
                : "services.sourceDialogDescription",
            )}
          </DialogDescription>
        </DialogHeader>
        {/* The repository list fills what the dialog has left, in any
            language: with it showing the dialog is as tall as it may be
            (`has-[[data-repo-list]]` above), and the picker grows into this
            column (`fillHeight`). A height worked out from the viewport
            fitted English only: German's longer title and source names
            pushed the Branch hint under the footer. The list never goes
            under three rows; past that this body scrolls, and its lower edge
            fades while there is more below. */}
        <div
          ref={bodyRef}
          data-more-below={moreBelow || undefined}
          className={cn(
            "flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-6 py-4",
            moreBelow && BODY_MORE_BELOW_CLASS,
          )}
        >
          <ServiceSourcePicker
            tab={tab}
            onTabChange={changeTab}
            selectedRepo={selectedRepo}
            onSelectRepo={selectRepo}
            currentRepo={connectedRepo}
            gitUrl={gitUrl}
            onGitUrlChange={setGitUrl}
            // The page names its branch; a branch the user changed is kept.
            onGitHubPage={(page) => {
              if (page.branch && branch === (currentBranch || "main")) {
                setBranch(page.branch);
              }
            }}
            repoError={repoRefusal}
            image={
              staticSite
                ? undefined
                : {
                    value: image,
                    onChange: setImageValue,
                    registryCredentialId: credentialId,
                    onRegistryCredentialChange: setCredentialId,
                    serverError:
                      refusedImage !== null && refusedImage === image.trim()
                        ? imageError
                        : null,
                    check: { state: imageCheck, messages: "update" },
                  }
            }
            buildSource={
              staticSite ? undefined : (
                <BuildSourceTab
                  sources={sources}
                  loading={sourcesLoading}
                  failed={sourcesError !== undefined}
                  value={sourceId}
                  onValueChange={selectSource}
                  startCommand={needsStart ? startCommand : null}
                  onStartCommandChange={setStartCommand}
                  commandLabelKey={commandLabelKey}
                />
              )
            }
            titleKey="services.sourcePickerLabel"
            idPrefix="update-source"
            fillHeight
          />
          {/* Always there on a git tab, waiting for a repository: appearing
              and disappearing with each keystroke of the URL, it moved the
              footer under the pointer. */}
          {gitTab && (
            <SourceBranchField
              value={branch}
              onValueChange={setBranch}
              options={branchOptions}
              repoValid={repoValid}
              urlTab={tab === "git"}
              error={branchCheck.error}
            />
          )}
          {gitTab && staticSite && (
            <StaticSiteBuildSettings
              buildCommand={buildCommand}
              onBuildCommandChange={setBuildCommand}
              publishPath={publishPath}
              onPublishPathChange={setPublishPath}
              onPublishPathTouched={() => setPublishTouched(true)}
              publishPathErrorKey={publishDirectory.errorKey}
            />
          )}
          {gitTab && !staticSite && (
            <GitBuildSettings
              runtime={selectedRuntime}
              onRuntimeChange={changeRuntime}
              nativeCommands={nativeGit}
              buildCommand={buildCommand}
              onBuildCommandChange={setBuildCommand}
              startCommand={startCommand}
              onStartCommandChange={setStartCommand}
              commandLabelKey={commandLabelKey}
            />
          )}
          {inlineError && (
            <Alert variant="destructive" data-testid="source-submit-error">
              <TriangleAlert />
              <AlertDescription>{inlineError}</AlertDescription>
            </Alert>
          )}
          {/* The end of the body's fields, which says whether any are below
              its lower edge. No height, and the gap above it cancelled. */}
          <div ref={setBodyEnd} aria-hidden="true" className="-mt-4 shrink-0" />
        </div>
        <SourceEditFooter
          idleReason={idleReason}
          pendingSource={pendingSourceLabel(draft, sourceRepo, selectedSource)}
          ready={valid && dirty}
          busy={busy}
          imageTab={tab === "image"}
          onCancel={() => setOpen(false)}
          onSave={() => void save()}
        />
      </DialogContent>
    </Dialog>
  );
}

/**
 * Update Source's Branch field on a Git tab: the repository's branches to
 * pick from, or one to type, locked until there is a repository; Render's
 * sentence replaces the hint when the lookup refused the branch.
 */
function SourceBranchField({
  value,
  onValueChange,
  options,
  repoValid,
  urlTab,
  error,
}: {
  value: string;
  onValueChange: (branch: string) => void;
  options: readonly ComboboxOption[];
  repoValid: boolean;
  /** The Public Git URL tab, whose lock waits for a URL, not a pick. */
  urlTab: boolean;
  error: string | null;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-2">
      <Label>{t("services.buildDeployBranchLabel")}</Label>
      <Combobox
        value={value}
        onValueChange={onValueChange}
        options={options}
        disabled={!repoValid}
        allowCustom
        placeholder={t("services.buildDeployBranchPlaceholder")}
        emptyText={t("services.sourceBranchEmpty")}
        ariaLabel={t("services.buildDeployBranchLabel")}
        ariaInvalid={error !== null}
        ariaDescribedBy={error ? "update-source-branch-error" : undefined}
        className={cn(CREATE_INPUT_CLASS, "font-mono")}
      />
      {error ? (
        <p
          id="update-source-branch-error"
          role="alert"
          className="text-xs text-destructive"
        >
          {error}
        </p>
      ) : (
        <p className="text-xs text-muted-foreground">
          {t(
            repoValid
              ? "services.sourceBranchHint"
              : urlTab
                ? "services.sourceBranchLockedUrl"
                : "services.sourceBranchLocked",
          )}
        </p>
      )}
    </div>
  );
}

/**
 * A static site's build settings on a Git tab, reconfirmed with the source:
 * Build Command (optional) and Publish Directory (required).
 */
function StaticSiteBuildSettings({
  buildCommand,
  onBuildCommandChange,
  publishPath,
  onPublishPathChange,
  onPublishPathTouched,
  publishPathErrorKey,
}: {
  buildCommand: string;
  onBuildCommandChange: (command: string) => void;
  publishPath: string;
  onPublishPathChange: (path: string) => void;
  /** Edited or left: an empty Publish Directory says so from then on. */
  onPublishPathTouched: () => void;
  publishPathErrorKey: Parameters<Translate>[0] | null;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-4" data-testid="source-static-settings">
      <div className="space-y-2">
        <Label htmlFor="update-source-git-build-command">
          {t("services.buildCommandLabel")}
        </Label>
        <ShellCommandTextarea
          id="update-source-git-build-command"
          value={buildCommand}
          onChange={(e) => onBuildCommandChange(e.target.value)}
          className={CREATE_COMMAND_CLASS}
        />
        <p className="text-xs text-muted-foreground">
          {t("services.sourceBuildCommandOptionalHint")}
        </p>
      </div>
      <div className="space-y-2">
        <Label htmlFor="update-source-publish-directory">
          {t("services.publishPathLabel")}
        </Label>
        <Input
          id="update-source-publish-directory"
          value={publishPath}
          onChange={(e) => {
            onPublishPathChange(e.target.value);
            onPublishPathTouched();
          }}
          onBlur={() => onPublishPathTouched()}
          placeholder={t("services.publishPathPlaceholder")}
          aria-invalid={publishPathErrorKey !== null}
          aria-describedby={
            publishPathErrorKey
              ? "update-source-publish-directory-error"
              : undefined
          }
          className={cn(CREATE_INPUT_CLASS, "font-mono")}
          autoComplete="off"
        />
        {publishPathErrorKey && (
          <p
            id="update-source-publish-directory-error"
            role="alert"
            className="text-xs text-destructive"
          >
            {t(publishPathErrorKey)}
          </p>
        )}
      </div>
    </div>
  );
}

/**
 * A Git source's build settings: its Runtime, Docker or native, and for a
 * native runtime the build and start commands Render requires (a cron job's
 * start command is its Command).
 */
function GitBuildSettings({
  runtime,
  onRuntimeChange,
  nativeCommands,
  buildCommand,
  onBuildCommandChange,
  startCommand,
  onStartCommandChange,
  commandLabelKey,
}: {
  runtime: GitRuntime;
  onRuntimeChange: (runtime: GitRuntime) => void;
  /** Whether the runtime is native, which builds with the two commands. */
  nativeCommands: boolean;
  buildCommand: string;
  onBuildCommandChange: (command: string) => void;
  startCommand: string;
  onStartCommandChange: (command: string) => void;
  commandLabelKey: "services.startCommandLabel" | "services.deployCommandLabel";
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-4" data-testid="source-git-build-settings">
      <div className="space-y-2">
        <Label htmlFor="update-source-runtime">
          {t("services.runtimeLabel")}
        </Label>
        <Select
          value={runtime}
          onValueChange={(value) => onRuntimeChange(value as GitRuntime)}
        >
          <SelectTrigger
            id="update-source-runtime"
            aria-label={t("services.runtimeLabel")}
            className={CREATE_SELECT_CLASS}
          >
            <SelectValue placeholder={t("services.runtimePlaceholder")} />
          </SelectTrigger>
          <SelectContent>
            {RUNTIME_DEFS.map((def) => (
              <SelectItem key={def.id} value={def.id}>
                {t(def.labelKey)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {nativeCommands && (
        <div className="space-y-4" data-testid="source-native-commands">
          <div className="space-y-2">
            <Label htmlFor="update-source-git-build-command">
              {t("services.buildCommandLabel")}
            </Label>
            <ShellCommandTextarea
              id="update-source-git-build-command"
              value={buildCommand}
              onChange={(e) => onBuildCommandChange(e.target.value)}
              className={CREATE_COMMAND_CLASS}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="update-source-git-start-command">
              {t(commandLabelKey)}
            </Label>
            <ShellCommandTextarea
              id="update-source-git-start-command"
              value={startCommand}
              onChange={(e) => onStartCommandChange(e.target.value)}
              className={CREATE_COMMAND_CLASS}
            />
          </div>
        </div>
      )}
    </div>
  );
}

/**
 * Update Source's footer: one line on why nothing can be saved or what will
 * be, then Cancel and the primary action (Connect for an image, Deploy for
 * the rest).
 */
function SourceEditFooter({
  idleReason,
  pendingSource,
  ready,
  busy,
  imageTab,
  onCancel,
  onSave,
}: {
  /** Why the primary action is disabled, else null. */
  idleReason: string | null;
  /** What submitting will deploy. */
  pendingSource: string;
  /** The draft is valid and changes the source. */
  ready: boolean;
  busy: boolean;
  imageTab: boolean;
  onCancel: () => void;
  onSave: () => void;
}) {
  const { t } = useTranslations();
  const footerStatus =
    idleReason ??
    (ready ? t("services.sourcePending", { source: pendingSource }) : "");
  const primaryLabel = imageTab
    ? t(busy ? "services.sourceConnecting" : "services.sourceConnect")
    : t(busy ? "services.sourceDeploying" : "services.sourceDeploy");
  // Side by side on a phone too: stacked, the two buttons cost the list a row.
  return (
    <DialogFooter className="shrink-0 flex-row flex-wrap items-center justify-end gap-x-2 gap-y-3 border-t px-6 py-4">
      {/* Always there, one line tall: why nothing can be saved, or what
          will be. Coming and going, it moved the buttons at the moment
          one of them became pressable. */}
      <p
        id="update-source-status"
        aria-live="polite"
        title={footerStatus}
        className={cn(
          "min-h-5 min-w-0 truncate text-sm max-sm:basis-full sm:flex-1",
          idleReason ? "text-muted-foreground" : "text-foreground",
        )}
      >
        {footerStatus}
      </p>
      <Button
        variant="ghost"
        className={FOOTER_BUTTON_CLASS}
        onClick={onCancel}
      >
        {t("services.buildDeployCancel")}
      </Button>
      <Button
        className={FOOTER_PRIMARY_CLASS}
        disabled={!ready || busy}
        aria-describedby={footerStatus ? "update-source-status" : undefined}
        onClick={onSave}
      >
        {busy && <Loader2 className="animate-spin" />}
        {primaryLabel}
      </Button>
    </DialogFooter>
  );
}

/**
 * The Update Source dialog's build source tab (w2/m254): pick one of the
 * workspace's build sources, and give the service a start command when the
 * source builds with a native runtime (Render requires one; a Docker or image
 * source takes none).
 */
function BuildSourceTab({
  sources,
  loading,
  failed,
  value,
  onValueChange,
  startCommand,
  onStartCommandChange,
  commandLabelKey,
}: {
  sources: BuildSourceOption[];
  loading: boolean;
  /** The list read failed: say so rather than claim there are none. */
  failed: boolean;
  value: string;
  onValueChange: (id: string) => void;
  /** null when the selected source takes no start command. */
  startCommand: string | null;
  onStartCommandChange: (command: string) => void;
  commandLabelKey: "services.startCommandLabel" | "services.deployCommandLabel";
}) {
  const { t } = useTranslations();
  if (loading && sources.length === 0) {
    return (
      <div className="space-y-2" aria-busy="true">
        <Skeleton className="h-4 w-24" />
        <Skeleton className={cn(CREATE_INPUT_CLASS, "w-full rounded-md")} />
      </div>
    );
  }
  if (sources.length === 0) {
    return (
      <p
        role={failed ? "alert" : undefined}
        className="rounded-lg border p-4 text-sm text-muted-foreground"
      >
        {t(
          failed
            ? "services.sourceBuildSourceLoadError"
            : "services.sourceBuildSourceEmpty",
        )}
      </p>
    );
  }
  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <Label htmlFor="update-source-build-source">
          {t("services.sourceBuildSourceLabel")}
        </Label>
        <Select value={value} onValueChange={onValueChange}>
          <SelectTrigger
            id="update-source-build-source"
            className={CREATE_SELECT_CLASS}
          >
            <SelectValue
              placeholder={t("services.sourceBuildSourcePlaceholder")}
            />
          </SelectTrigger>
          <SelectContent>
            {sources.map((source) => (
              <SelectItem key={source.id} value={source.id}>
                {source.name}
                {source.source && (
                  <span className="ml-2 font-mono text-xs text-muted-foreground">
                    {buildSourceDisplayLabel(source)}
                  </span>
                )}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {startCommand !== null && (
        <div className="space-y-2">
          <Label htmlFor="update-source-start-command">
            {t(commandLabelKey)}
          </Label>
          <ShellCommandTextarea
            id="update-source-start-command"
            value={startCommand}
            onChange={(e) => onStartCommandChange(e.target.value)}
            className={CREATE_COMMAND_CLASS}
          />
          <p className="text-xs text-muted-foreground">
            {t("services.sourceBuildSourceStartHint")}
          </p>
        </div>
      )}
    </div>
  );
}
