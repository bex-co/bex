/**
 * Render's Datastore URL (w4/m1190): while a service's Environment Variables
 * are edited, Add variable's menu offers the workspace's Postgres databases
 * (read replicas included) and Key Value instances, and choosing one adds its
 * URL as a plain `DATABASE_URL` or `REDIS_URL` row. Render's editor lists them
 * from `servicesForOwnerToLinkSearch` and filters them in the browser
 * (`VariablesActionButtons` chunk: `rr`, `ir`, `ur`, `dr`, `$n`); this does
 * the same over bex's own lists (docs/render-artifacts/service-environment-page.md
 * § Datastore URL).
 *
 * Nothing here reads a secret: the URL is read through the audited
 * connection-info read only once a datastore is chosen, and that read enforces
 * the same rules again.
 */

import { nonNull } from "@/common/lib/non-null";
import { isSuspended } from "@/features/services/lib/status";
import { compareEnvName } from "@/features/services/lib/env-sort";
import { protectedEnvironment } from "@/features/environments/lib/placement";

export type DatastoreKind = "postgres" | "keyvalue";

/** Where the service whose variables are edited runs. */
export interface DatastoreUrlScope {
  ownerId: string;
  /** The service's environment: an isolated one reaches only its own. */
  environmentId: string | null;
  /**
   * The service's data center (ADR128). A datastore there shares its private
   * network and gets its Internal URL, as one in the same region does on
   * Render; a region alone partitions nothing on bex (ADR128 D5).
   */
  dataCenterId: string | null;
}

/** What the member may read, from their capabilities in the workspace. */
export interface DatastoreUrlPermissions {
  /** Reading a connection URL (can_view_sensitive, w9/m84). */
  canViewSensitive: boolean;
  /** An Admin's, which a protected environment's datastores need (w4/m594). */
  canManage: boolean;
}

/** One datastore the picker offers. */
export interface DatastoreOption {
  /** The datastore's id, or a read replica's. */
  id: string;
  kind: DatastoreKind;
  /** The datastore whose connection info carries the URLs: a replica's primary. */
  sourceId: string;
  /** A read replica's name, whose URLs its primary's connection info names. */
  replicaName: string | null;
  name: string;
  projectName: string | null;
  environmentName: string | null;
  /** Shares the service's data center: the Internal URL, else the External. */
  internal: boolean;
}

/** The picker's two groups, Render's "Same region" and "Cross-region". */
export interface DatastoreOptionGroups {
  internal: DatastoreOption[];
  external: DatastoreOption[];
}

interface Listed {
  id?: string | null;
  name?: string | null;
  environmentId?: string | null;
  suspended?: string | null;
  dataCenter?: { id: string } | null;
}

interface ListedDatabase extends Listed {
  readReplicas?: ReadonlyArray<{
    id?: string | null;
    name?: string | null;
  } | null> | null;
}

interface ListedEnvironment {
  id?: string | null;
  projectId?: string | null;
  name?: string | null;
  protectedStatus?: string | null;
  networkIsolationEnabled?: boolean | null;
}

/** The lists `DatastoreUrlOptions` reads. */
export interface DatastoreUrlSources {
  databases?: ReadonlyArray<ListedDatabase | null> | null;
  keyValues?: ReadonlyArray<Listed | null> | null;
  projects?: ReadonlyArray<{
    id?: string | null;
    name?: string | null;
  } | null> | null;
  workspaceEnvironments?: ReadonlyArray<ListedEnvironment | null> | null;
}

/** The variable a chosen datastore adds, Render's `$n`. */
export function datastoreUrlKey(kind: DatastoreKind): string {
  return kind === "keyvalue" ? "REDIS_URL" : "DATABASE_URL";
}

function present<T>(list: ReadonlyArray<T | null> | null | undefined): T[] {
  return (list ?? []).filter(nonNull);
}

/**
 * Render's `ir`: from a service in an isolated environment, only that
 * environment's datastores; otherwise those outside any environment or in one
 * that is not isolated. That is exactly the private network bex-api's policies
 * give the service (ADR128 D5).
 */
function reachable(
  environment: ListedEnvironment | null,
  serviceEnvironment: ListedEnvironment | null,
): boolean {
  if (serviceEnvironment?.networkIsolationEnabled) {
    return Boolean(
      environment?.networkIsolationEnabled &&
      environment.id === serviceEnvironment.id,
    );
  }
  return !environment || !environment.networkIsolationEnabled;
}

/**
 * Render's `rr`, with bex's reveal rule (w4/m594): a datastore is listed only
 * where the member may read its connection URL, and in a protected
 * environment that is an Admin alone.
 */
function readable(
  environment: ListedEnvironment | null,
  permissions: DatastoreUrlPermissions,
): boolean {
  if (!permissions.canViewSensitive) return false;
  return !protectedEnvironment(environment) || permissions.canManage;
}

/**
 * Render's `ur`: datastores in an environment first, by project, environment
 * and name; then those in none, by name. Render's natural collator.
 */
function compareOptions(a: DatastoreOption, b: DatastoreOption): number {
  const aGrouped = a.environmentName != null;
  const bGrouped = b.environmentName != null;
  if (aGrouped !== bGrouped) return aGrouped ? -1 : 1;
  return (
    compareEnvName(a.projectName ?? "", b.projectName ?? "") ||
    compareEnvName(a.environmentName ?? "", b.environmentName ?? "") ||
    compareEnvName(a.name, b.name)
  );
}

/**
 * The datastores the member may add to this service's variables, each with
 * the URL it gets, in Render's order. A suspended one is not offered, as the
 * empty state says.
 */
export function datastoreUrlOptions(
  sources: DatastoreUrlSources,
  scope: DatastoreUrlScope,
  permissions: DatastoreUrlPermissions,
): DatastoreOption[] {
  const environments = new Map(
    present(sources.workspaceEnvironments).flatMap((e) =>
      e.id ? [[e.id, e] as const] : [],
    ),
  );
  const projects = new Map(
    present(sources.projects).flatMap((p) =>
      p.id ? [[p.id, p.name ?? ""] as const] : [],
    ),
  );
  const serviceEnvironment = scope.environmentId
    ? (environments.get(scope.environmentId) ?? null)
    : null;
  // An environment the lists do not hold (one read failed, or the member may
  // not see it) cannot say whether it is isolated or protected: offer nothing
  // that depends on it.
  if (scope.environmentId && !serviceEnvironment) return [];
  const options: DatastoreOption[] = [];
  const offer = (
    kind: DatastoreKind,
    store: Listed,
    replicas: ReadonlyArray<{ id?: string | null; name?: string | null }>,
  ) => {
    if (!store.id || isSuspended(store.suspended ?? null)) return;
    const environment = store.environmentId
      ? (environments.get(store.environmentId) ?? null)
      : null;
    if (store.environmentId && !environment) return;
    if (!reachable(environment, serviceEnvironment)) return;
    if (!readable(environment, permissions)) return;
    const place = {
      projectName: environment?.projectId
        ? (projects.get(environment.projectId) ?? null)
        : null,
      environmentName: environment ? (environment.name ?? "") : null,
      // A data center either side does not name is bex's one (ADR128 D2).
      internal:
        !scope.dataCenterId ||
        !store.dataCenter?.id ||
        store.dataCenter.id === scope.dataCenterId,
    };
    options.push({
      id: store.id,
      kind,
      sourceId: store.id,
      replicaName: null,
      name: store.name ?? store.id,
      ...place,
    });
    for (const replica of replicas) {
      if (!replica.name) continue;
      options.push({
        id: replica.id || `${store.id}:${replica.name}`,
        kind,
        sourceId: store.id,
        replicaName: replica.name,
        name: replica.name,
        ...place,
      });
    }
  };
  for (const db of present(sources.databases)) {
    offer("postgres", db, present(db.readReplicas));
  }
  for (const kv of present(sources.keyValues)) offer("keyvalue", kv, []);
  return options.sort(compareOptions);
}

/** Whether every character of `word` appears in `text` in order. */
function inOrder(word: string, text: string): boolean {
  let at = 0;
  for (const char of text) {
    if (char === word[at]) at++;
    if (at === word.length) return true;
  }
  return at === word.length;
}

/**
 * Render's search (`ee` over fuzzysort): the query's words, split at spaces
 * and slashes, each found in order in the name, the environment's name or the
 * project's name, without regard to case.
 */
export function matchesDatastoreSearch(
  option: DatastoreOption,
  query: string,
): boolean {
  const words = query
    .toLowerCase()
    .replace(/[\s/]+/g, " ")
    .trim()
    .split(" ");
  const keys = [option.name, option.environmentName, option.projectName]
    .filter((key): key is string => Boolean(key))
    .map((key) => key.toLowerCase());
  return words.every((word) => !word || keys.some((key) => inOrder(word, key)));
}

/** Render's `dr`: same-region datastores first, then the others. */
export function groupDatastoreOptions(
  options: readonly DatastoreOption[],
  query: string,
): DatastoreOptionGroups {
  const matched = query.trim()
    ? options.filter((option) => matchesDatastoreSearch(option, query))
    : options;
  return {
    internal: matched.filter((option) => option.internal),
    external: matched.filter((option) => !option.internal),
  };
}
