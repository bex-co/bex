import { CAPABILITY_FRESHNESS_MS } from "../capability-policy";
import {
  blockedPrecondition,
  blockedReasonKey,
  decisionDenied,
  decisionReady,
  initialResourceSnapshotState,
  isExecutable,
  presentAction,
  projectResourceSnapshot,
  resourceDecision,
  resourceSnapshotIsFresh,
  resourceSnapshotReducer,
  shownDecision,
  toResourceSnapshot,
  type ResourceActionId,
  type ResourceActionSnapshot,
  type ResourceSnapshotBinding,
  type ResourceSnapshotEvent,
  type ResourceSnapshotState,
} from "../resource-actions";

const snapshot = (
  decisions: {
    action: string;
    outcome: string;
    reason?: string | null;
    precondition?: string | null;
  }[],
  workspaceId = "tea-a",
  resourceId = "srv-one",
): ResourceActionSnapshot =>
  toResourceSnapshot(
    workspaceId,
    resourceId,
    decisions.map((decision) => ({
      action: decision.action,
      outcome: decision.outcome,
      reason: decision.reason ?? null,
      precondition: decision.precondition ?? null,
    })),
  );

const decide = (
  state: ResourceActionSnapshot,
  action: ResourceActionId,
  workspaceId: string | null = "tea-a",
  resourceId = "srv-one",
) => resourceDecision(state, workspaceId, resourceId, action);

describe("resource-action policy (w6/m141/t001)", () => {
  it("readies only an allowed decision with no precondition", () => {
    const state = snapshot([
      { action: "restart", outcome: "allowed" },
      { action: "suspend", outcome: "allowed", precondition: "suspended" },
      { action: "resume", outcome: "denied" },
    ]);
    expect(decisionReady(decide(state, "restart"))).toBe(true);
    expect(decisionReady(decide(state, "suspend"))).toBe(false);
    expect(decisionReady(decide(state, "resume"))).toBe(false);
    // Absent actions are never ready.
    expect(decide(state, "rollback")).toBe(null);
    expect(decisionReady(decide(state, "rollback"))).toBe(false);
  });

  it("never reuses a decision for another resource or workspace", () => {
    const state = snapshot([{ action: "restart", outcome: "allowed" }]);
    expect(decide(state, "restart", "tea-a", "srv-two")).toBe(null);
    expect(decide(state, "restart", "tea-b", "srv-one")).toBe(null);
    expect(decide(state, "restart", null, "srv-one")).toBe(null);
    expect(resourceDecision(null, "tea-a", "srv-one", "restart")).toBe(null);
  });

  it("fails closed on unknown action ids, outcomes, and preconditions", () => {
    const state = snapshot([
      { action: "restart", outcome: "granted" },
      { action: "teleport", outcome: "allowed" },
      {
        action: "suspend",
        outcome: "allowed",
        reason: "mystery",
        precondition: "morrow",
      },
    ]);
    // Unknown outcome reads as unavailable: blocked, never a denial either.
    expect(decide(state, "restart")?.outcome).toBe("unavailable");
    expect(decisionReady(decide(state, "restart"))).toBe(false);
    expect(decisionDenied(decide(state, "restart"))).toBe(false);
    // Unknown action ids are dropped entirely.
    expect(Object.keys(state.decisions).sort()).toEqual(["restart", "suspend"]);
    // Unknown precondition falls back to a block, never ready.
    expect(decide(state, "suspend")?.precondition).toBe("unavailable");
    expect(decisionReady(decide(state, "suspend"))).toBe(false);
  });

  it("distinguishes an affirmative denial from a block", () => {
    const state = snapshot([
      { action: "resume", outcome: "denied" },
      {
        action: "suspend",
        outcome: "allowed",
        precondition: "protected_confirmation_required",
      },
    ]);
    expect(decisionDenied(decide(state, "resume"))).toBe(true);
    expect(decisionDenied(decide(state, "suspend"))).toBe(false);
  });

  it("maps every blocking precondition to copy, defaulting closed", () => {
    for (const precondition of [
      "protected_confirmation_required",
      "suspended",
      "not_suspended",
      "no_active_deploy",
      "no_active_run",
      "no_eligible_rollback_target",
      "billing_blocked",
      "expired",
      "free_hours_exhausted",
      "bandwidth_exhausted",
      "high_egress",
      "paid_plan_required",
      "scale_plan_required",
      "no_running_instance",
      "no_successful_build",
      "recovery_failed",
      "unavailable",
      "",
    ] as const) {
      expect(blockedReasonKey(precondition, "restart")).toContain(
        "resourceActions.blocked.",
      );
    }
  });

  it("hides refused, unanswerable, and missing decisions", () => {
    expect(presentAction(null)).toEqual({ kind: "hidden" });
    const state = snapshot([
      { action: "resume", outcome: "denied" },
      { action: "restart", outcome: "unavailable" },
    ]);
    expect(presentAction(decide(state, "resume")).kind).toBe("hidden");
    expect(presentAction(decide(state, "restart")).kind).toBe("hidden");
    expect(presentAction(decide(state, "rollback")).kind).toBe("hidden");
  });

  it("readies allowed decisions, including protected confirmation", () => {
    const state = snapshot([
      { action: "restart", outcome: "allowed" },
      {
        action: "suspend",
        outcome: "allowed",
        precondition: "protected_confirmation_required",
      },
    ]);
    // The protected phrase is a confirmation step, not a block: the option
    // stays enabled for the server-phrase round trip.
    expect(presentAction(decide(state, "restart")).kind).toBe("ready");
    expect(presentAction(decide(state, "suspend")).kind).toBe("ready");
  });

  it("keeps the specific lifecycle blocks the server projects", () => {
    // serverActions projects not_suspended and the allowance gates
    // (free hours, bandwidth, high egress) on resume and no_running_instance
    // on restart; databaseActions adds expired. Each must survive
    // normalization with its own copy key, never collapse to unavailable.
    const cases = [
      ["resume", "not_suspended", "resourceActions.blocked.notSuspended"],
      ["suspend", "suspended", "resourceActions.blocked.alreadySuspended"],
      ["restart", "suspended", "resourceActions.blocked.suspended"],
      ["resume", "expired", "resourceActions.blocked.expired"],
      ["restart", "recovery_failed", "resourceActions.blocked.recoveryFailed"],
      [
        "resume",
        "free_hours_exhausted",
        "resourceActions.blocked.freeHoursExhausted",
      ],
      [
        "resume",
        "bandwidth_exhausted",
        "resourceActions.blocked.bandwidthExhausted",
      ],
      ["resume", "high_egress", "resourceActions.blocked.highEgress"],
      [
        "restart",
        "no_running_instance",
        "resourceActions.blocked.noRunningInstance",
      ],
    ] as const;
    for (const [action, precondition, key] of cases) {
      const state = snapshot([{ action, outcome: "allowed", precondition }]);
      const decision = decide(state, action as ResourceActionId);
      expect(decision?.precondition).toBe(precondition);
      const presentation = presentAction(decision);
      expect(presentation.kind).toBe("blocked");
      if (presentation.kind === "blocked") {
        expect(blockedReasonKey(presentation.precondition, action)).toBe(key);
      }
    }
    expect(blockedReasonKey("paid_plan_required", "restart")).toBe(
      "resourceActions.blocked.paidPlanRequired",
    );
    expect(blockedReasonKey("scale_plan_required", "restart")).toBe(
      "resourceActions.blocked.scalePlanRequired",
    );
  });

  it("blocks every other precondition with its reason intact", () => {
    const preconditions = [
      "suspended",
      "not_suspended",
      "no_active_deploy",
      "no_active_run",
      "no_eligible_rollback_target",
      "billing_blocked",
      "expired",
      "free_hours_exhausted",
      "bandwidth_exhausted",
      "high_egress",
      "paid_plan_required",
      "scale_plan_required",
      "no_running_instance",
      "no_successful_build",
      "recovery_failed",
      "unavailable",
    ] as const;
    for (const precondition of preconditions) {
      const only = snapshot([
        { action: "restart", outcome: "allowed", precondition },
      ]);
      const presentation = presentAction(decide(only, "restart"));
      expect(presentation.kind).toBe("blocked");
      if (presentation.kind === "blocked") {
        expect(presentation.precondition).toBe(precondition);
        expect(
          blockedReasonKey(presentation.precondition, "restart"),
        ).toContain("resourceActions.blocked.");
      }
    }
  });

  it("fails closed on a stale snapshot, exactly at the window boundary", () => {
    const at = 1_000_000;
    const rows = [
      {
        action: "restart",
        outcome: "allowed",
        reason: null,
        precondition: null,
      },
      {
        action: "suspend",
        outcome: "allowed",
        reason: null,
        precondition: "suspended",
      },
    ];
    const state = toResourceSnapshot("tea-a", "srv-one", rows, at);
    const lastFresh = at + CAPABILITY_FRESHNESS_MS - 1;
    const stale = at + CAPABILITY_FRESHNESS_MS;
    expect(resourceSnapshotIsFresh(state, lastFresh)).toBe(true);
    expect(resourceSnapshotIsFresh(state, stale)).toBe(false);
    expect(
      resourceDecision(state, "tea-a", "srv-one", "restart", lastFresh)
        ?.outcome,
    ).toBe("allowed");
    expect(resourceDecision(state, "tea-a", "srv-one", "restart", stale)).toBe(
      null,
    );
    expect(isExecutable(state, "tea-a", "srv-one", "restart", lastFresh)).toBe(
      true,
    );
    expect(isExecutable(state, "tea-a", "srv-one", "restart", stale)).toBe(
      false,
    );
    expect(
      blockedPrecondition(state, "tea-a", "srv-one", "suspend", stale),
    ).toBe("");
  });
});

describe("resource snapshot binding, stamping and expiry", () => {
  const binding: ResourceSnapshotBinding = {
    workspaceId: "tea-a",
    resourceId: "srv-one",
    generation: 7,
  };
  const rows = [
    { action: "restart", outcome: "allowed", reason: null, precondition: null },
  ];
  const reduce = (
    events: readonly ResourceSnapshotEvent[],
  ): ResourceSnapshotState =>
    events.reduce(resourceSnapshotReducer, initialResourceSnapshotState);
  const answer = (
    at: number,
    under: ResourceSnapshotBinding = binding,
  ): ResourceSnapshotEvent => ({
    type: "answer",
    binding: under,
    snapshot: toResourceSnapshot(under.workspaceId, under.resourceId, rows, at),
  });
  const rebind = (
    next: ResourceSnapshotBinding | null,
  ): ResourceSnapshotEvent => ({ type: "rebind", binding: next });
  const projected = (
    state: ResourceSnapshotState,
    at: number,
    under: ResourceSnapshotBinding | null = binding,
  ) => projectResourceSnapshot(state, under, at);

  it("keeps a ready Restart across several windows of successful renewals", () => {
    const t0 = 1_000_000;
    let state = reduce([rebind(binding), answer(t0)]);
    expect(projected(state, t0).status).toBe("ready");
    // Each renewal lands 5 s before expiry, inside the window: the kept
    // answer stays ready (and executable) while the renewal is in flight,
    // and seamlessly ready once it lands — never checking or unavailable.
    for (let k = 1; k <= 3; k += 1) {
      const issued = t0 + k * (CAPABILITY_FRESHNESS_MS - 5_000);
      state = resourceSnapshotReducer(state, { type: "begin", binding });
      const inFlight = projected(state, issued + 1_000);
      expect(inFlight.status).toBe("ready");
      if (inFlight.status === "ready") {
        expect(inFlight.refreshing).toBe(true);
        expect(
          isExecutable(
            inFlight.snapshot,
            "tea-a",
            "srv-one",
            "restart",
            issued + 1_000,
          ),
        ).toBe(true);
      }
      state = resourceSnapshotReducer(state, answer(issued + 2_000));
      expect(projected(state, issued + 2_000).status).toBe("ready");
      expect(
        projected(state, issued + 2_000 + CAPABILITY_FRESHNESS_MS - 1).status,
      ).toBe("ready");
    }
  });

  it("keeps the answer visible but blocked on a generation bump, and drops it on a workspace change", () => {
    const t0 = 2_000_000;
    const next: ResourceSnapshotBinding = { ...binding, generation: 8 };
    let state = reduce([rebind(binding), answer(t0)]);
    expect(projected(state, t0 + 10_000).status).toBe("ready");
    state = resourceSnapshotReducer(state, rebind(next));
    // Generation-only: the kept answer stays on screen, blocked, until the
    // re-read lands under the new generation.
    const bumped = projected(state, t0 + 10_000, next);
    expect(bumped.status).toBe("ready");
    if (bumped.status === "ready") expect(bumped.blocked).toBe(true);
    // A fetch issued under the old generation landing now must not stamp:
    // its rows are the previous generation's decisions.
    state = resourceSnapshotReducer(state, answer(t0 + 11_000));
    const stillBlocked = projected(state, t0 + 11_000, next);
    expect(stillBlocked.status).toBe("ready");
    if (stillBlocked.status === "ready")
      expect(stillBlocked.blocked).toBe(true);
    state = resourceSnapshotReducer(state, answer(t0 + 12_000, next));
    const landed = projected(state, t0 + 12_000, next);
    expect(landed.status).toBe("ready");
    if (landed.status === "ready") expect(landed.blocked).toBe(false);
    // A workspace change is another target's answer: dropped at once.
    const other: ResourceSnapshotBinding = { ...next, workspaceId: "tea-b" };
    state = resourceSnapshotReducer(state, rebind(other));
    expect(projected(state, t0 + 12_000, other).status).toBe("checking");
  });

  it("reads a failed renewal unavailable only past the window", () => {
    const t0 = 3_000_000;
    let state = reduce([
      rebind(binding),
      answer(t0),
      { type: "begin", binding },
      { type: "fail", binding },
    ]);
    expect(projected(state, t0 + 26_000).status).toBe("ready");
    expect(projected(state, t0 + CAPABILITY_FRESHNESS_MS - 1).status).toBe(
      "ready",
    );
    expect(projected(state, t0 + CAPABILITY_FRESHNESS_MS).status).toBe(
      "unavailable",
    );
    const kept = state.snapshot;
    expect(kept === null).toBe(false);
    if (kept)
      expect(
        isExecutable(kept, "tea-a", "srv-one", "restart", t0 + 26_000),
      ).toBe(true);
    // A first read that fails (nothing kept) is unavailable at once.
    const failed = reduce([
      rebind(binding),
      { type: "begin", binding },
      { type: "fail", binding },
    ]);
    expect(projected(failed, t0).status).toBe("unavailable");
  });

  it("keeps the answer visible but blocked on an evidence change until the re-read lands", () => {
    const t0 = 4_000_000;
    let state = reduce([
      rebind(binding),
      answer(t0),
      { type: "invalidate", binding },
    ]);
    const blocked = projected(state, t0 + 1_000);
    expect(blocked.status).toBe("ready");
    if (blocked.status === "ready") {
      expect(blocked.blocked).toBe(true);
      expect(blocked.snapshot.receivedAt).toBe(t0);
    }
    state = resourceSnapshotReducer(state, answer(t0 + 2_000));
    const landed = projected(state, t0 + 2_000);
    expect(landed.status).toBe("ready");
    if (landed.status === "ready") expect(landed.blocked).toBe(false);
    // Waiting past the window it stays in place, and still nothing runs on it.
    const stale = t0 + CAPABILITY_FRESHNESS_MS;
    const waiting = projected(
      reduce([rebind(binding), answer(t0), { type: "invalidate", binding }]),
      stale,
    );
    expect(waiting.status).toBe("ready");
    if (waiting.status === "ready") {
      expect(waiting.blocked).toBe(true);
      expect(
        shownDecision(waiting.snapshot, "tea-a", "srv-one", "restart")?.outcome,
      ).toBe("allowed");
      expect(
        isExecutable(waiting.snapshot, "tea-a", "srv-one", "restart", stale),
      ).toBe(false);
      expect(
        shownDecision(waiting.snapshot, "tea-b", "srv-one", "restart"),
      ).toBe(null);
    }
    // A failed invalidating re-read drops the kept answer at once.
    state = reduce([
      rebind(binding),
      answer(t0),
      { type: "invalidate", binding },
      { type: "fail", binding },
    ]);
    expect(projected(state, t0 + 1_000).status).toBe("unavailable");
  });

  it("never stamps an answer bound to another resource or workspace", () => {
    const t0 = 5_000_000;
    const foreign: ResourceSnapshotEvent = {
      type: "answer",
      binding,
      snapshot: toResourceSnapshot("tea-a", "srv-two", rows, t0),
    };
    const state = reduce([rebind(binding), foreign]);
    expect(projected(state, t0).status).toBe("checking");
    expect(projected(state, t0, null).status).toBe("checking");
  });
});
