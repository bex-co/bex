import { useCallback } from "react";
import { usePaymentRequiredGate } from "@/features/usage/context/payment-required-context";
import { useApolloClient, useMutation } from "@apollo/client/react";
import type { TypedDocumentNode } from "@graphql-typed-document-node/core";
import type {
  AgentSessionFieldsFragment,
  AgentSessionMintFieldsFragment,
} from "@/graphql/definitions";
import type {
  AgentSessionSecretInput,
  AgentSessionSkillInput,
} from "@/graphql/schema-types";
import {
  CreateAgentSessionDocument,
  SteerAgentSessionDocument,
  ResumeAgentSessionDocument,
  AttachAgentSessionDocument,
  CancelAgentSessionDocument,
  InterruptAgentSessionDocument,
  ArchiveAgentSessionDocument,
  UnarchiveAgentSessionDocument,
  SetAgentSessionTagsDocument,
  UpdateAgentSessionDocument,
  DeleteAgentSessionDocument,
  AgentSessionDocument,
} from "@/graphql/definitions";
import {
  toAgentSessionTicket,
  toAgentSessionView,
  toSteerResult,
} from "@/features/agent-sessions/lib/mapper";
import { toAgentSessionError } from "@/features/agent-sessions/lib/errors";
import {
  githubCliBinding,
  type GithubCliChoice,
} from "@/features/agent-sessions/lib/github-cli";
import {
  patchCachedQueue,
  withQueuedMessage,
} from "@/features/agent-sessions/lib/queue-cache";
import type {
  AgentSessionTicket,
  AgentSessionView,
  SteerResult,
} from "@/features/agent-sessions/types";

/** The composer's collected create fields (ADR047 D9 create form subset). */
export interface CreateAgentSessionInput {
  /** Workspace the session is created in; omitted ⇒ the caller's default. */
  ownerId?: string | null;
  /** GitHub owner/repository. */
  repo: string;
  /** The `bex-agent/*` working branch. */
  branch: string;
  agent: string;
  /**
   * The model the session runs (w10/m516): one of the agent's capabilities
   * models; omitted ⇒ the agent's default.
   */
  model?: string;
  /** The initial fire-and-forget prompt. */
  task: string;
  /** Platform-registered sandbox image; omitted ⇒ the default template. */
  template?: string;
  /**
   * The session's own gh binding (w10/m561): false turns gh off for it, true
   * turns it on; omitted ⇒ it inherits the workspace's GitHub CLI setting.
   */
  githubCli?: boolean;
  /** Uploaded `att-` ids bound to the first turn (ADR095 D3). */
  attachmentIds?: string[];
  /**
   * A per-submit key (w21/m258): the server returns the session an earlier
   * attempt with the same key created, so a retry after a flaky network does
   * not start a second sandbox. Reuse it for a retry of the same submit.
   */
  idempotencyKey?: string;
  /**
   * A ceiling on the session's platform-model spend in USD (ADR094 D8). The
   * server refuses it (`AGENT_SESSION_SPEND_LIMIT_UNAVAILABLE`) on a workspace
   * that runs its own model key, so it is sent only when the user set one.
   */
  maxSpendUSD?: number | null;
  /** Workspace agent secrets exposed to the agent as env vars (ADR098). */
  secretNames?: string[];
  /** Inline secrets for this session only; values are write-only. */
  secrets?: AgentSessionSecretInput[];
  /** Workspace skills the first turn must follow (ADR099 D4). */
  skills?: AgentSessionSkillInput[];
  // No egressAllowlist: the dashboard leaves it to the workspace's agent
  // environment (w10/m17). The API still accepts it for CLI/MCP.
}

/** Optional steer fields; the dashboard sends attachments, CLI/MCP may send egress. */
export interface SteerOptions {
  egressAllowlist?: string[];
  /** Uploaded `att-` ids bound to the follow-up turn (ADR095 D3). */
  attachmentIds?: string[];
  /** Workspace skills the follow-up turn must follow (ADR099 D4). */
  skills?: AgentSessionSkillInput[];
  /**
   * Switches the session's model from this message's turn (w10/m516); a
   * queued message switches it when it runs. Omitted keeps the session's.
   */
  model?: string;
  /**
   * Makes a retried send of a message that was queued harmless (ADR047 D12):
   * the server answers the message already queued. Sent only for a send the
   * composer expects to queue; a send that starts a turn records no key.
   */
  idempotencyKey?: string;
}

export interface UseAgentSessionMutationsResult {
  /** Fires `createAgentSession`; resolves the new session + attach ticket. */
  create: (input: CreateAgentSessionInput) => Promise<AgentSessionTicket>;
  /**
   * Steers a session with a follow-up prompt. An idle session starts a turn
   * (redispatch); a session whose turn runs, or that has messages waiting,
   * queues it instead and the result carries `queuedMessage` (ADR047 D12).
   */
  steer: (
    id: string,
    prompt: string,
    options?: SteerOptions,
  ) => Promise<SteerResult>;
  /** Resumes an idle session (re-mints its attach ticket). */
  resume: (id: string) => Promise<AgentSessionTicket>;
  /** Reconnect-mints a running session's attach ticket (m43 reconnect). */
  attach: (id: string) => Promise<AgentSessionMintFieldsFragment>;
  /** Cancels a session; resolves the updated (canceling/canceled) view. */
  cancel: (id: string) => Promise<AgentSessionView>;
  /**
   * Stop turn (ADR047 D12): ends only the running turn, never the session. The
   * call answers once the request is delivered; the turn settles within a few
   * seconds (the Completer's 15 s tick is only the fallback for a request
   * another replica served) and the session stays steerable with its queue in
   * place.
   */
  interrupt: (id: string) => Promise<AgentSessionView>;
  /** Archives a session out of the working set (ADR065 D1); still viewable. */
  archive: (id: string) => Promise<AgentSessionView>;
  /** Returns an archived session to the working set. */
  unarchive: (id: string) => Promise<AgentSessionView>;
  /** Permanently deletes a finished session — row and transcript (D4). */
  deleteSession: (id: string) => Promise<void>;
  /** Replaces all of a session's tags (w7/m296); [] clears them. */
  setTags: (id: string, tags: string[]) => Promise<AgentSessionView>;
  /**
   * Changes a session's own gh binding (w10/m599), which only a workspace
   * admin may; inherit resets it. Refusals arrive coded
   * AGENT_SESSION_GITHUB_CLI_LOCKED or AGENT_SESSION_ARCHIVED.
   */
  setGithubCli: (
    id: string,
    choice: GithubCliChoice,
  ) => Promise<AgentSessionView>;
}

/**
 * Write wrappers over bex-api's agent-session mutations (ADR047 D9). Every verb
 * runs `no-cache` (the polled queries own the cache) and re-throws through
 * `toAgentSessionError`, so a caller catches a typed `AgentSessionError` (coded
 * `AGENT_SESSION_*`: an unconfigured platform, egress errors carrying
 * `{reason, index}`) — never a raw Apollo error. bex-api authorizes + mints; the browser presents the returned
 * ticket to the m43 stream endpoint (t002).
 */

/**
 * Collapses the `id → AgentSessionView` verbs (cancel/archive/unarchive,
 * and setTags with its extra variables) onto one body: fire the mutation `no-cache`, unwrap the single
 * result field, project it, and re-throw through `toAgentSessionError` — the
 * exact shape previously retyped per verb (the field-mutation-factory move,
 * c75a6811). The ticket verbs and delete keep their own bodies: their result
 * shapes differ.
 */
function useByIdViewMutation<
  TData,
  TVars extends { id: string } = { id: string },
>(
  document: TypedDocumentNode<TData, TVars>,
  pick: (data: TData) => AgentSessionFieldsFragment | null | undefined,
  name: string,
  onSuccess: (session: AgentSessionFieldsFragment) => void,
): (id: string, extra?: Omit<TVars, "id">) => Promise<AgentSessionView> {
  const [mutate] = useMutation(document);
  return useCallback(
    async (id: string, extra?: Omit<TVars, "id">) => {
      try {
        const res = await mutate({
          variables: { ...extra, id } as TVars,
          fetchPolicy: "no-cache",
        });
        const session = res.data == null ? null : pick(res.data);
        if (!session) throw new Error(`${name} returned no session`);
        const view = toAgentSessionView(session);
        onSuccess(session);
        return view;
      } catch (err) {
        throw toAgentSessionError(err);
      }
    },
    // pick and name are call-site literals, stable per hook instance.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [mutate, onSuccess],
  );
}

export function useAgentSessionMutations(): UseAgentSessionMutationsResult {
  const client = useApolloClient();
  // Lifecycle mutations deliberately use `no-cache`. Prime the detail query
  // with the returned server view, then evict every list variant (working set,
  // archived/all, phase/repo filters and pagination): the current detail never
  // flashes blank, mounted lists refetch immediately, and dormant variants
  // cannot resurrect stale membership later.
  const reconcileSession = useCallback(
    (session: AgentSessionFieldsFragment) => {
      // Preserve the detail-only fields across lifecycle writes. Queue
      // edits update the same normalized session after this write.
      const detail = client.readQuery({
        query: AgentSessionDocument,
        variables: { id: session.id },
        // A queue-only reader may have populated just those two fields.
        returnPartialData: true,
      })?.agentSession;
      client.writeQuery({
        query: AgentSessionDocument,
        variables: { id: session.id },
        data: {
          agentSession: {
            ...session,
            childCount: detail?.childCount ?? 0,
            pendingMessages: detail?.pendingMessages ?? 0,
            queuedMessages: detail?.queuedMessages ?? [],
            turnOrigins: detail?.turnOrigins ?? null,
            appliedSecrets: detail?.appliedSecrets ?? [],
          },
        },
      });
      client.cache.evict({ id: "ROOT_QUERY", fieldName: "agentSessions" });
      client.cache.gc();
    },
    [client],
  );
  const invalidateDeletedSession = useCallback(
    (id: string) => {
      client.cache.evict({
        id: "ROOT_QUERY",
        fieldName: "agentSession",
        args: { id },
      });
      client.cache.evict({ id: "ROOT_QUERY", fieldName: "agentSessions" });
      client.cache.gc();
    },
    [client],
  );
  // ADR075 D7 (w6/m42 t008): create/steer/resume dispatch metered sandbox
  // compute, so under BEX_REQUIRE_PAYMENT_METHOD=all they can 402 — route them
  // through the same interception dialog as every other billable create
  // ("interception, not a dead end"); the other verbs never provision compute.
  const paymentGate = usePaymentRequiredGate();
  const [createMutation] = useMutation(CreateAgentSessionDocument);
  const [steerMutation] = useMutation(SteerAgentSessionDocument);
  const [resumeMutation] = useMutation(ResumeAgentSessionDocument);
  const [attachMutation] = useMutation(AttachAgentSessionDocument);
  const [deleteMutation] = useMutation(DeleteAgentSessionDocument);
  const cancel = useByIdViewMutation(
    CancelAgentSessionDocument,
    (d) => d.cancelAgentSession,
    "cancelAgentSession",
    reconcileSession,
  );
  const interrupt = useByIdViewMutation(
    InterruptAgentSessionDocument,
    (d) => d.interruptAgentSession,
    "interruptAgentSession",
    reconcileSession,
  );
  const archive = useByIdViewMutation(
    ArchiveAgentSessionDocument,
    (d) => d.archiveAgentSession,
    "archiveAgentSession",
    reconcileSession,
  );
  const unarchive = useByIdViewMutation(
    UnarchiveAgentSessionDocument,
    (d) => d.unarchiveAgentSession,
    "unarchiveAgentSession",
    reconcileSession,
  );

  const create = useCallback(
    async (input: CreateAgentSessionInput): Promise<AgentSessionTicket> => {
      try {
        const res = await paymentGate.run(() =>
          createMutation({
            variables: {
              ownerId: input.ownerId ?? null,
              repo: input.repo,
              branch: input.branch,
              agentConfig: {
                agent: input.agent,
                model: input.model || undefined,
                task: input.task,
                template: input.template || undefined,
                githubCli: input.githubCli,
              },
              attachmentIds: input.attachmentIds?.length
                ? input.attachmentIds
                : undefined,
              idempotencyKey: input.idempotencyKey || undefined,
              maxSpendUSD: input.maxSpendUSD ?? undefined,
              secretNames: input.secretNames?.length
                ? input.secretNames
                : undefined,
              secrets: input.secrets?.length ? input.secrets : undefined,
              skills: input.skills?.length ? input.skills : undefined,
            },
            fetchPolicy: "no-cache",
          }),
        );
        const session = res.data?.createAgentSession;
        if (!session) throw new Error("createAgentSession returned no session");
        const ticket = toAgentSessionTicket(session);
        reconcileSession(session);
        return ticket;
      } catch (err) {
        throw toAgentSessionError(err);
      }
    },
    [createMutation, paymentGate, reconcileSession],
  );

  const steer = useCallback(
    async (
      id: string,
      prompt: string,
      options?: SteerOptions,
    ): Promise<SteerResult> => {
      try {
        const res = await paymentGate.run(() =>
          steerMutation({
            variables: {
              id,
              prompt,
              egressAllowlist: options?.egressAllowlist?.length
                ? options.egressAllowlist
                : undefined,
              attachmentIds: options?.attachmentIds?.length
                ? options.attachmentIds
                : undefined,
              skills: options?.skills?.length ? options.skills : undefined,
              idempotencyKey: options?.idempotencyKey || undefined,
              model: options?.model || undefined,
            },
            fetchPolicy: "no-cache",
          }),
        );
        const session = res.data?.steerAgentSession;
        if (!session) throw new Error("steerAgentSession returned no session");
        const result = toSteerResult(session);
        reconcileSession(session);
        // A queued message shows in the queue list at once, not on its next read.
        const queued = session.queuedMessage;
        if (queued) {
          patchCachedQueue(client.cache, id, (queue) =>
            withQueuedMessage(queue, queued),
          );
        }
        return result;
      } catch (err) {
        throw toAgentSessionError(err, {
          egressAllowlist: options?.egressAllowlist,
        });
      }
    },
    [client, paymentGate, steerMutation, reconcileSession],
  );

  const resume = useCallback(
    async (id: string): Promise<AgentSessionTicket> => {
      try {
        const res = await paymentGate.run(() =>
          resumeMutation({
            variables: { id },
            fetchPolicy: "no-cache",
          }),
        );
        const session = res.data?.resumeAgentSession;
        if (!session) throw new Error("resumeAgentSession returned no session");
        const ticket = toAgentSessionTicket(session);
        reconcileSession(session);
        return ticket;
      } catch (err) {
        throw toAgentSessionError(err);
      }
    },
    [paymentGate, resumeMutation, reconcileSession],
  );

  const attach = useCallback(
    async (id: string): Promise<AgentSessionMintFieldsFragment> => {
      try {
        const res = await attachMutation({
          variables: { id },
          fetchPolicy: "no-cache",
        });
        const session = res.data?.attachAgentSession;
        if (!session) throw new Error("attachAgentSession returned no session");
        return session;
      } catch (err) {
        throw toAgentSessionError(err);
      }
    },
    [attachMutation],
  );
  const deleteSession = useCallback(
    async (id: string): Promise<void> => {
      try {
        const res = await deleteMutation({
          variables: { id },
          fetchPolicy: "no-cache",
        });
        if (res.data?.deleteAgentSession !== true) {
          throw new Error("deleteAgentSession did not confirm");
        }
        invalidateDeletedSession(id);
      } catch (err) {
        throw toAgentSessionError(err);
      }
    },
    [deleteMutation, invalidateDeletedSession],
  );

  const setTagsById = useByIdViewMutation(
    SetAgentSessionTagsDocument,
    (d) => d.setAgentSessionTags,
    "setAgentSessionTags",
    reconcileSession,
  );
  const setTags = useCallback(
    (id: string, tags: string[]) => setTagsById(id, { tags }),
    [setTagsById],
  );

  const updateById = useByIdViewMutation(
    UpdateAgentSessionDocument,
    (d) => d.updateAgentSession,
    "updateAgentSession",
    reconcileSession,
  );
  // GraphQL cannot carry githubCli's null, so inherit is resetGithubCli.
  const setGithubCli = useCallback(
    (id: string, choice: GithubCliChoice) => {
      const binding = githubCliBinding(choice);
      return updateById(
        id,
        binding === undefined
          ? { resetGithubCli: true }
          : { agentConfig: { githubCli: binding } },
      );
    },
    [updateById],
  );

  return {
    create,
    steer,
    resume,
    attach,
    cancel,
    interrupt,
    archive,
    unarchive,
    deleteSession,
    setTags,
    setGithubCli,
  };
}
