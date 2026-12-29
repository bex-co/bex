import { LostConnectionError } from "../../../common/request";
import { RequestTimeoutError } from "../../../common/time-limit";
import { AuthFailure } from "../../auth/errors";
import {
  InviteFlowController,
  PREVIEW_LIMIT_MS,
  classifyInviteAcceptanceError,
  type AcceptedMembership,
  type InviteClient,
  type InviteFlowState,
  type InvitePreview,
} from "../invite-controller";
import type { InviteStore } from "../invite-storage";
import type { PendingInvite, StoredInvite } from "../invite-token";

const token = "0123456789abcdef0123456789abcdef";
const link: PendingInvite = { kind: "workspace", token };
const newer: PendingInvite = { kind: "organization", token: "b".repeat(32) };
const accepted: AcceptedMembership = {
  kind: "workspace",
  id: "tea-workspace1",
  name: "Acme",
};

const preview: InvitePreview = {
  membership: accepted,
  inviter: "Ann",
  alreadyMember: false,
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
  /** The next clear answers only when told. */
  holdClear() {
    let answer = () => {};
    const held = new Promise<void>((resolve) => {
      answer = resolve;
    });
    const clear = this.clear.bind(this);
    this.clear = async () => {
      this.clear = clear;
      await clear();
      await held;
    };
    return answer;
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

class Client implements InviteClient {
  calls = 0;
  received: PendingInvite[] = [];
  signal?: AbortSignal;
  result: Promise<AcceptedMembership> = Promise.resolve(accepted);
  previewed: Array<{ invite: PendingInvite; signal: AbortSignal }> = [];
  previewResult: Promise<InvitePreview> = Promise.resolve(preview);
  preview(invite: PendingInvite, signal: AbortSignal) {
    this.previewed.push({ invite, signal });
    return this.previewResult;
  }
  accept(invite: PendingInvite, signal: AbortSignal) {
    this.calls += 1;
    this.signal = signal;
    this.received.push(invite);
    return this.result;
  }
  /** The next request answers only when told, with the error if there is one. */
  hold() {
    let answer = (_error?: unknown) => {};
    this.result = new Promise<AcceptedMembership>((resolve, reject) => {
      answer = (error) => (error ? reject(error) : resolve(accepted));
    });
    return async (error?: unknown) => {
      answer(error);
      await settled();
    };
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
      alreadyMember: false,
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

  it("keeps an invite that the server did not refuse, for an explicit retry", async () => {
    for (const [error, failure] of [
      [new RequestTimeoutError(), "transport"],
      [new LostConnectionError(), "transport"],
      // The token for it could not be refreshed.
      [new AuthFailure("offline"), "transport"],
      // Not the server's answer, but some page's.
      [Object.assign(new Error("<html>"), { statusCode: 200 }), "transport"],
      [new Error("an error nobody has met yet"), "transport"],
      [{ networkError: { statusCode: 503 } }, "unavailable"],
    ] as const) {
      const { controller, store, client } = setup();
      await controller.bootstrap("identity-a");
      await controller.capture(link, "identity-a");
      client.result = Promise.reject(error);
      await controller.accept("identity-a");
      expect(store.value?.token).toBe(token);
      expect(controller.getState()).toEqual({
        status: "retryable",
        kind: "workspace",
        failure,
      });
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
      alreadyMember: false,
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

      // The same link, opened by whoever signs in next, is theirs to try.
      expect(await controller.capture(link, "identity-b")).toBe(true);
      expect(controller.getState().status).toBe("ready");
    }
  });

  it("shows a refusal only in the session it refused", async () => {
    const { controller, store, client } = setup();
    await controller.bootstrap("identity-a");
    await controller.capture(link, "identity-a");
    client.result = Promise.reject({ statusCode: 403 });
    const answerClear = store.holdClear();
    const accepting = controller.accept("identity-a");
    await settled();
    await controller.endSession();
    answerClear();
    await accepting;
    expect(controller.getState()).toEqual({ status: "empty" });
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
    expect(client.signal?.aborted).toBe(true);
    resolve(accepted);
    await Promise.all([accepting, clearing]);
    expect(store.value).toBe(null);
    expect(controller.getState().status).toBe("empty");
  });
});

describe("an invite whose store answers late", () => {
  const unbound: StoredInvite = { version: 2, ...link, subject: null };
  const bound: StoredInvite = { ...unbound, subject: "identity-a" };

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
        void controller.bootstrap("identity-a");
        await store.answerNext();
        const accepting = controller.accept("identity-a");
        await settled();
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

  it("an invite accepted during the bind is not offered again", async () => {
    const { controller, store, client } = await setupBinding();
    const answer = client.hold();
    const accepting = controller.accept("identity-a");
    await settled();
    expect(client.received).toEqual([link]);
    await store.answerAll();
    expect(controller.getState().status).toBe("accepting");
    await answer();
    await accepting;
    expect(store.value).toBe(null);
    expect(controller.getState().status).toBe("accepted");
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

  it("a link that cannot be saved does not take a newer one with it", async () => {
    const store = new LateStore();
    const { controller, client } = setupWith(store);
    void controller.bootstrap("identity-a");
    await store.answerNext();
    const first = controller.capture(link, "identity-a");
    const second = controller.capture(newer, "identity-a");
    await settled();
    store.saveError = new Error("keychain");
    await store.answerNext();
    store.saveError = undefined;
    await store.answerAll();
    expect(await first).toBe(false);
    expect(await second).toBe(true);
    expect(store.value?.token).toBe(newer.token);
    await controller.accept("identity-a");
    expect(client.received).toEqual([newer]);
  });

  it("a session restored while its link is being saved gets that link", async () => {
    const store = new LateStore();
    const { controller } = setupWith(store);
    void controller.bootstrap(null);
    await store.answerNext();
    void controller.capture(link, null);
    void controller.bootstrap("identity-a");
    await store.answerAll();
    expect(store.value).toEqual(bound);
    expect(controller.getState()).toEqual({
      status: "ready",
      kind: "workspace",
    });
  });
});

describe("what an invite gives, read before it is accepted", () => {
  const offered = async (kit = setup()) => {
    await kit.controller.bootstrap("identity-a");
    await kit.controller.capture(link, "identity-a");
    return kit;
  };

  it("is asked for once, and accepts nothing", async () => {
    const { controller, store, client, states } = await offered();
    expect(client.previewed).toEqual([]);
    await Promise.all([
      controller.readPreview("identity-a"),
      controller.readPreview("identity-a"),
    ]);
    await controller.readPreview("identity-a");
    expect(client.previewed.map(({ invite }) => invite)).toEqual([link]);
    expect(controller.getState()).toEqual({
      status: "ready",
      kind: "workspace",
      preview,
    });
    expect(client.calls).toBe(0);
    expect(store.value?.token).toBe(token);
    expect(JSON.stringify(states).includes(token)).toBe(false);
  });

  it("is not read for another person than the invite is bound to", async () => {
    const { controller, client } = await offered();
    await controller.readPreview("identity-b");
    expect(client.previewed).toEqual([]);
    expect(controller.getState()).toEqual({
      status: "terminal",
      failure: "subject-changed",
    });
  });

  it("leaves the invite to accept without names when it cannot be read", async (t) => {
    t.mock.timers.enable({ apis: ["setTimeout"] });
    for (const answer of [
      Promise.reject({ errors: [{ message: "no code" }] }),
      Promise.reject({ errors: [{ extensions: { code: "FORBIDDEN" } }] }),
      Promise.reject({ statusCode: 503 }),
      Promise.reject(new LostConnectionError()),
      new Promise<InvitePreview>(() => {}),
    ]) {
      const { controller, client } = await offered();
      client.previewResult = answer;
      const reading = controller.readPreview("identity-a");
      await settled();
      t.mock.timers.tick(PREVIEW_LIMIT_MS);
      await reading;
      expect(controller.getState()).toEqual({
        status: "ready",
        kind: "workspace",
        preview: null,
      });
      await controller.accept("identity-a");
      expect(client.received).toEqual([link]);
      expect(controller.getState().status).toBe("accepted");
    }
  });

  it("ends an invite that no one can accept any more, and says why", async () => {
    for (const invite of [link, newer])
      for (const [code, failure] of [
        ["INVITE_INVALID", "invalid"],
        ["INVITE_EXPIRED", "expired"],
        ["INVITE_ALREADY_ACCEPTED", "already-accepted"],
      ]) {
        const { controller, store, client } = setup();
        await controller.bootstrap("identity-a");
        await controller.capture(invite, "identity-a");
        client.previewResult = Promise.reject({
          errors: [{ extensions: { code } }],
        });
        await controller.readPreview("identity-a");
        expect(controller.getState()).toEqual({ status: "terminal", failure });
        expect(store.value).toBe(null);
        await controller.accept("identity-a");
        expect(client.calls).toBe(0);
      }
  });

  it("ends the invite of someone who belongs there already, and accepts nothing", async () => {
    for (const refreshFailed of [false, true]) {
      const kit = await offered();
      if (refreshFailed) kit.failRefresh();
      kit.client.previewResult = Promise.resolve({
        ...preview,
        alreadyMember: true,
      });
      await kit.controller.readPreview("identity-a");
      expect(kit.controller.getState()).toEqual({
        status: "accepted",
        membership: accepted,
        refreshFailed,
        alreadyMember: true,
      });
      expect(kit.store.value).toBe(null);
      expect(kit.refreshes()).toBe(1);
      expect(kit.client.calls).toBe(0);
    }
  });

  it("says so when the invite of a member cannot be cleared", async () => {
    const { controller, store, client } = await offered();
    store.clearError = new Error("keychain unavailable");
    client.previewResult = Promise.resolve({ ...preview, alreadyMember: true });
    await controller.readPreview("identity-a");
    expect(controller.getState()).toEqual({
      status: "terminal",
      failure: "storage",
    });
  });

  it("names only the invite on screen", async () => {
    for (const next of ["a newer link", "the same link", "a sign-out"]) {
      const { controller, client } = await offered();
      let answer = (_preview: InvitePreview) => {};
      client.previewResult = new Promise((resolve) => (answer = resolve));
      const reading = controller.readPreview("identity-a");
      await settled();
      if (next === "a sign-out") await controller.endSession();
      else
        await controller.capture(
          next === "a newer link" ? newer : link,
          "identity-a",
        );
      expect(client.previewed[0].signal.aborted).toBe(true);
      const shown = controller.getState();
      answer(preview);
      await reading;
      expect(controller.getState()).toBe(shown);
      if (next === "a sign-out") continue;

      const other = { ...preview, inviter: "Ben" };
      client.previewResult = Promise.resolve(other);
      await controller.readPreview("identity-a");
      expect(controller.getState()).toEqual({
        status: "ready",
        kind: next === "a newer link" ? "organization" : "workspace",
        preview: other,
      });
    }
  });

  it("changes nothing once the invite is being accepted", async () => {
    const { controller, client, refreshes } = await offered();
    let answer = (_preview: InvitePreview) => {};
    client.previewResult = new Promise((resolve) => (answer = resolve));
    const reading = controller.readPreview("identity-a");
    await settled();
    const answerAccept = client.hold();
    const accepting = controller.accept("identity-a");
    await settled();
    answer({ ...preview, alreadyMember: true });
    await reading;
    expect(controller.getState().status).toBe("accepting");
    await answerAccept();
    await accepting;
    expect(controller.getState()).toEqual({
      status: "accepted",
      membership: accepted,
      refreshFailed: false,
      alreadyMember: false,
    });
    expect(refreshes()).toBe(1);
  });
});

describe("an invite link opened while an earlier invite is being accepted", () => {
  const newerAccepted: AcceptedMembership = {
    kind: "organization",
    id: "org-newer",
    name: "Newer",
  };
  const newerReady: InviteFlowState = { status: "ready", kind: "organization" };
  const refused = { errors: [{ extensions: { code: "INVITE_EXPIRED" } }] };

  /** The earlier invite is sent, and `answer` is what the server says to it. */
  async function setupAccepting<S extends MemoryStore>(store: S) {
    store.value = { version: 2, ...link, subject: "identity-a" };
    const flow = setupWith(store);
    const { controller, client } = flow;
    const loading = controller.bootstrap("identity-a");
    if (store instanceof LateStore) await store.answerNext();
    await loading;
    const answer = client.hold();
    const accepting = controller.accept("identity-a");
    await settled();
    expect(client.received).toEqual([link]);
    return { ...flow, answer, accepting };
  }

  it("is accepted at once, whatever becomes of the earlier one", async () => {
    for (const outcome of [undefined, refused, new LostConnectionError()]) {
      const { controller, store, client, refreshes, answer, accepting } =
        await setupAccepting(new MemoryStore());
      expect(await controller.capture(newer, "identity-a")).toBe(true);
      expect(controller.getState()).toEqual(newerReady);

      const answerNewer = client.hold();
      const taps = [
        controller.accept("identity-a"),
        controller.accept("identity-a"),
      ];
      await settled();
      expect(client.received).toEqual([link, newer]);

      await answer(outcome);
      await accepting;
      expect(controller.getState()).toEqual({
        status: "accepting",
        kind: "organization",
      });
      expect(store.value?.token).toBe(newer.token);
      // Joined all the same, so the workspace list is read again.
      expect(refreshes()).toBe(outcome ? 0 : 1);

      // The earlier one has ended, and neither a tap nor the same link opened
      // again sends anything twice.
      expect(await controller.capture(newer, "identity-a")).toBe(true);
      taps.push(controller.accept("identity-a"));
      await answerNewer();
      await Promise.all(taps);
      expect(client.received).toEqual([link, newer]);
      expect(store.value).toBe(null);
      expect(controller.getState().status).toBe("accepted");
    }
  });

  it("is accepted at once while the workspace list refreshes", async () => {
    for (const error of [undefined, new Error("offline")]) {
      const { controller, client, holdRefresh, answer, accepting } =
        await setupAccepting(new MemoryStore());
      const answerRefresh = holdRefresh();
      await answer();
      await controller.capture(newer, "identity-a");

      client.result = Promise.resolve(newerAccepted);
      const acceptingNewer = controller.accept("identity-a");
      await settled();
      expect(client.received).toEqual([link, newer]);

      await answerRefresh(error);
      await Promise.all([accepting, acceptingNewer]);
      expect(controller.getState()).toEqual({
        status: "accepted",
        membership: newerAccepted,
        refreshFailed: error !== undefined,
        alreadyMember: false,
      });
    }
  });

  it("stays ready when the earlier one is refused while it is being saved", async () => {
    for (const outcome of [refused, new LostConnectionError()]) {
      const { controller, store, client, states, answer, accepting } =
        await setupAccepting(new LateStore());
      const capturing = controller.capture(newer, "identity-a");
      await settled();
      const before = states.length;
      await answer(outcome);
      await accepting;
      await store.answerAll();
      expect(await capturing).toBe(true);
      expect(states.slice(before)).toEqual([newerReady]);
      expect(store.value?.token).toBe(newer.token);
      await controller.accept("identity-a");
      expect(client.received).toEqual([link, newer]);
    }
  });

  it("stays ready when the refused one is still being cleared", async () => {
    const { controller, store, answer, accepting } = await setupAccepting(
      new MemoryStore(),
    );
    const answerClear = store.holdClear();
    await answer(refused);
    expect(await controller.capture(newer, "identity-a")).toBe(true);
    answerClear();
    await accepting;
    expect(controller.getState()).toEqual(newerReady);
  });

  it("offers nothing to accept until it is saved", async () => {
    const { controller, store, client, answer, accepting } =
      await setupAccepting(new LateStore());
    await answer(new LostConnectionError());
    await accepting;
    expect(controller.getState().status).toBe("retryable");

    const capturing = controller.capture(newer, "identity-a");
    await settled();
    expect(controller.getState()).toEqual({ status: "loading" });
    await controller.accept("identity-a");
    expect(client.received).toEqual([link]);
    await store.answerAll();
    expect(await capturing).toBe(true);
    expect(controller.getState()).toEqual(newerReady);
  });

  it("leaves the earlier one to end by itself when it cannot be saved", async () => {
    const { controller, store, refreshes, answer, accepting } =
      await setupAccepting(new MemoryStore());
    store.saveError = new Error("keychain");
    expect(await controller.capture(newer, "identity-a")).toBe(false);
    await answer();
    await accepting;
    expect(refreshes()).toBe(1);
    expect(controller.getState()).toEqual({
      status: "terminal",
      failure: "storage",
    });
  });

  it("does not disturb the earlier one when it is the same link", async () => {
    const {
      controller,
      store,
      client,
      states,
      holdRefresh,
      answer,
      accepting,
    } = await setupAccepting(new MemoryStore());
    const answerRefresh = holdRefresh();
    const before = states.length;
    const saves = store.saves;
    const again = async () => {
      expect(await controller.capture(link, "identity-a")).toBe(true);
      void controller.accept("identity-a");
      await settled();
      expect(controller.getState().status).toBe("accepting");
    };
    await again();
    await answer();
    await again();
    await answerRefresh();
    await accepting;
    expect(client.received).toEqual([link]);
    expect(store.saves).toBe(saves);
    expect(store.value).toBe(null);
    expect(states.slice(before)).toEqual([
      {
        status: "accepted",
        membership: accepted,
        refreshFailed: false,
        alreadyMember: false,
      },
    ]);

    // Its acceptance has ended: opened once more, the link is an invite again.
    expect(await controller.capture(link, "identity-a")).toBe(true);
    expect(controller.getState().status).toBe("ready");
  });

  it("is not sent by a tap meant for the earlier one", async () => {
    const store = new LateStore();
    store.value = { version: 2, ...link, subject: null };
    const { controller, client } = setupWith(store);
    void controller.bootstrap(null);
    await store.answerNext();
    // The tap finds the earlier invite unbound, and binding it takes a while.
    const accepting = controller.accept("identity-a");
    await settled();
    const capturing = controller.capture(newer, "identity-a");
    await store.answerAll();
    await accepting;
    expect(await capturing).toBe(true);
    expect(client.received).toEqual([]);
    expect(controller.getState()).toEqual(newerReady);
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
