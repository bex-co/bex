import { useState } from "react";
import { AlertCircle } from "lucide-react";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/common/components/ui/sheet";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { LocalDateTime } from "@/common/components/local-time";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspaceSubjectLabel } from "@/common/hooks/use-workspace-subject-label";
import {
  useSandboxGroupCredentialVersions,
  type SandboxGroupCredential,
} from "@/features/sandbox-groups/hooks/use-sandbox-group-credentials";
import {
  CREDENTIAL_INJECTION_LABEL,
  CREDENTIAL_TEMPLATE_PLACEHOLDER,
  toInjectionType,
} from "@/features/sandbox-groups/lib/credential-presets";
import { CredentialVersionsSkeleton } from "@/features/sandbox-groups/components/sandbox-group-skeletons";
import { CredentialDetailRows } from "@/features/sandbox-groups/components/traffic-rule-dialog";

export interface CredentialHistorySheetProps {
  sandboxGroupId: string;
  ownerId?: string | null;
  credential: SandboxGroupCredential;
  /** Admin (`can_manage`), as only Render's manage-secrets caller restores. */
  canRestore: boolean;
  onClose: () => void;
  /** Restored: the page reads the list again and says so. */
  onRestored: () => void;
  onRestore: (
    credentialId: string,
    versionId: number,
  ) => Promise<string | null>;
}

/** What bex-api answers for an author it cannot name. */
const UNKNOWN_AUTHOR = "unknown";

/** Who saved a version: a member's email, or the id of one who has left. */
function VersionAuthor({ subject }: { subject: string }) {
  const { t } = useTranslations();
  const author = useWorkspaceSubjectLabel(
    subject,
    subject === UNKNOWN_AUTHOR
      ? t("sandboxGroups.credVersionAuthorUnknown")
      : null,
  );
  return <>{author}</>;
}

/**
 * Render's version history (w6/m865, docs/render-artifacts/sandbox-groups.md
 * § Credentials): a side sheet with the rule's configuration in Render's rows
 * of 2026-12-22 (Host name, Methods, Paths, Injection, Value template,
 * w6/m1161), then its retained versions, newest first, each restorable but
 * the current one by a caller who manages secrets, after "Restore version N?".
 */
export function CredentialHistorySheet({
  sandboxGroupId,
  ownerId,
  credential,
  canRestore,
  onClose,
  onRestored,
  onRestore,
}: CredentialHistorySheetProps) {
  const { t } = useTranslations();
  const [target, setTarget] = useState<number | null>(null);
  const [restoring, setRestoring] = useState(false);
  const [restoreError, setRestoreError] = useState("");
  const { versions, loading, error, refetch } =
    useSandboxGroupCredentialVersions(sandboxGroupId, credential.id, ownerId);
  const currentId = credential.version.id;

  const restore = async () => {
    if (target === null || restoring) return;
    setRestoring(true);
    setRestoreError("");
    const failure = await onRestore(credential.id, target);
    setRestoring(false);
    if (failure) {
      setRestoreError(failure);
      return;
    }
    setTarget(null);
    onRestored();
  };

  const { injection } = credential;
  const rows = [
    [t("sandboxGroups.credHostName"), credential.domain],
    [
      t("sandboxGroups.credMethods"),
      credential.methods.join(", ") || t("sandboxGroups.credAllMethods"),
    ],
    [
      t("sandboxGroups.credPaths"),
      credential.paths.join(", ") || t("sandboxGroups.credAllPaths"),
    ],
    [
      t("sandboxGroups.credInjection"),
      [
        t(CREDENTIAL_INJECTION_LABEL[toInjectionType(injection.type)]),
        injection.name,
      ]
        .filter(Boolean)
        .join(" · "),
    ],
    [
      t("sandboxGroups.credTemplate"),
      injection.template ?? CREDENTIAL_TEMPLATE_PLACEHOLDER,
      true,
    ],
  ] as const;

  return (
    <>
      <Sheet open onOpenChange={(open) => !open && !restoring && onClose()}>
        {/* Render names the sheet "History for <id>" over its id title. */}
        <SheetContent
          aria-label={t("sandboxGroups.credHistoryLabel", {
            id: credential.id,
          })}
          aria-labelledby={undefined}
          className="w-full overflow-y-auto sm:max-w-md"
        >
          <SheetHeader>
            <SheetTitle className="pr-6 [overflow-wrap:anywhere]">
              {credential.id}
            </SheetTitle>
            <SheetDescription>
              {t("sandboxGroups.credHistoryDescription")}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-6 px-4 pb-6">
            <CredentialDetailRows rows={rows} className="text-xs" />
            {loading ? (
              <CredentialVersionsSkeleton />
            ) : error && versions.length === 0 ? (
              <div className="space-y-3">
                <Alert variant="destructive">
                  <AlertCircle className="size-4" />
                  <AlertDescription>
                    {t("sandboxGroups.credHistoryError")}
                  </AlertDescription>
                </Alert>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => void refetch()}
                >
                  {t("common.tryAgain")}
                </Button>
              </div>
            ) : (
              <section className="space-y-3">
                <h3 className="text-sm font-semibold">
                  {t("sandboxGroups.credVersionsHeading")}
                </h3>
                <p className="text-muted-foreground text-xs">
                  {t("sandboxGroups.credVersionsHelp")}
                </p>
                {versions.length === 0 ? (
                  <p className="text-sm">{t("sandboxGroups.credNoVersions")}</p>
                ) : null}
                {versions.map((v) => (
                  <div
                    key={v.id}
                    data-version={v.id}
                    className="text-muted-foreground space-y-2 border-t pt-4 text-xs"
                  >
                    <div className="flex items-center justify-between gap-4">
                      <span className="text-foreground text-sm">
                        {v.id === currentId
                          ? t("sandboxGroups.credVersionCurrent", {
                              version: v.id,
                            })
                          : t("sandboxGroups.credVersion", { version: v.id })}
                      </span>
                      {canRestore && v.id !== currentId ? (
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => {
                            setRestoreError("");
                            setTarget(v.id);
                          }}
                        >
                          {t("sandboxGroups.credRestoreVersion", {
                            version: v.id,
                          })}
                        </Button>
                      ) : null}
                    </div>
                    <p className="[overflow-wrap:anywhere]">
                      {v.updatedAt ? (
                        <LocalDateTime value={v.updatedAt} />
                      ) : null}
                      {v.updatedBy ? (
                        <>
                          {" · "}
                          <VersionAuthor subject={v.updatedBy} />
                        </>
                      ) : null}
                    </p>
                    {v.fingerprint ? (
                      <p className="font-mono break-all">
                        {t("sandboxGroups.credFingerprint", {
                          fingerprint: v.fingerprint,
                        })}
                      </p>
                    ) : null}
                    {v.restoredFromVersionId != null ? (
                      <p>
                        {t("sandboxGroups.credRestoredFrom", {
                          version: v.restoredFromVersionId,
                        })}
                      </p>
                    ) : null}
                  </div>
                ))}
              </section>
            )}
          </div>
        </SheetContent>
      </Sheet>

      <ConfirmDialog
        open={target !== null}
        onOpenChange={(open) => {
          if (!open && !restoring) setTarget(null);
        }}
        title={t("sandboxGroups.credRestoreTitle", { version: target ?? "" })}
        description={t("sandboxGroups.credRestoreBody", { id: credential.id })}
        confirmLabel={t("sandboxGroups.credRestoreConfirm")}
        destructive={false}
        pending={restoring}
        closeOnConfirm={false}
        onConfirm={() => void restore()}
      >
        {restoreError ? (
          <Alert variant="destructive" role="alert">
            <AlertCircle className="size-4" />
            <AlertDescription>{restoreError}</AlertDescription>
          </Alert>
        ) : null}
      </ConfirmDialog>
    </>
  );
}
