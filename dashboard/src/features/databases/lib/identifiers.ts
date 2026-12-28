import type { en } from "@/i18n";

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

/** Who reserves a role name bex-api refuses, so the form can say so. */
export type ReservedRoleOwner = "postgres" | "datadog" | "platform";

/**
 * Who reserves `value` as a new database's user (`"owner"`) or a new
 * credential's username (`"credential"`), or null when it is free (mirrors
 * bex-api's ValidateRoleIdentifier and validateCredentialUsername, pinned by
 * the shared table's credentialReservedBy column): PostgreSQL's and CNPG's
 * roles, `datadog`, Datadog monitoring's role, and, for a credential only,
 * `primaryuser` and `render`, which Render's add-user form refuses while its
 * create form lets an owner take them (w6/290).
 */
export function reservedRoleOwner(
  value: string,
  use: "owner" | "credential",
): ReservedRoleOwner | null {
  if (isReservedPostgresRole(value)) return "postgres";
  if (value === "datadog") return "datadog";
  if (use === "credential" && ["primaryuser", "render"].includes(value)) {
    return "platform";
  }
  return null;
}

/** The message naming who reserves a refused role name. */
export const reservedRoleMessageKey = {
  postgres: "databases.fieldPhysicalNameReserved",
  datadog: "databases.fieldRoleReservedForDatadog",
  platform: "databases.fieldRoleReservedByPlatform",
} as const satisfies Record<ReservedRoleOwner, keyof typeof en>;

/** The longest username Render's add-user form takes (w6/290). bex-api takes
 *  PostgreSQL's 63 bytes, as Render's API documents no limit. */
export const MAX_TYPED_CREDENTIAL_USERNAME = 50;

/**
 * The username a new credential gets when none is typed, as Render's dashboard
 * generates it (its bundle, read 2026-12-27, w6/446):
 * `<database name>_<4 random a-z0-9>_user`. The name is lowercased, its spaces
 * become `_`, other characters outside `a-z0-9_` are dropped, leading digits
 * and underscores are stripped, and it is cut to 40 characters, so the whole
 * is at most the form's 50; `database` stands in for one with nothing left.
 * It also stands in when the result would be a role bex-api refuses: Render
 * does so for a database named `pg`, and bex for every `pg_…` and `cnpg_…`.
 */
export function generatedCredentialUsername(
  databaseName: string,
  suffix: string = randomAlphanumeric(4),
): string {
  const stem = databaseName
    .toLowerCase()
    .replaceAll(" ", "_")
    .replace(/[^a-z0-9_]/g, "")
    .replace(/^[0-9_]+/, "")
    .slice(0, 40);
  const name = `${stem || "database"}_${suffix}_user`;
  return isReservedPostgresRole(name) ? `database_${suffix}_user` : name;
}

/** `length` random characters of `a-z0-9`, drawn as Render's generator does. */
function randomAlphanumeric(length: number): string {
  const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789";
  const bytes = crypto.getRandomValues(new Uint8Array(length));
  return Array.from(bytes, (b) => alphabet[b % alphabet.length]).join("");
}
