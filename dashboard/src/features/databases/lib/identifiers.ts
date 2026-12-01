import { randomHex } from "@/features/databases/lib/admin-apps";

/** Matches the backend/CRD's safe unquoted PostgreSQL identifier contract. */
export function isValidPostgresIdentifier(value: string): boolean {
  return /^[a-z_][a-z0-9_]{0,62}$/.test(value);
}

/** The physical database a Postgres gets when its create names none: its id
 *  with underscores (mirrors DefaultPostgresDatabaseName). */
export function defaultPostgresDatabaseName(resourceId: string): string {
  return resourceId.replaceAll("-", "_").toLowerCase();
}

/** Database names PostgreSQL itself owns (mirrors ReservedPostgresDatabaseName). */
export function isReservedPostgresDatabaseName(value: string): boolean {
  return value === "postgres" || value === "template0" || value === "template1";
}

/** Roles bex must never manage (mirrors ReservedPostgresRole): those CNPG
 *  reserves (postgres, streaming_replica, the cnpg_ and pg_ prefixes) and
 *  those PostgreSQL refuses to create (public, none). */
export function isReservedPostgresRole(value: string): boolean {
  return (
    ["postgres", "streaming_replica", "public", "none"].includes(value) ||
    value.startsWith("pg_") ||
    value.startsWith("cnpg_")
  );
}

/**
 * The username a new credential gets when none is typed, as Render generates
 * one (w6/197): the owner role, `_` and six random hex characters, cut to
 * PostgreSQL's 63-byte identifier limit. An owner the role rule reserves (a
 * `pg_…` database's `pg_…_user`) starts from `user` instead.
 */
export function generatedCredentialUsername(
  databaseUser: string | null | undefined,
  suffix: string = randomHex(6),
): string {
  const owner =
    databaseUser &&
    isValidPostgresIdentifier(databaseUser) &&
    !isReservedPostgresRole(databaseUser)
      ? databaseUser
      : "user";
  const name = withSuffix(owner, suffix);
  // The owner can be legal while the generated name is not: `pg` and `cnpg`
  // pass the role rule, but `pg_<hex>` and `cnpg_<hex>` trip its prefixes,
  // which CreateCredential refuses (POSTGRES_IDENTIFIER_RESERVED). Fall back
  // so a blank Create never offers a name bex-api refuses.
  if (isValidPostgresIdentifier(name) && !isReservedPostgresRole(name)) {
    return name;
  }
  return withSuffix("user", suffix);
}

/** A `<base>_<suffix>` name cut to PostgreSQL's 63-byte identifier limit. */
function withSuffix(base: string, suffix: string): string {
  return `${base.slice(0, 62 - suffix.length)}_${suffix}`;
}
