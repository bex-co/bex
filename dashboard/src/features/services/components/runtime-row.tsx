import { useState } from "react";
import { Button } from "@/common/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { TextField } from "@/common/components/text-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import {
  useRuntime,
  type RuntimeCommands,
} from "@/features/services/hooks/use-runtime";
import { commandText } from "@/features/services/lib/command-text";
import { isDockerBuild } from "@/features/services/lib/service-type";
import {
  isNativeRuntime,
  RUNTIME_COMMANDS,
  RUNTIME_DEFS,
  type GitRuntime,
} from "@/features/services/lib/runtime";

// Render's Settings lists runtimes alphabetically, Docker first.
const SETTINGS_RUNTIMES: GitRuntime[] = [
  "docker",
  "elixir",
  "go",
  "node",
  "python",
  "ruby",
  "rust",
];

const LABEL_KEYS = Object.fromEntries(
  RUNTIME_DEFS.map((def) => [def.id, def.labelKey]),
) as Record<GitRuntime, string>;

/**
 * The saved runtime as a picker value: a legacy App created before runtime
 * existed reads as docker when it builds from a Dockerfile, otherwise as no
 * selection.
 */
function currentRuntime(
  runtime: string | null | undefined,
  builder: string | null | undefined,
): GitRuntime | null {
  const known = SETTINGS_RUNTIMES.find((r) => r === runtime);
  if (known) return known;
  return isDockerBuild({ runtime, builder }) ? "docker" : null;
}

export interface RuntimeRowProps {
  serviceId: string;
  /** The saved runtime (docker or a native language; empty for legacy). */
  runtime: string | null | undefined;
  /** Legacy build strategy, read when runtime is empty. */
  builder: string | null | undefined;
  /** A cron job, whose start command reads as its Command. */
  cron?: boolean;
}

/**
 * The Build card's Runtime row: Docker or a native runtime, saved after a
 * confirmation because bex-api's `setRuntime` rebuilds and redeploys the
 * service. It sits under Source and Branch, where Render changes a runtime
 * (Source's Edit, w3-routine/241). Repo-backed, non-static services only:
 * the Settings page gates it with hasRuntimeRow.
 *
 * As Render's runtime change does, the confirmation asks for the build and
 * start commands unless the new runtime is Docker (native-runtimes, "Changing
 * a service's runtime"), prefilled with that runtime's defaults and both
 * required, as in its Update Source dialog. They are saved with the runtime in
 * one write (w33/028), so a Docker service with no Docker Command can move to
 * a native runtime here.
 */
export function RuntimeRow({
  serviceId,
  runtime,
  builder,
  cron = false,
}: RuntimeRowProps) {
  const { t } = useTranslations();
  const { setRuntime, saving } = useRuntime();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const saved = currentRuntime(runtime, builder);
  // null follows the saved runtime, so a save (or a refetch) re-syncs it.
  const [draft, setDraft] = useState<GitRuntime | null>(null);
  const selected = draft ?? saved;
  const dirty = selected !== null && selected !== saved;
  const [confirming, setConfirming] = useState(false);
  const selectedLabel = selected ? t(LABEL_KEYS[selected]) : "";
  const native = isNativeRuntime(selected);
  const [commands, setCommands] = useState<RuntimeCommands>({
    buildCommand: "",
    startCommand: "",
  });
  const buildBlank = commands.buildCommand.trim() === "";
  const startBlank = commands.startCommand.trim() === "";

  function openConfirmation() {
    if (isNativeRuntime(selected)) {
      const defaults = RUNTIME_COMMANDS[selected];
      setCommands({
        buildCommand: defaults.build,
        startCommand: defaults.start,
      });
    }
    setConfirming(true);
  }

  return (
    <div className="space-y-4" data-slot="runtime-row">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
        <div className="min-w-0">
          <div className="text-sm font-medium">
            {t("services.runtimeLabel")}
          </div>
          <div className="mt-1 text-sm text-muted-foreground">
            {t("services.runtimeNote")}
          </div>
          {createReason ? (
            <div className="mt-1 text-sm text-muted-foreground">
              {createReason}
            </div>
          ) : null}
        </div>
        <Select
          value={selected ?? ""}
          disabled={saving || createDenied}
          onValueChange={(v) => setDraft(v as GitRuntime)}
        >
          <SelectTrigger
            aria-label={t("services.runtimeLabel")}
            size="sm"
            className="w-full sm:w-40"
          >
            <SelectValue placeholder={t("services.runtimePlaceholder")} />
          </SelectTrigger>
          <SelectContent>
            {SETTINGS_RUNTIMES.map((r) => (
              <SelectItem key={r} value={r}>
                {t(LABEL_KEYS[r])}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <PermissionTooltip reason={createReason}>
          <Button
            size="sm"
            disabled={!dirty || saving || createDenied}
            onClick={openConfirmation}
          >
            {saving ? t("services.runtimeSaving") : t("services.runtimeSave")}
          </Button>
        </PermissionTooltip>
      </div>

      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={t("services.runtimeConfirmTitle", { runtime: selectedLabel })}
        description={t("services.runtimeConfirmBody", {
          runtime: selectedLabel,
        })}
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={t("services.runtimeConfirmAction")}
        destructive={false}
        pending={saving}
        confirmDisabled={native && (buildBlank || startBlank)}
        onConfirm={() => {
          setConfirming(false);
          if (!selected) return;
          void setRuntime(
            serviceId,
            selected,
            native
              ? {
                  buildCommand: commandText(commands.buildCommand),
                  startCommand: commandText(commands.startCommand),
                }
              : undefined,
          ).then((ok) => {
            if (ok) setDraft(null);
          });
        }}
      >
        {native ? (
          <div className="space-y-4" data-slot="runtime-commands">
            <TextField
              id="runtime-build-command"
              label={t("services.buildCommandLabel")}
              value={commands.buildCommand}
              error={buildBlank ? t("services.buildCommandBlank") : undefined}
              inputClassName="font-mono"
              onChange={(buildCommand) =>
                setCommands((c) => ({ ...c, buildCommand }))
              }
            />
            <TextField
              id="runtime-start-command"
              label={t(
                cron
                  ? "services.deployCommandLabel"
                  : "services.startCommandLabel",
              )}
              value={commands.startCommand}
              error={startBlank ? t("services.buildCommandBlank") : undefined}
              inputClassName="font-mono"
              onChange={(startCommand) =>
                setCommands((c) => ({ ...c, startCommand }))
              }
            />
          </div>
        ) : null}
      </ConfirmDialog>
    </div>
  );
}
