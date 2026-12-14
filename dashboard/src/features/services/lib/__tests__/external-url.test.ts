import { describe, expect, it } from "vitest";
import {
  externalUrlKind,
  internalUrlFix,
  type KeyValueHosts,
  type PostgresHosts,
} from "../external-url";

// Fake values throughout: no real credential or host appears in this file.
const DB = "dpg-d0aaaaaaaaaaaaaaaaaa";
const KV = "red-d0bbbbbbbbbbbbbbbbbb";
const scope = { ownerId: "tea-own", region: "oregon" };

const database: PostgresHosts = {
  ownerId: "tea-own",
  externalUrlHost: `${DB}.db.bex.test`,
  externalPoolHost: `${DB}-pool.db.bex.test`,
  internalHost: `${DB}-rw.ns-own.svc`,
  internalPoolHost: `${DB}-pooler.ns-own.svc`,
  readReplicas: [
    {
      connectionInfo: {
        externalHost: `${DB}-ro-reports.db.bex.test`,
        internalHost: `${DB}-ro-reports.ns-own.svc`,
        externalPoolHost: `${DB}-rp-reports.db.bex.test`,
        internalPoolHost: `${DB}-rp-reports.ns-own.svc`,
      },
    },
  ],
};

const keyValue: KeyValueHosts = {
  id: KV,
  ownerId: "tea-own",
  externalUrlHost: `${KV}.kv.bex.test`,
  internalAuth: false,
  // A new store's Service routes through the auth-injecting proxy.
  internalAuthOptional: true,
};

const fix = (
  value: string,
  datastores: {
    databases?: PostgresHosts[];
    keyValues?: KeyValueHosts[];
  } = { databases: [database], keyValues: [keyValue] },
  at = scope,
) => internalUrlFix(value, at, datastores);

describe("externalUrlKind (Render's Gt)", () => {
  it("tells a Key Value URL from a Postgres one, and anything else from both", () => {
    expect(externalUrlKind(`rediss://${KV}:pw@${KV}.kv.bex.test:6379`)).toBe(
      "keyvalue",
    );
    expect(
      externalUrlKind(`postgresql://u:pw@${DB}.db.bex.test:5432/app`),
    ).toBe("postgres");
    for (const value of [
      null,
      "",
      "plain text",
      "https://example.test",
      // Render's two shapes only: no database name, the plain-text redis
      // scheme, and the postgres:// alias are not External URLs.
      `postgresql://u:pw@${DB}.db.bex.test:5432`,
      `redis://${KV}:pw@${KV}.kv.bex.test:6379`,
      `postgres://u:pw@${DB}.db.bex.test:5432/app`,
    ]) {
      expect(externalUrlKind(value)).toBeNull();
    }
  });
});

describe("internalUrlFix", () => {
  it("moves a Postgres primary URL to its internal host, keeping the credentials, database and query, without sslmode=verify-full", () => {
    expect(
      fix(
        `postgresql://app_user:pw@${DB}.db.bex.test:5432/app?sslmode=verify-full&application_name=web`,
      ),
    ).toBe(
      `postgresql://app_user:pw@${DB}-rw.ns-own.svc:5432/app?application_name=web`,
    );
    expect(
      fix(
        `postgresql://app_user:pw@${DB}.db.bex.test:5432/app?sslmode=verify-full`,
      ),
    ).toBe(`postgresql://app_user:pw@${DB}-rw.ns-own.svc:5432/app`);
    // Another sslmode is the user's choice and stays; so does a URL with no
    // port, as Render's hosts are written.
    expect(
      fix(`postgresql://app_user:pw@${DB}.db.bex.test/app?sslmode=require`),
    ).toBe(
      `postgresql://app_user:pw@${DB}-rw.ns-own.svc:5432/app?sslmode=require`,
    );
  });

  it("moves a pool URL to the internal pool on its own port", () => {
    expect(
      fix(`postgresql://app_user:pw@${DB}-pool.db.bex.test:5432/app`),
    ).toBe(`postgresql://app_user:pw@${DB}-pooler.ns-own.svc:6432/app`);
  });

  it("moves a read replica's URL, and its pool's, to that replica's own internal hosts", () => {
    expect(
      fix(`postgresql://app_user:pw@${DB}-ro-reports.db.bex.test:5432/app`),
    ).toBe(`postgresql://app_user:pw@${DB}-ro-reports.ns-own.svc:5432/app`);
    expect(
      fix(`postgresql://app_user:pw@${DB}-rp-reports.db.bex.test:5432/app`),
    ).toBe(`postgresql://app_user:pw@${DB}-rp-reports.ns-own.svc:6432/app`);
  });

  it("matches a private database's External URL on the host it still names", () => {
    // Private: the pool's and the replica's routed hosts are withdrawn,
    // while the External URL keeps its host.
    const privateDb: PostgresHosts = {
      ...database,
      externalPoolHost: null,
      readReplicas: [],
    };
    expect(
      fix(`postgresql://app_user:pw@${DB}.db.bex.test:5432/app`, {
        databases: [privateDb],
      }),
    ).toBe(`postgresql://app_user:pw@${DB}-rw.ns-own.svc:5432/app`);
    // Its pool has no external host while private, so its old URL matches
    // nothing.
    expect(
      fix(`postgresql://app_user:pw@${DB}-pool.db.bex.test:5432/app`, {
        databases: [privateDb],
      }),
    ).toBeNull();
  });

  it("gives a Key Value Render's redis://<id>:<port>, with the credentials only while internal auth is on", () => {
    expect(fix(`rediss://${KV}:pw@${KV}.kv.bex.test:6379`)).toBe(
      `redis://${KV}:6379`,
    );
    expect(
      fix(`rediss://${KV}:pw@${KV}.kv.bex.test:6379`, {
        keyValues: [{ ...keyValue, internalAuth: true }],
      }),
    ).toBe(`redis://${KV}:pw@${KV}:6379`);
  });

  it("keeps the credentials for a store whose Service never cut over to the proxy", () => {
    // internalAuth off but the proxy cutover unrecorded: the served internal
    // URL still carries the password (w8/204), so the fix must too, or the
    // reviewed value fails with NOAUTH.
    expect(
      fix(`rediss://${KV}:pw@${KV}.kv.bex.test:6379`, {
        keyValues: [{ ...keyValue, internalAuthOptional: false }],
      }),
    ).toBe(`redis://${KV}:pw@${KV}:6379`);
    // The operator clears the cutover bit while internal auth is on; either
    // bit keeps the credentials.
    expect(
      fix(`rediss://${KV}:pw@${KV}.kv.bex.test:6379`, {
        keyValues: [
          { ...keyValue, internalAuth: true, internalAuthOptional: false },
        ],
      }),
    ).toBe(`redis://${KV}:pw@${KV}:6379`);
    // A read that never described the cutover keeps them too: the direction
    // that still authenticates.
    expect(
      fix(`rediss://${KV}:pw@${KV}.kv.bex.test:6379`, {
        keyValues: [
          { ...keyValue, internalAuthOptional: undefined },
        ],
      }),
    ).toBe(`redis://${KV}:pw@${KV}:6379`);
  });

  it("replaces only the URL in a value that holds more", () => {
    expect(fix(`  rediss://${KV}:pw@${KV}.kv.bex.test:6379/0 `)).toBe(
      `  redis://${KV}:6379/0 `,
    );
  });

  it("offers the workspace's datastore whatever region it and the service name (w10/066)", () => {
    // A region partitions no private network on bex (ADR128 D5): a service
    // created since w10/m1020 reads back frankfurt, a datastore created
    // before reads back oregon, and the internal URL still connects. The read
    // may carry the region; nothing compares it.
    const oregonDatabase = { ...database, region: "oregon" };
    const oregonKeyValue = { ...keyValue, region: "oregon" };
    const frankfurt = { ownerId: "tea-own", region: "frankfurt" };
    expect(
      fix(
        `postgresql://app_user:pw@${DB}.db.bex.test:5432/app`,
        { databases: [oregonDatabase] },
        frankfurt,
      ),
    ).toBe(`postgresql://app_user:pw@${DB}-rw.ns-own.svc:5432/app`);
    expect(
      fix(
        `rediss://${KV}:pw@${KV}.kv.bex.test:6379`,
        { keyValues: [oregonKeyValue] },
        frankfurt,
      ),
    ).toBe(`redis://${KV}:6379`);
    // A store on another region's shared host is matched by its username.
    expect(
      fix(
        `rediss://${KV}:pw@oregon-keyvalue.kv.bex.test:6379`,
        {
          keyValues: [
            {
              ...oregonKeyValue,
              externalUrlHost: "oregon-keyvalue.kv.bex.test",
            },
          ],
        },
        frankfurt,
      ),
    ).toBe(`redis://${KV}:6379`);
  });

  it("offers nothing in an editor with no region, as an environment group's or a Build Source's", () => {
    // Render's service editor alone passes its region (`regionId`).
    const envGroup = { ownerId: "tea-own", region: "" };
    expect(
      fix(
        `postgresql://app_user:pw@${DB}.db.bex.test:5432/app`,
        undefined,
        envGroup,
      ),
    ).toBeNull();
    expect(
      fix(`rediss://${KV}:pw@${KV}.kv.bex.test:6379`, undefined, envGroup),
    ).toBeNull();
  });

  it("offers nothing for a datastore of another workspace or none of the workspace's", () => {
    const url = `postgresql://app_user:pw@${DB}.db.bex.test:5432/app`;
    const kvUrl = `rediss://${KV}:pw@${KV}.kv.bex.test:6379`;
    expect(
      fix(url, { databases: [{ ...database, ownerId: "tea-other" }] }),
    ).toBeNull();
    // The member may not read it, or it is another workspace's: the
    // workspace's list does not carry it.
    expect(fix(url, { databases: [] })).toBeNull();
    expect(fix(kvUrl, { keyValues: [] })).toBeNull();
    expect(
      fix(
        `postgresql://app_user:pw@dpg-d0cccccccccccccccccc.db.bex.test:5432/app`,
      ),
    ).toBeNull();
    expect(
      fix(kvUrl, { keyValues: [{ ...keyValue, ownerId: "tea-other" }] }),
    ).toBeNull();
  });

  it("matches regional Key Value hosts by username across multiple stores and keeps legacy per-store URLs working", () => {
    const kvA: KeyValueHosts = {
      ...keyValue,
      id: "red-d0aaaaaaaaaaaaaaaaaa",
      externalUrlHost: "oregon-keyvalue.kv.bex.test",
    };
    const kvB: KeyValueHosts = {
      ...keyValue,
      id: "red-d0bbbbbbbbbbbbbbbbbb",
      externalUrlHost: "oregon-keyvalue.kv.bex.test",
      internalAuth: true,
    };
    const stores = { keyValues: [kvA, kvB] };

    // Shared regional host disambiguates by username (must pick kvB, not kvA).
    expect(
      fix(
        `rediss://${kvB.id}:pw@oregon-keyvalue.kv.bex.test:6379`,
        stores,
      ),
    ).toBe(`redis://${kvB.id}:pw@${kvB.id}:6379`);
    expect(
      fix(
        `rediss://${kvA.id}:pw@oregon-keyvalue.kv.bex.test:6379`,
        stores,
      ),
    ).toBe(`redis://${kvA.id}:6379`);

    // A store outside the workspace on the same regional host must not match.
    expect(
      fix(
        "rediss://red-d0cccccccccccccccccc:pw@oregon-keyvalue.kv.bex.test:6379",
        stores,
      ),
    ).toBeNull();

    // Legacy copied per-store SNI URL still matches even when externalUrlHost is regional.
    expect(
      fix(`rediss://${kvB.id}:pw@${kvB.id}.kv.bex.test:6379`, stores),
    ).toBe(`redis://${kvB.id}:pw@${kvB.id}:6379`);
  });

  it("offers nothing for a value that holds no datastore URL", () => {
    for (const value of [
      "",
      "not a url",
      `${DB}.db.bex.test`,
      `https://${DB}.db.bex.test/app`,
      // Already internal.
      `postgresql://app_user:pw@${DB}-rw.ns-own.svc:5432/app`,
      `redis://${KV}:6379`,
    ]) {
      expect(fix(value)).toBeNull();
    }
  });
});
