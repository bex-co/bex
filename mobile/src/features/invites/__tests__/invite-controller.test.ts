import {
  InviteFlowController,
  classifyInviteAcceptanceError,
  type AcceptedWorkspace,
  type InviteAcceptanceClient,
  type InviteFlowState,
} from "../invite-controller";
import type { InviteStore } from "../invite-storage";
import type { StoredInvite } from "../invite-token";
import { verifiedInviteToken } from "../invite-link-bootstrap";

const token = "0123456789abcdef0123456789abcdef";
const accepted: AcceptedWorkspace = {
  id: "tea-workspace1",
  name: "Acme",
  role: "DEVELOPER",
};

class MemoryStore implements InviteStore {
  value: StoredInvite | null = null;
  saves = 0;
  clears = 0;
  saveError?: Error;
  clearError?: Error;
  async load() {
    return this.value;
  }
  async save(value: StoredInvite) {
    this.saves += 1;
    if (this.saveError) throw this.saveError;
    this.value = value;
  }
  async clear() {
    this.clears += 1;
    this.value = null;
    if (this.clearError) throw this.clearError;
  }
}

class Client implements InviteAcceptanceClient {
  calls = 0;
  tokens: string[] = [];
  result: Promise<AcceptedWorkspace> = Promise.resolve(accepted);
  accept(received: string) {
    this.calls += 1;
    this.tokens.push(received);
    return this.result;
  }
}

function setup(timeoutMs = 15_000) {
  const store = new MemoryStore();
  const client = new Client();
  let refreshes = 0;
  let refreshError: Error | null = null;
  const states: InviteFlowState[] = [];
  const controller = new InviteFlowController(
    store,
    client,
    async () => {
      refreshes += 1;
      if (refreshError) throw refreshError;
    },
    (state) => states.push(state),
    timeoutMs,
  );
  return {
    controller,
    store,
    client,
    states,
    refreshes: () => refreshes,
    failRefresh: () => {
      refreshError = new Error("offline");
    },
  };
}

describe("native invite flow", () => {
  it("stashes before OAuth and binds exactly the first signed-in subject", async () => {
    const { controller, store, client } = setup();
    await controller.bootstrap(null);
    expect(await controller.capture(token, null)).toBe(true);
    expect(store.value?.subject).toBe(null);
    expect(client.calls).toBe(0);

    await controller.bootstrap("identity-a");
    expect(store.value?.subject).toBe("identity-a");
    expect(controller.getState().status).toBe("ready");
    expect(JSON.stringify(controller.getState()).includes(token)).toBe(false);
  });

  it("clears a bearer instead of carrying it across subjects", async () => {
    const { controller, store } = setup();
    store.value = { version: 1, token, subject: "identity-a" };
    await controller.bootstrap("identity-b");
    expect(store.value === null).toBe(true);
    expect(controller.getState()).toEqual({
      status: "terminal",
      failure: "subject-changed",
    });
  });

  it("rejects malformed capture and invalid subjects before persistence", async () => {
    for (const [value, subject] of [
      [`https://evil.example/invite?invite=${token}`, null],
      [[token], null],
      [token, ""],
      [token, "identity\nother"],
      [token, "a".repeat(257)],
    ] as const) {
      const { controller, store, client } = setup();
      await controller.bootstrap(null);
      expect(await controller.capture(value, subject)).toBe(false);
      expect(store.value).toBe(null);
      expect(store.saves).toBe(0);
      expect(client.calls).toBe(0);
      expect(controller.getState()).toEqual({
        status: "terminal",
        failure: "invalid",
      });
    }
  });

  it("cannot redeem a subject-bound bearer as another subject", async () => {
    const { controller, store, client } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(token, "identity-a");

    await controller.accept("identity-b");

    expect(client.calls).toBe(0);
    expect(store.value === null).toBe(true);
    expect(controller.getState()).toEqual({
      status: "terminal",
      failure: "subject-changed",
    });
  });

  it("invalid source verification clears an existing pending bearer", async () => {
    const { controller, store, client } = setup();
    store.value = { version: 1, token, subject: "identity-a" };
    await controller.bootstrap("identity-a");
    const unverified = verifiedInviteToken(
      `bex://invite?invite=${token}`,
      token,
    );

    expect(await controller.capture(unverified, "identity-a")).toBe(false);
    expect(store.value === null).toBe(true);
    expect(client.calls).toBe(0);
    expect(controller.getState()).toEqual({
      status: "terminal",
      failure: "invalid",
    });
  });

  it("requires an explicit accept, single-flights it, clears, and refreshes", async () => {
    const { controller, store, client, refreshes } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(token, "identity-a");
    let resolve = (_value: AcceptedWorkspace) => {};
    client.result = new Promise<AcceptedWorkspace>((done) => {
      resolve = done;
    });

    const first = controller.accept("identity-a");
    const second = controller.accept("identity-a");
    await Promise.resolve();
    await Promise.resolve();
    expect(client.calls).toBe(1);
    expect(controller.getState().status).toBe("accepting");
    resolve(accepted);
    await Promise.all([first, second]);

    expect(client.calls).toBe(1);
    expect(client.tokens).toEqual([token]);
    expect(store.value).toBe(null);
    expect(refreshes()).toBe(1);
    expect(controller.getState()).toEqual({
      status: "accepted",
      workspace: accepted,
      refreshFailed: false,
    });
  });

  it("clears every stable terminal server outcome", async () => {
    const cases = [
      ["INVITE_INVALID", "invalid"],
      ["INVITE_EXPIRED", "expired"],
      ["INVITE_ALREADY_ACCEPTED", "already-accepted"],
      ["INVITE_PLAN_LIMIT", "plan-limit"],
      ["FORBIDDEN", "authorization"],
      ["SOMETHING_ELSE", "failed"],
    ] as const;
    for (const [code, failure] of cases) {
      const { controller, store, client } = setup();
      await controller.bootstrap("identity-a");
      await controller.capture(token, "identity-a");
      client.result = Promise.reject({
        errors: [{ extensions: { code } }],
      });
      await controller.accept("identity-a");
      expect(store.value).toBe(null);
      expect(controller.getState()).toEqual({ status: "terminal", failure });
    }
  });

  it("retains only transport and unavailable failures for explicit retry", async () => {
    for (const error of [
      Object.assign(new Error("timed out"), { name: "TimeoutError" }),
      { networkError: { statusCode: 503 } },
      new TypeError("network request failed"),
    ]) {
      const { controller, store, client } = setup();
      await controller.bootstrap("identity-a");
      await controller.capture(token, "identity-a");
      client.result = Promise.reject(error);
      await controller.accept("identity-a");
      expect(store.value?.token).toBe(token);
      expect(controller.getState().status).toBe("retryable");
      expect(client.calls).toBe(1);
    }
  });

  it("never publishes the bearer in any flow state", async () => {
    const { controller, client, states } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(token, "identity-a");
    client.result = Promise.reject({ networkError: { statusCode: 503 } });
    await controller.accept("identity-a");

    expect(states.length > 0).toBe(true);
    expect(states.some((state) => JSON.stringify(state).includes(token))).toBe(
      false,
    );
  });

  it("bounds a hung request without automatic replay", async () => {
    const { controller, store, client } = setup(5);
    await controller.bootstrap("identity-a");
    await controller.capture(token, "identity-a");
    client.result = new Promise(() => {});
    await controller.accept("identity-a");
    expect(client.calls).toBe(1);
    expect(store.value?.token).toBe(token);
    expect(controller.getState()).toEqual({
      status: "retryable",
      failure: "transport",
    });
  });

  it("keeps success terminal even if workspace refresh fails", async () => {
    const { controller, store, failRefresh } = setup();
    failRefresh();
    await controller.bootstrap("identity-a");
    await controller.capture(token, "identity-a");
    await controller.accept("identity-a");
    expect(store.value).toBe(null);
    expect(controller.getState()).toEqual({
      status: "accepted",
      workspace: accepted,
      refreshFailed: true,
    });
  });

  it("clears synchronously in memory on logout and aborts late publication", async () => {
    const { controller, store, client } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(token, "identity-a");
    let resolve = (_value: AcceptedWorkspace) => {};
    client.result = new Promise<AcceptedWorkspace>((done) => {
      resolve = done;
    });
    const accepting = controller.accept("identity-a");
    await Promise.resolve();
    const clearing = controller.clear();
    expect(controller.getState().status).toBe("empty");
    resolve(accepted);
    await Promise.all([accepting, clearing]);
    expect(store.value).toBe(null);
    expect(controller.getState().status).toBe("empty");
  });
});

describe("invite error classifier", () => {
  it("reads exact nested GraphQL codes without message matching", () => {
    expect(
      classifyInviteAcceptanceError({
        graphQLErrors: [{ extensions: { code: "INVITE_ALREADY_ACCEPTED" } }],
      }),
    ).toBe("already-accepted");
    // A raw 404 is a GraphQL transport/proxy failure. Only the server's stable
    // INVITE_INVALID extension may terminally clear a bearer.
    expect(classifyInviteAcceptanceError({ statusCode: 404 })).toBe(
      "unavailable",
    );
    expect(classifyInviteAcceptanceError({ status: 429 })).toBe("unavailable");
  });

  // w2/m879: bex-api answers a coded error's HTTP status under `code`, as
  // Render's does, and the code under `errorCode`. Each refusal keeps the
  // outcome its string code decides, a status the classifier reads included.
  it("classifies a status beside errorCode as the string code", () => {
    const refusals: Array<
      [string, number, ReturnType<typeof classifyInviteAcceptanceError>]
    > = [
      ["INVITE_INVALID", 404, "invalid"],
      ["INVITE_EXPIRED", 400, "expired"],
      ["INVITE_ALREADY_ACCEPTED", 400, "already-accepted"],
      ["INVITE_PLAN_LIMIT", 400, "plan-limit"],
      ["FORBIDDEN", 403, "authorization"],
      ["NOT_FOUND", 404, "failed"],
      ["INTERNAL", 500, "failed"],
    ];
    for (const [code, status, outcome] of refusals) {
      expect(
        classifyInviteAcceptanceError({
          graphQLErrors: [{ extensions: { code } }],
        }),
      ).toBe(outcome);
      expect(
        classifyInviteAcceptanceError({
          errors: [{ extensions: { code: status, errorCode: code } }],
        }),
      ).toBe(outcome);
    }
    expect(
      classifyInviteAcceptanceError({
        errors: [{ extensions: { code: 429, errorCode: "rate_limited" } }],
      }),
    ).toBe(
      classifyInviteAcceptanceError({
        errors: [{ extensions: { code: "RATE_LIMITED" } }],
      }),
    );
  });
});
