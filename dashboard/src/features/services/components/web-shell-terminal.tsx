import { useCallback } from "react";
import {
  ReconnectingShellTerminal,
  type ShellReconnectCopy,
} from "@/common/components/shell-terminal";
import { useTranslations } from "@/common/hooks/use-translations";
import { adminOnlyErrorMessage } from "@/features/capabilities/lib/admin-only";
import {
  ShellUnavailableError,
  useShellSession,
} from "@/features/services/hooks/use-shell-session";

/** The gateway's reason for an instance that is gone. */
const INSTANCE_GONE = "instance_gone";

/**
 * A service's Shell words: Render's status bar (w1/m692) with its lines for
 * an image with no /bin/sh and a shell that couldn't start (w1/174), and the
 * reasons the gateway ends a session for good with (w4/m352). Its other
 * reasons, such as an instance that stopped or the gateway's drain bound, try
 * again.
 */
const SERVICE_SHELL_COPY: ShellReconnectCopy = {
  connecting: "services.shellConnecting",
  connected: "services.shellConnected",
  reconnecting: "services.shellReconnecting",
  disconnected: "services.shellDisconnected",
  exited: "services.shellExited",
  exitedWithCode: "services.shellExitedWithCode",
  noShell: "services.shellNoShell",
  couldntStart: "services.shellErrorGeneric",
  startNew: "services.shellStartNew",
  finalReasons: {
    revoked: "services.shellEndRevoked",
    suspended: "services.shellEndSuspended",
    ineligible: "services.shellEndIneligible",
  },
};

/**
 * A service's Browser Web Shell terminal (w2/m55, docs/ADR035-ssh.md
 * § Browser Web Shell): the shared terminal over the service's
 * `createShellSession` ticket, on one instance, which reconnects by itself as
 * Render's does (w1/m692). With none listed it names none, as Render's does,
 * and the server opens one or says why it can't. `maximized` and
 * `onRefusedChange` are the terminal's own (w1/m763).
 */
export function WebShellTerminal({
  serviceId,
  instanceId,
  onInstanceGone,
  onRefusedChange,
  maximized = false,
}: {
  serviceId: string;
  instanceId?: string;
  /** The instance is gone: the shell could not open on it, or it stopped. */
  onInstanceGone?: (instanceId: string) => void;
  /** Its ticket mint was refused, or a new shell is tried after that. */
  onRefusedChange?: (refused: boolean) => void;
  maximized?: boolean;
}) {
  const { t } = useTranslations();
  const { createShellSession } = useShellSession();
  const mint = useCallback(
    () => createShellSession(serviceId, instanceId),
    [createShellSession, serviceId, instanceId],
  );
  // A refusal names its own blocker (suspended, Free, a first deploy not yet
  // live; w4/506): show that sentence, not generic copy (w4/m352). A protected
  // environment's refusal of a non-Admin reads as Render's admin-only reason
  // (w4/728).
  const mintErrorMessage = useCallback(
    (err: unknown) =>
      err instanceof ShellUnavailableError
        ? t("services.shellErrorUnavailable")
        : adminOnlyErrorMessage(err, t("services.shellErrorGeneric"), t),
    [t],
  );
  return (
    <ReconnectingShellTerminal
      mint={mint}
      mintErrorMessage={mintErrorMessage}
      copy={SERVICE_SHELL_COPY}
      maximized={maximized}
      onRefusedChange={onRefusedChange}
      onEnd={(reason) => {
        if (reason === INSTANCE_GONE && instanceId) {
          onInstanceGone?.(instanceId);
        }
      }}
    />
  );
}
