import { useId, useState } from "react";
import { Loader2 } from "lucide-react";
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
import { Input } from "@/common/components/ui/input";
import { ShellCommandTextarea } from "@/common/components/shell-command-textarea";
import { Label } from "@/common/components/ui/label";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import {
  relativePathError,
  rootDirError,
} from "@/features/services/lib/build-settings-validation";
import { commandText } from "@/features/services/lib/command-text";
import {
  commandPromptPrefix,
  rootDirPrefix,
} from "@/features/services/lib/format";
import { publishDirectoryError } from "@/features/services/lib/publish-directory";

export type VerifyRootDirKind =
  | "native-service"
  | "native-cron"
  | "static-site"
  | "docker-service"
  | "buildpack-service"
  | "build-source-native"
  | "build-source-docker";

export interface VerifyRootDirValues {
  rootDir: string;
  buildCommand: string;
  startCommand: string;
  publishPath: string;
  dockerfilePath: string;
  dockerContext: string;
  dockerCommand: string;
}

export interface VerifyRootDirDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  kind: VerifyRootDirKind;
  /** For legacy buildpack services: show the Start/Cron Command field when applicable. */
  showBuildpackCommand?: boolean;
  /** For legacy buildpack crons: label the command as "Command" instead of "Start Command". */
  cron?: boolean;
  initial: Partial<VerifyRootDirValues>;
  busy?: boolean;
  /** Render's testid: `rootDir-modal-content` (service) or `artifactSourceRootDir-modal-content` (build source). */
  contentTestId?: string;
  onSubmit: (values: VerifyRootDirValues) => Promise<void> | void;
}

const DEFAULT_DOCKERFILE_PATH = "./Dockerfile";
const DEFAULT_DOCKER_CONTEXT = ".";

function initialValues(
  initial: Partial<VerifyRootDirValues>,
  showDockerPaths: boolean,
): VerifyRootDirValues {
  const rawDockerfile = initial.dockerfilePath ?? "";
  const rawContext = initial.dockerContext ?? "";
  return {
    rootDir: initial.rootDir ?? "",
    buildCommand: initial.buildCommand ?? "",
    startCommand: initial.startCommand ?? "",
    publishPath: initial.publishPath ?? "",
    dockerfilePath:
      showDockerPaths && rawDockerfile.trim() === ""
        ? DEFAULT_DOCKERFILE_PATH
        : rawDockerfile,
    dockerContext:
      showDockerPaths && rawContext.trim() === ""
        ? DEFAULT_DOCKER_CONTEXT
        : rawContext,
    dockerCommand: initial.dockerCommand ?? "",
  };
}

/**
 * Render's "Verify Settings" dialog: opened when changing Root Directory on a
 * service's or build source's Settings so the owner reviews and updates the
 * commands and paths that now run relative to it, then saves them together
 * with one "Update Fields" write.
 */
export function VerifyRootDirDialog({
  open,
  onOpenChange,
  kind,
  showBuildpackCommand = false,
  cron = false,
  initial,
  busy = false,
  contentTestId = "rootDir-modal-content",
  onSubmit,
}: VerifyRootDirDialogProps) {
  const { t } = useTranslations();

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next && busy) return;
        onOpenChange(next);
      }}
    >
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("services.verifyRootDirTitle")}</DialogTitle>
          <DialogDescription>
            {t("services.verifyRootDirDescription")}
          </DialogDescription>
        </DialogHeader>
        {open ? (
          <VerifyRootDirForm
            kind={kind}
            showBuildpackCommand={showBuildpackCommand}
            cron={cron}
            initial={initial}
            busy={busy}
            contentTestId={contentTestId}
            onCancel={() => onOpenChange(false)}
            onSubmit={onSubmit}
          />
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

function VerifyRootDirForm({
  kind,
  showBuildpackCommand,
  cron,
  initial,
  busy,
  contentTestId,
  onCancel,
  onSubmit,
}: {
  kind: VerifyRootDirKind;
  showBuildpackCommand: boolean;
  cron: boolean;
  initial: Partial<VerifyRootDirValues>;
  busy: boolean;
  contentTestId: string;
  onCancel: () => void;
  onSubmit: (values: VerifyRootDirValues) => Promise<void> | void;
}) {
  const { t } = useTranslations();
  const isNativeService = kind === "native-service" || kind === "native-cron";
  const showBuildCommand =
    isNativeService || kind === "static-site" || kind === "build-source-native";
  const showPublishPath = kind === "static-site";
  const showStartCommand =
    isNativeService || (kind === "buildpack-service" && showBuildpackCommand);
  const isCronCommand =
    kind === "native-cron" || (kind === "buildpack-service" && cron);
  const showDockerPaths =
    kind === "docker-service" || kind === "build-source-docker";
  const showDockerCommand = kind === "docker-service";

  const [draft, setDraft] = useState<VerifyRootDirValues>(() =>
    initialValues(initial, showDockerPaths),
  );

  const patch = (next: Partial<VerifyRootDirValues>) =>
    setDraft((prev) => ({ ...prev, ...next }));

  const cmdPrefix = commandPromptPrefix(draft.rootDir);
  const dirPrefix = rootDirPrefix(draft.rootDir);

  const rootDirReason = rootDirError(draft.rootDir);
  const rootDirErr = rootDirReason ? t(rootDirReason) : null;

  const buildCommandErr =
    showBuildCommand && isNativeService && draft.buildCommand.trim() === ""
      ? t("services.buildCommandBlank")
      : null;

  const startCommandErr =
    showStartCommand && isNativeService && draft.startCommand.trim() === ""
      ? t(
          isCronCommand
            ? "services.deployCommandRequired"
            : "services.buildCommandBlank",
        )
      : null;

  const requiredPathError = (
    shown: boolean,
    raw: string,
    check: (value: string) => Parameters<typeof t>[0] | null,
  ): string | null => {
    if (!shown) return null;
    if (raw.trim() === "") return t("services.buildCommandBlank");
    const reason = check(raw);
    return reason ? t(reason) : null;
  };

  const publishPathErr = requiredPathError(
    showPublishPath,
    draft.publishPath,
    (value) =>
      publishDirectoryError(value, {
        rootDir: draft.rootDir,
        repoBacked: true,
      }),
  );

  const dockerfileErr = requiredPathError(
    showDockerPaths,
    draft.dockerfilePath,
    relativePathError,
  );

  const dockerContextErr = requiredPathError(
    showDockerPaths,
    draft.dockerContext,
    rootDirError,
  );

  const hasError = Boolean(
    rootDirErr ||
    buildCommandErr ||
    startCommandErr ||
    publishPathErr ||
    dockerfileErr ||
    dockerContextErr,
  );

  function handleSubmit(event: React.FormEvent) {
    event.preventDefault();
    if (busy || hasError) return;
    void onSubmit({
      rootDir: draft.rootDir.trim(),
      buildCommand: commandText(draft.buildCommand),
      startCommand: commandText(draft.startCommand),
      publishPath: draft.publishPath.trim(),
      dockerfilePath: draft.dockerfilePath.trim(),
      dockerContext: draft.dockerContext.trim(),
      dockerCommand: commandText(draft.dockerCommand),
    });
  }

  return (
    <form onSubmit={handleSubmit} className="space-y-6">
      <div data-testid={contentTestId} className="space-y-4">
        <VerifyField
          label={t("services.buildDeployRootDirLabel")}
          optional
          value={draft.rootDir}
          placeholder={t("services.buildDeployRootDirPlaceholder")}
          error={rootDirErr}
          disabled={busy}
          onChange={(rootDir) => patch({ rootDir })}
        />

        {showBuildCommand && (
          <VerifyField
            label={t("services.buildCommandLabel")}
            optional={!isNativeService}
            value={draft.buildCommand}
            command
            prefix={cmdPrefix}
            placeholder={t("services.buildCommandPlaceholder")}
            error={buildCommandErr}
            disabled={busy}
            onChange={(buildCommand) => patch({ buildCommand })}
          />
        )}

        {showPublishPath && (
          <VerifyField
            label={t("services.publishPathLabel")}
            value={draft.publishPath}
            prefix={dirPrefix || undefined}
            placeholder={t("services.publishPathPlaceholder")}
            error={publishPathErr}
            disabled={busy}
            onChange={(publishPath) => patch({ publishPath })}
          />
        )}

        {showStartCommand && (
          <VerifyField
            label={t(
              isCronCommand
                ? "services.deployCommandLabel"
                : "services.startCommandLabel",
            )}
            optional={!isNativeService}
            value={draft.startCommand}
            command
            prefix={cmdPrefix}
            placeholder={t(
              isCronCommand
                ? "services.deployCommandPlaceholder"
                : "services.startCommandPlaceholder",
            )}
            error={startCommandErr}
            disabled={busy}
            onChange={(startCommand) => patch({ startCommand })}
          />
        )}

        {showDockerPaths && (
          <>
            <VerifyField
              label={t("services.dockerfilePathLabel")}
              value={draft.dockerfilePath}
              prefix={dirPrefix || undefined}
              placeholder={t("services.dockerfilePathPlaceholder")}
              error={dockerfileErr}
              disabled={busy}
              onChange={(dockerfilePath) => patch({ dockerfilePath })}
            />
            <VerifyField
              label={t("services.dockerContextLabel")}
              value={draft.dockerContext}
              prefix={dirPrefix || undefined}
              placeholder={t("services.dockerContextPlaceholder")}
              error={dockerContextErr}
              disabled={busy}
              onChange={(dockerContext) => patch({ dockerContext })}
            />
          </>
        )}

        {showDockerCommand && (
          <VerifyField
            label={t("services.dockerCommandLabel")}
            optional
            value={draft.dockerCommand}
            command
            placeholder={t("services.dockerCommandPlaceholder")}
            disabled={busy}
            onChange={(dockerCommand) => patch({ dockerCommand })}
          />
        )}
      </div>

      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          disabled={busy}
          onClick={onCancel}
        >
          {t("services.editRowCancel")}
        </Button>
        <Button type="submit" disabled={busy || hasError}>
          {busy && <Loader2 className="animate-spin" aria-hidden="true" />}
          {t("services.verifyRootDirSubmit")}
        </Button>
      </DialogFooter>
    </form>
  );
}

function VerifyField({
  label,
  optional = false,
  value,
  prefix,
  placeholder,
  error = null,
  command = false,
  disabled = false,
  onChange,
}: {
  label: string;
  optional?: boolean;
  value: string;
  prefix?: string;
  placeholder?: string;
  error?: string | null;
  /** A shell command, which keeps its line breaks. */
  command?: boolean;
  disabled?: boolean;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslations();
  const id = useId();
  const errorId = `${id}-error`;
  const TextControl = command ? ShellCommandTextarea : Input;
  const severalLines = command && value.includes("\n");

  return (
    <div className="space-y-1.5">
      <div className="flex items-center gap-2">
        <Label htmlFor={id}>{label}</Label>
        {optional && (
          <Badge variant="outline" className="text-xs font-normal">
            {t("services.editRowOptional")}
          </Badge>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2 sm:flex-nowrap">
        {prefix && (
          <code
            className={cn(
              "text-muted-foreground basis-full break-all font-mono text-sm sm:basis-auto sm:shrink-0",
              severalLines && "sm:mt-2 sm:self-start",
            )}
          >
            {prefix}
          </code>
        )}
        <TextControl
          id={id}
          value={value}
          placeholder={placeholder}
          disabled={disabled}
          autoComplete="off"
          className="flex-1 font-mono text-sm"
          aria-invalid={error !== null || undefined}
          aria-describedby={error !== null ? errorId : undefined}
          onChange={(event) => onChange(event.target.value)}
        />
      </div>
      {error !== null && (
        <p id={errorId} role="alert" className="text-destructive text-sm">
          {error}
        </p>
      )}
    </div>
  );
}
