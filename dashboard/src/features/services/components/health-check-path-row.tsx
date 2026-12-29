import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useHealthCheckPath } from "@/features/services/hooks/use-health-check-path";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { healthCheckPathError } from "@/features/services/lib/build-settings-validation";

export interface HealthCheckPathRowProps {
  serviceId: string;
  /** Current spec.healthCheckPath; null/empty means the TCP check (w7/m80). */
  healthCheckPath: string | null | undefined;
  /** A release has gone live; false means nothing keeps serving (w4/548). */
  live?: boolean;
}

/**
 * Settings row for the health-check path (w1/m23/t001) — what the platform
 * polls before routing traffic to the service. Uses the shared edit-in-place
 * row. Only shown for web_service: a private service gets Render's default TCP
 * check (w8/406). The settings page gates it.
 *
 * Empty is a real, reachable state (w7/m80): it clears the path and selects a
 * TCP check that only verifies the process is listening. This row must not
 * coerce empty back to "/" — it used to, which made the field one-way and left
 * the TCP mode unreachable from the dashboard even after the API supported it.
 */
export function HealthCheckPathRow({
  serviceId,
  healthCheckPath,
  live = true,
}: HealthCheckPathRowProps) {
  const { t } = useTranslations();
  const { setHealthCheckPath, busy } = useHealthCheckPath();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const current = healthCheckPath ?? "";

  return (
    <EditableFieldRow
      label={t("services.settingsHealthCheckPath")}
      hint={t("services.settingsHealthCheckPathHint")}
      value={current}
      placeholder={t("services.settingsHealthCheckPathPlaceholder")}
      editLabel={t("services.settingsHealthCheckPathEdit")}
      mono
      busy={busy}
      disabled={createDenied}
      disabledReason={createReason}
      // The draft is trimmed, as the server does and as New Web Service sends
      // it. An empty one is passed through, not coerced: it clears the path and
      // selects the TCP check. A path the server refuses is marked here, before
      // the redeploy dialog (w21/045, w3-routine/302).
      validate={(draft) => {
        const reason = healthCheckPathError(draft);
        return reason ? t(reason) : null;
      }}
      // The save starts a deploy, so it says so first (w4/616).
      confirm={{
        title: (value) => t("services.healthCheckPathConfirmTitle", { value }),
        body: t(
          live
            ? "services.settingRedeployConfirmBody"
            : "services.settingRedeployConfirmBodyNeverLive",
        ),
        emptyValue: t("services.healthCheckPathConfirmEmpty"),
      }}
      onSave={(value) => setHealthCheckPath(serviceId, value)}
    />
  );
}
