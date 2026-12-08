import { useEffect, useId, useMemo, useRef, useState } from "react";
import { useBlocker, useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import {
  AlertTriangle,
  Check,
  ChevronDown,
  Copy,
  Download,
  Eye,
  EyeOff,
  FileCode2,
  FilePlus2,
  FileUp,
  FoldVertical,
  Layers3,
  Loader2,
  Pencil,
  Plus,
  RotateCw,
  ShieldAlert,
  Sparkles,
  Trash2,
  Undo2,
  UnfoldVertical,
} from "lucide-react";
import { cn } from "@/common/lib/utils/utils";
import { PanelCenteredState } from "@/common/components/panel-states";
import { SectionErrorNotice } from "@/features/services/components/section-error-notice";
import { Button, buttonVariants } from "@/common/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { AutoTextarea } from "@/common/components/ui/auto-textarea";
import { Badge } from "@/common/components/ui/badge";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  ENV_CARD_ACTION_CLASS,
  ENV_CARD_DESCRIPTION_CLASS,
  ENV_CARD_HEADER_CLASS,
  ENV_LIST_CLASS,
  ENV_EMPTY_ACTION_CLASS,
  ENV_EMPTY_BODY_CLASS,
  ENV_EMPTY_CLASS,
  ENV_EMPTY_TITLE_CLASS,
  ENV_LIST_FULL_ROW_CLASS,
  ENV_LIST_ROWS_CAPPED_CLASS,
  ENV_LIST_ROWS_CLASS,
  ENV_LIST_TOGGLE_CLASS,
  ENV_ROW_ACTIONS_CLASS,
  ENV_ROW_CLASS,
  ENV_ROW_NAME_CLASS,
  ENV_ROW_VALUE_CLASS,
  EnvListHead,
  EnvListSkeleton,
} from "@/features/services/components/env-rows-skeleton";
import {
  ENV_EMPTY_ACTIONS,
  REPRESENTATIVE_ENV_ROWS,
} from "@/features/services/lib/env-lists";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCopyToClipboard } from "@/common/hooks/use-copy-to-clipboard";
import {
  hasGraphQLErrorCode,
  mutationErrorMessage,
  type RefusalKind,
} from "@/common/lib/graphql-error";
import { useReauthDraft } from "@/common/hooks/use-reauth-draft";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  useEnvVarKeys,
  useRevealEnvVar,
} from "@/features/services/hooks/use-env-vars";
import {
  useRevealSecretFile,
  useSecretFileNames,
} from "@/features/services/hooks/use-secret-files";
import { useEnvironmentDraftSave } from "@/features/services/hooks/use-environment-draft-save";
import {
  useCompactEnvLists,
  type CompactEnvList,
  type EnvListKind,
} from "@/features/services/hooks/use-compact-env-lists";
import { classifySecretStoreError } from "@/features/services/lib/secret-store";
import {
  MAX_SECRET_FILE_READ_BYTES,
  NO_ENVIRONMENT_EDIT,
  admitUploadedFiles,
  type SkippedUpload,
  createEnvironmentDraft,
  editDraft,
  endEdit,
  environmentDraftPatch,
  isDraftValid,
  startEdit,
  type DraftValidation,
  isEmptyNewRow,
  isNewDraftRow,
  MASKED_VALUE,
  reidentifyDraft,
  validateEnvironmentDraft,
  withLoadedContent,
  withLoadedValue,
  withoutLoadedValues,
  type EnvDraftRow,
  type EnvironmentDraft,
  type SecretFileDraftRow,
  type EnvironmentPatchInput,
} from "@/features/services/lib/environment-draft";
import { generateEnvValue } from "@/features/services/lib/generate-env-value";
import { isManifestManaged } from "@/features/services/types";
import {
  downloadEnvFile,
  formatEnvExport,
} from "@/features/services/lib/env-export";
import {
  takeDotenvPaste,
  type DotenvEntry,
} from "@/features/services/lib/dotenv-import";
import {
  ENV_KEY_MESSAGES,
  ENV_VALUE_MESSAGES,
  SECRET_FILE_NAME_MESSAGES,
} from "@/features/services/lib/environment-rule-messages";
import {
  useSensitiveReveals,
  type RevealKind,
} from "@/features/services/hooks/use-sensitive-reveals";
import { EnvImportDialog } from "./env-import-dialog";
import { SecretFileContentDialog } from "./secret-file-content-dialog";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { newEnvGroupWith } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import {
  SECRET_FILES_DESCRIPTION,
  type SecretFilesAccess,
} from "@/features/services/lib/service-type";
import {
  adminOnlyErrorMessage,
  isAdminOnlyRefusal,
} from "@/features/capabilities/lib/admin-only";
import { PipelineMinutesReason } from "@/features/usage/components/pipeline-minutes-reason";
import { usePipelineMinutesExceeded } from "@/features/usage/hooks/use-pipeline-minutes-exceeded";
import {
  externalUrlKind,
  type ExternalUrlScope,
} from "@/features/services/lib/external-url";
import { ExternalUrlWarning } from "./external-url-warning";
import { OidcRecommendation } from "./oidc-recommendation";
import {
  detectOidcProviders,
  type OidcRow,
} from "@/features/services/lib/oidc-recommendation";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import {
  defaultSaveChoice,
  saveChoices,
  saveModeOf,
  startedLocation,
  targetKind,
  type DeployChoiceStarted,
  type DeployChoiceTarget,
  type EnvironmentSaveChoice,
  type SaveChoiceTarget,
  type TargetKind,
} from "@/features/services/lib/deploy-choices";
import { toastChange } from "@/features/services/lib/change-toast";
import { useOpenStarted } from "@/features/env-groups/hooks/use-open-started";
import { DeployChoiceIcon } from "@/features/services/components/deploy-choice-icon";
import type { ServiceView } from "@/features/services/types";
import { isStaticSiteType } from "@/features/services/lib/service-type";
import { DeployMode } from "@/graphql/schema-types";
import type { en } from "@/i18n";

type SaveChoice = EnvironmentSaveChoice;

// Render's save toast names what it updated and the kind it updated it for
// (`Rce` in its `index` chunk, `j` in `evcommon`, w4/793). Render saves each
// card on its own; bex saves both at once, so a save that changed any
// variable says variables.
const UPDATED_TITLE: Record<
  "envVars" | "secretFiles",
  Record<TargetKind, keyof typeof en>
> = {
  envVars: {
    web: "services.envVarsUpdatedWebService",
    private: "services.envVarsUpdatedPrivateService",
    worker: "services.envVarsUpdatedBackgroundWorker",
    cron: "services.envVarsUpdatedCronJob",
    static: "services.envVarsUpdatedStaticSite",
    unknown: "services.envVarsUpdatedService",
    buildSource: "services.envVarsUpdatedBuildSource",
  },
  secretFiles: {
    web: "services.secretFilesUpdatedWebService",
    private: "services.secretFilesUpdatedPrivateService",
    worker: "services.secretFilesUpdatedBackgroundWorker",
    cron: "services.secretFilesUpdatedCronJob",
    static: "services.secretFilesUpdatedStaticSite",
    unknown: "services.secretFilesUpdatedService",
    buildSource: "services.secretFilesUpdatedBuildSource",
  },
};

function updatedTitle(
  patch: EnvironmentPatchInput,
  target: DeployChoiceTarget | undefined,
) {
  const what =
    patch.envVars.length === 0 && patch.secretFiles.length > 0
      ? "secretFiles"
      : "envVars";
  return UPDATED_TITLE[what][target ? targetKind(target) : "unknown"];
}

// Spelled out rather than assembled from the kind, so every key is greppable
// and a new RefusalKind fails to compile instead of rendering its own key.
const ENV_ERROR_COPY: Record<RefusalKind, { title: string; body: string }> = {
  generic: { title: "services.envErrorTitle", body: "services.envErrorBody" },
  forbidden: {
    title: "services.envForbiddenTitle",
    body: "services.envForbiddenBody",
  },
  unavailable: {
    title: "services.envUnavailableTitle",
    body: "services.envUnavailableBody",
  },
};
// The Secret Files card says what failed in its own words: a refused or
// unconfigured store names files, not variables.
const FILES_ERROR_COPY: Record<RefusalKind, { title: string; body: string }> = {
  generic: {
    title: "services.secretFilesErrorTitle",
    body: "services.secretFilesErrorBody",
  },
  forbidden: {
    title: "services.envForbiddenTitle",
    body: "services.secretFilesForbiddenBody",
  },
  unavailable: {
    title: "services.secretFilesUnavailableTitle",
    body: "services.envUnavailableBody",
  },
};

export function ServiceEnvironmentEditor({
  serviceId,
  serviceName,
  service,
  dockerBuild = false,
  secretFilesAccess = "default",
  externalUrlScope,
}: {
  serviceId: string;
  /** Download .env saves `<name>.env` (w4/771); until it loads, the id. */
  serviceName?: string;
  /**
   * The service as the page's cached read has it, so no second query: its
   * kind, source, Auto-Deploy and suspension pick the save choices and the
   * main one, as Render's do (w1/m700). Until it loads the editor offers one
   * plain Save, which deploys nothing.
   */
  service?: Pick<
    ServiceView,
    "type" | "repo" | "imagePath" | "buildSourceId" | "autoDeploy" | "suspended"
  > | null;
  /**
   * The service builds from a Dockerfile (isDockerBuild). A Docker build also
   * gets each secret file in the root of its build context, as on Render,
   * where `COPY . .` bakes it into the image; the file dialog says so and
   * names .dockerignore (w8/253).
   */
  dockerBuild?: boolean;
  /**
   * When the service has its secret files (secretFilesAccess): the Secret
   * Files card says so in Render's words (w4/m738).
   */
  secretFilesAccess?: SecretFilesAccess;
  /**
   * The service's workspace and region, when its variables may hold a
   * datastore's External URL to offer the Internal URL for (w1/m699).
   */
  externalUrlScope?: ExternalUrlScope;
}) {
  const env = useEnvVarKeys(serviceId);
  const files = useSecretFileNames(serviceId);
  const revealEnv = useRevealEnvVar(serviceId);
  const revealFile = useRevealSecretFile(serviceId);
  const { save, saving } = useEnvironmentDraftSave();
  const { t } = useTranslations();

  return (
    <EnvironmentEditor
      // A draft belongs to one service: another service starts a fresh editor.
      key={serviceId}
      // The tab's name is the layout's h2; its cards sit under it.
      headingLevel="h3"
      externalUrlScope={externalUrlScope}
      // Render's recommendation shows on a service's cards, and on a static
      // site's only for a member who may not change them: Render turns it
      // off on a static site's editable cards alone (w1/m701, w1/212).
      // Until the service's kind is known the editor reads the providers
      // ahead ("hide"), so the cards wait for the same read whatever the
      // editor later shows.
      oidcRecommendation={
        !service ? "hide" : isStaticSiteType(service.type) ? "readOnly" : "show"
      }
      resourceId={serviceId}
      resourceName={serviceName}
      offerCreateEnvGroup
      copy={{
        secretFilesDescription: t(SECRET_FILES_DESCRIPTION[secretFilesAccess]),
        ...(dockerBuild
          ? {
              secretFileDialogDescription: t(
                "services.secretFileContentDialogDescriptionDocker",
              ),
            }
          : {}),
      }}
      // A suspended service gets no choices, so one plain Save (w1/m700).
      saveTarget={service ? { kind: "service", ...service } : undefined}
      envKeys={env.keys}
      secretFileNames={files.names}
      loading={
        (env.loading && env.keys.length === 0) ||
        (files.loading && files.names.length === 0)
      }
      errorKind={
        classifySecretStoreError(env.error) ??
        classifySecretStoreError(files.error)
      }
      // A protected service's values are an Admin's alone (w8/193), and the
      // refusal says so (w4/m594).
      refusalBody={
        isAdminOnlyRefusal(env.error ?? files.error)
          ? t("capabilities.actionAdminOnly")
          : undefined
      }
      // Both lists read again; a refusal that persists keeps its state.
      onRetry={() => {
        void env.refetch().catch(() => undefined);
        void files.refetch().catch(() => undefined);
      }}
      revealEnv={revealEnv}
      revealFile={revealFile}
      saving={saving}
      save={async (patch, choice) => {
        // A rebuild saves and rebuilds in one call, so the deploy reads as a
        // configuration change (w4/347). It always rebuilds once.
        const { refreshFailed, rolledOut, rolloutError, deployId } = await save(
          serviceId,
          patch,
          choice === "only" ? "save_only" : choice,
        );
        return {
          // A deploying save that changed nothing rolls nothing out; saying a
          // deploy started would be false (w4/216).
          rolledOut,
          // A rebuild that did not start, or a deploy that a suspend landing
          // first kept from starting, keeps the save and says why (w4/793).
          rolloutFailed:
            choice === "rebuild" ? !rolledOut : rolloutError != null,
          rolloutError,
          refreshFailed,
          started: { deployId },
        };
      }}
    />
  );
}

export interface EnvironmentEditorCopy {
  envTitle?: string;
  envDescription?: string;
  envEmptyTitle?: string;
  envEmptyBody?: string;
  secretFilesTitle?: string;
  secretFilesDescription?: string;
  secretFilesEmptyTitle?: string;
  secretFilesEmptyBody?: string;
  /** The secret-file dialog's sentence on where the file is available. */
  secretFileDialogDescription?: string;
}

export interface EnvironmentEditorProps {
  resourceId: string;
  /**
   * The service's, build source's or group's name: Download .env saves
   * `<name>.env`, or `<id>.env` without one, as Render's `${serviceName||id}`
   * (w4/771).
   */
  resourceName?: string;
  envKeys: Array<{ id: string; key: string; managedBy?: string | null }>;
  secretFileNames: Array<{ id: string; name: string }>;
  loading: boolean;
  errorKind: RefusalKind | null;
  /** Read the lists again after a failed read; offered beside the error. */
  onRetry?: () => void;
  revealEnv: (key: string) => Promise<string>;
  revealFile: (name: string) => Promise<string>;
  /**
   * The resource's latest read revision, for a revision-aware resource (an
   * environment group, w4/m161). Edit captures it into the draft as
   * `baseRevision`, and only that captured value reaches `save` — later polls
   * update this prop without moving an open draft's base. `null` means the
   * revision has not been read, so Edit stays unavailable. Leave unset for a
   * service, whose save carries no revision.
   */
  revision?: string | null;
  save: (
    patch: EnvironmentPatchInput,
    choice: SaveChoice,
    baseRevision: string | undefined,
  ) => Promise<{
    /** An environment group's: the services whose deploy started. */
    affectedServiceIds?: readonly string[];
    failedServiceIds?: readonly string[];
    /** A service's or build source's: the deploy or build it asked for started. */
    rolledOut?: boolean | null;
    rolloutFailed?: boolean;
    /** Why bex-api did not start it, when it gave a reason (w4/793). */
    rolloutError?: string | null;
    refreshFailed?: boolean;
    /**
     * The deploy or build the save started, which the page then opens as
     * Render's Environment page does (`startedLocation`, w1/208).
     */
    started?: DeployChoiceStarted;
  }>;
  /**
   * An environment group's: a save whose deploys did not all start offers to
   * start them again. Render offers none after a service's or build source's
   * save, only its warning (w4/793).
   */
  retryRollout?: (choice: Exclude<SaveChoice, "only">) => Promise<boolean>;
  saving: boolean;
  /** Override section copy when the editor is hosted outside a service (w4/067). */
  copy?: EnvironmentEditorCopy;
  /**
   * The cards' heading level: h2 under a page's h1 (an environment group),
   * h3 under a service tab's own h2.
   */
  headingLevel?: "h2" | "h3";
  /**
   * What is saved, which picks Render's save choices, their order and the
   * main button's (w1/m700): a service by its kind and source, a build source
   * ("Save and rebuild", "Save only"), or an environment group. A suspended
   * service, or none, has no choices: one plain Save, which saves only.
   */
  saveTarget?: SaveChoiceTarget;
  /**
   * Why the caller may not change the values now although their role may: an
   * environment group in a protected environment, whose values only an Admin
   * changes (w4/m594), or that check still running. Every write stays
   * disabled with this reason, as for a role that may not create.
   */
  writeBlockedReason?: string;
  /** The same for revealing, copying or exporting a value (w4/m594). */
  revealBlockedReason?: string;
  /**
   * The body a refused read's card shows instead of the role sentence: the
   * resource is in a protected environment, whose values only an Admin reads
   * (w8/193, w4/m594).
   */
  refusalBody?: string;
  /**
   * The Export menu also offers Create environment group, which opens New
   * Environment Group filled with these variables (not the secret files), as
   * a service's and a build source's menu do on Render (w4/m739). An
   * environment group's own menu does not.
   */
  offerCreateEnvGroup?: boolean;
  /**
   * Where the resource runs, when a variable holding the External URL of a
   * datastore there gets Render's warning and Use Internal URL (w1/m699).
   * Only a service's editor passes it, as only Render's service editor
   * passes its region: an environment group or a build source has none.
   */
  externalUrlScope?: ExternalUrlScope;
  /**
   * Render's Managed OIDC recommendation under a card whose rows hold
   * long-lived OpenAI, Anthropic, AWS or Google Cloud credentials (w1/m701),
   * for the providers bex-api enables. "show" draws it (a service that is not
   * a static site, an environment group); "readOnly" draws it only for a
   * member whose role may not change the values, as Render's read-only cards
   * do on a static site, whose editable cards leave it off (w1/212); "hide"
   * still reads the providers while the service's kind is not known yet, so
   * the cards wait for the same read whatever the editor later shows. Left
   * unset (a build source, which Managed OIDC does not reach) reads nothing.
   */
  oidcRecommendation?: "show" | "readOnly" | "hide";
}

/**
 * The staged, masked environment editor shared by services and environment
 * groups. Resource-specific hooks stay in thin wrappers; draft validation,
 * sparse patches, import/export, navigation blocking, and rollout recovery are
 * intentionally one UI contract.
 */
export function EnvironmentEditor({
  resourceId,
  resourceName,
  envKeys,
  secretFileNames,
  loading,
  errorKind,
  onRetry,
  revealEnv,
  revealFile,
  revision,
  save,
  retryRollout,
  saving,
  copy,
  headingLevel = "h2",
  saveTarget,
  writeBlockedReason,
  revealBlockedReason,
  refusalBody,
  offerCreateEnvGroup = false,
  externalUrlScope,
  oidcRecommendation,
}: EnvironmentEditorProps) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const openStarted = useOpenStarted();
  const envTitle = copy?.envTitle ?? t("services.envTitle");
  const envDescription = copy?.envDescription ?? t("services.envDescription");
  const envEmptyTitle = copy?.envEmptyTitle ?? t("services.envEmptyTitle");
  const envEmptyBody = copy?.envEmptyBody ?? t("services.envEmptyBody");
  const secretFilesTitle =
    copy?.secretFilesTitle ?? t("services.secretFilesTitle");
  const secretFilesDescription =
    copy?.secretFilesDescription ?? t("services.secretFilesDescription");
  const secretFilesEmptyTitle =
    copy?.secretFilesEmptyTitle ?? t("services.secretFilesEmptyTitle");
  const secretFilesEmptyBody =
    copy?.secretFilesEmptyBody ?? t("services.secretFilesEmptyBody");
  // The variables the service's Blueprint declares with a value. They edit
  // like any other, as on Render, and say that the next Blueprint sync writes
  // the file's value back (w4/m741).
  const blueprintManagedKeys = useMemo(
    () =>
      new Set(
        envKeys
          .filter(({ managedBy }) => isManifestManaged(managedBy))
          .map(({ key }) => key),
      ),
    [envKeys],
  );
  const capabilities = useCapabilities();
  const { canCreate, canViewSensitive } = capabilities;
  const createDenied = !canCreate || writeBlockedReason != null;
  const sensitiveDenied = !canViewSensitive || revealBlockedReason != null;
  const createReasonKey = capabilities.reasonKey("can_create");
  const sensitiveReasonKey = capabilities.reasonKey("can_view_sensitive");
  const createReason = createReasonKey
    ? t(createReasonKey)
    : writeBlockedReason;
  // A rebuild forces a source build, which the operator refuses while the
  // workspace's pipeline minutes are spent (w3/108): the choice is disabled
  // with Render's notice ahead of any other reason, as Manual Build, Manual
  // Deploy and Trigger Build are. Save and deploy reruns the served build
  // without a source build, so it stays available, as does Save only.
  const minutesSpent = usePipelineMinutesExceeded();
  // A new group is the workspace's, so only the role decides, not a block on
  // writing this resource's values.
  const createGroupReason = createReasonKey ? t(createReasonKey) : undefined;
  const sensitiveReason = sensitiveReasonKey
    ? t(sensitiveReasonKey)
    : revealBlockedReason;
  const writeReasonID = useId();
  const nextID = useRef(0);
  const fileInput = useRef<HTMLInputElement>(null);
  const [editor, setEditor] = useState(NO_ENVIRONMENT_EDIT);
  const draft = editor.draft;
  const setDraft = (
    update: (draft: EnvironmentDraft | null) => EnvironmentDraft | null,
  ) => setEditor((state) => editDraft(state, update));
  // Preserve an in-progress draft across a session-expiry redirect (w3/m80
  // t005): if the session lapses mid-edit, the Apollo auth link hard-navigates
  // to login and this component unmounts — the draft is mirrored to
  // sessionStorage so sign-in returns the user to their exact unsaved edits.
  // Destructured so the stable callbacks (not the fresh wrapper object) drive
  // the effects below.
  const {
    save: persistDraft,
    clear: clearPersistedDraft,
    consumeRestored,
  } = useReauthDraft<EnvironmentDraft>(`env:${resourceId}`);
  const [restoredDraft, setRestoredDraft] = useState(false);
  const revealFailed = (kind: RevealKind, err: unknown) =>
    toast.error(
      isAdminOnlyRefusal(err)
        ? t("capabilities.actionAdminOnly")
        : t(
            kind === "env"
              ? "services.envRevealError"
              : "services.secretFileLoadError",
          ),
    );
  const reveals = useSensitiveReveals(
    { env: revealEnv, file: revealFile },
    revealFailed,
  );
  const [importOpen, setImportOpen] = useState(false);
  const [contentRowID, setContentRowID] = useState<string | null>(null);
  const [saveError, setSaveError] = useState(false);
  const [pendingChoice, setPendingChoice] = useState<Exclude<
    SaveChoice,
    "only"
  > | null>(null);
  // Render's save choices for what is saved, and the one the main button
  // runs: the default until the owner picks another from the menu, which runs
  // it at once and stays on the button, as Render's does (w1/m700).
  const choices = saveTarget ? saveChoices(saveTarget) : [];
  const [picked, setPicked] = useState<DeployMode | null>(null);
  const defaultChoice = saveTarget
    ? defaultSaveChoice(saveTarget, choices)
    : DeployMode.NoDeploy;
  const mainChoice =
    choices.find((choice) => choice.id === picked) ??
    choices.find((choice) => choice.id === defaultChoice);
  const modeOf = (id: DeployMode): SaveChoice =>
    saveTarget ? saveModeOf(saveTarget, id) : "only";
  // Render's notice on a choice that would build while the minutes are spent.
  const minutesReason = (id: DeployMode) =>
    minutesSpent && modeOf(id) === "rebuild" ? (
      <PipelineMinutesReason />
    ) : undefined;
  const mainBlocked = mainChoice ? minutesReason(mainChoice.id) : undefined;
  const [exporting, setExporting] = useState(false);
  // The saved values and file contents Edit is loading, each
  // `<session>:<row id>`: a row has one load at a time, which everything that
  // asks for it shares (Render's `z` skips a row loading or loaded, w1/207),
  // and the state draws its spinner.
  const rowLoads = useRef(new Map<string, Promise<string | null>>());
  const [loadingRows, setLoadingRows] = useState<readonly string[]>([]);
  const loadKey = (rowID: string) => `${editor.session}:${rowID}`;
  // The edit still on screen: none once the editor is gone.
  const liveSession = useRef<number | null>(null);
  useEffect(() => {
    liveSession.current = editor.session;
    return () => {
      liveSession.current = null;
    };
  }, [editor.session]);

  // Each list's rows as its card shows them, a staged delete and a new row
  // included: Render's compact lists count the same (w1/178).
  const envRowCount = (draft ? draft.envVars : envKeys).length;
  const fileRowCount = (draft ? draft.secretFiles : secretFileNames).length;
  const lists = useCompactEnvLists(editor.session, draft !== null, {
    env: envRowCount,
    files: fileRowCount,
  });
  // Each list's rows as its card draws them out of Edit, loading or ready: a
  // list read draws its own count, from Apollo's cache too after an earlier
  // visit, so the card keeps its height when the page is ready; a list not
  // read yet draws the representative count (w1/211).
  const readRows = {
    env:
      loading && envKeys.length === 0
        ? REPRESENTATIVE_ENV_ROWS.env
        : envKeys.length,
    files:
      loading && secretFileNames.length === 0
        ? REPRESENTATIVE_ENV_ROWS.files
        : secretFileNames.length,
  };

  const validation = useMemo(
    () => (draft ? validateEnvironmentDraft(draft) : { env: {}, files: {} }),
    [draft],
  );
  const patch = useMemo(
    () =>
      draft ? environmentDraftPatch(draft) : { envVars: [], secretFiles: [] },
    [draft],
  );
  const dirty = patch.envVars.length > 0 || patch.secretFiles.length > 0;
  const busy = saving;
  // Render's OIDC recommendation (w1/m701): each card's rows as the editor
  // holds them, a value only once typed or revealed, judged here in the
  // browser and never sent anywhere. A card waits for the enabled providers
  // with its rows, so the banner arrives with them.
  const oidc = useOidcRecommendedProviders(oidcRecommendation === undefined);
  const cardsLoading = loading || oidc.loading;
  const recommendOidc =
    (oidcRecommendation === "show" ||
      (oidcRecommendation === "readOnly" &&
        capabilities.denied("can_create"))) &&
    oidc.providers.length > 0;
  const oidcFound = (rows: readonly OidcRow[], isFile: boolean) =>
    detectOidcProviders(rows, { isFile }).filter((provider) =>
      oidc.providers.includes(provider),
    );
  const shownValue = (kind: RevealKind, name: string) =>
    sensitiveDenied ? null : (reveals.value(kind, name) ?? null);
  // The draft as the cards show it: a member who may no longer read values
  // loses the ones loaded to show them, as the read view's reveals are lost.
  const shownDraft = useMemo(
    () => (draft && sensitiveDenied ? withoutLoadedValues(draft) : draft),
    [draft, sensitiveDenied],
  );
  const envOidc = recommendOidc
    ? oidcFound(
        shownDraft
          ? shownDraft.envVars
          : envKeys.map(({ key }) => ({ key, value: shownValue("env", key) })),
        false,
      )
    : [];
  const filesOidc = recommendOidc
    ? oidcFound(
        shownDraft
          ? shownDraft.secretFiles.map(({ name, content, deleted }) => ({
              key: name,
              value: content,
              deleted,
            }))
          : secretFileNames.map(({ name }) => ({
              key: name,
              value: shownValue("file", name),
            })),
        true,
      )
    : [];
  // Menu items mirror their trigger's disabled state; see AddVariableMenu.
  // Nothing to export is not an export: an empty list disables it too.
  const exportDisabled =
    loading ||
    Boolean(errorKind) ||
    exporting ||
    sensitiveDenied ||
    envKeys.length === 0;
  const saveDisabled =
    !dirty || !isDraftValid(validation) || busy || createDenied;
  const blocker = useBlocker({
    shouldBlockFn: () => dirty,
    enableBeforeUnload: dirty,
    withResolver: true,
  });

  // Restore a draft this tab left unsaved, by a reload or a session expiry
  // (the banner names neither, w4/337) — once, in an effect
  // (not a render initializer) so the client's first render still matches the
  // draft-less SSR output and there's no hydration mismatch.
  useEffect(() => {
    const saved = consumeRestored();
    if (!saved) return;
    // Re-key through THIS mount's allocator before adopting. The stored ids
    // were allocated by the previous mount, whose counter is gone; reinstating
    // them verbatim let the next added row collide with a restored one, and
    // `updateRow` acts on every row whose id matches — so one edit rewrote two
    // rows and one delete removed two (w4/139). Reading the ref here is safe:
    // this is an effect, not render.
    const fresh = reidentifyDraft(saved, () => nextID.current++);
    setEditor((state) => (state.draft ? state : startEdit(state, fresh)));
    setRestoredDraft(true);
  }, [consumeRestored]);

  // Mirror the live draft to sessionStorage while it holds unsaved changes, and
  // drop it the moment there's nothing to preserve (saved, cancelled, or clean).
  // Reuses the render-scope `dirty` rather than rebuilding the patch here. A
  // value loaded only to be shown stays out: storage holds what was typed.
  useEffect(() => {
    if (draft && dirty) persistDraft(withoutLoadedValues(draft));
    else clearPersistedDraft();
  }, [draft, dirty, persistDraft, clearPersistedDraft]);

  // What a save started opens once the editor has left Edit, after the
  // effects above: by then the unsaved-changes blocker lets the page go and
  // the kept draft is gone (w1/208).
  const openAfterSave = useRef<(() => void) | null>(null);
  useEffect(() => {
    if (draft) return;
    const open = openAfterSave.current;
    openAfterSave.current = null;
    open?.();
  }, [draft]);

  const editUnavailable =
    loading || Boolean(errorKind) || createDenied || revision === null;

  function beginEdit() {
    if (editUnavailable) return;
    const fresh = createEnvironmentDraft(
      envKeys.map((entry) => entry.key),
      secretFileNames.map((entry) => entry.name),
      blueprintManagedKeys,
      (key) => shownValue("env", key),
      (name) => shownValue("file", name),
    );
    // Captured with the names snapshot, in the same click: the draft's base is
    // the state the user saw when they chose Edit, never a later poll (w4/m161).
    setEditor((state) =>
      startEdit(state, revision ? { ...fresh, baseRevision: revision } : fresh),
    );
    setSaveError(false);
    setRestoredDraft(false); // a fresh edit, not one recovered from a redirect
  }

  // Deleting a row that was never saved and has nothing in it drops it
  // outright. Any other row is only staged, struck through with Undo, as
  // Render's Delete marks it with Restore (w4/776): the save sends the delete
  // for a saved row and leaves a new one out.
  function updateRow<K extends "envVars" | "secretFiles">(
    list: K,
    id: string,
    update: Partial<EnvironmentDraft[K][number]>,
  ) {
    if (createDenied) return;
    setDraft((current) =>
      current
        ? {
            ...current,
            [list]: (
              current[list] as Array<EnvironmentDraft[K][number]>
            ).flatMap((row) =>
              row.id !== id
                ? [row]
                : isEmptyNewRow(row) && update.deleted
                  ? []
                  : [{ ...row, ...update }],
            ),
          }
        : current,
    );
  }

  // Loads what a saved row holds into the draft, where it can be changed. One
  // audited reveal per row and edit: none for a row loading or loaded. It
  // answers null, and leaves the draft alone, when the read failed or the edit
  // that asked has ended.
  function loadRow(
    rowID: string,
    reveal: () => Promise<string>,
    put: typeof withLoadedValue,
    onError?: (err: unknown) => void,
  ): Promise<string | null> {
    const { session } = editor;
    const load = loadKey(rowID);
    const pending = rowLoads.current.get(load);
    if (pending) return pending;
    const started = reveal()
      .then((value) => {
        if (liveSession.current !== session) return null;
        setEditor((state) =>
          state.session === session
            ? editDraft(state, (current) =>
                current ? put(current, rowID, value) : current,
              )
            : state,
        );
        return value;
      })
      .catch((err: unknown) => {
        onError?.(err);
        return null;
      })
      .finally(() => {
        rowLoads.current.delete(load);
        setLoadingRows((loads) => loads.filter((other) => other !== load));
      });
    rowLoads.current.set(load, started);
    setLoadingRows((loads) => [...loads, load]);
    return started;
  }

  // A variable's value, as Render's editor loads it on Show, on Copy and on
  // focusing the row's key or masked value (w1/207, w1/255).
  function loadValue(row: EnvDraftRow): Promise<string | null> {
    const key = row.originalKey;
    if (row.value != null) return Promise.resolve(row.value);
    if (sensitiveDenied || key == null) return Promise.resolve(null);
    return loadRow(
      row.id,
      () => revealEnv(key),
      withLoadedValue,
      (err) => revealFailed("env", err),
    );
  }

  // A secret file's contents, which Render's editor loads on focusing its name
  // as well as on opening them (w1/255).
  function loadContent(
    row: SecretFileDraftRow,
    onError?: (err: unknown) => void,
  ): Promise<string | null> {
    const name = row.originalName;
    if (row.content != null) return Promise.resolve(row.content);
    if (sensitiveDenied || name == null) return Promise.resolve(null);
    return loadRow(row.id, () => revealFile(name), withLoadedContent, onError);
  }

  // `entering`: called in the same click as beginEdit, before the draft it
  // starts has rendered, so the row is added to whatever draft is current.
  function addVariable(generated = false, entering = false) {
    if ((!draft && !entering) || createDenied) return;
    const id = `new-env:${nextID.current++}`;
    const value = generated ? generateEnvValue() : "";
    setDraft((current) => {
      if (!current) return current;
      // Trimmed, as validation and the save patch compare keys: a padded
      // " NEW_SECRET " already holds the name (w4/286).
      const existing = new Set(current.envVars.map((row) => row.key.trim()));
      let key = generated ? "NEW_SECRET" : "";
      let suffix = 2;
      while (key && existing.has(key)) key = `NEW_SECRET_${suffix++}`;
      return {
        ...current,
        envVars: [
          ...current.envVars,
          {
            id,
            originalKey: null,
            key,
            value,
            valueChanged: true,
            deleted: false,
          },
        ],
      };
    });
  }

  // Every entry becomes a row of its own, a key the draft already holds
  // included, as Render's editor adds them (w4/772); the duplicate rule then
  // marks each repeat until one is removed.
  function variableRows(entries: DotenvEntry[]): EnvDraftRow[] {
    return entries.map((entry) => ({
      id: `import-env:${nextID.current++}`,
      originalKey: null,
      key: entry.key,
      value: entry.value,
      valueChanged: true,
      deleted: false,
    }));
  }

  // Render's `ADD_MANY` first drops the new rows nothing was typed into.
  function importVariables(entries: DotenvEntry[]) {
    if (createDenied) return;
    setDraft((current) =>
      current
        ? {
            ...current,
            envVars: [
              ...current.envVars.filter((row) => !isEmptyNewRow(row)),
              ...variableRows(entries),
            ],
          }
        : current,
    );
  }

  // A .env pasted into a Key or File name field adds its variables, or files
  // named by their keys, and then deletes the row pasted into as Delete does
  // (an empty new row at once, any other staged), as on Render (w4/m739,
  // w4/772, w4/776).
  function pasteVariables(rowID: string, entries: DotenvEntry[]) {
    if (createDenied) return;
    setDraft((current) =>
      current
        ? {
            ...current,
            envVars: [...current.envVars, ...variableRows(entries)],
          }
        : current,
    );
    updateRow("envVars", rowID, { deleted: true });
  }

  function pasteFiles(rowID: string, entries: DotenvEntry[]) {
    if (createDenied) return;
    setDraft((current) =>
      current
        ? {
            ...current,
            secretFiles: [
              ...current.secretFiles,
              ...entries.map((entry) => ({
                id: `import-file:${nextID.current++}`,
                originalName: null,
                name: entry.key,
                content: entry.value,
                contentChanged: true,
                deleted: false,
              })),
            ],
          }
        : current,
    );
    updateRow("secretFiles", rowID, { deleted: true });
  }

  function addSecretFile() {
    if (createDenied) return;
    setDraft((current) =>
      current
        ? {
            ...current,
            secretFiles: [
              ...current.secretFiles,
              {
                id: `new-file:${nextID.current++}`,
                originalName: null,
                name: "",
                content: "",
                contentChanged: true,
                deleted: false,
              },
            ],
          }
        : current,
    );
  }

  async function uploadFiles(selected: FileList | null) {
    if (!selected || !draft || createDenied) return;
    const { session } = editor;
    const decoded: SecretFileDraftRow[] = [];
    const skipped: SkippedUpload[] = [];
    for (const file of Array.from(selected)) {
      // Render's Upload files takes the file as it is: a name that breaks the
      // rule, or contents past the 1 MiB limit, become a row the rules mark,
      // fixed before Save (w4/792, w4/800; w4/628 skipped both). Only a file
      // too large to read into memory is left out.
      const name = file.name;
      if (file.size > MAX_SECRET_FILE_READ_BYTES) {
        skipped.push({ fileName: name, reason: "size" });
        continue;
      }
      try {
        // Secret files travel as JSON strings, so only UTF-8 text survives:
        // file.text() would silently swap every invalid byte for U+FFFD and
        // save a mangled keystore (w8/029). A strict decode refuses it.
        // ignoreBOM keeps a leading byte-order mark as content: the default
        // drops it, so the stored file would differ from the one selected
        // (w4/285).
        const content = new TextDecoder("utf-8", {
          fatal: true,
          ignoreBOM: true,
        }).decode(await file.arrayBuffer());
        if (content.includes("\0")) {
          skipped.push({ fileName: name, reason: "encoding" });
          continue;
        }
        decoded.push({
          id: `upload-file:${nextID.current++}`,
          originalName: null,
          name,
          content,
          contentChanged: true,
          deleted: false,
        });
      } catch {
        skipped.push({ fileName: name, reason: "encoding" });
      }
    }
    setEditor((state) => admitUploadedFiles(state, session, decoded, skipped));
  }

  async function exportEnvironment(kind: "copy" | "download" | "group") {
    if (sensitiveDenied || (kind === "group" && !canCreate)) return;
    setExporting(true);
    try {
      const values = await Promise.all(
        envKeys.map(async ({ key }) => ({ key, value: await revealEnv(key) })),
      );
      if (kind === "group") {
        // In the navigation's state, never the URL (w4/m739).
        void navigate(newEnvGroupWith({ envVars: values }));
        return;
      }
      const formatted = formatEnvExport(values);
      if (kind === "copy") {
        await navigator.clipboard.writeText(formatted);
        toast.success(t("services.envCopySuccess"));
      } else {
        // Render's download ends with a newline; its copy does not. Its file
        // is named after the resource, and the toast names the file (w4/771).
        const file = `${resourceName || resourceId}.env`;
        downloadEnvFile(file, `${formatted}\n`);
        toast.success(t("services.envExportSuccess", { file }));
      }
    } catch {
      toast.error(t("services.envExportError"));
    } finally {
      setExporting(false);
    }
  }

  async function commit(mode: DeployMode) {
    if (createDenied || !draft || !dirty || !isDraftValid(validation)) return;
    const choice = modeOf(mode);
    setSaveError(false);
    // A revision-aware draft with no base was stored before drafts carried one.
    // Sending it with today's revision would overwrite whatever changed since,
    // and sending none would be an unchecked write — so it stays visible but
    // cannot save until the user discards it and edits afresh (w4/m161).
    if (revision !== undefined && !draft.baseRevision) {
      setSaveError(true);
      toast.error(t("services.environmentDraftStale"));
      return;
    }
    // Render opens what a save started only while the owner is still on the
    // page they saved from (`captureStartPath`, `isSamePath`, w1/208).
    const open = openStarted();
    let result: Awaited<ReturnType<EnvironmentEditorProps["save"]>>;
    try {
      result = await save(patch, choice, draft.baseRevision);
    } catch (err) {
      // The draft and its base survive a refusal. A revision conflict is never
      // retried with a fresher token: the user decides what to keep.
      setSaveError(true);
      toast.error(
        hasGraphQLErrorCode(err, "ENV_GROUP_REVISION_CONFLICT")
          ? t("services.environmentDraftStale")
          : adminOnlyErrorMessage(err, t("services.environmentSaveError"), t),
      );
      return;
    }

    const to =
      saveTarget && saveTarget.kind !== "envGroup"
        ? startedLocation(saveTarget, resourceId, mode, result.started)
        : null;
    if (to) openAfterSave.current = () => open(to);
    // The save committed even if a follow-up read or deploy failed. Retrying
    // that follow-up must not reapply the accepted secret patch.
    setEditor(endEdit);
    reveals.clear();
    if (result.refreshFailed) {
      toast.warning(t("services.environmentSavedRefreshFailed"));
    }
    const rolloutFailed =
      choice !== "only" &&
      Boolean(result.rolloutFailed || result.failedServiceIds?.length);
    if (saveTarget?.kind !== "envGroup") {
      // Render's toast (`Rce`): what was updated for this kind, then what
      // the choice started, or a warning kept until dismissed when bex-api
      // refused it. Render offers no retry (w4/793).
      const title = t(updatedTitle(patch, saveTarget));
      const triggers =
        choices.find((option) => option.id === mode)?.triggers ?? null;
      if (rolloutFailed) {
        toastChange(t, title, triggers, result.rolloutError ?? "");
      } else if (!result.refreshFailed) {
        toastChange(t, title, result.rolledOut ? triggers : null, null);
      }
      return;
    }
    if (rolloutFailed && retryRollout) {
      setPendingChoice(choice);
      return;
    }
    // An environment group's save keeps bex's own words and its retry until
    // w4/801 gives it Render's.
    if (choice !== "rebuild" && !result.refreshFailed) {
      const deployed =
        choice === "deploy" && Boolean(result.affectedServiceIds?.length);
      toast.success(
        deployed
          ? t("services.environmentSaveDeploySuccess")
          : t("services.environmentSaveOnlySuccess"),
      );
    }
    setPendingChoice(null);
  }

  async function retryDeploy() {
    if (!pendingChoice || createDenied || !retryRollout) return;
    // retryRollout may reject (e.g. a dropped connection); say so and keep
    // the retry button in place.
    try {
      if (await retryRollout(pendingChoice)) {
        setPendingChoice(null);
      }
    } catch (err) {
      toast.error(mutationErrorMessage(err, t("services.triggerDeployError")));
    }
  }

  const contentRow = shownDraft?.secretFiles.find(
    (row) => row.id === contentRowID,
  );

  // A fresh read for the read view's Copy, null when it could not.
  async function readFresh(kind: RevealKind, name: string) {
    if (sensitiveDenied) return null;
    try {
      return await (kind === "env" ? revealEnv(name) : revealFile(name));
    } catch (err) {
      revealFailed(kind, err);
      return null;
    }
  }

  return (
    <div className="space-y-6">
      {pendingChoice ? (
        <Alert>
          <RotateCw />
          <AlertTitle>
            {t("services.environmentSavedDeployFailedTitle")}
          </AlertTitle>
          <AlertDescription>
            <p>{t("services.environmentSavedDeployFailedBody")}</p>
            <Button
              size="sm"
              variant="outline"
              disabled={saving || createDenied}
              onClick={() => void retryDeploy()}
            >
              {saving ? <Loader2 className="animate-spin" /> : <RotateCw />}
              {t("services.environmentRetryDeploy")}
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}

      {restoredDraft && draft ? (
        <Alert>
          <Undo2 />
          <AlertTitle>{t("services.environmentRestoredTitle")}</AlertTitle>
          <AlertDescription>
            <p>{t("services.environmentRestoredBody")}</p>
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                setEditor(endEdit);
                setRestoredDraft(false);
              }}
            >
              {t("services.environmentRestoredDiscard")}
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}

      {draft && createDenied ? (
        <p
          id={writeReasonID}
          className="text-muted-foreground text-sm"
          role="status"
        >
          {createReason}
        </p>
      ) : null}

      <EnvironmentSection
        headingLevel={headingLevel}
        skeletonRows={readRows.env}
        title={envTitle}
        description={envDescription}
        empty={{
          title: envEmptyTitle,
          body: envEmptyBody,
          // Read mode's way in, as the Secret Files card's empty state has:
          // Edit with one blank row already added.
          action: !draft
            ? {
                list: "env",
                reason: createReason,
                disabled: editUnavailable,
                onClick: () => {
                  beginEdit();
                  addVariable(false, true);
                },
              }
            : undefined,
        }}
        error={
          errorKind
            ? {
                kind: errorKind,
                title: t(ENV_ERROR_COPY[errorKind].title),
                body:
                  (errorKind === "forbidden" ? refusalBody : undefined) ??
                  t(ENV_ERROR_COPY[errorKind].body),
                onRetry,
              }
            : undefined
        }
        head={{
          name: t("services.envColKey"),
          value: t("services.envColValue"),
        }}
        loading={cardsLoading}
        after={
          envOidc.length > 0 ? <OidcRecommendation providers={envOidc} /> : null
        }
        action={
          <>
            <DropdownMenu>
              <PermissionTooltip reason={sensitiveReason}>
                <DropdownMenuTrigger asChild>
                  <Button size="sm" variant="outline" disabled={exportDisabled}>
                    {exporting ? (
                      <Loader2 className="animate-spin" />
                    ) : (
                      <Download />
                    )}
                    {t("services.envExport")}
                    <ChevronDown />
                  </Button>
                </DropdownMenuTrigger>
              </PermissionTooltip>
              <DropdownMenuContent align="end">
                <DropdownMenuItem
                  disabled={exportDisabled}
                  onSelect={() => void exportEnvironment("copy")}
                >
                  <Copy /> {t("services.envCopy")}
                </DropdownMenuItem>
                <DropdownMenuItem
                  disabled={exportDisabled}
                  onSelect={() => void exportEnvironment("download")}
                >
                  <Download /> {t("services.envDownload")}
                </DropdownMenuItem>
                {offerCreateEnvGroup ? (
                  <>
                    <DropdownMenuSeparator />
                    <PermissionMenuItem
                      permissionReason={createGroupReason}
                      disabled={exportDisabled || !canCreate}
                      onSelect={() => void exportEnvironment("group")}
                    >
                      <Layers3 /> {t("services.envCreateEnvGroup")}
                    </PermissionMenuItem>
                  </>
                ) : null}
              </DropdownMenuContent>
            </DropdownMenu>
            {!draft ? (
              <PermissionTooltip reason={createReason}>
                <Button
                  size="sm"
                  // Neutral, as Render's is: the header's Manual Deploy is the
                  // screen's filled action, and while editing Save is. With
                  // no variables the empty state's Add variable is filled.
                  variant="outline"
                  disabled={editUnavailable}
                  onClick={beginEdit}
                >
                  <Pencil /> {t("services.environmentEdit")}
                </Button>
              </PermissionTooltip>
            ) : (
              <AddVariableMenu
                disabled={createDenied}
                reason={createReason}
                onAdd={() => addVariable(false)}
                onGenerate={() => addVariable(true)}
                onImport={() => setImportOpen(true)}
              />
            )}
          </>
        }
        isEmpty={envRowCount === 0}
        list={lists.env}
      >
        {shownDraft
          ? shownDraft.envVars.map((row) => (
              <EnvDraftItem
                key={row.id}
                row={row}
                error={validation.env[row.id]}
                disabled={createDenied}
                permissionDescriptionID={writeReasonID}
                externalUrlScope={externalUrlScope}
                revealDisabled={sensitiveDenied}
                revealReason={sensitiveReason}
                loadingValue={loadingRows.includes(loadKey(row.id))}
                onLoadValue={() => loadValue(row)}
                onChange={(update) => updateRow("envVars", row.id, update)}
                onPasteEntries={(entries) => pasteVariables(row.id, entries)}
              />
            ))
          : envKeys.map(({ id, key }) => (
              <SensitiveViewItem
                key={id}
                name={key}
                blueprintNote={blueprintManagedKeys.has(key)}
                value={sensitiveDenied ? undefined : reveals.value("env", key)}
                loading={reveals.busy("env", key)}
                revealDisabled={sensitiveDenied}
                revealReason={sensitiveReason}
                onToggle={() => {
                  if (!sensitiveDenied) reveals.toggle("env", key);
                }}
                onRead={() => readFresh("env", key)}
              />
            ))}
      </EnvironmentSection>

      <EnvironmentSection
        headingLevel={headingLevel}
        skeletonRows={readRows.files}
        title={secretFilesTitle}
        description={secretFilesDescription}
        empty={{
          title: secretFilesEmptyTitle,
          body: secretFilesEmptyBody,
          // In read mode the panel's only enabling control (Edit) lives under
          // the Environment Variables header — so the empty state carries its
          // own affordance that enters the draft with a blank file row (w6/057).
          action: !draft
            ? {
                list: "files",
                reason: createReason,
                disabled: editUnavailable,
                onClick: () => {
                  beginEdit();
                  addSecretFile();
                },
              }
            : undefined,
        }}
        error={
          errorKind
            ? {
                kind: errorKind,
                title: t(FILES_ERROR_COPY[errorKind].title),
                // The variables card's Try again reloads both lists; a second
                // button here would retry the same thing (generic failures).
                body:
                  errorKind === "generic"
                    ? t("services.secretFilesReloadWithVariables")
                    : ((errorKind === "forbidden" ? refusalBody : undefined) ??
                      t(FILES_ERROR_COPY[errorKind].body)),
                compact: true,
              }
            : undefined
        }
        head={{
          name: t("services.secretFileColName"),
          value: t("services.secretFileColContent"),
        }}
        loading={cardsLoading}
        after={
          filesOidc.length > 0 ? (
            <OidcRecommendation providers={filesOidc} />
          ) : null
        }
        notice={
          editor.uploadSkipped.length ? (
            <SkippedUploadsNotice skipped={editor.uploadSkipped} />
          ) : null
        }
        action={
          // Read mode: the card names its own way to add a file, as Render's
          // does, instead of leaving it behind the Variables card's Edit. An
          // empty list's state carries the same control, so it shows here
          // only beside existing files, or the rows the card draws while
          // they load.
          !draft && readRows.files > 0 && !errorKind ? (
            <PermissionTooltip reason={createReason}>
              <Button
                size="sm"
                variant="outline"
                disabled={editUnavailable}
                onClick={() => {
                  beginEdit();
                  addSecretFile();
                }}
              >
                <FilePlus2 /> {t("services.secretFileAdd")}
              </Button>
            </PermissionTooltip>
          ) : draft ? (
            <>
              <PermissionTooltip reason={createReason}>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={createDenied}
                  onClick={addSecretFile}
                >
                  <FilePlus2 /> {t("services.secretFileAdd")}
                </Button>
              </PermissionTooltip>
              <PermissionTooltip reason={createReason}>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={createDenied}
                  onClick={() => fileInput.current?.click()}
                >
                  <FileUp /> {t("services.secretFileUpload")}
                </Button>
              </PermissionTooltip>
              <input
                ref={fileInput}
                hidden
                type="file"
                multiple
                disabled={createDenied}
                onChange={(event) => {
                  void uploadFiles(event.target.files);
                  event.target.value = "";
                }}
              />
            </>
          ) : null
        }
        isEmpty={fileRowCount === 0}
        list={lists.files}
      >
        {shownDraft
          ? shownDraft.secretFiles.map((row) => (
              <FileDraftItem
                key={row.id}
                row={row}
                error={validation.files[row.id]}
                disabled={createDenied}
                permissionDescriptionID={writeReasonID}
                loadingContent={loadingRows.includes(loadKey(row.id))}
                onLoadContent={() =>
                  void loadContent(row, (err) => revealFailed("file", err))
                }
                onChange={(update) => updateRow("secretFiles", row.id, update)}
                onPasteEntries={(entries) => pasteFiles(row.id, entries)}
                onContent={() => {
                  if (!createDenied) setContentRowID(row.id);
                }}
              />
            ))
          : secretFileNames.map(({ id, name }) => (
              <SensitiveViewItem
                key={id}
                name={name}
                value={
                  sensitiveDenied ? undefined : reveals.value("file", name)
                }
                loading={reveals.busy("file", name)}
                revealDisabled={sensitiveDenied}
                revealReason={sensitiveReason}
                onToggle={() => {
                  if (!sensitiveDenied) reveals.toggle("file", name);
                }}
                onRead={() => readFresh("file", name)}
              />
            ))}
      </EnvironmentSection>

      {draft ? (
        <Card className="sticky bottom-3 z-20 gap-3 py-3 shadow-lg @2xl/page:py-4">
          <CardContent className="flex flex-col gap-3 @2xl/page:flex-row @2xl/page:items-center @2xl/page:justify-between">
            <div className="min-w-0">
              {/* Until something changes the bar says the draft is open and
                  empty; it never claims unsaved changes it does not hold. */}
              {/* On a narrow page the status line under it says enough; the
                  title stays for screen readers and the bar keeps one line. */}
              <p className="font-medium @max-2xl/page:sr-only">
                {t(
                  dirty
                    ? "services.environmentUnsavedTitle"
                    : "services.environmentEditingTitle",
                )}
              </p>
              <p
                className="text-muted-foreground text-sm max-md:text-base"
                aria-live="polite"
              >
                {/* Two counts, two plural decisions — one i18next `count` can
                    only drive one, so the sentence is two pluralized halves
                    composed here (w6/062). A half with nothing in it is left
                    out. */}
                {dirty
                  ? [
                      patch.envVars.length
                        ? t("services.environmentUnsavedVariables", {
                            count: patch.envVars.length,
                          })
                        : null,
                      patch.secretFiles.length
                        ? t("services.environmentUnsavedFiles", {
                            count: patch.secretFiles.length,
                          })
                        : null,
                    ]
                      .filter(Boolean)
                      .join(" · ")
                  : t("services.environmentNoChanges")}
              </p>
              {saveError ? (
                <p className="text-destructive text-sm" role="alert">
                  {t("services.environmentSaveError")}
                </p>
              ) : null}
            </div>
            {/* One row at every width: on a phone the two stacked buttons
                took a fifth of the screen from the rows being edited. */}
            <div className="flex gap-2">
              <Button
                variant="outline"
                disabled={busy}
                onClick={() => setEditor(endEdit)}
              >
                {t("services.envCancel")}
              </Button>
              {mainChoice ? (
                <DropdownMenu>
                  <PermissionTooltip reason={createReason ?? mainBlocked}>
                    <div className="flex min-w-0 flex-1 @2xl/page:flex-none">
                      {/* A choice's words wrap on a phone rather than
                          widen the bar or lose their end (w1/m700). */}
                      <Button
                        className="h-auto min-h-9 min-w-0 flex-1 rounded-r-none py-1.5 whitespace-normal @2xl/page:flex-none"
                        disabled={saveDisabled || mainBlocked != null}
                        onClick={() => void commit(mainChoice.id)}
                      >
                        {busy ? (
                          <Loader2 className="animate-spin" />
                        ) : (
                          <Check />
                        )}
                        <span className="text-left leading-snug">
                          {t(mainChoice.labelKey)}
                        </span>
                      </Button>
                      <DropdownMenuTrigger asChild>
                        <Button
                          className="h-auto rounded-l-none border-l border-primary-foreground/30 px-2"
                          disabled={saveDisabled}
                          aria-label={t("services.environmentSaveOptions")}
                        >
                          <ChevronDown />
                        </Button>
                      </DropdownMenuTrigger>
                    </div>
                  </PermissionTooltip>
                  <DropdownMenuContent
                    align="end"
                    className="max-w-[calc(100vw-2rem)]"
                  >
                    {choices.map((choice) => (
                      <PermissionMenuItem
                        key={choice.id}
                        disabled={saveDisabled}
                        permissionReason={minutesReason(choice.id)}
                        onSelect={() => {
                          setPicked(choice.id);
                          void commit(choice.id);
                        }}
                      >
                        <DeployChoiceIcon mode={choice.id} />
                        {t(choice.labelKey)}
                      </PermissionMenuItem>
                    ))}
                  </DropdownMenuContent>
                </DropdownMenu>
              ) : (
                // No choices (a suspended service): one plain Save, which
                // saves only, as Render's (w1/m700).
                <PermissionTooltip reason={createReason}>
                  <Button
                    className="flex-1 @2xl/page:flex-none"
                    disabled={saveDisabled}
                    onClick={() => void commit(DeployMode.NoDeploy)}
                  >
                    {busy ? <Loader2 className="animate-spin" /> : <Check />}
                    {t("services.environmentSave")}
                  </Button>
                </PermissionTooltip>
              )}
            </div>
          </CardContent>
        </Card>
      ) : null}

      <EnvImportDialog
        open={importOpen && !createDenied}
        onOpenChange={(open) => {
          if (!createDenied) setImportOpen(open);
        }}
        onImport={importVariables}
      />
      {contentRow ? (
        <SecretFileContentDialog
          open
          name={contentRow.name || t("services.secretFileUntitled")}
          description={copy?.secretFileDialogDescription}
          content={contentRow.content}
          disabled={createDenied}
          reveal={
            contentRow.originalName && !sensitiveDenied && !createDenied
              ? () => loadContent(contentRow)
              : undefined
          }
          onOpenChange={(open) => {
            if (!open) setContentRowID(null);
          }}
          onSave={(content, changed) =>
            updateRow("secretFiles", contentRow.id, {
              content,
              contentChanged: contentRow.contentChanged || changed,
            })
          }
        />
      ) : null}

      <ConfirmDialog
        open={blocker.status === "blocked"}
        title={t("services.environmentDiscardTitle")}
        description={t("services.environmentDiscardBody")}
        cancelLabel={t("services.environmentKeepEditing")}
        confirmLabel={t("services.environmentDiscard")}
        // Cancel must RESET the navigation blocker, not just close the dialog —
        // leaving it blocked would strand the user on the page.
        onCancel={() => blocker.reset?.()}
        onConfirm={() => {
          setEditor(endEdit);
          blocker.proceed?.();
        }}
      />
    </div>
  );
}

/**
 * One titled card of environment rows. The env-var and secret-file halves of
 * this page are the same card down to the class strings — header, optional
 * action cluster, loading skeleton, divided row list, empty copy — and differ
 * only in their copy and which rows they render.
 */
function EnvironmentSection({
  headingLevel,
  skeletonRows,
  title,
  description,
  action,
  notice,
  loading,
  error,
  head,
  isEmpty,
  empty,
  list,
  after,
  children,
}: {
  headingLevel: "h2" | "h3";
  /**
   * Rows the loading state draws: the list's own count when known, else the
   * representative count (w1/211). With none it draws the empty state.
   */
  skeletonRows: number;
  title: string;
  description: string;
  action?: React.ReactNode;
  notice?: React.ReactNode;
  loading: boolean;
  /**
   * A failed read: the card says so in place of its list, with a retry,
   * instead of an empty list that would read as "nothing is configured".
   */
  error?: {
    kind: RefusalKind;
    title: string;
    body: string;
    onRetry?: () => void;
    /** A one-line notice instead of the centred panel. */
    compact?: boolean;
  };
  /** The column labels, shown over the rows on a wide page. */
  head: { name: string; value: string };
  isEmpty: boolean;
  empty: { title: string; body: string; action?: EmptyAction };
  /** Render's compact list: its height, Show more / Show less, its top. */
  list: CompactEnvList;
  /** Under the list, as Render's OIDC recommendation sits under its rows. */
  after?: React.ReactNode;
  children: React.ReactNode;
}) {
  const { t } = useTranslations();
  const rowsID = useId();
  return (
    <Card>
      <CardHeader className={ENV_CARD_HEADER_CLASS}>
        <div>
          <CardTitle as={headingLevel}>{title}</CardTitle>
          <CardDescription className={ENV_CARD_DESCRIPTION_CLASS}>
            {description}
          </CardDescription>
        </div>
        {action ? (
          <CardAction className={ENV_CARD_ACTION_CLASS}>
            <div className="flex flex-wrap gap-2 @2xl/page:justify-end">
              {action}
            </div>
          </CardAction>
        ) : null}
      </CardHeader>
      <CardContent>
        {notice ? (
          <div className="text-destructive mb-3 text-sm" role="alert">
            {notice}
          </div>
        ) : null}
        {loading ? (
          <EnvListSkeleton
            rows={skeletonRows}
            empty={{
              title: empty.title,
              body: empty.body,
              action: empty.action?.list,
            }}
          />
        ) : error && isEmpty && !error.compact ? (
          // Nothing loaded: the card says what failed in place of a list,
          // never "No environment variables".
          <div role="alert">
            <PanelCenteredState
              icon={
                error.kind === "forbidden" ? <ShieldAlert /> : <AlertTriangle />
              }
              title={error.title}
              body={error.body}
              action={
                error.kind === "generic" && error.onRetry ? (
                  <Button variant="outline" size="sm" onClick={error.onRetry}>
                    <RotateCw /> {t("common.tryAgain")}
                  </Button>
                ) : undefined
              }
            />
          </div>
        ) : error && isEmpty ? (
          <SectionErrorNotice error={error} />
        ) : (
          <>
            {/* A failed refresh over rows already on screen (or a draft)
                says so above them and keeps them: replacing them would lose
                what the user was reading or editing. */}
            {error ? <SectionErrorNotice error={error} spaced /> : null}
            <div id={list.id} className={ENV_LIST_CLASS}>
              {isEmpty ? (
                <EmptyCopy
                  title={empty.title}
                  body={empty.body}
                  action={empty.action}
                />
              ) : (
                <>
                  <EnvListHead {...head} />
                  {/* The labels stay above while the rows scroll. */}
                  <div
                    id={rowsID}
                    className={cn(
                      ENV_LIST_ROWS_CLASS,
                      list.capped && ENV_LIST_ROWS_CAPPED_CLASS,
                    )}
                  >
                    {children}
                  </div>
                </>
              )}
            </div>
            {/* Under the rows while reading and editing alike, as Render's
                sits under its list and, in Edit, leads the row of add
                buttons under it. */}
            {list.long ? (
              <Button
                size="sm"
                variant="outline"
                className={ENV_LIST_TOGGLE_CLASS}
                aria-controls={rowsID}
                aria-expanded={!list.capped}
                onClick={list.toggle}
              >
                {list.capped ? <UnfoldVertical /> : <FoldVertical />}
                {t(
                  list.capped ? "services.envShowMore" : "services.envShowLess",
                )}
              </Button>
            ) : null}
            {after}
          </>
        )}
      </CardContent>
    </Card>
  );
}

/**
 * Copies one value, naming it in the toast when its row has a name: the bulk
 * envCopySuccess belongs to the Export menu's full dotenv copy (w6/044). Null,
 * a read that was refused or failed, copies nothing.
 */
function useCopyValue(name: string) {
  const { t } = useTranslations();
  const { copy } = useCopyToClipboard({
    successText: name
      ? t("services.envCopyOneSuccess", { name })
      : t("common.copied"),
    errorText: t("services.envCopyOneError"),
  });
  return (value: string | null) => {
    if (value != null) void copy(value);
  };
}

/**
 * The badge + explanation on a variable the service's Blueprint declares with
 * a value: it can be changed here, and the next Blueprint sync writes the
 * file's value back (w4/m741). Rendered on the row in read mode and in the
 * draft.
 */
function ManifestManagedNote() {
  const { t } = useTranslations();
  return (
    <>
      <Badge variant="outline" className="gap-1">
        <FileCode2 aria-hidden="true" className="size-3" />
        {t("services.envManifestManaged")}
      </Badge>
      <p className="text-muted-foreground w-full text-sm max-md:text-base">
        {t("services.envManifestManagedBody")}
      </p>
    </>
  );
}

function SensitiveViewItem({
  name,
  value,
  loading,
  revealDisabled,
  revealReason,
  blueprintNote = false,
  onToggle,
  onRead,
}: {
  name: string;
  value: string | undefined;
  loading: boolean;
  revealDisabled: boolean;
  revealReason?: string;
  /** Say the next Blueprint sync writes the file's value back (w4/m741). */
  blueprintNote?: boolean;
  onToggle: () => void;
  /** Reads the value afresh to copy it; null when it could not. */
  onRead: () => Promise<string | null>;
}) {
  const { t } = useTranslations();
  const copy = useCopyValue(name);
  const visible = value !== undefined;
  return (
    <div className={ENV_ROW_CLASS}>
      {blueprintNote ? (
        <div
          className={cn(
            "flex min-w-0 flex-wrap items-center gap-2",
            ENV_ROW_NAME_CLASS,
          )}
        >
          <code className="min-w-0 text-sm font-medium wrap-anywhere">
            {name}
          </code>
          <ManifestManagedNote />
        </div>
      ) : (
        <code
          className={cn(
            "min-w-0 text-sm font-medium wrap-anywhere",
            ENV_ROW_NAME_CLASS,
          )}
        >
          {name}
        </code>
      )}
      {/* whitespace-pre-wrap, because a secret FILE is a file: a PEM key, a
          service-account JSON, a certificate chain. The default `normal`
          collapsed every newline, so a 20-line key revealed as one unreadable
          run-on line on the single screen where a user can check a secret they
          cannot see anywhere else (w4/108). The bytes were always correct —
          only the rendering was not. break-all stays for long unbroken base64
          runs, and the height is bounded so a 40-line PEM scrolls inside its
          row instead of pushing the page. Env VALUES share this component and
          have supported line breaks since w2/m95, so they gain it too. */}
      <div className={ENV_ROW_VALUE_CLASS}>
        <code
          className="block max-h-48 min-w-0 flex-1 overflow-auto whitespace-pre-wrap break-all text-sm"
          aria-label={visible ? value : t("services.environmentMaskedValue")}
        >
          {visible ? value : MASKED_VALUE}
        </code>
      </div>
      <div className={ENV_ROW_ACTIONS_CLASS}>
        <PermissionTooltip
          reason={!visible && revealDisabled ? revealReason : undefined}
        >
          <Button
            size="sm"
            variant="ghost"
            disabled={loading || (!visible && revealDisabled)}
            aria-label={t(
              visible ? "services.envHideOne" : "services.envRevealOne",
              {
                name,
              },
            )}
            onClick={onToggle}
          >
            {loading ? (
              <Loader2 className="animate-spin" />
            ) : visible ? (
              <EyeOff />
            ) : (
              <Eye />
            )}
            {/* Both labels occupy the same cell and the hidden one keeps its
                width, so toggling never moves the value field beside it. The
                button's name comes from aria-label. */}
            <span className="grid [&>*]:col-start-1 [&>*]:row-start-1">
              <span className={cn(visible && "invisible")}>
                {t("services.envReveal")}
              </span>
              <span className={cn(!visible && "invisible")}>
                {t("services.envHide")}
              </span>
            </span>
          </Button>
        </PermissionTooltip>
        <PermissionTooltip reason={revealDisabled ? revealReason : undefined}>
          <Button
            size="icon"
            variant="ghost"
            disabled={loading || revealDisabled}
            aria-label={t("services.envCopyOne", { name })}
            onClick={() => void onRead().then(copy)}
          >
            <Copy />
          </Button>
        </PermissionTooltip>
      </div>
    </div>
  );
}

/** A row staged for deletion on save, with the Undo affordance that reverts it. */
function StagedDeleteRow({
  label,
  disabled,
  permissionDescriptionID,
  onUndo,
}: {
  // Nullable: a row staged for delete before its server name is known renders
  // an empty label rather than crashing.
  label: string | null;
  disabled: boolean;
  permissionDescriptionID?: string;
  onUndo: () => void;
}) {
  const { t } = useTranslations();
  return (
    <div
      className={cn(
        "flex min-w-0 items-center justify-between gap-3 py-4 first:pt-0 last:pb-0 @2xl/page:py-3",
        ENV_LIST_FULL_ROW_CLASS,
      )}
    >
      <code className="min-w-0 text-sm line-through opacity-60 wrap-anywhere">
        {label}
      </code>
      <div className="flex items-center gap-2">
        <Badge variant="outline">{t("services.environmentStagedDelete")}</Badge>
        <Button
          size="sm"
          variant="ghost"
          disabled={disabled}
          aria-describedby={disabled ? permissionDescriptionID : undefined}
          onClick={onUndo}
        >
          <Undo2 /> {t("services.environmentUndo")}
        </Button>
      </div>
    </div>
  );
}

function EnvDraftItem({
  row,
  error,
  disabled,
  permissionDescriptionID,
  externalUrlScope,
  revealDisabled,
  revealReason,
  loadingValue,
  onLoadValue,
  onChange,
  onPasteEntries,
}: {
  row: EnvDraftRow;
  error?: DraftValidation["env"][string];
  disabled: boolean;
  permissionDescriptionID?: string;
  externalUrlScope?: ExternalUrlScope;
  /** The member may not read values: a saved one stays a blank to replace. */
  revealDisabled: boolean;
  revealReason?: string;
  /** This row's saved value is being loaded. */
  loadingValue: boolean;
  /**
   * This row's value, a saved one loaded into the draft once (w1/207); null
   * when it may not or could not be read.
   */
  onLoadValue: () => Promise<string | null>;
  onChange: (update: Partial<EnvDraftRow>) => void;
  /** A .env pasted into the Key field, which replaces this row. */
  onPasteEntries: (entries: DotenvEntry[]) => void;
}) {
  const { t } = useTranslations();
  const valueErrorId = useId();
  // A pristine new row's empty key is invalid but hasn't been gotten *wrong*
  // yet: the rule renders as neutral helper text until the user types or
  // leaves the field, as a secret file's name does (w6/057, w4/543).
  const [touched, setTouched] = useState(false);
  // Render's value field (`H` in its `evcommon` chunk, w1/207, w1/255): a
  // saved value starts masked, unless the read view showed it; Show, or a
  // click or focus on the mask, shows it, loading it first. Focusing the key
  // loads it and leaves it masked. Hide masks a value again, a new row's too,
  // and keeps it in the draft. Until it is loaded and shown the field cannot
  // be typed in. An empty value offers Generate; any other has Copy.
  const saved = !isNewDraftRow(row);
  const [shown, setShown] = useState(!saved || row.value != null);
  // A member who may not read values reads only what they typed.
  const unreadable = revealDisabled && saved && !row.valueChanged;
  const empty = row.value === "";
  const masked = !unreadable && !empty && !(shown && row.value != null);
  const offersReveal = masked || unreadable;
  const show = () => {
    setShown(true);
    void onLoadValue();
  };
  const copy = useCopyValue(row.key.trim());
  // A value the row holds is written in the click itself; a saved one is
  // loaded first and stays masked (w1/255).
  const copyValue = () => {
    if (row.value != null) copy(row.value);
    else void onLoadValue().then(copy);
  };
  const generateFace = (
    <>
      <Sparkles />
      <span className="sr-only @2xl/page:not-sr-only">
        {t("services.envGenerate")}
      </span>
    </>
  );
  // The value rules (only whitespace, a NUL, an entry over the process limit,
  // a PORT the operator will not serve on) mark the value, not the key
  // (w21/047).
  const valueRule =
    error === "whitespace" ||
    error === "nul" ||
    error === "tooLarge" ||
    error === "portInvalid"
      ? error
      : undefined;
  if (row.deleted) {
    return (
      <StagedDeleteRow
        label={row.originalKey ?? row.key}
        disabled={disabled}
        permissionDescriptionID={permissionDescriptionID}
        onUndo={() => onChange({ deleted: false })}
      />
    );
  }
  // Trimmed, as validation compares keys and the row's labels name them.
  const key = row.key.trim();
  // A saved row whose key is cleared was gotten wrong at once.
  const showKeyError =
    Boolean(error) &&
    !valueRule &&
    (touched || row.key !== "" || !isNewDraftRow(row));
  return (
    // Narrow: the key with its delete beside it, the value under both (two
    // lines, not three with a lone delete). Wide: the table's columns.
    <div className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-2 py-4 first:pt-0 last:pb-0 @2xl/page:col-span-full @2xl/page:grid-cols-subgrid @2xl/page:items-start @2xl/page:gap-y-0 @2xl/page:py-3">
      <div className="min-w-0 space-y-1">
        <Input
          value={row.key}
          disabled={disabled}
          aria-describedby={disabled ? permissionDescriptionID : undefined}
          onChange={(event) => onChange({ key: event.target.value })}
          onPaste={(event) => {
            const entries = takeDotenvPaste(event);
            if (entries.length > 0) onPasteEntries(entries);
          }}
          onFocus={onLoadValue}
          onBlur={() => setTouched(true)}
          className="min-w-0 font-mono text-sm"
          // Key keeps the generic column name — its own value *is* the
          // variable identity; interpolating would be circular (m101/t013).
          aria-label={t("services.envColKey")}
          aria-invalid={showKeyError}
          placeholder={t("services.envKeyPlaceholder")}
        />
        {showKeyError ? (
          <p className="text-destructive text-xs" role="alert">
            {/* Render's words: a blank key is Required (two blank keys
                collide, but what's wrong is that they're blank), and a
                repeated one names itself (w4/771). */}
            {error === "value"
              ? t("services.environmentValueRequired")
              : error === "limit"
                ? t("services.environmentLimit")
                : key === ""
                  ? t("services.environmentNameRequired")
                  : error === "duplicate"
                    ? t("services.environmentDuplicateKey", { key })
                    : t(
                        ENV_KEY_MESSAGES[
                          error === "single" || error === "platform"
                            ? error
                            : "invalid"
                        ],
                      )}
          </p>
        ) : isNewDraftRow(row) && row.key === "" ? (
          <p className="text-muted-foreground text-xs">
            {t("services.envKeyRule")}
          </p>
        ) : null}
        {row.blueprintManaged ? (
          <div className="flex min-w-0 flex-wrap items-center gap-2 pt-1">
            <ManifestManagedNote />
          </div>
        ) : null}
      </div>
      <div className="col-span-2 row-start-2 min-w-0 space-y-1 @2xl/page:col-span-1 @2xl/page:row-start-auto">
        <div className="flex min-w-0 items-start gap-1">
          <AutoTextarea
            value={masked ? "" : (row.value ?? "")}
            disabled={disabled}
            readOnly={masked}
            // An empty field too, so what is typed into it stays shown.
            onFocus={show}
            onClick={show}
            aria-describedby={
              valueRule
                ? valueErrorId
                : disabled
                  ? permissionDescriptionID
                  : undefined
            }
            aria-invalid={valueRule ? true : undefined}
            onChange={(event) =>
              onChange({ value: event.target.value, valueChanged: true })
            }
            // Its 20 px line keeps AutoTextarea's desktop padding at every
            // width, where the phone's 5 px pads a 24 px line. The mask
            // reads as the read view's does, not as a hint.
            className={cn(
              "min-w-0 flex-1 py-1.5 font-mono text-sm",
              masked && "placeholder:text-foreground",
            )}
            aria-label={
              key
                ? t("services.envValueFor", { name: key })
                : t("services.envColValue")
            }
            placeholder={
              masked
                ? MASKED_VALUE
                : saved && !row.valueChanged && row.value == null
                  ? t("services.environmentUnchangedMasked")
                  : t("services.envValuePlaceholder")
            }
          />
          {/* Both faces' boxes are laid out unseen under the controls, so
              the field keeps its width as Generate gives way to Copy and
              Hide, and every row's edges line up. */}
          <div className="grid shrink-0 [&>*]:[grid-area:1/1]">
            <span
              aria-hidden
              className={cn(
                buttonVariants({ variant: "outline", size: "sm" }),
                "invisible",
              )}
            >
              {generateFace}
            </span>
            <span aria-hidden className="invisible flex gap-1">
              <span data-touch-spacer="" className="size-9" />
              <span data-touch-spacer="" className="size-9" />
            </span>
            <div className="flex items-start gap-1">
              {empty ? (
                <Button
                  size="sm"
                  variant="outline"
                  // A 44 px target where it is the icon alone.
                  className="h-9 @max-2xl/page:min-w-11"
                  disabled={disabled}
                  aria-describedby={
                    disabled ? permissionDescriptionID : undefined
                  }
                  aria-label={
                    key
                      ? t("services.envGenerateOne", { name: key })
                      : undefined
                  }
                  onClick={() => {
                    setShown(true);
                    onChange({
                      value: generateEnvValue(),
                      valueChanged: true,
                    });
                  }}
                >
                  {generateFace}
                </Button>
              ) : (
                <>
                  <PermissionTooltip
                    reason={unreadable ? revealReason : undefined}
                  >
                    <Button
                      size="icon"
                      variant="ghost"
                      disabled={unreadable}
                      aria-label={
                        key
                          ? t("services.envCopyOne", { name: key })
                          : t("common.copy")
                      }
                      onClick={copyValue}
                    >
                      <Copy />
                    </Button>
                  </PermissionTooltip>
                  <PermissionTooltip
                    reason={unreadable ? revealReason : undefined}
                  >
                    <Button
                      size="icon"
                      variant="ghost"
                      disabled={unreadable || loadingValue}
                      aria-label={
                        key
                          ? t(
                              offersReveal
                                ? "services.envRevealOne"
                                : "services.envHideOne",
                              { name: key },
                            )
                          : t(
                              offersReveal
                                ? "services.envReveal"
                                : "services.envHide",
                            )
                      }
                      onClick={masked ? show : () => setShown(false)}
                    >
                      {loadingValue ? (
                        <Loader2 className="animate-spin" />
                      ) : offersReveal ? (
                        <Eye />
                      ) : (
                        <EyeOff />
                      )}
                    </Button>
                  </PermissionTooltip>
                </>
              )}
            </div>
          </div>
        </div>
        {valueRule ? (
          <p
            id={valueErrorId}
            className="text-destructive text-xs"
            role="alert"
          >
            {t(ENV_VALUE_MESSAGES[valueRule])}
          </p>
        ) : null}
      </div>
      <Button
        size="icon"
        variant="ghost"
        className="col-start-2 row-start-1 @2xl/page:col-start-auto @2xl/page:row-start-auto"
        disabled={disabled}
        aria-describedby={disabled ? permissionDescriptionID : undefined}
        aria-label={
          key
            ? t("services.envDeleteOne", { name: key })
            : t("services.envDelete")
        }
        onClick={() => onChange({ deleted: true })}
      >
        <Trash2 className="text-destructive" />
      </Button>
      {/* Render's check (`Xt`): an editable row with a key whose value holds
          a datastore URL; a value not typed or revealed is never read. */}
      {externalUrlScope &&
      !disabled &&
      key !== "" &&
      row.value != null &&
      externalUrlKind(row.value) ? (
        <ExternalUrlWarning
          envKey={key}
          value={row.value}
          scope={externalUrlScope}
          onUpdate={(value) => onChange({ value, valueChanged: true })}
        />
      ) : null}
    </div>
  );
}

function FileDraftItem({
  row,
  error,
  disabled,
  permissionDescriptionID,
  loadingContent,
  onLoadContent,
  onChange,
  onPasteEntries,
  onContent,
}: {
  row: SecretFileDraftRow;
  error?: DraftValidation["files"][string];
  disabled: boolean;
  permissionDescriptionID?: string;
  /** This row's saved contents are being loaded. */
  loadingContent: boolean;
  /** Load this row's saved contents into the draft, once (w1/255). */
  onLoadContent: () => void;
  onChange: (update: Partial<SecretFileDraftRow>) => void;
  /** A .env pasted into the File name field, which replaces this row. */
  onPasteEntries: (entries: DotenvEntry[]) => void;
  onContent: () => void;
}) {
  const { t } = useTranslations();
  // A pristine new row's empty name is invalid but hasn't been gotten *wrong*
  // yet — the rule renders as neutral helper text until the user types or
  // leaves the field, and only then in error styling (w6/057).
  const [touched, setTouched] = useState(false);
  if (row.deleted) {
    return (
      <StagedDeleteRow
        label={row.originalName ?? row.name}
        disabled={disabled}
        permissionDescriptionID={permissionDescriptionID}
        onUndo={() => onChange({ deleted: false })}
      />
    );
  }
  const showError = Boolean(error) && (touched || row.name !== "");
  // Trimmed, as validation compares names and the row's labels name them.
  const name = row.name.trim();
  return (
    // Narrow: the name with its delete beside it, then the contents control.
    // Wide: the table's columns, the contents control under "Contents".
    <div className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-2 py-4 first:pt-0 last:pb-0 @2xl/page:col-span-full @2xl/page:grid-cols-subgrid @2xl/page:items-start @2xl/page:gap-y-0 @2xl/page:py-3">
      <div className="min-w-0 space-y-1">
        <Input
          value={row.name}
          disabled={disabled}
          aria-describedby={disabled ? permissionDescriptionID : undefined}
          onChange={(event) => onChange({ name: event.target.value })}
          onPaste={(event) => {
            const entries = takeDotenvPaste(event);
            if (entries.length > 0) onPasteEntries(entries);
          }}
          onFocus={onLoadContent}
          onBlur={() => setTouched(true)}
          className="min-w-0 font-mono text-sm"
          // File name keeps the generic column name, same decision as Key.
          aria-label={t("services.secretFileColName")}
          aria-invalid={showError}
          placeholder={t("services.secretFileNamePlaceholder")}
        />
        {showError ? (
          <p className="text-destructive text-xs" role="alert">
            {/* Render's schema gives a file name a variable key's two
                messages (w4/771). */}
            {error === "content"
              ? t("services.secretFileContentRequired")
              : error === "limit"
                ? t("services.secretFileLimit")
                : name === ""
                  ? t("services.environmentNameRequired")
                  : error === "duplicate"
                    ? t("services.environmentDuplicateKey", { key: name })
                    : t(
                        SECRET_FILE_NAME_MESSAGES[
                          error === "platform" ? error : "invalid"
                        ],
                      )}
          </p>
        ) : isNewDraftRow(row) ? (
          <p className="text-muted-foreground text-xs">
            {t("services.secretFileNameRule")}
          </p>
        ) : null}
      </div>
      <Button
        variant="outline"
        className="col-span-2 row-start-2 justify-self-start @2xl/page:col-span-1 @2xl/page:row-start-auto"
        disabled={disabled}
        aria-describedby={disabled ? permissionDescriptionID : undefined}
        aria-label={
          name
            ? row.contentChanged
              ? t("services.secretFileEditContentOne", { name })
              : t("services.secretFileViewContentOne", { name })
            : undefined
        }
        onClick={onContent}
      >
        {loadingContent ? (
          <Loader2 className="animate-spin" />
        ) : row.contentChanged ? (
          <Pencil />
        ) : (
          <Eye />
        )}
        {row.contentChanged
          ? t("services.secretFileEditContent")
          : t("services.secretFileViewContent")}
      </Button>
      <Button
        size="icon"
        variant="ghost"
        className="col-start-2 row-start-1 @2xl/page:col-start-auto @2xl/page:row-start-auto"
        disabled={disabled}
        aria-describedby={disabled ? permissionDescriptionID : undefined}
        aria-label={
          name
            ? t("services.secretFileDeleteOne", { name })
            : t("services.secretFileDelete")
        }
        onClick={() => onChange({ deleted: true })}
      >
        <Trash2 className="text-destructive" />
      </Button>
    </div>
  );
}

/**
 * Render's add control: "Add variable" adds a blank row in one click, and the
 * adjacent menu holds the other ways in — a generated secret, a .env import.
 * The menu's root sits outside the reason tooltip: PermissionTooltip changes
 * its child's tree position when a reason comes and goes (e.g. a capability
 * refresh passing through "checking"), and a remounted root drops its open
 * state (w4/260). Only the trigger moves; the open menu stays, its items
 * disabled while the trigger is.
 */
function AddVariableMenu({
  disabled,
  reason,
  onAdd,
  onGenerate,
  onImport,
}: {
  disabled: boolean;
  reason?: string;
  onAdd: () => void;
  onGenerate: () => void;
  onImport: () => void;
}) {
  const { t } = useTranslations();
  return (
    <div className="flex">
      <PermissionTooltip reason={reason}>
        <Button
          size="sm"
          variant="outline"
          className="rounded-r-none"
          disabled={disabled}
          onClick={onAdd}
        >
          <Plus /> {t("services.envAddVariable")}
        </Button>
      </PermissionTooltip>
      <DropdownMenu>
        <PermissionTooltip reason={reason}>
          <DropdownMenuTrigger asChild>
            <Button
              size="sm"
              variant="outline"
              className="rounded-l-none border-l-0 px-2"
              disabled={disabled}
              aria-label={t("services.envAddOptions")}
            >
              <ChevronDown />
            </Button>
          </DropdownMenuTrigger>
        </PermissionTooltip>
        <DropdownMenuContent align="end">
          <DropdownMenuItem disabled={disabled} onSelect={onGenerate}>
            <Sparkles /> {t("services.envAddGenerated")}
          </DropdownMenuItem>
          <DropdownMenuItem disabled={disabled} onSelect={onImport}>
            <FileUp /> {t("services.envImport")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </div>
  );
}

/** An empty list's way in: its face is ENV_EMPTY_ACTIONS[list]. */
interface EmptyAction {
  list: EnvListKind;
  reason?: string;
  disabled: boolean;
  onClick: () => void;
}

function EmptyCopy({
  title,
  body,
  action,
}: {
  title: string;
  body: string;
  action?: EmptyAction;
}) {
  const { t } = useTranslations();
  const face = action && ENV_EMPTY_ACTIONS[action.list];
  return (
    <div className={ENV_EMPTY_CLASS}>
      <p className={ENV_EMPTY_TITLE_CLASS}>{title}</p>
      <p className={ENV_EMPTY_BODY_CLASS}>{body}</p>
      {action && face ? (
        <div className={ENV_EMPTY_ACTION_CLASS}>
          <PermissionTooltip reason={action.reason}>
            <Button
              size="sm"
              variant={face.variant}
              disabled={action.disabled}
              onClick={action.onClick}
            >
              <face.Icon /> {t(face.label)}
            </Button>
          </PermissionTooltip>
        </div>
      ) : null}
    </div>
  );
}

const SKIP_REASON_KEYS = {
  size: "services.secretFileSkippedSize",
  encoding: "services.secretFileSkippedEncoding",
} as const;

/** Each file an upload left out, with its own reason (w4/628). */
function SkippedUploadsNotice({
  skipped,
}: {
  skipped: readonly SkippedUpload[];
}) {
  const { t } = useTranslations();
  return (
    <>
      <p>{t("services.secretFileSkippedTitle", { count: skipped.length })}</p>
      <ul className="mt-1 list-disc space-y-0.5 pl-5">
        {skipped.map((skip, index) => (
          <li key={`${skip.fileName}:${index}`}>
            <span className="font-mono break-all">{skip.fileName}</span>
            {": "}
            {t(SKIP_REASON_KEYS[skip.reason])}
          </li>
        ))}
      </ul>
    </>
  );
}
