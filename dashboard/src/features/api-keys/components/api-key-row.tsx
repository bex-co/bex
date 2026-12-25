import { TableRow, TableCell } from "@/common/components/ui/table";
import { RevokeIconButton } from "@/common/components/revoke-icon-button";
import { CopyButton } from "@/common/components/copy-button";
import { useTranslations } from "@/common/hooks/use-translations";
import { RelativeAge } from "@/common/components/relative-time";
import { EditApiKeyPermissionsDialog } from "@/features/api-keys/components/edit-api-key-permissions-dialog";
import {
  API_KEYS_ACTIONS_CELL,
  API_KEYS_NAME_CELL,
} from "@/features/api-keys/components/api-keys-table";
import { summarizePermissions } from "@/features/api-keys/lib/permissions";
import type {
  ApiKeyPermissionsView,
  ApiKeyView,
} from "@/features/api-keys/types";

export interface ApiKeyRowProps {
  entry: ApiKeyView;
  onRevoke: (entry: ApiKeyView) => Promise<boolean>;
  /** True while this row's revoke is in flight — disables its own control. */
  revoking: boolean;
}

/**
 * One API Keys row, Render's columns (w9/132): name, the workspace the key
 * acts in, permissions with the gear that changes them (w9/m496, Render's
 * "Read-Only ⚙"), client id, usage ages, and revoke. No creator: every key
 * listed is the caller's own.
 */
export function ApiKeyRow({ entry, onRevoke, revoking }: ApiKeyRowProps) {
  const { t } = useTranslations();

  return (
    <TableRow>
      <TableCell className={API_KEYS_NAME_CELL}>
        {/* Render sets the name in the body face and the key in mono. */}
        <div className="text-sm">{entry.name}</div>
      </TableCell>
      <TableCell className="text-sm">
        <span className="block truncate" title={entry.workspaceName}>
          {entry.workspaceName || "—"}
        </span>
      </TableCell>
      <TableCell className="text-sm">
        <div className="flex items-center gap-1">
          <PermissionsSummary permissions={entry.permissions} />
          <EditApiKeyPermissionsDialog entry={entry} />
        </div>
      </TableCell>
      <TableCell className="font-mono text-sm">
        <div className="flex items-center gap-1">
          <code className="min-w-0 flex-1 truncate" title={entry.id}>
            {entry.id}
          </code>
          <CopyButton
            value={entry.id}
            label={t("apiKeys.copyClientIdNamed", { name: entry.name })}
            successText={t("apiKeys.copied")}
            errorText={t("apiKeys.copyError")}
          />
        </div>
      </TableCell>
      <TableCell className="text-muted-foreground text-sm whitespace-nowrap">
        <RelativeAge value={entry.createdAt} />
      </TableCell>
      <TableCell className="text-muted-foreground text-sm whitespace-nowrap">
        <RelativeAge
          value={entry.lastUsedAt}
          fallback={t("apiKeys.neverUsed")}
        />
      </TableCell>
      <TableCell className={API_KEYS_ACTIONS_CELL}>
        <RevokeIconButton
          label={t("apiKeys.revokeNamed", { name: entry.name })}
          confirmTitle={t("apiKeys.revokeConfirmTitle", { name: entry.name })}
          confirmBody={t("apiKeys.revokeConfirmBody")}
          cancelLabel={t("apiKeys.revokeCancel")}
          confirmLabel={t("apiKeys.revoke")}
          pending={revoking}
          // A key named before the length rule can still be very long: keep
          // Cancel and Revoke inside the viewport (w21/023).
          contentClassName="max-h-[85dvh] overflow-y-auto [overflow-wrap:anywhere]"
          onConfirm={() => void onRevoke(entry)}
        />
      </TableCell>
    </TableRow>
  );
}

/**
 * A key's grant in a word: All, No permissions, or Read only or Custom over
 * how many (stacked, so the column keeps Render's width, w9/132).
 */
function PermissionsSummary({
  permissions,
}: {
  permissions: ApiKeyPermissionsView;
}) {
  const { t } = useTranslations();
  const summary = summarizePermissions(permissions);
  switch (summary.kind) {
    case "all":
      return <span>{t("apiKeys.permSummaryAll")}</span>;
    case "none":
      return (
        <span className="text-muted-foreground">
          {t("apiKeys.permSummaryNone")}
        </span>
      );
    case "readOnly":
    case "custom":
      return (
        <span className="flex min-w-0 flex-col">
          <span>{t(COUNTED_SUMMARY_LABEL[summary.kind])}</span>
          <span className="text-muted-foreground text-xs">
            {t("apiKeys.permSummaryCount", { count: summary.count })}
          </span>
        </span>
      );
  }
}

const COUNTED_SUMMARY_LABEL = {
  readOnly: "apiKeys.permSummaryReadOnly",
  custom: "apiKeys.permSummaryCustom",
} as const;
