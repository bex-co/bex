import { useMemo, useRef, useState } from "react";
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
import { disabledReasonText } from "@/features/webhooks/lib/disabled-reason";
import { editablePickerEventTypes } from "@/features/webhooks/event-catalog";
import { WebhookEventPickerField } from "@/features/webhooks/components/webhook-event-picker-field";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { useDeleteWebhook } from "@/features/webhooks/hooks/use-delete-webhook";
import { useSetWebhookEnabled } from "@/features/webhooks/hooks/use-set-webhook-enabled";
import {
  useUpdateWebhook,
  type WebhookUpdate,
} from "@/features/webhooks/hooks/use-update-webhook";
import { useWebhookEventTypes } from "@/features/webhooks/hooks/use-webhook-event-types";
import { useWebhookSigningSecret } from "@/features/webhooks/hooks/use-webhook-signing-secret";
import {
  useWebhookMutationFeedback,
  useWebhookValidationMessages,
} from "@/features/webhooks/hooks/use-webhook-form-feedback";
import {
  webhookNameError,
  webhookUrlError,
} from "@/features/webhooks/lib/validation";
import { useWebhooks } from "@/features/webhooks/hooks/use-webhooks";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { isUnreachableWebhookDestination } from "@/features/webhooks/lib/unreachable-destination";
import type { WebhookFormField } from "@/features/webhooks/lib/errors";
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

/** The picker's choice: every event (saved as `[]`), or the checked ones. */
interface EventsChoice {
  all: boolean;
  checked: Set<string>;
}

type SavedField = Exclude<WebhookFormField, "form">;

/**
 * Render's webhook Settings: Status saves on its switch, Name and Endpoint
 * URL are `RowInput`s that each save alone (w22/162), and Subscribed Events
 * is an open picker with its own Save changes. Every untouched field follows
 * the saved webhook, so a page left open never offers to write an old value
 * back, and each save sends only its own field.
 */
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

  const messages = useWebhookValidationMessages();
  // A refusal belongs to the field whose save drew it.
  const [lastSaved, setLastSaved] = useState<SavedField | null>(null);
  const refusal = useWebhookMutationFeedback(
    mutationError,
    t("webhooks.updateError"),
  );
  const refusedFor = (field: SavedField) =>
    lastSaved === field ? (refusal?.message ?? null) : null;

  // null follows the saved events, so an untouched picker shows a change
  // made elsewhere and is never sent.
  const [eventsDraft, setEventsDraft] = useState<EventsChoice | null>(null);
  const [eventsRequired, setEventsRequired] = useState(false);
  const eventsRef = useRef<HTMLDivElement>(null);
  const events = useMemo<EventsChoice>(
    () =>
      eventsDraft ?? {
        all: endpoint.eventTypes.length === 0,
        checked: new Set(endpoint.eventTypes),
      },
    [endpoint.eventTypes, eventsDraft],
  );
  const editableEventTypes = useMemo(
    () => editablePickerEventTypes(eventTypes, endpoint.eventTypes),
    [endpoint.eventTypes, eventTypes],
  );
  const pickerValue = useMemo(
    () => (events.all ? new Set(editableEventTypes) : events.checked),
    [events, editableEventTypes],
  );
  const eventsDirty = !sameSet(
    events.all ? new Set<string>() : events.checked,
    endpoint.eventTypes,
  );
  const catalogReady = !typesLoading && !typesError && eventTypes.length > 0;
  const canSaveEvents = eventsDirty && catalogReady && canManage && !saving;
  // An events save's refusal sits under the picker when it names the events,
  // and under Save changes when it is about the whole webhook.
  const eventsRefusal = lastSaved === "events" ? refusal : null;
  const eventsError = eventsRequired
    ? messages.eventsRequired
    : eventsRefusal?.field === "events"
      ? eventsRefusal.message
      : null;
  const eventsFormError =
    eventsRefusal && eventsRefusal.field !== "events"
      ? eventsRefusal.message
      : null;

  /** Saves one field; true once the server stored it. */
  async function save(field: SavedField, patch: WebhookUpdate) {
    setLastSaved(field);
    return (await update(endpoint.id, patch)) !== null;
  }

  async function saveEvents() {
    if (!events.all && events.checked.size === 0) {
      setEventsRequired(true);
      eventsRef.current?.focus();
      return;
    }
    if (!canSaveEvents) return;
    const eventTypes = events.all ? [] : [...events.checked];
    if (await save("events", { eventTypes })) {
      setEventsDraft(null);
    }
  }

  /** A row's Cancel, or its save landing, ends what its last save said. */
  function rowClosed(field: SavedField) {
    return (draft: string | null) => {
      if (draft === null && lastSaved === field) clearError();
    };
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
          <EditableFieldRow
            label={t("webhooks.fieldName")}
            hint={t("webhooks.fieldNameHelp")}
            value={endpoint.name}
            editLabel={t("webhooks.nameEdit")}
            busy={saving}
            disabled={!canManage}
            validate={(draft) =>
              webhookNameError(
                {
                  name: draft,
                  existingNames: endpoints
                    .filter((candidate) => candidate.id !== endpoint.id)
                    .map((candidate) => candidate.name),
                  currentName: endpoint.name,
                },
                messages,
              )
            }
            saveError={refusedFor("name")}
            onDraftChange={rowClosed("name")}
            onSave={(name) => save("name", { name })}
          />
          <EditableFieldRow
            label={t("webhooks.fieldUrl")}
            hint={t("webhooks.fieldUrlHelp")}
            value={endpoint.url}
            inputMode="url"
            editLabel={t("webhooks.urlEdit")}
            busy={saving}
            disabled={!canManage}
            validate={(draft) => webhookUrlError(draft, messages)}
            // w21/046: an unreachable destination is noted, and still saves.
            describe={(url) =>
              isUnreachableWebhookDestination(url)
                ? t("webhooks.destinationUnreachableNotice")
                : null
            }
            saveError={refusedFor("url")}
            onDraftChange={rowClosed("url")}
            onSave={(url) => save("url", { url })}
          />
          <WebhookSecretField webhookId={endpoint.id} />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t("webhooks.settingsEvents")}</CardTitle>
          <CardDescription>{t("webhooks.fieldEventsHelp")}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div
            ref={eventsRef}
            tabIndex={-1}
            aria-invalid={!!eventsError}
            aria-describedby={
              eventsError ? "webhook-settings-events-error" : undefined
            }
          >
            <WebhookEventPickerField
              eventTypes={editableEventTypes}
              loading={typesLoading}
              error={typesError}
              retry={retryTypes}
              value={pickerValue}
              onChange={(next) => {
                const all =
                  editableEventTypes.length > 0 &&
                  editableEventTypes.every((type) => next.has(type));
                setEventsDraft({ all, checked: all ? new Set() : next });
                setEventsRequired(false);
                if (lastSaved === "events") clearError();
              }}
              disabled={saving || !canManage}
              describedBy={
                eventsError ? "webhook-settings-events-error" : undefined
              }
            />
          </div>
          {eventsError ? (
            <p
              id="webhook-settings-events-error"
              className="text-destructive text-sm"
            >
              {eventsError}
            </p>
          ) : null}
          {canManage ? (
            <div className="flex justify-end">
              <Button
                onClick={() => void saveEvents()}
                disabled={!canSaveEvents}
              >
                {saving && lastSaved === "events" ? (
                  <Loader2 className="animate-spin" />
                ) : null}
                {t("webhooks.saveChanges")}
              </Button>
            </div>
          ) : null}
          {eventsFormError ? (
            <p className="text-destructive text-sm" role="alert">
              {eventsFormError}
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
 * Render's Delete Webhook (its dashboard bundle, read 2026-12-30): the button
 * waits for `delete webhook <name>`, which has no `sudo` on Render, unlike
 * most of its commands (w6/522).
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
  const label = t("webhooks.deleteSection");

  return (
    <ConfirmDialog
      trigger={
        <Button variant="destructive" disabled={deleting}>
          {deleting ? <Loader2 className="animate-spin" /> : null}
          {label}
        </Button>
      }
      title={label}
      description={
        <>
          <span className="block">{t("webhooks.deleteConfirmQuestion")}</span>
          <span className="mt-2 block">{t("webhooks.deleteConfirmBody")}</span>
        </>
      }
      // The typed gate is the primitive's now — this card had hand-rolled it
      // with its own state and comparison before ConfirmDialog existed.
      phrase={`delete webhook ${name}`}
      cancelLabel={t("webhooks.deleteCancel")}
      confirmLabel={label}
      pending={deleting}
      onConfirm={onConfirm}
    />
  );
}
