import type { ReactNode } from "react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { CronScheduleHelp } from "@/features/services/components/cron-schedule-help";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { useCronJob } from "@/features/services/hooks/use-cron-job";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { commandText } from "@/features/services/lib/command-text";
import { commandPromptPrefix } from "@/features/services/lib/format";
import {
  isCronCommandOperational,
  isNativeCronCommand,
} from "@/features/services/lib/runtime";
import { cronScheduleProblem } from "@/features/services/lib/cron";
import { describeCronRun } from "@/features/services/lib/cron-schedule-words";

export interface CronDeploySectionProps {
  serviceId: string;
  /** The cron expression (spec.schedule), or null while loading. */
  schedule: string | null;
  /** The entrypoint override (spec.command), or null when unset/loading. */
  command: string | null;
  /** The effective runtime the service view reports. */
  runtime: string | null;
  /** spec.builder; with a repo, "native" names the same operational command. */
  builder: string | null;
  /** spec.repo; only a repo-backed cron reads its saved command per run. */
  repo: string | null;
  /** spec.rootDir; a native cron's Command carries its `<rootDir>/ $` prompt. */
  rootDir?: string | null;
  /** spec.startCommand: what a native cron runs when it has no override. */
  startCommand: string | null;
  /** Auto-Deploy row for a Build-Source-linked cron job (which has no Build card). */
  autoDeploy?: ReactNode;
}

/**
 * The cron job Settings tab's "Deploy" section (Render parity, w5/m18):
 * Schedule + Command, each an independent edit-in-place row (w5/m50). Replaces
 * Custom Domains + Idle timeout for a `cron_job`, neither of which applies to a
 * service with no HTTP traffic to serve or idle on. `updateCronJob` patches both
 * fields, so saving one row carries the other's persisted value unchanged.
 *
 * A repo-backed native cron runs its command when it has one, in Bash under
 * its image's entrypoint (w8/350), and otherwise the start command its build
 * carries. Its Command row shows what runs and saves through setStartCommand,
 * which the next run uses with no deploy (w10/m866). Any other cron — a
 * Dockerfile or prebuilt-image one, or a build-source-linked one, whose view
 * still reports its source's native runtime — runs `command` as
 * release identity and saves it via updateCronJob, which deploys it, as
 * Render's Docker Command save builds.
 */
export function CronDeploySection({
  serviceId,
  schedule,
  command,
  runtime,
  builder,
  repo,
  rootDir = null,
  startCommand,
  autoDeploy,
}: CronDeploySectionProps) {
  const { t, i18n } = useTranslations();
  const { updateCronJob, setStartCommand, busy, staleId } = useCronJob();
  // The save path the server enforces (CronCommandOperational): a linked
  // cron's native-looking runtime must not take the no-deploy path.
  const operational = isCronCommandOperational(runtime, builder, repo);
  const nativeRuntime = isNativeCronCommand(runtime, builder);
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const loading = schedule === null;
  // A committed save whose authoritative re-read failed: the shown values
  // may be pre-save, so neither row is writable until the retry publishes
  // (w4/276). Another service's stale save does not block this one.
  const refreshStale = staleId === serviceId;
  const refreshStaleReason = refreshStale
    ? t("services.deployRefreshPending")
    : undefined;

  const hasCommand = (command ?? "").trim() !== "";
  // What the job runs; the Schedule row keys on the override alone.
  const runCommand =
    operational && !hasCommand ? (startCommand ?? "") : (command ?? "");

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("services.deployTitle")}</CardTitle>
        <CardDescription>{t("services.deployDescription")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        <EditableFieldRow
          label={t("services.deployScheduleLabel")}
          hint={<CronScheduleHelp />}
          value={schedule ?? ""}
          placeholder={t("services.deploySchedulePlaceholder")}
          editLabel={t("services.deployScheduleEdit")}
          mono
          busy={busy}
          disabled={loading || refreshStale || createDenied}
          disabledReason={refreshStaleReason ?? createReason}
          validate={(draft) => {
            const sched = draft.trim();
            if (!sched) return t("services.deployScheduleRequired");
            const problem = cronScheduleProblem(sched);
            if (problem === "never_fires")
              return t("services.cronScheduleNeverFires");
            if (problem === "format") return t("services.deployScheduleError");
            return null;
          }}
          describe={(value) => describeCronRun(value, i18n.language)}
          // Schedule save replays the stored command when there is one, and
          // sends null when there is not — null means "keep", so a commandless
          // reschedule never becomes an explicit command write (w4/137).
          // Sending "" here would silently turn every reschedule into a clear.
          // The replay is the stored text byte for byte: trimming it would
          // rewrite a command ending in an escaped space on every reschedule
          // (w8/m68).
          onSave={(value) =>
            updateCronJob(
              serviceId,
              value,
              hasCommand ? command : null,
              "schedule",
            )
          }
        />
        <EditableFieldRow
          label={t(
            nativeRuntime
              ? "services.deployCommandLabel"
              : "services.dockerCommandLabel",
          )}
          hint={t(
            nativeRuntime
              ? "services.deployCommandNativeHint"
              : "services.deployCommandHint",
          )}
          value={runCommand}
          valuePrefix={nativeRuntime ? commandPromptPrefix(rootDir) : undefined}
          placeholder={
            nativeRuntime ? t("services.deployCommandPlaceholder") : undefined
          }
          editLabel={t(
            nativeRuntime
              ? "services.deployCommandEdit"
              : "services.dockerCommandEdit",
          )}
          optional={!operational}
          mono
          busy={busy}
          disabled={loading || refreshStale || createDenied}
          disabledReason={refreshStaleReason ?? createReason}
          // Forwards exactly what the user left behind, "" included: it clears
          // a container cron's override, and a native cron refuses it.
          normalize={commandText}
          validate={
            operational
              ? (draft) =>
                  draft.trim() === ""
                    ? t("services.deployCommandRequired")
                    : null
              : undefined
          }
          onSave={(value) =>
            operational
              ? setStartCommand(serviceId, value)
              : updateCronJob(
                  serviceId,
                  (schedule ?? "").trim(),
                  value,
                  "command",
                )
          }
        />
        {autoDeploy}
      </CardContent>
    </Card>
  );
}
