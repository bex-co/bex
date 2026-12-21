import { describe, expect, it } from "vitest";

import {
  generatedCredentialUsername,
  isReservedPostgresDatabaseName,
  isReservedPostgresRole,
  isValidPostgresIdentifier,
  reservedRoleOwner,
} from "@/features/databases/lib/identifiers";
import { readRepoVectors, repeated } from "@/test/repo-vectors";

// The one table of Postgres identifiers. lego/types/v1alpha1's predicates are
// its source of truth (TestPostgresIdentifierVectors), and the operator's
// TestManagedRolesNeverProjectReservedRoles reads it too, so the form never
// offers a name bex-api refuses or CNPG cannot manage (w5/m118).
const VECTORS = readRepoVectors<{
  name: string;
  repeat?: number;
  valid: boolean;
  reservedRole: boolean;
  credentialReservedBy?: "postgres" | "datadog" | "platform";
  reservedDatabase: boolean;
}>("lego/types/v1alpha1/testdata/postgres-identifiers.json");

describe("the shared Postgres identifier vectors", () => {
  it.each(
    VECTORS.map(
      (v) =>
        [
          repeated(v.name, v.repeat),
          v.valid,
          v.reservedRole,
          v.reservedDatabase,
        ] as const,
    ),
  )(
    "%j: valid %s, reserved role %s, reserved database %s",
    (name, valid, reservedRole, reservedDatabase) => {
      expect(isValidPostgresIdentifier(name)).toBe(valid);
      expect(isReservedPostgresRole(name)).toBe(reservedRole);
      expect(isReservedPostgresDatabaseName(name)).toBe(reservedDatabase);
    },
  );
});

// w6/290: the form names who reserves a role bex-api refuses, from the table
// bex-api's TestCredentialUsernamesFollowTheSharedTable reads: a new credential
// refuses Render's add-user names, while an owner may still be primaryuser or
// render, as Render's create form refuses only postgres.
describe("reservedRoleOwner", () => {
  it.each(
    VECTORS.filter((v) => v.valid && v.repeat == null).map(
      (v) => [v.name, v.credentialReservedBy ?? null] as const,
    ),
  )("%j as a new credential: reserved by %s", (name, by) => {
    expect(reservedRoleOwner(name, "credential")).toBe(by);
    expect(reservedRoleOwner(name, "owner")).toBe(
      by === "platform" ? null : by,
    );
  });

  it("covers every owner the table names", () => {
    const owners = new Set(VECTORS.map((v) => v.credentialReservedBy));
    expect(owners).toEqual(
      new Set([undefined, "postgres", "datadog", "platform"]),
    );
  });
});

// w6/197: a credential created with no username gets one, as on Render.
describe("generatedCredentialUsername", () => {
  it("is the owner role, an underscore and six random hex characters", () => {
    const name = generatedCredentialUsername("shop_user");
    expect(name).toMatch(/^shop_user_[0-9a-f]{6}$/);
    expect(generatedCredentialUsername("shop_user", "a1b2c3")).toBe(
      "shop_user_a1b2c3",
    );
  });

  it("draws a new suffix each time", () => {
    const names = new Set(
      Array.from({ length: 20 }, () =>
        generatedCredentialUsername("shop_user"),
      ),
    );
    expect(names.size).toBeGreaterThan(1);
  });

  it("stays a valid, unreserved role within the 63-byte limit", () => {
    const owner = `${"d".repeat(58)}_user`;
    const name = generatedCredentialUsername(owner, "zzzzzz");
    expect(name).toBe(`${"d".repeat(56)}_zzzzzz`);
    expect(name).toHaveLength(63);
    for (const o of [owner, "shop_user", null, undefined, "", "pg_x_user"]) {
      const n = generatedCredentialUsername(o);
      expect(isValidPostgresIdentifier(n)).toBe(true);
      expect(isReservedPostgresRole(n)).toBe(false);
    }
  });

  it("starts from user when the owner role is unknown, invalid or reserved", () => {
    for (const owner of [null, undefined, "", "Not-Valid", "pg_x_user"]) {
      expect(generatedCredentialUsername(owner, "a1b2c3")).toBe("user_a1b2c3");
    }
  });

  // The owner is legal but the generated name is not: `pg` and `cnpg` pass
  // the role rule, yet `pg_<hex>` and `cnpg_<hex>` trip its prefixes, which
  // CreateCredential refuses (POSTGRES_IDENTIFIER_RESERVED). A blank Create
  // must never offer a name bex-api refuses.
  it.each([["pg"], ["cnpg"]])(
    "falls back to user when the owner %j would generate a reserved name",
    (owner) => {
      expect(generatedCredentialUsername(owner, "a1b2c3")).toBe("user_a1b2c3");
    },
  );

  // The generator's whole output range stays inside what ValidateRoleIdentifier
  // accepts: a valid, unreserved identifier within the 63-byte limit, for
  // every owner the dashboard can observe (including prefix-trap owners and
  // over-long ones).
  it("never generates a name the backend refuses", () => {
    const owners = [
      "pg",
      "cnpg",
      "p",
      "c",
      "cnp",
      "pg_",
      "user",
      "shop_user",
      `${"o".repeat(62)}`,
      `${"o".repeat(63)}`,
      null,
      undefined,
      "",
    ];
    for (const owner of owners) {
      const name = generatedCredentialUsername(owner);
      expect(isValidPostgresIdentifier(name)).toBe(true);
      expect(isReservedPostgresRole(name)).toBe(false);
      expect(Buffer.byteLength(name, "utf8")).toBeLessThanOrEqual(63);
    }
  });
});
