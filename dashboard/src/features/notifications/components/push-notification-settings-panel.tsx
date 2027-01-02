import { useId, useMemo, useRef, useState } from "react";
import { useBlocker } from "@tanstack/react-router";
import { AlertTriangle, Plus, Trash2 } from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import {
  PushNotificationEvent,
  PushNotificationUrgency,
  PushNotificationWeekday,
  type PushNotificationClockRangeInput,
  type PushNotificationServiceOverrideInput,
  type PushNotificationSettingsInput,
} from "@/graphql/definitions";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Checkbox } from "@/common/components/ui/checkbox";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { Skeleton } from "@/common/components/ui/skeleton";
import { Switch } from "@/common/components/ui/switch";
import { cn } from "@/common/lib/utils/utils";
import { PanelCenteredState } from "@/common/components/panel-states";
import { useCreatePress } from "@/common/hooks/use-create-press";
import { rowButton, useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { useServices } from "@/features/services/hooks/use-services";
import {
  clonePushSettings,
  samePushSettings,
  usePushNotificationSettings,
} from "@/features/notifications/hooks/use-push-notification-settings";
import { useUpdatePushNotificationSettings } from "@/features/notifications/hooks/use-update-push-notification-settings";
import {
  canonicalTimeZone,
  droppedSelections,
  pushEventKeys,
  pushEvents,
  pushUrgencies,
  pushWeekdays,
  toggleListValue,
  validatePushSettings,
  type DroppedSelections,
  type PublishedPushEvent,
  type PushEventUrgencies,
  type PushFault,
} from "@/features/notifications/lib/push-policy";
import { useWorkspace } from "@/features/workspaces/context/hooks";

const urgencyKeys: Record<PushNotificationUrgency, string> = {
  [PushNotificationUrgency.Routine]: "notifications.pushUrgencyRoutine",
  [PushNotificationUrgency.Important]: "notifications.pushUrgencyImportant",
  [PushNotificationUrgency.Critical]: "notifications.pushUrgencyCritical",
};

const weekdayKeys: Record<PushNotificationWeekday, string> = {
  [PushNotificationWeekday.Monday]: "notifications.weekdayMonday",
  [PushNotificationWeekday.Tuesday]: "notifications.weekdayTuesday",
  [PushNotificationWeekday.Wednesday]: "notifications.weekdayWednesday",
  [PushNotificationWeekday.Thursday]: "notifications.weekdayThursday",
  [PushNotificationWeekday.Friday]: "notifications.weekdayFriday",
  [PushNotificationWeekday.Saturday]: "notifications.weekdaySaturday",
  [PushNotificationWeekday.Sunday]: "notifications.weekdaySunday",
};

/**
 * Native select styled to match the Input/Button kit. Native rather than the
 * Radix `Select` on purpose: these are dense settings controls where the OS
 * picker is the better affordance, especially on mobile.
 */
function NativeSelect({ className, ...props }: React.ComponentProps<"select">) {
  return (
    <select
      className={cn(
        "border-input aria-invalid:border-destructive h-9 w-full rounded-md border bg-transparent px-3 text-sm",
        className,
      )}
      {...props}
    />
  );
}

const faultAt = (faults: PushFault[], place: PushFault["place"]) =>
  faults.find((fault) => fault.place === place);

const reasonId = (fault: PushFault) => `push-${fault.place}-reason`;

/** Marks a field that a Save was refused for, and ties the reason to it. In a
 *  row, `field` says which of its fields this is. */
function marked(fault: PushFault | undefined, field?: PushFault["field"]) {
  const wrong = fault !== undefined && fault.field === field;
  return {
    "aria-invalid": wrong,
    "aria-describedby": wrong ? reasonId(fault) : undefined,
  };
}

/** Why a field is wrong. A refused Save takes the focus to the field, which
 *  reads this out. A field that is off takes no focus: then it is an alert. */
function FaultReason({
  fault,
  fieldOff,
}: {
  fault: PushFault | undefined;
  fieldOff: boolean;
}) {
  const { t } = useTranslations();
  if (!fault) return null;
  return (
    <p
      id={reasonId(fault)}
      className="text-sm text-destructive"
      role={fieldOff ? "alert" : undefined}
    >
      {t(fault.reason)}
    </p>
  );
}

export function PushNotificationSettingsPanel() {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const { settings, eventUrgencies, available, loading, error } =
    usePushNotificationSettings();

  if (error) {
    return (
      <Card>
        <CardContent className="pt-6">
          <PanelCenteredState
            icon={<AlertTriangle />}
            title={t("notifications.pushErrorTitle")}
            body={t("notifications.errorBody")}
          />
        </CardContent>
      </Card>
    );
  }

  if (loading) {
    return (
      <Card>
        <CardHeader>
          <Skeleton className="h-6 w-48" />
          <Skeleton className="h-4 w-full" />
        </CardHeader>
        <CardContent className="space-y-3">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-32 w-full" />
        </CardContent>
      </Card>
    );
  }

  return (
    <PushSettingsForm
      // One workspace's edits never carry over to another with equal settings.
      key={`${currentWorkspaceId} ${JSON.stringify(settings)}`}
      initialSettings={settings}
      eventUrgencies={eventUrgencies}
      available={available}
    />
  );
}

function PushSettingsForm({
  initialSettings,
  eventUrgencies,
  available,
}: {
  initialSettings: PushNotificationSettingsInput;
  eventUrgencies: PushEventUrgencies;
  available: boolean;
}) {
  const { t } = useTranslations();
  const { update, busy } = useUpdatePushNotificationSettings();
  const { services } = useServices();
  const [draft, setDraft] = useState(() => clonePushSettings(initialSettings));
  const form = useRef<HTMLDivElement>(null);
  // The form remounts on every saved read (its key), so the initial settings
  // are the saved baseline. Unlike the autosaving email switches, push edits
  // need Save, so leaving with them unsaved asks first (w4/435).
  const dirty = useMemo(
    () => !samePushSettings(draft, initialSettings),
    [draft, initialSettings],
  );
  const blocker = useBlocker({
    shouldBlockFn: () => dirty,
    enableBeforeUnload: dirty,
    withResolver: true,
  });

  const serviceNames = useMemo(
    () =>
      new Map(
        services.map((service) => [
          service.id,
          shownName(service.name, service.id),
        ]),
      ),
    [services],
  );
  const availableServices = services.filter(
    (service) =>
      !draft.serviceOverrides.some(
        (override) => override.serviceId === service.id,
      ),
  );

  // Selections the minimum urgency drops (w4/m231): bex-api filters by event,
  // then by urgency, so a checked event alone does not make it push.
  const dropped = droppedSelections(draft, eventUrgencies);

  const candidate = {
    ...clonePushSettings(draft),
    timeZone: canonicalTimeZone(draft.timeZone.trim()),
  };
  const found = validatePushSettings(candidate);
  const press = useCreatePress(found.length === 0);
  // Shown from the first Save on, and each only until it is corrected.
  const faults = press.pressed ? found : [];
  const formFault = faultAt(faults, undefined);
  const fieldsOff = busy || !draft.enabled;

  async function save() {
    if (press.admits(form.current!)) await update(candidate);
  }

  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <CardTitle as="h2">{t("notifications.pushTitle")}</CardTitle>
          <span className="rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary">
            {t("notifications.bexExtension")}
          </span>
        </div>
        <CardDescription>{t("notifications.pushDescription")}</CardDescription>
      </CardHeader>
      <CardContent ref={form} className="space-y-6">
        {!available && (
          <div
            role="status"
            className="rounded-md border border-amber-500/40 bg-amber-500/10 p-3"
          >
            <p className="text-sm font-medium">
              {t("notifications.pushUnavailable")}
            </p>
            <p className="text-sm text-muted-foreground">
              {t("notifications.pushUnavailableHint")}
            </p>
          </div>
        )}
        <div className="flex items-center justify-between rounded-md border p-3">
          <div className="space-y-0.5 pr-4">
            <Label htmlFor="push-enabled">
              {t("notifications.pushEnabled")}
            </Label>
            <p className="text-sm text-muted-foreground">
              {t("notifications.pushEnabledHint")}
            </p>
          </div>
          <Switch
            id="push-enabled"
            checked={draft.enabled}
            disabled={busy}
            onCheckedChange={(enabled) => setDraft({ ...draft, enabled })}
          />
        </div>

        <EventFilter
          events={draft.events}
          minimum={draft.minimumUrgency}
          urgencies={eventUrgencies}
          dropped={dropped.workspace}
          disabled={fieldsOff}
          onChange={(events) => setDraft({ ...draft, events })}
        />

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
          <div className="space-y-2">
            <Label htmlFor="push-urgency">
              {t("notifications.pushMinimumUrgency")}
            </Label>
            <NativeSelect
              id="push-urgency"
              {...marked(faultAt(faults, "minimumUrgency"))}
              value={draft.minimumUrgency}
              disabled={fieldsOff}
              onChange={(event) =>
                setDraft({
                  ...draft,
                  minimumUrgency: event.target.value as PushNotificationUrgency,
                })
              }
            >
              {pushUrgencies.map((urgency) => (
                <option key={urgency} value={urgency}>
                  {t(urgencyKeys[urgency])}
                </option>
              ))}
            </NativeSelect>
            <FaultReason
              fault={faultAt(faults, "minimumUrgency")}
              fieldOff={fieldsOff}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="push-timezone">
              {t("notifications.pushTimezone")}
            </Label>
            <Input
              id="push-timezone"
              {...marked(faultAt(faults, "timeZone"))}
              value={draft.timeZone}
              disabled={fieldsOff}
              placeholder={t("notifications.pushTimezonePlaceholder")}
              onChange={(event) =>
                setDraft({ ...draft, timeZone: event.target.value })
              }
            />
            <FaultReason
              fault={faultAt(faults, "timeZone")}
              fieldOff={fieldsOff}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="push-deferral">
              {t("notifications.pushMaxDeferral")}
            </Label>
            <Input
              id="push-deferral"
              {...marked(faultAt(faults, "maxDeferralSeconds"))}
              type="number"
              min="0.5"
              max="168"
              step="0.5"
              value={draft.maxDeferralSeconds / 3600}
              disabled={fieldsOff}
              onChange={(event) =>
                setDraft({
                  ...draft,
                  maxDeferralSeconds: Math.round(
                    Number(event.target.value) * 3600,
                  ),
                })
              }
            />
            <FaultReason
              fault={faultAt(faults, "maxDeferralSeconds")}
              fieldOff={fieldsOff}
            />
          </div>
        </div>

        <ScheduleEditor
          title={t("notifications.pushWorkingHours")}
          hint={t("notifications.pushWorkingHoursHint")}
          list="workingHours"
          ranges={draft.workingHours}
          faults={faults}
          disabled={fieldsOff}
          onChange={(workingHours) => setDraft({ ...draft, workingHours })}
        />
        <ScheduleEditor
          title={t("notifications.pushQuietHours")}
          hint={t("notifications.pushQuietHoursHint")}
          list="quietHours"
          ranges={draft.quietHours}
          faults={faults}
          disabled={fieldsOff}
          onChange={(quietHours) => setDraft({ ...draft, quietHours })}
        />

        <ServiceOverridesEditor
          urgencies={eventUrgencies}
          dropped={dropped.services}
          overrides={draft.serviceOverrides}
          faults={faults}
          availableServices={availableServices}
          serviceNames={serviceNames}
          disabled={fieldsOff}
          onChange={(serviceOverrides) =>
            setDraft({ ...draft, serviceOverrides })
          }
        />

        <DroppedSummary
          dropped={dropped}
          minimum={draft.minimumUrgency}
          urgencies={eventUrgencies}
          serviceNames={serviceNames}
        />
        {formFault && (
          <p role="alert" className="text-sm text-destructive">
            {t(formFault.reason)}
          </p>
        )}
        <div className="flex items-center justify-end gap-3">
          {dirty && (
            <span className="text-sm text-muted-foreground">
              {t("notifications.pushUnsaved")}
            </span>
          )}
          <Button loading={busy} disabled={!dirty} onClick={() => void save()}>
            {t("notifications.pushSave")}
          </Button>
        </div>
      </CardContent>
      <ConfirmDialog
        open={blocker.status === "blocked"}
        title={t("notifications.pushDiscardTitle")}
        description={t("notifications.pushDiscardBody")}
        cancelLabel={t("notifications.pushKeepEditing")}
        confirmLabel={t("notifications.pushDiscard")}
        // Cancel resets the blocker; closing alone would strand the navigation.
        onCancel={() => blocker.reset?.()}
        onConfirm={() => blocker.proceed?.()}
      />
    </Card>
  );
}

/**
 * The save-area summary of what will not be pushed, workspace-wide first, then
 * per service (w4/m231). Renders nothing when every selection delivers.
 */
function DroppedSummary({
  dropped,
  minimum,
  urgencies,
  serviceNames,
}: {
  dropped: DroppedSelections;
  minimum: PushNotificationUrgency;
  urgencies: PushEventUrgencies;
  serviceNames: Map<string, string>;
}) {
  const { t } = useTranslations();
  const line = (
    key: string,
    event: PushNotificationEvent,
    floor: PushNotificationUrgency,
    service?: string,
  ) =>
    t(key, {
      event: t(pushEventKeys[event]),
      urgency: t(urgencyKeys[urgencies.get(event)!.urgency]),
      minimum: t(urgencyKeys[floor]),
      ...(service ? { service } : {}),
    });
  const lines = [
    ...dropped.workspace.map((event) => ({
      key: `workspace:${event}`,
      text: line("notifications.pushFilteredEvent", event, minimum),
    })),
    ...[...dropped.services].flatMap(([serviceId, service]) =>
      service.events.map((event) => ({
        key: `${serviceId}:${event}`,
        text: line(
          "notifications.pushFilteredServiceEvent",
          event,
          service.minimum,
          serviceNames.get(serviceId) ?? serviceId,
        ),
      })),
    ),
  ];
  if (lines.length === 0) return null;
  return (
    <Alert role="status">
      <AlertTriangle className="text-amber-500" />
      <AlertTitle className="line-clamp-none">
        {t("notifications.pushFilteredTitle")}
      </AlertTitle>
      <AlertDescription>
        <ul className="list-disc pl-4">
          {lines.map(({ key, text }) => (
            <li key={key}>{text}</li>
          ))}
        </ul>
      </AlertDescription>
    </Alert>
  );
}

/**
 * An event checkbox with the urgency it is delivered at. `droppedBelow` is the
 * minimum that drops this selection, when one does.
 */
function EventOption({
  event,
  checked,
  published,
  droppedBelow,
  compact = false,
  onToggle,
}: {
  event: PushNotificationEvent;
  checked: boolean;
  published: PublishedPushEvent | undefined;
  droppedBelow: PushNotificationUrgency | undefined;
  compact?: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslations();
  const id = useId();
  const urgency = published?.urgency;
  const unsent = published?.sent === false;
  // Named by the event and its urgency; the notes under it describe it.
  const notes = [unsent && `${id}-unsent`, droppedBelow && `${id}-dropped`]
    .filter(Boolean)
    .join(" ");
  return (
    <label
      className={cn(
        "flex items-start gap-2",
        compact ? "text-xs" : "rounded-md border p-2 text-sm",
        droppedBelow && !compact && "border-amber-500/50 bg-amber-500/5",
      )}
    >
      <Checkbox
        className="mt-0.5"
        checked={checked}
        onCheckedChange={onToggle}
        aria-labelledby={urgency ? `${id}-name ${id}-urgency` : `${id}-name`}
        aria-describedby={notes || undefined}
      />
      <span className="min-w-0 flex-1">
        <span className="flex flex-wrap items-baseline justify-between gap-x-2">
          <span id={`${id}-name`}>{t(pushEventKeys[event])}</span>
          {urgency && (
            <span
              id={`${id}-urgency`}
              className="text-xs text-muted-foreground"
            >
              {t(urgencyKeys[urgency])}
            </span>
          )}
        </span>
        {unsent && (
          <span
            id={`${id}-unsent`}
            className="block text-xs text-muted-foreground"
          >
            {t(
              compact
                ? "notifications.pushEventNotSentYetShort"
                : "notifications.pushEventNotSentYet",
            )}
          </span>
        )}
        {droppedBelow && (
          <span
            id={`${id}-dropped`}
            className="block text-xs text-amber-700 dark:text-amber-400"
          >
            {t("notifications.pushEventFiltered", {
              minimum: t(urgencyKeys[droppedBelow]),
            })}
          </span>
        )}
      </span>
    </label>
  );
}

function EventFilter({
  events,
  minimum,
  urgencies,
  dropped,
  disabled,
  onChange,
}: {
  events: PushNotificationEvent[];
  minimum: PushNotificationUrgency;
  urgencies: PushEventUrgencies;
  dropped: PushNotificationEvent[];
  disabled: boolean;
  onChange: (events: PushNotificationEvent[]) => void;
}) {
  const { t } = useTranslations();
  return (
    <fieldset className="space-y-2" disabled={disabled}>
      <legend className="text-sm font-medium">
        {t("notifications.pushEvents")}
      </legend>
      <p className="text-sm text-muted-foreground">
        {t("notifications.pushEventsHint")}
      </p>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
        {pushEvents.map((event) => (
          <EventOption
            key={event}
            event={event}
            checked={events.includes(event)}
            published={urgencies.get(event)}
            droppedBelow={dropped.includes(event) ? minimum : undefined}
            onToggle={() => onChange(toggleListValue(events, event))}
          />
        ))}
      </div>
    </fieldset>
  );
}

function ScheduleEditor({
  title,
  hint,
  list,
  ranges,
  faults,
  disabled,
  onChange,
}: {
  title: string;
  hint: string;
  list: "workingHours" | "quietHours";
  ranges: PushNotificationClockRangeInput[];
  faults: PushFault[];
  disabled: boolean;
  onChange: (ranges: PushNotificationClockRangeInput[]) => void;
}) {
  const { t } = useTranslations();
  const editor = useRef<HTMLFieldSetElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  function update(index: number, range: PushNotificationClockRangeInput) {
    onChange(
      ranges.map((item, position) => (position === index ? range : item)),
    );
  }
  return (
    <fieldset ref={editor} className="space-y-3" disabled={disabled}>
      <div>
        <legend className="text-sm font-medium">{title}</legend>
        <p className="text-sm text-muted-foreground">{hint}</p>
      </div>
      {ranges.map((range, index) => {
        const fault = faultAt(faults, `${list}.${index}`);
        return (
          <div key={index} className="space-y-2 rounded-md border p-3">
            <div className="flex flex-wrap gap-1.5">
              {pushWeekdays.map((weekday) => (
                <label
                  key={weekday}
                  className="flex items-center gap-1 text-xs"
                >
                  <Checkbox
                    {...marked(fault, "weekdays")}
                    checked={range.weekdays.includes(weekday)}
                    onCheckedChange={() =>
                      update(index, {
                        ...range,
                        weekdays: toggleListValue(range.weekdays, weekday),
                      })
                    }
                  />
                  {t(weekdayKeys[weekday])}
                </label>
              ))}
            </div>
            {/* A phone has no room for both times in one line: there each takes
                its own, the end's with Remove (w3-routine/400). */}
            <div className="grid grid-cols-[1fr_auto] items-center gap-2 sm:grid-cols-[1fr_auto_1fr_auto]">
              <Input
                type="time"
                aria-label={t("notifications.pushRangeStart")}
                {...marked(fault, "start")}
                value={range.start}
                onChange={(event) =>
                  update(index, { ...range, start: event.target.value })
                }
              />
              <span className="text-muted-foreground">–</span>
              <Input
                type="time"
                aria-label={t("notifications.pushRangeEnd")}
                {...marked(fault, "end")}
                value={range.end}
                onChange={(event) =>
                  update(index, { ...range, end: event.target.value })
                }
              />
              <Button
                type="button"
                size="icon-sm"
                variant="ghost"
                aria-label={t("notifications.pushRemoveRange")}
                data-row-button
                onClick={() => {
                  onChange(ranges.filter((_, position) => position !== index));
                  focusNext(
                    () => rowButton(editor.current, index) ?? addButton.current,
                  );
                }}
              >
                <Trash2 />
              </Button>
            </div>
            <FaultReason fault={fault} fieldOff={disabled} />
          </div>
        );
      })}
      <Button
        ref={addButton}
        type="button"
        size="sm"
        variant="outline"
        onClick={() =>
          onChange([
            ...ranges,
            {
              weekdays: [
                PushNotificationWeekday.Monday,
                PushNotificationWeekday.Tuesday,
                PushNotificationWeekday.Wednesday,
                PushNotificationWeekday.Thursday,
                PushNotificationWeekday.Friday,
              ],
              start: "09:00",
              end: "17:00",
            },
          ])
        }
      >
        <Plus /> {t("notifications.pushAddRange")}
      </Button>
    </fieldset>
  );
}

function ServiceOverridesEditor({
  urgencies,
  dropped,
  overrides,
  faults,
  availableServices,
  serviceNames,
  disabled,
  onChange,
}: {
  urgencies: PushEventUrgencies;
  dropped: DroppedSelections["services"];
  overrides: PushNotificationServiceOverrideInput[];
  faults: PushFault[];
  availableServices: Array<{ id: string; name: string }>;
  serviceNames: Map<string, string>;
  disabled: boolean;
  onChange: (overrides: PushNotificationServiceOverrideInput[]) => void;
}) {
  const { t } = useTranslations();
  const editor = useRef<HTMLFieldSetElement>(null);
  const addList = useRef<HTMLSelectElement>(null);
  const focusNext = useFocusNext();
  function update(index: number, value: PushNotificationServiceOverrideInput) {
    onChange(
      overrides.map((item, position) => (position === index ? value : item)),
    );
  }
  return (
    <fieldset ref={editor} className="space-y-3" disabled={disabled}>
      <div>
        <legend className="text-sm font-medium">
          {t("notifications.pushOverrides")}
        </legend>
        <p className="text-sm text-muted-foreground">
          {t("notifications.pushOverridesHint")}
        </p>
      </div>
      {overrides.map((override, index) => {
        const serviceName =
          serviceNames.get(override.serviceId) ?? override.serviceId;
        const drop = dropped.get(override.serviceId);
        const fault = faultAt(faults, `serviceOverrides.${index}`);
        return (
          <div
            key={override.serviceId}
            role="group"
            aria-label={serviceName}
            className="space-y-3 rounded-md border p-3"
          >
            <div className="flex items-center justify-between gap-2">
              <div>
                <p className="text-sm font-medium">{serviceName}</p>
                <p className="text-xs text-muted-foreground">
                  {override.serviceId}
                </p>
              </div>
              <Button
                type="button"
                size="icon-sm"
                variant="ghost"
                aria-label={t("notifications.pushRemoveOverride")}
                data-row-button
                onClick={() => {
                  onChange(
                    overrides.filter((_, position) => position !== index),
                  );
                  focusNext(
                    () => rowButton(editor.current, index) ?? addList.current,
                  );
                }}
              >
                <Trash2 />
              </Button>
            </div>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <label className="space-y-1 text-xs">
                {t("notifications.pushOverrideEnabled")}
                <NativeSelect
                  {...marked(fault, "enabled")}
                  value={
                    override.enabled == null
                      ? "inherit"
                      : override.enabled
                        ? "on"
                        : "off"
                  }
                  onChange={(event) =>
                    update(index, {
                      ...override,
                      enabled:
                        event.target.value === "inherit"
                          ? undefined
                          : event.target.value === "on",
                    })
                  }
                >
                  <option value="inherit">
                    {t("notifications.pushInherit")}
                  </option>
                  <option value="on">{t("notifications.pushOn")}</option>
                  <option value="off">{t("notifications.pushOff")}</option>
                </NativeSelect>
              </label>
              <label className="space-y-1 text-xs">
                {t("notifications.pushMinimumUrgency")}
                <NativeSelect
                  {...marked(fault, "minimumUrgency")}
                  value={override.minimumUrgency ?? "inherit"}
                  onChange={(event) =>
                    update(index, {
                      ...override,
                      minimumUrgency:
                        event.target.value === "inherit"
                          ? undefined
                          : (event.target.value as PushNotificationUrgency),
                    })
                  }
                >
                  <option value="inherit">
                    {t("notifications.pushInherit")}
                  </option>
                  {pushUrgencies.map((urgency) => (
                    <option key={urgency} value={urgency}>
                      {t(urgencyKeys[urgency])}
                    </option>
                  ))}
                </NativeSelect>
              </label>
            </div>
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                {...marked(fault, "events")}
                checked={override.events != null}
                onCheckedChange={(checked) =>
                  update(index, {
                    ...override,
                    events: checked ? [...(override.events ?? [])] : undefined,
                  })
                }
              />
              {t("notifications.pushExactEvents")}
            </label>
            <FaultReason fault={fault} fieldOff={disabled} />
            {override.events != null && (
              <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                {pushEvents.map((event) => (
                  <EventOption
                    key={event}
                    compact
                    event={event}
                    checked={override.events?.includes(event) ?? false}
                    published={urgencies.get(event)}
                    droppedBelow={
                      drop?.events.includes(event) ? drop.minimum : undefined
                    }
                    onToggle={() =>
                      update(index, {
                        ...override,
                        events: toggleListValue(override.events ?? [], event),
                      })
                    }
                  />
                ))}
              </div>
            )}
            {drop && (
              <p className="text-xs text-amber-700 dark:text-amber-400">
                {t("notifications.pushOverrideFiltered", {
                  count: drop.events.length,
                  minimum: t(urgencyKeys[drop.minimum]),
                })}
              </p>
            )}
          </div>
        );
      })}
      {availableServices.length > 0 && (
        <NativeSelect
          ref={addList}
          aria-label={t("notifications.pushAddOverride")}
          value=""
          onChange={(event) => {
            if (!event.target.value) return;
            onChange([
              ...overrides,
              { serviceId: event.target.value, enabled: true },
            ]);
            // The list goes once no service is left to add.
            focusNext(() => rowButton(editor.current, overrides.length));
          }}
        >
          <option value="">{t("notifications.pushAddOverride")}</option>
          {availableServices.map((service) => (
            <option key={service.id} value={service.id}>
              {service.name} ({service.id})
            </option>
          ))}
        </NativeSelect>
      )}
    </fieldset>
  );
}
