import { useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { Eye, EyeOff, Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { Switch } from "@/common/components/ui/switch";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import { useTranslations } from "@/common/hooks/use-translations";
import { useUnsavedFieldWarning } from "@/common/providers/unsaved-changes-context";
import { disabledReasonText } from "@/features/webhooks/lib/disabled-reason";
import { editablePickerEventTypes } from "@/features/webhooks/event-catalog";
import { WebhookEventPickerField } from "@/features/webhooks/components/webhook-event-picker-field";
import { useDeleteWebhook } from "@/features/webhooks/hooks/use-delete-webhook";
import { useSetWebhookEnabled } from "@/features/webhooks/hooks/use-set-webhook-enabled";
import { useUpdateWebhook } from "@/features/webhooks/hooks/use-update-webhook";
import { useWebhookEventTypes } from "@/features/webhooks/hooks/use-webhook-event-types";
import { useWebhookSigningSecret } from "@/features/webhooks/hooks/use-webhook-signing-secret";
import { useWebhookFormFeedback } from "@/features/webhooks/hooks/use-webhook-form-feedback";
import { hasFieldErrors } from "@/features/webhooks/lib/validation";
import { useWebhooks } from "@/features/webhooks/hooks/use-webhooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { WebhookUrlNotice } from "@/features/webhooks/components/webhook-url-notice";
import { isUnreachableWebhookDestination } from "@/features/webhooks/lib/unreachable-destination";
import type { WebhookEndpointView } from "@/features/webhooks/types";

const MASKED_SECRET = "••••••••••••••••••••••••••••••••";

/**
 * The signing secret, masked with Show/Copy as on Render's webhook settings
 * (w3/m282). bex-api returns it only to workspace admins; anyone else, and an
 * admin while it loads, sees the mask with both controls disabled, so the row's
 * geometry depends on neither.
 */
function WebhookSecretField({ webhookId }: { webhookId: string }) {
  const { t } = useTranslations();
  const { secret, error, retry } = useWebhookSigningSecret(webhookId);
  const [revealed, setRevealed] = useState(false);
  const shown = revealed && secret !== "";
  return (
    <div className="space-y-2">
      <Label htmlFor="webhook-settings-secret">
        {t("webhooks.secretLabel")}
      </Label>
      <p className="text-muted-foreground text-sm">
        {t("webhooks.secretHelp")}
      </p>
      <div className="flex items-center gap-2">
        <Input
          id="webhook-settings-secret"
          value={shown ? secret : MASKED_SECRET}
          readOnly
          className="font-mono text-xs"
        />
        <Button
          type="button"
          variant="outline"
          size="icon"
          disabled={!secret}
          aria-label={
            shown ? t("webhooks.secretHide") : t("webhooks.secretShow")
          }
          onClick={() => setRevealed((value) => !value)}
        >
          {shown ? <EyeOff /> : <Eye />}
        </Button>
        {secret ? (
          <CopyTooltipButton
            value={secret}
            label={t("webhooks.copy")}
            layout="standalone"
            errorText={t("webhooks.copyError")}
          />
        ) : (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            disabled
            aria-label={t("webhooks.copy")}
          />
        )}
      </div>
      {error ? (
        <RefreshErrorNotice
          message={t("webhooks.secretLoadError")}
          onRetry={retry}
        />
      ) : null}
    </div>
  );
}

function sameSet(a: Set<string>, b: string[]): boolean {
  return a.size === b.length && b.every((item) => a.has(item));
}

export function WebhookSettingsCard({
  endpoint,
}: {
  endpoint: WebhookEndpointView;
}) {
  const { t } = useTranslations();
  const disabledReason = disabledReasonText(endpoint.disabledReason, t);
  const navigate = useNavigate();
  const {
    eventTypes,
    loading: typesLoading,
    error: typesError,
    retry: retryTypes,
  } = useWebhookEventTypes();
  const {
    update,
    busy: saving,
    error: mutationError,
    clearError,
  } = useUpdateWebhook();
  const { setEnabled, toggling } = useSetWebhookEnabled();
  const { remove, deleting } = useDeleteWebhook();
  const { endpoints } = useWebhooks({ poll: false });
  const { canManage, loaded: capabilitiesLoaded } = useCapabilities();
  // Fail-closed: confirmed denial keeps manageRequired; unknown never enables writes.

  const [name, setName] = useState(endpoint.name);
  const [url, setUrl] = useState(endpoint.url);
  const [checked, setChecked] = useState<Set<string>>(
    () => new Set(endpoint.eventTypes),
  );
  const [allEvents, setAllEvents] = useState(
    () => endpoint.eventTypes.length === 0,
  );
  const {
    errors,
    nameRef,
    urlRef,
    eventsRef,
    formErrorRef,
    validate,
    clearField,
  } = useWebhookFormFeedback({
    mutationError,
    fallbackMessage: t("webhooks.updateError"),
    clearMutationError: clearError,
  });
  const editableEventTypes = useMemo(
    () => editablePickerEventTypes(eventTypes, endpoint.eventTypes),
    [endpoint.eventTypes, eventTypes],
  );
  const pickerValue = useMemo(
    () => (allEvents ? new Set(editableEventTypes) : checked),
    [allEvents, checked, editableEventTypes],
  );
  const targetEventTypes = allEvents ? [] : [...checked];

  const nameChanged = name !== endpoint.name;
  const urlChanged = url !== endpoint.url;
  // Render asks before leaving an edited Name or Endpoint URL, not after a
  // change to Subscribed Events (w39/m4).
  useUnsavedFieldWarning(
    nameChanged && !saving,
    t("webhooks.fieldName"),
    "webhook-settings-name",
  );
  useUnsavedFieldWarning(
    urlChanged && !saving,
    t("webhooks.fieldUrl"),
    "webhook-settings-url",
  );

  const dirty =
    nameChanged ||
    urlChanged ||
    !sameSet(new Set(targetEventTypes), endpoint.eventTypes);
  const catalogReady = !typesLoading && !typesError && eventTypes.length > 0;
  const canSave = dirty && catalogReady && canManage && !saving;

  async function handleSave() {
    const valid = validate({
      name,
      url,
      selectedEventCount: allEvents ? editableEventTypes.length : checked.size,
      existingNames: endpoints
        .filter((candidate) => candidate.id !== endpoint.id)
        .map((candidate) => candidate.name),
      currentName: endpoint.name,
    });
    if (!valid) return;
    if (!canSave) return;
    // Send only what changed — the backend's Update keeps omitted fields
    // (service.Update's merge), same semantics as REST PATCH.
    const accepted = await update(endpoint.id, {
      ...(nameChanged ? { name: name.trim() } : {}),
      ...(urlChanged ? { url: url.trim() } : {}),
      ...(!sameSet(new Set(targetEventTypes), endpoint.eventTypes)
        ? { eventTypes: targetEventTypes }
        : {}),
    });
    if (!accepted) return;
    // Show what the server stored (it trims), so a padded draft goes clean —
    // but never over an edit typed while the save was in flight (w4/271).
    setName((current) => (current === name ? accepted.name : current));
    setUrl((current) => (current === url ? accepted.url : current));
  }

  async function handleDelete() {
    const ok = await remove(endpoint.id, endpoint.name);
    // An edit to a webhook that is gone has nothing left to keep.
    if (ok) {
      await navigate({ to: "/webhooks", replace: true, ignoreBlocker: true });
    }
  }

  return (
    <div className="space-y-6">
      {!canManage && capabilitiesLoaded ? (
        <p className="text-muted-foreground text-sm" role="status">
          {t("webhooks.manageRequired")}
        </p>
      ) : null}
      {hasFieldErrors(errors) ? (
        <p className="text-destructive text-sm" role="alert">
          {t("webhooks.formErrorsSummary")}
        </p>
      ) : null}
      <Card>
        <CardHeader>
          <CardTitle>{t("webhooks.settingsGeneral")}</CardTitle>
        </CardHeader>
        <CardContent className="space-y-6">
          <div className="flex items-start justify-between gap-4">
            <div>
              <Label htmlFor="webhook-status">
                {t("webhooks.settingsStatus")}
              </Label>
              <p className="text-muted-foreground text-sm">
                {t("webhooks.settingsStatusHelp")}
              </p>
              {!endpoint.enabled && disabledReason ? (
                <p className="text-destructive text-sm">{disabledReason}</p>
              ) : null}
            </div>
            <Switch
              id="webhook-status"
              checked={endpoint.enabled}
              disabled={!canManage || toggling === endpoint.id}
              onCheckedChange={(v) =>
                void setEnabled(endpoint.id, endpoint.name, v)
              }
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="webhook-settings-name">
              {t("webhooks.fieldName")}
            </Label>
            <p className="text-muted-foreground text-sm">
              {t("webhooks.fieldNameHelp")}
            </p>
            <Input
              id="webhook-settings-name"
              ref={nameRef}
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                clearField("name");
              }}
              autoComplete="off"
              disabled={!canManage}
              aria-invalid={!!errors.name}
              aria-describedby={
                errors.name ? "webhook-settings-name-error" : undefined
              }
            />
            {errors.name ? (
              <p
                id="webhook-settings-name-error"
                className="text-destructive text-sm"
              >
                {errors.name}
              </p>
            ) : null}
          </div>
          <div className="space-y-2">
            <Label htmlFor="webhook-settings-url">
              {t("webhooks.fieldUrl")}
            </Label>
            <p className="text-muted-foreground text-sm">
              {t("webhooks.fieldUrlHelp")}
            </p>
            <Input
              id="webhook-settings-url"
              ref={urlRef}
              value={url}
              onChange={(e) => {
                setUrl(e.target.value);
                clearField("url");
              }}
              autoComplete="off"
              inputMode="url"
              disabled={!canManage}
              aria-invalid={!!errors.url}
              aria-describedby={
                errors.url
                  ? "webhook-settings-url-error"
                  : isUnreachableWebhookDestination(url)
                    ? "webhook-settings-url-notice"
                    : undefined
              }
            />
            {errors.url ? (
              <p
                id="webhook-settings-url-error"
                className="text-destructive text-sm"
              >
                {errors.url}
              </p>
            ) : isUnreachableWebhookDestination(url) ? (
              <WebhookUrlNotice id="webhook-settings-url-notice" />
            ) : null}
          </div>
          <WebhookSecretField webhookId={endpoint.id} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t("webhooks.settingsEvents")}</CardTitle>
          <CardDescription>{t("webhooks.fieldEventsHelp")}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div ref={eventsRef} tabIndex={-1} aria-invalid={!!errors.events}>
            <WebhookEventPickerField
              eventTypes={editableEventTypes}
              loading={typesLoading}
              error={typesError}
              retry={retryTypes}
              value={pickerValue}
              onChange={(next) => {
                const selectedAll =
                  editableEventTypes.length > 0 &&
                  editableEventTypes.every((type) => next.has(type));
                setAllEvents(selectedAll);
                setChecked(selectedAll ? new Set() : next);
                clearField("events");
              }}
              disabled={saving || !canManage}
              describedBy={
                errors.events ? "webhook-settings-events-error" : undefined
              }
            />
          </div>
          {errors.events ? (
            <p
              id="webhook-settings-events-error"
              className="text-destructive text-sm"
            >
              {errors.events}
            </p>
          ) : null}
          {canManage ? (
            <div className="flex justify-end">
              <Button onClick={() => void handleSave()} disabled={!canSave}>
                {saving ? <Loader2 className="animate-spin" /> : null}
                {t("webhooks.saveChanges")}
              </Button>
            </div>
          ) : null}
          {errors.form ? (
            <p
              ref={formErrorRef}
              tabIndex={-1}
              className="text-destructive text-sm"
              role="alert"
            >
              {errors.form}
            </p>
          ) : null}
        </CardContent>
      </Card>

      {canManage ? (
        <Card>
          <CardHeader>
            <CardTitle className="text-destructive">
              {t("webhooks.deleteSection")}
            </CardTitle>
            <CardDescription>{t("webhooks.deleteConfirmBody")}</CardDescription>
          </CardHeader>
          <CardContent>
            <DeleteWebhookConfirm
              name={endpoint.name}
              deleting={deleting === endpoint.id}
              onConfirm={() => void handleDelete()}
            />
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}

/**
 * Render's "sudo command" delete confirmation: the destructive button stays
 * disabled until the literal `sudo delete webhook <name>` is typed —
 * the same `sudo delete <type> <name>` shape every other destructive
 * confirmation in the dashboard uses (w7/057). It read `delete webhook
 * <name>` before, so the muscle memory built on services, env groups,
 * Postgres and key value did not transfer here.
 */
function DeleteWebhookConfirm({
  name,
  deleting,
  onConfirm,
}: {
  name: string;
  deleting: boolean;
  onConfirm: () => void;
}) {
  const { t } = useTranslations();
  const command = `sudo delete webhook ${name}`;

  return (
    <ConfirmDialog
      trigger={
        <Button variant="destructive" disabled={deleting}>
          {deleting ? <Loader2 className="animate-spin" /> : null}
          {t("webhooks.delete")}
        </Button>
      }
      title={t("webhooks.deleteConfirmTitle", { name })}
      description={t("webhooks.deleteConfirmBody")}
      // The typed gate is the primitive's now — this card had hand-rolled it
      // with its own state and comparison before ConfirmDialog existed.
      phrase={command}
      cancelLabel={t("webhooks.deleteCancel")}
      confirmLabel={t("webhooks.delete")}
      pending={deleting}
      onConfirm={onConfirm}
    />
  );
}
