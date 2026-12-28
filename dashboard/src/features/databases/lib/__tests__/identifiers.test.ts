import { describe, expect, it } from "vitest";

import {
  MAX_TYPED_CREDENTIAL_USERNAME,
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

// w6/197, w6/446: a credential created with no username gets one, in the format
// Render's dashboard bundle generates: `<database name>_<4 characters>_user`.
describe("generatedCredentialUsername", () => {
  it("is the database's name, four random characters and user", () => {
    expect(generatedCredentialUsername("shop")).toMatch(
      /^shop_[a-z0-9]{4}_user$/,
    );
  });

  it("draws new characters each time", () => {
    const names = new Set(
      Array.from({ length: 20 }, () => generatedCredentialUsername("shop")),
    );
    expect(names.size).toBeGreaterThan(1);
  });

  it.each([
    ["My Shop", "my_shop"],
    ["qa-20261221-pg", "qa20261221pg"],
    ["Café №7 (EU)", "caf_7_eu"],
    ["2026 _orders", "orders"],
    ["_internal", "internal"],
    ["a".repeat(60), "a".repeat(40)],
    ["1".repeat(45) + "b", "b"],
  ])("folds %j to %s as Render does", (databaseName, stem) => {
    expect(generatedCredentialUsername(databaseName, "k3x9")).toBe(
      `${stem}_k3x9_user`,
    );
  });

  // Render falls back for a name with nothing left and for `pg`. Its `pg_…`
  // names and CNPG's are ones bex-api refuses (POSTGRES_IDENTIFIER_RESERVED),
  // so a blank Create never sends them either.
  it.each(["", "2026", "数据库", "pg", "PG", "pg shop", "cnpg", "cnpg_app"])(
    "starts from database when %j leaves no usable name",
    (databaseName) => {
      expect(generatedCredentialUsername(databaseName, "k3x9")).toBe(
        "database_k3x9_user",
      );
    },
  );

  // The dialog holds a typed username to the same three rules.
  it("never generates a username the dialog or bex-api refuses", () => {
    for (const databaseName of VECTORS.map((v) => repeated(v.name, v.repeat))) {
      const name = generatedCredentialUsername(databaseName);
      expect(isValidPostgresIdentifier(name)).toBe(true);
      expect(reservedRoleOwner(name, "credential")).toBeNull();
      expect(name.length).toBeLessThanOrEqual(MAX_TYPED_CREDENTIAL_USERNAME);
    }
  });
});
