import { useCallback, useState } from "react";
import { useApolloClient, useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  SetStartCommandDocument,
  UpdateCronJobDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { refreshServer } from "@/features/services/lib/refresh-server";
import {
  deployToOpen,
  savedKey,
  useOpenStartedDeploy,
  type StartedDeploy,
} from "@/features/services/hooks/use-open-started-deploy";
import { useAskForProtectedConfirmation } from "@/common/providers/protected-retry-context";
import {
  ProtectedConfirmationDismissed,
  withProtectedRetry,
} from "@/features/services/lib/protected-confirmation";

export interface UseCronJobResult {
  /**
   * Fires updateCronJob; resolves true on success (toasted either way). A
   * container cron's command change opens the deploy it started, as Render's
   * Docker Command save opens its build (w7/m1098), even after the owner left
   * the page (w7/120).
   *
   * `command` carries three distinct intents and all three reach the wire
   * unchanged, because the backend distinguishes them: `null` keeps the stored
   * command, a nonempty string replaces it, and an explicit `""` **clears** the
   * override so the job runs its image's own command (`apps/service.go`'s
   * nil-means-keep / empty-means-clear contract, and the field's own hint says
   * to leave it blank for exactly that).
   *
   * This used to send `command || null`, which collapsed the third intent into
   * the first: clearing the field saved successfully, preserved the old
   * command, and toasted success (w4/137).
   */
  updateCronJob: (
    id: string,
    schedule: string,
    command: string | null,
    /** What the save changes, which the success toast names (w4/593). */
    changed: "schedule" | "command",
  ) => Promise<boolean>;
  /**
   * A native cron's Command save (w8/m69), refreshed like updateCronJob. It
   * deploys nothing: the next run uses it (w10/m866). A success shows no
   * toast, as Render's updateCronJobCommand save (w9/149); a failure does.
   */
  setStartCommand: (id: string, command: string) => Promise<boolean>;
  busy: boolean;
  /**
   * The service whose save committed but whose authoritative re-read has not
   * published yet (its refresh failed), or null. That service's rows must
   * stay unwritable: their displayed values may be the pre-save snapshot a
   * late read restored, and a sibling-field save would replay it (w4/276).
   */
  staleId: string | null;
}

/**
 * Wires the cron Deploy section's Schedule + Command controls to bex-api's
 * `updateCronJob` mutation (w5/m18), and a native cron's Command to
 * `setStartCommand` (w8/m69). updateCronJob patches spec.schedule and
 * spec.command; the operator applies the new schedule to the k8s CronJob on
 * its next reconcile pass. The toast confirms the write rather than implying
 * instant convergence.
 */
export function useCronJob(): UseCronJobResult {
  const { t } = useTranslations();
  const client = useApolloClient();
  const [mutateCron] = useMutation(UpdateCronJobDocument);
  const [mutateStartCommand] = useMutation(SetStartCommandDocument);
  const [busy, setBusy] = useState(false);
  const [staleId, setStaleId] = useState<string | null>(null);
  const askForConfirmation = useAskForProtectedConfirmation();
  const deployOpener = useOpenStartedDeploy();

  // The write already committed: a failed refresh is never a failed save,
  // and its retry re-reads without saving again. Until it succeeds the
  // service stays staleId-blocked so no save can replay pre-save values.
  // `converging` is the success toast's description; null shows no toast.
  const publish = useCallback(
    (id: string, converging: string | null): Promise<void> => {
      const attempt = async () => {
        try {
          await refreshServer(client, id);
        } catch {
          setStaleId(id);
          toast.warning(t("services.deployRefreshFailed"), {
            action: {
              label: t("common.tryAgain"),
              onClick: () => void attempt(),
            },
          });
          return;
        }
        setStaleId((prev) => (prev === id ? null : prev));
        if (converging !== null) {
          toast.success(t("services.deploySuccess"), {
            description: converging,
          });
        }
      };
      return attempt();
    },
    [client, t],
  );

  // One cron write: refused while this service's last save is unpublished,
  // retried through a protected environment's confirmation, then published.
  const save = useCallback(
    async (
      id: string,
      // Resolves to what the save answers of the deploy it started.
      write: (confirm?: string) => Promise<StartedDeploy | null | undefined>,
      // The success toast's description; null shows no toast.
      describe: ((saved?: StartedDeploy | null) => string) | null,
      // Open that deploy even after the owner left the page.
      opensFromAnyPage = false,
    ) => {
      // A previous save for this service committed but never published:
      // the caller's sibling value may be the restored pre-save snapshot.
      if (staleId === id) return false;
      setBusy(true);
      const openDeploy = deployOpener(opensFromAnyPage);
      try {
        let saved: StartedDeploy | null | undefined;
        try {
          saved = await withProtectedRetry(askForConfirmation, write);
        } catch (err) {
          if (err instanceof ProtectedConfirmationDismissed) return false;
          toast.error(mutationErrorMessage(err, t("services.deployError")));
          return false;
        }
        await publish(id, describe?.(saved) ?? null);
        openDeploy(id, deployToOpen(saved));
        return true;
      } finally {
        setBusy(false);
      }
    },
    [publish, staleId, t, askForConfirmation, deployOpener],
  );

  // Changing the command changes what the job runs, which a protected
  // environment guards; rescheduling alone does not (w4/m126).
  // The toast names what the save changes in product terms (w4/593): a
  // container cron's command change rolls a deploy, as Render's Docker
  // Command save starts a build; a reschedule only moves the next run.
  const updateCronJob = useCallback(
    (
      id: string,
      schedule: string,
      command: string | null,
      changed: "schedule" | "command",
    ) =>
      save(
        id,
        async (confirm) => {
          const { data } = await mutateCron({
            variables: { id, schedule, command, confirm },
          });
          return data?.updateCronJob;
        },
        (saved) =>
          t(
            changed === "command"
              ? savedKey(
                  {
                    success: "services.dockerCommandSuccess",
                    deploying: "services.cronCommandSaved",
                  },
                  saved,
                )
              : "services.cronScheduleSaved",
          ),
        changed === "command",
      ),
    [mutateCron, save, t],
  );

  // A native cron's command is read by each run: the save deploys nothing,
  // and the next run uses it with the values of the last deploy, as Render's
  // updateCronJobCommand (w10/m866). Render's Command row then leaves Edit
  // with no toast, so a success here shows none either (w9/149).
  const setStartCommand = useCallback(
    (id: string, command: string) =>
      save(
        id,
        async (confirm) => {
          const { data } = await mutateStartCommand({
            variables: { id, command, confirm },
          });
          return data?.setStartCommand;
        },
        null,
      ),
    [mutateStartCommand, save],
  );

  return { updateCronJob, setStartCommand, busy, staleId };
}
