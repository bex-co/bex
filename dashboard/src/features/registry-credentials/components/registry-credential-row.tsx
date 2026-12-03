import { TableRow, TableCell } from "@/common/components/ui/table";
import { Badge } from "@/common/components/ui/badge";
import { RevokeIconButton } from "@/common/components/revoke-icon-button";
import { useTranslations } from "@/common/hooks/use-translations";
import { RelativeAge } from "@/common/components/relative-time";
import { useLocalDate } from "@/common/hooks/use-local-date";
import { UserAvatar } from "@/features/avatars/components/avatar";
import { useMemberAvatarURL } from "@/features/avatars/hooks/use-member-avatar";
import { EditRegistryCredentialDialog } from "@/features/registry-credentials/components/edit-registry-credential-dialog";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

/** Render's "Created by" column width (w1/m756): 180 px, the email cut short
 *  inside it. */
export const CREATED_BY_COLUMN_CLASS = "w-[180px] max-w-[180px]";

export interface RegistryCredentialRowProps {
  entry: RegistryCredentialView;
  onDelete: (id: string, name: string) => Promise<boolean>;
  /** True while this row's delete is in flight — disables its own control. */
  deleting: boolean;
}

/**
 * One registry-credentials row: name/host, username, an expiry-status badge
 * (w2/m14/t007 — omitted for a never-expiring "active" credential, since a
 * badge on every row would just be noise), who added it (Render's "Created
 * by", w1/m756), and delete behind a confirmation.
 */
export function RegistryCredentialRow({
  entry,
  onDelete,
  deleting,
}: RegistryCredentialRowProps) {
  const { t } = useTranslations();

  return (
    <TableRow>
      <TableCell className="font-mono text-sm">
        <div>{entry.name}</div>
        {entry.name !== entry.host && (
          <div className="text-muted-foreground text-xs">{entry.host}</div>
        )}
      </TableCell>
      <TableCell className="text-muted-foreground font-mono text-sm">
        {entry.username}
      </TableCell>
      <TableCell className="text-sm whitespace-nowrap">
        <StatusBadge status={entry.status} expiresAt={entry.expiresAt} />
      </TableCell>
      <TableCell className={CREATED_BY_COLUMN_CLASS}>
        <CreatedBy email={entry.createdByEmail} />
      </TableCell>
      <TableCell className="text-muted-foreground text-sm whitespace-nowrap">
        <RelativeAge value={entry.createdAt} />
      </TableCell>
      <TableCell className="text-right whitespace-nowrap">
        <EditRegistryCredentialDialog entry={entry} />
        <RevokeIconButton
          label={t("registryCredentials.deleteNamed", { name: entry.name })}
          confirmTitle={t("registryCredentials.deleteConfirmTitle", {
            name: entry.name,
          })}
          confirmBody={t("registryCredentials.deleteConfirmBody")}
          cancelLabel={t("registryCredentials.deleteCancel")}
          confirmLabel={t("registryCredentials.delete")}
          pending={deleting}
          onConfirm={() => void onDelete(entry.id, entry.name)}
        />
      </TableCell>
    </TableRow>
  );
}

function StatusBadge({
  status,
  expiresAt,
}: {
  status: string;
  expiresAt: string | null;
}) {
  const { t } = useTranslations();
  // Deferred to a post-hydration render so the expiry date reflects the
  // viewer's timezone, never the SSR container's UTC clock (w6/m107).
  const expiresDate = useLocalDate(expiresAt);
  if (status === "expired") {
    return (
      <Badge variant="destructive">{t("registryCredentials.expired")}</Badge>
    );
  }
  if (status === "expiring_soon") {
    return (
      <Badge variant="secondary">{t("registryCredentials.expiringSoon")}</Badge>
    );
  }
  if (expiresAt) {
    // A future date — formatRelativeAge assumes a past timestamp (it clamps
    // negative deltas to "now"), so render the plain date instead.
    return (
      <span className="text-muted-foreground">
        {t("registryCredentials.expiresOn", {
          date: expiresDate ?? expiresAt,
        })}
      </span>
    );
  }
  return (
    <span className="text-muted-foreground italic">
      {t("registryCredentials.neverExpires")}
    </span>
  );
}

/**
 * Render's "Created by" cell: the creator's avatar at `small` (20 px) and
 * their email, cut short with the whole email as its title. The image is the
 * current member's upload, looked up by email in the roster the page already
 * reads, else their Gravatar, else their monogram; no person known reads "—".
 */
function CreatedBy({ email }: { email: string | null }) {
  const avatarURL = useMemberAvatarURL(email);
  if (!email) {
    return <span className="text-muted-foreground text-sm">—</span>;
  }
  return (
    // The cell's 180 px less its 8 px sides: a table sizes a column by its
    // content, so the content, not the cell, holds the width.
    <span className="flex max-w-[164px] min-w-0 items-center gap-1 text-sm">
      <UserAvatar email={email} imageURL={avatarURL} size="small" />
      <span className="truncate" title={email}>
        {email}
      </span>
    </span>
  );
}
