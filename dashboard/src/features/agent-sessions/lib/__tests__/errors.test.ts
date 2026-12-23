import { describe, expect, it } from "vitest";
import { CombinedGraphQLErrors, ServerError } from "@apollo/client/errors";
import {
  AgentSessionError,
  agentSessionAvailabilityCopy,
  agentSessionErrorMessage,
  toAgentSessionError,
} from "@/features/agent-sessions/lib/errors";
import { translator } from "@/test/translator";

function gqlError(
  code: string | undefined,
  message = "copy is not part of the contract",
  extra: Record<string, unknown> = {},
) {
  return new CombinedGraphQLErrors({
    data: null,
    errors: [
      {
        message,
        extensions: { ...(code ? { code } : {}), ...extra },
      },
    ],
  } as never);
}

function serverError(statusCode: number) {
  return new ServerError(`status ${statusCode}`, {
    response: new Response(null, { status: statusCode }),
    bodyText: "",
  });
}

// Every coded error the backend can raise → its typed messageKey.
const CODES = [
  "AGENT_SESSION_INPUT_INVALID",
  "AGENT_SESSION_ID_INVALID",
  "AGENT_SESSION_NOT_FOUND",
  "AGENT_SESSION_CONFLICT",
  "AGENT_SESSION_BRANCH_IN_USE",
  "AGENT_SESSION_NOT_STEERABLE",
  "AGENT_SESSION_NOT_RESUMABLE",
  "AGENT_SESSION_NOT_ATTACHABLE",
  "AGENT_SESSION_TURN_IN_FLIGHT",
  "AGENT_SESSION_MODEL_ENDPOINT_INVALID",
  "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID",
  "AGENT_SESSION_EGRESS_ALLOWLIST_IMMUTABLE",
  "AGENT_SESSION_EGRESS_PHASE_INVALID",
  "AGENT_SESSION_NOT_CONFIGURED",
  "AGENT_SESSION_DEPENDENCY_UNAVAILABLE",
];

describe("toAgentSessionError", () => {
  it("maps a raw cause-less 503 to retryable dependency copy, never not-configured", () => {
    const out = toAgentSessionError(serverError(503));
    expect(out).toBeInstanceOf(AgentSessionError);
    expect((out as AgentSessionError).code).toBe(
      "AGENT_SESSION_DEPENDENCY_UNAVAILABLE",
    );
  });

  it("leaves a non-503 ServerError raw", () => {
    const err = serverError(500);
    expect(toAgentSessionError(err)).toBe(err);
  });

  it("decides an unconfigured platform by code, not by 'not configured' in the wording (w5/m130)", () => {
    const coded = toAgentSessionError(
      gqlError("AGENT_SESSION_NOT_CONFIGURED", "reworded by the server"),
    );
    expect(coded).toBeInstanceOf(AgentSessionError);
    expect(agentSessionAvailabilityCopy(coded)?.titleKey).toBe(
      "agentSessions.unavailableTitle",
    );
    const worded = gqlError(undefined, "agent sessions not configured");
    expect(toAgentSessionError(worded)).toBe(worded);
  });

  it.each(CODES)(
    "maps %s to a typed AgentSessionError with the right key",
    (code) => {
      const out = toAgentSessionError(gqlError(code, "server said no"));
      expect(out).toBeInstanceOf(AgentSessionError);
      const e = out as AgentSessionError;
      expect(e.code).toBe(code);
      // A refused egress entry the request did not send reads host-less.
      const variant =
        code === "AGENT_SESSION_EGRESS_ALLOWLIST_INVALID" ? "_unnamed" : "";
      expect(e.messageKey).toBe(`agentSessions.errors.${code}${variant}`);
      // The server's own message is preserved as the i18n fallback.
      expect(e.message).toBe("server said no");
    },
  );

  // w22/m1215: the refusal names the entry's index; the entry is the one the
  // request sent there, never one the server sent.
  it("names a refused egress entry from the list the request sent", () => {
    const refusal = (params: Record<string, unknown>) =>
      toAgentSessionError(
        gqlError("AGENT_SESSION_EGRESS_ALLOWLIST_INVALID", "bad entry", {
          reason: "not_a_hostname",
          ...params,
        }),
        { egressAllowlist: ["docs.example.com", "http://x"] },
      ) as AgentSessionError;
    const e = refusal({ index: 1 });
    expect(e.params).toEqual({
      reason: "not_a_hostname",
      index: 1,
      entry: "http://x",
    });
    // `code` is stripped from params (it lives on `.code`).
    expect(e.params).not.toHaveProperty("code");
    expect(e.messageKey).toBe(
      "agentSessions.errors.AGENT_SESSION_EGRESS_ALLOWLIST_INVALID",
    );
    expect(agentSessionErrorMessage(e, translator("en"))).toBe(
      'Egress allowlist entry "http://x" is invalid: not_a_hostname',
    );

    for (const params of [
      {},
      { index: 2 },
      { index: "1" },
      { entry: "sk-live-server-sent" },
    ]) {
      const unnamed = refusal(params);
      expect(unnamed.params).not.toHaveProperty("entry");
      expect(agentSessionErrorMessage(unnamed, translator("en"))).toBe(
        "An egress allowlist entry is invalid: not_a_hostname",
      );
    }
  });

  it("carries the phase param on a NOT_STEERABLE conflict", () => {
    const out = toAgentSessionError(
      gqlError("AGENT_SESSION_NOT_STEERABLE", "nope", { phase: "running" }),
    );
    expect((out as AgentSessionError).params.phase).toBe("running");
  });

  it("returns the original error unchanged for an unknown code (no AGENT_SESSION_ prefix)", () => {
    const err = gqlError("PLAN_LIMIT", "over the limit");
    // No agent-session code → passthrough.
    expect(toAgentSessionError(err)).toBe(err);
  });

  it("passes a plain non-Apollo error straight through", () => {
    const err = new Error("network down");
    expect(toAgentSessionError(err)).toBe(err);
  });

  it("prefers the coded error even when a later error mentions 'not configured'", () => {
    const combined = new CombinedGraphQLErrors({
      data: null,
      errors: [
        {
          message: "bad input",
          extensions: { code: "AGENT_SESSION_INPUT_INVALID" },
        },
        { message: "agent sessions not configured" },
      ],
    } as never);
    const out = toAgentSessionError(combined);
    expect(out).toBeInstanceOf(AgentSessionError);
    expect((out as AgentSessionError).code).toBe("AGENT_SESSION_INPUT_INVALID");
  });

  it("keeps not-configured and transient dependency copy machine-distinct", () => {
    const configured = agentSessionAvailabilityCopy(
      new AgentSessionError("AGENT_SESSION_NOT_CONFIGURED", "", {}),
    );
    const transient = agentSessionAvailabilityCopy(
      new AgentSessionError("AGENT_SESSION_DEPENDENCY_UNAVAILABLE", "", {}),
    );
    expect(configured?.bodyKey).not.toBe(transient?.bodyKey);
    expect(configured?.destructive).toBe(false);
    expect(transient?.destructive).toBe(true);
  });
});

// w5/166: an action that never reached bex-api shows translated copy, not the
// browser's "Failed to fetch"; an uncoded refusal still shows the server's text.
describe("agentSessionErrorMessage", () => {
  it("falls back to translated copy for a transport failure", () => {
    const err = new TypeError("Failed to fetch");
    expect(agentSessionErrorMessage(err, translator("en"))).toBe(
      "Something went wrong.",
    );
    expect(agentSessionErrorMessage(err, translator("zh"))).toBe("出错了。");
  });

  it("relays an uncoded server refusal", () => {
    expect(
      agentSessionErrorMessage(
        gqlError(undefined, "bad request: session is archived"),
        translator("en"),
      ),
    ).toBe("Session is archived");
  });
});
