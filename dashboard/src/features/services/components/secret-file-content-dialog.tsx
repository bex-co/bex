import { useEffect, useId, useRef, useState } from "react";
import { Loader2 } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Button } from "@/common/components/ui/button";
import { Textarea } from "@/common/components/ui/textarea";
import { useTranslations } from "@/common/hooks/use-translations";
import { adminOnlyErrorMessage } from "@/features/capabilities/lib/admin-only";

export function SecretFileContentDialog({
  open,
  name,
  content,
  unread = false,
  disabled = false,
  held = false,
  readOnly = false,
  reveal,
  description,
  onOpenChange,
  onSave,
}: {
  open: boolean;
  name: string;
  content: string | null;
  /**
   * An uploaded file too large to read (w4/804): its contents are empty here,
   * and the dialog says why.
   */
  unread?: boolean;
  disabled?: boolean;
  /**
   * Whether the contents may be changed is being checked: they can still be
   * typed, once they are here to type into, and Done waits.
   */
  held?: boolean;
  /** Read-only viewer (e.g. a service's linked environment group, w35/m1084):
   *  contents stay selectable and scrollable, with Done alone and no edits. */
  readOnly?: boolean;
  /** Where the file is available; omitted, the /etc/secrets sentence. */
  description?: string;
  /** Reads a saved file's contents; null when it could not. */
  reveal?: () => Promise<string | null>;
  onOpenChange: (open: boolean) => void;
  onSave?: (content: string, changed: boolean) => void;
}) {
  const { t } = useTranslations();
  const [revealed, setRevealed] = useState<string | null>(null);
  const [edited, setEdited] = useState<string | null>(null);
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const error = errorMessage != null;
  // The contents as staged or saved: the caller's once it holds them.
  const initial = content ?? revealed;
  const value = edited ?? initial ?? "";
  const loading = initial == null && !error && Boolean(reveal);
  const unreadID = useId();
  const errorID = useId();

  // Once per opening: the caller's function is new on each of its renders, and
  // a failed read is not asked again behind the message that says it failed.
  const asked = useRef(false);
  useEffect(() => {
    if (!open || content != null || !reveal || asked.current) return;
    asked.current = true;
    void reveal().then(
      (read) =>
        read == null
          ? setErrorMessage(t("services.secretFileRevealError"))
          : setRevealed(read),
      (err: unknown) =>
        setErrorMessage(
          adminOnlyErrorMessage(err, t("services.secretFileRevealError"), t),
        ),
    );
  }, [content, open, reveal, t]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>
            {t("services.secretFileContentDialogTitle", { name })}
          </DialogTitle>
          <DialogDescription>
            {description ?? t("services.secretFileContentDialogDescription")}
          </DialogDescription>
        </DialogHeader>
        {loading ? (
          // The placeholder reserves the editor's fixed h-64 region so the
          // dialog and its footer don't move when the read settles.
          <div
            data-slot="secret-file-content-pending"
            className="text-muted-foreground flex h-64 items-center justify-center gap-2 text-sm"
          >
            <Loader2 className="animate-spin" />{" "}
            {t("services.secretFileLoadingContent")}
          </div>
        ) : readOnly && error ? null : (
          <>
            {unread ? (
              <p id={unreadID} className="text-muted-foreground text-sm">
                {t("services.secretFileUnreadContent")}
              </p>
            ) : null}
            <Textarea
              value={value}
              readOnly={readOnly || (held && initial == null && edited == null)}
              disabled={!readOnly && disabled}
              onChange={(event) => {
                if (!readOnly) setEdited(event.target.value);
              }}
              // Fixed sizing (Textarea defaults to content) keeps long files
              // scrolling inside the editor instead of growing the dialog.
              className="field-sizing-fixed h-64 font-mono text-sm"
              aria-label={t("services.secretFileColContent")}
              aria-describedby={
                [unread && unreadID, error && errorID]
                  .filter(Boolean)
                  .join(" ") || undefined
              }
              aria-invalid={error}
              autoFocus
            />
          </>
        )}
        {errorMessage ? (
          <p id={errorID} className="text-destructive text-sm" role="alert">
            {errorMessage}
          </p>
        ) : null}
        <DialogFooter>
          {readOnly ? (
            <Button type="button" onClick={() => onOpenChange(false)}>
              {t("services.secretFileContentDone")}
            </Button>
          ) : (
            <>
              <Button variant="outline" onClick={() => onOpenChange(false)}>
                {t("services.envCancel")}
              </Button>
              <Button
                disabled={loading || error || disabled || held}
                onClick={() => {
                  if (disabled || held) return;
                  onSave?.(value, value !== (initial ?? ""));
                  onOpenChange(false);
                }}
              >
                {t("services.secretFileContentDone")}
              </Button>
            </>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
