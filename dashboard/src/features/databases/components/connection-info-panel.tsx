import { useEffect, useRef, useState, type ReactNode } from "react";
import { Download, Eye, EyeOff, Loader2 } from "lucide-react";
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
import { downloadTextFile } from "@/common/lib/download-file";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { CONVERGING_POLL_INTERVAL_MS } from "@/common/lib/polling";
import { useConnectionInfo } from "@/features/databases/hooks/use-connection-info";
import { useConnectionRevealGate } from "@/features/capabilities/hooks/use-connection-reveal-gate";
import { isAdminOnlyRefusal } from "@/features/capabilities/lib/admin-only";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { CopyButton } from "@/common/components/copy-button";
import {
  ConnectionField,
  ConnectionFieldNote,
} from "@/common/components/connection-field";
import type { ConnectionInfoView } from "@/features/databases/types";
import {
  connectionURLPassword,
  maskSecret,
} from "@/features/databases/lib/mask-secret";
import { DatabaseNetworkingLink } from "@/features/databases/components/database-networking-link";
import { LogicalReplicationNote } from "@/features/databases/components/logical-replication-note";
import { readReplicaPrimaryId } from "@/features/databases/lib/read-replicas";

/**
 * Render's "Connections" panel. The connection strings + password are fetched
 * ONLY when the user clicks Reveal — never on mount (docs/ADR006-bex-api.md §Managed
 * Postgres: the password is the one sensitive field, surfaced on demand). Until
 * then this shows just the button; after, each string gets a copy button and the
 * password is masked behind a show/hide toggle. While pooling is on, the pooled
 * URLs follow the direct ones, as Render's Connections lists its Connection
 * Pool URLs (w6/m1096).
 */
export function ConnectionInfoPanel({
  id,
  isPublic,
  poolerEnabled,
}: {
  id: string;
  /** Whether any IP rule admits external traffic. The API answers an external
   *  URL and a psql command either way, as Render's does (w9-routine/140). */
  isPublic: boolean;
  poolerEnabled: boolean;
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
  const gate = useConnectionRevealGate("database", id);
  const revealed = info !== null;
  // Strings read while the database was private lack what its first IP rule
  // brings: the pooled and replica external URLs, and the server CA until the
  // trusted certificate is served. The operator publishes those hosts just
  // after the rule is saved, so a card still revealed then reads once more.
  const readWhilePublic = useRef(isPublic);
  useEffect(() => {
    if (!isPublic) {
      readWhilePublic.current = false;
      return;
    }
    if (!revealed || gate.disabled || readWhilePublic.current) return;
    const timer = setTimeout(() => {
      readWhilePublic.current = true;
      void reveal();
    }, CONVERGING_POLL_INTERVAL_MS);
    return () => clearTimeout(timer);
  }, [isPublic, revealed, reveal, gate.disabled]);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("databases.connTitle")}</CardTitle>
        <CardDescription>{t("databases.connDescription")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {error ? (
          <Alert variant="destructive">
            <AlertTitle>{t("databases.connErrorTitle")}</AlertTitle>
            <AlertDescription>
              {isAdminOnlyRefusal(error)
                ? t("capabilities.actionAdminOnly")
                : t("databases.connErrorBody")}
            </AlertDescription>
          </Alert>
        ) : null}

        {info ? (
          <div ref={stringsRef} className="space-y-4">
            <RevealedInfo
              id={id}
              info={info}
              isPublic={isPublic}
              poolerEnabled={poolerEnabled}
            />
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                hide();
                focusNext(firstButton);
              }}
            >
              {t("databases.connHide")}
            </Button>
          </div>
        ) : (
          <PermissionTooltip reason={gate.reason}>
            <Button
              ref={revealRef}
              wrap
              onClick={() => {
                readWhilePublic.current = isPublic;
                void reveal();
                focusNext(firstButton);
              }}
              disabled={loading || gate.disabled}
            >
              {loading ? <Loader2 className="animate-spin" /> : <Eye />}
              {t("databases.connReveal")}
            </Button>
          </PermissionTooltip>
        )}
        {/* Logical replication publishes from a primary; a read replica's
            card has no such note (w6/m1158). */}
        {readReplicaPrimaryId(id) ? null : (
          <LogicalReplicationNote databaseId={id} />
        )}
      </CardContent>
    </Card>
  );
}

function RevealedInfo({
  id,
  info,
  isPublic,
  poolerEnabled,
}: {
  id: string;
  info: ConnectionInfoView;
  isPublic: boolean;
  poolerEnabled: boolean;
}) {
  const { t } = useTranslations();
  const copiedText = t("databases.copied");
  const copyErrorText = t("databases.copyError");
  // One toggle governs every place the password appears (w4/586): while it
  // is hidden, the strings show it masked too, as a URL spells it as well
  // (percent-encoded). Copy always copies the full value.
  const [shown, setShown] = useState(false);
  const display = (value: string) =>
    shown
      ? value
      : maskSecret(
          maskSecret(value, info.password),
          connectionURLPassword(value),
        );
  const field = (label: string, value: string) => (
    <ConnectionField
      key={label}
      label={label}
      value={value}
      displayValue={display(value)}
      copiedText={copiedText}
      copyErrorText={copyErrorText}
    />
  );
  // While no IP rule admits external traffic, every external value reads the
  // Connect menu's note instead of a string that cannot connect, as Render's
  // Connections does (w3-routine/288). A read replica follows its Postgres's
  // rules.
  const closedNote = isPublic
    ? null
    : withNodes(
        {
          link: (
            <DatabaseNetworkingLink
              databaseId={readReplicaPrimaryId(id) ?? id}
            />
          ),
        },
        (values) => t("common.datastoreConnectExternalClosed", values),
      );
  const externalField = (label: string, value: string | null) => {
    if (closedNote) {
      return (
        <ConnectionFieldNote key={label} label={label} note={closedNote} />
      );
    }
    return value ? field(label, value) : null;
  };
  return (
    <div className="space-y-4">
      {isPublic ? <CertificateNote state={info.externalCertificate} /> : null}
      <PasswordField
        value={info.password}
        shown={shown}
        onToggle={() => setShown((s) => !s)}
      />
      {field(t("databases.connInternal"), info.internalConnectionString)}
      {externalField(
        t("databases.connExternal"),
        info.externalConnectionString,
      )}
      {externalField(t("databases.connPsql"), info.psqlCommand)}
      {info.readReplicaConnectionStrings.flatMap(
        ({ name, internalConnectionString, externalConnectionString }) => [
          internalConnectionString
            ? field(
                t("databases.connReplicaInternal", { name }),
                internalConnectionString,
              )
            : null,
          externalField(
            t("databases.connReplicaExternal", { name }),
            externalConnectionString,
          ),
        ],
      )}
      {poolerEnabled ? (
        <PooledURLs info={info} field={field} externalField={externalField} />
      ) : null}
      {isPublic && info.serverCaCertificate ? (
        <ServerCAField id={id} pem={info.serverCaCertificate} />
      ) : null}
    </div>
  );
}

/**
 * The pooled URLs, Render's Internal and External Connection Pool URL, and
 * each read replica's own (w6/m458, w6/m467): Render pools every replica of a
 * pooled database. Until the operator publishes the pooler's hosts, a note
 * says it is starting; Hide and Reveal read them again.
 */
function PooledURLs({
  info,
  field,
  externalField,
}: {
  info: ConnectionInfoView;
  field: (label: string, value: string) => ReactNode;
  /** The value, the closed note while external access is off, or nothing. */
  externalField: (label: string, value: string) => ReactNode;
}) {
  const { t } = useTranslations();
  const internal = info.internalConnectionPoolString ?? "";
  const external = info.externalConnectionPoolString ?? "";
  const replicas = info.replicaConnectionPoolStrings ?? [];
  if (!internal && !external && replicas.length === 0) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("databases.connPoolerStarting")}
      </p>
    );
  }
  return (
    <>
      {internal ? field(t("databases.connPooledInternal"), internal) : null}
      {externalField(t("databases.connPooledExternal"), external)}
      {replicas.flatMap(({ name, internal, external }) => [
        internal
          ? field(t("databases.connPooledReplicaInternal", { name }), internal)
          : null,
        externalField(
          t("databases.connPooledReplicaExternal", { name }),
          external,
        ),
      ])}
    </>
  );
}

/**
 * Why the external strings carry sslmode=verify-full and a CA (w4/m357): the
 * publicly trusted certificate is still being issued, or its issuance failed.
 * Nothing once it is trusted, exactly as on Render.
 */
function CertificateNote({ state }: { state?: string }) {
  const { t } = useTranslations();
  if (state !== "pending" && state !== "failed") return null;
  const failed = state === "failed";
  return (
    <Alert>
      <AlertTitle>
        {t(
          failed
            ? "databases.connCertFailedTitle"
            : "databases.connCertPendingTitle",
        )}
      </AlertTitle>
      <AlertDescription>
        {t(
          failed
            ? "databases.connCertFailedBody"
            : "databases.connCertPendingBody",
        )}
      </AlertDescription>
    </Alert>
  );
}

/**
 * The private server CA an external verify-full client must trust (w4/m95).
 * Shown only while the API returns one: a database serving a publicly trusted
 * certificate (w2/m245) needs no download, exactly as on Render.
 * Certificate-only public material: downloading writes exactly the PEM the API
 * returned, and the instructions keep sslmode=verify-full rather than ever
 * suggesting a weaker mode.
 */
function ServerCAField({ id, pem }: { id: string; pem: string }) {
  const { t } = useTranslations();
  const file = `${id}-ca.pem`;
  const download = () => downloadTextFile(file, pem, "application/x-pem-file");
  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between gap-2">
        <span className="text-sm font-medium">
          {t("databases.connCaLabel")}
        </span>
        <Button variant="outline" size="sm" onClick={download}>
          <Download />
          {t("databases.connCaDownload")}
        </Button>
      </div>
      <p className="text-xs text-muted-foreground">
        {t("databases.connCaHelp", { file })}
      </p>
      <div className="overflow-x-auto rounded-md border bg-muted px-3 py-2">
        <code
          className="font-mono text-xs whitespace-pre"
          aria-label={t("databases.connCaSnippet")}
        >
          {`PGSSLROOTCERT="/path/to/${file}"`}
        </code>
      </div>
    </div>
  );
}

/** The password, masked unless shown, with a show/hide toggle + copy. */
function PasswordField({
  value,
  shown,
  onToggle,
}: {
  value: string;
  shown: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-1">
      <div className="flex items-center justify-between gap-2">
        <span className="text-sm font-medium">
          {t("databases.connPassword")}
        </span>
        <div className="flex items-center gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            onClick={onToggle}
            aria-label={
              shown
                ? t("databases.connHidePassword")
                : t("databases.connShowPassword")
            }
          >
            {shown ? <EyeOff /> : <Eye />}
          </Button>
          <CopyButton
            value={value}
            label={t("common.copyField", {
              field: t("databases.connPassword"),
            })}
            successText={t("databases.copied")}
            errorText={t("databases.copyError")}
          />
        </div>
      </div>
      <div className="overflow-x-auto rounded-md border bg-muted px-3 py-2">
        <code className="font-mono text-xs whitespace-pre">
          {shown ? value || "—" : "•".repeat(Math.max(value.length, 8))}
        </code>
      </div>
    </div>
  );
}
