import { shownName } from "@/common/lib/utils/shown-name";
import { useMemo, useRef, useState } from "react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { EditableFieldRowPreview } from "@/features/services/components/editable-field-row-preview";
import {
  keyValueClearPhrase,
  PERSISTENCE_LABEL_KEYS,
  PERSISTENCE_MODES,
} from "@/features/keyvalue/lib/labels";
import { useSetKeyValuePersistenceMode } from "@/features/keyvalue/hooks/use-set-key-value-persistence-mode";

/**
 * Key Value detail Persistence Mode section — mirrors Maxmemory Policy so the
 * post-create updatable API field is also editable in the dashboard (w4/066).
 */
export function KeyValuePersistenceModeSection({
  id,
  name = id,
  inMemory = false,
  onChanged,
}: {
  id: string;
  name?: string;
  /**
   * Render's in-memory Free instance (w4/m726): no disk, so persistence stays
   * Off and the editor is locked, as bex-api refuses any other mode.
   */
  inMemory?: boolean;
  /** Fired after a successful save, which restarts the store (w4/m137). */
  onChanged?: () => void;
}) {
  const { t } = useTranslations();
  const { mode, loading, saving, save } = useSetKeyValuePersistenceMode(
    id,
    onChanged,
  );
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const [pending, setPending] = useState<{
    id: string;
    from: string;
    to: string;
  } | null>(null);
  const [editRevision, setEditRevision] = useState(0);
  const editRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  const confirming = useRef(false);
  const modeKnown = PERSISTENCE_MODES.some((known) => known === mode);
  const confirmationCurrent = pending?.id === id && pending.from === mode;
  // A confirmation opened against a mode that has since changed is void; drop
  // it so a later return to that mode cannot reopen it by itself.
  if (pending && !confirmationCurrent) setPending(null);

  async function requestSave(next: string) {
    if (!modeKnown) return false;
    if (next !== mode && (mode === "off" || next === "off")) {
      setPending({ id, from: mode, to: next });
      return false;
    }
    return save(next);
  }

  async function confirmSave() {
    if (!pending || !modeKnown || !confirmationCurrent || confirming.current)
      return;
    confirming.current = true;
    try {
      if (await save(pending.to)) {
        setPending(null);
        setEditRevision((revision) => revision + 1);
        focusNext(() => editRef.current);
      }
    } finally {
      confirming.current = false;
    }
  }

  const hint = t(
    inMemory
      ? "keyvalue.persistenceFreeHint"
      : "keyvalue.fieldPersistenceModeHint",
  );

  const options = useMemo(
    () =>
      PERSISTENCE_MODES.map((value) => ({
        value,
        label: t(PERSISTENCE_LABEL_KEYS[value]),
      })),
    [t],
  );

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("keyvalue.persistenceTitle")}</CardTitle>
        <CardDescription>
          {t("keyvalue.persistenceDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {loading && !mode ? (
          // The field's own anatomy, so the row keeps its bounds (w4/299).
          <EditableFieldRowPreview
            label={t("keyvalue.persistenceLabel")}
            hint={hint}
            select={{ narrowLines: 1 }}
          />
        ) : (
          <EditableFieldRow
            key={`${id}:${editRevision}`}
            label={t("keyvalue.persistenceLabel")}
            hint={hint}
            value={mode}
            editLabel={t("keyvalue.persistenceEdit")}
            editRef={editRef}
            busy={saving}
            disabled={!modeKnown || createDenied || inMemory}
            disabledReason={createReason}
            options={options}
            onSave={requestSave}
          />
        )}
      </CardContent>
      <ConfirmDialog
        open={pending !== null && confirmationCurrent}
        onOpenChange={(open) => {
          if (!open && !saving) setPending(null);
        }}
        title={t("keyvalue.persistenceConfirmTitle")}
        description={t("keyvalue.persistenceConfirmDescription", {
          name: shownName(name, id),
        })}
        confirmLabel={t("keyvalue.persistenceConfirmAction")}
        phrase={keyValueClearPhrase(name)}
        pending={saving}
        closeOnConfirm={false}
        returnFocusRef={editRef}
        onConfirm={() => void confirmSave()}
      />
    </Card>
  );
}
