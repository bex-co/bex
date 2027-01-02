import { useId, useRef, useState } from "react";
import { FileUp } from "lucide-react";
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
import { withNodes } from "@/common/lib/i18n-placeholder";
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";
import {
  MAX_DOTENV_FILE_BYTES,
  parseDotenv,
  type DotenvEntry,
} from "@/features/services/lib/dotenv-import";

/**
 * Where the dialog's "docs" link goes. Render's links its page's "Adding in
 * bulk from a .env file"; bex's environment variables page has no such
 * section, so the link opens the page (w4/771).
 */
export const ENV_IMPORT_DOCS_URL = "https://bex.co/docs/platform/secrets";

export function EnvImportDialog({
  open,
  held = false,
  onOpenChange,
  onImport,
}: {
  open: boolean;
  /** Whether the variables may be added is being checked: Add waits for it. */
  held?: boolean;
  onOpenChange: (open: boolean) => void;
  onImport: (entries: DotenvEntry[]) => void;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
        {/* The form's state lives inside the content, which unmounts however
            the dialog closes: each opening starts empty, and a file read
            still in flight then lands nowhere (w4/m222). */}
        <EnvImportForm
          held={held}
          onCancel={() => onOpenChange(false)}
          onImport={(entries) => {
            onImport(entries);
            onOpenChange(false);
          }}
        />
      </DialogContent>
    </Dialog>
  );
}

function EnvImportForm({
  held,
  onCancel,
  onImport,
}: {
  held: boolean;
  onCancel: () => void;
  onImport: (entries: DotenvEntry[]) => void;
}) {
  const { t } = useTranslations();
  const inputRef = useRef<HTMLInputElement>(null);
  const errorId = useId();
  const [text, setText] = useState("");
  // Render's parser skips a line it cannot read, so only text with no
  // assignment at all is refused, with Render's "Invalid .env file" (w4/m739).
  const [errorLine, setErrorLine] = useState<"parse" | "file" | null>(null);
  // The latest file choice or text edit owns the preview. File.text cannot be
  // aborted, so a read that completes after a newer choice or edit is ignored
  // rather than overwriting it (w4/m222).
  const generation = useRef(0);
  const [reading, setReading] = useState(false);

  function supersede() {
    generation.current += 1;
    setReading(false);
  }

  function submit() {
    // The latest file choice owns what is imported: never commit the previous
    // preview while its replacement is being read, or after it failed.
    if (held || reading || errorLine === "file") return;
    const entries = parseDotenv(text);
    if (entries.length === 0) setErrorLine("parse");
    else onImport(entries);
  }

  async function chooseFile(file: File | undefined) {
    if (!file) return;
    supersede();
    if (file.size > MAX_DOTENV_FILE_BYTES) {
      setErrorLine("file");
      return;
    }
    const read = generation.current;
    setReading(true);
    try {
      const contents = await file.text();
      if (read !== generation.current) return;
      setText(contents);
      setErrorLine(null);
    } catch {
      if (read !== generation.current) return;
      setErrorLine("file");
    } finally {
      if (read === generation.current) setReading(false);
    }
  }

  return (
    <>
      <DialogHeader>
        <DialogTitle>{t("services.envImportTitle")}</DialogTitle>
        <DialogDescription>
          {withNodes(
            {
              docs: (
                <a
                  href={ENV_IMPORT_DOCS_URL}
                  target="_blank"
                  rel="noreferrer"
                  className={INLINE_LINK_CLASS}
                >
                  {t("services.envImportDocsLink")}
                </a>
              ),
            },
            (values) => t("services.envImportDescription", values),
          )}
        </DialogDescription>
      </DialogHeader>
      <Textarea
        value={text}
        onChange={(event) => {
          supersede();
          setText(event.target.value);
          setErrorLine(null);
        }}
        onKeyDown={(event) => {
          if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
            event.preventDefault();
            submit();
          }
        }}
        className="min-h-56 font-mono text-sm"
        aria-label={t("services.envImportTextLabel")}
        aria-invalid={errorLine != null}
        aria-describedby={errorLine != null ? errorId : undefined}
        aria-busy={reading || undefined}
        placeholder={t("services.envImportPlaceholder")}
        autoFocus
      />
      {reading ? (
        <p className="text-muted-foreground text-sm" role="status">
          {t("services.envImportReading")}
        </p>
      ) : errorLine != null ? (
        <p id={errorId} className="text-destructive text-sm" role="alert">
          {errorLine === "file"
            ? t("services.envImportFileError")
            : t("services.envImportInvalid")}
        </p>
      ) : null}
      <input
        ref={inputRef}
        hidden
        type="file"
        accept=".env,text/plain"
        onChange={(event) => {
          void chooseFile(event.target.files?.[0]);
          event.target.value = "";
        }}
      />
      <DialogFooter className="flex-col-reverse gap-2 sm:flex-row sm:justify-between">
        <Button
          type="button"
          variant="outline"
          onClick={() => inputRef.current?.click()}
        >
          <FileUp /> {t("services.envImportChooseFile")}
        </Button>
        <div className="flex flex-col-reverse gap-2 sm:flex-row">
          <Button type="button" variant="outline" onClick={onCancel}>
            {t("services.envCancel")}
          </Button>
          <Button
            type="button"
            disabled={held || !text.trim() || reading || errorLine === "file"}
            onClick={submit}
          >
            {t("services.envImportAdd")}
          </Button>
        </div>
      </DialogFooter>
    </>
  );
}
