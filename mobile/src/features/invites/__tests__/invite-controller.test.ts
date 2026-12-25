import {
  InviteFlowController,
  classifyInviteAcceptanceError,
  type AcceptedMembership,
  type InviteAcceptanceClient,
  type InviteFlowState,
} from "../invite-controller";
import type { InviteStore } from "../invite-storage";
import type { PendingInvite, StoredInvite } from "../invite-token";

const token = "0123456789abcdef0123456789abcdef";
const link: PendingInvite = { kind: "workspace", token };
const accepted: AcceptedMembership = {
  kind: "workspace",
  id: "tea-workspace1",
  name: "Acme",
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

/**
 * Loads and saves answer only when told, in the order asked. A clear overtakes
 * a waiting save, as in SecureInviteStore, whose save first asks whether the
 * keychain is available.
 */
class LateStore extends MemoryStore {
  private waiting: Array<() => void> = [];
  private turn<T>(run: () => Promise<T>): Promise<T> {
    return new Promise((resolve) => this.waiting.push(() => resolve(run())));
  }
  load() {
    const read = super.load();
    return this.turn(() => read);
  }
  save(value: StoredInvite) {
    return this.turn(() => super.save(value));
  }
  async answerNext() {
    this.waiting.shift()?.();
    await settled();
  }
  /** Whatever waits is done before the app hears of any of it. */
  async answerAll() {
    await settled();
    while (this.waiting.length > 0) {
      for (const answer of this.waiting.splice(0)) answer();
      await settled();
    }
  }
}

/** Runs what is ready to run; nothing here waits for a timer. */
async function settled() {
  for (let i = 0; i < 20; i += 1) await Promise.resolve();
}

class Client implements InviteAcceptanceClient {
  calls = 0;
  received: PendingInvite[] = [];
  result: Promise<AcceptedMembership> = Promise.resolve(accepted);
  accept(invite: PendingInvite) {
    this.calls += 1;
    this.received.push(invite);
    return this.result;
  }
}

function setup(timeoutMs = 15_000) {
  return setupWith(new MemoryStore(), timeoutMs);
}

function setupWith<S extends InviteStore>(store: S, timeoutMs = 15_000) {
  const client = new Client();
  let refreshes = 0;
  let refresh = () => Promise.resolve();
  const states: InviteFlowState[] = [];
  const controller = new InviteFlowController(
    store,
    client,
    async () => {
      refreshes += 1;
      await refresh();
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
      refresh = () => Promise.reject(new Error("offline"));
    },
    /** The refresh answers only when told, with the error if there is one. */
    holdRefresh: () => {
      let answer = (_error?: Error) => {};
      const held = new Promise<void>((resolve, reject) => {
        answer = (error) => (error ? reject(error) : resolve());
      });
      refresh = () => held;
      return async (error?: Error) => {
        answer(error);
        await settled();
      };
    },
  };
}

describe("native invite flow", () => {
  it("stashes before OAuth and binds exactly the first signed-in subject", async () => {
    const { controller, store, client } = setup();
    await controller.bootstrap(null);
    expect(await controller.capture(link, null)).toBe(true);
    expect(store.value?.subject).toBe(null);
    expect(client.calls).toBe(0);

    await controller.bootstrap("identity-a");
    expect(store.value?.subject).toBe("identity-a");
    expect(controller.getState().status).toBe("ready");
    expect(JSON.stringify(controller.getState()).includes(token)).toBe(false);
  });

  it("clears a bearer instead of carrying it across subjects", async () => {
    const { controller, store } = setup();
    store.value = {
      version: 2,
      ...link,
      subject: "identity-a",
    };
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
      [token, null],
      [{ kind: "team", token }, null],
      [{ kind: "workspace", token: [token] }, null],
      [link, ""],
      [link, "identity\nother"],
      [link, "a".repeat(257)],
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
    await controller.capture(link, "identity-a");

    await controller.accept("identity-b");

    expect(client.calls).toBe(0);
    expect(store.value === null).toBe(true);
    expect(controller.getState()).toEqual({
      status: "terminal",
      failure: "subject-changed",
    });
  });

  it("something that is not an invite leaves a waiting one, and an acceptance, alone", async () => {
    const { controller, store, client } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(link, "identity-a");
    const waiting = store.value;

    expect(await controller.capture(null, "identity-a")).toBe(false);
    expect(store.value).toBe(waiting);
    expect(controller.getState()).toEqual({
      status: "ready",
      kind: "workspace",
    });

    let resolve = (_value: AcceptedMembership) => {};
    client.result = new Promise<AcceptedMembership>((done) => {
      resolve = done;
    });
    const accepting = controller.accept("identity-a");
    await Promise.resolve();
    await Promise.resolve();
    expect(await controller.capture(null, "identity-a")).toBe(false);
    expect(controller.getState().status).toBe("accepting");
    resolve(accepted);
    await accepting;
    expect(controller.getState().status).toBe("accepted");
  });

  it("a genuine new invite replaces the waiting one", async () => {
    const { controller, store } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(link, "identity-a");
    const next: PendingInvite = {
      kind: "organization",
      token: "b".repeat(32),
    };
    expect(await controller.capture(next, "identity-a")).toBe(true);
    expect(store.value).toEqual({ version: 2, ...next, subject: "identity-a" });
  });

  it("requires an explicit accept, single-flights it, clears, and refreshes", async () => {
    const { controller, store, client, refreshes } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(link, "identity-a");
    let resolve = (_value: AcceptedMembership) => {};
    client.result = new Promise<AcceptedMembership>((done) => {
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
    expect(client.received).toEqual([link]);
    expect(store.value).toBe(null);
    expect(refreshes()).toBe(1);
    expect(controller.getState()).toEqual({
      status: "accepted",
      membership: accepted,
      refreshFailed: false,
    });

    // Used up: the same person signing in again is not offered it.
    await controller.bootstrap("identity-a");
    expect(controller.getState().status).toBe("accepted");
  });

  it("redeems an organization invite as an organization", async () => {
    const { controller, store, client } = setup();
    const organization: PendingInvite = { kind: "organization", token };
    await controller.bootstrap("identity-a");
    await controller.capture(organization, "identity-a");
    expect(store.value?.kind).toBe("organization");
    expect(controller.getState()).toEqual({
      status: "ready",
      kind: "organization",
    });
    await controller.accept("identity-a");
    expect(client.received).toEqual([organization]);
  });

  it("clears every stable terminal server outcome", async () => {
    const cases = [
      ["INVITE_INVALID", "invalid"],
      ["INVITE_EXPIRED", "expired"],
      ["INVITE_ALREADY_ACCEPTED", "already-accepted"],
      ["INVITE_PLAN_LIMIT", "plan-limit"],
      ["INVITE_EMAIL_MISMATCH", "email-mismatch"],
      ["EMAIL_VERIFICATION_REQUIRED", "email-unverified"],
      ["ORGANIZATION_GUEST_SINGLE_WORKSPACE", "guest-limit"],
      ["FORBIDDEN", "authorization"],
      ["SOMETHING_ELSE", "failed"],
    ] as const;
    for (const [code, failure] of cases) {
      const { controller, store, client } = setup();
      await controller.bootstrap("identity-a");
      await controller.capture(link, "identity-a");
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
      await controller.capture(link, "identity-a");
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
    await controller.capture(link, "identity-a");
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
    await controller.capture(link, "identity-a");
    client.result = new Promise(() => {});
    await controller.accept("identity-a");
    expect(client.calls).toBe(1);
    expect(store.value?.token).toBe(token);
    expect(controller.getState()).toEqual({
      status: "retryable",
      kind: "workspace",
      failure: "transport",
    });
  });

  it("keeps success terminal even if workspace refresh fails", async () => {
    const { controller, store, failRefresh } = setup();
    failRefresh();
    await controller.bootstrap("identity-a");
    await controller.capture(link, "identity-a");
    await controller.accept("identity-a");
    expect(store.value).toBe(null);
    expect(controller.getState()).toEqual({
      status: "accepted",
      membership: accepted,
      refreshFailed: true,
    });
  });

  it("shows an accepted invite only in the session that accepted it", async () => {
    // Ending a session also aborts the refresh, so it may fail as well.
    for (const error of [undefined, new Error("aborted")]) {
      const { controller, store, states, refreshes, holdRefresh } = setup();
      const answerRefresh = holdRefresh();
      await controller.bootstrap("identity-a");
      await controller.capture(link, "identity-a");
      const accepting = controller.accept("identity-a");
      await settled();
      expect(refreshes()).toBe(1);

      await controller.endSession();
      await answerRefresh(error);
      await accepting;
      expect(store.value).toBe(null);
      expect(controller.getState()).toEqual({ status: "empty" });
      expect(states.some((state) => state.status === "accepted")).toBe(false);
    }
  });

  it("keeps an unbound invite when a stale session ends, and drops a bound one", async () => {
    const { controller, store, client } = setup();
    // A cold start from the link: the old session fails to restore meanwhile.
    const capturing = controller.capture(link, null);
    await Promise.resolve();
    await controller.endSession();
    expect(await capturing).toBe(true);
    await controller.endSession();
    expect(controller.getState().status).toBe("ready");
    await controller.bootstrap("identity-a");
    await controller.accept("identity-a");
    expect(client.received).toEqual([link]);

    await controller.capture(link, "identity-a");
    await controller.endSession();
    expect(store.value).toBe(null);
    expect(controller.getState().status).toBe("empty");
  });

  it("clears synchronously in memory on logout and aborts late publication", async () => {
    const { controller, store, client } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(link, "identity-a");
    let resolve = (_value: AcceptedMembership) => {};
    client.result = new Promise<AcceptedMembership>((done) => {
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

describe("an invite whose store answers late", () => {
  const unbound: StoredInvite = { version: 2, ...link, subject: null };
  const bound: StoredInvite = { ...unbound, subject: "identity-a" };
  const newer: PendingInvite = { kind: "organization", token: "b".repeat(32) };

  function setupLate(stored: StoredInvite) {
    const store = new LateStore();
    store.value = stored;
    return setupWith(store);
  }

  /** The stored invite is read, and its binding to identity-a is not saved. */
  async function setupBinding() {
    const flow = setupLate(unbound);
    void flow.controller.bootstrap("identity-a");
    await flow.store.answerNext();
    expect(flow.store.value).toBe(unbound);
    return flow;
  }

  it("a session that ends during the bind takes the invite", async () => {
    const { controller, store, client } = await setupBinding();
    void controller.endSession();
    await store.answerAll();
    expect(store.value).toBe(null);
    expect(controller.getState()).toEqual({ status: "empty" });

    void controller.accept("identity-a");
    await store.answerAll();
    expect(client.calls).toBe(0);
  });

  it("a session that ends during the load takes a bound invite only", async () => {
    const taken = setupLate(bound);
    void taken.controller.bootstrap(null);
    void taken.controller.endSession();
    await taken.store.answerAll();
    expect(taken.store.value).toBe(null);
    expect(taken.controller.getState()).toEqual({ status: "empty" });

    const kept = setupLate(unbound);
    void kept.controller.bootstrap(null);
    void kept.controller.endSession();
    await kept.store.answerAll();
    expect(kept.store.value).toBe(unbound);
    void kept.controller.accept("identity-b");
    await kept.store.answerAll();
    expect(kept.client.received).toEqual([link]);
  });

  it("a link captured during the bind wins in memory and in the store", async () => {
    const { controller, store, client } = await setupBinding();
    const capturing = controller.capture(newer, "identity-a");
    await store.answerAll();
    expect(await capturing).toBe(true);
    expect(store.value).toEqual({
      version: 2,
      ...newer,
      subject: "identity-a",
    });
    expect(controller.getState()).toEqual({
      status: "ready",
      kind: "organization",
    });
    void controller.accept("identity-a");
    await store.answerAll();
    expect(client.received).toEqual([newer]);
  });

  it("a link captured around an accepted answer stays ready", async () => {
    for (const captured of ["before", "during the clear", "after"] as const) {
      for (const savedBeforeRefresh of [true, false]) {
        const { controller, store, client, refreshes, holdRefresh } =
          setupLate(bound);
        const answerRefresh = holdRefresh();
        let answer = (_value: AcceptedMembership) => {};
        client.result = new Promise<AcceptedMembership>((resolve) => {
          answer = resolve;
        });
        let capturing = Promise.resolve(false);
        const capture = async () => {
          capturing = controller.capture(newer, "identity-a");
          await settled();
        };
        const accepting = controller.accept("identity-a");
        await store.answerNext();
        expect(client.received).toEqual([link]);

        if (captured === "before") await capture();
        if (captured === "during the clear") {
          const clear = store.clear.bind(store);
          store.clear = async () => {
            store.clear = clear;
            await clear();
            await capture();
          };
        }
        answer(accepted);
        await settled();
        // Once more, for the capture inside the clear.
        await settled();
        expect(refreshes()).toBe(1);
        if (captured === "after") await capture();

        if (savedBeforeRefresh) await store.answerAll();
        await answerRefresh();
        await store.answerAll();
        await accepting;
        expect(await capturing).toBe(true);
        expect(store.value).toEqual({
          version: 2,
          ...newer,
          subject: "identity-a",
        });
        expect(controller.getState()).toEqual({
          status: "ready",
          kind: "organization",
        });

        void controller.accept("identity-a");
        await store.answerAll();
        expect(client.received).toEqual([link, newer]);
      }
    }
  });

  it("an invite being bound stays with its first subject", async () => {
    const { controller, store } = await setupBinding();
    void controller.bootstrap("identity-b");
    await store.answerAll();
    expect(store.value).toBe(null);
    expect(controller.getState()).toEqual({
      status: "terminal",
      failure: "subject-changed",
    });
  });

  it("a bind that cannot be saved drops its own invite, not a newer one", async () => {
    const alone = await setupBinding();
    alone.store.saveError = new Error("keychain");
    await alone.store.answerAll();
    expect(alone.store.value).toBe(null);
    expect(alone.controller.getState()).toEqual({
      status: "terminal",
      failure: "storage",
    });

    const { controller, store, client } = await setupBinding();
    const capturing = controller.capture(newer, "identity-a");
    await settled();
    store.saveError = new Error("keychain");
    await store.answerNext();
    store.saveError = undefined;
    await store.answerAll();
    expect(await capturing).toBe(true);
    void controller.accept("identity-a");
    await store.answerAll();
    expect(client.received).toEqual([newer]);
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
      ["INVITE_EMAIL_MISMATCH", 403, "email-mismatch"],
      ["EMAIL_VERIFICATION_REQUIRED", 403, "email-unverified"],
      ["ORGANIZATION_GUEST_SINGLE_WORKSPACE", 409, "guest-limit"],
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
