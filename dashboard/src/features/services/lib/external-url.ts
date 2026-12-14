/**
 * Render's External URL warning (w1/m699): while a service's variables are
 * edited, a value holding the External URL of a Postgres or Key Value the
 * service reaches over its private network is offered its Internal URL.
 * Render's private network is the region, read from its hosts
 * (`oregon-postgres.render.com`); bex's is the workspace, whatever region
 * either names (ADR128 D5, w10/066), so the datastore is looked up among the
 * workspace's own, and its External URL host found exactly among the hosts its
 * read names (docs/render-artifacts/service-environment-page.md § External URL
 * warning).
 *
 * Nothing here reads a secret: the new value is built from the credentials
 * the user pasted and the hosts the datastore's non-secret read carries.
 */

export type ExternalUrlKind = "postgres" | "keyvalue";

/**
 * Render's two shapes (`zt`, `Bt`), on any host, Key Value first as Render
 * tests them: a `rediss://` URL to its port, and a `postgresql://` URL to its
 * database name and query. Like Render's, they are found anywhere in the
 * value.
 */
const URL_SHAPES: ReadonlyArray<[ExternalUrlKind, RegExp]> = [
  ["keyvalue", /rediss:\/\/([^@\s]+)@([^/:?#\s]+)(?::(\d+))?/],
  ["postgres", /postgresql:\/\/([^@\s]+)@([^/:?#\s]+)(?::(\d+))?\/([^/\s]+)/],
];

/** bex's internal ports: Postgres itself, and its PgBouncer pool. */
const POSTGRES_PORT = 5432;
const POOL_PORT = 6432;
const KEY_VALUE_PORT = "6379";

interface FoundUrl {
  kind: ExternalUrlKind;
  /** The URL's text in the value. */
  text: string;
  index: number;
  credentials: string;
  host: string;
  port: string | undefined;
  /** Postgres only: the database name and its query. */
  database: string;
}

function findUrl(value: string | null | undefined): FoundUrl | null {
  if (!value) return null;
  for (const [kind, shape] of URL_SHAPES) {
    const match = shape.exec(value);
    if (match) {
      return {
        kind,
        text: match[0],
        index: match.index,
        credentials: match[1],
        host: match[2].toLowerCase(),
        port: match[3],
        database: match[4] ?? "",
      };
    }
  }
  return null;
}

/**
 * Which kind of External URL the value may hold, before any lookup: Render's
 * `Gt`. Null for a value holding neither shape.
 */
export function externalUrlKind(
  value: string | null | undefined,
): ExternalUrlKind | null {
  return findUrl(value)?.kind ?? null;
}

/** Where the service runs: only a datastore here has an Internal URL for it. */
export interface ExternalUrlScope {
  ownerId: string;
  /**
   * The service's region, as only Render's service editor passes one
   * (`regionId`); an environment group's or a Build Source's editor has none
   * and never warns. Only its presence counts: a region partitions no private
   * network on bex (ADR128 D5).
   */
  region: string;
}

/** One instance's hosts, as a read replica's `connectionInfo` names them. */
interface InstanceHosts {
  externalHost?: string | null;
  internalHost?: string | null;
  externalPoolHost?: string | null;
  internalPoolHost?: string | null;
}

/** The hosts a Postgres read names (GraphQL `Database`). */
export interface PostgresHosts {
  ownerId?: string | null;
  /** The External URL's host, private or not; the routed host when public. */
  externalUrlHost?: string | null;
  externalPoolHost?: string | null;
  internalHost?: string | null;
  internalPoolHost?: string | null;
  readReplicas?: ReadonlyArray<{
    connectionInfo?: InstanceHosts | null;
  } | null> | null;
}

/** The fields a Key Value read names (GraphQL `KeyValue`). */
export interface KeyValueHosts {
  id: string;
  ownerId?: string | null;
  externalUrlHost?: string | null;
  internalAuth?: boolean | null;
  /**
   * The proxy-cutover status: the served internal URL carries no credentials
   * exactly while this is set and internalAuth is off
   * (KeyValue.InternalURLCredentialFree). Absent reads keep the credentials,
   * the direction that still authenticates on a store the status never
   * described.
   */
  internalAuthOptional?: boolean | null;
}

function inScope(
  datastore: { ownerId?: string | null },
  scope: ExternalUrlScope,
): boolean {
  return Boolean(scope.region) && datastore.ownerId === scope.ownerId;
}

/**
 * The internal host and port behind `host` on one instance: itself, or its
 * PgBouncer pool, as connection info pairs them
 * (lego/backend/internal/postgres/service.go, PostgresConnectionInfo).
 */
function instanceInternal(hosts: InstanceHosts, host: string): string | null {
  if (hosts.internalHost && hosts.externalHost?.toLowerCase() === host) {
    return `${hosts.internalHost}:${POSTGRES_PORT}`;
  }
  if (
    hosts.internalPoolHost &&
    hosts.externalPoolHost?.toLowerCase() === host
  ) {
    return `${hosts.internalPoolHost}:${POOL_PORT}`;
  }
  return null;
}

function postgresInternal(
  databases: readonly PostgresHosts[],
  host: string,
): string | null {
  for (const db of databases) {
    const instances: InstanceHosts[] = [
      { ...db, externalHost: db.externalUrlHost },
      ...(db.readReplicas ?? []).flatMap((replica) =>
        replica?.connectionInfo ? [replica.connectionInfo] : [],
      ),
    ];
    for (const instance of instances) {
      const internal = instanceInternal(instance, host);
      if (internal) return internal;
    }
  }
  return null;
}

/**
 * The database name and query, without `sslmode=verify-full`: it verifies the
 * external endpoint's certificate, which the internal host does not present.
 */
function internalDatabasePath(database: string): string {
  const [name, query] = database.split(/\?(.*)/s, 2);
  if (query === undefined) return name;
  const kept = query
    .split("&")
    .filter((param) => param.toLowerCase() !== "sslmode=verify-full");
  return kept.length ? `${name}?${kept.join("&")}` : name;
}

function keyValueUsername(credentials: string): string {
  const sep = credentials.indexOf(":");
  return sep >= 0 ? credentials.slice(0, sep) : "";
}

/**
 * Matches a Key Value store in scope against either its shared regional host
 * (`<region>-keyvalue.<domain>`, disambiguated by the URL username `red-...`,
 * w22/m822) or its legacy per-store SNI host (`<id>.<domain>`).
 */
function matchesKeyValueExternalUrl(
  kv: KeyValueHosts,
  host: string,
  username: string,
): boolean {
  const extHost = kv.externalUrlHost?.toLowerCase();
  if (!extHost) return false;
  const idLower = kv.id.toLowerCase();
  // Legacy per-store externalUrlHost (`<id>.<domain>`): unique per store.
  if (extHost.startsWith(`${idLower}.`)) {
    return host === extHost;
  }
  // Regional externalUrlHost (`<region>-keyvalue.<domain>`): shared by every
  // store in the region, so match by username (`<id>`) on the regional host,
  // or by `<id>.<domain>` for a legacy copied per-store URL.
  if (host === extHost) {
    return username === kv.id;
  }
  const dot = extHost.indexOf(".");
  if (dot > 0) {
    const domain = extHost.slice(dot + 1);
    return host === `${idLower}.${domain}`;
  }
  return false;
}

/**
 * The value with its External URL replaced by the Internal URL, or null when
 * it holds none of a datastore in scope. Postgres keeps the pasted
 * credentials, database and query on the matching internal host. Key Value is
 * Render's `redis://<id>:<port>`, keeping the pasted credentials exactly when
 * the served Internal URL carries them — while internal authentication is on,
 * or while the Service still routes around the auth-injecting proxy — as its
 * Internal URL does then.
 */
export function internalUrlFix(
  value: string,
  scope: ExternalUrlScope,
  datastores: {
    databases?: readonly PostgresHosts[];
    keyValues?: readonly KeyValueHosts[];
  },
): string | null {
  const url = findUrl(value);
  if (!url) return null;
  let internal: string | null = null;
  if (url.kind === "postgres") {
    const target = postgresInternal(
      (datastores.databases ?? []).filter((db) => inScope(db, scope)),
      url.host,
    );
    if (target) {
      internal = `postgresql://${url.credentials}@${target}/${internalDatabasePath(url.database)}`;
    }
  } else {
    const username = keyValueUsername(url.credentials);
    const store = (datastores.keyValues ?? []).find(
      (kv) =>
        inScope(kv, scope) &&
        matchesKeyValueExternalUrl(kv, url.host, username),
    );
    if (store) {
      const credentialed = Boolean(store.internalAuth) || !store.internalAuthOptional;
      const credentials = credentialed ? `${url.credentials}@` : "";
      internal = `redis://${credentials}${store.id}:${url.port ?? KEY_VALUE_PORT}`;
    }
  }
  if (!internal || internal === url.text) return null;
  return (
    value.slice(0, url.index) +
    internal +
    value.slice(url.index + url.text.length)
  );
}
