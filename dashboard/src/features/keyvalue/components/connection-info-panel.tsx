import { useRef, useState } from "react";
import { Eye, Loader2 } from "lucide-react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { DATASTORE_DOCS_HREF } from "@/common/lib/datastore-plan";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { useConnectionInfo } from "@/features/keyvalue/hooks/use-connection-info";
import { useEnableKeyValueInternalAuth } from "@/features/keyvalue/hooks/use-enable-key-value-internal-auth";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { useConnectionRevealGate } from "@/features/capabilities/hooks/use-connection-reveal-gate";
import { isAdminOnlyRefusal } from "@/features/capabilities/lib/admin-only";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import {
  ConnectionField,
  ConnectionFieldNote,
} from "@/common/components/connection-field";
import type { KeyValueConnectionInfoView } from "@/features/keyvalue/types";

/** How to move every client to the password first, where Render's dialog links
 *  its own steps (w6/521). */
const INTERNAL_AUTH_DOCS_HREF = `${DATASTORE_DOCS_HREF.keyvalue}#internal-authentication`;

/**
 * Render's "Connections" panel for a Key Value store. The connection strings
 * are fetched ONLY when the user clicks Reveal — never on mount
 * (docs/ADR021-keyvalue-management.md: the password lives inside the `redis://` URI
 * itself, so the whole string is the sensitive field; nothing is fetched or
 * rendered until the user asks). Until then this shows just the button; after,
 * each string gets its own copy button. Unlike databases' panel there is no
 * standalone password field to further mask — mirrors
 * `databases/connection-info-panel` minus its PasswordField.
 */
export function ConnectionInfoPanel({
  id,
  name,
  internalAuth,
  isPublic,
  externalCertificate,
  closedNote,
}: {
  id: string;
  name: string;
  internalAuth: boolean;
  /** Whether external access is enabled. The external URL is answered from
   *  the create, as on Render (w9/m521), for a private store too (w9/134);
   *  externalCertificate says whether its TLS listener accepts connections
   *  yet. */
  isPublic: boolean;
  /** The store's polled certificate state, newer than the one revealed with
   *  the strings. */
  externalCertificate?: string | null;
  /** Set while neither URL connects (a suspended or restarting store): shown under the
   *  strings, in place of any certificate note. */
  closedNote?: string;
}) {
  const { t } = useTranslations();
  const { info, loading, error, reveal, hide } = useConnectionInfo(id);
  // Reveal and the strings replace each other: the keyboard goes to the
  // strings' first button, and back to Reveal.
  const stringsRef = useRef<HTMLDivElement>(null);
  const revealRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  const firstButton = () =>
    stringsRef.current?.querySelector("button") ?? revealRef.current;
  // Revealing the strings, which carry the password, is the same rule as the
  // header's Connect (w9/m84, w4/m594).
  const gate = useConnectionRevealGate("keyValue", id);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("keyvalue.connTitle")}</CardTitle>
        <CardDescription>{t("keyvalue.connDescription")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {error ? (
          <Alert variant="destructive">
            <AlertTitle>{t("keyvalue.connErrorTitle")}</AlertTitle>
            <AlertDescription>
              {isAdminOnlyRefusal(error)
                ? t("capabilities.actionAdminOnly")
                : t("keyvalue.connErrorBody")}
            </AlertDescription>
          </Alert>
        ) : null}

        <InternalAuthSection id={id} name={name} enabled={internalAuth} />

        {info ? (
          <div ref={stringsRef} className="space-y-4">
            <RevealedInfo
              info={info}
              isPublic={isPublic}
              externalCertificate={externalCertificate}
              closed={closedNote !== undefined}
            />
            {closedNote ? (
              <p className="text-sm text-muted-foreground">{closedNote}</p>
            ) : null}
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                hide();
                focusNext(firstButton);
              }}
            >
              {t("keyvalue.connHide")}
            </Button>
          </div>
        ) : (
          <PermissionTooltip reason={gate.reason}>
            <Button
              ref={revealRef}
              wrap
              onClick={() => {
                void reveal();
                focusNext(firstButton);
              }}
              disabled={loading || gate.disabled}
            >
              {loading ? <Loader2 className="animate-spin" /> : <Eye />}
              {t("keyvalue.connReveal")}
            </Button>
          </PermissionTooltip>
        )}
      </CardContent>
    </Card>
  );
}

// Render's Info → Connections control: internal connections need no password
// until it is enabled, and enabling cannot be undone, so it asks for Render's
// command first (w6/491). Render warns of a restart there; bex restarts only
// the proxy in front of the store, which closes the open connections (ADR021).
function InternalAuthSection({
  id,
  name,
  enabled,
}: {
  id: string;
  name: string;
  enabled: boolean;
}) {
  const { t } = useTranslations();
  const { enable, loading } = useEnableKeyValueInternalAuth();
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const phrase = `sudo enable internal authentication on ${name}`;
  const label = t("keyvalue.internalAuthEnable");
  const capabilities = useCapabilities();
  const reasonKey = capabilities.reasonKey("can_create");
  // Whether internal clients need the password is the store's access control,
  // which a protected environment keeps to Admins as it keeps the IP rules:
  // one verb decides both (w36/m982). Enabling reads its own projection row
  // (#633 split), because it meets the dunning gate while auth is off, where
  // withdrawing external access through the allow list stays open.
  const adminOnly = useAdminOnlyActions("keyValue", id);
  const reason = reasonKey ? t(reasonKey) : adminOnly("enable_internal_auth");
  if (enabled) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("keyvalue.internalAuthOn")}
      </p>
    );
  }
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <p className="text-sm text-muted-foreground">
        {t("keyvalue.internalAuthOff")}
      </p>
      <PermissionTooltip reason={reason}>
        <Button
          variant="outline"
          size="sm"
          wrap
          onClick={() => setOpen(true)}
          disabled={loading || !capabilities.canCreate || reason != null}
        >
          {label}
        </Button>
      </PermissionTooltip>
      <ConfirmDialog
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) setTyped("");
        }}
        title={label}
        description={
          <>
            <span className="block">
              {t("keyvalue.internalAuthConfirmBody")}
            </span>
            <span className="mt-2 block">
              {withNodes(
                {
                  breaks: (
                    <strong className="font-semibold text-foreground">
                      {t("keyvalue.internalAuthConfirmBreaks")}
                    </strong>
                  ),
                  steps: (
                    <a
                      href={INTERNAL_AUTH_DOCS_HREF}
                      target="_blank"
                      rel="noreferrer"
                      className="text-foreground underline underline-offset-2"
                    >
                      {t("keyvalue.internalAuthConfirmSteps")}
                    </a>
                  ),
                },
                (values) => t("keyvalue.internalAuthConfirmPrevent", values),
              )}
            </span>
            <span className="mt-2 block">
              {t("keyvalue.internalAuthConfirmReconnect")}
            </span>
          </>
        }
        confirmLabel={label}
        confirmDisabled={!sudoCommandMatches(typed, phrase)}
        pending={loading}
        onConfirm={() => void enable(id, name)}
      >
        <SudoCommandField
          id="kv-internal-auth-confirm"
          promptKey="keyvalue.confirmSuspendPrompt"
          phrase={phrase}
          value={typed}
          onValueChange={setTyped}
          hideLabel
        />
      </ConfirmDialog>
    </div>
  );
}

function RevealedInfo({
  info,
  isPublic,
  externalCertificate,
  closed,
}: {
  info: KeyValueConnectionInfoView;
  isPublic: boolean;
  externalCertificate?: string | null;
  closed: boolean;
}) {
  const { t } = useTranslations();
  const copiedText = t("keyvalue.copied");
  const copyErrorText = t("keyvalue.copyError");
  const internal = (
    <ConnectionField
      label={t("keyvalue.connInternal")}
      value={info.internalConnectionString}
      copiedText={copiedText}
      copyErrorText={copyErrorText}
    />
  );
  // A private store's API answer carries the external URL and a CLI command
  // over it, as Render's does (w9/134), but its endpoint admits nothing. Like
  // Render's Connections section, both fields say so instead of offering a
  // string that cannot connect.
  if (!isPublic) {
    const notAllowed = t("keyvalue.connExternalUnavailable");
    return (
      <div className="space-y-4">
        {internal}
        <ConnectionFieldNote
          label={t("keyvalue.connExternal")}
          note={notAllowed}
        />
        <ConnectionFieldNote label={t("keyvalue.connCli")} note={notAllowed} />
      </div>
    );
  }
  // A public store's endpoint that is not open yet: its URL is shown with a
  // note saying whether the certificate is still issuing or failed. An older
  // bex-api withheld the URL until then (w8/237): the note stands alone.
  // Not while the store is closed, whose own note stands under the strings.
  // Strings revealed then still read "pending" once it is back, so the polled
  // state settles an open endpoint (w3-routine/284).
  const certificate =
    externalCertificate === "publiclyTrusted"
      ? externalCertificate
      : info.externalCertificate;
  const notOpen =
    !closed &&
    (certificate === "pending" ||
      certificate === "failed" ||
      !info.externalConnectionString);
  const notOpenNote = notOpen ? (
    <p className="text-sm text-muted-foreground">
      {t(
        certificate === "failed"
          ? "keyvalue.connExternalFailed"
          : "keyvalue.connExternalPending",
      )}
    </p>
  ) : null;
  return (
    <div className="space-y-4">
      {internal}
      {info.externalConnectionString ? (
        <div className="space-y-2">
          <ConnectionField
            label={t("keyvalue.connExternal")}
            value={info.externalConnectionString}
            copiedText={copiedText}
            copyErrorText={copyErrorText}
          />
          {notOpenNote}
        </div>
      ) : (
        notOpenNote
      )}
      <ConnectionField
        label={t("keyvalue.connCli")}
        value={info.cliCommand}
        copiedText={copiedText}
        copyErrorText={copyErrorText}
      />
    </div>
  );
}
