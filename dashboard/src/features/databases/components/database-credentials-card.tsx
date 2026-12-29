import { useState, useId, type FormEvent, type ReactNode } from "react";
import { Info, Loader2, Plus, TriangleAlert } from "lucide-react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/common/components/ui/dialog";
import { Input } from "@/common/components/ui/input";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { DATASTORE_DOCS_HREF } from "@/common/lib/datastore-plan";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { DatabaseCredentialsTable } from "@/features/databases/components/database-credentials-table";
import { useDatabaseCredentials } from "@/features/databases/hooks/use-access-control";
import { useDatabaseCardGate } from "@/features/databases/hooks/use-database-card-gate";
import {
  MAX_TYPED_CREDENTIAL_USERNAME,
  generatedCredentialUsername,
  isValidPostgresIdentifier,
  reservedRoleMessageKey,
  reservedRoleOwner,
} from "@/features/databases/lib/identifiers";
import { isAvailable, isSuspended } from "@/features/databases/lib/status";
import { NoPermissionCard } from "@/features/capabilities/components/no-permission-card";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import type { DatabaseDetailView } from "@/features/databases/types";

export interface DatabaseCredentialsCardProps {
  database: Pick<DatabaseDetailView, "id" | "name" | "status" | "suspended">;
  /** Called after a credential rotation, to re-read the page (w5/m1056). */
  onChanged: () => void;
}

/** bex's docs on credentials, where Render's description links its own. */
const CREDENTIALS_DOCS_HREF = `${DATASTORE_DOCS_HREF.database}#credentials`;

type Credentials = ReturnType<typeof useDatabaseCredentials>;

/**
 * Render's credentials card on a Postgres's Info page (w6/m1096,
 * docs/render-artifacts/postgres-dashboard.md § Info cards), titled Credential
 * Rotation while it can be used. In the two states Render titles it
 * Credentials (w6/448), it reads no list: a notice until the database is
 * available, a suspended one included, then the no-permission card for a
 * member who may not manage credentials.
 */
export function DatabaseCredentialsCard({
  database,
  onChanged,
}: DatabaseCredentialsCardProps) {
  const { t } = useTranslations();
  const gate = useDatabaseCardGate(
    database.id,
    "manage_credentials",
    isSuspended(database),
  );

  if (!isAvailable(database)) return <CredentialsUntilReadyCard />;
  if (gate.refused) {
    return (
      <NoPermissionCard
        title={t("databases.credentialsUnusableTitle")}
        reason={gate.reason}
      />
    );
  }
  return (
    <CredentialRotationCard
      database={database}
      onChanged={onChanged}
      disabledReason={gate.reason}
    />
  );
}

/** Render's card in place of the credentials until the database is ready. */
function CredentialsUntilReadyCard() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("databases.credentialsUnusableTitle")}</CardTitle>
      </CardHeader>
      <CardContent>
        <Alert role="note">
          <Info aria-hidden="true" />
          <AlertDescription className="text-foreground">
            {t("databases.credentialsUntilReady")}
          </AlertDescription>
        </Alert>
      </CardContent>
    </Card>
  );
}

/**
 * Render's Credential Rotation: its title and description over the
 * credentials. A new one becomes the default and the default can't be deleted
 * (w5/m265); passwords are read through the Connections card, never shown
 * here. The IP allow list is the Networking card's.
 */
function CredentialRotationCard({
  database,
  onChanged,
  disabledReason,
}: DatabaseCredentialsCardProps & { disabledReason: string | undefined }) {
  const { t } = useTranslations();
  const access = useDatabaseCredentials(database.id);
  // The credential Delete asks about. The name outlives the open flag so the
  // dialog keeps it while it fades out.
  const [doomed, setDoomed] = useState("");
  const [confirming, setConfirming] = useState(false);

  // Suspended since the page last read the database: not a failed read.
  if (access.credentialsUntilReady) return <CredentialsUntilReadyCard />;
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("databases.credentialsTitle")}</CardTitle>
        <CardDescription>
          {withNodes(
            {
              credentials: (
                <a
                  href={CREDENTIALS_DOCS_HREF}
                  target="_blank"
                  rel="noreferrer"
                  className="text-foreground underline underline-offset-2"
                >
                  {t("databases.credentialsDescriptionLink")}
                </a>
              ),
            },
            (values) => t("databases.credentialsDescription", values),
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-2">
        {access.credentialsUnread ? (
          <Warning role="alert">{t("databases.credentialsUnread")}</Warning>
        ) : (
          <DatabaseCredentialsTable
            credentials={access.credentials}
            pending={access.credentialsPending}
            disabledReason={disabledReason}
            onDelete={(username) => {
              setDoomed(username);
              setConfirming(true);
            }}
          />
        )}
        <NewDefaultCredential
          access={access}
          databaseName={database.name}
          onCreated={onChanged}
          disabledReason={disabledReason}
        />
        <DeleteCredentialDialog
          access={access}
          username={doomed}
          open={confirming}
          onClose={() => setConfirming(false)}
        />
      </CardContent>
    </Card>
  );
}

/**
 * Render's credential delete confirmation (w6/447, read from its dashboard
 * bundle 2026-12-27): retiring a login breaks every client on it at once, so
 * it asks for `sudo delete <username>`. It closes once the delete is
 * answered, and the hook's toast says how it went.
 */
function DeleteCredentialDialog({
  access,
  username,
  open,
  onClose,
}: {
  access: Credentials;
  username: string;
  open: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const [typed, setTyped] = useState("");
  const phrase = `sudo delete ${username}`;
  const pending = access.deletingCredential;
  const label = t("databases.accessCredentialDelete", { name: username });

  function close() {
    setTyped("");
    onClose();
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !pending) close();
      }}
      title={label}
      description={
        <>
          <span className="block">
            {withNodes(
              {
                deleted: (
                  <strong className="font-semibold text-foreground">
                    {t("databases.accessCredentialDeleteBodyDeleted")}
                  </strong>
                ),
              },
              (values) => t("databases.accessCredentialDeleteBody", values),
            )}
          </span>
          <span className="mt-2 block">
            {t("databases.accessCredentialDeleteImpact")}
          </span>
        </>
      }
      confirmLabel={
        <>
          {pending ? <Loader2 className="animate-spin" /> : null}
          {/* A username takes up to 63 characters, wider than the dialog. */}
          <span className="sm:max-w-80 sm:truncate">{label}</span>
        </>
      }
      confirmDisabled={!sudoCommandMatches(typed, phrase)}
      pending={pending}
      closeOnConfirm={false}
      onConfirm={() => void access.deleteCredential(username).then(close)}
    >
      <SudoCommandField
        id="credential-delete-confirm"
        promptKey="databases.deleteConfirmPrompt"
        phrase={phrase}
        value={typed}
        onValueChange={setTyped}
        hideLabel
        autoFocus
      />
    </ConfirmDialog>
  );
}

/**
 * Render's "+ New default credential" and the New Default Credential dialog
 * it opens (w6/m1093, read from Render's dashboard bundle 2026-12-26): the
 * Blueprint-sync warning, "Give your credential a unique username, like
 * database_user. This is optional.", the username field, Cancel and Create
 * Credential. Nothing is created until Create Credential; a failure keeps the
 * dialog and the typed name, and is said under it (w6/446).
 */
function NewDefaultCredential({
  access,
  databaseName,
  onCreated,
  disabledReason,
}: {
  access: Credentials;
  databaseName: string;
  onCreated: () => void;
  disabledReason: string | undefined;
}) {
  const { t } = useTranslations();
  const problemId = useId();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [refusal, setRefusal] = useState<string | null>(null);
  const pending = access.creatingCredential;

  // A reserved role wedged the database's reconcile (w4/m170); bex-api refuses
  // it too, but say so before the click, naming who reserves it (w6/290).
  // Render's add-user form also takes at most 50 characters, lowercase
  // letters, digits and underscores that start with no digit (w6/446), and
  // refuses a username the list already holds, as bex-api does.
  const typed = name.trim();
  function usernameProblem(): string | null {
    if (typed === "") return null;
    const reservedBy = reservedRoleOwner(typed, "credential");
    if (reservedBy != null) {
      return t(reservedRoleMessageKey[reservedBy], { name: typed });
    }
    if (typed.length > MAX_TYPED_CREDENTIAL_USERNAME) {
      return t("databases.accessCredentialNameTooLong", {
        max: MAX_TYPED_CREDENTIAL_USERNAME,
      });
    }
    if (!isValidPostgresIdentifier(typed)) {
      return t("databases.accessCredentialNameInvalid");
    }
    if (access.credentials.some((c) => c.username === typed)) {
      return t("databases.accessCredentialNameTaken");
    }
    return null;
  }
  const problem = usernameProblem();

  function close() {
    setName("");
    setRefusal(null);
    setOpen(false);
  }

  // The username is optional, as on Render: left blank, one is generated
  // from the database's name, and the new row shows it (w6/197, w6/446).
  // Re-reading the page updates General's User row and remounts Connections
  // on the new defaultUser, so its old URLs (pooled ones too) need a fresh
  // Reveal (w5/m1056).
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (problem != null || pending) return;
    setRefusal(null);
    const refused = await access.createCredential(
      typed || generatedCredentialUsername(databaseName),
    );
    if (refused != null) {
      setRefusal(refused);
      return;
    }
    close();
    onCreated();
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (next) setOpen(true);
        else if (!pending) close();
      }}
    >
      <div>
        <PermissionTooltip reason={disabledReason}>
          <DialogTrigger asChild>
            <Button
              variant="outline"
              size="sm"
              wrap
              disabled={disabledReason !== undefined}
            >
              <Plus />
              {t("databases.accessCredentialAdd")}
            </Button>
          </DialogTrigger>
        </PermissionTooltip>
      </div>
      <DialogContent>
        <form noValidate onSubmit={(event) => void submit(event)}>
          <DialogHeader>
            <DialogTitle>
              {t("databases.accessCredentialCreateTitle")}
            </DialogTitle>
          </DialogHeader>
          <div className="mt-4 space-y-4">
            <Warning>{t("databases.accessCredentialCreateWarning")}</Warning>
            <DialogDescription>
              {withNodes(
                {
                  example: (
                    <code className="font-mono text-foreground">
                      database_user
                    </code>
                  ),
                },
                (values) => t("databases.accessCredentialCreateBody", values),
              )}
            </DialogDescription>
            <Input
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t("databases.accessCredentialNamePlaceholder")}
              aria-label={t("databases.accessCredentialName")}
              aria-invalid={problem != null}
              aria-describedby={problem != null ? problemId : undefined}
              autoComplete="off"
              spellCheck={false}
            />
            {problem != null ? (
              <p
                id={problemId}
                role="alert"
                className="text-sm text-destructive"
              >
                {problem}
              </p>
            ) : null}
            {refusal != null ? (
              <Alert variant="destructive">
                <AlertDescription>{refusal}</AlertDescription>
              </Alert>
            ) : null}
          </div>
          <DialogFooter className="mt-6">
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              onClick={close}
            >
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={pending || problem != null}>
              {pending ? <Loader2 className="animate-spin" /> : null}
              {t("databases.accessCredentialCreateConfirm")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

/** Render's inline warning, in the card and in its dialog. */
function Warning({ role, children }: { role?: "alert"; children: ReactNode }) {
  return (
    <div
      role={role}
      className="flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm"
    >
      <TriangleAlert
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
      />
      <p>{children}</p>
    </div>
  );
}
