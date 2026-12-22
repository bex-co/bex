import { describe, expect, it } from "vitest";
import {
  datastoreUrlKey,
  datastoreUrlOptions,
  groupDatastoreOptions,
  type DatastoreUrlPermissions,
  type DatastoreUrlScope,
  type DatastoreUrlSources,
} from "../datastore-url";

// w4/m1190: which datastores Add variable › Datastore URL offers, in which
// group and order, as Render's editor filters `servicesForOwnerToLinkSearch`
// (`rr`, `ir`, `ur`, `dr`). Every id and name here is made up.

const ADMIN: DatastoreUrlPermissions = {
  canViewSensitive: true,
  canManage: true,
};
const DEVELOPER: DatastoreUrlPermissions = {
  canViewSensitive: true,
  canManage: false,
};

const environments = [
  {
    id: "evm-prod",
    projectId: "prj-shop",
    name: "Production",
    protectedStatus: "protected",
    networkIsolationEnabled: false,
  },
  {
    id: "evm-stage",
    projectId: "prj-shop",
    name: "Staging",
    protectedStatus: "unprotected",
    networkIsolationEnabled: false,
  },
  {
    id: "evm-vault",
    projectId: "prj-bank",
    name: "Vault",
    protectedStatus: "unprotected",
    networkIsolationEnabled: true,
  },
  {
    id: "evm-sealed",
    projectId: "prj-bank",
    name: "Sealed",
    protectedStatus: "unprotected",
    networkIsolationEnabled: true,
  },
];
const projects = [
  { id: "prj-shop", name: "Shop" },
  { id: "prj-bank", name: "Bank" },
];

function db(
  id: string,
  environmentId: string | null,
  extra: Partial<{
    suspended: string;
    dataCenter: { id: string } | null;
    readReplicas: Array<{ id: string; name: string }>;
  }> = {},
) {
  return {
    id,
    name: id,
    environmentId,
    suspended: "not_suspended",
    dataCenter: { id: "fsn1" },
    readReplicas: [],
    ...extra,
  };
}

function kv(id: string, environmentId: string | null) {
  return {
    id,
    name: id,
    environmentId,
    suspended: "not_suspended",
    dataCenter: { id: "fsn1" },
  };
}

function scope(environmentId: string | null): DatastoreUrlScope {
  return { ownerId: "tea-own", environmentId, dataCenterId: "fsn1" };
}

function names(
  sources: DatastoreUrlSources,
  at: DatastoreUrlScope,
  permissions = ADMIN,
) {
  return datastoreUrlOptions(
    { projects, workspaceEnvironments: environments, ...sources },
    at,
    permissions,
  ).map((option) => option.name);
}

describe("who sees which datastore", () => {
  const sources = {
    databases: [db("pg-prod", "evm-prod"), db("pg-stage", "evm-stage")],
    keyValues: [kv("kv-prod", "evm-prod"), kv("kv-loose", null)],
  };

  it("lists a protected environment's datastores to an Admin alone (w4/m594)", () => {
    expect(names(sources, scope(null), ADMIN)).toEqual([
      "kv-prod",
      "pg-prod",
      "pg-stage",
      "kv-loose",
    ]);
    expect(names(sources, scope(null), DEVELOPER)).toEqual([
      "pg-stage",
      "kv-loose",
    ]);
  });

  it("lists nothing to a member who may not read a connection URL", () => {
    expect(
      names(sources, scope(null), { canViewSensitive: false, canManage: true }),
    ).toEqual([]);
  });

  it("gives a service in an isolated environment only that environment's datastores", () => {
    const isolated = {
      databases: [
        db("pg-vault", "evm-vault"),
        db("pg-sealed", "evm-sealed"),
        db("pg-stage", "evm-stage"),
        db("pg-loose", null),
      ],
      keyValues: [kv("kv-vault", "evm-vault")],
    };
    expect(names(isolated, scope("evm-vault"))).toEqual([
      "kv-vault",
      "pg-vault",
    ]);
  });

  it("gives any other service the datastores outside an isolated environment", () => {
    const mixed = {
      databases: [
        db("pg-vault", "evm-vault"),
        db("pg-stage", "evm-stage"),
        db("pg-loose", null),
      ],
    };
    for (const at of [scope(null), scope("evm-stage"), scope("evm-prod")]) {
      expect(names(mixed, at)).toEqual(["pg-stage", "pg-loose"]);
    }
  });

  it("offers nothing that depends on an environment the lists do not hold", () => {
    // A datastore in an environment the member's lists lack may be protected.
    expect(
      names({ databases: [db("pg-unknown", "evm-gone")] }, scope(null)),
    ).toEqual([]);
    // A service whose environment is unknown may be isolated.
    expect(
      names({ databases: [db("pg-loose", null)] }, scope("evm-gone")),
    ).toEqual([]);
  });

  it("does not offer a suspended datastore, as the empty state says", () => {
    expect(
      names(
        {
          databases: [
            db("pg-asleep", null, { suspended: "suspended" }),
            db("pg-awake", null),
          ],
        },
        scope(null),
      ),
    ).toEqual(["pg-awake"]);
  });
});

describe("what each option reads", () => {
  it("offers each read replica under its own name, read through its primary", () => {
    const [replica, primary] = datastoreUrlOptions(
      {
        databases: [
          db("pg-main", null, {
            readReplicas: [{ id: "pg-main-r1", name: "main-replica" }],
          }),
        ],
      },
      scope(null),
      ADMIN,
    );
    expect(primary).toMatchObject({
      id: "pg-main",
      kind: "postgres",
      sourceId: "pg-main",
      replicaName: null,
    });
    expect(replica).toMatchObject({
      id: "pg-main-r1",
      kind: "postgres",
      sourceId: "pg-main",
      replicaName: "main-replica",
      name: "main-replica",
    });
  });

  it("gives a datastore in the service's data center its Internal URL, another its External URL", () => {
    const options = datastoreUrlOptions(
      {
        databases: [
          db("pg-here", null),
          db("pg-there", null, { dataCenter: { id: "ash" } }),
          // A read that names no data center is bex's one (ADR128 D2).
          db("pg-unnamed", null, { dataCenter: null }),
        ],
      },
      scope(null),
      ADMIN,
    );
    expect(
      Object.fromEntries(options.map((o) => [o.name, o.internal])),
    ).toEqual({ "pg-here": true, "pg-there": false, "pg-unnamed": true });
  });

  it("adds DATABASE_URL for Postgres and REDIS_URL for Key Value, Render's `$n`", () => {
    expect(datastoreUrlKey("postgres")).toBe("DATABASE_URL");
    expect(datastoreUrlKey("keyvalue")).toBe("REDIS_URL");
  });
});

describe("Render's order and groups", () => {
  it("lists grouped datastores by project, environment and name, then ungrouped ones by name", () => {
    expect(
      names(
        {
          databases: [
            db("pg-10", null),
            db("pg-2", null),
            db("pg-stage", "evm-stage"),
            db("pg-prod-b", "evm-prod"),
            db("pg-prod-a", "evm-prod"),
          ],
          keyValues: [kv("kv-vault", "evm-vault"), kv("kv-1", null)],
        },
        scope(null),
      ),
      // Bank's Vault is isolated, so out of reach from no environment.
    ).toEqual(["pg-prod-a", "pg-prod-b", "pg-stage", "kv-1", "pg-2", "pg-10"]);
  });

  it("puts the service's data center first and keeps the order within each group", () => {
    const options = datastoreUrlOptions(
      {
        projects,
        workspaceEnvironments: environments,
        databases: [
          db("pg-far", "evm-stage", { dataCenter: { id: "ash" } }),
          db("pg-near", null),
          db("pg-near-staged", "evm-stage"),
        ],
      },
      scope(null),
      ADMIN,
    );
    const groups = groupDatastoreOptions(options, "");
    expect(groups.internal.map((o) => o.name)).toEqual([
      "pg-near-staged",
      "pg-near",
    ]);
    expect(groups.external.map((o) => o.name)).toEqual(["pg-far"]);
  });
});

describe("search", () => {
  // w4/858: Render's `ee`, fuzzysort 3.1.0 at threshold 0.4 over the name,
  // the environment's name and the project's name.
  const [staged] = datastoreUrlOptions(
    {
      projects,
      workspaceEnvironments: environments,
      databases: [db("orders-db", "evm-stage")],
    },
    scope(null),
    ADMIN,
  );
  const matches = (query: string) =>
    groupDatastoreOptions([staged], query).internal.includes(staged);

  it("matches the name, the environment or the project, in any case", () => {
    for (const query of ["ORDERS", "staging", "shop"]) {
      expect(matches(query)).toBe(true);
    }
    expect(matches("billing")).toBe(false);
    expect(matches("bdro")).toBe(false);
  });

  // Each dropped query holds its characters in order in that key, which a
  // match without fuzzysort's score kept.
  it.each([
    ["the name", "ordb", "orsb"],
    ["the environment's name", "stag", "sng"],
    ["the project's name", "sho", "shp"],
  ])(
    "keeps a match on %s scoring 0.4 or more and drops a scattered one",
    (_, kept, dropped) => {
      expect(matches(kept)).toBe(true);
      expect(matches(dropped)).toBe(false);
    },
  );

  it("scores the query's words together, split at spaces and slashes", () => {
    expect(matches("shop / staging")).toBe(true);
    expect(matches("shop/staging")).toBe(true);
    expect(matches("shop/vault")).toBe(false);
    // Each word is in order somewhere, but "sng" pulls the score under 0.4.
    expect(matches("shop sng")).toBe(false);
  });

  it("keeps nothing for a query of spaces and slashes alone, as Render's does", () => {
    expect(groupDatastoreOptions([staged], "")).toEqual({
      internal: [staged],
      external: [],
    });
    for (const query of [" ", " / "]) {
      expect(groupDatastoreOptions([staged], query)).toEqual({
        internal: [],
        external: [],
      });
    }
  });

  it("keeps Render's order, not the score's", () => {
    const options = datastoreUrlOptions(
      { databases: [db("orders-db", null), db("old-orders", null)] },
      scope(null),
      ADMIN,
    );
    expect(options.map((o) => o.name)).toEqual(["old-orders", "orders-db"]);
    // "orders-db" scores higher, and still comes second.
    expect(
      groupDatastoreOptions(options, "orders").internal.map((o) => o.name),
    ).toEqual(["old-orders", "orders-db"]);
  });

  it("filters before grouping, so a search can empty both groups", () => {
    const groups = groupDatastoreOptions([staged], "nothing-like-it");
    expect(groups).toEqual({ internal: [], external: [] });
  });
});
