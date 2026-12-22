import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Loader2, Plus, Trash2 } from "lucide-react";
import type { en } from "@/i18n";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/common/components/ui/card";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import {
  buildFilterPatternError,
  relativePathError,
  rootDirError,
} from "@/features/services/lib/build-settings-validation";
import {
  useRootDir,
  type RootDirSettingsInput,
} from "@/features/services/hooks/use-root-dir";
import {
  VerifyRootDirDialog,
  type VerifyRootDirKind,
  type VerifyRootDirValues,
} from "@/features/services/components/verify-root-dir-dialog";
import { useBuildCommand } from "@/features/services/hooks/use-build-command";
import { useDockerfilePath } from "@/features/services/hooks/use-dockerfile-path";
import { useDockerContext } from "@/features/services/hooks/use-docker-context";
import {
  useAutoDeploy,
  type AutoDeployTrigger,
} from "@/features/services/hooks/use-auto-deploy";
import { useBuildFilter } from "@/features/services/hooks/use-build-filter";
import { commandText } from "@/features/services/lib/command-text";
import { commandPromptPrefix } from "@/features/services/lib/format";
import { isDockerBuild } from "@/features/services/lib/service-type";
import type { BuildFilterView } from "@/features/services/types";

type TranslationKey = Parameters<Translate>[0];

export interface BuildSectionProps {
  serviceId: string;
  /**
   * The Build card's first rows: Source and Branch, then Runtime, as Render's
   * Build section opens with Source (w3-routine/241).
   */
  sourceRows?: ReactNode;
  /**
   * Render's Registry Credential row, drawn for a Dockerfile build between
   * Root Directory and Dockerfile Path (w1/m1125); the page decides whether
   * the service has one (hasRegistryCredentialRow).
   */
  registryCredentialRow?: ReactNode;
  /**
   * A static site's Publish Directory row, drawn after Build Command as on
   * Render (w1/m1200; PublishDirectoryRow).
   */
  publishDirectoryRow?: ReactNode;
  /** spec.rootDir; empty/null builds from the repo root. */
  rootDir: string | null;
  /** Render runtime; docker enables Dockerfile Path and uses Docker Command. */
  runtime?: string | null;
  /** Legacy build-strategy fallback for Apps created before runtime existed. */
  builder?: string | null;
  /** spec.startCommand; presented as Docker Command for the docker runtime. */
  startCommand?: string | null;
  /** spec.command for a cron_job (overrides spec.startCommand when non-empty). */
  command?: string | null;
  /** spec.publishPath for a static_site, reviewed in Verify Settings on rootDir change. */
  publishPath?: string | null;
  /**
   * spec.dockerfilePath, relative to rootDir; the server reads an unset path
   * back as "./Dockerfile" (w35/m1117).
   */
  dockerfilePath?: string | null;
  /**
   * Render's Docker Build Context Directory, relative to rootDir (w8/m128);
   * the server reads an unset context back as ".".
   */
  dockerContext?: string | null;
  /**
   * spec.buildFilter — Render's Build Filters (glob paths/ignoredPaths gating
   * push auto-deploys); null/undefined means no filter (every matching push
   * deploys). Optional so callers that don't select it fall back to no filter.
   */
  buildFilter?: BuildFilterView | null;
  /**
   * Whether the service runs a start command of its own (web/private/worker),
   * which Verify Settings reviews on a Root Directory change; false for a
   * cron job (its Command) and a static site (no container).
   */
  showStartCommand?: boolean;
  /** False for static services, which have no Dockerfile build settings. */
  showDockerfilePath?: boolean;
  /** spec.buildCommand; the shell command that produces build artifacts. */
  buildCommand?: string | null;
  /** True for native builds (static sites and native-runtime services/crons). */
  showBuildCommand?: boolean;
  /**
   * True for static_site: a rebuild publishes a new revision prefix atomically
   * (ADR029) — no instances to drain or replace — so confirmations say so.
   */
  staticSite?: boolean;
  /**
   * True for cron_job: a rebuild updates future scheduled runs rather than
   * draining long-running instances, so confirmations say so.
   */
  cron?: boolean;
  /**
   * A release has gone live (`hasServed`). False while the first deploy failed
   * or is still running: a confirmation then promises no version that keeps
   * serving (w4/548).
   */
  live?: boolean;
}

/**
 * The translation key for the Auto-Deploy row's source line, chosen by the
 * server's per-repo push-deliverability answer — the same predicate a deploy
 * trigger applies (lego/backend/internal/apps/pushdelivery.go). It replaces a
 * `connection.connected && /github\.com/` heuristic that promised "via the
 * GitHub app" for any github.com URL whenever the workspace had a connection at
 * all, including repos the installation does not grant, where GitHub never
 * sends a push event and no deploy ever fires (w6/m99).
 *
 * Everything else — `unknown` (GitHub unreachable), `none`, and the not-yet-
 * loaded first render — states the uncertainty rather than asserting a
 * mechanism in whichever direction happens to be wrong.
 */
function autoDeployHintKey(pushDeliveryMethod: string | null) {
  switch (pushDeliveryMethod) {
    case "github_app":
      return "services.autoDeployViaGitHub" as const;
    case "manual_webhook":
      return "services.autoDeployViaWebhook" as const;
    case "unavailable":
      return "services.autoDeployUnavailable" as const;
    default:
      return "services.autoDeployDeliveryUnknown" as const;
  }
}

export interface AutoDeployFieldRowProps {
  serviceId: string;
  /** spec.autoDeploy — whether pushes or Build Source builds auto-deploy. */
  autoDeploy: boolean;
  /** Render's Auto-Deploy enum — off | commit | checksPass (w1/m181). */
  autoDeployTrigger?: string | null;
  /** Server-computed push deliverability for repo-backed services. */
  pushDeliveryMethod?: string | null;
  /**
   * True for a service linked to a Build Source: auto-deploy follows builds of
   * that source (On / Off, with no GitHub checksPass option; ADR097).
   */
  buildSourceBacked?: boolean;
}

/**
 * Render's Auto-Deploy disabled-select-with-pencil row (w5/m53). Shared by
 * repo-backed services (On Commit / After CI Checks Pass / Off) and
 * Build-Source-linked services (On / Off).
 */
export function AutoDeployFieldRow({
  serviceId,
  autoDeploy,
  autoDeployTrigger,
  pushDeliveryMethod = null,
  buildSourceBacked = false,
}: AutoDeployFieldRowProps) {
  const { t } = useTranslations();
  const { denied: createDisabled, reason: createReason } =
    useCapabilityGate("canCreate");
  const { setAutoDeployTrigger, busy: autoDeployBusy } = useAutoDeploy();

  const options = useMemo(
    () =>
      buildSourceBacked
        ? [
            { value: "commit", label: t("services.autoDeployOn") },
            { value: "off", label: t("services.autoDeployOff") },
          ]
        : [
            { value: "commit", label: t("services.autoDeployOnCommit") },
            { value: "checksPass", label: t("services.autoDeployAfterChecks") },
            { value: "off", label: t("services.autoDeployOff") },
          ],
    [buildSourceBacked, t],
  );
  const hint = buildSourceBacked
    ? t("services.createBuildSourceAutoDeployHint")
    : t(autoDeployHintKey(pushDeliveryMethod));
  const value = buildSourceBacked
    ? autoDeploy
      ? "commit"
      : "off"
    : (autoDeployTrigger ?? (autoDeploy ? "commit" : "off"));

  return (
    <EditableFieldRow
      label={t("services.autoDeployLabel")}
      hint={hint}
      value={value}
      editLabel={t("services.autoDeployEdit")}
      busy={autoDeployBusy}
      options={options}
      disabled={createDisabled}
      disabledReason={createReason}
      // Bound to the saved prop, never a local copy: a poll or another tab's
      // save must reach an untouched row, its Edit baseline and Cancel (w4/281).
      // The accepted mutation normalizes Service.autoDeploy into the cache.
      onSave={(next) =>
        setAutoDeployTrigger(serviceId, next as AutoDeployTrigger)
      }
    />
  );
}

/**
 * The Settings tab's Build section (w5/m13): its rows in Render's order
 * (docs/render-artifacts/service-settings-page.md). It opens with the
 * service's Source rows (sourceRows), as Render's Build section does
 * (w3-routine/241); Deploy is a section of its own (w1/m1125).
 */
export function BuildSection({
  serviceId,
  sourceRows,
  registryCredentialRow,
  publishDirectoryRow,
  rootDir,
  runtime = null,
  builder = null,
  startCommand = null,
  command = null,
  publishPath = null,
  dockerfilePath = null,
  dockerContext = null,
  buildFilter,
  showStartCommand = false,
  showDockerfilePath = true,
  buildCommand = null,
  showBuildCommand = false,
  staticSite = false,
  cron = false,
  live = true,
}: BuildSectionProps) {
  const { t } = useTranslations();
  // Every setting on this card, Build Filters included, is can_create
  // (docs/ADR024-members.md).
  const { denied: createDisabled, reason: createReason } =
    useCapabilityGate("canCreate");
  const { setRootDir, busy } = useRootDir();
  const { setBuildCommand, busy: buildCommandBusy } = useBuildCommand();
  const { setDockerfilePath, busy: dockerfilePathBusy } = useDockerfilePath();
  const { setDockerContext, busy: dockerContextBusy } = useDockerContext();
  // A rebuild's confirmation. A static site publishes atomically, a cron job
  // rebuilds for future runs, and with nothing live yet no version keeps
  // serving (w4/548).
  const rebuildBody = (
    keys: Record<"live" | "liveStatic" | "cron" | "neverLive", TranslationKey>,
  ) =>
    t(
      cron
        ? keys.cron
        : staticSite
          ? live
            ? keys.liveStatic
            : "services.staticBuildConfirmBodyNeverLive"
          : live
            ? keys.live
            : keys.neverLive,
    );

  // Mark a draft the server would refuse in its row, before Save and before the
  // rebuild confirmation (w21/045).
  const pathValidate =
    (check: (draft: string) => keyof typeof en | null) => (draft: string) => {
      const reason = check(draft);
      return reason ? t(reason) : null;
    };
  const dockerCommand = isDockerBuild({ runtime, builder });
  const dockerfileBuild = showDockerfilePath && dockerCommand;

  // Render's Verify Settings dialog (w35/m1081): changing Root Directory opens
  // the dialog prefilled with the fields this service kind runs relative to
  // rootDir, and Update Fields saves them together in one setRootDir mutation.
  const [verifyDraftRootDir, setVerifyDraftRootDir] = useState<string | null>(
    null,
  );
  const pendingRootDirSave = useRef<((ok: boolean) => void) | null>(null);
  useEffect(
    () => () => {
      pendingRootDirSave.current?.(false);
      pendingRootDirSave.current = null;
    },
    [],
  );

  const verifyKind: VerifyRootDirKind = staticSite
    ? "static-site"
    : dockerfileBuild
      ? "docker-service"
      : showBuildCommand
        ? cron
          ? "native-cron"
          : "native-service"
        : "buildpack-service";
  const cronRunCommand =
    (command ?? "").trim() !== "" ? (command ?? "") : (startCommand ?? "");
  const showBuildpackCommand = showStartCommand || cron;

  function openVerifyRootDir(nextRootDir: string): Promise<boolean> {
    pendingRootDirSave.current?.(false);
    setVerifyDraftRootDir(nextRootDir);
    return new Promise<boolean>((resolve) => {
      pendingRootDirSave.current = resolve;
    });
  }

  function closeVerifyRootDir() {
    setVerifyDraftRootDir(null);
    pendingRootDirSave.current?.(false);
    pendingRootDirSave.current = null;
  }

  async function submitVerifyRootDir(values: VerifyRootDirValues) {
    let fields: RootDirSettingsInput | undefined;
    switch (verifyKind) {
      case "native-service":
      case "native-cron":
        fields = {
          buildCommand: values.buildCommand,
          startCommand: values.startCommand,
        };
        break;
      case "static-site":
        fields = {
          buildCommand: values.buildCommand,
          publishPath: values.publishPath,
        };
        break;
      case "docker-service":
        fields = {
          dockerfilePath: values.dockerfilePath,
          dockerContext: values.dockerContext,
          dockerCommand: values.dockerCommand,
        };
        break;
      case "buildpack-service":
        if (showBuildpackCommand) {
          fields = { startCommand: values.startCommand };
        }
        break;
    }
    const ok = await (fields
      ? setRootDir(serviceId, values.rootDir, fields)
      : setRootDir(serviceId, values.rootDir));
    if (ok) {
      setVerifyDraftRootDir(null);
      pendingRootDirSave.current?.(true);
      pendingRootDirSave.current = null;
    }
  }

  const buildFilters = (
    <BuildFilterEditor
      serviceId={serviceId}
      buildFilter={buildFilter ?? null}
    />
  );

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("services.buildTitle")}</CardTitle>
        <CardDescription>{t("services.buildDescription")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        {sourceRows}
        <EditableFieldRow
          label={t("services.buildDeployRootDirLabel")}
          hint={t("services.buildDeployRootDirHint")}
          value={rootDir ?? ""}
          placeholder={t("services.buildDeployRootDirPlaceholder")}
          editLabel={t("services.buildDeployEdit")}
          optional
          mono
          busy={busy}
          validate={pathValidate(rootDirError)}
          disabled={createDisabled}
          disabledReason={createReason}
          onSave={openVerifyRootDir}
        />

        <VerifyRootDirDialog
          open={verifyDraftRootDir !== null}
          onOpenChange={(open) => {
            if (!open) closeVerifyRootDir();
          }}
          kind={verifyKind}
          showBuildpackCommand={showBuildpackCommand}
          cron={cron}
          busy={busy}
          contentTestId="rootDir-modal-content"
          initial={{
            rootDir: verifyDraftRootDir ?? rootDir ?? "",
            buildCommand: buildCommand ?? "",
            startCommand: cron ? cronRunCommand : (startCommand ?? ""),
            publishPath: publishPath ?? "",
            dockerfilePath: dockerfilePath ?? "",
            dockerContext: dockerContext ?? "",
            dockerCommand: cron ? cronRunCommand : (startCommand ?? ""),
          }}
          onSubmit={submitVerifyRootDir}
        />

        {cron && buildFilters}

        {registryCredentialRow}

        {showBuildCommand && (
          <EditableFieldRow
            label={t("services.buildCommandLabel")}
            hint={t(
              staticSite
                ? "services.buildCommandHintStatic"
                : "services.buildCommandHint",
            )}
            // Render's root-directory affordance (w5/m48/t004, w5/m51): the
            // command runs from rootDir, so the input carries an "<rootDir>/ $"
            // prompt (bare "$" when no root dir is set).
            valuePrefix={commandPromptPrefix(rootDir)}
            value={buildCommand ?? ""}
            placeholder={t("services.buildCommandPlaceholder")}
            editLabel={t("services.buildCommandEdit")}
            // Render's Settings refuse a blank Build Command on every type
            // but a static site ("Cannot be blank", its dashboard bundle
            // read 2026-12-04, w6/m782). Its API takes one, as bex-api does,
            // and the build then runs no command.
            optional={staticSite}
            validate={
              staticSite
                ? undefined
                : (draft) =>
                    draft.trim() === "" ? t("services.buildCommandBlank") : null
            }
            mono
            normalize={commandText}
            busy={buildCommandBusy}
            confirm={{
              title: (value) =>
                value === ""
                  ? t("services.buildCommandConfirmRemoveTitle")
                  : t("services.buildCommandConfirmTitle", { value }),
              body: rebuildBody({
                live: "services.buildCommandConfirmBody",
                liveStatic: "services.buildCommandConfirmBodyStatic",
                cron: "services.buildCommandConfirmBodyCron",
                neverLive: "services.buildCommandConfirmBodyNeverLive",
              }),
            }}
            disabled={createDisabled}
            disabledReason={createReason}
            onSave={(value) => setBuildCommand(serviceId, value)}
          />
        )}

        {publishDirectoryRow}

        {dockerfileBuild && (
          <EditableFieldRow
            label={t("services.dockerfilePathLabel")}
            hint={t("services.dockerfilePathHint")}
            value={dockerfilePath ?? ""}
            placeholder={t("services.dockerfilePathPlaceholder")}
            editLabel={t("services.dockerfilePathEdit")}
            optional
            mono
            busy={dockerfilePathBusy}
            validate={pathValidate(relativePathError)}
            confirm={{
              title: (value) =>
                t("services.dockerfilePathConfirmTitle", { value }),
              body: t("services.dockerfilePathConfirmBody"),
              emptyValue: t("services.dockerfilePathConfirmEmpty"),
            }}
            disabled={createDisabled}
            disabledReason={createReason}
            onSave={(value) => setDockerfilePath(serviceId, value)}
          />
        )}

        {/* Render's Docker Build Context Directory sits beside Dockerfile
              Path, relative to the Root Directory (w8/m128). */}
        {dockerfileBuild && (
          <EditableFieldRow
            label={t("services.dockerContextLabel")}
            hint={t("services.dockerContextHint")}
            value={dockerContext ?? ""}
            placeholder={t("services.dockerContextPlaceholder")}
            editLabel={t("services.dockerContextEdit")}
            optional
            mono
            busy={dockerContextBusy}
            validate={pathValidate(rootDirError)}
            confirm={{
              title: (value) =>
                t("services.dockerContextConfirmTitle", { value }),
              body: t("services.dockerContextConfirmBody"),
              emptyValue: t("services.dockerContextConfirmEmpty"),
            }}
            disabled={createDisabled}
            disabledReason={createReason}
            onSave={(value) => setDockerContext(serviceId, value)}
          />
        )}

        {/* A cron job's Build Filters follow Root Directory, as Render's
              cron Build section has them; a server's come last. */}
        {!cron && buildFilters}
      </CardContent>
    </Card>
  );
}

/**
 * The Build Filters editor (w1/m34 — Render's Build & Deploy "Build Filters"
 * panel): two glob lists, Included Paths and Ignored Paths, deciding whether a
 * git push triggers an auto-deploy. Edits both lists into a single draft and
 * saves them together via `setBuildFilter` (one round-trip, like Render's bulk
 * save). Empty rows are dropped on save; two empty lists clear the filter.
 */
function BuildFilterEditor({
  serviceId,
  buildFilter,
}: {
  serviceId: string;
  buildFilter: BuildFilterView | null;
}) {
  const { t } = useTranslations();
  const { setBuildFilter, busy } = useBuildFilter();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const current = {
    paths: buildFilter?.paths ?? [],
    ignoredPaths: buildFilter?.ignoredPaths ?? [],
  };
  const [draft, setDraft] = useState(current);
  // The saved lists the draft last synced to. An untouched draft follows a
  // newer saved filter (another tab, the API) instead of offering the old
  // lists as an unsaved change whose Save would roll it back (w4/274); a
  // draft that differs from it is a real edit or a save in flight, and stays.
  const [baseline, setBaseline] = useState(current);
  const currentJson = JSON.stringify(current);
  const baselineJson = JSON.stringify(baseline);
  const draftJson = JSON.stringify(draft);
  if (currentJson !== baselineJson) {
    setBaseline(current);
    if (draftJson === baselineJson) setDraft(current);
  }
  const dirty = draftJson !== currentJson;
  // A pattern the server would refuse holds Save, and is marked in its row.
  const patternError = (value: string) => {
    const reason = buildFilterPatternError(value);
    return reason ? t(reason) : null;
  };
  const invalid = [...draft.paths, ...draft.ignoredPaths].some(
    (value) => buildFilterPatternError(value) !== null,
  );

  async function handleSave() {
    const clean = (xs: string[]) => xs.map((x) => x.trim()).filter(Boolean);
    const submitted = draft;
    const paths = clean(submitted.paths);
    const ignoredPaths = clean(submitted.ignoredPaths);
    const ok = await setBuildFilter(serviceId, paths, ignoredPaths);
    // Adopt the normalized lists, but never over typing done meanwhile.
    if (ok) setDraft((d) => (d === submitted ? { paths, ignoredPaths } : d));
  }

  return (
    <div className="space-y-4">
      <div>
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          {t("services.buildFilterLabel")}
          <Badge variant="outline" className="text-xs font-normal">
            {t("services.buildDeployRootDirOptional")}
          </Badge>
        </div>
        <div className="mt-1 text-sm text-muted-foreground">
          {t("services.buildFilterHint")}
        </div>
        {createReason && (
          <p className="text-muted-foreground mt-1 text-sm">{createReason}</p>
        )}
      </div>
      <PathList
        title={t("services.buildFilterIncludedTitle")}
        hint={t("services.buildFilterIncludedHint")}
        placeholder={t("services.buildFilterIncludedPlaceholder")}
        addLabel={t("services.buildFilterAddIncluded")}
        removeLabel={t("services.buildFilterRemoveIncluded")}
        values={draft.paths}
        onChange={(paths) => setDraft((d) => ({ ...d, paths }))}
        validate={patternError}
        disabled={createDenied}
      />
      <PathList
        title={t("services.buildFilterIgnoredTitle")}
        hint={t("services.buildFilterIgnoredHint")}
        placeholder={t("services.buildFilterIgnoredPlaceholder")}
        addLabel={t("services.buildFilterAddIgnored")}
        removeLabel={t("services.buildFilterRemoveIgnored")}
        values={draft.ignoredPaths}
        onChange={(ignoredPaths) => setDraft((d) => ({ ...d, ignoredPaths }))}
        validate={patternError}
        disabled={createDenied}
      />
      <div className="flex justify-end gap-2">
        {dirty && (
          <Button
            variant="ghost"
            disabled={busy || createDenied}
            onClick={() => setDraft(current)}
          >
            {t("services.buildDeployCancel")}
          </Button>
        )}
        <Button
          disabled={busy || !dirty || createDenied || invalid}
          onClick={() => void handleSave()}
        >
          {busy && <Loader2 className="animate-spin" />}
          {t("services.buildFilterSave")}
        </Button>
      </div>
    </div>
  );
}

/**
 * One editable glob list (Included or Ignored Paths): a row of monospace inputs
 * with a per-row remove and an add button, mirroring the static-site RoutesEditor
 * shape. The parent owns the value/onChange so both lists save as one draft.
 * Exported so the create wizard can reuse it without a mutation (w7/m41).
 */
export function PathList({
  title,
  hint,
  placeholder,
  addLabel,
  removeLabel,
  values,
  onChange,
  validate,
  disabled = false,
}: {
  title: string;
  hint: string;
  placeholder: string;
  addLabel: string;
  removeLabel: string;
  values: string[];
  onChange: (values: string[]) => void;
  /** An error to mark a row with (null ⇒ valid); the parent holds its own Save. */
  validate?: (value: string) => string | null;
  disabled?: boolean;
}) {
  const idPrefix = useId();
  return (
    <div className="space-y-2">
      <div className="text-sm font-medium">{title}</div>
      <div className="text-xs text-muted-foreground">{hint}</div>
      {values.map((value, i) => {
        const error = validate?.(value) ?? null;
        const errorId = `${idPrefix}-${i}-error`;
        return (
          <div key={i} className="space-y-1">
            <div className="flex items-center gap-2">
              <Input
                value={value}
                onChange={(e) =>
                  onChange(values.map((v, j) => (j === i ? e.target.value : v)))
                }
                placeholder={placeholder}
                className="font-mono text-sm"
                aria-label={title}
                aria-invalid={error !== null || undefined}
                aria-describedby={error !== null ? errorId : undefined}
                disabled={disabled}
              />
              <Button
                size="icon"
                variant="ghost"
                aria-label={removeLabel}
                disabled={disabled}
                onClick={() => onChange(values.filter((_, j) => j !== i))}
              >
                <Trash2 />
              </Button>
            </div>
            {error !== null && (
              <p id={errorId} role="alert" className="text-destructive text-xs">
                {error}
              </p>
            )}
          </div>
        );
      })}
      <Button
        variant="outline"
        size="sm"
        disabled={disabled}
        onClick={() => onChange([...values, ""])}
      >
        <Plus /> {addLabel}
      </Button>
    </div>
  );
}
