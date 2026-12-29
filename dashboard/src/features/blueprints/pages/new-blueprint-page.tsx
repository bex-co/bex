import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type Dispatch,
  type Ref,
  type SetStateAction,
} from "react";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { RefreshCw } from "lucide-react";
import { quotedName } from "@/common/lib/utils/shown-name";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { LabelError } from "@/common/components/label-error";
import { isInvalidLabel } from "@/common/lib/utils/resource-label";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { Combobox } from "@/common/components/ui/combobox";
import {
  CREATE_INPUT_CLASS,
  CreateActionBar,
  CreateField,
  CreateForm,
  CreateSection,
} from "@/common/components/create-form";
import { CreateTextField } from "@/common/components/create-text-field";
import { repoNameSlug, gitUrlSlug } from "@/common/lib/utils/slug";
import { isValidGitUrl } from "@/common/lib/utils/git-url";
import {
  parseDeployRepo,
  type DeployLink,
} from "@/features/blueprints/lib/deploy-link";
import { blueprintRepoHost } from "@/features/blueprints/lib/repo-host";
import type { RepoView } from "@/features/services/hooks/use-repos";
import { useRepoBranches } from "@/features/services/hooks/use-repo-branches";
import { useBranchLookup } from "@/features/git/hooks/use-branch-lookup";
import {
  ServiceSourcePicker,
  type SourceTab,
} from "@/features/services/components/service-source-picker";
import { useCreateBlueprint } from "@/features/blueprints/hooks/use-create-blueprint";
import { useBlueprintPreview } from "@/features/blueprints/hooks/use-blueprint-preview";
import { BlueprintPlanSummary } from "@/features/blueprints/components/blueprint-plan-summary";
import { BlueprintPreviewLoading } from "@/features/blueprints/components/blueprint-preview-loading";
import { BlueprintSecretInput } from "@/features/blueprints/components/blueprint-secret-input";
import { BlueprintErrorList } from "@/features/blueprints/components/blueprint-error-list";
import { BlueprintConfirmationDialog } from "@/features/blueprints/components/blueprint-confirmation-dialog";
import { blueprintKindLabel } from "@/features/blueprints/lib/kind-labels";
import {
  isTakeoverOnlyConflict,
  type BlueprintConfirmationRequired,
} from "@/features/blueprints/lib/takeover";
import type {
  BlueprintManualEnvVar,
  BlueprintPlanAction,
  BlueprintPreviewPlan,
  BlueprintPreviewReason,
  BlueprintPreviewResult,
} from "@/features/blueprints/types";

/** Collision-free state key for one service's sync:false prompt (w6/195). */
function envVarStateKey(serviceName: string, key: string): string {
  return `${serviceName}\0${key}`;
}

/**
 * A link's /tree/<ref> deploys the longest start of <ref> that is a branch,
 * as Render's New Blueprint reads it (w2/m863); the whole ref when none is
 * or the repository cannot be read. A Branch already edited is kept.
 */
function useLinkedRefBranch(
  linked: DeployLink | null,
  setBranch: Dispatch<SetStateAction<string>>,
) {
  const { refBranch } = useBranchLookup();
  const linkedRepo = linked?.repo;
  const linkedBranch = linked?.branch;
  useEffect(() => {
    if (!linkedRepo || !linkedBranch?.includes("/")) return;
    let live = true;
    void refBranch(linkedRepo, linkedBranch).then((found) => {
      if (live && found) {
        setBranch((current) => (current === linkedBranch ? found : current));
      }
    });
    return () => {
      live = false;
    };
  }, [linkedRepo, linkedBranch, refBranch, setBranch]);
}

/**
 * The picked source: the repository the review reads (empty until a
 * repository is selected or a valid Public Git URL typed), and the name the
 * form proposes for it.
 */
function blueprintSource(
  tab: SourceTab,
  selectedRepo: RepoView | null,
  gitUrl: string,
): { sourceRepo: string; defaultName: string } {
  const sourceRepo =
    tab === "github"
      ? (selectedRepo?.cloneUrl ?? "")
      : isValidGitUrl(gitUrl)
        ? gitUrl.trim()
        : "";

  // The name the form proposes for the selected source.
  const defaultName =
    tab === "github"
      ? selectedRepo
        ? repoNameSlug(selectedRepo.fullName)
        : ""
      : gitUrlSlug(gitUrl) || "";
  return { sourceRepo, defaultName };
}

/** What the review says about Deploy. */
function reviewVerdict(preview: BlueprintPreviewResult | null) {
  // Render's creation flow (w8/m153): a file whose resources already exist in
  // the workspace was reviewed as a separate set under a name suffix. Deploy
  // creates what was reviewed, so it sends that mode and that suffix.
  const reviewedAsNew =
    preview?.existingResources === "create_new" ? preview : null;
  // Render parity: Deploy stays disabled until the file fetches + parses. A
  // transport-level preview failure does not block — the backend re-validates
  // on create anyway.
  const previewConflictOnly = isTakeoverOnlyConflict(
    preview?.validation?.errorDetails ?? [],
  );
  const previewBlocks =
    preview != null &&
    (!preview.found ||
      (preview.validation?.valid !== true && !previewConflictOnly));
  return { reviewedAsNew, previewConflictOnly, previewBlocks };
}

/** Whether Deploy is offered, and if not, why, in words. */
function deployReadiness(
  {
    sourceValid,
    name,
    nameTaken,
    branch,
    busy,
    previewLoading,
    previewBlocks,
  }: {
    sourceValid: boolean;
    name: string;
    nameTaken: boolean;
    branch: string;
    busy: boolean;
    previewLoading: boolean;
    previewBlocks: boolean;
  },
  t: Translate,
): { canSubmit: boolean; blockedReason: string | null } {
  const canSubmit =
    sourceValid &&
    !nameTaken &&
    // A blank name falls back to the repo's; a typed one is a label (w21/036).
    !isInvalidLabel(name) &&
    branch.trim() !== "" &&
    !busy &&
    !previewLoading &&
    !previewBlocks;
  // Why Deploy is held, in words, for the action bar (create-form.tsx).
  const blockedReason = !sourceValid
    ? t("blueprints.createBlockedSource")
    : isInvalidLabel(name) || nameTaken
      ? t("common.createBlockedFields")
      : previewLoading
        ? t("blueprints.createBlockedReviewing")
        : branch.trim() === ""
          ? t("blueprints.createBlockedBranch")
          : previewBlocks
            ? t("blueprints.createBlockedReview")
            : null;
  return { canSubmit, blockedReason };
}

/**
 * The plan's sync:false prompts: per service when bex-api names them
 * (w6/195), split into those a create row of the plan shows and those no row
 * claims; or the flat keys an older bex-api returns.
 */
function useSecretPrompts(plan: BlueprintPreviewPlan | null | undefined) {
  const hasPerServicePrompts = plan?.requiredManualEnvVars != null;
  const requiredPrompts = useMemo(
    () =>
      (plan?.requiredManualEnvVars ?? []).filter(
        (v) => v.serviceName !== "" && v.key !== "",
      ),
    [plan?.requiredManualEnvVars],
  );
  // Rolling-deploy fallback when an older bex-api returns only flat syncFalseVars.
  const legacyPromptKeys = useMemo(
    () =>
      hasPerServicePrompts ? [] : (plan?.syncFalseVars ?? []).filter(Boolean),
    [hasPerServicePrompts, plan?.syncFalseVars],
  );
  const promptsByService = useMemo(() => {
    const grouped = new Map<string, BlueprintManualEnvVar[]>();
    for (const entry of requiredPrompts) {
      const list = grouped.get(entry.serviceName);
      if (list) list.push(entry);
      else grouped.set(entry.serviceName, [entry]);
    }
    return grouped;
  }, [requiredPrompts]);
  const promptIndex = useMemo(() => {
    const map = new Map<string, number>();
    requiredPrompts.forEach((v, i) => {
      map.set(envVarStateKey(v.serviceName, v.key), i);
    });
    return map;
  }, [requiredPrompts]);
  const { inlineServices, unmatchedGroups } = useMemo(() => {
    const matched = new Set<string>();
    for (const action of plan?.actions ?? []) {
      if (action.operation !== "create" || action.kind !== "service") continue;
      const declared = action.displayName || action.name;
      if (promptsByService.has(declared)) matched.add(declared);
      else if (promptsByService.has(action.name)) matched.add(action.name);
    }
    const unmatched: Array<[string, BlueprintManualEnvVar[]]> = [];
    for (const [serviceName, entries] of promptsByService) {
      if (!matched.has(serviceName)) unmatched.push([serviceName, entries]);
    }
    return { inlineServices: matched, unmatchedGroups: unmatched };
  }, [plan?.actions, promptsByService]);
  return {
    hasPerServicePrompts,
    requiredPrompts,
    legacyPromptKeys,
    promptsByService,
    promptIndex,
    inlineServices,
    unmatchedGroups,
  };
}

/** The sync:false prompts and the values typed into them. */
interface SecretInputs {
  prompts: ReturnType<typeof useSecretPrompts>;
  envVarValues: Record<string, string>;
  setEnvVarValues: Dispatch<SetStateAction<Record<string, string>>>;
  secretIdPrefix: string;
}

/**
 * The title and body of the panel for a file that could not be read, by the
 * reason the backend classified (w2/m97/t002).
 */
function previewFailureCopy(
  reason: BlueprintPreviewReason | null | undefined,
  {
    sourceRepo,
    branch,
    path,
  }: { sourceRepo: string; branch: string; path: string },
  t: Translate,
): { title: string; body: string } {
  const displayPath = path.trim() || "render.yaml";
  // GitHub's copy names bex's GitHub app. A gitlab.com or bitbucket.org
  // repository is read anonymously from its own host, and bex-api refuses
  // any other host by name, so their copy names the host (w8/346).
  const repoHost = blueprintRepoHost(sourceRepo);
  const host = repoHost.kind === "github" ? "GitHub" : repoHost.host;
  switch (reason) {
    case "branch_not_found":
      return {
        title: t("blueprints.previewBranchNotFoundTitle"),
        body: t("blueprints.previewBranchNotFoundBody", { branch }),
      };
    case "repo_not_found_or_no_access":
      if (repoHost.kind === "unsupported") {
        return {
          title: t("blueprints.previewHostUnsupportedTitle"),
          body: t("blueprints.previewHostUnsupportedBody", { host }),
        };
      }
      return {
        title: t("blueprints.previewRepoNotFoundTitle"),
        body:
          repoHost.kind === "github"
            ? t("blueprints.previewRepoNotFoundBody")
            : t("blueprints.previewPublicRepoNotFoundBody", { host }),
      };
    case "access_denied":
      return {
        title: t("blueprints.previewAccessDeniedTitle"),
        body:
          repoHost.kind === "github"
            ? t("blueprints.previewAccessDeniedBody")
            : t("blueprints.previewPublicAccessDeniedBody", { host }),
      };
    case "rate_limited":
      return {
        title: t("blueprints.previewRateLimitedTitle", { host }),
        body: t("blueprints.previewRateLimitedBody", { host }),
      };
    case "ambiguous_filename":
      return {
        title: t("blueprints.previewAmbiguousTitle"),
        body: t("blueprints.previewAmbiguousBody", { branch }),
      };
    case "unavailable":
      return {
        title: t("blueprints.previewUnavailableTitle", { host }),
        body: t("blueprints.previewUnavailableBody", { host }),
      };
    case "file_not_found":
      return {
        title: t("blueprints.previewFileNotFoundTitle"),
        body: t("blueprints.previewFileNotFoundBody", {
          path: displayPath,
          branch,
        }),
      };
    case "file_too_large":
      return {
        title: t("blueprints.previewFileTooLargeTitle"),
        body: t("blueprints.previewFileTooLargeBody", {
          path: displayPath,
        }),
      };
    default:
      // No reason: an older bex-api during a rolling deploy. Keep the
      // pre-m97 generic panel rather than inventing a cause.
      return {
        title: t("blueprints.previewNotFoundTitle"),
        body: t("blueprints.previewNotFoundBody", {
          path: displayPath,
          branch,
        }),
      };
  }
}

/**
 * Blueprint Name, with the label rule's message (w21/036) and the refusal of
 * a name an approved Blueprint has (w8/250).
 */
function BlueprintNameField({
  name,
  onChange,
  inputRef,
  nameTaken,
  taken,
  descriptionId,
}: {
  name: string;
  onChange: (value: string) => void;
  inputRef: Ref<HTMLInputElement>;
  nameTaken: boolean;
  taken: { name: string } | null;
  descriptionId: string;
}) {
  const { t } = useTranslations();
  return (
    <CreateField
      label={t("blueprints.createNameLabel")}
      htmlFor="bp-name"
      description={t("blueprints.createNameDescription")}
      descriptionId={descriptionId}
    >
      <Input
        id="bp-name"
        ref={inputRef}
        aria-invalid={isInvalidLabel(name) || nameTaken}
        aria-describedby={
          isInvalidLabel(name)
            ? `${descriptionId} bp-name-error`
            : nameTaken
              ? `${descriptionId} bp-name-taken`
              : descriptionId
        }
        value={name}
        onChange={(e) => onChange(e.target.value)}
        placeholder={t("blueprints.createNamePlaceholder")}
        autoComplete="off"
        className={CREATE_INPUT_CLASS}
      />
      <LabelError id="bp-name-error" value={name} />
      {nameTaken ? (
        <p id="bp-name-taken" role="alert" className="text-xs text-destructive">
          {t("blueprints.createNameTaken", {
            name: taken?.name ?? "",
          })}
        </p>
      ) : null}
    </CreateField>
  );
}

/**
 * Pre-create review (Render's "Review Blueprint configurations"): what the
 * review of the selected file says, from "select a source" to its plan.
 */
function BlueprintReview({
  sourceValid,
  sourceRepo,
  branch,
  path,
  preview,
  previewLoading,
  previewError,
  refetchPreview,
  failed,
  invalidPathMessage,
  reviewedAsNew,
  previewConflictOnly,
  secrets,
}: {
  sourceValid: boolean;
  sourceRepo: string;
  branch: string;
  path: string;
  preview: BlueprintPreviewResult | null;
  previewLoading: boolean;
  previewError: Error | undefined;
  refetchPreview: () => Promise<unknown>;
  failed: boolean;
  invalidPathMessage: string | null;
  reviewedAsNew: BlueprintPreviewResult | null;
  previewConflictOnly: boolean;
  secrets: SecretInputs;
}) {
  const { t } = useTranslations();
  const validationErrors = (preview?.validation?.errors ?? []).filter(
    (e): e is string => !!e,
  );
  const failureCopy = previewFailureCopy(
    preview?.reason,
    { sourceRepo, branch, path },
    t,
  );

  // A review with no branch reads the default branch (w6/194): show its
  // loading state while resolving it, and a failure's cause if it failed
  // (w8/346), rather than asking for a branch.
  return !sourceValid || (!previewLoading && !branch.trim() && !failed) ? (
    <p className="text-sm text-muted-foreground">
      {t("blueprints.previewSelectSource")}
    </p>
  ) : previewLoading ? (
    <BlueprintPreviewLoading path={path} />
  ) : preview && !preview.found && invalidPathMessage === null ? (
    <Alert variant="destructive">
      <AlertTitle>{failureCopy.title}</AlertTitle>
      <AlertDescription className="flex flex-col gap-2">
        <span>{failureCopy.body}</span>
        {preview.retryable ? (
          <Button
            variant="outline"
            size="sm"
            className="self-start"
            onClick={() => void refetchPreview()}
          >
            <RefreshCw className="size-3.5" />
            {t("blueprints.previewRetry")}
          </Button>
        ) : null}
      </AlertDescription>
    </Alert>
  ) : preview && !preview.found ? null : preview &&
    preview.validation?.valid !== true ? (
    <>
      <ReviewMatchNotice reviewed={reviewedAsNew} />
      <Alert variant="destructive">
        <AlertTitle>
          {t(
            previewConflictOnly
              ? "blueprints.previewConflict"
              : "blueprints.previewInvalid",
          )}
        </AlertTitle>
        <AlertDescription>
          {previewConflictOnly ? (
            // The raw refusal names API verbs (confirm=…) no
            // dashboard user can act on (w4/189).
            t("blueprints.previewConflictBody")
          ) : (
            <BlueprintErrorList
              errors={validationErrors}
              details={preview.validation?.errorDetails ?? []}
            />
          )}
        </AlertDescription>
      </Alert>
    </>
  ) : preview ? (
    <>
      <ReviewMatchNotice reviewed={reviewedAsNew} />
      <ReviewPlan preview={preview} {...secrets} />
    </>
  ) : previewError ? (
    <Alert variant="destructive">
      <AlertDescription className="flex flex-col gap-2">
        <span>{t("blueprints.previewError")}</span>
        <Button
          variant="outline"
          size="sm"
          className="self-start"
          onClick={() => void refetchPreview()}
        >
          <RefreshCw className="size-3.5" />
          {t("blueprints.previewRetry")}
        </Button>
      </AlertDescription>
    </Alert>
  ) : null;
}

/**
 * The notice above a file reviewed as a separate set because its resources
 * already exist in the workspace (w8/m153), naming them.
 */
function ReviewMatchNotice({
  reviewed,
}: {
  reviewed: BlueprintPreviewResult | null;
}) {
  const { t } = useTranslations();
  if (!reviewed) return null;
  return (
    <Alert role="status">
      <AlertTitle>{t("blueprints.previewMatchTitle")}</AlertTitle>
      <AlertDescription>
        <p>
          {t("blueprints.previewMatchBody", {
            suffix: reviewed.resourceSuffix ?? "",
          })}
        </p>
        {reviewed.matchedResources.length > 0 ? (
          <>
            <p className="mt-2">{t("blueprints.previewMatchListLabel")}</p>
            <ul className="space-y-1">
              {reviewed.matchedResources.map((resource) => {
                const kind = blueprintKindLabel(resource.kind);
                return (
                  <li key={`${resource.kind}:${resource.name}`}>
                    <span className="font-medium">
                      {quotedName(resource.name)}
                    </span>
                    {/* A real space, so the item reads "db Postgres", not "dbPostgres". */}
                    {kind ? (
                      <>
                        {" "}
                        <span className="ml-1 text-xs">{t(kind)}</span>
                      </>
                    ) : null}
                  </li>
                );
              })}
            </ul>
          </>
        ) : null}
      </AlertDescription>
    </Alert>
  );
}

/**
 * The plan of a file that validates, with the inputs for its sync:false
 * values: under each create row that asks for them (w6/195), then the ones
 * no row claims, or an older bex-api's flat keys.
 */
function ReviewPlan({
  preview,
  prompts,
  envVarValues,
  setEnvVarValues,
  secretIdPrefix,
}: { preview: BlueprintPreviewResult } & SecretInputs) {
  const { t } = useTranslations();
  const plan = preview.validation?.plan;
  const {
    requiredPrompts,
    legacyPromptKeys,
    promptsByService,
    promptIndex,
    inlineServices,
    unmatchedGroups,
  } = prompts;

  function renderServicePromptFields(
    serviceName: string,
    entries: BlueprintManualEnvVar[],
  ) {
    return (
      <fieldset className="mt-2 ml-2 space-y-2 border-l-2 border-border pl-3">
        <legend className="sr-only">
          {t("blueprints.promptServiceGroup", { service: serviceName })}
        </legend>
        {entries.map((entry) => {
          const stateKey = envVarStateKey(entry.serviceName, entry.key);
          const inputId = `${secretIdPrefix}-${promptIndex.get(stateKey) ?? entry.key}`;
          return (
            <div
              key={stateKey}
              className="grid grid-cols-1 gap-1.5 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)] sm:items-center sm:gap-3"
            >
              <Label
                htmlFor={inputId}
                className="break-all font-mono text-xs font-medium"
              >
                {entry.key}
              </Label>
              <BlueprintSecretInput
                id={inputId}
                fieldLabel={entry.key}
                value={envVarValues[stateKey] ?? ""}
                onChange={(value) =>
                  setEnvVarValues((values) => ({
                    ...values,
                    [stateKey]: value,
                  }))
                }
              />
            </div>
          );
        })}
      </fieldset>
    );
  }

  function renderActionPrompts(action: BlueprintPlanAction) {
    if (action.operation !== "create" || action.kind !== "service") return null;
    const declared = action.displayName || action.name;
    const entries =
      promptsByService.get(declared) ?? promptsByService.get(action.name);
    if (!entries || entries.length === 0) return null;
    return renderServicePromptFields(entries[0].serviceName, entries);
  }

  const hasBlankInlinePrompt =
    inlineServices.size > 0 &&
    requiredPrompts.some(
      (v) =>
        inlineServices.has(v.serviceName) &&
        !(envVarValues[envVarStateKey(v.serviceName, v.key)] ?? "").trim(),
    );
  const hasBlankUnmatchedPrompt =
    unmatchedGroups.length > 0 &&
    unmatchedGroups.some(([, entries]) =>
      entries.some(
        (v) =>
          !(envVarValues[envVarStateKey(v.serviceName, v.key)] ?? "").trim(),
      ),
    );

  return (
    <>
      <BlueprintPlanSummary
        plan={plan}
        pricing={preview.validation?.estimatedPricing}
        renderActionPrompts={
          inlineServices.size > 0 ? renderActionPrompts : undefined
        }
        promptIntro={
          inlineServices.size > 0 ? (
            <p className="text-sm text-muted-foreground">
              {t("blueprints.promptHint")}
            </p>
          ) : undefined
        }
        promptFooter={
          hasBlankInlinePrompt ? (
            <p className="text-sm text-amber-600 dark:text-amber-500">
              {t("blueprints.promptEmptyWarning")}
            </p>
          ) : undefined
        }
        note={
          <p className="text-sm text-muted-foreground">
            {t(
              preview.autoSync === false
                ? "blueprints.previewManualSyncNote"
                : "blueprints.previewAutoSyncNote",
            )}
          </p>
        }
      />
      {unmatchedGroups.length > 0 ? (
        <div className="space-y-3 rounded-md border p-4">
          <div>
            <p className="text-sm font-medium">{t("blueprints.promptTitle")}</p>
            <p className="text-sm text-muted-foreground">
              {t("blueprints.promptHint")}
            </p>
          </div>
          {unmatchedGroups.map(([serviceName, entries]) => (
            <div key={serviceName} className="space-y-1">
              <p className="text-sm font-medium">{quotedName(serviceName)}</p>
              {renderServicePromptFields(serviceName, entries)}
            </div>
          ))}
          {hasBlankUnmatchedPrompt ? (
            <p className="text-sm text-amber-600 dark:text-amber-500">
              {t("blueprints.promptEmptyWarning")}
            </p>
          ) : null}
        </div>
      ) : null}
      {legacyPromptKeys.length > 0 ? (
        <div className="space-y-3 rounded-md border p-4">
          <div>
            <p className="text-sm font-medium">{t("blueprints.promptTitle")}</p>
            <p className="text-sm text-muted-foreground">
              {t("blueprints.promptHint")}
            </p>
          </div>
          {legacyPromptKeys.map((key) => (
            <div key={key} className="space-y-1">
              <Label
                htmlFor={`bp-secret-${key}`}
                className="break-all font-mono text-xs font-medium"
              >
                {key}
              </Label>
              <BlueprintSecretInput
                id={`bp-secret-${key}`}
                fieldLabel={key}
                value={envVarValues[key] ?? ""}
                onChange={(value) =>
                  setEnvVarValues((values) => ({
                    ...values,
                    [key]: value,
                  }))
                }
              />
            </div>
          ))}
          {legacyPromptKeys.some((key) => !(envVarValues[key] ?? "").trim()) ? (
            <p className="text-sm text-amber-600 dark:text-amber-500">
              {t("blueprints.promptEmptyWarning")}
            </p>
          ) : null}
        </div>
      ) : null}
    </>
  );
}

export function NewBlueprintPage() {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { create, busy } = useCreateBlueprint();

  const linked = parseDeployRepo(
    (useSearch({ strict: false }) as { repo?: string }).repo,
  );
  const linkSearch = useSearch({ strict: false }) as {
    branch?: string;
    path?: string;
  };
  const [tab, setTab] = useState<SourceTab>(linked ? "git" : "github");
  const [selectedRepo, setSelectedRepo] = useState<RepoView | null>(null);
  const [gitUrl, setGitUrl] = useState(linked?.repo ?? "");
  const [name, setName] = useState("");
  const [nameEdited, setNameEdited] = useState(false);
  // A create refused because an approved Blueprint has the name (w8/250):
  // the field's value then, and the name the server refused. The field says
  // so until its value changes.
  const [taken, setTaken] = useState<{ field: string; name: string } | null>(
    null,
  );
  const nameInput = useRef<HTMLInputElement>(null);
  // As on Render, a link without /tree/<branch> deploys the default branch:
  // Branch starts empty, the preview resolves the repository's default, and
  // the effect below fills it in (w4/532, w4/560). A guess would be wrong for
  // every repository whose default isn't the guess.
  const [branch, setBranch] = useState(
    linked ? (linked.branch ?? linkSearch.branch ?? "") : "",
  );
  useLinkedRefBranch(linked, setBranch);
  // A Public Git Branch left behind by a tab switch, bound to its URL: the same
  // URL restores it, any other starts blank (w4/331, as w4/240 for services).
  const [gitBranchDraft, setGitBranchDraft] = useState<{
    gitUrl: string;
    branch: string;
  } | null>(null);
  const [path, setPath] = useState(
    linked && linkSearch.path ? linkSearch.path : "render.yaml",
  );
  // The server's refusal awaiting its phrase: a protected environment, or a
  // takeover of a resource another Blueprint manages.
  const [pendingConfirmation, setPendingConfirmation] =
    useState<BlueprintConfirmationRequired | null>(null);
  // sync:false prompt values, keyed by service+key (`envVarStateKey`) when
  // per-service prompts are available, or bare key on the legacy fallback.
  // Secrets: kept only in this component's memory until submit, never in
  // router state or URLs.
  const [envVarValues, setEnvVarValues] = useState<Record<string, string>>({});
  const secretIdPrefix = useId();

  const { sourceRepo, defaultName } = blueprintSource(
    tab,
    selectedRepo,
    gitUrl,
  );

  const { branches } = useRepoBranches(sourceRepo || null);
  const {
    preview,
    loading: previewLoading,
    error: previewError,
    refetch: refetchPreview,
    matchesExisting,
  } = useBlueprintPreview(
    sourceRepo,
    branch.trim(),
    path.trim(),
    undefined,
    defaultName,
  );

  // Auto-fill the branch from the selected repository (same pattern as
  // services.new: the effect reacts to selection changes, so a synchronous
  // set is the desired behavior).
  useEffect(() => {
    if (tab === "github" && selectedRepo) {
      // eslint-disable-next-line react-hooks/set-state-in-effect
      setBranch((b) => b || selectedRepo.defaultBranch);
    }
  }, [tab, selectedRepo]);

  // Auto-fill the name while the user hasn't typed one: the source's default,
  // or the free name the review proposes when an approved Blueprint already
  // has that default, as every further copy of one file finds (w8/250). A
  // review still loading is the previous source's, so it proposes nothing.
  const autoName = previewLoading
    ? defaultName
    : (preview?.suggestedName ?? defaultName);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (autoName && !nameEdited) setName(autoName);
  }, [autoName, nameEdited]);

  // A Public Git URL with no branch typed previews the repository's default
  // branch; show it in the field once the preview names it (w4/532). Once
  // per repository, so clearing the field to type another branch sticks.
  // Only on the Public Git tab, for its own settled preview: a tab switch
  // empties the source while the previous URL's preview is still the one in
  // hand, and that preview's branch must not land on the GitHub tab.
  const defaultBranchFilledFor = useRef("");
  useEffect(() => {
    if (
      tab === "git" &&
      sourceRepo !== "" &&
      !previewLoading &&
      branch === "" &&
      preview?.branch &&
      defaultBranchFilledFor.current !== sourceRepo
    ) {
      defaultBranchFilledFor.current = sourceRepo;
      setBranch(preview.branch);
    }
  }, [tab, sourceRepo, previewLoading, branch, preview?.branch]);

  const branchOptions = useMemo(
    () => branches.map((b) => ({ value: b, label: b })),
    [branches],
  );

  const sourceValid = sourceRepo !== "";
  const { reviewedAsNew, previewConflictOnly, previewBlocks } =
    reviewVerdict(preview);
  // Names are unique whatever their case, as bex-api compares them.
  const nameTaken = taken !== null && name.trim().toLowerCase() === taken.field;
  const { canSubmit, blockedReason } = deployReadiness(
    {
      sourceValid,
      name,
      nameTaken,
      branch,
      busy,
      previewLoading,
      previewBlocks,
    },
    t,
  );
  const nameDescriptionId = useId();

  const prompts = useSecretPrompts(preview?.validation?.plan);

  async function handleCreate(confirmation?: string) {
    const suppliedValues = prompts.hasPerServicePrompts
      ? prompts.requiredPrompts
          .map((v) => ({
            serviceName: v.serviceName,
            key: v.key,
            value: envVarValues[envVarStateKey(v.serviceName, v.key)] ?? "",
          }))
          .filter((entry) => entry.value !== "")
      : prompts.legacyPromptKeys
          .map((key) => ({ key, value: envVarValues[key] ?? "" }))
          .filter((entry) => entry.value !== "");
    const result = await create(
      sourceRepo,
      branch.trim(),
      path.trim() || "render.yaml",
      name.trim(),
      confirmation,
      suppliedValues,
      // When the suffixed review could not be loaded, the create still makes
      // a separate set, under a suffix bex-api chooses: it must never manage
      // the existing resources the first review found.
      reviewedAsNew || matchesExisting
        ? {
            existingResources: "create_new",
            resourceSuffix: reviewedAsNew?.resourceSuffix ?? null,
          }
        : undefined,
    );
    if (result.status === "confirmation_required") {
      setPendingConfirmation(result);
      return;
    }
    if (result.status === "name_taken") {
      setPendingConfirmation(null);
      setTaken({ field: name.trim().toLowerCase(), name: result.name });
      // The field is far above Deploy; without this the refusal is unseen.
      nameInput.current?.focus();
      return;
    }
    if (result.status === "success") {
      setPendingConfirmation(null);
      void navigate({
        to: "/blueprints/$blueprintId",
        params: { blueprintId: result.blueprint.id },
      });
    }
  }

  // w2/m97 t002: every fetch failure used to render as "Blueprint file not
  // found" with the backend's raw text underneath. The backend now classifies,
  // so the page picks its own title and body per reason and never renders
  // preview.error verbatim.
  const failed = preview != null && !preview.found;
  const invalidPathMessage =
    failed && preview.reason === "invalid_path"
      ? // The two approvedBlueprintPath refusals, told apart by which rule the
        // path breaks — checked here rather than by matching the server's prose.
        /\.ya?ml$/.test(path.trim())
        ? t("blueprints.previewInvalidPathShape")
        : t("blueprints.previewInvalidPathExtension")
      : null;

  return (
    <DashboardLayout>
      <PageFrame
        width="standard"
        header={
          <PageHeader
            title={t("blueprints.createTitle")}
            description={t("blueprints.createDescription")}
          />
        }
        footer={
          <CreateActionBar
            submitLabel={t("blueprints.createAction")}
            onSubmit={() => void handleCreate()}
            canSubmit={canSubmit}
            busy={busy}
            cancelLabel={t("blueprints.createCancel")}
            onCancel={() => void navigate({ to: "/blueprints" })}
            blocked={blockedReason ? { reason: blockedReason } : null}
            // The file is reviewed again on every branch or path edit.
            reserve={
              sourceValid ? t("blueprints.createBlockedReviewing") : null
            }
          />
        }
      >
        <CreateForm>
          <CreateField label={t("blueprints.createSourceTitle")}>
            <ServiceSourcePicker
              titleKey={null}
              primed
              idPrefix="bp"
              tab={tab}
              onTabChange={(next) => {
                const draft =
                  tab === "git" ? { gitUrl, branch } : gitBranchDraft;
                setGitBranchDraft(draft);
                setTab(next);
                setSelectedRepo(null);
                setBranch(
                  next === "git" && draft?.gitUrl === gitUrl
                    ? draft.branch
                    : "",
                );
              }}
              selectedRepo={selectedRepo}
              onSelectRepo={setSelectedRepo}
              gitUrl={gitUrl}
              onGitUrlChange={setGitUrl}
            />
          </CreateField>

          <BlueprintNameField
            name={name}
            onChange={(value) => {
              setName(value);
              setNameEdited(value !== "");
            }}
            inputRef={nameInput}
            nameTaken={nameTaken}
            taken={taken}
            descriptionId={nameDescriptionId}
          />

          {/* The Combobox names itself (ariaLabel), so the label has no `for`. */}
          <CreateField
            label={t("blueprints.createBranchLabel")}
            description={t("blueprints.createBranchHint")}
          >
            <Combobox
              options={branchOptions}
              value={branch}
              onValueChange={setBranch}
              placeholder={t("blueprints.createBranchPlaceholder")}
              ariaLabel={t("blueprints.createBranchLabel")}
              allowCustom
              className={CREATE_INPUT_CLASS}
            />
          </CreateField>

          {/* w2/m97 t002: an invalid path is this field's problem, not a
              "Blueprint file not found" panel down the page. */}
          <CreateTextField
            id="bp-path"
            label={t("blueprints.createPathLabel")}
            description={t("blueprints.createPathHint")}
            value={path}
            onChange={setPath}
            placeholder={t("blueprints.createPathPlaceholder")}
            error={invalidPathMessage ?? undefined}
          />

          <CreateSection title={t("blueprints.previewTitle")}>
            <BlueprintReview
              sourceValid={sourceValid}
              sourceRepo={sourceRepo}
              branch={branch}
              path={path}
              preview={preview}
              previewLoading={previewLoading}
              previewError={previewError}
              refetchPreview={refetchPreview}
              failed={failed}
              invalidPathMessage={invalidPathMessage}
              reviewedAsNew={reviewedAsNew}
              previewConflictOnly={previewConflictOnly}
              secrets={{
                prompts,
                envVarValues,
                setEnvVarValues,
                secretIdPrefix,
              }}
            />
          </CreateSection>
        </CreateForm>
      </PageFrame>

      <BlueprintConfirmationDialog
        pending={pendingConfirmation}
        actionLabel={t("blueprints.createAction")}
        busy={busy}
        onDismiss={() => setPendingConfirmation(null)}
        onConfirm={(confirmation) => handleCreate(confirmation)}
      />
    </DashboardLayout>
  );
}
