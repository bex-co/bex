import { useState } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useDisplayName } from "@/features/services/hooks/use-display-name";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { typedNameField } from "@/features/services/lib/typed-name-field";

export interface DisplayNameRowProps {
  serviceId: string;
  /** The name the service is shown under (ServiceView). Undefined while the
   *  service is still loading. */
  name?: string | null;
}

/**
 * Settings row for a service's mutable human label, the id in its place only
 * while the name is unknown (w5/m48/t004). A rename changes no routing and no
 * Kubernetes identity derived from the id.
 */
export function DisplayNameRow({ serviceId, name }: DisplayNameRowProps) {
  const { t } = useTranslations();
  const { setDisplayName, busy, unpublished, takenName } = useDisplayName();
  // Null while the row is not edited.
  const [draft, setDraft] = useState<string | null>(null);
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");

  return (
    <EditableFieldRow
      label={t("services.displayNameLabel")}
      hint={t("services.displayNameHint", { id: serviceId })}
      value={name || serviceId}
      editLabel={t("services.displayNameEdit")}
      busy={busy}
      disabled={unpublished || createDenied}
      disabledReason={
        unpublished ? t("services.displayNameUnpublished") : createReason
      }
      {...typedNameField(t)}
      onDraftChange={setDraft}
      // The row takes the focus back to the field after a refused save.
      saveError={
        takenName?.name === draft ? t("services.createFieldNameTaken") : null
      }
      // The hook publishes the saved label to every view before resolving.
      onSave={(value) => setDisplayName(serviceId, value)}
    />
  );
}
