import {
  memo,
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type RefObject,
} from "react";
import { flushSync } from "react-dom";
import { useBlocker, useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import {
  AlertTriangle,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  Database,
  Download,
  Eye,
  EyeOff,
  FileCode2,
  FilePlus2,
  FileUp,
  Layers3,
  Loader2,
  Pencil,
  Plus,
  RotateCw,
  ShieldAlert,
  Sparkles,
  Trash2,
  Undo2,
} from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { cn } from "@/common/lib/utils/utils";
import { PanelCenteredState } from "@/common/components/panel-states";
import { SectionErrorNotice } from "@/features/services/components/section-error-notice";
import { Button, buttonVariants } from "@/common/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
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
import { Popover, PopoverAnchor } from "@/common/components/ui/popover";
import {
  ENV_CARD_ACTION_CLASS,
  ENV_CARD_DESCRIPTION_CLASS,
  ENV_CARD_HEADER_CLASS,
  ENV_LIST_CLASS,
  ENV_EMPTY_BODY_CLASS,
  ENV_EMPTY_CLASS,
  ENV_EMPTY_TITLE_CLASS,
  ENV_LIST_FULL_ROW_CLASS,
  ENV_LIST_ROWS_CAPPED_CLASS,
  ENV_LIST_ROWS_CLASS,
  ENV_ROW_ACTIONS_CLASS,
  ENV_ROW_CLASS,
  ENV_ROW_NAME_CLASS,
  ENV_ROW_VALUE_CLASS,
  CompactListToggle,
  EnvListHead,
  EnvListSkeleton,
} from "@/features/services/components/env-rows-skeleton";
import {
  REPRESENTATIVE_ENV_ROWS,
  environmentCardCopy,
  type EnvironmentEditorCopy,
} from "@/features/services/lib/env-lists";
import { rowButton, useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { useStableHandler } from "@/common/hooks/use-stable-handler";
import { useCopyToClipboard } from "@/common/hooks/use-copy-to-clipboard";
import {
  hasGraphQLErrorCode,
  type RefusalKind,
} from "@/common/lib/graphql-error";
import { useReauthDraft } from "@/common/hooks/use-reauth-draft";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import type { AdminOnlyGate } from "@/features/capabilities/hooks/use-admin-only-actions";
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
  useCompactEnvList,
  type CompactEnvList,
  type EnvListKind,
} from "@/features/services/hooks/use-compact-env-lists";
import { classifySecretStoreError } from "@/features/services/lib/secret-store";
import {
  MAX_SECRET_FILE_READ_BYTES,
  admitUploadedFiles,
  createEnvVarsDraft,
  createSecretFilesDraft,
  editCardDraft,
  endCardEdit,
  envVarsDraftPatch,
  isEmptyNewRow,
  isNewDraftRow,
  isValidationClear,
  MASKED_VALUE,
  noCardEdit,
  parseStoredEnvironmentDrafts,
  reidentifyEnvVarsDraft,
  reidentifySecretFilesDraft,
  secretFilesDraftPatch,
  startCardEdit,
  validateEnvVarsDraft,
  validateSecretFilesDraft,
  withLoadedContent,
  withLoadedValue,
  withoutLoadedEnvValues,
  withoutLoadedFileContents,
  type CardEditState,
  type EnvDraftRow,
  type EnvVarsDraft,
  type EnvVarsValidation,
  type EnvironmentPatchInput,
  type SecretFileDraftRow,
  type SecretFilesDraft,
  type SecretFilesValidation,
  type StoredEnvironmentDrafts,
} from "@/features/services/lib/environment-draft";
import { generateEnvValue } from "@/features/services/lib/generate-env-value";
import { isManifestManaged } from "@/features/services/types";
import {
  downloadEnvFile,
  formatEnvExport,
} from "@/features/services/lib/env-export";
import { compareEnvName } from "@/features/services/lib/env-sort";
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
import { DatastoreUrlPicker } from "./datastore-url-picker";
import type { DatastoreUrlScope } from "@/features/services/lib/datastore-url";
import { OidcRecommendation } from "./oidc-recommendation";
import { recommendedOidcProviders } from "@/features/services/lib/oidc-recommendation";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import {
  defaultSaveChoice,
  saveChoices,
  saveModeOf,
  startedLocation,
  targetKind,
  type DeployChoice,
  type DeployChoiceStarted,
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

// Render's save toast names the card that was saved (`isFile`) and the kind it
// updated it for (`Rce` in its `index` chunk, `j` in `evcommon`, w4/793; an
// environment group's `Lt` in `VariablesActionButtons`, w4/801; per-card split
// in w35/m1085).
const UPDATED_TITLE: Record<
  EnvListKind,
  Record<TargetKind | "envGroup", keyof typeof en>
> = {
  env: {
    web: "services.envVarsUpdatedWebService",
    private: "services.envVarsUpdatedPrivateService",
    worker: "services.envVarsUpdatedBackgroundWorker",
    cron: "services.envVarsUpdatedCronJob",
    static: "services.envVarsUpdatedStaticSite",
    unknown: "services.envVarsUpdatedService",
    buildSource: "services.envVarsUpdatedBuildSource",
    envGroup: "services.envVarsUpdatedEnvGroup",
  },
  files: {
    web: "services.secretFilesUpdatedWebService",
    private: "services.secretFilesUpdatedPrivateService",
    worker: "services.secretFilesUpdatedBackgroundWorker",
    cron: "services.secretFilesUpdatedCronJob",
    static: "services.secretFilesUpdatedStaticSite",
    unknown: "services.secretFilesUpdatedService",
    buildSource: "services.secretFilesUpdatedBuildSource",
    envGroup: "services.secretFilesUpdatedEnvGroup",
  },
};

function updatedTitle(card: EnvListKind, target: SaveChoiceTarget | undefined) {
  const kind = !target
    ? "unknown"
    : target.kind === "envGroup"
      ? "envGroup"
      : targetKind(target);
  return UPDATED_TITLE[card][kind];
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
  datastoreUrlScope,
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
   * datastore's External URL to offer the Internal URL for (w1/m699): any
   * datastore of the workspace, whatever region it names (w10/066).
   */
  externalUrlScope?: ExternalUrlScope;
  /**
   * Where the service runs, when Add variable offers Render's Datastore URL
   * (w4/m1190): a service with a region that is not a static site, as
   * Render's menu offers it.
   */
  datastoreUrlScope?: DatastoreUrlScope;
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
      datastoreUrlScope={datastoreUrlScope}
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
          // A rebuild that did not start, or a deploy that a suspend landing
          // first kept from starting, keeps the save and says why (w4/793).
          // A refused deploy always names its reason: a deploy save that
          // changed nothing answers rolledOut false with none (w4/216), and
          // an empty reason is none (w3-routine/239).
          rolloutFailed:
            choice === "rebuild" ? !rolledOut : Boolean(rolloutError),
          rolloutError,
          refreshFailed,
          started: { deployId },
        };
      }}
    />
  );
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
    /** An environment group's: the linked services whose deploy was refused. */
    failedServiceIds?: readonly string[];
    /** A service's or build source's: the deploy or build it asked for was refused. */
    rolloutFailed?: boolean;
    /** Why bex-api did not start it, when it gave a reason (w4/793, w4/801). */
    rolloutError?: string | null;
    refreshFailed?: boolean;
    /**
     * The revision this save committed, for a revision-aware resource (an
     * environment group): lets a sibling card's open draft that started from
     * the same base advance safely without a false self-conflict (w35/m1085).
     */
    revision?: string | null;
    /**
     * The deploy or build the save started, which the page then opens as
     * Render's Environment page does (`startedLocation`, w1/208).
     */
    started?: DeployChoiceStarted;
  }>;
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
   * changes (w4/m594), or that check still running. Every button that writes
   * stays disabled with its reason, as for a role that may not create; the
   * text fields are off only once the change is refused (w3-routine/285).
   */
  writeGate?: AdminOnlyGate;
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
   * Where the service runs, when Add variable's menu offers Datastore URL
   * (w4/m1190). Only a service's editor passes it, as only Render's service
   * editor passes the service and its region: an environment group or a build
   * source has none.
   */
  datastoreUrlScope?: DatastoreUrlScope;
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
 * sparse patches, import/export, navigation blocking, and the save's toast are
 * intentionally one UI contract.
 */
// eslint-disable-next-line complexity -- one UI contract, as above: the score counts the editor's render conditions, and splitting the form would only pass its draft state through props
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
  saving,
  copy,
  headingLevel = "h2",
  saveTarget,
  writeGate,
  revealBlockedReason,
  refusalBody,
  offerCreateEnvGroup = false,
  externalUrlScope,
  datastoreUrlScope,
  oidcRecommendation,
}: EnvironmentEditorProps) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const openStarted = useOpenStarted();
  const {
    envTitle,
    envDescription,
    envEmptyTitle,
    envEmptyBody,
    secretFilesTitle,
    secretFilesDescription,
    secretFilesEmptyTitle,
    secretFilesEmptyBody,
  } = environmentCardCopy(t, copy);
  const sortedEnvKeys = useMemo(
    () => [...envKeys].sort((a, b) => compareEnvName(a.key, b.key)),
    [envKeys],
  );
  const sortedSecretFileNames = useMemo(
    () => [...secretFileNames].sort((a, b) => compareEnvName(a.name, b.name)),
    [secretFileNames],
  );
  // The variables the service's Blueprint declares with a value. They edit
  // like any other, as on Render, and say that the next Blueprint sync writes
  // the file's value back (w4/m741).
  const blueprintManagedKeys = useMemo(
    () =>
      new Set(
        sortedEnvKeys
          .filter(({ managedBy }) => isManifestManaged(managedBy))
          .map(({ key }) => key),
      ),
    [sortedEnvKeys],
  );
  const capabilities = useCapabilities();
  const { canCreate, canViewSensitive } = capabilities;
  const createDenied = !canCreate || writeGate?.reason != null;
  // What turns a text field off: a settled refusal, never a check still running
  // or failed. A browser takes the cursor from a field that is disabled, and
  // the keys typed after it go nowhere (w3-routine/285).
  const writeRefused =
    capabilities.denied("can_create") || writeGate?.refused === true;
  const sensitiveDenied = !canViewSensitive || revealBlockedReason != null;
  const createReasonKey = capabilities.reasonKey("can_create");
  const sensitiveReasonKey = capabilities.reasonKey("can_view_sensitive");
  const createReason = createReasonKey ? t(createReasonKey) : writeGate?.reason;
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
  const editUnavailable =
    loading || Boolean(errorKind) || createDenied || revision === null;
  const writeReasonID = useId();
  const nextID = useRef(0);
  const fileInput = useRef<HTMLInputElement>(null);
  // Render's `Ct` starts an editable 0-row card directly in edit mode
  // (`keys.length === 0 && editable ? "editing" : "idle"`, w35/006).
  const [envEdit, setEnvEdit] = useState<CardEditState<EnvVarsDraft>>(() =>
    !editUnavailable && envKeys.length === 0
      ? { draft: emptyEnvDraft(revision), session: 0 }
      : noCardEdit(),
  );
  const [filesEdit, setFilesEdit] = useState<CardEditState<SecretFilesDraft>>(
    () =>
      !editUnavailable && secretFileNames.length === 0
        ? { draft: emptyFilesDraft(revision), session: 0 }
        : noCardEdit(),
  );
  const envDraft = envEdit.draft;
  const filesDraft = filesEdit.draft;
  const setEnvDraft = (
    update: (draft: EnvVarsDraft | null) => EnvVarsDraft | null,
  ) => setEnvEdit((state) => editCardDraft(state, update));
  const setFilesDraft = (
    update: (draft: SecretFilesDraft | null) => SecretFilesDraft | null,
  ) => setFilesEdit((state) => editCardDraft(state, update));
  // Preserve unsaved per-card drafts across a session-expiry redirect (w3/m80
  // t005, w35/m1085): if the session lapses mid-edit, the Apollo auth link
  // hard-navigates to login and this component unmounts — each dirty card's
  // draft is mirrored to sessionStorage so sign-in returns the user to their
  // exact unsaved edits without opening untouched cards.
  const {
    save: persistDraft,
    clear: clearPersistedDraft,
    consumeRestored,
  } = useReauthDraft<StoredEnvironmentDrafts>(`env:${resourceId}`);
  const [restored, setRestored] = useState<{ env: boolean; files: boolean }>({
    env: false,
    files: false,
  });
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
  const [saveError, setSaveError] = useState<Record<EnvListKind, boolean>>({
    env: false,
    files: false,
  });
  const [savingCard, setSavingCard] = useState<EnvListKind | null>(null);
  // Render's save choices for what is saved, and per card the one the main
  // button runs: the default until the owner picks another from that card's
  // menu, which runs it at once and stays on that button, as Render's per-card
  // `Ct` hook does (w1/m700, w35/m1085).
  const choices = saveTarget ? saveChoices(saveTarget) : [];
  const [picked, setPicked] = useState<Record<EnvListKind, DeployMode | null>>({
    env: null,
    files: null,
  });
  const defaultChoice = saveTarget
    ? defaultSaveChoice(saveTarget, choices)
    : DeployMode.NoDeploy;
  const mainChoiceFor = (card: EnvListKind) =>
    choices.find((choice) => choice.id === picked[card]) ??
    choices.find((choice) => choice.id === defaultChoice);
  const modeOf = (id: DeployMode): SaveChoice =>
    saveTarget ? saveModeOf(saveTarget, id) : "only";
  // Render's notice on a choice that would build while the minutes are spent.
  const minutesReason = (id: DeployMode) =>
    minutesSpent && modeOf(id) === "rebuild" ? (
      <PipelineMinutesReason />
    ) : undefined;
  const [exporting, setExporting] = useState(false);
  // The saved values and file contents Edit is loading, each
  // `<card>:<session>:<row id>`: a row has one load at a time, which
  // everything that asks for it shares (Render's `z` skips a row loading or
  // loaded, w1/207), and ending one card's edit never cancels the other
  // card's loads.
  const rowLoads = useRef(new Map<string, Promise<string | null>>());
  const [loadingRows, setLoadingRows] = useState<readonly string[]>([]);
  const loadKey = (card: EnvListKind, rowID: string) =>
    `${card}:${card === "env" ? envEdit.session : filesEdit.session}:${rowID}`;
  // Each card's live edit session: null once unmounted.
  const liveEnvSession = useRef<number | null>(null);
  const liveFilesSession = useRef<number | null>(null);
  useEffect(() => {
    liveEnvSession.current = envEdit.session;
    return () => {
      liveEnvSession.current = null;
    };
  }, [envEdit.session]);
  useEffect(() => {
    liveFilesSession.current = filesEdit.session;
    return () => {
      liveFilesSession.current = null;
    };
  }, [filesEdit.session]);

  // Each list's rows as its card shows them, a staged delete and a new row
  // included: Render's compact lists count the same and expand/compact per
  // card (w1/178, w35/m1085).
  const envRowCount = (envDraft ? envDraft.rows : envKeys).length;
  const fileRowCount = (filesDraft ? filesDraft.rows : secretFileNames).length;
  const envList = useCompactEnvList(
    envEdit.session,
    envDraft !== null,
    envRowCount,
  );
  const filesList = useCompactEnvList(
    filesEdit.session,
    filesDraft !== null,
    fileRowCount,
  );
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

  const envValidation = useMemo(
    () => (envDraft ? validateEnvVarsDraft(envDraft.rows) : {}),
    [envDraft],
  );
  const filesValidation = useMemo(
    () => (filesDraft ? validateSecretFilesDraft(filesDraft.rows) : {}),
    [filesDraft],
  );
  const envPatch = useMemo(
    () => (envDraft ? envVarsDraftPatch(envDraft.rows) : []),
    [envDraft],
  );
  const filesPatch = useMemo(
    () => (filesDraft ? secretFilesDraftPatch(filesDraft.rows) : []),
    [filesDraft],
  );
  const envDirty = envPatch.length > 0;
  const filesDirty = filesPatch.length > 0;
  const anyDirty = envDirty || filesDirty;
  const dirtyRef = useRef({ env: false, files: false });
  useEffect(() => {
    dirtyRef.current = { env: envDirty, files: filesDirty };
  }, [envDirty, filesDirty]);
  const busy = saving || savingCard !== null;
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
  // The values the read view shows: none for a member who may not read them.
  const readRevealed = reveals.value;
  const shownValue = useCallback(
    (kind: RevealKind, name: string) =>
      sensitiveDenied ? null : (readRevealed(kind, name) ?? null),
    [sensitiveDenied, readRevealed],
  );
  // Each draft as its card shows it: a member who may no longer read values
  // loses the ones loaded to show them, as the read view's reveals are lost.
  const shownEnvDraft = useMemo(
    () =>
      envDraft && sensitiveDenied ? withoutLoadedEnvValues(envDraft) : envDraft,
    [envDraft, sensitiveDenied],
  );
  const shownFilesDraft = useMemo(
    () =>
      filesDraft && sensitiveDenied
        ? withoutLoadedFileContents(filesDraft)
        : filesDraft,
    [filesDraft, sensitiveDenied],
  );
  const envOidc = useMemo(
    () =>
      recommendOidc
        ? recommendedOidcProviders(
            shownEnvDraft
              ? shownEnvDraft.rows
              : sortedEnvKeys.map(({ key }) => ({
                  key,
                  value: shownValue("env", key),
                })),
            { isFile: false },
            oidc.providers,
          )
        : [],
    [recommendOidc, shownEnvDraft, sortedEnvKeys, shownValue, oidc.providers],
  );
  const filesOidc = useMemo(
    () =>
      recommendOidc
        ? recommendedOidcProviders(
            shownFilesDraft
              ? shownFilesDraft.rows.map(({ name, content, deleted }) => ({
                  key: name,
                  value: content,
                  deleted,
                }))
              : sortedSecretFileNames.map(({ name }) => ({
                  key: name,
                  value: shownValue("file", name),
                })),
            { isFile: true },
            oidc.providers,
          )
        : [],
    [
      recommendOidc,
      shownFilesDraft,
      sortedSecretFileNames,
      shownValue,
      oidc.providers,
    ],
  );
  // Menu items mirror their trigger's disabled state; see AddVariableMenu.
  // Nothing to export is not an export: an empty list disables it too.
  const exportDisabled =
    loading ||
    Boolean(errorKind) ||
    exporting ||
    sensitiveDenied ||
    envKeys.length === 0;
  const blocker = useBlocker({
    shouldBlockFn: () => anyDirty,
    enableBeforeUnload: anyDirty,
    withResolver: true,
  });

  // Restore any card draft this tab left unsaved, by a reload or a session
  // expiry (the banner names neither, w4/337) — once, in an effect (not a
  // render initializer) so the client's first render still matches the
  // draft-less SSR output and there's no hydration mismatch.
  useEffect(() => {
    const raw = consumeRestored();
    if (!raw) return;
    const saved = parseStoredEnvironmentDrafts(raw);
    if (!saved.envVars && !saved.secretFiles) return;
    // Re-key through THIS mount's allocator before adopting so newly added
    // rows never collide with ids from a previous mount (w4/139).
    if (saved.envVars) {
      const freshEnv = reidentifyEnvVarsDraft(
        saved.envVars,
        () => nextID.current++,
      );
      setEnvEdit((state) =>
        state.draft && state.draft.rows.length > 0
          ? state
          : startCardEdit(state, freshEnv),
      );
    }
    if (saved.secretFiles) {
      const freshFiles = reidentifySecretFilesDraft(
        saved.secretFiles,
        () => nextID.current++,
      );
      setFilesEdit((state) =>
        state.draft && state.draft.rows.length > 0
          ? state
          : startCardEdit(state, freshFiles),
      );
    }
    setRestored({
      env: Boolean(saved.envVars),
      files: Boolean(saved.secretFiles),
    });
  }, [consumeRestored]);

  // Mirror each dirty card's draft to sessionStorage while it holds unsaved
  // changes, and drop it the moment nothing is left to preserve. A value
  // loaded only to be shown stays out: storage holds what was typed.
  useEffect(() => {
    const nextEnv =
      envDraft && envDirty ? withoutLoadedEnvValues(envDraft) : null;
    const nextFiles =
      filesDraft && filesDirty ? withoutLoadedFileContents(filesDraft) : null;
    if (nextEnv || nextFiles) {
      persistDraft({ envVars: nextEnv, secretFiles: nextFiles });
    } else {
      clearPersistedDraft();
    }
  }, [
    envDraft,
    envDirty,
    filesDraft,
    filesDirty,
    persistDraft,
    clearPersistedDraft,
  ]);

  // What a save started opens once no unsaved draft blocks leaving, after the
  // effects above: by then the unsaved-changes blocker lets the page go and
  // the kept draft is gone (w1/208).
  const openAfterSave = useRef<(() => void) | null>(null);
  useEffect(() => {
    if (anyDirty) return;
    const open = openAfterSave.current;
    openAfterSave.current = null;
    open?.();
  }, [anyDirty]);

  // Keep empty editable cards directly in edit mode across async readiness
  // (list load, capability resolution, revision load, retry recovery) and
  // background polls (w35/006). Never discards a user-edited draft.
  const prevSync = useRef({
    editUnavailable,
    envCount: envKeys.length,
    filesCount: secretFileNames.length,
    revision,
  });
  useEffect(() => {
    const prev = prevSync.current;
    prevSync.current = {
      editUnavailable,
      envCount: envKeys.length,
      filesCount: secretFileNames.length,
      revision,
    };
    setEnvEdit((state) =>
      syncEmptyCardEdit(state, {
        editUnavailable,
        wasEditUnavailable: prev.editUnavailable,
        serverCount: envKeys.length,
        prevServerCount: prev.envCount,
        revision,
        prevRevision: prev.revision,
        createEmpty: () => emptyEnvDraft(revision),
      }),
    );
    setFilesEdit((state) =>
      syncEmptyCardEdit(state, {
        editUnavailable,
        wasEditUnavailable: prev.editUnavailable,
        serverCount: secretFileNames.length,
        prevServerCount: prev.filesCount,
        revision,
        prevRevision: prev.revision,
        createEmpty: () => emptyFilesDraft(revision),
      }),
    );
  }, [editUnavailable, envKeys.length, secretFileNames.length, revision]);

  // Each card's Edit, its add button, which stands there while it is edited,
  // and its Save: the keyboard goes from one to the next.
  const envEditRef = useRef<HTMLButtonElement>(null);
  const envAddRef = useRef<HTMLButtonElement>(null);
  const envSaveRef = useRef<HTMLButtonElement>(null);
  const filesEditRef = useRef<HTMLButtonElement>(null);
  const filesAddRef = useRef<HTMLButtonElement>(null);
  const filesSaveRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  function focusCard(card: EnvListKind) {
    focusNext(() =>
      card === "env"
        ? (envEditRef.current ?? envAddRef.current)
        : (filesEditRef.current ?? filesAddRef.current),
    );
  }
  // A row's Delete gives way to its Undo, or leaves with a new row that held
  // nothing.
  function focusRow(card: EnvListKind, rowID: string) {
    const [draft, list, add] =
      card === "env"
        ? [envDraft, envList, envAddRef]
        : [filesDraft, filesList, filesAddRef];
    const index = (draft?.rows ?? []).findIndex((row) => row.id === rowID);
    focusNext(
      () => rowButton(document.getElementById(list.id), index) ?? add.current,
    );
  }

  // Puts the focus in the first field of the last row added, a variable's key
  // or a file's name, as Render's form does after a press by mouse too
  // (w3-routine/375).
  function addRows(card: EnvListKind, add: () => void) {
    flushSync(add);
    const list = document.getElementById(
      (card === "env" ? envList : filesList).id,
    );
    [...(list?.querySelectorAll("input") ?? [])].at(-1)?.focus();
  }

  function setCardFlag(
    setter: React.Dispatch<React.SetStateAction<Record<EnvListKind, boolean>>>,
    card: EnvListKind,
    value: boolean,
  ) {
    setter((state) =>
      state[card] === value ? state : { ...state, [card]: value },
    );
  }

  function beginEnvEdit() {
    if (editUnavailable || cardsLoading) return;
    const fresh = createEnvVarsDraft(
      sortedEnvKeys.map((entry) => entry.key),
      blueprintManagedKeys,
      (key) => shownValue("env", key),
    );
    // Captured with the names snapshot, in the same click: the draft's base is
    // the state the user saw when they chose Edit, never a later poll (w4/m161).
    setEnvEdit((state) =>
      startCardEdit(
        state,
        revision ? { ...fresh, baseRevision: revision } : fresh,
      ),
    );
    setCardFlag(setSaveError, "env", false);
    setCardFlag(setRestored, "env", false);
    focusCard("env");
  }

  function beginFilesEdit() {
    if (editUnavailable || cardsLoading) return;
    const fresh = createSecretFilesDraft(
      sortedSecretFileNames.map((entry) => entry.name),
      (name) => shownValue("file", name),
    );
    setFilesEdit((state) =>
      startCardEdit(
        state,
        revision ? { ...fresh, baseRevision: revision } : fresh,
      ),
    );
    setCardFlag(setSaveError, "files", false);
    setCardFlag(setRestored, "files", false);
    focusCard("files");
  }

  // Render's `Ct` reset helper (`A`): when Cancel or Save leaves 0 rows on an
  // editable card, reset to an empty draft and stay in edit mode; otherwise
  // return to read mode (w35/006).
  function resetEnvEdit(
    nextRowsRemaining: number,
    nextRevision: string | null | undefined = revision,
  ) {
    setEnvEdit((state) =>
      nextRowsRemaining === 0 && !editUnavailable
        ? startCardEdit(state, emptyEnvDraft(nextRevision))
        : endCardEdit(state),
    );
    setCardFlag(setSaveError, "env", false);
    setCardFlag(setRestored, "env", false);
    setImportOpen(false);
  }

  function resetFilesEdit(
    nextRowsRemaining: number,
    nextRevision: string | null | undefined = revision,
  ) {
    setFilesEdit((state) =>
      nextRowsRemaining === 0 && !editUnavailable
        ? startCardEdit(state, emptyFilesDraft(nextRevision))
        : endCardEdit(state),
    );
    setCardFlag(setSaveError, "files", false);
    setCardFlag(setRestored, "files", false);
    setContentRowID(null);
  }

  function cancelEnvEdit() {
    resetEnvEdit(envKeys.length);
  }

  function cancelFilesEdit() {
    resetFilesEdit(secretFileNames.length);
  }

  // Deleting a row that was never saved and has nothing in it drops it
  // outright. Any other row is only staged, struck through with Undo, as
  // Render's Delete marks it with Restore (w4/776): the save sends the delete
  // for a saved row and leaves a new one out.
  function updateEnvRow(id: string, update: Partial<EnvDraftRow>) {
    if (writeRefused) return;
    setEnvDraft((current) =>
      current
        ? { ...current, rows: patchDraftRows(current.rows, id, update) }
        : current,
    );
  }

  function updateFileRow(id: string, update: Partial<SecretFileDraftRow>) {
    if (writeRefused) return;
    setFilesDraft((current) =>
      current
        ? { ...current, rows: patchDraftRows(current.rows, id, update) }
        : current,
    );
  }

  // Loads what a saved row holds into its card's draft, where it can be
  // changed. One audited reveal per row and card edit: none for a row loading
  // or loaded. It answers null, and leaves the draft alone, when the read
  // failed or that card's edit has ended.
  function loadRow(
    card: EnvListKind,
    rowID: string,
    reveal: () => Promise<string>,
    apply: (value: string) => void,
    onError?: (err: unknown) => void,
  ): Promise<string | null> {
    const session = card === "env" ? envEdit.session : filesEdit.session;
    const load = loadKey(card, rowID);
    const pending = rowLoads.current.get(load);
    if (pending) return pending;
    const started = reveal()
      .then((value) => {
        const live =
          card === "env" ? liveEnvSession.current : liveFilesSession.current;
        if (live !== session) return null;
        apply(value);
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
    const { session } = envEdit;
    return loadRow(
      "env",
      row.id,
      () => revealEnv(key),
      (value) =>
        setEnvEdit((state) =>
          state.session === session
            ? editCardDraft(state, (current) =>
                current ? withLoadedValue(current, row.id, value) : current,
              )
            : state,
        ),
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
    const { session } = filesEdit;
    return loadRow(
      "files",
      row.id,
      () => revealFile(name),
      (content) =>
        setFilesEdit((state) =>
          state.session === session
            ? editCardDraft(state, (current) =>
                current ? withLoadedContent(current, row.id, content) : current,
              )
            : state,
        ),
      onError,
    );
  }

  function addVariable(generated = false) {
    if (!envDraft || createDenied || cardsLoading) return;
    const id = `new-env:${nextID.current++}`;
    const value = generated ? generateEnvValue() : "";
    setEnvDraft((current) => {
      if (!current) return current;
      // Trimmed, as validation and the save patch compare keys: a padded
      // " NEW_SECRET " already holds the name (w4/286).
      const existing = new Set(current.rows.map((row) => row.key.trim()));
      let key = generated ? "NEW_SECRET" : "";
      let suffix = 2;
      while (key && existing.has(key)) key = `NEW_SECRET_${suffix++}`;
      return {
        ...current,
        rows: [
          ...current.rows,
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

  // Render's Datastore URL adds its row as its ADD does, behind the rows
  // already there: a key the draft holds is marked by the duplicate rule
  // (w4/m1190). The URL is read after the choice, so a draft that ended or
  // started again since takes nothing.
  function addDatastoreUrl(key: string, value: string) {
    if (createDenied) return;
    const { session } = envEdit;
    const id = `new-env:${nextID.current++}`;
    setEnvEdit((state) =>
      state.session === session
        ? editCardDraft(state, (current) =>
            current
              ? {
                  ...current,
                  rows: [
                    ...current.rows,
                    {
                      id,
                      originalKey: null,
                      key,
                      value,
                      valueChanged: true,
                      deleted: false,
                    },
                  ],
                }
              : current,
          )
        : state,
    );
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
    setEnvDraft((current) =>
      current
        ? {
            ...current,
            rows: [
              ...current.rows.filter((row) => !isEmptyNewRow(row)),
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
    if (writeRefused) return;
    setEnvDraft((current) =>
      current
        ? {
            ...current,
            rows: [...current.rows, ...variableRows(entries)],
          }
        : current,
    );
    updateEnvRow(rowID, { deleted: true });
  }

  function pasteFiles(rowID: string, entries: DotenvEntry[]) {
    if (writeRefused) return;
    setFilesDraft((current) =>
      current
        ? {
            ...current,
            rows: [
              ...current.rows,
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
    updateFileRow(rowID, { deleted: true });
  }

  function addSecretFile() {
    if (!filesDraft || createDenied || cardsLoading) return;
    setFilesDraft((current) =>
      current
        ? {
            ...current,
            rows: [
              ...current.rows,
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
    if (!selected || !filesDraft || createDenied || cardsLoading) return;
    const { session } = filesEdit;
    const decoded: SecretFileDraftRow[] = [];
    // Render's Upload files takes each file as it is: a name that breaks the
    // rule, or contents past the 1 MiB limit, become a row the rules mark,
    // fixed before Save (w4/792, w4/800; w4/628 skipped both). A file too
    // large to read into memory is added unread: the row counts its size, so
    // the limit rule marks it until it is removed (w4/804). Contents that are
    // not UTF-8 text are added as Render's readAsText reads them (w4/808;
    // w8-routine/029 skipped them). As Render's loop does, a file that cannot
    // be read ends the selection, keeping the files read before it.
    try {
      for (const file of Array.from(selected)) {
        const unread = file.size > MAX_SECRET_FILE_READ_BYTES;
        const content = unread
          ? ""
          : decodeUploadedFile(await file.arrayBuffer());
        decoded.push({
          id: `upload-file:${nextID.current++}`,
          originalName: null,
          name: file.name,
          content,
          contentChanged: true,
          deleted: false,
          ...(unread && { unreadBytes: file.size }),
        });
      }
    } catch {
      // The rest of the selection is left out, as on Render.
    }
    if (!decoded.length || liveFilesSession.current !== session) return;
    addRows("files", () =>
      setFilesEdit((state) => admitUploadedFiles(state, session, decoded)),
    );
  }

  async function exportEnvironment(kind: "copy" | "download" | "group") {
    if (sensitiveDenied || (kind === "group" && !canCreate)) return;
    setExporting(true);
    try {
      const values = await Promise.all(
        sortedEnvKeys.map(async ({ key }) => ({
          key,
          value: await revealEnv(key),
        })),
      );
      if (kind === "group") {
        // Held by the page, never in the URL (w4/m739).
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
        const file = `${shownName(resourceName, resourceId)}.env`;
        downloadEnvFile(file, `${formatted}\n`);
        toast.success(t("services.envExportSuccess", { file }));
      }
    } catch {
      toast.error(t("services.envExportError"));
    } finally {
      setExporting(false);
    }
  }

  async function commit(card: EnvListKind, mode: DeployMode) {
    const cardDraft = card === "env" ? envDraft : filesDraft;
    const cardDirty = card === "env" ? envDirty : filesDirty;
    const cardValid = isValidationClear(
      card === "env" ? envValidation : filesValidation,
    );
    if (createDenied || busy || !cardDraft || !cardDirty || !cardValid) return;
    const choice = modeOf(mode);
    setCardFlag(setSaveError, card, false);
    // A revision-aware draft with no base was stored before drafts carried one.
    // Sending it with today's revision would overwrite whatever changed since,
    // and sending none would be an unchecked write — so it stays visible but
    // cannot save until the user discards it and edits afresh (w4/m161).
    if (revision !== undefined && !cardDraft.baseRevision) {
      setCardFlag(setSaveError, card, true);
      toast.error(t("services.environmentDraftStale"));
      return;
    }
    const cardPatch: EnvironmentPatchInput =
      card === "env"
        ? { envVars: envPatch, secretFiles: [] }
        : { envVars: [], secretFiles: filesPatch };
    const baseRevision = cardDraft.baseRevision;
    // Render opens what a save started only while the owner is still on the
    // page they saved from (`captureStartPath`, `isSamePath`, w1/208).
    const open = openStarted();
    let result: Awaited<ReturnType<EnvironmentEditorProps["save"]>>;
    setSavingCard(card);
    try {
      result = await save(cardPatch, choice, baseRevision);
    } catch (err) {
      // The draft and its base survive a refusal. A revision conflict is never
      // retried with a fresher token: the user decides what to keep.
      setCardFlag(setSaveError, card, true);
      focusNext(() => (card === "env" ? envSaveRef : filesSaveRef).current);
      toast.error(
        hasGraphQLErrorCode(err, "ENV_GROUP_REVISION_CONFLICT")
          ? t("services.environmentDraftStale")
          : adminOnlyErrorMessage(
              err,
              t(
                card === "env"
                  ? "services.envVarsSaveError"
                  : "services.secretFilesSaveError",
              ),
              t,
            ),
      );
      return;
    } finally {
      setSavingCard(null);
    }

    const otherDirtyNow =
      card === "env" ? dirtyRef.current.files : dirtyRef.current.env;
    const to =
      saveTarget && saveTarget.kind !== "envGroup"
        ? startedLocation(saveTarget, resourceId, mode, result.started)
        : null;
    // Never navigate away over unsaved edits still open in the sibling card.
    if (to && !otherDirtyNow) openAfterSave.current = () => open(to);
    // The save committed even if a follow-up read or deploy failed. Reset only
    // this card's edit (staying in edit mode if the save left 0 rows, as
    // Render's `Ct` does, w35/006) and clear only this card's reveals; if the
    // sibling card is open from the exact revision this CAS save just
    // advanced, hand the committed revision forward so saving the sibling next
    // does not trip a self-conflict (w35/m1085).
    const remainingRows = cardDraft.rows.filter((row) => !row.deleted).length;
    const nextRevision = result.revision ?? revision;
    if (card === "env") {
      resetEnvEdit(remainingRows, nextRevision);
      reveals.clear("env");
      if (baseRevision && result.revision) {
        const committedRevision = result.revision;
        setFilesEdit((state) =>
          advanceDraftRevision(state, baseRevision, committedRevision),
        );
      }
    } else {
      resetFilesEdit(remainingRows, nextRevision);
      reveals.clear("file");
      if (baseRevision && result.revision) {
        const committedRevision = result.revision;
        setEnvEdit((state) =>
          advanceDraftRevision(state, baseRevision, committedRevision),
        );
      }
    }
    focusCard(card);
    if (result.refreshFailed) {
      toast.warning(t("services.environmentSavedRefreshFailed"));
    }
    // Render's toast (`Jce`, a group's `Lt`): names the card that was saved
    // (`isFile`) for this kind, then what the choice's label says it starts,
    // whatever the server started (w4/805), or a warning kept until dismissed
    // when bex-api refused it. Render offers no retry (w4/793, w4/801).
    const title = t(updatedTitle(card, saveTarget));
    const triggers =
      choices.find((option) => option.id === mode)?.triggers ?? null;
    const named =
      saveTarget?.kind === "envGroup" && triggers ? "linkedDeploys" : triggers;
    if (
      choice !== "only" &&
      (result.rolloutFailed || result.failedServiceIds?.length)
    ) {
      toastChange(t, title, named, result.rolloutError ?? "");
    } else if (!result.refreshFailed) {
      toastChange(t, title, named, null);
    }
  }

  const contentRow = shownFilesDraft?.rows.find(
    (row) => row.id === contentRowID,
  );
  const showRestoredBanner =
    (restored.env && envDraft != null) ||
    (restored.files && filesDraft != null);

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

  // Each row's handlers keep one identity across renders and take the row
  // (or its id) back, so the memoized rows a keystroke leaves alone do not
  // re-render: only the row typed into does (w36/m1150).
  const changeEnvRow = useStableHandler(
    (rowID: string, update: Partial<EnvDraftRow>) => {
      updateEnvRow(rowID, update);
      if ("deleted" in update) focusRow("env", rowID);
    },
  );
  const loadEnvValue = useStableHandler(loadValue);
  const pasteEnvRow = useStableHandler(pasteVariables);
  const changeFileRow = useStableHandler(
    (rowID: string, update: Partial<SecretFileDraftRow>) => {
      updateFileRow(rowID, update);
      if ("deleted" in update) focusRow("files", rowID);
    },
  );
  const pasteFileRow = useStableHandler(pasteFiles);
  const loadFileContent = useStableHandler((row: SecretFileDraftRow) => {
    void loadContent(row, (err) => revealFailed("file", err));
  });
  const openFileContent = useStableHandler((rowID: string) => {
    if (!createDenied) setContentRowID(rowID);
  });
  const toggleReveal = useStableHandler(
    (kind: RevealKind, name: string, button: HTMLElement) => {
      if (sensitiveDenied) return;
      reveals.toggle(kind, name);
      // It is off while the value loads.
      focusNext(() => button);
    },
  );
  const readReveal = useStableHandler(readFresh);

  return (
    <div className="space-y-6">
      {showRestoredBanner ? (
        <Alert>
          <Undo2 />
          <AlertTitle>{t("services.environmentRestoredTitle")}</AlertTitle>
          <AlertDescription>
            <p>{t("services.environmentRestoredBody")}</p>
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                if (restored.env) cancelEnvEdit();
                if (restored.files) cancelFilesEdit();
                focusCard(restored.env ? "env" : "files");
              }}
            >
              {t("services.environmentRestoredDiscard")}
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}

      {(envDraft || filesDraft) && createDenied ? (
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
        }}
        error={
          errorKind
            ? {
                kind: errorKind,
                title:
                  (errorKind === "forbidden"
                    ? copy?.envForbiddenTitle
                    : undefined) ?? t(ENV_ERROR_COPY[errorKind].title),
                body:
                  (errorKind === "forbidden"
                    ? (refusalBody ?? copy?.envForbiddenBody)
                    : undefined) ?? t(ENV_ERROR_COPY[errorKind].body),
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
            {!envDraft ? (
              <PermissionTooltip reason={createReason}>
                <Button
                  ref={envEditRef}
                  size="sm"
                  // Neutral, as Render's is: the header's Manual Deploy is the
                  // screen's filled action, and while editing Save is.
                  variant="outline"
                  disabled={editUnavailable || cardsLoading}
                  onClick={beginEnvEdit}
                >
                  <Pencil /> {t("services.environmentEdit")}
                </Button>
              </PermissionTooltip>
            ) : (
              <AddVariableMenu
                addRef={envAddRef}
                disabled={createDenied || cardsLoading}
                reason={createReason}
                onAdd={() => addRows("env", () => addVariable(false))}
                // The closed menu hands the focus back to its split button,
                // as Render's does.
                onGenerate={() => addVariable(true)}
                onImport={() => setImportOpen(true)}
                datastoreUrlScope={datastoreUrlScope}
                onAddDatastoreUrl={addDatastoreUrl}
              />
            )}
          </>
        }
        isEmpty={envRowCount === 0}
        list={envList}
        footer={
          // Render's `yr` hides Save/Cancel when an empty card starts in edit
          // mode with no rows staged yet (`keys.length > 0 || isDirty`, w35/006).
          envDraft && envDraft.rows.length > 0 ? (
            <CardSaveFooter
              card="env"
              saveRef={envSaveRef}
              changeCount={envPatch.length}
              valid={isValidationClear(envValidation)}
              saving={savingCard === "env"}
              busy={busy}
              createDenied={createDenied}
              createReason={createReason}
              saveError={saveError.env}
              choices={choices}
              mainChoice={mainChoiceFor("env")}
              minutesReason={minutesReason}
              onCancel={() => {
                cancelEnvEdit();
                focusCard("env");
              }}
              onCommit={(mode) => void commit("env", mode)}
              onPick={(mode) => setPicked((state) => ({ ...state, env: mode }))}
            />
          ) : null
        }
      >
        {shownEnvDraft
          ? shownEnvDraft.rows.map((row) => (
              <EnvDraftItem
                key={row.id}
                row={row}
                error={envValidation[row.id]}
                disabled={createDenied}
                fieldsDisabled={writeRefused}
                permissionDescriptionID={writeReasonID}
                externalUrlScope={externalUrlScope}
                revealDisabled={sensitiveDenied}
                revealReason={sensitiveReason}
                loadingValue={loadingRows.includes(loadKey("env", row.id))}
                onLoadValue={loadEnvValue}
                focusNext={focusNext}
                onRowChange={changeEnvRow}
                onPasteEntries={pasteEnvRow}
              />
            ))
          : sortedEnvKeys.map(({ id, key }) => (
              <SensitiveViewItem
                key={id}
                kind="env"
                name={key}
                blueprintNote={blueprintManagedKeys.has(key)}
                value={sensitiveDenied ? undefined : reveals.value("env", key)}
                loading={reveals.busy("env", key)}
                revealDisabled={sensitiveDenied}
                revealReason={sensitiveReason}
                onToggle={toggleReveal}
                onRead={readReveal}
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
        }}
        error={
          errorKind
            ? {
                kind: errorKind,
                title:
                  (errorKind === "forbidden"
                    ? copy?.secretFilesForbiddenTitle
                    : undefined) ?? t(FILES_ERROR_COPY[errorKind].title),
                // The variables card's Try again reloads both lists; a second
                // button here would retry the same thing (generic failures).
                body:
                  errorKind === "generic"
                    ? t("services.secretFilesReloadWithVariables")
                    : ((errorKind === "forbidden"
                        ? (refusalBody ?? copy?.secretFilesForbiddenBody)
                        : undefined) ?? t(FILES_ERROR_COPY[errorKind].body)),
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
        action={
          // Read mode: existing files (and the rows the card draws while they
          // load) carry the card's own Edit, as Render's `Er` does (w35/m1085).
          // Editable empty cards start directly in edit mode with Add secret
          // file and Upload files in the header (w35/006).
          !filesDraft && readRows.files > 0 && !errorKind ? (
            <PermissionTooltip reason={createReason}>
              <Button
                ref={filesEditRef}
                size="sm"
                variant="outline"
                disabled={editUnavailable || cardsLoading}
                onClick={beginFilesEdit}
              >
                <Pencil /> {t("services.environmentEdit")}
              </Button>
            </PermissionTooltip>
          ) : filesDraft ? (
            <>
              <PermissionTooltip reason={createReason}>
                <Button
                  ref={filesAddRef}
                  size="sm"
                  variant="outline"
                  disabled={createDenied || cardsLoading}
                  onClick={() => addRows("files", addSecretFile)}
                >
                  <FilePlus2 /> {t("services.secretFileAdd")}
                </Button>
              </PermissionTooltip>
              <PermissionTooltip reason={createReason}>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={createDenied || cardsLoading}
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
                disabled={createDenied || cardsLoading}
                onChange={(event) => {
                  void uploadFiles(event.target.files);
                  event.target.value = "";
                }}
              />
            </>
          ) : null
        }
        isEmpty={fileRowCount === 0}
        list={filesList}
        footer={
          filesDraft && filesDraft.rows.length > 0 ? (
            <CardSaveFooter
              card="files"
              saveRef={filesSaveRef}
              changeCount={filesPatch.length}
              valid={isValidationClear(filesValidation)}
              saving={savingCard === "files"}
              busy={busy}
              createDenied={createDenied}
              createReason={createReason}
              saveError={saveError.files}
              choices={choices}
              mainChoice={mainChoiceFor("files")}
              minutesReason={minutesReason}
              onCancel={() => {
                cancelFilesEdit();
                focusCard("files");
              }}
              onCommit={(mode) => void commit("files", mode)}
              onPick={(mode) =>
                setPicked((state) => ({ ...state, files: mode }))
              }
            />
          ) : null
        }
      >
        {shownFilesDraft
          ? shownFilesDraft.rows.map((row) => (
              <FileDraftItem
                key={row.id}
                row={row}
                error={filesValidation[row.id]}
                disabled={createDenied}
                fieldsDisabled={writeRefused}
                permissionDescriptionID={writeReasonID}
                loadingContent={loadingRows.includes(loadKey("files", row.id))}
                onLoadContent={loadFileContent}
                onRowChange={changeFileRow}
                onPasteEntries={pasteFileRow}
                onContent={openFileContent}
              />
            ))
          : sortedSecretFileNames.map(({ id, name }) => (
              <SensitiveViewItem
                key={id}
                kind="file"
                name={name}
                value={
                  sensitiveDenied ? undefined : reveals.value("file", name)
                }
                loading={reveals.busy("file", name)}
                revealDisabled={sensitiveDenied}
                revealReason={sensitiveReason}
                onToggle={toggleReveal}
                onRead={readReveal}
              />
            ))}
      </EnvironmentSection>

      <EnvImportDialog
        open={importOpen && !writeRefused}
        held={createDenied}
        onOpenChange={(open) => {
          if (!writeRefused) setImportOpen(open);
        }}
        onImport={importVariables}
      />
      {contentRow ? (
        <SecretFileContentDialog
          open
          name={contentRow.name || t("services.secretFileUntitled")}
          description={copy?.secretFileDialogDescription}
          content={contentRow.content}
          unread={contentRow.unreadBytes != null}
          disabled={writeRefused}
          held={createDenied}
          reveal={
            contentRow.originalName && !sensitiveDenied && !createDenied
              ? () => loadContent(contentRow)
              : undefined
          }
          onOpenChange={(open) => {
            if (!open) setContentRowID(null);
          }}
          onSave={(content, changed) =>
            updateFileRow(contentRow.id, {
              content,
              contentChanged: contentRow.contentChanged || changed,
              // Typed contents replace the file the upload never read.
              ...(changed && { unreadBytes: undefined }),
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
          cancelEnvEdit();
          cancelFilesEdit();
          blocker.proceed?.();
        }}
      />
    </div>
  );
}

function emptyEnvDraft(revision: string | null | undefined): EnvVarsDraft {
  const fresh = createEnvVarsDraft([]);
  return revision ? { ...fresh, baseRevision: revision } : fresh;
}

function emptyFilesDraft(
  revision: string | null | undefined,
): SecretFilesDraft {
  const fresh = createSecretFilesDraft([]);
  return revision ? { ...fresh, baseRevision: revision } : fresh;
}

function syncEmptyCardEdit<
  D extends { rows: readonly unknown[]; baseRevision?: string },
>(
  state: CardEditState<D>,
  {
    editUnavailable,
    wasEditUnavailable,
    serverCount,
    prevServerCount,
    revision,
    prevRevision,
    createEmpty,
  }: {
    editUnavailable: boolean;
    wasEditUnavailable: boolean;
    serverCount: number;
    prevServerCount: number;
    revision: string | null | undefined;
    prevRevision: string | null | undefined;
    createEmpty: () => D;
  },
): CardEditState<D> {
  if (state.draft) {
    if (state.draft.rows.length === 0) {
      if (editUnavailable || (prevServerCount === 0 && serverCount > 0)) {
        return endCardEdit(state);
      }
      const nextBase = revision || undefined;
      if (prevRevision !== revision && state.draft.baseRevision !== nextBase) {
        return editCardDraft(state, (current) =>
          current ? { ...current, baseRevision: nextBase } : current,
        );
      }
    }
    return state;
  }
  if (
    !editUnavailable &&
    serverCount === 0 &&
    (wasEditUnavailable || prevServerCount > 0)
  ) {
    return startCardEdit(state, createEmpty());
  }
  return state;
}

function patchDraftRows<R extends EnvDraftRow | SecretFileDraftRow>(
  rows: readonly R[],
  id: string,
  update: Partial<R>,
): R[] {
  return rows.flatMap((row) =>
    row.id !== id
      ? [row]
      : isEmptyNewRow(row) && update.deleted
        ? []
        : [{ ...row, ...update }],
  );
}

function advanceDraftRevision<D extends { baseRevision?: string }>(
  state: CardEditState<D>,
  fromRevision: string,
  toRevision: string,
): CardEditState<D> {
  return state.draft?.baseRevision === fromRevision
    ? editCardDraft(state, (current) =>
        current ? { ...current, baseRevision: toRevision } : current,
      )
    : state;
}

const CARD_FOOTER_COPY: Record<
  EnvListKind,
  {
    editingTitle: keyof typeof en;
    saveError: keyof typeof en;
    unsavedCount: keyof typeof en;
  }
> = {
  env: {
    editingTitle: "services.envEditingTitle",
    saveError: "services.envVarsSaveError",
    unsavedCount: "services.environmentUnsavedVariables",
  },
  files: {
    editingTitle: "services.secretFilesEditingTitle",
    saveError: "services.secretFilesSaveError",
    unsavedCount: "services.environmentUnsavedFiles",
  },
};

/**
 * Shared save-choice bar rendered at the bottom of whichever card is in Edit
 * mode (Variables or Secret Files). Keeping the save-choice split button in
 * one component ensures both cards offer the same page choices and adapt
 * together if the choice rules change (w1/m700, w35/m1085).
 */
function CardSaveFooter({
  card,
  saveRef,
  changeCount,
  valid,
  saving,
  busy,
  createDenied,
  createReason,
  saveError,
  choices,
  mainChoice,
  minutesReason,
  onCancel,
  onCommit,
  onPick,
}: {
  card: EnvListKind;
  saveRef: RefObject<HTMLButtonElement | null>;
  changeCount: number;
  valid: boolean;
  saving: boolean;
  busy: boolean;
  createDenied: boolean;
  createReason?: string;
  saveError: boolean;
  choices: readonly DeployChoice[];
  mainChoice: DeployChoice | undefined;
  minutesReason: (id: DeployMode) => React.ReactNode;
  onCancel: () => void;
  onCommit: (mode: DeployMode) => void;
  onPick: (mode: DeployMode) => void;
}) {
  const { t } = useTranslations();
  const dirty = changeCount > 0;
  const saveDisabled = !dirty || !valid || busy || createDenied;
  const mainBlocked = mainChoice ? minutesReason(mainChoice.id) : undefined;
  const copy = CARD_FOOTER_COPY[card];

  return (
    <CardFooter className="flex-col items-stretch gap-3 border-t @2xl/page:flex-row @2xl/page:items-center @2xl/page:justify-between">
      <div className="min-w-0">
        {/* Until something changes the bar says this card's draft is open and
            empty; it never claims unsaved changes it does not hold. On a
            narrow page the status line under it says enough; the title stays
            for screen readers and the bar keeps one line. */}
        <p className="font-medium @max-2xl/page:sr-only">
          {t(dirty ? "services.environmentUnsavedTitle" : copy.editingTitle)}
        </p>
        <p
          className="text-muted-foreground text-sm max-md:text-base"
          aria-live="polite"
        >
          {dirty
            ? t(copy.unsavedCount, { count: changeCount })
            : t("services.environmentNoChanges")}
        </p>
        {saveError ? (
          <p className="text-destructive text-sm" role="alert">
            {t(copy.saveError)}
          </p>
        ) : null}
      </div>
      {/* One row at every width: on a phone the two stacked buttons
          took a fifth of the screen from the rows being edited. */}
      <div className="flex gap-2">
        <Button variant="outline" disabled={saving} onClick={onCancel}>
          {t("services.envCancel")}
        </Button>
        {mainChoice ? (
          <DropdownMenu>
            <PermissionTooltip reason={createReason ?? mainBlocked}>
              <div className="flex min-w-0 flex-1 @2xl/page:flex-none">
                {/* A choice's words wrap on a phone rather than
                    widen the bar or lose their end (w1/m700). */}
                <Button
                  ref={saveRef}
                  className="h-auto min-h-9 min-w-0 flex-1 rounded-r-none py-1.5 whitespace-normal @2xl/page:flex-none"
                  disabled={saveDisabled || mainBlocked != null}
                  onClick={() => onCommit(mainChoice.id)}
                >
                  {saving ? <Loader2 className="animate-spin" /> : <Check />}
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
                    onPick(choice.id);
                    onCommit(choice.id);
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
              ref={saveRef}
              className="flex-1 @2xl/page:flex-none"
              disabled={saveDisabled}
              onClick={() => onCommit(DeployMode.NoDeploy)}
            >
              {saving ? <Loader2 className="animate-spin" /> : <Check />}
              {t("services.environmentSave")}
            </Button>
          </PermissionTooltip>
        )}
      </div>
    </CardFooter>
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
  loading,
  error,
  head,
  isEmpty,
  empty,
  list,
  after,
  footer,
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
  empty: { title: string; body: string };
  /** Render's compact list: its height, Show more / Show less, its top. */
  list: CompactEnvList;
  /** Under the list, as Render's OIDC recommendation sits under its rows. */
  after?: React.ReactNode;
  /** Card-local edit footer (Cancel + Save choices) while this card is edited. */
  footer?: React.ReactNode;
  children: React.ReactNode;
}) {
  const { t } = useTranslations();
  const titleID = useId();
  const rowsID = useId();
  return (
    <Card role="region" aria-labelledby={titleID}>
      <CardHeader className={ENV_CARD_HEADER_CLASS}>
        <div>
          <CardTitle id={titleID} as={headingLevel}>
            {title}
          </CardTitle>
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
        {loading ? (
          <EnvListSkeleton rows={skeletonRows} empty={empty} />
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
                <EmptyCopy title={empty.title} body={empty.body} />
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
            <CompactListToggle list={list} controlsId={rowsID} />
            {after}
          </>
        )}
      </CardContent>
      {!loading && footer ? footer : null}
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

const SensitiveViewItem = memo(function SensitiveViewItem({
  kind,
  name,
  value,
  loading,
  revealDisabled,
  revealReason,
  blueprintNote = false,
  onToggle,
  onRead,
}: {
  kind: RevealKind;
  name: string;
  value: string | undefined;
  loading: boolean;
  revealDisabled: boolean;
  revealReason?: string;
  /** Say the next Blueprint sync writes the file's value back (w4/m741). */
  blueprintNote?: boolean;
  onToggle: (kind: RevealKind, name: string, button: HTMLElement) => void;
  /** Reads the value afresh to copy it; null when it could not. */
  onRead: (kind: RevealKind, name: string) => Promise<string | null>;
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
            onClick={(event) => onToggle(kind, name, event.currentTarget)}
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
              <span
                aria-hidden={visible || undefined}
                className={cn(visible && "invisible")}
              >
                {t("services.envReveal")}
              </span>
              <span
                aria-hidden={!visible || undefined}
                className={cn(!visible && "invisible")}
              >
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
            onClick={() => void onRead(kind, name).then(copy)}
          >
            <Copy />
          </Button>
        </PermissionTooltip>
      </div>
    </div>
  );
});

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
          data-row-button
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

/**
 * Whether a field was left, by someone who clicked or pressed a key in it, and
 * the handlers that tell. Add puts the focus in the new row's field, and a
 * click elsewhere is not leaving it: a second Add would call the first row's
 * blank field wrong (w3-routine/375).
 */
function useTouched() {
  const [touched, setTouched] = useState(false);
  const used = useRef(false);
  const use = () => {
    used.current = true;
  };
  return [
    touched,
    {
      onPointerDown: use,
      onKeyDown: use,
      onBlur: () => setTouched(used.current),
    },
  ] as const;
}

/**
 * The line under a row's name: a new row's naming rule, or the error in its
 * place. The rule keeps its room unseen under the error, which often shows as
 * the mouse goes down elsewhere: a shorter line then would move the button
 * under the pointer, and lose the click (w3-routine/380).
 */
function NameNote({
  rule,
  error,
  errorId,
}: {
  rule: string | null;
  error: string | null;
  /** What the field names in `aria-describedby` while it is wrong. */
  errorId: string;
}) {
  if (rule === null && error === null) return null;
  return (
    <div className="grid grid-cols-1 text-xs [&>*]:[grid-area:1/1]">
      {rule !== null ? (
        <p
          aria-hidden={error !== null || undefined}
          className={cn("text-muted-foreground", error !== null && "invisible")}
        >
          {rule}
        </p>
      ) : null}
      {error !== null ? (
        <p id={errorId} className="text-destructive" role="alert">
          {error}
        </p>
      ) : null}
    </div>
  );
}

// eslint-disable-next-line complexity -- one memoized row of the editor: the score counts its per-cell render conditions, and a split would put memo boundaries inside a row
const EnvDraftItem = memo(function EnvDraftItem({
  row,
  error,
  disabled,
  fieldsDisabled,
  permissionDescriptionID,
  externalUrlScope,
  revealDisabled,
  revealReason,
  loadingValue,
  onLoadValue,
  focusNext,
  onRowChange,
  onPasteEntries,
}: {
  row: EnvDraftRow;
  error?: EnvVarsValidation[string];
  /** The row's buttons are off: the change is refused or being checked. */
  disabled: boolean;
  /** Its text fields are off too: the change is refused. */
  fieldsDisabled: boolean;
  permissionDescriptionID?: string;
  externalUrlScope?: ExternalUrlScope;
  /** The member may not read values: a saved one stays a blank to replace. */
  revealDisabled: boolean;
  revealReason?: string;
  /** This row's saved value is being loaded. */
  loadingValue: boolean;
  /**
   * The row's value, a saved one loaded into the draft once (w1/207); null
   * when it may not or could not be read.
   */
  onLoadValue: (row: EnvDraftRow) => Promise<string | null>;
  /** The card's, not one per row: a button pressed in another row since then
   *  is where the keyboard belongs. */
  focusNext: ReturnType<typeof useFocusNext>;
  onRowChange: (rowID: string, update: Partial<EnvDraftRow>) => void;
  /** A .env pasted into the row's Key field, which replaces the row. */
  onPasteEntries: (rowID: string, entries: DotenvEntry[]) => void;
}) {
  const { t } = useTranslations();
  const onChange = (update: Partial<EnvDraftRow>) =>
    onRowChange(row.id, update);
  const loadValue = () => onLoadValue(row);
  const keyErrorId = useId();
  const valueErrorId = useId();
  // A pristine new row's empty key is invalid but hasn't been gotten *wrong*
  // yet: the rule renders as neutral helper text until the user types or
  // leaves the field, as a secret file's name does (w6/057, w4/543).
  const [touched, touch] = useTouched();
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
    void loadValue();
  };
  const generateRef = useRef<HTMLButtonElement>(null);
  const copyRef = useRef<HTMLButtonElement>(null);
  const revealRef = useRef<HTMLButtonElement>(null);
  const copy = useCopyValue(row.key.trim());
  // A value the row holds is written in the click itself; a saved one is
  // loaded first and stays masked (w1/255).
  const copyValue = () => {
    if (row.value != null) copy(row.value);
    else void loadValue().then(copy);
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
          disabled={fieldsDisabled}
          aria-describedby={
            showKeyError
              ? keyErrorId
              : fieldsDisabled
                ? permissionDescriptionID
                : undefined
          }
          onChange={(event) => onChange({ key: event.target.value })}
          onPaste={(event) => {
            const entries = takeDotenvPaste(event);
            if (entries.length > 0) onPasteEntries(row.id, entries);
          }}
          onFocus={() => void loadValue()}
          {...touch}
          className="min-w-0 font-mono text-sm"
          // Key keeps the generic column name — its own value *is* the
          // variable identity; interpolating would be circular (m101/t013).
          aria-label={t("services.envColKey")}
          aria-invalid={showKeyError}
          placeholder={t("services.envKeyPlaceholder")}
        />
        <NameNote
          errorId={keyErrorId}
          rule={
            isNewDraftRow(row) && row.key === ""
              ? t("services.envKeyRule")
              : null
          }
          // Render's words: a blank key is Required (two blank keys collide,
          // but what's wrong is that they're blank), and a repeated one names
          // itself (w4/771).
          error={
            !showKeyError
              ? null
              : error === "value"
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
                        )
          }
        />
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
            disabled={fieldsDisabled}
            // A saved value out of sight while a check runs is not typed over:
            // what is typed would replace all of it.
            readOnly={masked || (disabled && unreadable)}
            // An empty field too, so what is typed into it stays shown.
            onFocus={show}
            onClick={show}
            aria-describedby={
              valueRule
                ? valueErrorId
                : fieldsDisabled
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
                  ref={generateRef}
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
                    focusNext(() => copyRef.current);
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
                      ref={copyRef}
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
                      ref={revealRef}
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
                      onClick={() => {
                        if (!masked) return setShown(false);
                        show();
                        // Off while the value loads; an empty one offers
                        // Generate in its place.
                        focusNext(
                          () => revealRef.current ?? generateRef.current,
                        );
                      }}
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
        data-row-button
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
});

const FileDraftItem = memo(function FileDraftItem({
  row,
  error,
  disabled,
  fieldsDisabled,
  permissionDescriptionID,
  loadingContent,
  onLoadContent,
  onRowChange,
  onPasteEntries,
  onContent,
}: {
  row: SecretFileDraftRow;
  error?: SecretFilesValidation[string];
  /** The row's buttons are off: the change is refused or being checked. */
  disabled: boolean;
  /** Its text field is off too: the change is refused. */
  fieldsDisabled: boolean;
  permissionDescriptionID?: string;
  /** This row's saved contents are being loaded. */
  loadingContent: boolean;
  /** Load the row's saved contents into the draft, once (w1/255). */
  onLoadContent: (row: SecretFileDraftRow) => void;
  onRowChange: (rowID: string, update: Partial<SecretFileDraftRow>) => void;
  /** A .env pasted into the row's File name field, which replaces the row. */
  onPasteEntries: (rowID: string, entries: DotenvEntry[]) => void;
  /** Open the row's contents. */
  onContent: (rowID: string) => void;
}) {
  const { t } = useTranslations();
  const onChange = (update: Partial<SecretFileDraftRow>) =>
    onRowChange(row.id, update);
  const errorId = useId();
  // A pristine new row's empty name is invalid but hasn't been gotten *wrong*
  // yet — the rule renders as neutral helper text until the user types or
  // leaves the field, and only then in error styling (w6/057).
  const [touched, touch] = useTouched();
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
          disabled={fieldsDisabled}
          aria-describedby={
            showError
              ? errorId
              : fieldsDisabled
                ? permissionDescriptionID
                : undefined
          }
          onChange={(event) => onChange({ name: event.target.value })}
          onPaste={(event) => {
            const entries = takeDotenvPaste(event);
            if (entries.length > 0) onPasteEntries(row.id, entries);
          }}
          onFocus={() => onLoadContent(row)}
          {...touch}
          className="min-w-0 font-mono text-sm"
          // File name keeps the generic column name, same decision as Key.
          aria-label={t("services.secretFileColName")}
          aria-invalid={showError}
          placeholder={t("services.secretFileNamePlaceholder")}
        />
        <NameNote
          errorId={errorId}
          rule={isNewDraftRow(row) ? t("services.secretFileNameRule") : null}
          // Render's schema gives a file name a variable key's two messages
          // (w4/771).
          error={
            !showError
              ? null
              : error === "content"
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
                        )
          }
        />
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
        onClick={() => onContent(row.id)}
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
        data-row-button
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
});

/**
 * Render's add control: "Add variable" adds a blank row in one click, and the
 * adjacent menu holds the other ways in — a datastore's URL, a generated
 * secret, a .env import. The menu's root sits outside the reason tooltip:
 * PermissionTooltip changes its child's tree position when a reason comes and
 * goes (e.g. a capability refresh passing through "checking"), and a
 * remounted root drops its open state (w4/260). Only the trigger moves; the
 * open menu stays, its items disabled while the trigger is.
 *
 * Datastore URL, on a service's editor alone (w4/m1190), turns the menu into
 * Render's datastore picker in the same place: the split button anchors it,
 * and its Back returns to the menu. The picker opens once the menu is gone:
 * opened over the open menu, it covered the item under the pointer, whose
 * pointer leave handed the focus back to the menu, and the picker closed on
 * losing it (t004, 2026-12-20).
 */
function AddVariableMenu({
  addRef,
  disabled,
  reason,
  onAdd,
  onGenerate,
  onImport,
  datastoreUrlScope,
  onAddDatastoreUrl,
}: {
  addRef: RefObject<HTMLButtonElement | null>;
  disabled: boolean;
  reason?: string;
  onAdd: () => void;
  onGenerate: () => void;
  onImport: () => void;
  datastoreUrlScope?: DatastoreUrlScope;
  onAddDatastoreUrl: (key: string, value: string) => void;
}) {
  const { t } = useTranslations();
  const [menuOpen, setMenuOpen] = useState(false);
  const [pickerOpen, setPickerOpen] = useState(false);
  const pickerAfterMenu = useRef(false);
  return (
    <Popover open={pickerOpen} onOpenChange={setPickerOpen}>
      <PopoverAnchor asChild>
        <div className="flex">
          <PermissionTooltip reason={reason}>
            <Button
              ref={addRef}
              size="sm"
              variant="outline"
              className="rounded-r-none"
              disabled={disabled}
              onClick={onAdd}
            >
              <Plus /> {t("services.envAddVariable")}
            </Button>
          </PermissionTooltip>
          <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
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
            <DropdownMenuContent
              align="end"
              // The picker opens where the closed menu would hand the focus
              // back to its trigger, and takes that focus.
              onCloseAutoFocus={(event) => {
                if (!pickerAfterMenu.current) return;
                pickerAfterMenu.current = false;
                event.preventDefault();
                setPickerOpen(true);
              }}
            >
              {datastoreUrlScope ? (
                <DropdownMenuItem
                  disabled={disabled}
                  onSelect={() => {
                    pickerAfterMenu.current = true;
                  }}
                >
                  <Database /> {t("services.envAddDatastoreUrl")}
                  <ChevronRight className="ml-auto" />
                </DropdownMenuItem>
              ) : null}
              <DropdownMenuItem disabled={disabled} onSelect={onGenerate}>
                <Sparkles /> {t("services.envAddGenerated")}
              </DropdownMenuItem>
              <DropdownMenuItem disabled={disabled} onSelect={onImport}>
                <FileUp /> {t("services.envImport")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </PopoverAnchor>
      {datastoreUrlScope ? (
        <DatastoreUrlPicker
          scope={datastoreUrlScope}
          onBack={() => {
            setPickerOpen(false);
            setMenuOpen(true);
          }}
          onClose={() => setPickerOpen(false)}
          onChoose={onAddDatastoreUrl}
        />
      ) : null}
    </Popover>
  );
}

function EmptyCopy({ title, body }: { title: string; body: string }) {
  return (
    <div className={ENV_EMPTY_CLASS}>
      <p className={ENV_EMPTY_TITLE_CLASS}>{title}</p>
      <p className={ENV_EMPTY_BODY_CLASS}>{body}</p>
    </div>
  );
}

/**
 * A chosen file's text as Render's Upload files reads it, with
 * `FileReader.readAsText` (w4/808): a UTF-16 byte-order mark selects UTF-16,
 * any other file is UTF-8, and every byte that does not decode becomes U+FFFD,
 * so a binary file (a keystore, a DER certificate) is added altered, as on
 * Render. A NUL byte stays. The leading byte-order mark is dropped, as
 * readAsText drops it, and a mark further in stays (w4/815; w4/285 kept it).
 */
function decodeUploadedFile(buffer: ArrayBuffer): string {
  const bytes = new Uint8Array(buffer);
  const encoding =
    bytes[0] === 0xff && bytes[1] === 0xfe
      ? "utf-16le"
      : bytes[0] === 0xfe && bytes[1] === 0xff
        ? "utf-16be"
        : "utf-8";
  return new TextDecoder(encoding).decode(bytes);
}
