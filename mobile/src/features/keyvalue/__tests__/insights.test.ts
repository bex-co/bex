import fs from "fs";
import path from "path";
import { Kind, parse } from "graphql";
import {
  buildKeyValueInsightSnapshot,
  keyValueConnectionHealth,
  keyValueMetricFailure,
  keyValueRowFailure,
} from "../insights";

describe("Key Value mobile read-only insights", () => {
  it("derives connection availability without treating suspension as healthy", () => {
    expect(
      keyValueConnectionHealth({
        status: "available",
        suspended: "not_suspended",
      }),
    ).toBe("available");
    expect(
      keyValueConnectionHealth({ status: "available", suspended: "suspended" }),
    ).toBe("suspended");
    expect(
      keyValueConnectionHealth({ status: "available", suspended: true }),
    ).toBe("suspended");
    expect(
      keyValueConnectionHealth({ status: "creating", suspended: false }),
    ).toBe("creating");
    expect(
      keyValueConnectionHealth({ status: "unavailable", suspended: false }),
    ).toBe("unavailable");
    expect(
      keyValueConnectionHealth({ status: "ready", suspended: false }),
    ).toBe("unknown");
  });

  it("has a health for every status the server gives a store", () => {
    const read = (file: string) =>
      fs.readFileSync(
        path.resolve(process.cwd(), "../lego/backend/internal", file),
        "utf8",
      );
    const shared = read("core/datastore_status.go");
    const body = (source: string, name: string) => {
      const start = source.indexOf(`func ${name}(`);
      if (start === -1) throw new Error(`Go source no longer has ${name}`);
      return source.slice(start, source.indexOf("\n}\n", start));
    };
    // Each return is a literal, a core constant, or a core helper that returns
    // constants. Any other form fails here instead of going unread.
    const answers = (source: string): string[] =>
      [...source.matchAll(/\breturn (.+)/g)].flatMap(([, value]) => {
        const literal = value.match(/^"([^"]+)"$/);
        if (literal) return [literal[1]];
        const name = value.match(/^(?:core\.)?(Datastore\w+)(\()?/);
        if (name?.[2]) return answers(body(shared, name[1]));
        const constant =
          name && shared.match(new RegExp(`\\b${name[1]}\\s*=\\s*"([^"]+)"`));
        if (!constant) throw new Error(`cannot read "return ${value}"`);
        return [constant[1]];
      });
    const statuses = [
      ...new Set(answers(body(read("keyvalue/service.go"), "kvStatus"))),
    ];
    expect(statuses.length >= 4).toBe(true);
    expect(
      statuses.filter(
        (status) =>
          keyValueConnectionHealth({ status, suspended: "not_suspended" }) ===
          "unknown",
      ),
    ).toEqual([]);
    expect(
      keyValueConnectionHealth({ status: "config_restart", suspended: false }),
    ).toBe("restarting");
    expect(
      keyValueConnectionHealth({
        status: "config_restart",
        suspended: "suspended",
      }),
    ).toBe("suspended");
  });

  it("keeps real latest samples and never invents capacity or freshness", () => {
    const snapshot = buildKeyValueInsightSnapshot({
      disk: [series("bytes", [["2026-08-02T10:00:00Z", 25]])],
      diskCapacity: [series("bytes", [["2026-08-02T10:00:01Z", 100]])],
      memory: [series("bytes", [["2026-08-02T10:00:02Z", 42]])],
      connections: [series("count", [["2026-08-02T10:00:03Z", 3]])],
    });
    expect(snapshot.diskUsedPercent).toBe(25);
    expect(snapshot.latestAt).toBe("2026-08-02T10:00:03.000Z");
    expect(snapshot.connections.current).toBe(3);

    const absent = buildKeyValueInsightSnapshot({
      disk: [series("bytes", [["2026-08-02T10:00:00Z", 25]])],
      diskCapacity: [],
    });
    expect(absent.diskUsedPercent).toBe(null);
    expect(
      buildKeyValueInsightSnapshot({
        disk: [series("bytes", [["2026-08-02T10:00:00Z", 25]])],
        diskCapacity: [series("bytes", [["2026-08-02T10:00:00Z", 0]])],
      }).diskUsedPercent,
    ).toBe(null);
    expect(
      buildKeyValueInsightSnapshot({
        disk: [series("bytes", [["2026-08-02T10:00:00Z", -1]])],
        diskCapacity: [series("bytes", [["2026-08-02T10:00:00Z", 100]])],
      }).diskUsedPercent,
    ).toBe(null);
    expect(buildKeyValueInsightSnapshot(undefined).latestAt).toBe(null);
  });

  it("classifies only the failed alias and preserves a partial payload", () => {
    const error = {
      errors: [
        {
          message: "metrics source not configured",
          path: ["memory"],
        },
      ],
    };
    expect(keyValueMetricFailure(error, "memory")).toBe("unavailable");
    expect(keyValueMetricFailure(error, "connections")).toBe(null);
    for (const alias of [
      "disk",
      "diskCapacity",
      "memory",
      "connections",
    ] as const) {
      expect(keyValueMetricFailure(new Error("network failed"), alias)).toBe(
        "error",
      );
    }
  });

  it("calls a row old where what failed still has a value, and failed where it has none", () => {
    const storage = ["disk", "diskCapacity"] as const;
    const sample = [series("bytes", [["2026-12-21T00:00:00Z", 1]])];
    const both = buildKeyValueInsightSnapshot({
      disk: sample,
      diskCapacity: sample,
    });
    const diskOnly = buildKeyValueInsightSnapshot({ disk: sample });
    const lost = new Error("network failed");
    const refused = (alias: string, message = "timed out") => ({
      errors: [{ message, path: [alias] }],
    });
    expect(keyValueRowFailure(null, both, storage)).toBe(null);
    expect(keyValueRowFailure(refused("memory"), both, storage)).toBe(null);
    expect(keyValueRowFailure(lost, both, storage)).toBe("stale");
    expect(keyValueRowFailure(refused("diskCapacity"), both, storage)).toBe(
      "stale",
    );
    // The value on screen is new; the one that failed was never there.
    expect(keyValueRowFailure(refused("diskCapacity"), diskOnly, storage)).toBe(
      "error",
    );
    expect(keyValueRowFailure(lost, diskOnly, storage)).toBe("stale");
    expect(keyValueRowFailure(lost, diskOnly, ["memory"])).toBe("error");
    expect(
      keyValueRowFailure(
        refused("disk", "metrics source not configured"),
        both,
        storage,
      ),
    ).toBe("unavailable");
  });

  it("queries only the four safe read-only metric aliases", () => {
    const document = fs.readFileSync(
      path.resolve(process.cwd(), "src/features/keyvalue/api/insights.graphql"),
      "utf8",
    );
    const parsed = parse(document);
    const operation = parsed.definitions.find(
      (definition) => definition.kind === Kind.OPERATION_DEFINITION,
    );
    expect(
      String(
        operation?.kind === Kind.OPERATION_DEFINITION
          ? operation.operation
          : undefined,
      ),
    ).toBe("query");
    expect(
      operation?.kind === Kind.OPERATION_DEFINITION
        ? operation.selectionSet.selections.flatMap((selection) =>
            selection.kind === Kind.FIELD ? [selection.alias?.value] : [],
          )
        : [],
    ).toEqual(["disk", "diskCapacity", "memory", "connections"]);
    expect(
      /connectionString|password|secret|ipAllowList|maxmemory|persistence|plan|mutation/i.test(
        document.replace(/#.*$/gm, ""),
      ),
    ).toBe(false);
  });
});

function series(
  unit: string,
  values: Array<[string, number]>,
): {
  unit: string;
  labels: null;
  values: Array<{ time: string; value: number }>;
} {
  return {
    unit,
    labels: null,
    values: values.map(([time, value]) => ({ time, value })),
  };
}
