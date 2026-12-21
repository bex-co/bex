import type { ReactNode } from "react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { DeployHookRows } from "@/features/services/components/deploy-hook-section";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { usePreDeployCommand } from "@/features/services/hooks/use-pre-deploy-command";
import { useStartCommand } from "@/features/services/hooks/use-start-command";
import { commandText } from "@/features/services/lib/command-text";
import { commandPromptPrefix } from "@/features/services/lib/format";

/**
 * Which command the Deploy card edits: a native build's Start Command, a
 * Dockerfile build's Docker Command, or an Existing Image's Docker Command.
 * A Docker Command replaces the image's ENTRYPOINT and CMD alike, so both
 * kinds carry Render's hint saying so (w3-routine/253).
 */
type DeployCommandKind = "start" | "docker" | "image";

const COMMAND_COPY = {
  start: {
    label: "services.startCommandLabel",
    hint: "services.startCommandHint",
    placeholder: "services.startCommandPlaceholder",
    edit: "services.startCommandEdit",
    confirmTitle: "services.startCommandConfirmTitle",
    toasts: {
      success: "services.startCommandSuccess",
      error: "services.startCommandError",
    },
  },
  docker: {
    label: "services.dockerCommandLabel",
    hint: "services.deployCommandHint",
    placeholder: "services.dockerCommandPlaceholder",
    edit: "services.dockerCommandEdit",
    confirmTitle: "services.dockerCommandConfirmTitle",
    toasts: {
      success: "services.dockerCommandSuccess",
      error: "services.dockerCommandError",
    },
  },
  image: {
    label: "services.dockerCommandLabel",
    hint: "services.deployCommandHint",
    placeholder: "services.imageCommandPlaceholder",
    edit: "services.dockerCommandEdit",
    confirmTitle: "services.dockerCommandConfirmTitle",
    toasts: {
      success: "services.dockerCommandSuccess",
      error: "services.dockerCommandError",
    },
  },
} as const;

/**
 * The Settings tab's Deploy section (Render's Build/Deploy split, w5/m52,
 * w1/m1125): the service's command rows in Render's order, Auto-Deploy and the
 * Deploy Hook. A Docker Command (a Dockerfile build or an image) comes before
 * the Pre-Deploy Command, and a Start Command after it, as on Render
 * (docs/render-artifacts/service-settings-page.md). An Existing Image service
 * has no Auto-Deploy: there is no git push to follow (w5/m124).
 */
export function DeployCard({
  serviceId,
  commandKind,
  command,
  rootDir = null,
  preDeployCommand,
  showPreDeployCommand,
  freePlan = false,
  showCommand,
  autoDeploy,
  live = true,
}: {
  serviceId: string;
  commandKind: DeployCommandKind;
  /** spec.startCommand. */
  command: string | null;
  /** spec.rootDir: Pre-Deploy and a native Start Command run from it, so they carry its prompt. */
  rootDir?: string | null;
  /** spec.preDeployCommand; empty means no pre-deploy step (w1/m33). */
  preDeployCommand: string | null;
  /** False for a static site, which runs no container. */
  showPreDeployCommand: boolean;
  /**
   * Render's pre-deploy command is a paid-plan feature (w8/m131): on Free the
   * field is Render's locked input, its lock's tooltip saying so (w1/m1126),
   * whatever it holds, as Render's is (w1/285). A command saved before w8/m131
   * stays visible; the API clears it (`preDeployCommand: ""`), and so does a
   * move from a paid plan to Free (w4/762).
   */
  freePlan?: boolean;
  /** False for a static site, which runs no container. */
  showCommand: boolean;
  /** The Auto-Deploy row of a repo-backed or build-source-linked service. */
  autoDeploy?: ReactNode;
  /** A release has gone live; false means nothing keeps serving (w4/548). */
  live?: boolean;
}) {
  const { t } = useTranslations();
  // Choosing what a service runs is can_create; a contributor is refused on
  // save (docs/ADR024-members.md), so the rows say why instead (w9/m84).
  const capabilities = useCapabilities();
  const createDisabled = !capabilities.canCreate;
  const createReasonKey = capabilities.reasonKey("can_create");
  const createReason = createReasonKey ? t(createReasonKey) : undefined;
  const copy = COMMAND_COPY[commandKind];
  const { setStartCommand, busy: commandBusy } = useStartCommand(copy.toasts);
  const { setPreDeployCommand, busy: preDeployBusy } = usePreDeployCommand();
  const startCommand = commandKind === "start";
  const preDeployRow = showPreDeployCommand && (
    <EditableFieldRow
      label={t("services.preDeployLabel")}
      hint={t("services.preDeployHint")}
      value={preDeployCommand ?? ""}
      // Pre-deploy runs from rootDir too: the same "<rootDir>/ $" prompt (w5/m51).
      valuePrefix={commandPromptPrefix(rootDir)}
      placeholder={t("services.preDeployPlaceholder")}
      editLabel={t("services.preDeployEdit")}
      optional
      mono
      normalize={commandText}
      busy={preDeployBusy}
      disabled={createDisabled}
      disabledReason={createReason}
      gated={freePlan ? t("services.preDeployPaidOnly") : undefined}
      // The save starts a deploy that runs the new command first (w4/616).
      confirm={{
        title: (value) => t("services.preDeployConfirmTitle", { value }),
        body: t(
          live
            ? "services.preDeployConfirmBody"
            : "services.preDeployConfirmBodyNeverLive",
        ),
        emptyValue: t("services.preDeployConfirmEmpty"),
      }}
      onSave={(value) => setPreDeployCommand(serviceId, value)}
    />
  );
  const commandRow = showCommand && (
    <EditableFieldRow
      label={t(copy.label)}
      hint={t(copy.hint)}
      value={command ?? ""}
      // A native Start Command runs from rootDir (Render's "<rootDir>/ $"
      // prompt); a Docker Command overrides the container's CMD and is
      // not a rootDir shell command, so it carries no prompt (w5/m51).
      valuePrefix={startCommand ? commandPromptPrefix(rootDir) : undefined}
      placeholder={t(copy.placeholder)}
      editLabel={t(copy.edit)}
      optional={!startCommand}
      mono
      normalize={commandText}
      busy={commandBusy}
      confirm={{
        title: (value) => t(copy.confirmTitle, { value }),
        body: t(
          live
            ? "services.startCommandConfirmBody"
            : "services.startCommandConfirmBodyNeverLive",
        ),
        emptyValue: t("services.startCommandConfirmEmpty"),
      }}
      disabled={createDisabled}
      disabledReason={createReason}
      onSave={(value) => setStartCommand(serviceId, value)}
    />
  );

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("services.deploySectionTitle")}</CardTitle>
        <CardDescription>
          {t("services.deploySectionDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        {startCommand ? preDeployRow : commandRow}
        {startCommand ? commandRow : preDeployRow}
        {autoDeploy}

        <div className="space-y-4">
          <div>
            <div className="text-sm font-medium">
              {t("services.deployHookTitle")}
            </div>
            <p className="text-muted-foreground mt-1 text-sm">
              {t("services.deployHookDescription")}
            </p>
          </div>
          <DeployHookRows serviceId={serviceId} />
        </div>
      </CardContent>
    </Card>
  );
}
