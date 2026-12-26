import { useState } from "react";
import { useMutation } from "@apollo/client/react";
import { useRouter } from "@tanstack/react-router";
import { toast } from "sonner";
import { useTranslations } from "@/common/hooks/use-translations";
import { isInvalidLabel } from "@/common/lib/utils/resource-label";
import {
  graphQLErrorExtensions,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import {
  SandboxGroupsDocument,
  UpdateSandboxGroupNameDocument,
} from "@/graphql/definitions";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { SANDBOX_GROUP_NAME_MAX } from "@/features/sandbox-groups/hooks/use-create-sandbox-group";

/** The name refusals bex-api shares with a group's create. */
const NAME_TAKEN = "SANDBOX_GROUP_NAME_TAKEN";
const NAME_INVALID = "SANDBOX_GROUP_NAME_INVALID";

/**
 * The group's name on its Settings page (w1/m760), as Render's group Settings
 * has it: an edit-in-place row (Render's `RowInput`) that renames through
 * Render's `updateSandboxGroup(id, patch: { name })`. The draft is trimmed, an
 * empty one is "Required" without a request, and a name another group has is
 * Render's "Name already in use" under the field, the draft kept. The saved
 * name is normalized onto the group in Apollo's cache, so the page head, the
 * sidebar, the Sandbox Groups list and an environment's resources read it at
 * once; the route loader re-runs for the document title.
 *
 * Only an Admin renames (w2/143): Render gates the row with the group's one
 * `updateSandboxGroup` permission, which its SDK references give an Admin
 * alone, and bex-api refuses anyone else.
 */
export function SandboxGroupNameRow({
  id,
  ownerId,
  name,
}: {
  id: string;
  ownerId: string;
  name: string;
}) {
  const { t } = useTranslations();
  const router = useRouter();
  const { denied, reason } = useCapabilityGate(
    "canManage",
    "capabilities.actionAdminOnly",
  );
  // errorPolicy "all": a refusal resolves as { error }, kept on the field.
  const [rename, renaming] = useMutation(UpdateSandboxGroupNameDocument, {
    errorPolicy: "all",
    refetchQueries: [SandboxGroupsDocument],
  });
  // The last name bex-api refused, with why: shown under the field while the
  // draft still holds that name.
  const [refused, setRefused] = useState<{
    name: string;
    message: string;
  } | null>(null);

  const validate = (draft: string) => {
    const trimmed = draft.trim();
    if (trimmed === "") return t("sandboxGroupPages.nameRequired");
    // bex-api's group name rule (labelOK) is the shared label rule.
    if (isInvalidLabel(trimmed)) {
      return t("sandboxGroups.errorNameInvalid", {
        max: SANDBOX_GROUP_NAME_MAX,
      });
    }
    return refused?.name === trimmed ? refused.message : null;
  };

  const onSave = async (next: string) => {
    const { error } = await rename({ variables: { id, ownerId, name: next } });
    if (graphQLErrorExtensions(error, NAME_TAKEN)) {
      setRefused({ name: next, message: t("sandboxGroups.errorNameTaken") });
      return false;
    }
    if (graphQLErrorExtensions(error, NAME_INVALID)) {
      setRefused({
        name: next,
        message: t("sandboxGroups.errorNameInvalid", {
          max: SANDBOX_GROUP_NAME_MAX,
        }),
      });
      return false;
    }
    if (error) {
      toast.error(
        mutationErrorMessage(error, t("sandboxGroupPages.renameError")),
      );
      return false;
    }
    setRefused(null);
    toast.success(t("sandboxGroupPages.nameSaved"));
    void router.invalidate().catch(() => undefined);
    return true;
  };

  return (
    <EditableFieldRow
      label={t("sandboxGroups.fieldName")}
      hint={t("sandboxGroupPages.nameHelp")}
      placeholder={t("sandboxGroupPages.namePlaceholder")}
      value={name}
      editLabel={t("sandboxGroupPages.nameEdit")}
      busy={renaming.loading}
      disabled={denied}
      disabledReason={reason}
      validate={validate}
      onSave={onSave}
    />
  );
}
