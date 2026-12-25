import { useCallback, useState } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import { Play } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  ShellTerminal,
  type ShellTerminalCopy,
  type ShellTicket,
} from "@/common/components/shell-terminal";
import {
  type Translate,
  useTranslations,
} from "@/common/hooks/use-translations";
import {
  graphQLErrorExtensions,
  hasGraphQLErrorCode,
  isForbiddenError,
  isNotFoundError,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import {
  CreateSandboxShellSessionDocument,
  SandboxGroupShellPermissionDocument,
} from "@/graphql/definitions";
import { PermissionLevel } from "@/graphql/schema-types";
import type { SandboxRow } from "@/features/sandbox-group-pages/hooks/use-group-pages";

/** The Shell's words: Render's sandbox Shell strings (w8-routine/m991). */
const SANDBOX_SHELL_COPY: ShellTerminalCopy = {
  connecting: "sandboxGroupPages.shellConnecting",
  connected: "sandboxGroupPages.shellConnected",
  closed: "sandboxGroupPages.shellExited",
  errorStatus: "sandboxGroupPages.shellCouldNotStart",
  ended: "sandboxGroupPages.shellDisconnected",
  reconnect: "sandboxGroupPages.shellStartNew",
  errorGeneric: "sandboxGroupPages.shellCouldNotStartRetry",
  endReasons: {
    revoked: "sandboxGroupPages.shellEndRevoked",
    instance_gone: "sandboxGroupPages.shellEndStopped",
    timeout: "sandboxGroupPages.shellEndTimeout",
    unverified: "sandboxGroupPages.shellEndUnverified",
  },
  idleClosed: "sandboxGroupPages.shellEndIdle",
};

/** The levels that deny a shell. Render's drawer opens the shell on
 *  DENY_INTERNAL_ERROR, a check that could not answer, as on ALLOWED. */
const DENIED: ReadonlySet<PermissionLevel> = new Set([
  PermissionLevel.DenyInsufficientRole,
  PermissionLevel.DenyInsufficientTier,
  PermissionLevel.DenyProtectedEnvironment,
]);

/**
 * The sandbox drawer's Shell (w8-routine/m991, ADR104 § SSH into a sandbox),
 * as Render's changelog of 2026-12-23 has it: "You can also open a web shell
 * directly from the Render Dashboard". The group's `accessShell` decides
 * whether the caller may open one, as on Render: a denial shows "Shell access
 * is limited" with its message. A suspended sandbox asks before it resumes,
 * as Render's "Resume and open shell" does; opening the shell resumes it
 * (bex-api's mint), as a command does. The shell runs where `sandboxes exec`
 * commands start, and holds the sandbox active while it is open. As on
 * Render, it closes after the sandbox's idle timeout without input or output,
 * so a forgotten tab lets the sandbox suspend (w8-routine/504).
 */
export function SandboxShellTab({
  sandbox,
  groupId,
}: {
  sandbox: SandboxRow;
  groupId: string;
}) {
  const { t } = useTranslations();
  const permission = useQuery(SandboxGroupShellPermissionDocument, {
    variables: { id: groupId },
  });
  // Decided when the tab opens: a suspended sandbox waits for the person.
  const [confirmingResume, setConfirmingResume] = useState(
    sandbox.status === "suspended",
  );
  const access = permission.data?.sandboxGroup?.permissions.accessShell;
  if (permission.loading && !access) {
    return (
      <p className="text-muted-foreground text-sm" role="status">
        {t("sandboxGroupPages.shellConnecting")}
      </p>
    );
  }
  if (access && DENIED.has(access.permissionLevel)) {
    return (
      <div className="space-y-1 py-2" role="status">
        <p className="text-sm font-medium">
          {access.permissionLevel === PermissionLevel.DenyProtectedEnvironment
            ? t("sandboxGroupPages.shellProtected")
            : t("sandboxGroupPages.shellLimited")}
        </p>
        <p className="text-muted-foreground text-sm">
          {access.message ?? t("sandboxGroupPages.shellForbidden")}
        </p>
      </div>
    );
  }
  if (confirmingResume) {
    return (
      <div className="flex flex-col items-start gap-3 py-2">
        <p className="text-muted-foreground text-sm" role="status">
          {t("sandboxGroupPages.shellSuspended")}
        </p>
        <Button
          size="sm"
          className="gap-1.5"
          onClick={() => setConfirmingResume(false)}
        >
          <Play className="size-4" />
          {t("sandboxGroupPages.shellResumeAndOpen")}
        </Button>
      </div>
    );
  }
  return (
    <SandboxShell
      sandboxId={sandbox.id}
      idleTimeoutSeconds={sandbox.idleTimeoutSeconds}
    />
  );
}

function SandboxShell({
  sandboxId,
  idleTimeoutSeconds,
}: {
  sandboxId: string;
  idleTimeoutSeconds: number | null;
}) {
  const { t } = useTranslations();
  const [mutate] = useMutation(CreateSandboxShellSessionDocument);
  const mint = useCallback(async (): Promise<ShellTicket> => {
    const res = await mutate({
      variables: { sandboxId },
      fetchPolicy: "no-cache",
    });
    const session = res.data?.createSandboxShellSession;
    if (!session?.ticket || !session.url) {
      throw new Error("the shell's ticket response was empty");
    }
    return { ticket: session.ticket, url: session.url };
  }, [mutate, sandboxId]);
  const mintErrorMessage = useCallback(
    (err: unknown) => shellErrorMessage(err, t),
    [t],
  );
  return (
    <ShellTerminal
      mint={mint}
      mintErrorMessage={mintErrorMessage}
      copy={SANDBOX_SHELL_COPY}
      idleTimeoutSeconds={idleTimeoutSeconds}
    />
  );
}

/**
 * Why the shell could not start, in Render's words: the sandbox still
 * resumes, its group is at its limit, it ended, it is gone, or the caller
 * may not open a shell in it. Any other refusal (the billing gate's, a
 * payment method) keeps bex-api's own reason.
 */
function shellErrorMessage(err: unknown, t: Translate): string {
  if (hasGraphQLErrorCode(err, "SHELL_UNAVAILABLE")) {
    return t("sandboxGroupPages.shellUnavailable");
  }
  if (
    hasGraphQLErrorCode(err, "SANDBOX_RESUMING") ||
    hasGraphQLErrorCode(err, "SANDBOX_CREATING")
  ) {
    return t("sandboxGroupPages.shellStillResuming");
  }
  if (hasGraphQLErrorCode(err, "SANDBOX_GROUP_CONCURRENCY_LIMIT")) {
    const limit = graphQLErrorExtensions(
      err,
      "SANDBOX_GROUP_CONCURRENCY_LIMIT",
    )?.concurrencyLimit;
    return typeof limit === "number"
      ? t("sandboxGroupPages.shellGroupLimit", { limit })
      : t("sandboxGroupPages.shellGroupLimitNoCount");
  }
  if (hasGraphQLErrorCode(err, "sandbox_not_running")) {
    return t("sandboxGroupPages.shellSandboxEnded");
  }
  if (isNotFoundError(err)) {
    return t("sandboxGroupPages.shellNotAvailable");
  }
  if (isForbiddenError(err)) {
    return t("sandboxGroupPages.shellForbidden");
  }
  return mutationErrorMessage(
    err,
    t("sandboxGroupPages.shellCouldNotStartRetry"),
  );
}
