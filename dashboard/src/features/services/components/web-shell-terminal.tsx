import { CircleAlert } from "lucide-react";
import { useCallback } from "react";
import {
  ReconnectingShellTerminal,
  type ShellReconnectCopy,
} from "@/common/components/shell-terminal";
import { useTranslations } from "@/common/hooks/use-translations";
import { isForbiddenError, relayableReason } from "@/common/lib/graphql-error";
import { isAdminOnlyRefusal } from "@/features/capabilities/lib/admin-only";
import { ShellPermissionBlock } from "@/features/services/components/shell-refusal";
import {
  ShellUnavailableError,
  useShellSession,
} from "@/features/services/hooks/use-shell-session";

/** The gateway's reason for an instance that is gone. */
const INSTANCE_GONE = "instance_gone";

/**
 * The gateway's reasons for a session whose access ended (w4/m352): the
 * caller's, or the service's by a suspension or a plan or type change.
 * They try again, as any other reason does under Render's rule, and the
 * page reads the shell decision and the service again (w1/203).
 */
const ACCESS_ENDS: ReadonlySet<string> = new Set([
  "revoked",
  "suspended",
  "ineligible",
]);

/**
 * A service's Shell words: Render's status bar (w1/m692), with its lines for
 * an image with no /bin/sh and a shell that couldn't start (w1/174).
 */
const SERVICE_SHELL_COPY: ShellReconnectCopy = {
  reconnecting: "services.shellReconnecting",
  disconnected: "services.shellDisconnected",
  exited: "services.shellExited",
  exitedWithCode: "services.shellExitedWithCode",
  noShell: "services.shellNoShell",
  couldntStart: "services.shellErrorGeneric",
  startNew: "services.shellStartNew",
};

/** bex-api refused the caller: Render's `forbidden`, a 403. */
function forbidden(err: unknown): boolean {
  return isForbiddenError(err) || isAdminOnlyRefusal(err);
}

/**
 * A refused ticket mint, in the terminal's place, as Render's Shell shows a
 * failed `startShell` (w1/203). A refused caller, a protected environment's
 * included, reads Render's permission block saying they may not open a shell
 * here (w1/253). Otherwise it is Render's sentence, over the server's reason
 * as "Error: {message}" when it gives one (w4/506). Render's pointer to its
 * community forum has no bex counterpart.
 */
function ShellMintRefusal({ error }: { error: unknown }) {
  const { t } = useTranslations();
  if (forbidden(error)) {
    return (
      <ShellPermissionBlock
        testId="web-shell-mint-refused"
        message={t("services.shellRefusedForbidden")}
      />
    );
  }
  const reason =
    error instanceof ShellUnavailableError
      ? t("services.shellErrorUnavailable")
      : relayableReason(error);
  return (
    <div
      data-testid="web-shell-mint-refused"
      className="absolute inset-0 flex items-center justify-center overflow-y-auto p-4"
    >
      <div className="max-w-sm space-y-4 text-center text-sm text-neutral-200">
        <p>{t("services.shellRefusedGeneric")}</p>
        {reason ? (
          <p className="flex items-start justify-center gap-2 text-left text-red-400">
            <CircleAlert className="mt-0.5 size-4 shrink-0" aria-hidden />
            <span>{t("services.shellRefusedError", { message: reason })}</span>
          </p>
        ) : null}
      </div>
    </div>
  );
}

const shellMintRefusal = (error: unknown) => <ShellMintRefusal error={error} />;

/**
 * A service's Browser Web Shell terminal (w2/m55, docs/ADR035-ssh.md
 * § Browser Web Shell): the shared terminal over the service's
 * `createShellSession` ticket, on one instance, which reconnects by itself as
 * Render's does (w1/m692). With none listed it names none, as Render's does,
 * and the server opens one or says why it can't. `maximized` is the
 * terminal's own (w1/m763).
 */
export function WebShellTerminal({
  serviceId,
  instanceId,
  onInstanceGone,
  onAccessEnded,
  onRefused,
  maximized = false,
  ephemeral = false,
}: {
  serviceId: string;
  instanceId?: string;
  /** The instance is gone: the shell could not open on it, or it stopped. */
  onInstanceGone?: (instanceId: string) => void;
  /** The gateway ended the session because access to it ended. */
  onAccessEnded?: () => void;
  /** Its ticket mint was refused, which no try repeats. */
  onRefused?: () => void;
  maximized?: boolean;
  /** Cron job temporary shell: stop after 1 failed start instead of auto-re-minting. */
  ephemeral?: boolean;
}) {
  const { createShellSession } = useShellSession();
  const mint = useCallback(
    () => createShellSession(serviceId, instanceId),
    [createShellSession, serviceId, instanceId],
  );
  return (
    <ReconnectingShellTerminal
      mint={mint}
      refusal={shellMintRefusal}
      copy={SERVICE_SHELL_COPY}
      maximized={maximized}
      ephemeral={ephemeral}
      onRefused={onRefused}
      onEnd={(reason) => {
        if (reason === INSTANCE_GONE && instanceId) {
          onInstanceGone?.(instanceId);
        } else if (ACCESS_ENDS.has(reason)) {
          onAccessEnded?.();
        }
      }}
    />
  );
}
