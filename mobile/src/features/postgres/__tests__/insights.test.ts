import fs from "fs";
import path from "path";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { parse, visit } from "graphql";
import {
  compactPostgresTableInsights,
  isPostgresInsightAnswer,
  mergePostgresInsightState,
  postgresInsightBlock,
  postgresInsightFailure,
  postgresInsightRefusal,
  postgresInsightState,
} from "../insights";

const refusedWith = (sentence: string) =>
  new CombinedGraphQLErrors({
    errors: [{ message: `service unavailable: ${sentence}` }],
  });

describe("Postgres mobile insights", () => {
  it("distinguishes empty, stale, degraded, and failed observations", () => {
    expect(
      postgresInsightState({
        hasData: false,
        failure: null,
        observedAt: null,
      }),
    ).toBe("loading");
    expect(
      postgresInsightState({
        hasData: true,
        failure: null,
        observedAt: 1_000,
        now: 65_999,
        staleAfterMs: 65_000,
      }),
    ).toBe("current");
    expect(
      postgresInsightState({
        hasData: true,
        failure: null,
        observedAt: 1_000,
        now: 66_000,
        staleAfterMs: 65_000,
      }),
    ).toBe("stale");
    expect(
      postgresInsightState({
        hasData: true,
        failure: "transport-error",
        observedAt: 1_000,
      }),
    ).toBe("degraded");
    expect(
      postgresInsightState({
        hasData: false,
        failure: "transport-error",
        observedAt: null,
      }),
    ).toBe("transport-error");
    expect(
      postgresInsightState({
        hasData: false,
        failure: "source-unavailable",
        observedAt: null,
      }),
    ).toBe("source-unavailable");
    expect(
      postgresInsightState({
        hasData: true,
        failure: "source-unavailable",
        observedAt: 1_000,
      }),
    ).toBe("degraded");
    for (const observedAt of [Number.NaN, Number.POSITIVE_INFINITY]) {
      expect(
        postgresInsightState({
          hasData: true,
          failure: null,
          observedAt,
        }),
      ).toBe("loading");
    }
  });

  it("calls data that a failed read left standing old, never current or partial", () => {
    const kept = {
      hasData: true,
      stale: true,
      failure: "transport-error" as const,
      observedAt: 1_000,
      now: 1_000,
    };
    expect(postgresInsightState(kept)).toBe("stale");
    // A lost read is no news of a database that is stopped.
    expect(postgresInsightState({ ...kept, block: "suspended" })).toBe(
      "suspended",
    );
    // From the cache of an earlier visit: when it was received is not known.
    expect(postgresInsightState({ ...kept, observedAt: null })).toBe("stale");
  });

  it("takes only the server's refusal for an answer", () => {
    const coded = (errorCode: string) =>
      new CombinedGraphQLErrors({
        errors: [{ message: "refused", extensions: { errorCode } }],
      });
    for (const error of [
      refusedWith("database is suspended; resume it to run SQL"),
      refusedWith("database is upgrading; run SQL once it is available"),
      coded("NOT_FOUND"),
      coded("FORBIDDEN"),
    ])
      expect(isPostgresInsightAnswer(error)).toBe(true);
    for (const error of [
      undefined,
      new Error("Network request failed"),
      refusedWith("database ran out of storage and cannot start"),
      coded("INTERNAL"),
    ])
      expect(isPostgresInsightAnswer(error)).toBe(false);
  });

  it("distinguishes the stable missing-source signal from transport errors", () => {
    expect(
      postgresInsightFailure(
        new Error("metrics source not configured: prometheus disabled"),
      ),
    ).toBe("source-unavailable");
    expect(
      postgresInsightFailure({
        graphQLErrors: [{ extensions: { code: "METRICS_UNAVAILABLE" } }],
      }),
    ).toBe("source-unavailable");
    // w2/m879: the HTTP status under `code`, the code under `errorCode`.
    expect(
      postgresInsightFailure({
        errors: [
          {
            message: "unavailable",
            extensions: { code: 503, errorCode: "METRICS_UNAVAILABLE" },
          },
        ],
      }),
    ).toBe("source-unavailable");
    expect(postgresInsightFailure(new Error("Network request failed"))).toBe(
      "transport-error",
    );
    expect(postgresInsightFailure(null)).toBe(null);
  });

  it("reads a stopped or starting database from its status, not as a failure", () => {
    const cases = [
      ["suspended", "suspended", "suspended"],
      ["config_restart", "suspended", "suspended"],
      ["config_restart", "not_suspended", "starting"],
      ["creating", "not_suspended", "starting"],
      ["upgrading", "not_suspended", "starting"],
      ["recovery_in_progress", "not_suspended", "starting"],
      ["available", "not_suspended", null],
      ["unavailable", "not_suspended", null],
      ["recovery_failed", "not_suspended", null],
      [null, null, null],
    ] as const;
    for (const [status, suspended, expected] of cases) {
      expect(postgresInsightBlock({ status, suspended })).toBe(expected);
    }

    const refusal = refusedWith("database is suspended; resume it to run SQL");
    expect(postgresInsightFailure(refusal, "suspended")).toBe(null);
    expect(postgresInsightFailure(refusal)).toBe("transport-error");
    const outage = new Error("Network request failed");
    expect(postgresInsightFailure(outage, "suspended")).toBe("transport-error");

    // An observation from before the suspension is not the current answer.
    const seen = { hasData: true, observedAt: 1_000, now: 1_000 };
    expect(
      postgresInsightState({ ...seen, failure: null, block: "suspended" }),
    ).toBe("suspended");
    expect(
      postgresInsightState({
        hasData: false,
        observedAt: null,
        failure: "transport-error",
        block: "suspended",
      }),
    ).toBe("transport-error");
  });

  it("reads why the server refused from each sentence the backend can send", () => {
    // The refusal has no code, so its wording is the contract: a changed
    // sentence must fail here, not turn into a "Connection error".
    const go = fs.readFileSync(
      path.resolve(
        process.cwd(),
        "../lego/backend/internal/postgres/insights.go",
      ),
      "utf8",
    );
    const body = go.slice(go.indexOf("func requireQueryable("));
    const source = body.slice(0, body.indexOf("\n}\n"));
    const sentences = [...source.matchAll(/Errorf\("%w: ([^"]+)"/g)].map(
      (match) => match[1],
    );
    const template = "database is %s; run SQL once it is available";
    expect(sentences).toContain(template);
    const states = [...source.matchAll(/:\s+"([^"]+)",/g)].map(
      (match) => match[1],
    );
    expect(states.length).toBe(4);
    for (const state of states) {
      expect(
        postgresInsightRefusal(refusedWith(template.replace("%s", state))),
      ).toBe("starting");
    }
    const suspended = sentences.filter((text) => text.includes("suspended"));
    expect(suspended.length).toBe(1);
    expect(postgresInsightRefusal(refusedWith(suspended[0]))).toBe("suspended");
    // The rest are failures, not a database that is stopped or starting.
    const failures = sentences.filter(
      (text) => text !== template && text !== suspended[0],
    );
    expect(failures.length > 0).toBe(true);
    for (const text of failures)
      expect(postgresInsightRefusal(refusedWith(text))).toBe(null);
    expect(postgresInsightRefusal(new Error("Network request failed"))).toBe(
      null,
    );
  });

  it("preserves composite insight-state precedence", () => {
    const cases = [
      ["source-unavailable", "loading", "source-unavailable"],
      ["source-unavailable", "current", "degraded"],
      ["source-unavailable", "transport-error", "transport-error"],
      ["empty", "current", "degraded"],
      ["empty", "stale", "empty"],
      ["stale", "current", "stale"],
      ["suspended", "suspended", "suspended"],
      ["starting", "transport-error", "degraded"],
    ] as const;
    for (const [left, right, expected] of cases) {
      expect(mergePostgresInsightState(left, right)).toBe(expected);
      expect(mergePostgresInsightState(right, left)).toBe(expected);
    }
  });

  it("joins compact table sizes and scans while keeping missing data honest", () => {
    expect(
      compactPostgresTableInsights(
        [
          { schema: "public", name: "orders", sizePretty: "12 MB" },
          { schema: "public", name: "users", sizePretty: "4 MB" },
        ],
        [
          {
            schema: "public",
            name: "users",
            seqScans: 20,
            indexScans: 3,
            deadRows: 5,
          },
          {
            schema: "public",
            name: "orders",
            seqScans: 1,
            indexScans: 30,
            deadRows: 0,
          },
        ],
      ),
    ).toEqual([
      {
        key: "public.users",
        label: "public.users",
        sizePretty: "4 MB",
        seqScans: 20,
        indexScans: 3,
        deadRows: 5,
      },
      {
        key: "public.orders",
        label: "public.orders",
        sizePretty: "12 MB",
        seqScans: 1,
        indexScans: 30,
        deadRows: 0,
      },
    ]);
    expect(
      compactPostgresTableInsights(
        [{ schema: "public", name: "size_only", sizePretty: "1 MB" }],
        [],
      )[0],
    ).toEqual({
      key: "public.size_only",
      label: "public.size_only",
      sizePretty: "1 MB",
      seqScans: null,
      indexScans: null,
      deadRows: null,
    });
    expect(
      compactPostgresTableInsights(
        [],
        [
          {
            schema: "public",
            name: "invalid_counters",
            seqScans: -1,
            indexScans: Number.NaN,
            deadRows: null,
          },
        ],
      )[0],
    ).toEqual({
      key: "public.invalid_counters",
      label: "public.invalid_counters",
      sizePretty: null,
      seqScans: null,
      indexScans: null,
      deadRows: null,
    });
  });

  it("requests only read-only, non-credential Postgres fields", () => {
    const document = fs.readFileSync(
      path.resolve(process.cwd(), "src/features/postgres/api/insights.graphql"),
      "utf8",
    );
    const fields: string[] = [];
    visit(parse(document), {
      Field: (node) => void fields.push(node.name.value),
    });
    expect(document).toContain('kind: "DATABASE"');
    expect(document).toContain('name: "DISK"');
    expect(document).toContain('name: "DISK_CAPACITY"');
    expect(document).toContain('name: "DB_CONNECTIONS"');
    for (const forbidden of [
      "query",
      "userName",
      "password",
      "databaseConnectionInfo",
      "internalConnectionString",
      "externalConnectionString",
      "psqlCommand",
      "databaseParameterOverrides",
      "databaseRecoveryInfo",
      "databaseIpAllowList",
      "plan",
    ]) {
      expect(fields).not.toContain(forbidden);
    }
    expect(document).not.toContain("REPLICATION_LAG");
    expect((document.match(/^mutation\s/gm) ?? []).length).toBe(0);
  });
});
